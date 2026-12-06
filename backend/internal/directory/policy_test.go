package directory

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func bp(v bool) *bool { return &v }

// change is a patch field set to v; change[T](nil) unsets it.
func change[T any](v *T) Change[T] { return Change[T]{Set: true, Value: v} }

func msp(ms ...string) *[]string { return &ms }

// TestSwitches: parsing the methods, the factor kinds, Meets, ACR and the built-ins of
// EffectivePolicy.
func TestSwitches(t *testing.T) {
	if got, ok := ParseSecondFactors([]string{"mail", "totp"}); !ok || !slices.Equal(got, []string{"totp", "mail"}) {
		t.Errorf("ParseSecondFactors = %v %v", got, ok)
	}
	for _, bad := range [][]string{{"sms"}, {"totp", "totp"}, {""}, {"TOTP"}} {
		if _, ok := ParseSecondFactors(bad); ok {
			t.Errorf("ParseSecondFactors(%q) accepted", bad)
		}
	}
	if got, ok := ParseSecondFactors(nil); !ok || got == nil || len(got) != 0 {
		t.Errorf("empty list: %v %v", got, ok)
	}
	if f := Factors("").With(FactorMail, FactorPassword, FactorMail); f != "password mail" || !f.Has(FactorMail) || f.Has(FactorTOTP) {
		t.Errorf("With: %q", f)
	}

	all := SignInPolicy{SecondFactors: []string{MethodTOTP, MethodPasskey, MethodMail}}
	none := SignInPolicy{SecondFactors: []string{}}
	onlyPasskey := SignInPolicy{SecondFactors: []string{MethodPasskey}}
	alone := SignInPolicy{SecondFactors: []string{}, PasskeySignIn: true}
	for _, c := range []struct {
		name string
		p    SignInPolicy
		f    Factors
		need Need
		want bool
		acr  string
	}{
		{"password, required", all, "password", NeedSetting, false, "pwd"},
		{"password, none on", none, "password", NeedSetting, true, "pwd"},
		{"password, none on, mfa", none, "password", NeedMFA, false, "pwd"},
		{"password, not governed", all, "password", NeedNone, true, "pwd"},
		{"totp", all, "password totp", NeedSetting, true, "mfa"},
		{"recovery while totp on", all, "password recovery", NeedMFA, true, "mfa"},
		{"recovery while totp off", onlyPasskey, "password recovery", NeedSetting, false, "pwd"},
		{"totp switched off", onlyPasskey, "password totp", NeedSetting, false, "pwd"},
		{"passkey", onlyPasskey, "password passkey", NeedSetting, true, "mfa"},
		{"mail", all, "password mail", NeedSetting, true, "mfa"},
		{"mail switched off", onlyPasskey, "password mail", NeedSetting, false, "pwd"},
		{"passkey alone", alone, "passkey_alone", NeedMFA, true, "mfa"},
		{"passkey alone switched off", all, "passkey_alone", NeedSetting, false, "pwd"},
		{"no password", all, "totp", NeedSetting, false, "pwd"},
	} {
		if got := c.p.Meets(c.f, c.need); got != c.want {
			t.Errorf("%s: Meets = %v", c.name, got)
		}
		if got := c.p.ACR(c.f); got != c.acr {
			t.Errorf("%s: ACR = %q", c.name, got)
		}
	}
	if !none.Unmeetable(NeedMFA) || alone.Unmeetable(NeedMFA) || all.Unmeetable(NeedMFA) || none.Unmeetable(NeedSetting) {
		t.Error("Unmeetable")
	}

	if got := EffectivePolicy(Settings{}); !reflect.DeepEqual(got, SignInPolicy{SecondFactors: []string{"totp", "passkey"}}) {
		t.Errorf("built-ins: %+v", got)
	}
	if got := EffectivePolicy(Settings{Policy: Policy{SecondFactors: sp("bogus")}}); !slices.Equal(got.SecondFactors, BuiltinSecondFactors) {
		t.Errorf("a stored list that is none: %+v", got)
	}
	folder := uuid.New()
	got := EffectivePolicy(Settings{Policy: Policy{SecondFactors: sp(""), PasskeySignIn: bp(true), AllowSignup: bp(true),
		RequireApproval: bp(false), SignupFolderID: &folder}})
	if !reflect.DeepEqual(got, SignInPolicy{SecondFactors: []string{}, PasskeySignIn: true, AllowSignup: true, SignupFolderID: &folder}) {
		t.Errorf("set: %+v", got)
	}
	if k := KindOf(true, false); k != KindSynced || k.String() != "synced" || KindOf(false, true).String() != "key-uv" {
		t.Errorf("KindOf %v", k)
	}
}

func TestPolicyMigration(t *testing.T) {
	dbtest.EachUpTo(t, 14, func(t *testing.T, gdb *gorm.DB) {
		now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
		if err := gdb.Exec(`INSERT INTO settings (id, wordmark, heading, message, accent, logo_type, logo_digest,
			background_type, background_digest, updated_at) VALUES (?, 'ACME', '', '', '', '', '', '', '', ?)`,
			DefaultSettingsID, now).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Migrate(context.Background(), gdb); err != nil {
			t.Fatal(err)
		}
		var st Settings
		if err := gdb.Select(settingsCols).Where("id = ?", DefaultSettingsID).Take(&st).Error; err != nil {
			t.Fatal(err)
		}
		if st.Theme.Wordmark != "ACME" || !st.Policy.IsZero() {
			t.Errorf("after 00015: %+v", st)
		}
	})
}

