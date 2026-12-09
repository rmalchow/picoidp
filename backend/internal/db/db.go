// Package db turns IDP_DATABASE_URL into a GORM connection on SQLite, PostgreSQL or MariaDB,
// applies the embedded migrations, and holds the conventions shared by every store
// (backend/migrations/README.md).
package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/glebarez/sqlite"
	gomysql "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// sqlitePragmas are forced on every SQLite connection; design.md Decision 4 explains each.
// busy_timeout comes first so that the connection already waits for locks while it switches
// to WAL. temp_store(memory) keeps SQLite's temporary tables and indices (a table rebuilt by
// ALTER TABLE … DROP COLUMN, a large sort) in memory: a read-only container has no writable
// temporary directory (SQLITE_IOERR_GETTEMPPATH).
const sqlitePragmas = "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=temp_store(memory)&_txlock=immediate"

// poolSize caps the database connections of one process (platform "Database connections"):
// open and idle alike, so a burst reuses warm connections instead of opening and closing them.
// Every replica holds up to this many.
const poolSize = 16

// Target is a parsed IDP_DATABASE_URL. Dialect, Host and Name are safe to log; the driver
// input (which may carry the password) is unexported.
type Target struct {
	Dialect string // "sqlite", "postgres" or "mysql": the GORM dialector name and the migrations directory
	Host    string // host:port; empty for SQLite
	Name    string // database name; the file path for SQLite

	dsn   string          // sqlite, postgres
	mysql *gomysql.Config // mysql
}

// Parse reads IDP_DATABASE_URL. Its errors never contain the URL, which may carry a password.
func Parse(raw string) (Target, error) {
	if rest, ok := strings.CutPrefix(raw, "sqlite:"); ok {
		path := strings.TrimPrefix(rest, "//")
		switch {
		case path == "":
			return Target{}, errors.New("sqlite: needs a file path, e.g. sqlite:/var/lib/idp/idp.db")
		case strings.Contains(path, "?"):
			return Target{}, errors.New("sqlite: query parameters are not allowed (idp sets the connection options itself)")
		case path == ":memory:" || strings.HasPrefix(path, "file::memory:"):
			return Target{}, errors.New("sqlite: an in-memory database is not supported; give a file path")
		}
		return Target{Dialect: "sqlite", Name: path, dsn: path + sqlitePragmas}, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		// url.Parse's error quotes the input, password included.
		return Target{}, errors.New("not a valid URL")
	}
	name := strings.TrimPrefix(u.Path, "/")
	switch u.Scheme {
	case "postgres", "postgresql":
		for k := range u.Query() {
			// gorm's PostgreSQL driver would install its own connect hook for these, replacing the
			// one that scans TIMESTAMPTZ in UTC, and load the named zone (utc-times design Decision 2).
			if l := strings.ToLower(k); l == "timezone" || l == "time_zone" {
				return Target{}, errors.New("postgres: the time zone is not configurable; idp works in UTC")
			}
		}
		return Target{Dialect: "postgres", Host: u.Host, Name: name, dsn: raw}, nil
	case "mysql":
		cfg, err := mysqlConfig(u)
		if err != nil {
			return Target{}, err
		}
		return Target{Dialect: "mysql", Host: cfg.Addr, Name: name, mysql: cfg}, nil
	case "":
		return Target{}, errors.New("missing scheme: use sqlite:, postgres:// or mysql://")
	default:
		return Target{}, fmt.Errorf("unsupported scheme %q: use sqlite:, postgres:// or mysql://", u.Scheme)
	}
}

// mysqlConfig builds the driver's config from the URL: the URL's query parameters first, then
// the ones correctness depends on, so they win. Building the struct (not a DSN string) keeps a
// password containing '@', '/' or '?' intact.
func mysqlConfig(u *url.URL) (*gomysql.Config, error) {
	if u.Path == "" || u.Path == "/" || strings.Contains(u.Path[1:], "/") {
		return nil, errors.New("mysql: needs a database name, e.g. mysql://user:password@host:3306/idp")
	}
	cfg, err := gomysql.ParseDSN("/?" + u.RawQuery)
	if err != nil {
		// The driver's message may quote a parameter value.
		return nil, errors.New("mysql: invalid query parameters")
	}
	// Parameters the driver does not know are sent verbatim as SET <name> = <value> on every
	// connection, so a value can carry further assignments ("1,NAMES gbk"). One that changes the
	// connection's character set would defeat the forced utf8mb4 and, with interpolated
	// parameters, the driver's escaping: name and value are both checked.
	for k, v := range cfg.Params {
		if setsCharset(k) || setsCharset(v) {
			return nil, errors.New("mysql: the character set is not configurable; idp uses utf8mb4")
		}
	}
	cfg.User = u.User.Username()
	cfg.Passwd, _ = u.User.Password()
	cfg.Net = "tcp"
	cfg.Addr = u.Host
	if u.Port() == "" && u.Host != "" {
		cfg.Addr = u.Host + ":3306"
	}
	cfg.DBName = u.Path[1:]
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	_ = cfg.Apply(gomysql.Charset("utf8mb4", cfg.Collation))
	// Values are inlined into the statement text (escaped by the driver, which knows the forced
	// utf8mb4): one round trip per statement instead of prepare, execute, close. A default the URL
	// may switch off with interpolateParams=false.
	if !u.Query().Has("interpolateParams") {
		cfg.InterpolateParams = true
	}
	return cfg, nil
}

