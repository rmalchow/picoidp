package directory

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

var (
	ctx   = context.Background()
	carol = Actor{ID: uuid.Must(uuid.NewV7()), Name: "carol"}
)

// each runs fn per dialect with a fresh service whose clock is fixed at the returned time.
func each(t *testing.T, fn func(t *testing.T, s *Service, gdb *gorm.DB)) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		s := New(gdb, slog.New(slog.DiscardHandler))
		s.now = func() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) }
		fn(t, s, gdb)
	})
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func wantErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("got %v, want %v", err, target)
	}
}

func events(t *testing.T, gdb *gorm.DB, action string) []AuditEvent {
	t.Helper()
	var evs []AuditEvent
	if err := gdb.Where("action = ?", action).Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	return evs
}

func user(name string) UserInput {
	return UserInput{Username: name, Email: name + "@example.org", Enabled: true}
}

func TestDuplicateKeyTranslated(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		u := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		u.ID, u.Email, u.EmailKey = uuid.Must(uuid.NewV7()), "other@example.org", "other@example.org"
		if err := gdb.Create(&u).Error; !errors.Is(err, gorm.ErrDuplicatedKey) {
			t.Errorf("got %v, want gorm.ErrDuplicatedKey", err)
		}
	})
}

func TestFolders(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		root := must[Folder](t)(s.Folder(ctx, RootID))
		if root.Name != "/" || root.Path != "/"+RootID.String()+"/" || !root.CreatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("root: %+v", root)
		}
		wantErr(t, s.DeleteFolder(ctx, carol, RootID), ErrRoot)
		wantErr(t, s.Move(ctx, carol, RootID, RootID), ErrRoot)
		_, err := s.UpdateFolder(ctx, carol, RootID, "top")
		wantErr(t, err, ErrRoot)

		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		apps := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		_, err = s.CreateFolder(ctx, carol, RootID, "Staff")
		var ce *ConflictError
		if !errors.As(err, &ce) || ce.Field != "name" {
			t.Errorf("sibling clash: %v", err)
		}
		must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "archive"))
		must[Folder](t)(s.CreateFolder(ctx, carol, apps.ID, "archive"))

		// Depth: root + 15 more is the limit.
		parent := root
		for i := 2; i <= MaxDepth; i++ {
			parent = must[Folder](t)(s.CreateFolder(ctx, carol, parent.ID, "d"))
		}
		_, err = s.CreateFolder(ctx, carol, parent.ID, "d")
		wantErr(t, err, ErrTooDeep)

		// Non-empty delete refused, empty delete works.
		must[User](t)(s.CreateUser(ctx, carol, apps.ID, user("bob")))
		wantErr(t, s.DeleteFolder(ctx, carol, apps.ID), ErrNotEmpty)
		empty := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "empty"))
		if err := s.DeleteFolder(ctx, carol, empty.ID); err != nil {
			t.Error(err)
		}

		// Write without an actor.
		_, err = s.CreateFolder(ctx, Actor{}, RootID, "x")
		wantErr(t, err, ErrNoActor)
	})
}

