package db_test

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// askEveryTime reads clients.ask_every_time of the built-in admin client, the row every database
// holds since 00001.
func askEveryTime(t *testing.T, gdb *gorm.DB) bool {
	t.Helper()
	var v bool
	if err := gdb.Raw("SELECT ask_every_time FROM clients WHERE id = ?", directory.AdminClientID).Row().Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func columnCount(t *testing.T, gdb *gorm.DB) int {
	t.Helper()
	cols, err := gdb.Migrator().ColumnTypes("clients")
	if err != nil {
		t.Fatal(err)
	}
	return len(cols)
}

// TestAskEveryTimeMigration: 00007 gives an existing client ask_every_time false, true round-trips
// on every dialect, and on MariaDB and PostgreSQL a 00007 run again leaves the schema of one run
// (account-choice tasks 1.4).
func TestAskEveryTimeMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 6), nil); err != nil {
			t.Fatal(err)
		}
		before := columnCount(t, gdb)
		full := upTo(t, dialect, 7)
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatal(err)
		}
		if askEveryTime(t, gdb) {
			t.Error("existing client asks every time after 00007")
		}
		after := columnCount(t, gdb)
		if after != before+1 {
			t.Errorf("columns %d after 00007, want %d", after, before+1)
		}
		if dialect != "sqlite" {
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 7").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00007 run again: %v", err)
			}
			if n := columnCount(t, gdb); n != after {
				t.Errorf("columns %d after a rerun, want %d", n, after)
			}
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		if err := gdb.Exec("UPDATE clients SET ask_every_time = ? WHERE id = ?", true, directory.AdminClientID).Error; err != nil {
			t.Fatal(err)
		}
		if !askEveryTime(t, gdb) {
			t.Error("true not read back")
		}
	})
}
