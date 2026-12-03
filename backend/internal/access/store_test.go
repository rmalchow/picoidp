package access

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

var ctx = context.Background()

// fixture is a bootstrapped directory with the access hooks installed:
//
//	/ (root)        admin, group admins
//	├─ staff        group sales
//	│  └─ eng       alice, bob
//	└─ apps         carol, erin, group wiki
//	   └─ tools
type fixture struct {
	t                       *testing.T
	s                       *Service
	dir                     *directory.Service
	gdb                     *gorm.DB
	root                    directory.Actor // the bootstrap administrator
	staff, eng, apps, tools directory.Folder
	alice, bob, carol, erin directory.User
	admins, sales, wiki     uuid.UUID
}

func setup(t *testing.T, gdb *gorm.DB) *fixture {
	t.Helper()
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	f := &fixture{t: t, s: New(gdb, dir), dir: dir, gdb: gdb}
	var err error
	if f.admins, err = dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
		t.Fatal(err)
	}
	admin, err := dir.UserByLogin(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	f.root = directory.Actor{ID: admin.ID, Name: admin.Username}
	f.staff = f.folder(directory.RootID, "staff")
	f.eng = f.folder(f.staff.ID, "eng")
	f.apps = f.folder(directory.RootID, "apps")
	f.tools = f.folder(f.apps.ID, "tools")
	f.alice, f.bob = f.user(f.eng.ID, "alice"), f.user(f.eng.ID, "bob")
	f.carol, f.erin = f.user(f.apps.ID, "carol"), f.user(f.apps.ID, "erin")
	f.sales, f.wiki = f.group(f.staff.ID, "sales"), f.group(f.apps.ID, "wiki")
	return f
}

func (f *fixture) folder(parent uuid.UUID, name string) directory.Folder {
	f.t.Helper()
	x, err := f.dir.CreateFolder(ctx, f.root, parent, name)
	if err != nil {
		f.t.Fatal(err)
	}
	return x
}

func (f *fixture) user(folder uuid.UUID, name string) directory.User {
	f.t.Helper()
	u, err := f.dir.CreateUser(ctx, f.root, folder, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
	if err != nil {
		f.t.Fatal(err)
	}
	return u
}

func (f *fixture) group(folder uuid.UUID, name string) uuid.UUID {
	f.t.Helper()
	g, err := f.dir.CreateGroup(ctx, f.root, folder, name, "")
	if err != nil {
		f.t.Fatal(err)
	}
	return g.ID
}

func actor(u directory.User) directory.Actor { return directory.Actor{ID: u.ID, Name: u.Username} }

// grant makes a grant that must succeed.
func (f *fixture) grant(by directory.Actor, target, principal uuid.UUID, p Permission, inherit bool) Entry {
	f.t.Helper()
	e, err := f.s.Grant(ctx, by, target, principal, p, inherit)
	if err != nil {
		f.t.Fatalf("grant %s: %v", p, err)
	}
	return e
}

func (f *fixture) can(user uuid.UUID, p Permission, target uuid.UUID) bool {
	f.t.Helper()
	ok, err := f.s.Can(ctx, user, p, target)
	if err != nil {
		f.t.Fatal(err)
	}
	return ok
}

func (f *fixture) count(q string, args ...any) int64 {
	f.t.Helper()
	var n int64
	if err := f.gdb.Model(&Entry{}).Where(q, args...).Count(&n).Error; err != nil {
		f.t.Fatal(err)
	}
	return n
}

func TestCheck(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.grant(f.root, f.eng.ID, f.carol.ID, Credentials, true)
		f.grant(f.root, f.apps.ID, f.erin.ID, Create, false)
		f.grant(f.root, f.apps.ID, f.staff.ID, Read, true)

		if !f.can(f.carol.ID, Credentials, f.alice.ID) {
			t.Error("recursive entry not inherited")
		}
		if f.can(f.carol.ID, Write, f.alice.ID) {
			t.Error("credentials gives write")
		}
		if !f.can(f.erin.ID, Create, f.apps.ID) || f.can(f.erin.ID, Create, f.tools.ID) {
			t.Error("non-recursive entry: want create on apps only")
		}
		if !f.can(f.alice.ID, Read, f.tools.ID) {
			t.Error("folder principal not reached through the user's folder")
		}
		if f.can(f.carol.ID, Read, f.staff.ID) {
			t.Error("permission without an entry")
		}
		if f.can(f.alice.ID, Write, f.alice.ID) {
			t.Error("implicit permission on oneself")
		}
		if f.can(uuid.Must(uuid.NewV7()), Read, directory.RootID) {
			t.Error("unknown user holds a permission")
		}

		pa, pb := directory.LeafPath(f.eng.Path, f.alice.ID), directory.LeafPath(f.eng.Path, f.bob.ID)
		eff, err := f.s.Effective(ctx, f.carol.ID, []string{pa, pb})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{pa, pb} {
			if got := eff[p].List(); !slices.Equal(got, []Permission{Read, Credentials}) {
				t.Errorf("effective on %s = %v", p, got)
			}
		}

		applied, err := f.s.Entries(ctx, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		// The root's admin entry for admins, then carol's on eng.
		if len(applied) != 2 || applied[0].PrincipalID != f.admins || applied[1].PrincipalID != f.carol.ID || !applied[1].Inherited {
			t.Errorf("entries on alice = %+v", applied)
		}
	})
}

