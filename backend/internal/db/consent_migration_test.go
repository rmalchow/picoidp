package db_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

const consentFile = "00008_consent.sql"

// implicitConsent reads clients.implicit_consent of the row id.
func implicitConsent(t *testing.T, gdb *gorm.DB, id uuid.UUID) bool {
	t.Helper()
	var v bool
	if err := gdb.Raw("SELECT implicit_consent FROM clients WHERE id = ?", id).Row().Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// oldClient writes a client row as a binary from before 00008 would, naming no implicit_consent. Its
// id is the root folder's, the one directory object every database holds that is no client.
func oldClient(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	if err := gdb.Exec(`INSERT INTO clients (id, confidential, redirect_uris, post_logout_uris, grant_types, groups_format)
		VALUES (?, ?, '[]', '[]', 'authorization_code', 'name')`, directory.RootID, false).Error; err != nil {
		t.Fatal(err)
	}
}

// consentSchema is what 00008 leaves: the clients' column count and whether the table and its index exist.
func consentSchema(t *testing.T, gdb *gorm.DB) [3]int {
	t.Helper()
	m := gdb.Migrator()
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	return [3]int{columnCount(t, gdb), b(m.HasTable("consents")), b(m.HasIndex("consents", "consents_client"))}
}

// prefixOf is the dialect's migrations up to 00007 and the first n statements of 00008, as a failure
// after statement n leaves the database on MariaDB, where every DDL statement commits on its own.
func prefixOf(t *testing.T, dialect string, n int) fstest.MapFS {
	t.Helper()
	fsys := upTo(t, dialect, 8)
	head, body, _ := strings.Cut(string(fsys[consentFile].Data), "-- +goose Up\n")
	stmts := strings.SplitAfter(body, ";")
	fsys[consentFile] = &fstest.MapFile{Data: []byte(head + "-- +goose Up\n" + strings.Join(stmts[:n], ""))}
	return fsys
}

// TestConsentMigration: 00008 turns implicit consent on for the clients existing at that time and off
// for a row written later without the column; a deleted user or client takes its consents along; and
// on MariaDB and PostgreSQL, 00008 run again after a failure behind any of its statements ends in the
// same schema and the same values (client-consent tasks 1.4, design.md Decision 4).
func TestConsentMigration(t *testing.T) {
	dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dialect := gdb.Dialector.Name()
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 7), nil); err != nil {
			t.Fatal(err)
		}
		before := columnCount(t, gdb)
		if err := db.MigrateWith(ctx, gdb, upTo(t, dialect, 8), nil); err != nil {
			t.Fatal(err)
		}
		if !implicitConsent(t, gdb, directory.AdminClientID) {
			t.Error("client existing before 00008 is not implicit")
		}
		if want := [3]int{before + 1, 1, 1}; consentSchema(t, gdb) != want {
			t.Errorf("schema %v, want %v", consentSchema(t, gdb), want)
		}
		oldClient(t, gdb)
		if implicitConsent(t, gdb, directory.RootID) {
			t.Error("client written after 00008 without the column is implicit")
		}
		if err := gdb.Exec("DELETE FROM clients WHERE id = ?", directory.RootID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}
		checkConsentCascade(t, gdb)
	})
}

// TestConsentMigrationRerun: the rerun after each statement of 00008 (MariaDB, PostgreSQL; SQLite's DDL
// is transactional). A client written between the failure and the rerun by a binary from before keeps
// what the schema gave it then: off once the default has been turned off.
func TestConsentMigrationRerun(t *testing.T) {
	for n := 1; n <= 4; n++ {
		dbtest.EachEmpty(t, func(t *testing.T, gdb *gorm.DB) {
			ctx := context.Background()
			dialect := gdb.Dialector.Name()
			if dialect == "sqlite" {
				t.Skip("transactional DDL: no partial run")
			}
			if err := db.MigrateWith(ctx, gdb, prefixOf(t, dialect, n), nil); err != nil {
				t.Fatalf("first %d statements: %v", n, err)
			}
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 8").Error; err != nil {
				t.Fatal(err)
			}
			between := n >= 2 // the default is off from the second statement on
			if between {
				oldClient(t, gdb)
			}
			full := upTo(t, dialect, 8)
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00008 run again after statement %d: %v", n, err)
			}
			want := consentSchema(t, gdb)
			if !implicitConsent(t, gdb, directory.AdminClientID) {
				t.Errorf("after statement %d: existing client not implicit", n)
			}
			if between && implicitConsent(t, gdb, directory.RootID) {
				t.Errorf("after statement %d: client written in between turned implicit", n)
			}
			// A second rerun from the complete state changes nothing either.
			if err := gdb.Exec("DELETE FROM goose_db_version WHERE version_id = 8").Error; err != nil {
				t.Fatal(err)
			}
			if err := db.MigrateWith(ctx, gdb, full, nil); err != nil {
				t.Fatalf("00008 run a third time: %v", err)
			}
			if got := consentSchema(t, gdb); got != want || want[1] != 1 || want[2] != 1 {
				t.Errorf("after statement %d: schema %v, then %v", n, want, got)
			}
		})
	}
}

// checkConsentCascade: a consent row goes with its user and with its client.
func checkConsentCascade(t *testing.T, gdb *gorm.DB) {
	t.Helper()
	ctx := context.Background()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	u1, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "rita", Email: "rita@example.org", Enabled: true})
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
