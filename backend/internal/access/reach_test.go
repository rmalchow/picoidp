package access

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// found returns the ids Find gives the user for p under Allowed, every kind, inactive users
// included.
func (f *fixture) found(user uuid.UUID, p Permission, kinds ...string) []uuid.UUID {
	f.t.Helper()
	cond, err := f.s.Allowed(ctx, user, p, false)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []uuid.UUID
	for _, k := range kinds {
		page, err := f.dir.Find(ctx, directory.ObjectQuery{Kinds: []string{k}, Allowed: cond, Users: directory.UsersAll, Limit: 200})
		if err != nil {
			f.t.Fatal(err)
		}
		if int(page.Total) != len(page.Items) {
			f.t.Errorf("%s: total %d, %d items", k, page.Total, len(page.Items))
		}
		for _, it := range page.Items {
			out = append(out, it.ID)
		}
	}
	return out
}

var allKinds = []string{directory.KindFolder, directory.KindUser, directory.KindGroup, directory.KindClient}

func sorted(ids []uuid.UUID) []uuid.UUID {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

func TestReach(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		// Find agrees with Effective: every object, everywhere, filtered by read.
		agree := func(users ...directory.User) {
			t.Helper()
			var objs []directory.Item
			for _, k := range allKinds {
				page, err := f.dir.Find(ctx, directory.ObjectQuery{Kinds: []string{k}, Allowed: directory.Unrestricted(), Users: directory.UsersAll, Limit: 200})
				if err != nil {
					t.Fatal(err)
				}
				objs = append(objs, page.Items...)
			}
			paths := make([]string, len(objs))
			for i, o := range objs {
				paths[i] = o.Path
			}
			for _, u := range users {
				eff, err := f.s.Effective(ctx, u.ID, paths)
				if err != nil {
					t.Fatal(err)
				}
				var want []uuid.UUID
				for _, o := range objs {
					if eff[o.Path].Has(Read) {
						want = append(want, o.ID)
					}
				}
				if got := f.found(u.ID, Read, allKinds...); !slices.Equal(sorted(got), sorted(want)) {
					t.Errorf("%s: Find %d objects, Effective %d", u.Username, len(got), len(want))
				}
			}
		}

		// A delegated administrator: the folders above his targets, the way down only.
		f.grant(f.root, f.eng.ID, f.bob.ID, Write, true)
		f.grant(f.root, f.eng.ID, f.bob.ID, Credentials, true)
		if got := f.found(f.bob.ID, Read, directory.KindFolder); !slices.Equal(sorted(got), sorted([]uuid.UUID{directory.RootID, f.staff.ID, f.eng.ID})) {
			t.Errorf("bob's folders: %v", got)
		}
		if got := f.found(f.bob.ID, Read, directory.KindUser); !slices.Equal(sorted(got), sorted([]uuid.UUID{f.alice.ID, f.bob.ID})) {
			t.Errorf("bob's users: %v", got)
		}
		if got := f.found(f.bob.ID, Members, allKinds...); len(got) != 0 {
			t.Errorf("bob's members reach: %v", got)
		}

		// A non-recursive read on a folder: the folder, not its contents.
		f.grant(f.root, f.apps.ID, f.erin.ID, Read, false)
		if got := f.found(f.erin.ID, Read, allKinds...); !slices.Equal(sorted(got), sorted([]uuid.UUID{directory.RootID, f.apps.ID})) {
			t.Errorf("erin: %v", got)
		}

		// A folder as principal: everyone below staff reads tools.
		f.grant(f.root, f.tools.ID, f.staff.ID, Read, false)
		if got := f.found(f.alice.ID, Read, directory.KindFolder); !slices.Equal(sorted(got), sorted([]uuid.UUID{directory.RootID, f.apps.ID, f.tools.ID})) {
			t.Errorf("alice through staff: %v", got)
		}

		// An expired membership gives nothing; members through admin.
		if err := f.dir.AddMember(ctx, f.root, f.wiki, f.carol.ID, ptr(time.Now().Add(-time.Hour)), ""); err != nil {
			t.Fatal(err)
		}
		f.grant(f.root, f.apps.ID, f.wiki, Read, true)
		if got := f.found(f.carol.ID, Read, allKinds...); len(got) != 0 {
			t.Errorf("carol through an expired membership: %v", got)
		}
		f.grant(f.root, f.staff.ID, f.erin.ID, Admin, true)
		if got := f.found(f.erin.ID, Members, directory.KindGroup); !slices.Equal(got, []uuid.UUID{f.sales}) {
			t.Errorf("erin's groups with members: %v", got)
		}

		agree(f.alice, f.bob, f.carol, f.erin)
		if root, err := f.dir.User(ctx, f.root.ID); err != nil {
			t.Fatal(err)
		} else {
			agree(root)
		}
	})
}