func TestSelfRule(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		name, email := "Alice B.", "alice.b@example.org"
		for _, c := range []struct {
			what  string
			actor directory.Actor
			user  uuid.UUID
			patch directory.UserPatch
			want  bool
		}{
			{"own display name", actor(f.alice), f.alice.ID, directory.UserPatch{DisplayName: &name}, true},
			{"own display name and email", actor(f.alice), f.alice.ID, directory.UserPatch{DisplayName: &name, Email: &email}, false},
			{"bob's display name", actor(f.alice), f.bob.ID, directory.UserPatch{DisplayName: &name}, false},
			{"system", directory.System, f.alice.ID, directory.UserPatch{DisplayName: &name}, false},
			{"admin, alice's email", f.root, f.alice.ID, directory.UserPatch{Email: &email}, true},
		} {
			got, err := f.s.CanUpdateUser(ctx, c.actor, c.user, c.patch)
			if err != nil || got != c.want {
				t.Errorf("%s: got %v, %v, want %v", c.what, got, err, c.want)
			}
		}
	})
}

func TestCanChangeAvatar(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		if ok, err := f.s.CanChangeAvatar(ctx, actor(f.alice), f.alice.ID); !ok || err != nil {
			t.Errorf("own avatar: %v, %v", ok, err)
		}
		if ok, err := f.s.CanChangeAvatar(ctx, actor(f.alice), f.bob.ID); ok || err != nil {
			t.Errorf("bob's avatar without write: %v, %v", ok, err)
		}
		if ok, err := f.s.CanChangeAvatar(ctx, f.root, f.bob.ID); !ok || err != nil {
			t.Errorf("admin, bob's avatar: %v, %v", ok, err)
		}
	})
}

