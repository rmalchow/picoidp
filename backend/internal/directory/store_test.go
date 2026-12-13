package directory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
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
		id := uuid.Must(uuid.NewV7())
		r := objectRow{ID: id, Kind: KindUserN, ParentID: &RootID, Path: LeafPath("/"+RootID.String()+"/", id), Name: u.Username,
			NameKey: u.UsernameKey, CreatedAt: s.ts(), UpdatedAt: s.ts()}
		if err := gdb.Create(&r).Error; !errors.Is(err, gorm.ErrDuplicatedKey) {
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

		// Every path, the leaves' included, equals the walk of parent_id: the move rewrote alice's.
		var all []objectRow
		if err := gdb.Find(&all).Error; err != nil {
			t.Fatal(err)
		}
		byID := map[uuid.UUID]objectRow{}
		for _, f := range all {
			byID[f.ID] = f
		}
		if a := byID[alice.ID]; a.Path != LeafPath(apps.Path+eng.ID.String()+"/", alice.ID) {
			t.Errorf("alice's path: %s", a.Path)
		}
		for _, f := range all {
			if f.ID == AdminClientID {
				continue
			}
			want := "/" + f.ID.String() + "/"
			for p := f.ParentID; p != nil; p = byID[*p].ParentID {
				want = "/" + p.String() + want
			}
			if f.Path != want {
				t.Errorf("%s: path %s, walk %s", f.Name, f.Path, want)
			}
			if f.Name != "staff" && f.Name != "/" && f.Name != "apps" && f.Kind == KindFolderN && !strings.HasPrefix(f.Path, apps.Path) {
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
		if len(evs) != 1 || evs[0].ActorName != "carol" || *evs[0].ActorID != carol.ID || evs[0].Target() != alice.ID ||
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
		editors := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		if err := s.AddMember(ctx, carol, leads.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.AddMember(ctx, carol, editors.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		gs := must[[]Group](t)(GroupsOfTx(s.db, alice.ID, now))
		if len(gs) != 2 || gs[0].ID != leads.ID || gs[1].ID != editors.ID {
			t.Errorf("GroupsOf: %+v", gs)
		}
		ms := must[Rows[Membership]](t)(s.MembershipRows(ctx, MappingQuery{Group: &editors.ID, Limit: 50})).Items
		if len(ms) != 1 || ms[0].MemberUserID != alice.ID {
			t.Errorf("Memberships: %+v", ms)
		}

		// Groups do not nest: a group, a folder or a client as member is refused naming member_id.
		folder := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		client, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []uuid.UUID{leads.ID, editors.ID, folder.ID, client.ID} {
			wantInvalid(t, s.AddMember(ctx, carol, editors.ID, id, nil, ""), "member_id")
		}
		if ms := must[Rows[Membership]](t)(s.MembershipRows(ctx, MappingQuery{Group: &editors.ID, Limit: 50})).Items; len(ms) != 1 {
			t.Errorf("refused member written: %+v", ms)
		}
		// Membership passes through no other group.
		if gs := must[[]Group](t)(GroupsOfTx(s.db, alice.ID, now)); len(gs) != 2 {
			t.Errorf("GroupsOf: %+v", gs)
		}
		if err := s.RemoveMember(ctx, carol, editors.ID, alice.ID); err != nil {
			t.Fatal(err)
		}

		// Expired: absent at once, renewed into one row.
		yesterday := now.Add(-24 * time.Hour)
		if err := s.AddMember(ctx, carol, leads.ID, alice.ID, &yesterday, "until yesterday"); err != nil {
			t.Fatal(err)
		}
		if gs := must[[]Group](t)(GroupsOfTx(s.db, alice.ID, now)); len(gs) != 0 {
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
		if len(evs) != 2 || evs[0].Target() != leads.ID || *evs[0].RelatedID != alice.ID {
			t.Errorf("membership.update: %+v", evs)
		}

		// Purge removes exactly the expired one, with one event.
		if err := s.AddMember(ctx, carol, editors.ID, alice.ID, &yesterday, ""); err != nil {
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
		if n != 1 {
			t.Errorf("%d memberships left, want 1", n)
		}

		// Deleting a group counts the memberships in it.
		if err := s.AddMember(ctx, carol, editors.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGroup(ctx, carol, editors.ID); err != nil {
			t.Fatal(err)
		}
		if evs := events(t, gdb, "group.delete"); len(evs) != 1 || !strings.Contains(evs[0].Detail, `"memberships_removed":1`) {
			t.Errorf("group.delete: %+v", evs)
		}
	})
}

func TestBootstrap(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		gid := must[uuid.UUID](t)(s.Bootstrap(ctx, "admin", "admin@example.org"))
		admin := must[User](t)(s.UserByLogin(ctx, "admin"))
		ml, err := s.MembershipRows(ctx, MappingQuery{Group: &gid, Limit: 50})
		ms := ml.Items
		if err != nil || len(ms) != 1 || ms[0].MemberUserID != admin.ID || admin.FolderID != RootID || admin.DisplayNameKey != "admin" {
			t.Errorf("bootstrap: %v %+v", err, ms)
		}
		if evs := events(t, gdb, "directory.bootstrap"); len(evs) != 1 || evs[0].ActorID != nil || *evs[0].RelatedID != gid {
			t.Errorf("directory.bootstrap: %+v", evs)
		}
		if again := must[uuid.UUID](t)(s.Bootstrap(ctx, "other", "other@example.org")); again != uuid.Nil {
			t.Error("second bootstrap created something")
		}
		var n int64
		gdb.Model(&objectRow{}).Where("kind = ?", KindUserN).Count(&n)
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
		gdb.Model(&objectRow{}).Where("kind = ?", KindUserN).Count(&n)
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
		if len(secret) != 43 || c.GrantTypes != "authorization_code refresh_token" || !c.SendGroups {
			t.Errorf("created: %q %+v", secret, c)
		}
		stored := must[Client](t)(s.ClientBySlug(ctx, "wiki"))
		if stored.SecretHash == nil || *stored.SecretHash != kek.Hash(secret) || len(stored.RedirectURIs) != 1 {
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
		if h := *must[Client](t)(s.Client(ctx, c.ID)).SecretHash; h != kek.Hash(rotated) || h == kek.Hash(secret) {
			t.Error("rotation did not replace the hash")
		}

		// Validation names the field.
		bad := wiki()
		bad.Slug, bad.RedirectURIs = "plain", []string{"http://wiki.example.org/callback"}
		_, _, err = s.CreateClient(ctx, carol, RootID, bad)
		wantInvalid(t, err, "redirect_uris")
		// A client is created before its URLs are known: it cannot complete an authorization until one
		// is registered, as no redirect_uri matches.
		bare := wiki()
		bare.Slug, bare.RedirectURIs = "bare", nil
		if _, _, err := s.CreateClient(ctx, carol, RootID, bare); err != nil {
			t.Errorf("client without redirect URIs: %v", err)
		}
		pub := wiki()
		pub.Slug, pub.Confidential, pub.GrantTypes = "pub", false, []string{"authorization_code", "client_credentials"}
		_, _, err = s.CreateClient(ctx, carol, RootID, pub)
		wantInvalid(t, err, "grant_types")
		// The device grant (device-code tasks 1.2): any client may have it; refresh_token goes with it
		// as with authorization_code, and alone is refused; stored in the canonical order, the URN last.
		cli := wiki()
		cli.Slug, cli.Confidential, cli.RedirectURIs = "kubectl", false, nil
		cli.GrantTypes = []string{GrantDeviceCode, GrantRefreshToken}
		if dc, _, err := s.CreateClient(ctx, carol, RootID, cli); err != nil || dc.GrantTypes != GrantRefreshToken+" "+GrantDeviceCode {
			t.Errorf("device client: %q %v", dc.GrantTypes, err)
		}
		cli.Slug, cli.GrantTypes = "refresh-alone", []string{GrantRefreshToken}
		_, _, err = s.CreateClient(ctx, carol, RootID, cli)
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

		// Deleting the only listed group leaves an empty list.
		g := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		if err := s.AddClientPrincipal(ctx, carol, c.ID, g.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteGroup(ctx, carol, g.ID); err != nil {
			t.Fatal(err)
		}
		if ps := principalsOf(t, s, c.ID); len(ps) != 0 {
			t.Errorf("after group delete: %v", ps)
		}
		if ev := events(t, gdb, "client.principals"); len(ev) != 2 || !strings.Contains(ev[0].Detail+ev[1].Detail, "group deleted") {
			t.Errorf("client.principals events: %+v", ev)
		}

		if err := s.DeleteClient(ctx, carol, c.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteFolder(ctx, carol, f.ID); err != nil {
			t.Error(err)
		}
	})
}

func TestClientPrincipals(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		crmIn := wiki()
		crmIn.Slug = "crm"
		crm, _, err := s.CreateClient(ctx, carol, RootID, crmIn)
		if err != nil {
			t.Fatal(err)
		}
		if ps := principalsOf(t, s, c.ID); len(ps) != 0 {
			t.Errorf("new client lists %v", ps)
		}
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		eng := must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "engineering"))
		alice := must[User](t)(s.CreateUser(ctx, carol, eng.ID, user("alice")))
		editors := must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "wiki-editors", ""))

		detail := func(ev AuditEvent) map[string]any {
			var d map[string]any
			if err := json.Unmarshal([]byte(ev.Detail), &d); err != nil {
				t.Fatal(err)
			}
			return d
		}
		// Add one of each kind: one event each, naming it as added and as the related object.
		for _, p := range []struct {
			id         uuid.UUID
			kind, name string
		}{{eng.ID, KindFolder, "engineering"}, {editors.ID, KindGroup, "wiki-editors"}, {alice.ID, KindUser, "alice"}} {
			before := len(events(t, gdb, "client.principals"))
			if err := s.AddClientPrincipal(ctx, carol, c.ID, p.id); err != nil {
				t.Fatal(err)
			}
			evs := events(t, gdb, "client.principals")
			if len(evs) != before+1 {
				t.Fatalf("add %s: %d events", p.name, len(evs)-before)
			}
			ev := evs[len(evs)-1]
			added, _ := detail(ev)["added"].([]any)
			if ev.Target() != c.ID || ev.RelatedID == nil || *ev.RelatedID != p.id || len(added) != 1 ||
				added[0].(map[string]any)["kind"] != p.kind || added[0].(map[string]any)["name"] != p.name {
				t.Errorf("add %s: %+v", p.name, ev)
			}
		}
		ps := principalsOf(t, s, c.ID) // in listing order: folders, users, groups
		if len(ps) != 3 || ps[0].ID != eng.ID || ps[1].ID != alice.ID || ps[2].ID != editors.ID || ps[0].Path != eng.Path || ps[1].Path != LeafPath(eng.Path, alice.ID) {
			t.Errorf("principals: %+v", ps)
		}
		// Adding again changes nothing and records nothing.
		n := len(events(t, gdb, "client.principals"))
		if err := s.AddClientPrincipal(ctx, carol, c.ID, editors.ID); err != nil {
			t.Fatal(err)
		}
		if len(events(t, gdb, "client.principals")) != n {
			t.Error("adding an existing principal recorded an event")
		}
		// A client is refused, as is an unknown id.
		err = s.AddClientPrincipal(ctx, carol, c.ID, crm.ID)
		wantInvalid(t, err, "principal_id")
		wantErr(t, s.AddClientPrincipal(ctx, carol, c.ID, uuid.Must(uuid.NewV7())), ErrNotFound)
		// Remove: one event with removed; an unlisted one is ErrNotFound.
		if err := s.RemoveClientPrincipal(ctx, carol, c.ID, editors.ID); err != nil {
			t.Fatal(err)
		}
		evs := events(t, gdb, "client.principals")
		removed, _ := detail(evs[len(evs)-1])["removed"].([]any)
		if len(evs) != n+1 || len(removed) != 1 || removed[0].(map[string]any)["name"] != "wiki-editors" {
			t.Errorf("remove: %+v", evs[len(evs)-1])
		}
		wantErr(t, s.RemoveClientPrincipal(ctx, carol, c.ID, editors.ID), ErrNotFound)

		// Deleting a user, a group and an empty folder takes them off both lists, one event per client.
		interns := must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "interns"))
		for _, id := range []uuid.UUID{alice.ID, editors.ID, interns.ID} {
			for _, cl := range []uuid.UUID{c.ID, crm.ID} {
				if err := s.AddClientPrincipal(ctx, carol, cl, id); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, del := range []struct {
			fn     func() error
			reason string
		}{
			{func() error { return s.DeleteUser(ctx, carol, alice.ID) }, "user deleted"},
			{func() error { return s.DeleteGroup(ctx, carol, editors.ID) }, "group deleted"},
			{func() error { return s.DeleteFolder(ctx, carol, interns.ID) }, "folder deleted"},
		} {
			before := len(events(t, gdb, "client.principals"))
			if err := del.fn(); err != nil {
				t.Fatal(err)
			}
			evs := events(t, gdb, "client.principals")
			if len(evs) != before+2 || detail(evs[len(evs)-1])["reason"] != del.reason || detail(evs[len(evs)-2])["reason"] != del.reason {
				t.Errorf("%s: %d events", del.reason, len(evs)-before)
			}
		}
		for _, cl := range []uuid.UUID{c.ID, crm.ID} {
			ps := principalsOf(t, s, cl)
			if cl == c.ID && (len(ps) != 1 || ps[0].ID != eng.ID) || cl == crm.ID && len(ps) != 0 {
				t.Errorf("after deletes: %+v", ps)
			}
		}
	})
}