func TestPolicyStore(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		var ended []string
		s.EndPasswordlessSessions = func(*gorm.DB) error { ended = append(ended, "sessions"); return nil }
		s.EndPasswordlessGrants = func(*gorm.DB) error { ended = append(ended, "grants"); return nil }
		pol := func() SignInPolicy { t.Helper(); return must[SignInPolicy](t)(s.Policy(ctx)) }

		// No row: the built-ins.
		if p := pol(); !reflect.DeepEqual(p, SignInPolicy{SecondFactors: BuiltinSecondFactors}) {
			t.Errorf("no row: %+v", p)
		}

		// Set: second factors (stored in canonical order), passkey sign-in; allow sees the
		// setting after the change.
		var seen SignInPolicy
		st := must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change(msp("mail", "totp")), PasskeySignIn: change(bp(true))},
			func(after SignInPolicy) error { seen = after; return nil }))
		if st.Policy.SecondFactors == nil || *st.Policy.SecondFactors != "totp,mail" ||
			!reflect.DeepEqual(seen, SignInPolicy{SecondFactors: []string{"totp", "mail"}, PasskeySignIn: true}) {
			t.Errorf("after the write: %+v, allow saw %+v", st.Policy, seen)
		}
		if p := pol(); !slices.Equal(p.SecondFactors, []string{"totp", "mail"}) || !p.PasskeySignIn {
			t.Errorf("policy: %+v", p)
		}
		if len(ended) != 0 {
			t.Errorf("switching on ended %v", ended)
		}

		// allow refuses: nothing changes, nothing is recorded, no hook runs.
		before := len(events(t, gdb, "policy.update"))
		refusal := errors.New("no")
		_, err := s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change(msp("passkey")), PasskeySignIn: change(bp(false))},
			func(SignInPolicy) error { return refusal })
		if !errors.Is(err, refusal) {
			t.Errorf("refused: %v", err)
		}
		if p := pol(); !slices.Equal(p.SecondFactors, []string{"totp", "mail"}) || !p.PasskeySignIn || len(ended) != 0 || len(events(t, gdb, "policy.update")) != before {
			t.Errorf("refused write changed something: %+v, ended %v", p, ended)
		}

		// A no-op calls no allow and records nothing.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change(msp("totp", "mail"))},
			func(SignInPolicy) error { t.Error("allow called for a no-op"); return nil }))
		if len(events(t, gdb, "policy.update")) != before {
			t.Error("no-op recorded")
		}

		// Invalid values.
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change(msp("sms"))}, nil)
		wantInvalid(t, err, "second_factors")
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change(msp("totp", "totp"))}, nil)
		wantInvalid(t, err, "second_factors")
		_, err = s.UpdatePolicy(ctx, carol, PolicyPatch{SignupFolderID: change(new(uuid.New()))}, nil)
		wantInvalid(t, err, "signup_folder_id")

		// Switching passkey sign-in off ends the sessions and grants made without a password.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeySignIn: change(bp(false))}, nil))
		if !slices.Equal(ended, []string{"sessions", "grants"}) {
			t.Errorf("switched off: ended %v", ended)
		}
		// Unsetting it while off, and EndPasswordlessIfOff, end them again (it is off); on, nothing.
		ended = nil
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeySignIn: change[bool](nil)}, nil))
		if len(ended) != 0 {
			t.Errorf("off to unset ended %v", ended)
		}
		if err := s.EndPasswordlessIfOff(ctx); err != nil || len(ended) != 2 {
			t.Errorf("EndPasswordlessIfOff while off: %v %v", err, ended)
		}
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{PasskeySignIn: change(bp(true))}, nil))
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
		if want := `{"changes":{"passkey_sign_in":[null,true],"second_factors":[null,["totp","mail"]]},"policy":"default"}`; evs[0].Detail != want {
			t.Errorf("detail %s, want %s", evs[0].Detail, want)
		}
		var d map[string]any
		_ = json.Unmarshal([]byte(evs[len(evs)-1].Detail), &d)
		if c, _ := d["changes"].(map[string]any); len(c) != 1 || c["signup_folder_id"] == nil {
			t.Errorf("last detail %s", evs[len(evs)-1].Detail)
		}

		// Everything unset: the row, holding nothing else, is deleted.
		must[Settings](t)(s.UpdatePolicy(ctx, carol, PolicyPatch{SecondFactors: change[[]string](nil), PasskeySignIn: change[bool](nil),
			AllowSignup: change[bool](nil), RequireApproval: change[bool](nil), SignupFolderID: change[uuid.UUID](nil)}, nil))
		if settingsRows(t, gdb, DefaultSettingsID) != 0 {
			t.Error("empty default row kept")
		}
	})
}
