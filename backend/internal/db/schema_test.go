package db_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

// TestSchemaRules: on a database migrated from empty, the constraints and cascades the stores rely
// on hold on every dialect.
func TestSchemaRules(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		if err := db.Migrate(context.Background(), gdb); err != nil {
			t.Fatal(err)
		}
		checkRemembered(t, gdb)
		checkConsentCascade(t, gdb)
		if !implicitConsent(t, gdb, directory.AdminClientID) {
			t.Error("the built-in admin client is not implicit")
		}
	})
}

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

// checkRemembered checks the remembered sign-ins' tables on every dialect: times round-trip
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

// implicitConsent reads clients.implicit_consent of the row id.
func implicitConsent(t *testing.T, gdb *gorm.DB, id uuid.UUID) bool {
	t.Helper()
	var v bool
	if err := gdb.Raw("SELECT implicit_consent FROM clients WHERE id = ?", id).Row().Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// checkConsentCascade: a consent row goes with its user and with its client.
func checkConsentCascade(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	u1, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "tess", Email: "tess@example.org", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	u2, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "sam", Email: "sam@example.org", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{Slug: "notes", Name: "Notes",
		GrantTypes: []string{directory.GrantAuthorizationCode}, RedirectURIs: []string{"https://notes.example.org/cb"}})
	if err != nil {
		t.Fatal(err)
	}
	if implicitConsent(t, gdb, c.ID) {
		t.Error("client created by the directory is implicit")
	}
	at := db.UTC(time.Now())
	for _, u := range []uuid.UUID{u1.ID, u2.ID} {
		if err := gdb.Exec("INSERT INTO consents (user_id, client_id, scope, granted_at) VALUES (?, ?, 'openid', ?)", u, c.ID, at).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := gdb.Exec("INSERT INTO consents (user_id, client_id, scope, granted_at) VALUES (?, ?, 'openid', ?)", u1.ID, c.ID, at).Error; err == nil {
		t.Error("second consent of one user and client stored")
	}
	if err := dir.DeleteUser(ctx, directory.System, u1.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, gdb, "consents"); n != 1 {
		t.Errorf("%d consents after the user's deletion, want 1", n)
	}
	if err := dir.DeleteClient(ctx, directory.System, c.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, gdb, "consents"); n != 0 {
		t.Errorf("%d consents after the client's deletion, want 0", n)
	}
}

func hexHash(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}
