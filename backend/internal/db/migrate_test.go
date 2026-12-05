package db_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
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
		if err := db.MigrateWith(ctx, gdb, fixture(3), nil); err != nil {
			t.Fatal(err)
		}
		err := db.MigrateWith(ctx, gdb, fixture(2), nil)
		if err == nil {
			t.Fatal("an older migration set accepted a newer schema")
		}
		if msg := err.Error(); !strings.Contains(msg, "version 9003") || !strings.Contains(msg, "up to 9002") {
			t.Errorf("message does not name both versions: %s", msg)
		}
		// The same set again is fine.
		if err := db.MigrateWith(ctx, gdb, fixture(3), nil); err != nil {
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
				if err := db.MigrateWith(context.Background(), gdb, fixture(3), nil); err != nil {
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

		if err := db.Migrate(ctx, gdb); err != nil {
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

// v9 holds the helpers that write rows into a database at version 9, where a membership's member
// is a user or a group.
type v9 struct {
	t   *testing.T
	gdb *gorm.DB
	now time.Time
}

const rootFolder = "00000000-0000-0000-0000-000000000001"

func (v v9) exec(q string, args ...any) {
	v.t.Helper()
	if err := v.gdb.Exec(q, args...).Error; err != nil {
		v.t.Fatalf("%s: %v", q, err)
	}
}

func (v v9) group(name string) string {
	id := uuid.Must(uuid.NewV7()).String()
	v.exec(`INSERT INTO user_groups (id, folder_id, name, name_key, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, '', ?, ?)`, id, rootFolder, name, name, v.now, v.now)
	return id
}

func (v v9) user(name string) string {
	id := uuid.Must(uuid.NewV7()).String()
	v.exec(`INSERT INTO users (id, folder_id, username, username_key, email, email_key, display_name, given_name,
		family_name, enabled, expires_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, '', '', '', ?, NULL, ?, ?)`,
		id, rootFolder, name, name, name+"@example.org", name+"@example.org", true, v.now, v.now)
	return id
}

// member puts a user (col "member_user_id") or a group (col "member_group_id") into group g.
func (v v9) member(g, col, m string, exp *time.Time, note string) {
	v.exec(`INSERT INTO memberships (id, group_id, `+col+`, expires_at, note, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, uuid.Must(uuid.NewV7()).String(), g, m, exp, note, v.now, v.now)
}

func gooseDialect(name string) goose.Dialect {
	return map[string]goose.Dialect{"sqlite": goose.DialectSQLite3, "postgres": goose.DialectPostgres, "mysql": goose.DialectMySQL}[name]
}

// TestMigrationFlatten runs migrations 10 (flatten.go) and 11 on design Decision 8's cases of
// flat-groups: every rule of the flattening, then the schema without member_group_id.
func TestMigrationFlatten(t *testing.T) {
	dbtest.EachUpTo(t, 9, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		now := time.Now().UTC().Truncate(time.Microsecond)
		v := v9{t, gdb, now}
		in := func(days int) *time.Time { x := now.Add(time.Duration(days) * 24 * time.Hour); return &x }
		const U, G = "member_user_id", "member_group_id"

		names := map[string]string{} // id → name, users and groups
		gr := func(n string) string { id := v.group(n); names[strings.ToLower(id)] = n; return id }
		us := func(n string) string { id := v.user(n); names[strings.ToLower(id)] = n; return id }
		alice, bob, carol, dave, erin, frank, grace := us("alice"), us("bob"), us("carol"), us("dave"), us("erin"), us("frank"), us("grace")
		heidi, ivan, judy, mallory, niaj := us("heidi"), us("ivan"), us("judy"), us("mallory"), us("niaj")

		// Two nestings into staff-all.
		staffAll, engineering, sales := gr("staff-all"), gr("engineering"), gr("sales")
		v.member(engineering, U, alice, nil, "")
		v.member(engineering, U, bob, nil, "")
		v.member(sales, U, carol, nil, "")
		v.member(staffAll, G, engineering, nil, "")
		v.member(staffAll, G, sales, nil, "")
		// wiki-editors ← eng-admins, alice until +30d there; niaj's row expired (contributes nothing).
		wiki, engAdmins := gr("wiki-editors"), gr("eng-admins")
		v.member(engAdmins, U, alice, in(30), "on-call rotation")
		v.member(engAdmins, U, bob, nil, "")
		v.member(engAdmins, U, niaj, in(-1), "")
		v.member(wiki, G, engAdmins, nil, "")
		// Three levels a ← b ← c ∋ dave, expiries on two rows: the earliest wins.
		a, b, c := gr("a"), gr("b"), gr("c")
		v.member(c, U, dave, in(90), "")
		v.member(b, G, c, nil, "")
		v.member(a, G, b, in(60), "")
		// Two paths, the later one wins; two equal paths, the name_key-first one is named (q2 is
		// created first, so id order disagrees with name order).
		latest, p1, q1 := gr("latest"), gr("p1"), gr("q1")
		v.member(p1, U, erin, nil, "")
		v.member(q1, U, erin, nil, "")
		v.member(latest, G, p1, in(30), "")
		v.member(latest, G, q1, nil, "")
		tie, q2, p2 := gr("tie"), gr("q2"), gr("p2")
		v.member(q2, U, frank, nil, "")
		v.member(p2, U, frank, nil, "")
		v.member(tie, G, q2, nil, "")
		v.member(tie, G, p2, nil, "")
		// A stored cycle x ← y ← x.
		x, y := gr("x"), gr("y")
		v.member(y, U, grace, nil, "")
		v.member(x, G, y, nil, "")
		v.member(y, G, x, nil, "")
		// Own rows in the outer group: earlier (renewed), without expiry (untouched), expired
		// yesterday (renewed, no insert).
		renew, eng2 := gr("renew"), gr("eng2")
		v.member(eng2, U, heidi, in(60), "")
		v.member(eng2, U, ivan, in(60), "")
		v.member(eng2, U, judy, nil, "")
		v.member(renew, U, heidi, in(10), "pilot")
		v.member(renew, U, ivan, nil, "permanent")
		v.member(renew, U, judy, in(-1), "old")
		v.member(renew, G, eng2, nil, "")
		// An expired nesting row contributes nothing and is deleted.
		stale, old := gr("stale"), gr("old")
		v.member(old, U, mallory, nil, "")
		v.member(stale, G, old, in(-1), "")

		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}

		type row struct {
			exp  *time.Time
			note string
		}
		from := func(g string) string { return "flattened from nested group " + g }
		want := map[string]row{
			"engineering alice": {nil, ""}, "engineering bob": {nil, ""}, "sales carol": {nil, ""},
			"eng-admins alice": {in(30), "on-call rotation"}, "eng-admins bob": {nil, ""}, "eng-admins niaj": {in(-1), ""},
			"c dave": {in(90), ""}, "p1 erin": {nil, ""}, "q1 erin": {nil, ""}, "q2 frank": {nil, ""}, "p2 frank": {nil, ""},
			"y grace": {nil, ""}, "eng2 heidi": {in(60), ""}, "eng2 ivan": {in(60), ""}, "eng2 judy": {nil, ""},
			"renew ivan": {nil, "permanent"}, "old mallory": {nil, ""},
			// Flattened.
			"staff-all alice": {nil, from("engineering")}, "staff-all bob": {nil, from("engineering")},
			"staff-all carol":    {nil, from("sales")},
			"wiki-editors alice": {in(30), from("eng-admins")}, "wiki-editors bob": {nil, from("eng-admins")},
			"a dave": {in(60), "flattened from nested groups b > c"}, "b dave": {in(90), from("c")},
			"latest erin": {nil, from("q1")}, "tie frank": {nil, from("p2")}, "x grace": {nil, from("y")},
			"renew heidi": {in(60), from("eng2")}, "renew judy": {nil, from("eng2")},
		}
		var got []struct {
			GroupID, MemberUserID string
			ExpiresAt             *time.Time
			Note                  string
		}
		if err := gdb.Raw(`SELECT group_id, member_user_id, expires_at, note FROM memberships`).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Errorf("%d rows, want %d", len(got), len(want))
		}
		for _, r := range got {
			k := names[strings.ToLower(r.GroupID)] + " " + names[strings.ToLower(r.MemberUserID)]
			w, ok := want[k]
			switch {
			case !ok:
				t.Errorf("unexpected row %s", k)
			case (w.exp == nil) != (r.ExpiresAt == nil) || (w.exp != nil && !w.exp.Equal(*r.ExpiresAt)) || w.note != r.Note:
				t.Errorf("%s: expires %v note %q, want %v %q", k, r.ExpiresAt, r.Note, w.exp, w.note)
			}
		}

		var events []struct {
			ActorID                       *string
			ActorName, Action, TargetKind string
			TargetID, RelatedID, Detail   string
		}
		if err := gdb.Raw(`SELECT actor_id, actor_name, action, target_kind, target_id, related_id, detail FROM audit_events`).Scan(&events).Error; err != nil {
			t.Fatal(err)
		}
		count := map[string]int{}
		for _, e := range events {
			count[e.Action]++
			if e.ActorID != nil || e.ActorName != "system" || e.TargetKind != "group" {
				t.Errorf("event %+v not by the system on a group", e)
			}
			var d struct {
				Group     struct{ Name string }
				Member    struct{ Kind, Name string }
				Reason    string
				Note      string
				ExpiresAt *time.Time `json:"expires_at"`
				Previous  *struct {
					ExpiresAt *time.Time `json:"expires_at"`
					Note      string
				}
			}
			if err := json.Unmarshal([]byte(e.Detail), &d); err != nil {
				t.Fatal(err)
			}
			k := names[strings.ToLower(e.TargetID)] + " " + names[strings.ToLower(e.RelatedID)]
			if d.Reason != "groups no longer nest" || d.Group.Name+" "+d.Member.Name != k {
				t.Errorf("%s %s: detail %s", e.Action, k, e.Detail)
			}
			switch {
			case e.Action == "membership.remove" && d.Member.Kind != "group",
				e.Action != "membership.remove" && d.Member.Kind != "user":
				t.Errorf("%s %s: member kind %q", e.Action, k, d.Member.Kind)
			case e.Action == "membership.update" && k == "renew heidi":
				if d.Previous == nil || d.Previous.Note != "pilot" || !d.Previous.ExpiresAt.Equal(*in(10)) || !d.ExpiresAt.Equal(*in(60)) {
					t.Errorf("renew heidi: detail %s", e.Detail)
				}
			case e.Action == "membership.update" && k == "renew judy":
				if d.Previous == nil || d.Previous.Note != "old" || d.ExpiresAt != nil {
					t.Errorf("renew judy: detail %s", e.Detail)
				}
			case e.Action == "membership.update":
				t.Errorf("unexpected update of %s", k)
			}
		}
		if want := map[string]int{"membership.add": 10, "membership.update": 2, "membership.remove": 13}; !maps.Equal(count, want) {
			t.Errorf("events %v, want %v", count, want)
		}

		if gdb.Migrator().HasColumn("memberships", "member_group_id") {
			t.Error("memberships.member_group_id still exists")
		}
		err := gdb.Exec(`INSERT INTO memberships (id, group_id, member_user_id, expires_at, note, created_at, updated_at)
			VALUES (?, ?, NULL, NULL, '', ?, ?)`, uuid.Must(uuid.NewV7()).String(), wiki, now, now).Error
		if err == nil {
			t.Error("a membership without a user was accepted")
		}
	})
}

// TestMigration00011Guard applies the SQL files without the Go step: 00011 refuses a nesting row
// instead of losing it. MariaDB's file is not transactional and must be re-runnable.
func TestMigration00011Guard(t *testing.T) {
	dbtest.EachUpTo(t, 9, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		v := v9{t, gdb, time.Now().UTC().Truncate(time.Microsecond)}
		outer, inner := v.group("outer"), v.group("inner")
		v.member(outer, "member_group_id", inner, nil, "")

		fsys, err := migrations.FS(gdb.Dialector.Name())
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := gdb.DB()
		if err != nil {
			t.Fatal(err)
		}
		up := func() error {
			p, err := goose.NewProvider(gooseDialect(gdb.Dialector.Name()), sqlDB, fsys)
			if err != nil {
				t.Fatal(err)
			}
			// Up to 11 only: the rerun below unrecords 11, which a later version would make an
			// out-of-order gap.
			_, err = p.UpTo(ctx, 11)
			return err
		}
		if err := up(); err == nil {
			t.Fatal("00011 applied over a nesting row")
		}
		var n int64
		if err := gdb.Raw(`SELECT COUNT(*) FROM memberships WHERE member_group_id IS NOT NULL`).Scan(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%d nesting rows left, want 1", n)
		}
		if gdb.Dialector.Name() != "mysql" {
			return
		}
		v.exec(`DELETE FROM memberships`)
		if err := up(); err != nil {
			t.Fatalf("rerun after the leftover copy: %v", err)
		}
		// A run interrupted after the swap, before goose recorded 11, runs again.
		v.exec(`DELETE FROM goose_db_version WHERE version_id = 11`)
		if err := up(); err != nil {
			t.Fatalf("rerun after the swap: %v", err)
		}
		if gdb.Migrator().HasColumn("memberships", "member_group_id") || gdb.Migrator().HasTable("memberships_nested") {
			t.Error("memberships not in its flat shape")
		}
	})
}

// TestMigration00019: existing audit events keep their target and get no client address; an
// event without a target can be inserted afterwards (sign-in-statistics design.md Decision 3).
func TestMigration00019(t *testing.T) {
	dbtest.EachUpTo(t, 18, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		root := "00000000-0000-0000-0000-000000000001"
		at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		exec := func(q string, args ...any) {
			t.Helper()
			if err := gdb.Exec(q, args...).Error; err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		old := uuid.Must(uuid.NewV7()).String()
		exec(`INSERT INTO audit_events (id, occurred_at, actor_id, actor_name, action, target_id, target_kind, related_id, detail)
			VALUES (?, ?, NULL, 'system', 'theme.update', ?, 'folder', NULL, '{}')`, old, at, root)

		if err := db.Migrate(ctx, gdb); err != nil {
			t.Fatal(err)
		}

		var got struct {
			TargetID, TargetKind string
			ClientAddr           *string
		}
		if err := gdb.Raw(`SELECT target_id, target_kind, client_addr FROM audit_events WHERE id = ?`, old).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if !strings.EqualFold(got.TargetID, root) || got.TargetKind != "folder" || got.ClientAddr != nil {
			t.Errorf("migrated row %+v", got)
		}
		exec(`INSERT INTO audit_events (id, occurred_at, actor_id, actor_name, action, target_id, target_kind, related_id, detail, client_addr)
			VALUES (?, ?, NULL, 'anonymous', 'signin.failure', NULL, NULL, NULL, '{"step":"password","reason":"unknown"}', '203.0.113.7')`,
			uuid.Must(uuid.NewV7()).String(), at)
		var n int64
		if err := gdb.Table("audit_events").Where("target_id IS NULL").Count(&n).Error; err != nil || n != 1 {
			t.Errorf("events without target: %d, %v", n, err)
		}
		if !gdb.Migrator().HasTable("event_counts") {
			t.Error("event_counts missing")
		}
	})
}
