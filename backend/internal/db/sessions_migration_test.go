package db_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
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
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

type nomail struct{}

func (nomail) Go(job func(context.Context))             { job(context.Background()) }
func (nomail) Send(context.Context, mail.Message) error { return nil }

func hexHash(v string) string {
	h := sha256.Sum256([]byte(v))
	return hex.EncodeToString(h[:])
}

// sessionsBefore is the state 00005 migrates: alice's three sessions as 00004 stored them, the
// grants made in them, and the admin session's cookie.
type sessionsBefore struct {
	alice                      directory.User
	wiki                       directory.Client
	plain, wikiOnly, adminLast uuid.UUID // no grant; a wiki grant; a wiki grant, then an admin one
	adminCookie                string
}

// seedSessions writes the sessions and grants into a database at migration 00004.
func seedSessions(t *testing.T, gdb *gorm.DB) sessionsBefore {
	t.Helper()
	ctx := context.Background()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	var b sessionsBefore
	var err error
	if b.alice, err = dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{
		Username: "alice", Email: "alice@example.org", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	// The directory writes the current schema's client row; at 00004 it has no ask_every_time
	// (00007), no implicit_consent (00008) and no require_pkce (00014), so the seed leaves those
	// columns out.
	omit := "test:omit-ask-every-time"
	if err := gdb.Callback().Create().Before("gorm:create").Register(omit, func(tx *gorm.DB) {
		if tx.Statement.Table == "clients" {
			tx.Statement.Omits = append(tx.Statement.Omits, "ask_every_time", "implicit_consent", "require_pkce")
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gdb.Callback().Create().Remove(omit) }()
	if b.wiki, _, err = dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{
		Slug: "wiki", Name: "Wiki", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://wiki.example.org/cb"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	session := func(token string) uuid.UUID {
		id := uuid.Must(uuid.NewV7())
		if err := gdb.Exec(`INSERT INTO sessions (id, token_hash, user_id, auth_time, amr, last_seen_at, expires_at, ip, user_agent, factors)
			VALUES (?, ?, ?, ?, 'pwd', ?, ?, '', '', 'password')`, id, hexHash(token), b.alice.ID, now, now, now.Add(24*time.Hour)).Error; err != nil {
			t.Fatal(err)
		}
		return id
	}
	grantIn := func(sess, client uuid.UUID, updated time.Time, refresh string) {
		id := uuid.Must(uuid.NewV7())
		if refresh != "" {
			buf := make([]byte, 48)
			copy(buf, id[:])
			_, _ = rand.Read(buf[16:])
			refresh = base64.RawURLEncoding.EncodeToString(buf)
		}
		var rh *string
		if refresh != "" {
			h := hexHash(refresh)
			rh = &h
		}
		if err := gdb.Exec(`INSERT INTO grants (id, client_id, user_id, session_id, scope, nonce, redirect_uri, code_challenge, code_hash,
			code_used_at, refresh_hash, auth_time, amr, expires_at, max_expires_at, created_at, updated_at, factors)
			VALUES (?, ?, ?, ?, 'openid', '', '', '', ?, ?, ?, ?, 'pwd', ?, ?, ?, ?, 'password')`,
			id, client, b.alice.ID, sess, hexHash(id.String()), updated, rh, now, now.Add(time.Hour), now.Add(8*time.Hour), updated, updated).Error; err != nil {
			t.Fatal(err)
		}
		if refresh != "" {
			b.adminCookie = refresh
		}
	}
	b.plain = session("plain")
	b.wikiOnly = session("wiki-only")
	grantIn(b.wikiOnly, b.wiki.ID, now.Add(-time.Minute), "")
	b.adminLast = session("admin-last")
	grantIn(b.adminLast, b.wiki.ID, now.Add(-2*time.Minute), "")
	grantIn(b.adminLast, directory.AdminClientID, now.Add(-time.Second), "admin")
	return b
}

// checkSessionsAfter checks the rows and constraints 00005 leaves (per-app-sign-ins tasks 1.4).
func checkSessionsAfter(t *testing.T, gdb *gorm.DB, b sessionsBefore) {
	t.Helper()
	for id, want := range map[uuid.UUID]string{
		b.plain: auth.AppProfile, b.wikiOnly: b.wiki.ID.String(), b.adminLast: directory.AdminClientID.String(),
	} {
		var s auth.Session
		if err := gdb.Where("id = ?", id).Take(&s).Error; err != nil {
			t.Fatal(err)
		}
		if s.App != want {
			t.Errorf("session %s: app %q, want %q", id, s.App, want)
		}
		if id == b.plain && s.TokenHash != hexHash("plain") {
			t.Errorf("token_hash not kept: %s", s.TokenHash)
		}
	}
	// One browser token, two applications: accepted; the same pair again: refused.
	now := time.Now().UTC().Truncate(time.Second)
	row := func(app, factors string) error {
		return gdb.Create(&auth.Session{ID: uuid.Must(uuid.NewV7()), TokenHash: hexHash("plain"), UserID: b.alice.ID, AuthTime: now,
			AMR: "pwd", LastSeenAt: now, ExpiresAt: now.Add(time.Hour), Factors: directory.Factors(factors), App: app}).Error
	}
	if err := row(b.wiki.ID.String(), "password"); err != nil {
		t.Errorf("the same token for another application: %v", err)
	}
	if err := row(b.wiki.ID.String(), "password"); err == nil {
		t.Error("the same token and application twice accepted")
	}
	if err := row("other", ""); err == nil {
		t.Error("factors '' accepted")
	}
}

// adminAnchored checks that the admin session made before the upgrade is still valid and anchored
// to the admin app's session.
func adminAnchored(t *testing.T, gdb *gorm.DB, b sessionsBefore) {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	dir := directory.New(gdb, log)
	keys := kek.New(bytes.Repeat([]byte("k"), 32))
	a := auth.New(gdb, dir, auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil), nomail{},
		auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: keys}, log)
	o := oidc.New(gdb, dir, a, keys, "https://www.idp.acmealias.org", "", log)
	as, _, err := o.AdminSession(ctx, b.adminCookie)
	if err != nil || as == nil || as.SessionID != b.adminLast {
		t.Fatalf("admin session after the upgrade: %+v %v", as, err)
	}
	var s auth.Session
	if err := gdb.Where("id = ?", as.SessionID).Take(&s).Error; err != nil || s.App != directory.AdminClientID.String() {
		t.Errorf("anchored to %q: %v", s.App, err)
	}
}

// TestSessionsMigration: 00005 gives each session its application, keeps the browser token, makes
// token_hash unique together with app, keeps CHECK (factors <> ”) on the SQLite rebuild, and an
// admin session made before stays valid (per-app-sign-ins tasks 1.4).
func TestSessionsMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		if err := db.MigrateWith(ctx, gdb, upTo(t, gdb.Dialector.Name(), 4), nil); err != nil {
			t.Fatal(err)
		}
		b := seedSessions(t, gdb)
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		adminAnchored(t, gdb, b)
		checkSessionsAfter(t, gdb, b)
		if gdb.Dialector.Name() == "sqlite" {
			var ddl string
			if err := gdb.Raw("SELECT sql FROM sqlite_master WHERE name = 'sessions'").Scan(&ddl).Error; err != nil || !strings.Contains(ddl, "CHECK (factors <> '')") {
				t.Errorf("rebuilt table: %s %v", ddl, err)
			}
			for _, idx := range []string{"sessions_user", "sessions_expiry"} {
				if !gdb.Migrator().HasIndex("sessions", idx) {
					t.Errorf("index %s lost", idx)
				}
			}
		}
	})
}