// setsCharset reports whether s, a parameter name or value, mentions a character set or
// collation variable or statement: character_set_*, collation_*, NAMES, CHARACTER SET, CHARSET.
// Only letters are compared, so separators and case do not hide one.
func setsCharset(s string) bool {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
	for _, w := range []string{"characterset", "charset", "collation", "names"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// Open connects (GORM pings, so an unreachable database is an error) and logs which database
// it connects to, without the password. SQL statements are logged at debug level, without
// parameter values; slow ones (over 200 ms) as warnings.
func Open(t Target, log *slog.Logger) (*gorm.DB, error) {
	attrs := []any{"dialect", t.Dialect, "name", t.Name}
	if t.Host != "" {
		attrs = append(attrs, "host", t.Host)
	}
	log.Info("database", attrs...)

	var d gorm.Dialector
	switch t.Dialect {
	case "sqlite":
		d = sqlite.Open(t.dsn)
	case "postgres":
		// pgx scans TIMESTAMPTZ into time.Local by default; idp reads every time in UTC, as MariaDB
		// does through loc=UTC and SQLite through its driver's UTC parse (platform "Times in UTC").
		d = postgres.New(postgres.Config{DSN: t.dsn, OptionOpenDB: []stdlib.OptionOpenDB{
			stdlib.OptionAfterConnect(func(_ context.Context, c *pgx.Conn) error {
				c.TypeMap().RegisterType(&pgtype.Type{Name: "timestamptz", OID: pgtype.TimestamptzOID,
					Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC}})
				return nil
			}),
		}})
	case "mysql":
		d = mysql.New(mysql.Config{DSNConfig: t.mysql})
	default:
		return nil, fmt.Errorf("db: unknown dialect %q", t.Dialect)
	}
	gdb, err := gorm.Open(d, &gorm.Config{
		Logger: gormLogger{log},
		// GORM's default is local time; the conventions want UTC microseconds everywhere.
		NowFunc: func() time.Time { return UTC(time.Now()) },
		// Unique and foreign-key violations become gorm.ErrDuplicatedKey and
		// gorm.ErrForeignKeyViolated on every dialect, and the logged error no longer
		// carries the offending value (MariaDB's "Duplicate entry 'x' …").
		TranslateError: true,
		// A single statement is atomic by itself; GORM's implicit transaction around each write
		// only costs round trips. A write of more than one statement must open an explicit
		// Transaction.
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(poolSize)
	sqlDB.SetMaxIdleConns(poolSize)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	return gdb, nil
}

// Key normalises s for case-insensitive uniqueness: Unicode NFC, then full case folding.
// Every *_key column holds Key(value), and every lookup compares against Key(input).
func Key(s string) string {
	// A Caser is stateful and must not be shared between goroutines.
	return cases.Fold().String(norm.NFC.String(s))
}

// gormLogger routes GORM's messages to slog. It filters out parameter values (they may be
// passwords or tokens), so statements are logged with their placeholders only.
type gormLogger struct{ log *slog.Logger }

func (l gormLogger) LogMode(logger.LogLevel) logger.Interface { return l }

func (l gormLogger) Info(ctx context.Context, msg string, args ...any) {
	l.log.InfoContext(ctx, fmt.Sprintf(msg, args...))
}

func (l gormLogger) Warn(ctx context.Context, msg string, args ...any) {
	l.log.WarnContext(ctx, fmt.Sprintf(msg, args...))
}

func (l gormLogger) Error(ctx context.Context, msg string, args ...any) {
	l.log.ErrorContext(ctx, fmt.Sprintf(msg, args...))
}

func (l gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	level := slog.LevelDebug
	if elapsed > 200*time.Millisecond {
		level = slog.LevelWarn
	}
	if !l.log.Enabled(ctx, level) {
		return
	}
	sql, rows := fc()
	attrs := []any{"sql", sql, "rows", rows, "duration", elapsed}
	if err != nil {
		attrs = append(attrs, "error", err)
	}
	l.log.Log(ctx, level, "sql", attrs...)
}

// ParamsFilter drops the parameter values before GORM renders a statement for Trace.
func (gormLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

// UTC is t in the storage convention of every timestamp: UTC, truncated to microseconds (the
// finest that all three dialects keep).
func UTC(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }
