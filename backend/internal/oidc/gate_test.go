package oidc

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// must fails the test on err.
func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// folder creates a folder under parent.
func (f *fx) folder(parent uuid.UUID, name string) directory.Folder {
	f.t.Helper()
	d, err := f.dir.CreateFolder(ctx, directory.System, parent, name)
	f.must(err)
	return d
}

// user creates an enabled user in folderID.
func (f *fx) user(folderID uuid.UUID, name string) directory.User {
	f.t.Helper()
	u, err := f.dir.CreateUser(ctx, directory.System, folderID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
	f.must(err)
	return u
}

// list replaces c's principals with ids.
func (f *fx) list(c directory.Client, ids ...uuid.UUID) {
	f.t.Helper()
	ps, err := f.dir.ClientPrincipals(ctx, c.ID)
	f.must(err)
	for _, p := range ps {
		f.must(f.dir.RemoveClientPrincipal(ctx, directory.System, c.ID, p.ID))
	}
	for _, id := range ids {
		f.must(f.dir.AddClientPrincipal(ctx, directory.System, c.ID, id))
	}
}

func TestAdmitted(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		staff := f.folder(directory.RootID, "staff")
		eng := f.folder(staff.ID, "engineering")
		qa := f.folder(eng.ID, "qa")
		sales := f.folder(staff.ID, "sales")
		wikiF := f.folder(f.folder(directory.RootID, "apps").ID, "wiki")
		f.must(f.dir.Move(ctx, directory.System, f.alice.ID, sales.ID))
		bob, dave, erin, carol := f.user(eng.ID, "bob"), f.user(qa.ID, "dave"), f.user(sales.ID, "erin"), f.user(directory.RootID, "carol")
		no := false
		_, err := f.dir.UpdateUser(ctx, directory.System, erin.ID, directory.UserPatch{Enabled: &no})
		f.must(err)
		editors, err := f.dir.CreateGroup(ctx, directory.System, wikiF.ID, "wiki-editors", "")
		f.must(err)
		leads, err := f.dir.CreateGroup(ctx, directory.System, eng.ID, "engineering-leads", "")
		f.must(err)
		f.must(f.dir.AddMember(ctx, directory.System, editors.ID, f.alice.ID, nil, ""))
		f.must(f.dir.AddMember(ctx, directory.System, editors.ID, leads.ID, nil, ""))
		f.must(f.dir.AddMember(ctx, directory.System, leads.ID, dave.ID, nil, ""))
		soon := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
		f.must(f.dir.AddMember(ctx, directory.System, editors.ID, carol.ID, &soon, ""))

		admitted := func(userID uuid.UUID, now time.Time) bool {
			t.Helper()
			c, err := f.dir.Client(ctx, f.wiki.ID)
			f.must(err)
			ok, _, _, err := Admitted(gdb, c, userID, now)
			f.must(err)
			return ok
		}
		now, later := time.Now(), time.Now().Add(2*time.Hour)
		for _, tc := range []struct {
			name   string
			list   []uuid.UUID
			user   uuid.UUID
			at     time.Time
			expect bool
		}{
			{"empty list", nil, f.alice.ID, now, false},
			{"listed user", []uuid.UUID{carol.ID}, carol.ID, now, true},
			{"unlisted user", []uuid.UUID{carol.ID}, f.alice.ID, now, false},
			{"group, direct", []uuid.UUID{editors.ID}, f.alice.ID, now, true},
			{"group, nested", []uuid.UUID{editors.ID}, dave.ID, now, true},
			{"group, membership not yet expired", []uuid.UUID{editors.ID}, carol.ID, now, true},
			{"group, membership expired", []uuid.UUID{editors.ID}, carol.ID, later, false},
			{"own folder", []uuid.UUID{eng.ID}, bob.ID, now, true},
			{"ancestor folder", []uuid.UUID{staff.ID}, dave.ID, now, true},
			{"root folder", []uuid.UUID{directory.RootID}, dave.ID, now, true},
			{"sibling folder", []uuid.UUID{sales.ID}, bob.ID, now, false},
			{"folder holding a group", []uuid.UUID{wikiF.ID}, f.alice.ID, now, false},
			{"disabled user in a listed folder", []uuid.UUID{staff.ID}, erin.ID, now, false},
		} {
			f.list(f.wiki, tc.list...)
			if got := admitted(tc.user, tc.at); got != tc.expect {
				t.Errorf("%s: admitted %v, want %v", tc.name, got, tc.expect)
			}
		}

		// The built-in admin client admits an active user without any row.
		if ok, _, _, err := Admitted(gdb, *f.s.admin, bob.ID, now); err != nil || !ok {
			t.Errorf("idp-admin: %v %v", ok, err)
		}
		if ok, _, _, err := Admitted(gdb, *f.s.admin, erin.ID, now); err != nil || ok {
			t.Errorf("idp-admin, disabled user: %v %v", ok, err)
		}
	})
}

// TestMoveAdmission is design Decision 7: alice moves from staff/sales to staff/engineering.
func TestMoveAdmission(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		staff := f.folder(directory.RootID, "staff")
		eng, sales := f.folder(staff.ID, "engineering"), f.folder(staff.ID, "sales")
		f.must(f.dir.Move(ctx, directory.System, f.alice.ID, sales.ID))
		launch := "https://wiki.example.org/"
		wiki, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{LaunchURL: &launch})
		f.must(err)
		f.wiki = wiki
		f.list(f.wiki, eng.ID)
		crm, _ := f.client(directory.ClientInput{Slug: "crm", Name: "CRM", Confidential: true, LaunchURL: "https://crm.example.org/",
			GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		f.list(crm, sales.ID)
		apps := func() []string {
			t.Helper()
			as, err := f.s.Applications(ctx, f.alice.ID)
			f.must(err)
			var out []string
			for _, a := range as {
				out = append(out, a.ClientID)
			}
			return out
		}
		authorize := func(c directory.Client) Outcome {
			t.Helper()
			_, sess := f.login("")
			res, err := f.s.Authorize(ctx, url.Values{"client_id": {c.Slug}, "redirect_uri": {c.RedirectURIs[0]}, "response_type": {"code"},
				"scope": {"openid"}, "code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}}, sess)
			f.must(err)
			return res.Outcome
		}

		_, sess := f.login("")
		tr := f.tokens(crm, sess, "openid offline_access")
		if o := authorize(f.wiki); o != Denied {
			t.Errorf("wiki before the move: %v", o)
		}
		if got := apps(); !equalJSON(got, []string{"crm"}) {
			t.Errorf("My apps before the move: %v", got)
		}

		f.must(f.dir.Move(ctx, directory.System, f.alice.ID, eng.ID))
		if o := authorize(f.wiki); o != Redirect {
			t.Errorf("wiki after the move: %v", o)
		}
		if got := apps(); !equalJSON(got, []string{"wiki"}) {
			t.Errorf("My apps after the move: %v", got)
		}
		if _, err := f.s.UserInfo(ctx, tr.AccessToken); !errors.Is(err, errToken) {
			t.Errorf("crm userinfo after the move: %v", err)
		}
		if _, err := f.refresh(crm, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("crm refresh after the move: %v", err)
		}
		var n int64
		f.must(gdb.Model(&grant{}).Where("client_id = ?", crm.ID).Count(&n).Error)
		if n != 0 {
			t.Errorf("crm grants after the refused refresh: %d", n)
		}

		// Moving back does not revive the revoked sign-in.
		f.must(f.dir.Move(ctx, directory.System, f.alice.ID, sales.ID))
		if _, err := f.refresh(crm, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("crm refresh after moving back: %v", err)
		}
	})
}