// TestSessionsMigrationRerun: on MariaDB and PostgreSQL a 00005 that runs again, as after a
// failure half way (every statement but the last committed), and once more after it completed,
// ends as a single clean run (per-app-sign-ins tasks 1.5). SQLite runs each migration in a
// transaction.
func TestSessionsMigrationRerun(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		dialect := gdb.Dialector.Name()
		if dialect == "sqlite" {
			t.Skip("SQLite migrations are transactional")
		}
		ctx := context.Background()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 4), nil); err != nil {
			t.Fatal(err)
		}
		b := seedSessions(t, gdb)
		full := upTo(t, dialect, 5)
		var src string
		for n, f := range full {
			if strings.HasPrefix(n, "00005_") {
				src = string(f.Data)
			}
		}
		_, body, _ := strings.Cut(src, "-- +goose Up\n")
		var stmts []string
		for _, st := range strings.Split(body, ";\n") {
			if st = strings.TrimSpace(st); st != "" {
				stmts = append(stmts, st)
			}
		}
		if len(stmts) < 3 {
			t.Fatalf("%d statements", len(stmts))
		}
		// The failure half way: all statements but the last committed, the version not recorded.
		for _, st := range stmts[:len(stmts)-1] {
			if err := gdb.Exec(st).Error; err != nil {
				t.Fatalf("%s: %v", st, err)
			}
		}
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatalf("00005 after a failure half way: %v", err)
		}
		// And once more over the complete run.
		if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 5").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
			t.Fatalf("00005 run again: %v", err)
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		adminAnchored(t, gdb, b)
		checkSessionsAfter(t, gdb, b)
	})
}
