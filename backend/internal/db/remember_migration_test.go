package db_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// rememberedRow writes a remembered sign-in of user with challenges; it returns its id.
func rememberedRow(t *testing.T, gdb *gorm.DB, user uuid.UUID, at time.Time, factors string) (uuid.UUID, error) {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	return id, gdb.Exec(`INSERT INTO remembered_sign_ins (id, user_id, amr, factors, auth_time, proved_at, public_key, created_at,
		last_used_at, expires_at, ip, user_agent, device_hash) VALUES (?, ?, 'pwd', ?, ?, NULL, ?, ?, ?, ?, '192.0.2.1', 'test', ?)`,
		id, user, factors, at, []byte{0x30, 0x59, 0x01}, at, at, at.Add(auth.RememberTTL), strings.Repeat("d", 64)).Error
}

func challengeRow(t *testing.T, gdb *gorm.DB, remembered uuid.UUID, hash string, at time.Time) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO remember_challenges (challenge_hash, remembered_id, return_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?)`, hash, remembered, hexHash("/profile/"), at, at.Add(auth.ChallengeTTL)).Error; err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, gdb *gorm.DB, table string) int64 {
	t.Helper()
	var n int64
	if err := gdb.Table(table).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// checkRemembered checks 00006's tables on every dialect (remember-me tasks 1.4): times round-trip
// to the microsecond, empty factors are refused, a removed user takes its remembered sign-ins, a removed
// remembered sign-in its challenges.
func checkRemembered(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{
		Username: "rita", Email: "rita@example.org", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	at := db.UTC(time.Date(2026, 12, 9, 10, 11, 12, 123456000, time.UTC))
	id, err := rememberedRow(t, gdb, u.ID, at, "password totp")
	if err != nil {
		t.Fatal(err)
	}
	var row auth.Remembered
	if err := gdb.Where("id = ?", id).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if !row.AuthTime.Equal(at) || !row.ExpiresAt.Equal(at.Add(auth.RememberTTL)) || row.ProvedAt != nil || string(row.Factors) != "password totp" {
		t.Errorf("round trip: %+v", row)
	}
	if _, err := rememberedRow(t, gdb, u.ID, at, ""); err == nil {
		t.Error("factors '' stored")
	}
	challengeRow(t, gdb, id, strings.Repeat("a", 64), at)
	challengeRow(t, gdb, id, strings.Repeat("b", 64), at)
	other, err := rememberedRow(t, gdb, u.ID, at, "password")
	if err != nil {
		t.Fatal(err)
	}
	challengeRow(t, gdb, other, strings.Repeat("c", 64), at)
	if err := gdb.Exec("DELETE FROM remembered_sign_ins WHERE id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if n := count(t, gdb, "remember_challenges"); n != 1 {
		t.Errorf("%d challenges after the row went, want 1", n)
	}
	if err := gdb.Exec("DELETE FROM users WHERE id = ?", u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if n, c := count(t, gdb, "remembered_sign_ins"), count(t, gdb, "remember_challenges"); n != 0 || c != 0 {
		t.Errorf("after the user went: %d rows, %d challenges", n, c)
	}
}

func TestRememberedStore(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		if err := db.Migrate(context.Background(), gdb); err != nil {
			t.Fatal(err)
		}
		checkRemembered(t, gdb)
	})
}

// TestRememberedMigrationRerun: on MariaDB and PostgreSQL a 00006 that runs again after a failure
// half way (remember_challenges missing, the version not recorded) ends as a clean run
// (remember-me tasks 1.5). SQLite runs each migration in a transaction.
func TestRememberedMigrationRerun(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		dialect := gdb.Dialector.Name()
		if dialect == "sqlite" {
			t.Skip("SQLite migrations are transactional")
		}
		ctx := context.Background()
		full := upTo(t, dialect, 6)
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatal(err)
		}
		for _, st := range []string{"DROP TABLE remember_challenges", "DELETE FROM goose_db_version WHERE version_id = 6"} {
			if err := gdb.Exec(st).Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatalf("00006 after a failure half way: %v", err)
		}
		if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 6").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatalf("00006 run again: %v", err)
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		checkRemembered(t, gdb)
	})
}

// TestKnownBrowserMigration: 00010 deletes every remembered sign-in made before it and their
// challenges, refuses a row without a device hash, and its known_networks go with their user, one
// row per user and hash (known-browser tasks 2.1). On MariaDB and PostgreSQL it runs again cleanly.
func TestKnownBrowserMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 9), nil); err != nil {
			t.Fatal(err)
		}
		dir := directory.New(gdb, slog.New(slog.DiscardHandler))
		u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{
			Username: "rita", Email: "rita@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		at := db.UTC(time.Date(2026, 12, 9, 10, 11, 12, 0, time.UTC))
		old := uuid.Must(uuid.NewV7())
		if err := gdb.Exec(`INSERT INTO remembered_sign_ins (id, user_id, amr, factors, auth_time, proved_at, public_key, created_at,
			last_used_at, expires_at, ip, user_agent) VALUES (?, ?, 'pwd', 'password', ?, NULL, ?, ?, ?, ?, '192.0.2.1', 'test')`,
			old, u.ID, at, []byte{0x30}, at, at, at.Add(time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
		challengeRow(t, gdb, old, strings.Repeat("a", 64), at)
		full := upTo(t, dialect, 10)
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatal(err)
		}
		if n, c := count(t, gdb, "remembered_sign_ins"), count(t, gdb, "remember_challenges"); n != 0 || c != 0 {
			t.Errorf("after 00010: %d rows, %d challenges", n, c)
		}
		if dialect != "sqlite" {
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 10").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00010 run again: %v", err)
			}
		}
		if err := gdb.Exec(`INSERT INTO remembered_sign_ins (id, user_id, amr, factors, auth_time, public_key, created_at,
			last_used_at, expires_at, ip, user_agent) VALUES (?, ?, 'pwd', 'password', ?, ?, ?, ?, ?, '192.0.2.1', 'test')`,
			uuid.Must(uuid.NewV7()), u.ID, at, []byte{0x30}, at, at, at.Add(time.Hour)).Error; err == nil && dialect != "sqlite" {
			t.Error("a row without a device hash stored")
		}
		net := func() error {
			return gdb.Exec("INSERT INTO known_networks (user_id, network_hash, last_used_at) VALUES (?, ?, ?)", u.ID, strings.Repeat("e", 64), at).Error
		}
		if err := net(); err != nil {
			t.Fatal(err)
		}
		if err := net(); err == nil {
			t.Error("a second row for the same user and hash")
		}
		if err := gdb.Exec("DELETE FROM users WHERE id = ?", u.ID).Error; err != nil {
			t.Fatal(err)
		}
		if n := count(t, gdb, "known_networks"); n != 0 {
			t.Errorf("%d networks after the user went", n)
		}
	})
}
