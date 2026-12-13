package db_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// fixture holds a no-op 00016 (a version every migrated database has applied) and 09002 up to
// 0900n; each later one creates a table, so applying one twice fails. The 900x versions lie above
// every real migration, which dbtest has already applied.
func fixture(n int) fstest.MapFS {
	fsys := fstest.MapFS{"00016_init.sql": {Data: []byte("-- +goose Up\nSELECT 1;\n")}}
	names := []string{"", "", "09002_a.sql", "09003_b.sql"}
	tables := []string{"", "", "fixture_a", "fixture_b"}
	for i := 2; i <= n; i++ {
		fsys[names[i]] = &fstest.MapFile{Data: []byte("-- +goose Up\nCREATE TABLE " + tables[i] + " (id INTEGER NOT NULL);\n")}
	}
	return fsys
}

func TestMigrateRefusesNewerSchema(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		if err := db.MigrateWith(ctx, gdb, fixture(3), nil); err != nil {
			t.Fatal(err)
		}
		err := db.MigrateWith(ctx, gdb, fixture(2), nil)
		if err == nil {
			t.Fatal("an older migration set accepted a newer schema")
		}
		if msg := err.Error(); !strings.Contains(msg, "version 9003") || !strings.Contains(msg, "up to 9002") {
			t.Errorf("message does not name both versions: %s", msg)
		}
		// The same set again is fine.
		if err := db.MigrateWith(ctx, gdb, fixture(3), nil); err != nil {
			t.Error(err)
		}
	})
}

func TestMigrateConcurrently(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		if gdb.Dialector.Name() == "sqlite" {
			t.Skip("SQLite takes no migration lock: one file on one host")
		}
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				if err := db.MigrateWith(context.Background(), gdb, fixture(3), nil); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		var applied int64
		if err := gdb.Table("goose_db_version").Where("version_id IN ?", []int64{9002, 9003}).Count(&applied).Error; err != nil {
			t.Fatal(err)
		}
		if applied != 2 {
			t.Errorf("migrations 2 and 3 recorded %d times, want 2", applied)
		}
	})
}

// TestMigrateRefusesOldSeries: a database of the series before 0.3.0 is refused with
// the message of object-query design.md Decision 8 and left as it is; one that applied only a
// version 1 without directory_objects is refused too.
func TestMigrateRefusesOldSeries(t *testing.T) {
	for _, newest := range []int64{29, 1} {
		dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
			ctx := context.Background()
			stmts := []string{
				"CREATE TABLE goose_db_version (id INTEGER NOT NULL, version_id BIGINT NOT NULL, is_applied BOOLEAN NOT NULL)",
				"CREATE TABLE folders (id CHAR(36) NOT NULL)",
			}
			for _, q := range stmts {
				if err := gdb.Exec(q).Error; err != nil {
					t.Fatal(err)
				}
			}
			for i, v := range []int64{0, 1, newest} {
				if err := gdb.Exec("INSERT INTO goose_db_version (id, version_id, is_applied) VALUES (?, ?, ?)", i+1, v, true).Error; err != nil {
					t.Fatal(err)
				}
			}
			err := db.Migrate(ctx, gdb)
			if err == nil {
				t.Fatal("an old-series database was accepted")
			}
			want := fmt.Sprintf("database was created by PicoIDP 0.2.x or earlier (schema version %d): this version starts a new schema and cannot upgrade it; recreate the database empty and start again (development: development/dev reset)", newest)
			if err.Error() != want {
				t.Errorf("message:\n got %s\nwant %s", err, want)
			}
			if gdb.Migrator().HasTable("directory_objects") {
				t.Error("the database was changed")
			}
			var n int64
			if err := gdb.Table("goose_db_version").Count(&n).Error; err != nil || n != 3 {
				t.Errorf("goose_db_version has %d rows (%v), want 3", n, err)
			}
		})
	}
}

// TestMigrateFresh: an empty database gets the baseline, and a second start changes nothing.
func TestMigrateFresh(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		for range 2 {
			if err := db.Migrate(ctx, gdb); err != nil {
				t.Fatal(err)
			}
		}
		var n int64
		if err := gdb.Table("directory_objects").Count(&n).Error; err != nil || n != 2 {
			t.Errorf("directory_objects has %d rows (%v), want the root and the admin client", n, err)
		}
	})
}

// TestMigrateRefusesBeforeBaseline: a database of this series not yet at the baseline's version
// (an older 0.3-0.7 release's) is refused before any migration runs and left as it is.
func TestMigrateRefusesBeforeBaseline(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		for _, q := range []string{
			"CREATE TABLE goose_db_version (id INTEGER NOT NULL, version_id BIGINT NOT NULL, is_applied BOOLEAN NOT NULL)",
			"CREATE TABLE directory_objects (id CHAR(36) NOT NULL)",
			"INSERT INTO goose_db_version (id, version_id, is_applied) VALUES (1, 0, TRUE), (2, 1, TRUE), (3, 14, TRUE)",
		} {
			if err := gdb.Exec(q).Error; err != nil {
				t.Fatal(err)
			}
		}
		err := db.Migrate(ctx, gdb)
		want := "database schema is at version 14, older than the last 0.7.x (version 15): upgrade to the newest 0.7.x first, start it once, then start this version"
		if err == nil || err.Error() != want {
			t.Fatalf("got %v, want %s", err, want)
		}
		if gdb.Migrator().HasTable("folders") {
			t.Error("the database was changed")
		}
	})
}

// TestMigrateFromBaseline: a database at the last 0.7.x (version 15 applied, as an old one records
// it) gets only the migrations after the baseline.
func TestMigrateFromBaseline(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		var versions []int64
		if err := gdb.Table("goose_db_version").Where("version_id > 0").Order("version_id").Pluck("version_id", &versions).Error; err != nil {
			t.Fatal(err)
		}
		if len(versions) == 0 || versions[0] != 15 {
			t.Errorf("applied %v, want the baseline 15 first", versions)
		}
		if gdb.Migrator().HasColumn("clients", "access_token_ttl") {
			t.Error("00016 not applied")
		}
	})
}
