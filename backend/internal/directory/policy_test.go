package directory

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func bp(v bool) *bool { return &v }

// change is a patch field set to v; change[T](nil) unsets it.
func change[T any](v *T) Change[T] { return Change[T]{Set: true, Value: v} }

func msp(ms ...string) *[]string { return &ms }

// TestMethodsAndFactors: parsing the methods, the factor kinds, and the built-ins of
// EffectivePolicy.
func TestMethodsAndFactors(t *testing.T) {
	if got, ok := ParseMethods([]string{"passkey", "totp"}); !ok || !slices.Equal(got, []string{"totp", "passkey"}) {
		t.Errorf("ParseMethods = %v %v", got, ok)
	}
	for _, bad := range [][]string{{"sms"}, {"mail"}, {"totp", "totp"}, {""}, {"TOTP"}} {
		if _, ok := ParseMethods(bad); ok {
			t.Errorf("ParseMethods(%q) accepted", bad)
		}
	}
	if got, ok := ParseMethods(nil); !ok || got == nil || len(got) != 0 {
		t.Errorf("empty list: %v %v", got, ok)
	}
	if f := Factors("").With(FactorMail, FactorPasskeyUV, FactorPassword, FactorPasskey, FactorMail); f != "password passkey passkey_uv mail" || !f.Has(FactorMail) || f.Has(FactorTOTP) {
		t.Errorf("With: %q", f)
	}

	builtin := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{"totp", "passkey"}, AdminRequireSecondFactor: true}
	if got := EffectivePolicy(Settings{}); !reflect.DeepEqual(got, builtin) {
		t.Errorf("built-ins: %+v", got)
	}
	if got := EffectivePolicy(Settings{Policy: Policy{SecondFactorMethods: sp("bogus")}}); !slices.Equal(got.SecondFactorMethods, Methods) {
		t.Errorf("a stored list that is none: %+v", got)
	}
	folder := uuid.New()
	got := EffectivePolicy(Settings{Policy: Policy{SecondFactorMethods: sp(""), SecondFactorRequired: bp(false),
		PasskeyFirstFactor: bp(true), MailFallback: bp(true), SecondFactorUserVerification: bp(true),
		AdminSecondFactorMethods: sp("passkey"), AdminRequireUserVerification: bp(true), AdminRefusePasskeyAlone: bp(true),
		AdminRefuseMailFallback: bp(true), AdminRequireSecondFactor: bp(false),
		AllowSignup: bp(true), RequireApproval: bp(false), SignupFolderID: &folder}})
	want := SignInPolicy{SecondFactorMethods: []string{}, PasskeyFirstFactor: true, MailFallback: true,
		SecondFactorUserVerification: true, AdminRequirement: ClientRequirement{Methods: []string{"passkey"}, RequireUV: true,
			RefusePasskeyAlone: true, RefuseMailFallback: true}, AllowSignup: true, SignupFolderID: &folder}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("set: %+v", got)
	}
	if k := KindOf(true, false); k != KindSynced || k.String() != "synced" || KindOf(false, true).String() != "key-uv" {
		t.Errorf("KindOf %v", k)
	}
}