func TestClientPrincipalsConcurrent(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		g := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		// Two adds of the same principal: both succeed, one row.
		errs := make(chan error, 2)
		for range 2 {
			go func() { errs <- s.AddClientPrincipal(ctx, carol, c.ID, g.ID) }()
		}
		for range 2 {
			if err := <-errs; err != nil {
				t.Errorf("concurrent add: %v", err)
			}
		}
		var n int64
		if err := gdb.Model(&ClientPrincipal{}).Where("client_id = ?", c.ID).Count(&n).Error; err != nil || n != 1 {
			t.Errorf("rows %d %v", n, err)
		}
		// An add racing the delete of its principal leaves no row naming it.
		h := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "ops", ""))
		go func() { errs <- s.AddClientPrincipal(ctx, carol, c.ID, h.ID) }()
		go func() { errs <- s.DeleteGroup(ctx, carol, h.ID) }()
		for range 2 {
			if err := <-errs; err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("race: %v", err)
			}
		}
		if err := gdb.Model(&ClientPrincipal{}).Where("principal_id = ?", h.ID).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("rows naming the deleted group: %d %v", n, err)
		}
	})
}

func sp(v string) *string { return &v }

// principalsOf lists a client's principals, every one, in listing order.
func principalsOf(t *testing.T, s *Service, clientID uuid.UUID) []Item {
	t.Helper()
	return must[Page](t)(s.Find(ctx, ObjectQuery{PrincipalOf: &clientID, Allowed: Unrestricted(), Limit: 500})).Items
}

