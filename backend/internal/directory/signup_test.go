package directory

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func idp(id uuid.UUID) *uuid.UUID { return &id }

// idpp is a patch value for the folder: unset as idpp(nil).
func idpp(id *uuid.UUID) **uuid.UUID { return &id }

func TestSignupMigration(t *testing.T) {
	dbtest.EachUpTo(t, 15, func(t *testing.T, gdb *gorm.DB) {
		created := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
		id := uuid.Must(uuid.NewV7())
		if err := gdb.Exec(`INSERT INTO users (id, folder_id, username, username_key, email, email_key, display_name,
			display_name_key, given_name, family_name, enabled, created_at, updated_at)
			VALUES (?, ?, 'old', 'old', 'old@example.org', 'old@example.org', 'old', 'old', '', '', ?, ?, ?)`,
			id, RootID, true, created, created).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Exec(`INSERT INTO settings (id, wordmark, heading, message, accent, logo_type, logo_digest,
			background_type, background_digest, require_mfa, overridable, updated_at)
			VALUES (?, 'ACME', '', '', '', '', '', '', '', ?, 'require_mfa', ?)`, DefaultSettingsID, true, created).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Migrate(context.Background(), gdb); err != nil {
			t.Fatal(err)
		}
		var u User
		if err := gdb.Where("id = ?", id).Take(&u).Error; err != nil {
			t.Fatal(err)
		}
		if u.ApprovedAt == nil || !u.ApprovedAt.Equal(created) || !u.Active(created.Add(time.Hour)) {
			t.Errorf("not backfilled: %v", u.ApprovedAt)
		}
		var st Settings
		if err := gdb.Select(settingsCols).Where("id = ?", DefaultSettingsID).Take(&st).Error; err != nil {
			t.Fatal(err)
		}
		if p := st.Policy; p.AllowSignup != nil || p.RequireApproval != nil || p.SignupFolderID != nil || p.RequireMFA == nil {
			t.Errorf("after 00016: %+v", p)
		}
	})
}

// TestEffectiveSignup drives the rows of self-signup design.md Decision 2 (pure: no database,
// so "deleted" is SignUpFor's concern and not shown here).
func TestEffectiveSignup(t *testing.T) {
	on, off := bp(true), bp(false)
	S, C := idp(uuid.Must(uuid.NewV7())), idp(uuid.Must(uuid.NewV7()))
	type row struct {
		name                string
		defAllow, defAppr   *bool
		defFolder           *uuid.UUID
		ovr                 string
		ownAllow, ownAppr   *bool
		ownFolder           *uuid.UUID
		wantAllow, wantAppr bool
		wantFolder          *uuid.UUID
	}
	for _, r := range []row{
		{"1", nil, nil, nil, "", nil, nil, nil, false, false, nil},
		{"2", on, on, S, "", nil, nil, nil, true, true, S},
		{"3", nil, nil, nil, "allow_signup signup_folder_id", on, nil, C, true, false, C},
		{"4", on, nil, S, "allow_signup", off, nil, nil, false, false, S},
		{"5", nil, on, S, "allow_signup", on, off, C, true, true, S},
		{"6", on, nil, S, "signup_folder_id", nil, nil, C, true, false, C},
		{"7", on, nil, S, "", nil, nil, nil, true, false, S},
		{"8", on, nil, nil, "", nil, nil, nil, true, false, nil},
	} {
		def := Settings{Policy: Policy{AllowSignup: r.defAllow, RequireApproval: r.defAppr, SignupFolderID: r.defFolder, Overridable: r.ovr}}
		own := Settings{Policy: Policy{AllowSignup: r.ownAllow, RequireApproval: r.ownAppr, SignupFolderID: r.ownFolder}}
		got := Effective(def, own)
		if got.AllowSignup != r.wantAllow || got.RequireApproval != r.wantAppr || !eqUUID(got.SignupFolderID, r.wantFolder) {
			t.Errorf("row %s: %+v", r.name, got)
		}
	}
	// idp-admin: never an own row.
	if got := Effective(Settings{Policy: Policy{AllowSignup: on, RequireApproval: on, SignupFolderID: S, Overridable: "allow_signup"}}, Settings{}); !got.AllowSignup || !got.RequireApproval || got.SignupFolderID != S {
		t.Errorf("idp-admin: %+v", got)
	}
}