func TestMove(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		apps := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		eng := must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "engineering"))
		qa := must[Folder](t)(s.CreateFolder(ctx, carol, eng.ID, "qa"))
		must[Folder](t)(s.CreateFolder(ctx, carol, qa.ID, "deep"))
		alice := must[User](t)(s.CreateUser(ctx, carol, eng.ID, user("alice")))

		wantErr(t, s.Move(ctx, carol, staff.ID, eng.ID), ErrCycle)
		wantErr(t, s.Move(ctx, carol, staff.ID, staff.ID), ErrCycle)
		if err := s.Move(ctx, carol, eng.ID, staff.ID); err != nil {
			t.Error(err)
		}
		if n := len(events(t, gdb, "folder.move")); n != 0 {
			t.Errorf("no-op move recorded %d events", n)
		}
		if err := s.Move(ctx, carol, eng.ID, apps.ID); err != nil {
			t.Fatal(err)
		}

		// Every path equals the walk of parent_id.
		var all []Folder
		if err := gdb.Find(&all).Error; err != nil {
			t.Fatal(err)
		}
		byID := map[uuid.UUID]Folder{}
		for _, f := range all {
			byID[f.ID] = f
		}
		for _, f := range all {
			want := "/" + f.ID.String() + "/"
			for p := f.ParentID; p != nil; p = byID[*p].ParentID {
				want = "/" + p.String() + want
			}
			if f.Path != want {
				t.Errorf("%s: path %s, walk %s", f.Name, f.Path, want)
			}
			if f.Name != "staff" && f.Name != "/" && f.Name != "apps" && !strings.HasPrefix(f.Path, apps.Path) {
				t.Errorf("%s not below apps", f.Name)
			}
		}
		if u := must[User](t)(s.User(ctx, alice.ID)); u.FolderID != eng.ID {
			t.Errorf("alice moved out of engineering")
		}
		if err := s.Move(ctx, carol, alice.ID, staff.ID); err != nil {
			t.Error(err)
		}
		if n := len(events(t, gdb, "user.move")); n != 1 {
			t.Errorf("user.move events: %d", n)
		}
	})
}

func TestUsersAndGroups(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, UserInput{Username: "alice", Email: "alice@example.org", DisplayName: "Alice", Enabled: true}))

		_, err := s.CreateUser(ctx, carol, RootID, user("Alice"))
		var ce *ConflictError
		if !errors.As(err, &ce) || ce.Field != "username" {
			t.Errorf("username conflict: %v", err)
		}
		if n := len(events(t, gdb, "user.create")); n != 1 {
			t.Errorf("user.create events: %d, want 1 (the refused one recorded none)", n)
		}
		_, err = s.CreateUser(ctx, carol, RootID, user("bob@example.org"))
		var ie *InvalidError
		if !errors.As(err, &ie) || ie.Field != "username" {
			t.Errorf("username with @: %v", err)
		}

		if got := must[User](t)(s.UserByLogin(ctx, "Alice@Example.org")); got.ID != alice.ID {
			t.Errorf("by email: %v", got.ID)
		}
		if got := must[User](t)(s.UserByLogin(ctx, "ALICE")); got.ID != alice.ID {
			t.Errorf("by username: %v", got.ID)
		}

		name := "Alice Smith"
		must[User](t)(s.UpdateUser(ctx, carol, alice.ID, UserPatch{DisplayName: &name}))
		evs := events(t, gdb, "user.update")
		if len(evs) != 1 || evs[0].ActorName != "carol" || *evs[0].ActorID != carol.ID || evs[0].TargetID != alice.ID ||
			!strings.Contains(evs[0].Detail, `"display_name":["Alice","Alice Smith"]`) {
			t.Errorf("user.update: %+v", evs)
		}

		must[Group](t)(s.CreateGroup(ctx, carol, RootID, "Admins", ""))
		_, err = s.CreateGroup(ctx, carol, staff.ID, "admins", "")
		if !errors.As(err, &ce) || ce.Field != "name" {
			t.Errorf("group name conflict: %v", err)
		}

		// A deleted user leaves its groups.
		g1 := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "g1", ""))
		g2 := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "g2", ""))
		for _, g := range []Group{g1, g2} {
			if err := s.AddMember(ctx, carol, g.ID, alice.ID, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.DeleteUser(ctx, carol, alice.ID); err != nil {
			t.Fatal(err)
		}
		var n int64
		gdb.Model(&Membership{}).Count(&n)
		if n != 0 {
			t.Errorf("%d memberships left", n)
		}
		if evs := events(t, gdb, "user.delete"); len(evs) != 1 || !strings.Contains(evs[0].Detail, `"memberships_removed":2`) {
			t.Errorf("user.delete: %+v", evs)
		}
	})
}