// settingsRows counts the settings rows stored for id.
func settingsRows(t *testing.T, gdb *gorm.DB, id uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := gdb.Model(&Settings{}).Where("id = ?", id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestThemeStore(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "crm", Name: "CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))

		// Nothing stored.
		def, cl := must2(t)(s.PageSettings(ctx, "crm"))
		if !def.IsZero() || !cl.IsZero() || !def.UpdatedAt.IsZero() {
			t.Errorf("empty: %+v %+v", def, cl)
		}

		// Default only.
		msg := strings.Repeat("Ünïcødé ✓ ", 50) // 500 characters, multibyte
		st := must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Wordmark: sp("ACME"), Message: sp(msg), Accent: sp("#0B5CAD")}))
		if st.Theme.Accent != "#0b5cad" || !st.UpdatedAt.Equal(s.ts()) {
			t.Errorf("default written: %+v", st)
		}
		def, cl = must2(t)(s.PageSettings(ctx, "crm"))
		if def.Theme.Wordmark != "ACME" || def.Theme.Message != strings.TrimSpace(msg) || !cl.IsZero() {
			t.Errorf("default only: %+v %+v", def, cl)
		}

		// Both; an unknown slug and the admin client's give the default alone.
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("Sign in to Sales CRM")}))
		def, cl = must2(t)(s.PageSettings(ctx, "crm"))
		if def.Theme.Wordmark != "ACME" || cl.ID != crm.ID || cl.Theme.Heading != "Sign in to Sales CRM" {
			t.Errorf("both: %+v %+v", def, cl)
		}
		if err := gdb.Create(&Settings{ID: AdminClientID, Theme: Theme{Heading: "admin"}, UpdatedAt: s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		for _, slug := range []string{"nope", "idp-admin", ""} {
			def, cl = must2(t)(s.PageSettings(ctx, slug))
			if def.Theme.Wordmark != "ACME" || !cl.IsZero() {
				t.Errorf("%q: %+v %+v", slug, def, cl)
			}
		}
		if _, own, found, err := s.SettingsPair(ctx, AdminClientID); err != nil || found || !own.IsZero() {
			t.Errorf("pair of the admin client: %v %v %+v", err, found, own)
		}
		if _, own, found, err := s.SettingsPair(ctx, crm.ID); err != nil || !found || own.Theme.Heading == "" {
			t.Errorf("pair of crm: %v %v %+v", err, found, own)
		}
		if got := must[Settings](t)(s.Settings(ctx, crm.ID)); got.Theme.Heading != "Sign in to Sales CRM" || got.Theme.Wordmark != "" {
			t.Errorf("crm's own: %+v", got)
		}

		// Not a client: ErrNotFound, for the admin client too.
		_, err = s.UpdateTheme(ctx, carol, alice.ID, ThemePatch{Heading: sp("x")})
		wantErr(t, err, ErrNotFound)
		_, err = s.UpdateTheme(ctx, carol, AdminClientID, ThemePatch{Heading: sp("x")})
		wantErr(t, err, ErrNotFound)

		// Images round-trip byte for byte; a text patch keeps them.
		logo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(480, 120))))
		bg := must[ThemeImage](t)(NormalizeBackground(ctx, webpSolid(2560, 1600, 10, 120, 60)))
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo))
		st = must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "background", &bg))
		if st.Theme.BackgroundDigest != bg.Digest || st.Theme.LogoType != "image/png" {
			t.Errorf("after images: %+v", st.Theme)
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#c2410c")}))
		for which, want := range map[string]ThemeImage{"logo": logo, "background": bg} {
			got := must[ThemeImage](t)(s.ThemeImage(ctx, crm.ID, which))
			if !bytes.Equal(got.Data, want.Data) || got.Digest != want.Digest || got.ContentType != want.ContentType {
				t.Errorf("%s changed", which)
			}
			ct, d := must2s(t)(s.ThemeImageDigest(ctx, crm.ID, which))
			if ct != want.ContentType || d != want.Digest {
				t.Errorf("%s digest %s %s", which, ct, d)
			}
		}
		_, _, err = s.ThemeImageDigest(ctx, DefaultSettingsID, "logo")
		wantErr(t, err, ErrNotFound)
		_, err = s.ThemeImage(ctx, DefaultSettingsID, "logo")
		wantErr(t, err, ErrNotFound)

		// Audit: one event per write, the images described, never their bytes; no-ops record nothing.
		evs := events(t, gdb, "theme.update")
		if len(evs) != 5 {
			t.Fatalf("%d theme.update events", len(evs))
		}
		if evs[0].Target() != RootID || evs[0].Kind() != KindFolder || !strings.Contains(evs[0].Detail, `"theme":"default"`) ||
			!strings.Contains(evs[0].Detail, `"accent":["","#0b5cad"]`) {
			t.Errorf("default event: %+v", evs[0])
		}
		if evs[1].Target() != crm.ID || !strings.Contains(evs[1].Detail, `"client_id":"crm"`) || !strings.Contains(evs[1].Detail, `"heading":["","Sign in to Sales CRM"]`) {
			t.Errorf("crm event: %+v", evs[1])
		}
		if !strings.Contains(evs[3].Detail, `"background":[null,{"bytes":`+strconv.Itoa(len(bg.Data))+`,"content_type":"image/jpeg","height":1600,"width":2560}]`) ||
			len(evs[3].Detail) > 300 || strings.Contains(evs[3].Detail, bg.Digest) {
			t.Errorf("image event: %s", evs[3].Detail)
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#C2410C"), Heading: sp(" Sign in to Sales CRM ")}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo))
		must[Settings](t)(s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", nil))
		if n := len(events(t, gdb, "theme.update")); n != 5 {
			t.Errorf("no-ops recorded: %d events", n)
		}
		st = must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", nil))
		if st.Theme.LogoDigest != "" {
			t.Errorf("logo kept: %+v", st.Theme)
		}
		evs = events(t, gdb, "theme.update")
		if d := evs[len(evs)-1].Detail; !strings.Contains(d, `"logo":[{"bytes":`) || !strings.Contains(d, `"height":120,"width":480},null]`) {
			t.Errorf("removal event: %s", d)
		}

		// Emptying deletes the row.
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "background", nil))
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("")}))
		if n := settingsRows(t, gdb, crm.ID); n != 1 {
			t.Errorf("%d rows before emptying", n)
		}
		st = must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("")}))
		if n := settingsRows(t, gdb, crm.ID); n != 0 || !st.IsZero() || !st.UpdatedAt.IsZero() {
			t.Errorf("emptied: %d rows, %+v", n, st)
		}

		// Deleting the client deletes its theme, recorded by client.delete alone.
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo))
		before := len(events(t, gdb, "theme.update"))
		if err := s.DeleteClient(ctx, carol, crm.ID); err != nil {
			t.Fatal(err)
		}
		if n := settingsRows(t, gdb, crm.ID); n != 0 {
			t.Errorf("%d rows after the client's deletion", n)
		}
		if n := len(events(t, gdb, "theme.update")); n != before {
			t.Errorf("theme.update recorded on delete")
		}
		if n := len(events(t, gdb, "client.delete")); n != 1 {
			t.Errorf("%d client.delete events", n)
		}
	})
}