func TestSignUpFor(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm := must[Client](t)(func() (Client, error) {
			c, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "crm", Name: "CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
			return c, err
		}())
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		crmSignups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "crm-signups"))
		su := func(slug string) SignUp { t.Helper(); return must[SignUp](t)(s.SignUpFor(ctx, slug)) }

		// Nothing set: closed everywhere; crm without a row is still the scope crm.
		if g := su("crm"); g.Open || g.ClientID != "crm" {
			t.Errorf("nothing set: %+v", g)
		}
		if g := su("nope"); g.Open || g.ClientID != "" {
			t.Errorf("unknown: %+v", g)
		}
		if g := su("idp-admin"); g.ClientID != "" {
			t.Errorf("idp-admin: %+v", g)
		}
		// On without a folder: closed.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{AllowSignup: bpp(bp(true))}))
		if g := su(""); g.Open {
			t.Errorf("no folder: %+v", g)
		}
		// With a folder and approval: open for the default, the unknown client, idp-admin and crm.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{SignupFolderID: idpp(&signups.ID), RequireApproval: bpp(bp(true))}))
		for _, slug := range []string{"", "nope", "idp-admin", "crm"} {
			if g := su(slug); !g.Open || g.Folder.ID != signups.ID || !g.Approval {
				t.Errorf("%q: %+v", slug, g)
			}
		}
		// Locked folder: crm's own folder kept but ignored.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"signup_folder_id"}}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{SignupFolderID: idpp(&crmSignups.ID)}))
		if g := su("crm"); g.Folder.ID != crmSignups.ID || g.ClientID != "crm" {
			t.Errorf("crm's folder: %+v", g)
		}
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{}}))
		if g := su("crm"); g.Folder.ID != signups.ID {
			t.Errorf("locked folder: %+v", g)
		}
		// Deleted folder (a dangling id): closed for its scopes, not replaced.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"signup_folder_id"}}))
		if err := s.DeleteFolder(ctx, carol, crmSignups.ID); err != nil {
			t.Fatal(err)
		}
		if g := su("crm"); g.Open {
			t.Errorf("deleted folder: %+v", g)
		}
		if g := su(""); !g.Open {
			t.Errorf("default after crm's folder deleted: %+v", g)
		}
		if st := must[Settings](t)(s.Settings(ctx, crm.ID)); st.Policy.SignupFolderID == nil || *st.Policy.SignupFolderID != crmSignups.ID {
			t.Errorf("dangling id not kept: %+v", st.Policy)
		}
	})
}

func TestUpdatePolicySignup(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		other := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "other"))
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))

		def, _ := must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{
			AllowSignup: bpp(bp(true)), RequireApproval: bpp(bp(false)), SignupFolderID: idpp(&signups.ID),
			Overridable: &[]string{"signup_folder_id", "allow_signup", "require_approval"},
		}))
		if p := def.Policy; !*p.AllowSignup || *p.RequireApproval || *p.SignupFolderID != signups.ID || p.Overridable != "allow_signup require_approval signup_folder_id" {
			t.Errorf("set: %+v", p)
		}
		evs := events(t, gdb, "policy.update")
		var d struct {
			Changes map[string][2]any `json:"changes"`
		}
		_ = json.Unmarshal([]byte(evs[len(evs)-1].Detail), &d)
		if f := d.Changes["signup_folder_id"]; f[0] != nil || f[1] != signups.ID.String() {
			t.Errorf("folder audited as %v", f)
		}

		// Not a folder, missing: refused naming the field.
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{SignupFolderID: idpp(&alice.ID)})
		wantInvalid(t, err, "signup_folder_id")
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{SignupFolderID: idpp(idp(uuid.Must(uuid.NewV7())))})
		wantInvalid(t, err, "signup_folder_id")

		// Client: own values, then unset.
		_, own := must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{SignupFolderID: idpp(&other.ID), AllowSignup: bpp(bp(false))}))
		if *own.Policy.SignupFolderID != other.ID || *own.Policy.AllowSignup {
			t.Errorf("client: %+v", own.Policy)
		}
		_, own = must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{SignupFolderID: idpp(nil), AllowSignup: bpp(nil)}))
		if !own.Policy.IsZero() || settingsRows(t, gdb, crm.ID) != 0 {
			t.Errorf("unset: %+v", own.Policy)
		}
		// Locked: 409 path for each sign-up field.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{}}))
		for name, p := range map[string]PolicyPatch{
			"allow_signup":     {AllowSignup: bpp(bp(true))},
			"require_approval": {RequireApproval: bpp(bp(true))},
			"signup_folder_id": {SignupFolderID: idpp(&other.ID)},
		} {
			_, _, err := s.UpdatePolicy(ctx, carol, crm.ID, p)
			var le *LockedError
			if !errors.As(err, &le) || le.Field != name {
				t.Errorf("%s locked: %v", name, err)
			}
		}
		// Unset on the default.
		def, _ = must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{SignupFolderID: idpp(nil)}))
		if def.Policy.SignupFolderID != nil {
			t.Errorf("default unset: %+v", def.Policy)
		}
	})
}