func TestMemberships(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		now := s.now()
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		leads := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "engineering-leads", ""))
		wiki := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		if err := s.AddMember(ctx, carol, leads.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.AddMember(ctx, carol, wiki.ID, leads.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		gs := must[[]Group](t)(s.GroupsOf(ctx, alice.ID, now))
		if len(gs) != 2 || gs[0].ID != leads.ID || gs[1].ID != wiki.ID {
			t.Errorf("GroupsOf: %+v", gs)
		}
		users, _, err := s.Members(ctx, wiki.ID, true, now)
		if err != nil || len(users) != 1 || users[0].ID != alice.ID {
			t.Errorf("Members: %v %+v", err, users)
		}

		wantErr(t, s.AddMember(ctx, carol, leads.ID, wiki.ID, nil, ""), ErrCycle)
		wantErr(t, s.AddMember(ctx, carol, wiki.ID, wiki.ID, nil, ""), ErrCycle)

		// Expired: absent at once, renewed into one row.
		yesterday := now.Add(-24 * time.Hour)
		if err := s.AddMember(ctx, carol, leads.ID, alice.ID, &yesterday, "until yesterday"); err != nil {
			t.Fatal(err)
		}
		if gs := must[[]Group](t)(s.GroupsOf(ctx, alice.ID, now)); len(gs) != 0 {
			t.Errorf("expired membership still counts: %+v", gs)
		}
		if err := s.AddMember(ctx, carol, leads.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		var rows []Membership
		gdb.Where("group_id = ? AND member_user_id = ?", leads.ID, alice.ID).Find(&rows)
		if len(rows) != 1 || rows[0].ExpiresAt != nil {
			t.Errorf("renewal: %+v", rows)
		}
		evs := events(t, gdb, "membership.update")
		if len(evs) != 2 || evs[0].TargetID != leads.ID || *evs[0].RelatedID != alice.ID {
			t.Errorf("membership.update: %+v", evs)
		}

		// Purge removes exactly the expired one, with one event.
		if err := s.AddMember(ctx, carol, wiki.ID, alice.ID, &yesterday, ""); err != nil {
			t.Fatal(err)
		}
		if n := must[int](t)(s.PurgeExpired(ctx, now)); n != 1 {
			t.Errorf("purged %d", n)
		}
		if evs := events(t, gdb, "membership.expire"); len(evs) != 1 || evs[0].ActorID != nil || evs[0].ActorName != "system" {
			t.Errorf("membership.expire: %+v", evs)
		}
		var n int64
		gdb.Model(&Membership{}).Count(&n)
		if n != 2 {
			t.Errorf("%d memberships left, want 2", n)
		}
	})
}

func TestBootstrap(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		gid := must[uuid.UUID](t)(s.Bootstrap(ctx, "admin", "admin@example.org"))
		admin := must[User](t)(s.UserByLogin(ctx, "admin"))
		users, _, err := s.Members(ctx, gid, false, s.now())
		if err != nil || len(users) != 1 || users[0].ID != admin.ID || admin.FolderID != RootID {
			t.Errorf("bootstrap: %v %+v", err, users)
		}
		if evs := events(t, gdb, "directory.bootstrap"); len(evs) != 1 || evs[0].ActorID != nil || *evs[0].RelatedID != gid {
			t.Errorf("directory.bootstrap: %+v", evs)
		}
		if again := must[uuid.UUID](t)(s.Bootstrap(ctx, "other", "other@example.org")); again != uuid.Nil {
			t.Error("second bootstrap created something")
		}
		var n int64
		gdb.Model(&User{}).Count(&n)
		if n != 1 {
			t.Errorf("%d users", n)
		}
	})
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		apps := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		must[Group](t)(s.CreateGroup(ctx, carol, apps.ID, "Admins", ""))
		if _, err := s.Bootstrap(ctx, "admin", "admin@example.org"); err == nil || !strings.Contains(err.Error(), "outside the root folder") {
			t.Errorf("got %v", err)
		}
		var n int64
		gdb.Model(&User{}).Count(&n)
		if n != 0 {
			t.Errorf("%d users created", n)
		}
	})
}

func wantInvalid(t *testing.T, err error, field string) {
	t.Helper()
	var inv *InvalidError
	if !errors.As(err, &inv) || inv.Field != field {
		t.Errorf("got %v, want invalid %s", err, field)
	}
}

