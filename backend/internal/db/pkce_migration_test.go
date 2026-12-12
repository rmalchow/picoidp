package db_test

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// requirePKCE reads clients.require_pkce of the built-in admin client, the row every database holds
// since 00001.
func requirePKCE(t *testing.T, gdb *gorm.DB) bool {
	t.Helper()
	var v bool
	if err := gdb.Raw("SELECT require_pkce FROM clients WHERE id = ?", directory.AdminClientID).Row().Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestRequirePKCEMigration: 00014 gives an existing client require_pkce true, false round-trips on
// every dialect, and on MariaDB and PostgreSQL a 00014 run again leaves the schema of one run
// (oidc-conformance tasks 1.1).
func TestRequirePKCEMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 13), nil); err != nil {
			t.Fatal(err)
		}
		before := columnCount(t, gdb)
		full := upTo(t, dialect, 14)
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatal(err)
		}
		if !requirePKCE(t, gdb) {
			t.Error("existing client does not require PKCE after 00014")
		}
		after := columnCount(t, gdb)
		if after != before+1 {
			t.Errorf("columns %d after 00014, want %d", after, before+1)
		}
		if dialect != "sqlite" {
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 14").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00014 run again: %v", err)
			}
			if n := columnCount(t, gdb); n != after {
				t.Errorf("columns %d after a rerun, want %d", n, after)
			}
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		if err := gdb.Exec("UPDATE clients SET require_pkce = ? WHERE id = ?", false, directory.AdminClientID).Error; err != nil {
			t.Fatal(err)
		}
		if requirePKCE(t, gdb) {
			t.Error("false not read back")
		}
	})
}
