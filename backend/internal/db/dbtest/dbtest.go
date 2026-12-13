// Package dbtest runs a store test once per database dialect, each time on a fresh, fully
// migrated database:
//
//	func TestCreateUser(t *testing.T) {
//		dbtest.Each(t, func(t *testing.T, db *gorm.DB) { ... })
//	}
//
// SQLite always runs (a file in t.TempDir()). PostgreSQL runs when IDP_TEST_POSTGRES_URL is
// set, MariaDB when IDP_TEST_MYSQL_URL is set: server URLs of a user allowed to create
// databases. IDP_TEST_REQUIRE=postgres,mysql turns a missing URL into a failure instead of a
// skip; `development/dev test` and CI set it. IDP_TEST_DIALECTS (a comma list, e.g. postgres)
// narrows the run to those dialects; CI runs one job per dialect that way.
//
// The migrations run once per test binary and dialect, not per test: SQLite and PostgreSQL copy
// a migrated template (the file's bytes; CREATE DATABASE … TEMPLATE). MariaDB, which has no
// template databases, migrates each database; that takes about 40 ms. A PostgreSQL template
// is named idp_tmpl_<unix time>_<random>; with no hook at the end of a test binary, each run
// drops the templates older than an hour that earlier runs left behind.
package dbtest

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/migrations"
)

// server is how a dialect's test databases are created on a server.
type server struct {
	env    string // the variable holding the server URL
	create string // CREATE DATABASE statement, %s = name
	drop   string // DROP DATABASE statement, %s = name
}

var servers = map[string]server{
	"postgres": {
		env:    "IDP_TEST_POSTGRES_URL",
		create: "CREATE DATABASE %s",
		// PostgreSQL refuses to drop a database with open connections otherwise.
		drop: "DROP DATABASE IF EXISTS %s WITH (FORCE)",
	},
	"mysql": {
		env:    "IDP_TEST_MYSQL_URL",
		create: "CREATE DATABASE %s CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin",
		drop:   "DROP DATABASE IF EXISTS %s",
	},
}

// Each runs fn as the subtests sqlite, postgres and mysql, each on its own fresh database, and
// then, unless fn failed or skipped, checks the directory's consistency (Consistent).
func Each(t *testing.T, fn func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	for _, dialect := range dialects(t) {
		t.Run(dialect, func(t *testing.T) {
			gdb := fresh(t, dialect)
			fn(t, gdb)
			Consistent(t, gdb)
		})
	}
}

// EachEmpty runs fn like Each, but on a database without any migration (the migration tests).
func EachEmpty(t *testing.T, fn func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	for _, dialect := range dialects(t) {
		t.Run(dialect, func(t *testing.T) {
			fn(t, empty(t, dialect))
		})
	}
}

// fresh returns a fresh, migrated database of one dialect, removed when the test ends. It
// skips (or fails, per IDP_TEST_REQUIRE) when the dialect's server is not configured.
func fresh(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	switch dialect {
	case "sqlite":
		b, err := sqliteTemplate()
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "test.db")
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return opened(t, "sqlite:"+file)
	case "postgres":
		base := serverURL(t, dialect)
		name, err := postgresTemplate()
		if err != nil {
			t.Fatal(err)
		}
		return create(t, dialect, base, "CREATE DATABASE %s TEMPLATE "+name)
	}
	gdb := empty(t, dialect)
	if err := db.Migrate(context.Background(), gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// dialects are the dialects Each and EachEmpty run: all, or those IDP_TEST_DIALECTS names.
func dialects(t *testing.T) []string {
	t.Helper()
	v := os.Getenv("IDP_TEST_DIALECTS")
	if v == "" {
		return migrations.Dialects
	}
	var out []string
	for d := range strings.SplitSeq(v, ",") {
		if d = strings.TrimSpace(d); !slices.Contains(migrations.Dialects, d) {
			t.Fatalf("IDP_TEST_DIALECTS: unknown dialect %q (sqlite, postgres, mysql)", d)
		}
		out = append(out, d)
	}
	return out
}

// sqliteTemplate is a migrated SQLite database's bytes, written per test so each has its own file.
var sqliteTemplate = sync.OnceValues(migratedSQLite)

// migratedSQLite migrates a file, checkpoints its write-ahead log into it, closes it and returns
// its bytes.
func migratedSQLite() ([]byte, error) {
	dir, err := os.MkdirTemp("", "idp-dbtest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "template.db")
	gdb, err := openRaw("sqlite:" + file)
	if err != nil {
		return nil, err
	}
	err = db.Migrate(context.Background(), gdb)
	if err == nil {
		err = gdb.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error
	}
	if cerr := closeRaw(gdb); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite template: %w", err)
	}
	if fi, err := os.Stat(file + "-wal"); err == nil && fi.Size() > 0 {
		return nil, errors.New("sqlite template: the write-ahead log was not checkpointed")
	}
	return os.ReadFile(file)
}

// postgresTemplate is the name of a migrated PostgreSQL database that per-test databases copy.
var postgresTemplate = sync.OnceValues(func() (string, error) {
	return migratedPostgres(os.Getenv(servers["postgres"].env))
})

// migratedPostgres drops the templates of earlier runs older than an hour, creates and migrates
// this binary's, and closes every connection to it (CREATE DATABASE … TEMPLATE refuses a
// template in use).
func migratedPostgres(base string) (string, error) {
	admin, err := openRaw(base)
	if err != nil {
		return "", err
	}
	defer closeRaw(admin)
	var names []string
	if err := admin.Raw("SELECT datname FROM pg_database WHERE datname LIKE 'idp_tmpl_%'").Scan(&names).Error; err != nil {
		return "", err
	}
	for _, n := range names {
		at, _, _ := strings.Cut(strings.TrimPrefix(n, "idp_tmpl_"), "_")
		if sec, err := strconv.ParseInt(at, 10, 64); err == nil && time.Since(time.Unix(sec, 0)) > time.Hour {
			_ = admin.Exec(fmt.Sprintf(servers["postgres"].drop, n)).Error
		}
	}
	name := fmt.Sprintf("idp_tmpl_%d_%s", time.Now().Unix(), strings.ToLower(rand.Text()[:8]))
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		return "", err
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u.Path = "/" + name
	gdb, err := openRaw(u.String())
	if err != nil {
		return "", err
	}
	err = db.Migrate(context.Background(), gdb)
	if cerr := closeRaw(gdb); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("postgres template: %w", err)
	}
	return name, nil
}