func TestGrantRule(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		erin, bob := actor(f.erin), actor(f.bob)
		f.grant(f.root, f.apps.ID, f.erin.ID, ACL, true)
		stronger := f.grant(f.root, f.apps.ID, f.wiki, Admin, true)

		forbidden := func(what string, err error) {
			t.Helper()
			if !errors.Is(err, ErrForbidden) {
				t.Errorf("%s: got %v, want ErrForbidden", what, err)
			}
		}
		_, err := f.s.Grant(ctx, erin, f.apps.ID, f.wiki, Admin, false)
		forbidden("acl alone grants admin", err)
		_, err = f.s.Grant(ctx, erin, f.apps.ID, f.sales, Read, false)
		forbidden("unreadable principal", err)
		_, err = f.s.Grant(ctx, erin, uuid.Must(uuid.NewV7()), f.wiki, Read, false)
		forbidden("missing target", err)
		forbidden("revoke of a stronger entry", f.s.Revoke(ctx, erin, stronger.ID))
		if f.count("id = ?", stronger.ID) != 1 {
			t.Error("refused revoke removed the entry")
		}

		e := f.grant(erin, f.tools.ID, f.wiki, Read, false)
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "acl.grant", f.tools.ID).Take(&ev).Error; err != nil {
			t.Fatal(err)
		}
		if ev.ActorID == nil || *ev.ActorID != f.erin.ID || ev.RelatedID == nil || *ev.RelatedID != f.wiki {
			t.Errorf("acl.grant event = %+v", ev)
		}
		if err := f.s.Revoke(ctx, erin, e.ID); err != nil {
			t.Errorf("revoke of her own grant: %v", err)
		}

		// bob: acl and admin on apps, non-recursive only, and read on wiki.
		f.grant(f.root, f.apps.ID, f.bob.ID, ACL, false)
		f.grant(f.root, f.apps.ID, f.bob.ID, Admin, false)
		f.grant(f.root, f.wiki, f.bob.ID, Read, false)
		_, err = f.s.Grant(ctx, bob, f.apps.ID, f.wiki, Admin, false)
		forbidden("non-recursive re-grant of a recursive entry", err)
		forbidden("non-recursive revoke of a recursive entry", f.s.Revoke(ctx, bob, stronger.ID))
		if f.count("id = ? AND inherit = ?", stronger.ID, true) != 1 {
			t.Error("the recursive entry changed")
		}
		f.grant(bob, f.apps.ID, f.wiki, Create, false)
		_, err = f.s.Grant(ctx, bob, f.apps.ID, f.wiki, Members, true)
		forbidden("recursive grant from non-recursive rights", err)
	})
}

func TestShape(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		var inv *directory.InvalidError
		if _, err := f.s.Grant(ctx, f.root, f.alice.ID, f.sales, Read, true); !errors.As(err, &inv) || inv.Field != "inherit" {
			t.Errorf("recursive entry on a user: %v", err)
		}
		f.grant(f.root, f.apps.ID, f.sales, Read, false)
		f.grant(f.root, f.apps.ID, f.sales, Read, true)
		if f.count("target_id = ? AND principal_id = ?", f.apps.ID, f.sales) != 1 ||
			f.count("target_id = ? AND principal_id = ? AND inherit = ?", f.apps.ID, f.sales, true) != 1 {
			t.Error("want one recursive entry")
		}
	})
}

func TestDirectoryHooks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)

		// Bootstrap: admins hold admin on the root, recursively.
		if f.count("target_id = ? AND principal_id = ? AND permission = ? AND inherit = ?",
			directory.RootID, f.admins, Admin, true) != 1 {
			t.Error("no bootstrap grant")
		}
		if !f.can(f.root.ID, Credentials, f.alice.ID) {
			t.Error("bootstrap administrator cannot reset alice's password")
		}

		f.grant(f.root, f.eng.ID, f.carol.ID, Credentials, true)
		if err := f.dir.Move(ctx, f.root, f.eng.ID, f.apps.ID); err != nil {
			t.Fatal(err)
		}
		if !f.can(f.carol.ID, Credentials, f.alice.ID) {
			t.Error("grant lost on folder move")
		}

		f.grant(f.root, f.apps.ID, f.wiki, Admin, true)
		if err := f.dir.DeleteGroup(ctx, f.root, f.wiki); err != nil {
			t.Fatal(err)
		}
		if f.count("principal_id = ?", f.wiki) != 0 {
			t.Error("entries of a deleted group remain")
		}
	})
}

func TestClients(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
			Slug: "wiki", Name: "Team wiki", GrantTypes: []string{"authorization_code"},
			RedirectURIs: []string{"https://wiki.example.org/callback"},
		})
		if err != nil {
			t.Fatal(err)
		}
		// A client is a target, never a principal.
		_, err = f.s.Grant(ctx, f.root, f.apps.ID, c.ID, Read, false)
		var inv *directory.InvalidError
		if !errors.As(err, &inv) || inv.Field != "principal" {
			t.Errorf("grant to a client: %v", err)
		}
		// A recursive write on a folder applies to a client moved into it.
		f.grant(f.root, f.tools.ID, f.carol.ID, Write, true)
		if f.can(f.carol.ID, Write, c.ID) {
			t.Error("write before the move")
		}
		if err := f.dir.Move(ctx, f.root, c.ID, f.tools.ID); err != nil {
			t.Fatal(err)
		}
		if !f.can(f.carol.ID, Write, c.ID) {
			t.Error("no write after the move")
		}
	})
}
