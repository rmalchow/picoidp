package db_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/migrations"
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

// TestMigration00009 moves design Decision 3's five clients of client-admission from the
// open/restricted flag and client_groups to client_principals.
func TestMigration00009(t *testing.T) {
	dbtest.EachUpTo(t, 8, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		root := "00000000-0000-0000-0000-000000000001"
		at := func(day int) time.Time { return time.Date(2026, 11, day, 9, 0, 0, 0, time.UTC) }
		id := func() string { return uuid.Must(uuid.NewV7()).String() }
		exec := func(q string, args ...any) {
			t.Helper()
			if err := gdb.Exec(q, args...).Error; err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		group := func(name string) string {
			g := id()
			exec(`INSERT INTO user_groups (id, folder_id, name, name_key, description, created_at, updated_at)
				VALUES (?, ?, ?, ?, '', ?, ?)`, g, root, name, name, at(1), at(1))
			return g
		}
		client := func(slug string, restricted bool, day int) string {
			c := id()
			exec(`INSERT INTO clients (id, folder_id, slug, name, confidential, secret_hash, restricted,
				redirect_uris, post_logout_uris, grant_types, launch_url, groups_claim, groups_format, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, NULL, ?, '[]', '[]', 'client_credentials', '', 'client', 'name', ?, ?)`,
				c, root, slug, slug, true, restricted, at(day), at(day))
			return c
		}
		admit := func(c, g string, day int) {
			exec(`INSERT INTO client_groups (id, client_id, group_id, created_at) VALUES (?, ?, ?, ?)`, id(), c, g, at(day))
		}
		editors, ops := group("wiki-editors"), group("ops")
		wiki, crm, devRP, grafana := client("wiki", true, 2), client("crm", true, 3), client("dev-rp", false, 4), client("grafana", false, 5)
		admit(wiki, editors, 10)
		admit(grafana, ops, 11)

		fsys, err := migrations.FS(gdb.Dialector.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Migrate(ctx, gdb, fsys); err != nil {
			t.Fatal(err)
		}

		var got []struct {
			ClientID, PrincipalID, PrincipalKind string
			CreatedAt                            time.Time
		}
		if err := gdb.Raw(`SELECT client_id, principal_id, principal_kind, created_at FROM client_principals`).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		// The "After" table; crm (restricted, no groups) and the reserved idp-admin row have no rows.
		want := map[string]time.Time{
			wiki + " " + editors + " group":  at(10),
			devRP + " " + root + " folder":   at(4),
			grafana + " " + ops + " group":   at(11),
			grafana + " " + root + " folder": at(5),
		}
		if len(got) != len(want) {
			t.Errorf("rows: %+v", got)
		}
		for _, r := range got {
			k := strings.ToLower(r.ClientID + " " + r.PrincipalID + " " + r.PrincipalKind)
			if w, ok := want[k]; !ok || !w.Equal(r.CreatedAt) {
				t.Errorf("unexpected row %+v", r)
			}
		}
		_ = crm
		if gdb.Migrator().HasColumn("clients", "restricted") {
			t.Error("clients.restricted still exists")
		}
		if gdb.Migrator().HasTable("client_groups") {
			t.Error("client_groups still exists")
		}
	})
}
