package db

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	const pragmas = "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=temp_store(memory)&_txlock=immediate"
	tests := []struct {
		url              string
		dialect, host    string
		name, dsn, mysql string
	}{
		{url: "sqlite:/var/lib/idp/idp.db", dialect: "sqlite", name: "/var/lib/idp/idp.db", dsn: "/var/lib/idp/idp.db" + pragmas},
		{url: "sqlite:///var/lib/idp/idp.db", dialect: "sqlite", name: "/var/lib/idp/idp.db", dsn: "/var/lib/idp/idp.db" + pragmas},
		{url: "sqlite:data/idp.db", dialect: "sqlite", name: "data/idp.db", dsn: "data/idp.db" + pragmas},
		{
			url:     "postgres://idp:s3cret@db:5432/idp?sslmode=disable",
			dialect: "postgres", host: "db:5432", name: "idp",
			dsn: "postgres://idp:s3cret@db:5432/idp?sslmode=disable",
		},
		{
			url:     "postgresql://idp:s3cret@db/idp",
			dialect: "postgres", host: "db", name: "idp",
			dsn: "postgresql://idp:s3cret@db/idp",
		},
		{
			url:     "mysql://idp:s3cret@db:3306/idp?tls=true",
			dialect: "mysql", host: "db:3306", name: "idp",
			mysql: "idp:s3cret@tcp(db:3306)/idp?charset=utf8mb4&interpolateParams=true&parseTime=true&tls=true",
		},
		{
			// A password with '@', '/' and '?' (the last two percent-encoded, as URLs need).
			url:     "mysql://idp:p@s%2Fs%3Fw@db/idp",
			dialect: "mysql", host: "db:3306", name: "idp",
			mysql: "idp:p@s/s?w@tcp(db:3306)/idp?charset=utf8mb4&interpolateParams=true&parseTime=true",
		},
		{
			// The forced settings win over the operator's; interpolateParams is only a default,
			// the URL may switch it off.
			url:     "mysql://root:x@db:3307/idp?parseTime=false&loc=Europe%2FBerlin&charset=latin1&timeout=5s&interpolateParams=false",
			dialect: "mysql", host: "db:3307", name: "idp",
			mysql: "root:x@tcp(db:3307)/idp?charset=utf8mb4&parseTime=true&timeout=5s",
		},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			got, err := Parse(tt.url)
			if err != nil {
				t.Fatal(err)
			}
			if got.Dialect != tt.dialect || got.Host != tt.host || got.Name != tt.name || got.dsn != tt.dsn {
				t.Errorf("got %s %q %q %q", got.Dialect, got.Host, got.Name, got.dsn)
			}
			if tt.mysql != "" {
				if dsn := got.mysql.FormatDSN(); dsn != tt.mysql {
					t.Errorf("mysql DSN\n got %s\nwant %s", dsn, tt.mysql)
				}
				if !got.mysql.ParseTime || got.mysql.Loc != time.UTC {
					t.Errorf("parseTime %v loc %v", got.mysql.ParseTime, got.mysql.Loc)
				}
			}
		})
	}
}

func TestParseRefuses(t *testing.T) {
	for _, raw := range []string{
		"",
		"sqlite:",
		"sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)",
		"sqlite:idp.db?_txlock=deferred",
		"sqlite:file:idp.db?mode=memory",
		"sqlite::memory:",
		"sqlserver://db/idp",
		"oracle://idp:s3cret@db/idp",
		"mysql://idp:s3cret@db",
		"mysql://idp:s3cret@db/",
		"mysql://idp:s3cret@db/idp?tls=s3cret",
		"postgres://idp:s3cret@db/idp?TimeZone=Europe/Berlin",
		"postgresql://idp:s3cret@db/idp?sslmode=disable&timezone=UTC",
		"postgres://idp:s3cret@db/idp?time_zone=UTC",
		"mysql://idp:s3cret@db/idp?character_set_client=gbk",
		// The driver sends unknown parameters verbatim as SET name = value: a value can carry more.
		"mysql://idp:s3cret@db/idp?autocommit=1,character_set_client=gbk",
		"mysql://idp:s3cret@db/idp?autocommit=1,NAMES%20gbk",
		"://idp:s3cret@db/idp",
		"idp:s3cret@tcp(db:3306)/idp",
	} {
		t.Run(raw, func(t *testing.T) {
			_, err := Parse(raw)
			if err == nil {
				t.Fatal("accepted")
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error echoes the password: %v", err)
			}
		})
	}
}

func TestOpenCapsPool(t *testing.T) {
	target, err := Parse("sqlite:" + t.TempDir() + "/idp.db")
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := Open(target, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if n := sqlDB.Stats().MaxOpenConnections; n != 16 {
		t.Errorf("MaxOpenConnections %d, want 16", n)
	}
}

func TestOpenLogsWithoutPassword(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	target, err := Parse("postgres://idp:s3cret@127.0.0.1:1/idp?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(target, log); err == nil {
		t.Fatal("connected to port 1")
	} else if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error contains the password: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"dialect=postgres", "host=127.0.0.1:1", "name=idp"} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q lacks %q", out, want)
		}
	}
	if strings.Contains(out, "s3cret") {
		t.Errorf("log contains the password: %s", out)
	}
}

func TestKey(t *testing.T) {
	pairs := [][2]string{
		{"Straße", "STRASSE"},
		{"ß", "ẞ"},
		{"ΣΊΣΥΦΟΣ", "σίσυφος"},
		{"ς", "σ"},
		{"é", "é"}, // composed vs decomposed é
		{"Alice", "aLiCe"},
	}
	for _, p := range pairs {
		if a, b := Key(p[0]), Key(p[1]); a != b {
			t.Errorf("Key(%q) = %q, Key(%q) = %q", p[0], a, p[1], b)
		}
	}
	for _, p := range [][2]string{{"rené", "rene"}, {"abc", "abc "}} {
		if Key(p[0]) == Key(p[1]) {
			t.Errorf("Key(%q) == Key(%q)", p[0], p[1])
		}
	}
}