func ptr[T any](v T) *T { return &v }

func TestStandsForAndEntriesOf(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		// alice in staff/eng, a member of wiki (apps) and, expired, of sales.
		if err := f.dir.AddMember(ctx, f.root, f.wiki, f.alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddMember(ctx, f.root, f.sales, f.alice.ID, ptr(time.Now().Add(-time.Hour)), ""); err != nil {
			t.Fatal(err)
		}
		stands := func(id uuid.UUID) []uuid.UUID {
			t.Helper()
			ids, err := f.s.StandsFor(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			return sorted(ids)
		}
		// A user stands for the folders above a group's folder although she is not below it.
		if got, want := stands(f.alice.ID), sorted([]uuid.UUID{f.wiki, directory.RootID, f.staff.ID, f.eng.ID, f.apps.ID}); !slices.Equal(got, want) {
			t.Errorf("alice: %v, want %v", got, want)
		}
		if got := stands(f.sales); !slices.Equal(got, sorted([]uuid.UUID{directory.RootID, f.staff.ID})) {
			t.Errorf("sales: %v", got)
		}
		if got := stands(f.tools.ID); !slices.Equal(got, sorted([]uuid.UUID{directory.RootID, f.apps.ID})) {
			t.Errorf("tools: %v", got)
		}
		c, _, err := f.dir.CreateClient(ctx, f.root, f.apps.ID, directory.ClientInput{Slug: "app", Name: "App", GrantTypes: []string{"client_credentials"}, Confidential: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.StandsFor(ctx, c.ID); err == nil {
			t.Error("a client stands for something")
		}

		// EntriesOf: by target path, then permission.
		e1 := f.grant(f.root, f.tools.ID, f.alice.ID, Write, false)
		e2 := f.grant(f.root, f.apps.ID, f.alice.ID, ACL, false)
		e3 := f.grant(f.root, f.apps.ID, f.alice.ID, Read, false)
		e4 := f.grant(f.root, f.staff.ID, f.wiki, Credentials, true)
		es, err := f.s.EntriesOf(ctx, []uuid.UUID{f.alice.ID, f.wiki})
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for _, e := range es {
			got = append(got, e.ID)
		}
		want := []uuid.UUID{e3.ID, e2.ID, e1.ID, e4.ID}
		if f.apps.Path > f.staff.Path {
			want = []uuid.UUID{e4.ID, e3.ID, e2.ID, e1.ID}
		}
		if !slices.Equal(got, want) {
			t.Errorf("EntriesOf: %v, want %v", got, want)
		}

		// GrantAsSystem: no granting rule, recorded as the system, an identical entry silently.
		e, err := f.s.GrantAsSystem(ctx, f.eng.ID, f.carol.ID, Write, true)
		if err != nil {
			t.Fatal(err)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ? AND related_id = ?", "acl.grant", f.eng.ID, f.carol.ID).Take(&ev).Error; err != nil || ev.ActorID != nil || ev.ActorName != "system" {
			t.Errorf("event: %+v %v", ev, err)
		}
		again, err := f.s.GrantAsSystem(ctx, f.eng.ID, f.carol.ID, Write, true)
		if err != nil || again.ID != e.ID || f.count("1 = 1") == 0 {
			t.Errorf("again: %+v %v", again, err)
		}
		var n int64
		gdb.Model(&directory.AuditEvent{}).Where("action = ? AND related_id = ?", "acl.grant", f.carol.ID).Count(&n)
		if n != 1 {
			t.Errorf("%d grant events", n)
		}
		if _, err := f.s.GrantAsSystem(ctx, f.alice.ID, f.carol.ID, Write, true); err == nil {
			t.Error("recursive grant on a user")
		}
	})
}
