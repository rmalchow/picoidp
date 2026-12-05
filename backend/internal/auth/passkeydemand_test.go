package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// owner is the table of passkey-signin-mfa's bug report (key-uv key synced-uv synced): keys sign
// in with or without UV, synced passkeys take the built-ins.
var owner = [4]string{"sign-in", "sign-in", "", ""}

// TestVerificationTwoFactors is passkey-signin-mfa design.md Decision 1: where the return target
// demands a second factor, the passwordless sign-in requires user verification; the offer is
// unchanged; the other ceremonies never pass twoFactors.
func TestVerificationTwoFactors(t *testing.T) {
	all := map[string][4]string{"owner": owner}
	for name, u := range tables {
		all[name] = u
	}
	for name, u := range all {
		pol := policyOf(u)
		without, offered := verification(pol, anyKind, ceremonyPasswordless, false)
		with, offered2 := verification(pol, anyKind, ceremonyPasswordless, true)
		if offered2 != offered {
			t.Errorf("%s: offered %v without, %v with two factors", name, offered, offered2)
		}
		if offered && with != protocol.VerificationRequired {
			t.Errorf("%s: two factors request %q", name, with)
		}
		if name == "owner" && without != protocol.VerificationPreferred {
			t.Errorf("owner: one factor requests %q", without)
		}
	}
	if _, offered := verification(policyOf(tables["all none"]), anyKind, ceremonyPasswordless, true); offered {
		t.Error("all none: offered")
	}
}

// TestPasskeyLoginDemand is passkey-signin-mfa design.md Decision 1 through real answers: the
// session a passwordless answer would create must meet the return target's demand in force when
// the answer arrives.
func TestPasskeyLoginDemand(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		f.setUses(t, "sign-in", "sign-in", "sign-in", "sign-in")
		k, _, err := f.registerKey(t, cur, true)
		if err != nil {
			t.Fatal(err)
		}
		var stored Passkey
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Take(&stored).Error; err != nil {
			t.Fatal(err)
		}
		one := Demand{Policy: policyOf(owner)} // My profile: nothing required
		mfa := one
		mfa.Policy.RequireMFA = true // wiki's require_mfa
		acr := Demand{Policy: one.Policy, MFA: true}
		of := func(d Demand) DemandOf { return func(context.Context, string) (Demand, error) { return d, nil } }
		options := func(d Demand, want string) PasskeyOptions {
			t.Helper()
			po, err := f.s.LoginPasskeyOptions(d)
			if err != nil {
				t.Fatal(err)
			}
			if got := requestedUV(t, po.JSON); got != want {
				t.Errorf("options request %q, want %q", got, want)
			}
			return po
		}
		refused := func(what string, po PasskeyOptions, d Demand) {
			t.Helper()
			sessions, failures := f.count(t, &Session{}), len(f.signins(t))
			if _, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, false), "", requester, "", of(d)); !errors.Is(err, ErrWrongCode) {
				t.Errorf("%s: %v", what, err)
			}
			var p Passkey
			if err := f.gdb.Where("id = ?", stored.ID).Take(&p).Error; err != nil {
				t.Fatal(err)
			}
			if f.count(t, &Session{}) != sessions || p.LastUsedAt != nil || p.SignCount != stored.SignCount {
				t.Errorf("%s: session created or use recorded", what)
			}
			evs := f.signins(t)
			if len(evs) != failures+1 {
				t.Fatalf("%s: %d events", what, len(evs)-failures)
			}
			wantEvent(t, evs[len(evs)-1], "signin.failure", "anonymous", &f.alice, `{"step":"passkey"}`)
		}
		signedIn := func(what string, po PasskeyOptions, d Demand, uv bool, amr, kinds string) {
			t.Helper()
			out, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, uv), "", requester, "", of(d))
			if err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			if s := f.cur(t, out.Cookie).Session; s.AMR != amr || s.Passkeys != kinds {
				t.Errorf("%s: amr %q passkeys %q", what, s.AMR, s.Passkeys)
			}
		}

		// Require MFA: required; without UV refused (go-webauthn against the sealed request and
		// the demand alike), nothing recorded.
		refused("require_mfa, no UV", options(mfa, "required"), mfa)
		// The demand tightened after options sealed with preferred: refused on arrival.
		refused("tightened", options(one, "preferred"), mfa)
		// acr_values=mfa likewise.
		options(acr, "required")
		refused("acr_values=mfa", options(one, "preferred"), acr)
		// With UV: two factors.
		signedIn("require_mfa, UV", options(mfa, "required"), mfa, true, "hwk mfa", "key-uv")
		// My profile: a key without UV signs in, one factor.
		signedIn("profile", options(one, "preferred"), one, false, "hwk", "key")
	})
}

// TestDemandTwoFactors: by the policy (Require MFA or Require passkey) or by the request.
func TestDemandTwoFactors(t *testing.T) {
	var p directory.SignInPolicy
	if (Demand{Policy: p}).TwoFactors() {
		t.Error("nothing demanded")
	}
	if !(Demand{Policy: p, MFA: true}).TwoFactors() {
		t.Error("acr_values=mfa")
	}
	p.RequirePasskey = true
	if !(Demand{Policy: p}).TwoFactors() {
		t.Error("require_passkey")
	}
}
