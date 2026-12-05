package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// uses is a policy with the passkey uses given by name, in the order key-uv key synced-uv synced.
func uses(require string, u ...string) directory.SignInPolicy {
	var p directory.SignInPolicy
	for i, n := range u {
		p.Passkeys[i], _ = directory.ParsePasskeyUse(n)
	}
	p.RequireMFA, p.RequirePasskey = strings.Contains(require, "mfa"), strings.Contains(require, "passkey")
	return p
}

// TestMeets is the table of passkey-matrix design.md Decision 9, the legacy rule included, and
// sign-in-policy design.md Decision 4's table under the built-in passkey uses.
func TestMeets(t *testing.T) {
	builtin := func(require string) directory.SignInPolicy {
		return uses(require, "sign-in", "second-factor", "sign-in", "second-factor")
	}
	for _, c := range []struct {
		amr, passkeys      string
		none, mfa, passkey bool
	}{
		{"pwd", "", true, false, false},
		{"pwd otp mfa", "", true, true, false},
		{"pwd hwk mfa", "key", true, true, true},
		{"hwk mfa", "synced-uv", true, true, true},
		{"hwk", "key", false, false, false}, // a touch-only key does not sign in under the built-ins
		{"pwd hwk mfa", "", true, true, true},
		{"hwk mfa", "", true, true, true},
		{"hwk", "", true, false, false}, // legacy: judged by its methods
	} {
		if Meets(c.amr, c.passkeys, builtin(""), false) != c.none || Meets(c.amr, c.passkeys, builtin(""), true) != c.mfa ||
			Meets(c.amr, c.passkeys, builtin("mfa"), false) != c.mfa || Meets(c.amr, c.passkeys, builtin("passkey"), false) != c.passkey {
			t.Errorf("%q / %q", c.amr, c.passkeys)
		}
	}
	// Decision 9's table: hr accepts a synced passkey with verification as second factor only and
	// requires MFA; wiki has the built-ins and requires a passkey.
	hr := uses("mfa", "sign-in", "second-factor", "second-factor", "second-factor")
	wiki := uses("passkey", "sign-in", "second-factor", "sign-in", "second-factor")
	for _, c := range []struct {
		amr, passkeys string
		hr, wiki      bool
		hrFirst       bool
	}{
		{"pwd", "", false, false, true},
		{"pwd hwk mfa", "synced", true, true, true},
		{"hwk mfa", "synced-uv", false, true, false},
		{"pwd otp mfa", "", true, false, true},
		{"hwk mfa", "", true, true, true},
	} {
		if Meets(c.amr, c.passkeys, hr, false) != c.hr || Meets(c.amr, c.passkeys, wiki, false) != c.wiki ||
			FirstFactor(c.amr, c.passkeys, hr) != c.hrFirst {
			t.Errorf("Decision 9 %q / %q", c.amr, c.passkeys)
		}
	}
	// A passkey not counted: crm requires a passkey and accepts no synced one without verification.
	if Meets("pwd hwk mfa", "synced", uses("passkey", "sign-in", "second-factor", "sign-in", "none"), false) {
		t.Error("passkey of an unaccepted kind counted")
	}
	// A legacy sign-in passes even where every kind without verification is refused.
	if !Meets("pwd hwk mfa", "", uses("passkey", "sign-in", "none", "sign-in", "none"), false) {
		t.Error("legacy sign-in refused")
	}
	// After a step-up the earlier passkey may not count, the later does.
	if !Meets("pwd hwk mfa", "key-uv synced-uv", uses("passkey", "sign-in", "none", "none", "none"), false) {
		t.Error("step-up passkey not counted")
	}
	if got := unionMethods("pwd otp mfa", "hwk", "mfa"); got != "pwd otp hwk mfa" {
		t.Errorf("union %q", got)
	}
}

func TestPasskeyOnlyPending(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		calls := 0
		yes := func(context.Context) (directory.SignInPolicy, bool, error) {
			calls++
			return f.defaultPolicy(t), true, nil
		}
		const pw = "correct horse battery"

		// Without any factor nothing is asked; a wrong password asks nothing either.
		if _, err := f.s.Login(ctx, "alice", "wrong horse", "/", requester, "", yes); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		cur := f.current(t)
		seed, codes := f.enrolTOTP(t, cur)
		if calls != 0 {
			t.Errorf("passkeyOnly called %d times before a factor", calls)
		}

		// TOTP only: the demand is asked, but without a passkey the pending sign-in is ordinary.
		o, err := f.s.Login(ctx, "alice", pw, "/oauth2/authorize?client_id=crm", requester, "", yes)
		if err != nil || o.Pending == "" || calls != 1 {
			t.Fatal(o, err, calls)
		}
		if p, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf); err != nil || p.PasskeyOnly || !p.TOTP || !p.Recovery {
			t.Errorf("no passkey: %+v %v", p, err)
		}

		// With a passkey: only the passkey.
		k, _, err := f.registerKey(t, cur, true)
		if err != nil {
			t.Fatal(err)
		}
		o, err = f.s.Login(ctx, "alice", pw, "/oauth2/authorize?client_id=crm", requester, "", yes)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf)
		if err != nil || !p.PasskeyOnly || p.TOTP || p.Recovery || p.Passkey == nil {
			t.Fatalf("passkey only: %+v %v", p, err)
		}
		*f.clock = f.clock.Add(90 * time.Second)
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("totp accepted: %v", err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodRecovery, Code: codes[0]}, requester, "", f.defaultOf); !errors.Is(err, ErrWrongCode) {
			t.Errorf("recovery accepted: %v", err)
		}
		if left, err := f.s.RecoveryCodesLeft(ctx, f.alice.ID); err != nil || left != len(codes) {
			t.Errorf("recovery code used up: %d left", left)
		}
		c, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, true)}, requester, "", f.defaultOf)
		if err != nil || f.cur(t, c.Cookie).Session.AMR != "pwd hwk mfa" {
			t.Fatalf("passkey: %v", err)
		}

		// An old pending cookie without the field opens as not passkey-only.
		h, err := storedHash(f.gdb, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		fp := sha256.Sum256([]byte(h))
		old, err := f.s.cfg.Keys.Seal(pendingPurpose, struct {
			User   any    `json:"user"`
			FP     []byte `json:"fp"`
			Return string `json:"return"`
		}{f.alice.ID, fp[:], "/profile/"}, PendingTTL)
		if err != nil {
			t.Fatal(err)
		}
		if p, err := f.s.PendingSignIn(ctx, old, f.defaultOf); err != nil || p.PasskeyOnly || !p.TOTP {
			t.Errorf("old cookie: %+v %v", p, err)
		}
	})
}
