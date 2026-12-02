package db_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// fixture holds migrations 00001 (the same no-op as the real one) and 09002 up to 0900n; each
// later one creates a table, so applying one twice fails. The 900x versions lie above every real
// migration, which dbtest has already applied.
func fixture(n int) fstest.MapFS {
	fsys := fstest.MapFS{"00001_init.sql": {Data: []byte("-- +goose Up\nSELECT 1;\n")}}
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
		if err := db.Migrate(ctx, gdb, fixture(3)); err != nil {
			t.Fatal(err)
		}
		err := db.Migrate(ctx, gdb, fixture(2))
		if err == nil {
			t.Fatal("an older migration set accepted a newer schema")
		}
		if msg := err.Error(); !strings.Contains(msg, "version 9003") || !strings.Contains(msg, "up to 9002") {
			t.Errorf("message does not name both versions: %s", msg)
		}
		// The same set again is fine.
		if err := db.Migrate(ctx, gdb, fixture(3)); err != nil {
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
				if err := db.Migrate(context.Background(), gdb, fixture(3)); err != nil {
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