func TestThemeConcurrent(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		// Two first writes: both succeed, both fields kept.
		errs := make(chan error, 2)
		go func() { _, err := s.UpdateTheme(ctx, carol, c.ID, ThemePatch{Heading: sp("Wiki")}); errs <- err }()
		go func() { _, err := s.UpdateTheme(ctx, carol, c.ID, ThemePatch{Accent: sp("#0b5cad")}); errs <- err }()
		for range 2 {
			if err := <-errs; err != nil {
				t.Errorf("concurrent write: %v", err)
			}
		}
		if st := must[Settings](t)(s.Settings(ctx, c.ID)); st.Theme.Heading != "Wiki" || st.Theme.Accent != "#0b5cad" {
			t.Errorf("lost update: %+v", st.Theme)
		}
		// The same for the default.
		go func() {
			_, err := s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Wordmark: sp("ACME")})
			errs <- err
		}()
		go func() {
			_, err := s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Message: sp("Hi")})
			errs <- err
		}()
		for range 2 {
			if err := <-errs; err != nil {
				t.Errorf("concurrent default write: %v", err)
			}
		}
		if st := must[Settings](t)(s.Settings(ctx, DefaultSettingsID)); st.Theme.Wordmark != "ACME" || st.Theme.Message != "Hi" {
			t.Errorf("lost default update: %+v", st.Theme)
		}
		// A write racing the client's deletion leaves no row.
		go func() { _, err := s.UpdateTheme(ctx, carol, c.ID, ThemePatch{Message: sp("Racing")}); errs <- err }()
		go func() { errs <- s.DeleteClient(ctx, carol, c.ID) }()
		for range 2 {
			if err := <-errs; err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("race: %v", err)
			}
		}
		if n := settingsRows(t, gdb, c.ID); n != 0 {
			t.Errorf("%d rows left by the race", n)
		}
	})
}

func must2(t *testing.T) func(a, b Settings, err error) (Settings, Settings) {
	return func(a, b Settings, err error) (Settings, Settings) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a, b
	}
}

func must2s(t *testing.T) func(a, b string, err error) (string, string) {
	return func(a, b string, err error) (string, string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return a, b
	}
}

// A user's own saves racing an administrator's disable never enable the account again (S-01): each
// update writes back what it read, so it reads under the row's lock.
func TestUpdateUserConcurrentDisable(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		off := false
		done := make(chan error, 9)
		go func() {
			done <- func() error { _, err := s.UpdateUser(ctx, carol, alice.ID, UserPatch{Enabled: &off}); return err }()
		}()
		for i := range 8 {
			go func() {
				name := fmt.Sprintf("Alice %d", i)
				_, err := s.UpdateUser(ctx, carol, alice.ID, UserPatch{DisplayName: &name})
				done <- err
			}()
		}
		for range 9 {
			if err := <-done; err != nil {
				t.Errorf("update: %v", err)
			}
		}
		if got := must[User](t)(s.User(ctx, alice.ID)); got.Enabled {
			t.Error("the disable was undone by a concurrent save")
		}
	})
}