func openRaw(raw string) (*gorm.DB, error) {
	target, err := db.Parse(raw)
	if err != nil {
		return nil, err
	}
	return db.Open(target, slog.New(slog.DiscardHandler))
}

func closeRaw(gdb *gorm.DB) error {
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// serverURL is the dialect's server URL; it skips the test (or fails it, per IDP_TEST_REQUIRE)
// when the server is not configured.
func serverURL(t *testing.T, dialect string) string {
	t.Helper()
	srv := servers[dialect]
	base := os.Getenv(srv.env)
	if base == "" {
		if slices.Contains(strings.Split(os.Getenv("IDP_TEST_REQUIRE"), ","), dialect) {
			t.Fatalf("%s is not set, but IDP_TEST_REQUIRE requires %s", srv.env, dialect)
		}
		t.Skipf("%s not set", srv.env)
	}
	return base
}

// empty returns a fresh database of one dialect without any migration, removed when the test
// ends; skipped (or failed) as fresh.
func empty(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	if dialect == "sqlite" {
		return opened(t, "sqlite:"+filepath.Join(t.TempDir(), "test.db"))
	}
	srv := servers[dialect]
	return create(t, dialect, serverURL(t, dialect), srv.create)
}

// create makes a database on the dialect's server with the CREATE statement stmt (%s = name),
// dropped when the test ends, and opens it.
func create(t *testing.T, dialect, base, stmt string) *gorm.DB {
	t.Helper()
	srv := servers[dialect]
	admin := open(t, base, slog.New(slog.DiscardHandler))
	name := "idp_t_" + strings.ToLower(rand.Text()[:12])
	exec(t, admin, fmt.Sprintf(stmt, name))
	// Registered before the test's own pool is closed (cleanups run last-in, first-out).
	t.Cleanup(func() {
		exec(t, admin, fmt.Sprintf(srv.drop, name))
		closeDB(t, admin)
	})
	u, err := url.Parse(base)
	if err != nil {
		t.Fatalf("%s: not a valid URL", srv.env)
	}
	u.Path = "/" + name
	return opened(t, u.String())
}

// opened opens raw for the test, closed when it ends.
func opened(t *testing.T, raw string) *gorm.DB {
	t.Helper()
	gdb := open(t, raw, slog.New(slog.DiscardHandler))
	t.Cleanup(func() { closeDB(t, gdb) })
	return gdb
}

func open(t *testing.T, raw string, log *slog.Logger) *gorm.DB {
	t.Helper()
	target, err := db.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := db.Open(target, log)
	if err != nil {
		t.Fatalf("open %s database: %v", target.Dialect, err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(4)
	return gdb
}

func exec(t *testing.T, gdb *gorm.DB, stmt string) {
	t.Helper()
	if err := gdb.Exec(stmt).Error; err != nil {
		t.Fatalf("%s: %v", stmt, err)
	}
}

func closeDB(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	if sqlDB, err := gdb.DB(); err == nil {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	}
}

// Consistent fails t unless every directory object has exactly one kind row, the one of its kind,
// and every path is its parent's path plus its own id (object-query design.md Decision 3). A
// write path that forgets one of the two rows fails the test that exercises it.
func Consistent(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	var n int64
	q := `SELECT COUNT(*) FROM directory_objects o WHERE o.kind NOT IN (0, 1, 2, 3)
		OR (o.kind = 0) <> EXISTS (SELECT 1 FROM folders k WHERE k.id = o.id)
		OR (o.kind = 1) <> EXISTS (SELECT 1 FROM users k WHERE k.id = o.id)
		OR (o.kind = 2) <> EXISTS (SELECT 1 FROM user_groups k WHERE k.id = o.id)
		OR (o.kind = 3) <> EXISTS (SELECT 1 FROM clients k WHERE k.id = o.id)`
	if err := gdb.Raw(q).Scan(&n).Error; err != nil {
		t.Fatalf("consistency: %v", err)
	}
	if n > 0 {
		t.Errorf("consistency: %d directory objects without exactly one kind row of their kind", n)
	}
	type row struct {
		ID       string  `gorm:"column:id"`
		ParentID *string `gorm:"column:parent_id"`
		Path     string  `gorm:"column:path"`
	}
	var rows []row
	if err := gdb.Raw("SELECT id, parent_id, path FROM directory_objects").Scan(&rows).Error; err != nil {
		t.Fatalf("consistency: %v", err)
	}
	paths := make(map[string]string, len(rows))
	for _, r := range rows {
		paths[r.ID] = r.Path
	}
	for _, r := range rows {
		want := "/" + r.ID + "/"
		if r.ParentID != nil {
			want = paths[*r.ParentID] + r.ID + "/"
		}
		if r.Path != want {
			t.Errorf("consistency: object %s has the path %s, want %s", r.ID, r.Path, want)
		}
	}
}