// TestRequirement: the effective requirement (sign-in-requirement design.md Decision 4), every row
// of the proposal's table, user verification by the server and by the client, passkey_uv, the mail
// fallback and both unmeetable cases (tasks 2.8).
func TestRequirement(t *testing.T) {
	both := []string{MethodTOTP, MethodPasskey}
	optional := SignInPolicy{SecondFactorMethods: both, AdminRequireSecondFactor: true}
	required := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: both, AdminRequireSecondFactor: true}
	totpOnly := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{MethodTOTP}, AdminRequireSecondFactor: true}
	fallback := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: both, MailFallback: true, AdminRequireSecondFactor: true}
	mailOnly := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{}, MailFallback: true, AdminRequireSecondFactor: true}
	alone := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: both, PasskeyFirstFactor: true, AdminRequireSecondFactor: true}
	serverUV := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: both, SecondFactorUserVerification: true, AdminRequireSecondFactor: true}
	nothing := SignInPolicy{SecondFactorMethods: []string{}, AdminRequireSecondFactor: true}

	gitlab := ClientRequirement{RequireSecondFactor: true}
	harbor := ClientRequirement{Methods: []string{MethodPasskey}}
	harborUV := ClientRequirement{Methods: []string{MethodPasskey}, RequireUV: true}
	refuseAlone := ClientRequirement{RefusePasskeyAlone: true}
	refuseMail := ClientRequirement{RefuseMailFallback: true}

	for _, c := range []struct {
		name       string
		r          Requirement
		f          Factors
		meets      bool
		acr        string
		unmeetable bool
	}{
		// Server not required, GitLab adds nothing: no second factor needed.
		{"optional, nothing added", optional.For(ClientRequirement{}), "password", true, "pwd", false},
		{"optional, GitLab requires", optional.For(gitlab), "password", false, "pwd", false},
		{"optional, GitLab requires, totp", optional.For(gitlab), "password totp", true, "mfa", false},
		// Server required; Harbor narrows to passkeys: TOTP no longer counts there.
		{"Harbor passkey, totp", required.For(harbor), "password totp", false, "pwd", false},
		{"Harbor passkey, passkey", required.For(harbor), "password passkey", true, "mfa", false},
		{"wiki, totp", required.For(ClientRequirement{}), "password totp", true, "mfa", false},
		{"recovery counts with totp", required.Floor(), "password recovery", true, "mfa", false},
		{"recovery without totp", required.For(harbor), "password recovery", false, "pwd", false},
		// Passkey with PIN/biometric required by the client, and by the server.
		{"Harbor UV, touched", required.For(harborUV), "password passkey", false, "pwd", false},
		{"Harbor UV, verified", required.For(harborUV), "password passkey passkey_uv", true, "mfa", false},
		{"server UV, touched, floor", serverUV.Floor(), "password passkey", false, "pwd", false},
		{"server UV, touched, wiki", serverUV.For(ClientRequirement{}), "password passkey", false, "pwd", false},
		{"server UV, verified", serverUV.Floor(), "password passkey passkey_uv", true, "mfa", false},
		{"server UV, totp still counts", serverUV.Floor(), "password totp", true, "mfa", false},
		// Server offers only totp; Harbor named passkey: unmeetable, whatever the fallback.
		{"disjoint", totpOnly.For(harbor), "password totp", false, "pwd", true},
		{"disjoint with fallback", SignInPolicy{SecondFactorMethods: []string{MethodTOTP}, MailFallback: true}.For(harbor), "password mail", false, "mfa", true},
		{"disjoint, not required", SignInPolicy{SecondFactorMethods: []string{MethodTOTP}}.For(harbor), "password", false, "pwd", true},
		// Passkey alone.
		{"passkey alone accepted", alone.For(ClientRequirement{}), "passkey_alone", true, "mfa", false},
		{"passkey alone refused", alone.For(refuseAlone), "passkey_alone", false, "pwd", false},
		{"passkey alone while off", required.Floor(), "passkey_alone", false, "pwd", false},
		{"passkey alone meets mfa, no method", SignInPolicy{SecondFactorMethods: []string{}, PasskeyFirstFactor: true}.Floor().WithMFA(), "passkey_alone", true, "mfa", false},
		// Mail fallback.
		{"mail, fallback on", fallback.Floor(), "password mail", true, "mfa", false},
		{"mail, refused", fallback.For(refuseMail), "password mail", false, "pwd", false},
		{"mail, fallback off", required.Floor(), "password mail", false, "pwd", false},
		{"mail-only setting, totp mail", mailOnly.Admin(), "password totp mail", true, "mfa", false},
		{"mail-only setting, totp alone", mailOnly.Admin(), "password totp", false, "pwd", false},
		// Unmeetable floor and acr_values=mfa while nothing is possible.
		{"nothing, mfa", nothing.Floor().WithMFA(), "password", false, "pwd", true},
		{"nothing, no mfa", nothing.Floor(), "password", true, "pwd", false},
		{"required, no method", SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{}}.Floor(), "password", false, "pwd", true},
		{"no password", required.Floor(), "totp", false, "pwd", false},
		// The admin app requires a second factor even where the server does not.
		{"admin, optional server, password", optional.Admin(), "password", false, "pwd", false},
		{"admin, optional server, totp", optional.Admin(), "password totp", true, "mfa", false},
		{"admin narrowed to passkey", SignInPolicy{SecondFactorMethods: both, AdminRequireSecondFactor: true,
			AdminRequirement: ClientRequirement{Methods: []string{MethodPasskey}}}.Admin(), "password totp", false, "pwd", false},
		{"admin break-glass", SignInPolicy{SecondFactorMethods: both}.Admin(), "password", true, "pwd", false},
		{"floor of an optional server", optional.Floor(), "password", true, "pwd", false},
	} {
		if got := c.r.Meets(c.f); got != c.meets {
			t.Errorf("%s: Meets = %v", c.name, got)
		}
		if got := c.r.ACR(c.f); got != c.acr {
			t.Errorf("%s: ACR = %q", c.name, got)
		}
		if got := c.r.Unmeetable(); got != c.unmeetable {
			t.Errorf("%s: Unmeetable = %v", c.name, got)
		}
	}

	// For is never looser than Floor: whatever a client sets, every sign-in meeting it meets the floor.
	kinds := [][]Factors{{"password"}, {"password totp"}, {"password recovery"}, {"password passkey"},
		{"password passkey passkey_uv"}, {"password mail"}, {"passkey_alone"}}
	for _, pol := range []SignInPolicy{optional, required, totpOnly, fallback, mailOnly, alone, serverUV, nothing} {
		for mask := range 1 << 6 {
			c := ClientRequirement{RequireSecondFactor: mask&1 != 0, RequireUV: mask&2 != 0,
				RefusePasskeyAlone: mask&4 != 0, RefuseMailFallback: mask&8 != 0}
			switch mask >> 4 {
			case 1:
				c.Methods = []string{MethodTOTP}
			case 2:
				c.Methods = []string{MethodPasskey}
			case 3:
				c.Methods = both
			}
			for _, k := range kinds {
				if pol.For(c).Meets(k[0]) && !pol.Floor().Meets(k[0]) {
					t.Errorf("%+v tightened by %+v admits %q, which the floor does not", pol, c, k[0])
				}
				if pol.For(c).WithMFA().Meets(k[0]) && !pol.For(c).Meets(k[0]) {
					t.Errorf("WithMFA looser for %q", k[0])
				}
			}
		}
	}
}

