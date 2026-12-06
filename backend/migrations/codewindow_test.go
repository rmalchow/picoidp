package migrations_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/migrations"
)

// TestOpenCodeWindows: version 29 opens the code window of users without a password and with an
// unverified address whose window is closed, and of nobody else.
func TestOpenCodeWindows(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dir := directory.New(gdb, slog.New(slog.NewTextHandler(io.Discard, nil)))
		mk := func(name string, hash any, verified bool) directory.User {
			u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := gdb.Table("users").Where("id = ?", u.ID).Updates(map[string]any{"password_hash": hash, "email_verified": verified, "code_window_until": nil}).Error; err != nil {
				t.Fatal(err)
			}
			return u
		}
		stuck, withPassword, verified := mk("stuck", nil, false), mk("pw", "$argon2id$x", false), mk("ok", nil, true)
		now := time.Now().UTC()
		if err := migrations.OpenCodeWindows(gdb, now); err != nil {
			t.Fatal(err)
		}
		window := func(u directory.User) *time.Time {
			var w struct{ CodeWindowUntil *time.Time }
			if err := gdb.Table("users").Select("code_window_until").Where("id = ?", u.ID).Take(&w).Error; err != nil {
				t.Fatal(err)
			}
			return w.CodeWindowUntil
		}
		if w := window(stuck); w == nil || w.Before(now.Add(7*24*time.Hour-time.Minute)) {
			t.Errorf("stuck: %v", w)
		}
		if w := window(withPassword); w != nil {
			t.Errorf("with a password: %v", w)
		}
		if w := window(verified); w != nil {
			t.Errorf("verified: %v", w)
		}
	})
}
