package directory

import (
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// TestClientRequirement: a client's sign-in requirement columns (directory › Client sign-in
// requirement): defaults, a method the server does not offer refused, the change audited, a
// method kept when the server narrows later.
func TestClientRequirement(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		in := ClientInput{Slug: "crm", Name: "CRM", GrantTypes: []string{GrantAuthorizationCode},
			RedirectURIs: []string{"https://crm.example.org/cb"}}
		crm, _, err := s.CreateClient(ctx, carol, RootID, in)
		if err != nil {
			t.Fatal(err)
		}
		if got := must[Client](t)(s.Client(ctx, crm.ID)).Req; !reflect.DeepEqual(got, ClientRequirement{}) {
			t.Errorf("new client: %+v", got)
		}

		// Created with a requirement.
		in.Slug, in.Name = "gitlab", "GitLab"
		in.RequireSecondFactor, in.SecondFactorMethods, in.RefuseMailFallback = true, []string{"passkey"}, true
		gitlab := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if got := must[Client](t)(s.Client(ctx, gitlab.ID)).Req; !reflect.DeepEqual(got,
			ClientRequirement{RequireSecondFactor: true, Methods: []string{"passkey"}, RefuseMailFallback: true}) {
			t.Errorf("created: %+v", got)
		}
		for _, bad := range [][]string{{"mail"}, {"totp", "totp"}, {"sms"}} {
			_, err := s.UpdateClient(ctx, carol, crm.ID, ClientPatch{SecondFactorMethods: &bad})
			wantInvalid(t, err, "second_factor_methods")
		}

		// Audited like its other settings.
		before := len(events(t, gdb, "client.update"))
		must[Client](t)(s.UpdateClient(ctx, carol, crm.ID, ClientPatch{RequireSecondFactor: bp(true),
			RequireUserVerification: bp(true), RefusePasskeyAlone: bp(true), SecondFactorMethods: msp("passkey", "totp")}))
		evs := events(t, gdb, "client.update")
		if len(evs) != before+1 {
			t.Fatalf("events %d, want %d", len(evs), before+1)
		}
		d := evs[len(evs)-1].Detail
		for _, want := range []string{`"require_second_factor":[false,true]`, `"second_factor_methods":[[],["totp","passkey"]]`,
			`"require_user_verification":[false,true]`, `"refuse_passkey_alone":[false,true]`} {
			if !strings.Contains(d, want) {
				t.Errorf("detail %s lacks %s", d, want)
			}
		}

		// The server narrows: the client keeps its list; a write naming the method is refused, and
		// an unchanged list is no change.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("totp"))}, nil))
		if got := must[Client](t)(s.Client(ctx, gitlab.ID)).Req.Methods; !slices.Equal(got, []string{"passkey"}) {
			t.Errorf("after the server narrowed: %v", got)
		}
		_, err = s.UpdateClient(ctx, carol, crm.ID, ClientPatch{SecondFactorMethods: msp("passkey")})
		wantInvalid(t, err, "second_factor_methods")
		if got := must[Client](t)(s.Client(ctx, crm.ID)).Req.Methods; !slices.Equal(got, []string{"totp", "passkey"}) {
			t.Errorf("refused write changed %v", got)
		}
		must[Client](t)(s.UpdateClient(ctx, carol, gitlab.ID, ClientPatch{SecondFactorMethods: msp("passkey"), Name: new("GitLab CE")}))
		must[Client](t)(s.UpdateClient(ctx, carol, crm.ID, ClientPatch{SecondFactorMethods: msp()}))
		if got := must[Client](t)(s.Client(ctx, crm.ID)).Req.Methods; len(got) != 0 {
			t.Errorf("emptied: %v", got)
		}
		in.Slug = "harbor"
		_, _, err = s.CreateClient(ctx, carol, RootID, in)
		wantInvalid(t, err, "second_factor_methods")
	})
}

