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
// skip; `development/dev test` and CI set it.
package dbtest

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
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

// Each runs fn as the subtests sqlite, postgres and mysql, each on its own fresh database.
func Each(t *testing.T, fn func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	for _, dialect := range migrations.Dialects {
		t.Run(dialect, func(t *testing.T) {
			fn(t, fresh(t, dialect))
		})
	}
}

// EachUpTo runs fn like Each, but on a database migrated only up to version, so that a test can
// insert rows in an older schema and then apply the rest with db.Migrate. Its provider holds the
// Go migrations too, so "up to version" includes the Go steps below it.
func EachUpTo(t *testing.T, version int64, fn func(t *testing.T, db *gorm.DB)) {
	t.Helper()
	for _, dialect := range migrations.Dialects {
		t.Run(dialect, func(t *testing.T) {
			gdb := empty(t, dialect)
			fsys, err := migrations.FS(dialect)
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := gdb.DB()
			if err != nil {
				t.Fatal(err)
			}
			d := map[string]goose.Dialect{"sqlite": goose.DialectSQLite3, "postgres": goose.DialectPostgres, "mysql": goose.DialectMySQL}[dialect]
			p, err := goose.NewProvider(d, sqlDB, fsys, goose.WithGoMigrations(migrations.Go(gdb)...))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.UpTo(context.Background(), version); err != nil {
				t.Fatal(err)
			}
			fn(t, gdb)
		})
	}
}

// fresh returns a fresh, migrated database of one dialect, removed when the test ends. It
// skips (or fails, per IDP_TEST_REQUIRE) when the dialect's server is not configured.
func fresh(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	gdb := empty(t, dialect)
	if err := db.Migrate(context.Background(), gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

// empty returns a fresh database of one dialect without any migration, removed when the test
// ends; skipped (or failed) as fresh.
func empty(t *testing.T, dialect string) *gorm.DB {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	var raw string
	if dialect == "sqlite" {
		raw = "sqlite:" + filepath.Join(t.TempDir(), "test.db")
	} else {
		srv := servers[dialect]
		base := os.Getenv(srv.env)
		if base == "" {
			if slices.Contains(strings.Split(os.Getenv("IDP_TEST_REQUIRE"), ","), dialect) {
				t.Fatalf("%s is not set, but IDP_TEST_REQUIRE requires %s", srv.env, dialect)
			}
			t.Skipf("%s not set", srv.env)
		}
		admin := open(t, base, log)
		name := "idp_t_" + strings.ToLower(rand.Text()[:12])
		exec(t, admin, fmt.Sprintf(srv.create, name))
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
		raw = u.String()
	}
	gdb := open(t, raw, log)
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
