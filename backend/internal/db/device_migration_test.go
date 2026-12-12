package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestDeviceMigration: 00013 makes device_authorizations with both code hashes unique and its rows
// going with their client; clients.grant_types holds all four grant types (MariaDB's column widened);
// and on MariaDB and PostgreSQL a 00013 run again ends in the same schema (device-code tasks 1.1, 6.1).
func TestDeviceMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		full := upTo(t, dialect, 13)
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatal(err)
		}
		if dialect != "sqlite" {
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 13").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00013 run again: %v", err)
			}
		}
		if !gdb.Migrator().HasTable("device_authorizations") {
			t.Fatal("no device_authorizations")
		}
		all := strings.Join([]string{directory.GrantAuthorizationCode, directory.GrantRefreshToken, directory.GrantClientCredentials, directory.GrantDeviceCode}, " ")
		if err := gdb.Exec("UPDATE clients SET grant_types = ? WHERE id = ?", all, directory.AdminClientID).Error; err != nil {
			t.Fatalf("four grant types: %v", err)
		}
		var got string
		if err := gdb.Raw("SELECT grant_types FROM clients WHERE id = ?", directory.AdminClientID).Row().Scan(&got); err != nil || got != all {
			t.Errorf("grant types %q, %v", got, err)
		}
		now := time.Now().UTC().Truncate(time.Second)
		insert := func(device, user string) error {
			return gdb.Exec(`INSERT INTO device_authorizations (id, client_id, device_code_hash, user_code_hash, scope, status, created_at, expires_at)
				VALUES (?, ?, ?, ?, 'openid', 'pending', ?, ?)`, uuid.Must(uuid.NewV7()), directory.AdminClientID,
				strings.Repeat(device, 64), strings.Repeat(user, 64), now, now.Add(10*time.Minute)).Error
		}
		if err := insert("a", "b"); err != nil {
			t.Fatal(err)
		}
		if insert("a", "c") == nil {
			t.Error("a second row with the same device code hash")
		}
		if insert("d", "b") == nil {
			t.Error("a second row with the same user code hash")
		}
		if err := gdb.Exec("DELETE FROM clients WHERE id = ?", directory.AdminClientID).Error; err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := gdb.Table("device_authorizations").Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%d rows left after their client went, %v", n, err)
		}
	})
}