func TestApprovedAtCreation(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		s.Bootstrap(ctx, "admin", "admin@example.org")
		dave := must[User](t)(s.CreateUser(ctx, carol, RootID, user("dave")))
		for _, name := range []string{"admin", "dave"} {
			u := must[User](t)(s.UserByLogin(ctx, name))
			if u.ApprovedAt == nil || !u.ApprovedAt.Equal(u.CreatedAt) {
				t.Errorf("%s: approved %v, created %v", name, u.ApprovedAt, u.CreatedAt)
			}
		}
		if dave.ApprovedAt == nil {
			t.Error("CreateUser's answer without approved_at")
		}
	})
}

func TestSignUpUser(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		in := UserInput{Username: "nina", Email: "nina@example.org", DisplayName: "Nina Ruiz"}
		id := uuid.Must(uuid.NewV7())
		var inThen bool
		nina, err := s.SignUpUser(ctx, id, signups.ID, in, true, "crm", func(tx *gorm.DB, u User) error {
			var n int64
			tx.Model(&User{}).Where("id = ?", u.ID).Count(&n)
			inThen = n == 1
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !inThen || nina.ID != id || nina.FolderID != signups.ID || !nina.Enabled || !nina.Awaiting() || nina.Active(s.now()) {
			t.Errorf("awaiting: %+v (then saw user: %v)", nina, inThen)
		}
		ev := events(t, gdb, "user.create")
		last := ev[len(ev)-1]
		var d map[string]any
		_ = json.Unmarshal([]byte(last.Detail), &d)
		if last.ActorID == nil || *last.ActorID != id || last.ActorName != "nina" || d["via"] != "signup" || d["client_id"] != "crm" || d["awaiting"] != true {
			t.Errorf("event: %+v %s", last, last.Detail)
		}
		// Approved at creation.
		omar := must[User](t)(s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), signups.ID, UserInput{Username: "omar", Email: "omar@example.org"}, false, "", nil))
		if omar.Awaiting() || !omar.Active(s.now()) || omar.DisplayName != "omar" {
			t.Errorf("approved: %+v", omar)
		}
		// then fails: nothing left.
		before := len(events(t, gdb, "user.create"))
		pid := uuid.Must(uuid.NewV7())
		_, err = s.SignUpUser(ctx, pid, signups.ID, UserInput{Username: "pat", Email: "pat@example.org"}, false, "", func(*gorm.DB, User) error {
			return errors.New("boom")
		})
		if err == nil {
			t.Error("then's error lost")
		}
		if _, err := s.User(ctx, pid); !errors.Is(err, ErrNotFound) || len(events(t, gdb, "user.create")) != before {
			t.Errorf("then failed but user or event left: %v", err)
		}
		// The same id again, a taken username, a deleted folder.
		_, err = s.SignUpUser(ctx, id, signups.ID, UserInput{Username: "nina2", Email: "nina2@example.org"}, false, "", nil)
		wantErr(t, err, ErrConflict)
		_, err = s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), signups.ID, UserInput{Username: "NINA", Email: "x@example.org"}, false, "", nil)
		var ce *ConflictError
		if !errors.As(err, &ce) || ce.Field != "username" {
			t.Errorf("taken username: %v", err)
		}
		gone := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "gone"))
		if err := s.DeleteFolder(ctx, carol, gone.ID); err != nil {
			t.Fatal(err)
		}
		_, err = s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), gone.ID, UserInput{Username: "quinn", Email: "quinn@example.org"}, false, "", nil)
		wantErr(t, err, ErrNotFound)
		_, err = s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), signups.ID, UserInput{Username: "a@b", Email: "ab@example.org"}, false, "", nil)
		wantInvalid(t, err, "username")

		// UserCreated survives the deletion.
		if !must[bool](t)(s.UserCreated(ctx, id)) || must[bool](t)(s.UserCreated(ctx, pid)) {
			t.Error("UserCreated before deletion")
		}
		if err := s.DeleteUser(ctx, carol, id); err != nil {
			t.Fatal(err)
		}
		if !must[bool](t)(s.UserCreated(ctx, id)) {
			t.Error("UserCreated false after deletion")
		}
	})
}

func TestValidateUserInput(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		for _, in := range []UserInput{
			{Username: "", Email: "a@example.org"},
			{Username: "a@b", Email: "a@example.org"},
			{Username: "ann", Email: "Ann <a@example.org>"},
			{Username: "ann", Email: "a@example.org", DisplayName: "x​"},
			{Username: "ann", Email: "a@example.org", GivenName: string(make([]rune, 200))},
		} {
			err1 := ValidateUserInput(in)
			_, err2 := s.CreateUser(ctx, carol, RootID, in)
			var a, b *InvalidError
			if !errors.As(err1, &a) || !errors.As(err2, &b) || a.Field != b.Field {
				t.Errorf("%+v: %v / %v", in, err1, err2)
			}
		}
		if err := ValidateUserInput(UserInput{Username: "ann", Email: "a@example.org"}); err != nil {
			t.Error(err)
		}
	})
}