func must3(t *testing.T) func(Client, string, error) Client {
	return func(c Client, _ string, err error) Client {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
}

// TestCheckMeetable: a configuration leaving the server's or the admin app's requirement
// unmeetable refuses the start, naming the configured fields; admin_require_second_factor=false
// relaxes only the admin app (tasks 3.3, 3.4).
func TestCheckMeetable(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		if err := s.CheckMeetable(ctx); err != nil {
			t.Errorf("built-ins: %v", err)
		}
		// IDP_SETTING_SECOND_FACTOR_METHODS=none while required, nothing else: the floor.
		configure(t, s, &Configured{Default: ConfiguredScope{
			Settings: Settings{Policy: Policy{SecondFactorMethods: sp("")}},
			Source:   map[string]string{"second_factor_methods": "IDP_SETTING_SECOND_FACTOR_METHODS"},
		}})
		err := s.CheckMeetable(ctx)
		if err == nil || !strings.Contains(err.Error(), "IDP_SETTING_SECOND_FACTOR_METHODS") || !strings.Contains(err.Error(), "the server's") {
			t.Errorf("unmeetable floor: %v", err)
		}
		// The admin app's methods none of the server's: both named.
		configure(t, s, &Configured{File: "/etc/idp/settings.yaml", Default: ConfiguredScope{
			Settings: Settings{Policy: Policy{SecondFactorMethods: sp("totp"), AdminSecondFactorMethods: sp("passkey")}},
			Source: map[string]string{"second_factor_methods": "IDP_SETTING_SECOND_FACTOR_METHODS",
				"admin_second_factor_methods": "IDP_SETTINGS_FILE"},
		}})
		err = s.CheckMeetable(ctx)
		if err == nil || !strings.Contains(err.Error(), "leaves the admin app's requirement") ||
			!strings.Contains(err.Error(), "IDP_SETTING_SECOND_FACTOR_METHODS") || !strings.Contains(err.Error(), "IDP_SETTINGS_FILE default.admin_second_factor_methods") {
			t.Errorf("unmeetable admin app: %v", err)
		}
		// No method, the mail fallback on: meetable.
		configure(t, s, &Configured{Default: ConfiguredScope{
			Settings: Settings{Policy: Policy{SecondFactorMethods: sp(""), MailFallback: bp(true)}},
			Source:   src("second_factor_methods", "mail_fallback"),
		}})
		if err := s.CheckMeetable(ctx); err != nil {
			t.Errorf("mail fallback: %v", err)
		}
		// Break-glass: the admin app accepts a password alone; the floor is unchanged.
		configure(t, s, &Configured{Default: ConfiguredScope{
			Settings: Settings{Policy: Policy{AdminRequireSecondFactor: bp(false), SecondFactorRequired: bp(false)}},
			Source:   src("admin_require_second_factor", "second_factor_required"),
		}})
		p := must[SignInPolicy](t)(s.Policy(ctx))
		if !p.Admin().Meets("password") || !p.Floor().Meets("password") || p.For(ClientRequirement{RequireSecondFactor: true}).Meets("password") {
			t.Errorf("break-glass with nothing required: %+v", p)
		}
		configure(t, s, &Configured{Default: ConfiguredScope{
			Settings: Settings{Policy: Policy{AdminRequireSecondFactor: bp(false)}},
			Source:   src("admin_require_second_factor"),
		}})
		p = must[SignInPolicy](t)(s.Policy(ctx))
		if p.Admin().Meets("password") || p.Floor().Meets("password") {
			t.Errorf("break-glass looser than the server's floor: %+v", p)
		}
		// Never stored, never patched.
		if st := storedRow(t, gdb, DefaultSettingsID); st.Policy.AdminRequireSecondFactor != nil {
			t.Error("admin_require_second_factor stored")
		}
	})
}

// TestUnreadableMethods: a stored list of methods that cannot be read counts nothing (strict),
// never the server's: the client's and the admin app's requirement become unmeetable, and it is
// logged without its text.
func TestUnreadableMethods(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		var logs strings.Builder
		s = New(gdb, slog.New(slog.NewTextHandler(&logs, nil)))
		in := ClientInput{Slug: "harbor", Name: "Harbor", GrantTypes: []string{GrantAuthorizationCode},
			RedirectURIs: []string{"https://harbor.example.org/cb"}}
		harbor := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if err := gdb.Table("clients").Where("id = ?", harbor.ID).Update("second_factor_methods", "sms,secret-x").Error; err != nil {
			t.Fatal(err)
		}
		c := must[Client](t)(s.Client(ctx, harbor.ID))
		p := must[SignInPolicy](t)(s.Policy(ctx))
		if r := p.For(c.Req); !r.Unmeetable() || r.Meets("password totp") {
			t.Errorf("unreadable client list: %+v", r)
		}
		if !strings.Contains(logs.String(), "column=clients.second_factor_methods client_id=harbor") || strings.Contains(logs.String(), "secret-x") {
			t.Errorf("log: %s", logs.String())
		}
		// A write of a readable list repairs it.
		must[Client](t)(s.UpdateClient(ctx, carol, harbor.ID, ClientPatch{SecondFactorMethods: msp("totp")}))
		if c := must[Client](t)(s.Client(ctx, harbor.ID)); p.For(c.Req).Unmeetable() {
			t.Errorf("after repair: %+v", c.Req)
		}

		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{AdminSecondFactorMethods: change(msp("totp"))}, nil)) // the row exists
		if err := gdb.Table("settings").Where("id = ?", DefaultSettingsID).Update("admin_second_factor_methods", "nonsense").Error; err != nil {
			t.Fatal(err)
		}
		p = must[SignInPolicy](t)(s.Policy(ctx))
		if !p.Admin().Unmeetable() || p.Floor().Unmeetable() {
			t.Errorf("unreadable admin list: %+v", p.Admin())
		}
		if !strings.Contains(logs.String(), "column=settings.admin_second_factor_methods") {
			t.Errorf("log: %s", logs.String())
		}
	})
}
