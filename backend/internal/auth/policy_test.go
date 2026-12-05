package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
)

// TestMeets is the table of sign-in-policy design.md Decision 4.
func TestMeets(t *testing.T) {
	for _, c := range []struct {
		amr                string
		none, mfa, passkey bool
	}{
		{"pwd", true, false, false},
		{"pwd otp mfa", true, true, false},
		{"pwd hwk mfa", true, true, true},
		{"hwk mfa", true, true, true},
		{"hwk", true, false, false},
	} {
		if Meets(c.amr, false, false) != c.none || Meets(c.amr, true, false) != c.mfa ||
			Meets(c.amr, true, true) != c.passkey || Meets(c.amr, false, true) != c.passkey {
			t.Errorf("%q", c.amr)
		}
	}
}

func TestPasskeyOnlyPending(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		calls := 0
		yes := func(context.Context) (bool, error) { calls++; return true, nil }
		const pw = "correct horse battery"

		// Without any factor nothing is asked; a wrong password asks nothing either.
		if _, err := f.s.Login(ctx, "alice", "wrong horse", "/", client, "", yes); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
		cur := f.current(t)
		seed, codes := f.enrolTOTP(t, cur)
		if calls != 0 {
			t.Errorf("passkeyOnly called %d times before a factor", calls)
		}

		// TOTP only: the demand is asked, but without a passkey the pending sign-in is ordinary.
		o, err := f.s.Login(ctx, "alice", pw, "/oauth2/authorize?client_id=crm", client, "", yes)
		if err != nil || o.Pending == "" || calls != 1 {
			t.Fatal(o, err, calls)
		}
		if p, err := f.s.PendingSignIn(ctx, o.Pending); err != nil || p.PasskeyOnly || !p.TOTP || !p.Recovery {
			t.Errorf("no passkey: %+v %v", p, err)
		}

		// With a passkey: only the passkey.
		k, _, err := f.registerKey(t, cur, f.s.level, true)
		if err != nil {
			t.Fatal(err)
		}
		o, err = f.s.Login(ctx, "alice", pw, "/oauth2/authorize?client_id=crm", client, "", yes)
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Pending)
		if err != nil || !p.PasskeyOnly || p.TOTP || p.Recovery || p.Passkey == nil {
			t.Fatalf("passkey only: %+v %v", p, err)
		}
		*f.clock = f.clock.Add(90 * time.Second)
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, client, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("totp accepted: %v", err)
		}
		if _, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodRecovery, Code: codes[0]}, client, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("recovery accepted: %v", err)
		}
		if left, err := f.s.RecoveryCodesLeft(ctx, f.alice.ID); err != nil || left != len(codes) {
			t.Errorf("recovery code used up: %d left", left)
		}
		c, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, true)}, client, "")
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
		if p, err := f.s.PendingSignIn(ctx, old); err != nil || p.PasskeyOnly || !p.TOTP {
			t.Errorf("old cookie: %+v %v", p, err)
		}
	})
}