func TestPolicyStore(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		var ended []string
		s.PasswordlessOff = []func(*gorm.DB) error{
			func(*gorm.DB) error { ended = append(ended, "sessions"); return nil },
			func(*gorm.DB) error { ended = append(ended, "grants"); return nil },
		}
		pol := func() SignInPolicy { t.Helper(); return must[SignInPolicy](t)(s.Policy(ctx)) }

		// No row: the built-ins.
		if p := pol(); !reflect.DeepEqual(p, EffectivePolicy(Settings{})) {
			t.Errorf("no row: %+v", p)
		}

		// Set: second factors (stored in canonical order), passkey sign-in; allow sees the
		// setting after the change.
		var seen SignInPolicy
		st := must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("passkey", "totp")),
			PasskeyFirstFactor: change(bp(true)), MailFallback: change(bp(true)), AdminSecondFactorMethods: change(msp("passkey"))},
			func(after SignInPolicy) error { seen = after; return nil }))
		wantSeen := SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{"totp", "passkey"}, PasskeyFirstFactor: true,
			MailFallback: true, AdminRequireSecondFactor: true, AdminRequirement: ClientRequirement{Methods: []string{"passkey"}}}
		if st.Policy.SecondFactorMethods == nil || *st.Policy.SecondFactorMethods != "totp,passkey" || !reflect.DeepEqual(seen, wantSeen) {
			t.Errorf("after the write: %+v, allow saw %+v", st.Policy, seen)
		}
		if p := pol(); !slices.Equal(p.SecondFactorMethods, []string{"totp", "passkey"}) || !p.PasskeyFirstFactor || !p.MailFallback {
			t.Errorf("policy: %+v", p)
		}
		if len(ended) != 0 {
			t.Errorf("switching on ended %v", ended)
		}

		// allow refuses: nothing changes, nothing is recorded, no hook runs.
		before := len(events(t, gdb, "policy.update"))
		refusal := errors.New("no")
		_, err := s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("passkey")), PasskeyFirstFactor: change(bp(false))},
			func(SignInPolicy) error { return refusal })
		if !errors.Is(err, refusal) {
			t.Errorf("refused: %v", err)
		}
		if p := pol(); !slices.Equal(p.SecondFactorMethods, []string{"totp", "passkey"}) || !p.PasskeyFirstFactor || len(ended) != 0 || len(events(t, gdb, "policy.update")) != before {
			t.Errorf("refused write changed something: %+v, ended %v", p, ended)
		}

		// A no-op calls no allow and records nothing.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("totp", "passkey"))},
			func(SignInPolicy) error { t.Error("allow called for a no-op"); return nil }))
		if len(events(t, gdb, "policy.update")) != before {
			t.Error("no-op recorded")
		}

		// Invalid values.
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("mail"))}, nil)
		wantInvalid(t, err, "second_factor_methods")
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change(msp("totp", "totp"))}, nil)
		wantInvalid(t, err, "second_factor_methods")
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{AdminSecondFactorMethods: change(msp("sms"))}, nil)
		wantInvalid(t, err, "admin_second_factor_methods")
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SignupFolderID: change(new(uuid.New()))}, nil)
		wantInvalid(t, err, "signup_folder_id")

		// Switching passkey sign-in off ends the sessions and grants made without a password.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeyFirstFactor: change(bp(false))}, nil))
		if !slices.Equal(ended, []string{"sessions", "grants"}) {
			t.Errorf("switched off: ended %v", ended)
		}
		// Unsetting it while off, and EndPasswordlessIfOff, end them again (it is off); on, nothing.
		ended = nil
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeyFirstFactor: change[bool](nil)}, nil))
		if len(ended) != 0 {
			t.Errorf("off to unset ended %v", ended)
		}
		if err := s.EndPasswordlessIfOff(ctx); err != nil || len(ended) != 2 {
			t.Errorf("EndPasswordlessIfOff while off: %v %v", err, ended)
		}
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeyFirstFactor: change(bp(true))}, nil))
		ended = nil
		if err := s.EndPasswordlessIfOff(ctx); err != nil || len(ended) != 0 {
			t.Errorf("EndPasswordlessIfOff while on: %v %v", err, ended)
		}

		// Sign-up: open only with a folder that exists.
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{AllowSignup: change(bp(true)), RequireApproval: change(bp(true))}, nil))
		if g := must[SignUp](t)(s.SignUpSettings(ctx)); g.Open || !g.Approval {
			t.Errorf("no folder: %+v", g)
		}
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SignupFolderID: change(&signups.ID)}, nil))
		if g := must[SignUp](t)(s.SignUpSettings(ctx)); !g.Open || g.Folder.ID != signups.ID {
			t.Errorf("open: %+v", g)
		}

		// Audit: each change with old and new, on the root folder.
		evs := events(t, gdb, "policy.update")
		if evs[0].Target() != RootID || evs[0].Kind() != KindFolder || evs[0].ActorName != "carol" {
			t.Errorf("event: %+v", evs[0])
		}
		if want := `{"changes":{"admin_second_factor_methods":[null,["passkey"]],"mail_fallback":[null,true],"passkey_first_factor":[null,true],"second_factor_methods":[null,["totp","passkey"]]},"policy":"default"}`; evs[0].Detail != want {
			t.Errorf("detail %s, want %s", evs[0].Detail, want)
		}
		var d map[string]any
		_ = json.Unmarshal([]byte(evs[len(evs)-1].Detail), &d)
		if c, _ := d["changes"].(map[string]any); len(c) != 1 || c["signup_folder_id"] == nil {
			t.Errorf("last detail %s", evs[len(evs)-1].Detail)
		}

		// Everything unset: the row, holding nothing else, is deleted.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactorMethods: change[[]string](nil), PasskeyFirstFactor: change[bool](nil),
			MailFallback: change[bool](nil), AdminSecondFactorMethods: change[[]string](nil),
			AllowSignup: change[bool](nil), RequireApproval: change[bool](nil), SignupFolderID: change[uuid.UUID](nil)}, nil))
		if settingsRows(t, gdb, DefaultSettingsID) != 0 {
			t.Error("empty default row kept")
		}
	})
}