func wiki() ClientInput {
	return ClientInput{
		Slug: "wiki", Name: "Team wiki", Confidential: true,
		GrantTypes: []string{"refresh_token", "authorization_code"}, RedirectURIs: []string{"https://wiki.example.org/callback"},
	}
}

func TestClients(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c, secret, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		if len(secret) != 43 || c.GrantTypes != "authorization_code refresh_token" || c.GroupsClaim != "client" {
			t.Errorf("created: %q %+v", secret, c)
		}
		stored := must[Client](t)(s.ClientBySlug(ctx, "wiki"))
		if stored.SecretHash == nil || *stored.SecretHash != ClientSecretHash(secret) || len(stored.RedirectURIs) != 1 {
			t.Errorf("stored: %+v", stored)
		}
		ev := events(t, gdb, "client.create")
		if len(ev) != 1 || strings.Contains(ev[0].Detail, secret) || strings.Contains(ev[0].Detail, *stored.SecretHash) {
			t.Errorf("create event: %+v", ev)
		}
		_, _, err = s.CreateClient(ctx, carol, RootID, wiki())
		var conflict *ConflictError
		if !errors.As(err, &conflict) || conflict.Field != "client_id" {
			t.Errorf("duplicate slug: %v", err)
		}

		rotated := must[string](t)(s.RotateClientSecret(ctx, carol, c.ID))
		if h := *must[Client](t)(s.Client(ctx, c.ID)).SecretHash; h != ClientSecretHash(rotated) || h == ClientSecretHash(secret) {
			t.Error("rotation did not replace the hash")
		}

		// Validation names the field.
		bad := wiki()
		bad.Slug, bad.RedirectURIs = "plain", []string{"http://wiki.example.org/callback"}
		_, _, err = s.CreateClient(ctx, carol, RootID, bad)
		wantInvalid(t, err, "redirect_uris")
		pub := wiki()
		pub.Slug, pub.Confidential, pub.GrantTypes = "pub", false, []string{"authorization_code", "client_credentials"}
		_, _, err = s.CreateClient(ctx, carol, RootID, pub)
		wantInvalid(t, err, "grant_types")
		no := false
		_, err = s.UpdateClient(ctx, carol, c.ID, ClientPatch{Confidential: &no})
		wantInvalid(t, err, "confidential")
		name := "Wiki"
		if u, err := s.UpdateClient(ctx, carol, c.ID, ClientPatch{Name: &name}); err != nil || u.Name != "Wiki" || len(u.RedirectURIs) != 1 {
			t.Errorf("update: %+v %v", u, err)
		}

		// A folder holding a client is not empty.
		f := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		if err := s.Move(ctx, carol, c.ID, f.ID); err != nil {
			t.Fatal(err)
		}
		if o, err := Locate(gdb, c.ID); err != nil || o.Kind != KindClient || o.Name != "wiki" || o.Path != LeafPath(f.Path, c.ID) {
			t.Errorf("locate: %+v %v", o, err)
		}
		wantErr(t, s.DeleteFolder(ctx, carol, f.ID), ErrNotEmpty)

		// Deleting the only admitted group keeps the client restricted, with no groups.
		yes := true
		must[Client](t)(s.UpdateClient(ctx, carol, c.ID, ClientPatch{Restricted: &yes}))
		g := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		if err := s.SetClientGroups(ctx, carol, c.ID, []uuid.UUID{g.ID}); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGroup(ctx, carol, g.ID); err != nil {
			t.Fatal(err)
		}
		after := must[Client](t)(s.Client(ctx, c.ID))
		if gs := must[[]Group](t)(s.ClientGroups(ctx, c.ID)); !after.Restricted || len(gs) != 0 {
			t.Errorf("after group delete: restricted %v, groups %v", after.Restricted, gs)
		}
		if ev := events(t, gdb, "client.groups"); len(ev) != 2 || !strings.Contains(ev[0].Detail+ev[1].Detail, "group deleted") {
			t.Errorf("client.groups events: %+v", ev)
		}

		if err := s.DeleteClient(ctx, carol, c.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteFolder(ctx, carol, f.ID); err != nil {
			t.Error(err)
		}
	})
}