func TestApproveUser(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		nina := must[User](t)(s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), RootID, UserInput{Username: "nina", Email: "nina@example.org"}, true, "", nil))
		// Hidden from the default list, shown by Awaiting.
		find := func(q FindQuery) string {
			t.Helper()
			q.Kind, q.Unscoped, q.Limit = KindUser, true, 50
			return itemNames(must[Page](t)(s.Find(ctx, q)).Items)
		}
		must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		yusuf := user("yusuf")
		past := s.now().Add(-time.Hour)
		yusuf.ExpiresAt = &past
		must[User](t)(s.CreateUser(ctx, carol, RootID, yusuf))
		if got := find(FindQuery{}); got != "alice" {
			t.Errorf("active: %s", got)
		}
		if got := find(FindQuery{Awaiting: true}); got != "nina" {
			t.Errorf("awaiting: %s", got)
		}
		if got := find(FindQuery{Awaiting: true, Inactive: true}); got != "nina" {
			t.Errorf("awaiting, inactive: %s", got)
		}
		if got := find(FindQuery{Inactive: true}); got != "alice,nina,yusuf" {
			t.Errorf("inactive: %s", got)
		}
		// Avatar of an awaiting user: not served.
		a := must[Avatar](t)(NormalizeAvatar(pngBytes(t, testImage(64, 64))))
		if err := s.SetAvatar(ctx, carol, nina.ID, a); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Avatar(ctx, nina.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("awaiting avatar: %v", err)
		}

		// Concurrent pair: one approves, one ErrNotAwaiting, one event.
		errs := make(chan error, 2)
		for range 2 {
			go func() { _, err := s.ApproveUser(ctx, carol, nina.ID); errs <- err }()
		}
		var ok, not int
		for range 2 {
			switch err := <-errs; {
			case err == nil:
				ok++
			case errors.Is(err, ErrNotAwaiting):
				not++
			default:
				t.Errorf("approve: %v", err)
			}
		}
		if ok != 1 || not != 1 || len(events(t, gdb, "user.approve")) != 1 {
			t.Errorf("approve race: %d ok, %d refused, %d events", ok, not, len(events(t, gdb, "user.approve")))
		}
		u := must[User](t)(s.User(ctx, nina.ID))
		if !u.Active(s.now()) || !u.ApprovedAt.Equal(s.ts()) {
			t.Errorf("after approval: %+v", u)
		}
		if _, err := s.Avatar(ctx, nina.ID); err != nil {
			t.Errorf("approved avatar: %v", err)
		}
		_, err := s.ApproveUser(ctx, carol, nina.ID)
		wantErr(t, err, ErrNotAwaiting)
		_, err = s.ApproveUser(ctx, carol, uuid.Must(uuid.NewV7()))
		wantErr(t, err, ErrNotFound)
		ev := events(t, gdb, "user.approve")[0]
		if ev.ActorName != "carol" || ev.Detail != `{"username":"nina"}` || ev.TargetID != nina.ID {
			t.Errorf("event: %+v", ev)
		}
	})
}

func TestSignupClients(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		people := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "people"))
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, people.ID, "signups"))
		sibling := must[Folder](t)(s.CreateFolder(ctx, carol, people.ID, "staff"))
		sales := must[Group](t)(s.CreateGroup(ctx, carol, signups.ID, "sales", ""))
		mk := func(slug string, principal uuid.UUID) Client {
			c, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.AddClientPrincipal(ctx, carol, c.ID, principal); err != nil {
				t.Fatal(err)
			}
			return c
		}
		direct := mk("direct", signups.ID)
		above := mk("above", people.ID)
		mk("group", sales.ID)
		mk("sibling", sibling.ID)
		if err := gdb.Create(&ClientPrincipal{ClientID: AdminClientID, PrincipalID: RootID, PrincipalKind: KindFolder, CreatedAt: s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		got := must[[]uuid.UUID](t)(s.SignupClients(ctx, signups.ID))
		want := []uuid.UUID{direct.ID, above.ID}
		slices.SortFunc(got, func(a, b uuid.UUID) int { return compareUUID(a, b) })
		slices.SortFunc(want, func(a, b uuid.UUID) int { return compareUUID(a, b) })
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
		if got := must[[]uuid.UUID](t)(s.SignupClients(ctx, uuid.Must(uuid.NewV7()))); len(got) != 0 {
			t.Errorf("missing folder: %v", got)
		}
	})
}

func compareUUID(a, b uuid.UUID) int {
	switch {
	case a.String() < b.String():
		return -1
	case a.String() > b.String():
		return 1
	}
	return 0
}
