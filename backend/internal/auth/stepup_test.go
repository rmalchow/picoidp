package auth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestStepUp is passkey-matrix design.md Decision 8 in auth: the factor tops the session up into
// a new one with the old authentication time and the union of the methods and passkey kinds.
func TestStepUp(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		cur := f.cur(t, cookie)
		seed, codes := f.enrolTOTP(t, cur)
		f.setUses(t, "sign-in", "none", "sign-in", "second-factor")
		key, _, err := f.registerKind(t, cur, true, true)
		if err != nil {
			t.Fatal(err)
		}
		cur = f.cur(t, cookie)
		mfa := Demand{Policy: f.defaultPolicy(t), MFA: true}
		if mfa.Met(cur.Session) {
			t.Fatal("pwd meets a second factor")
		}
		*f.clock = f.clock.Add(90 * time.Second)

		// The page: TOTP, recovery and the passkey.
		p, err := f.s.StepUpFactors(ctx, cur, mfa)
		if err != nil || !p.TOTP || !p.Recovery || p.Passkey == nil || p.PasskeyOnly {
			t.Fatalf("factors: %+v %v", p, err)
		}

		// A wrong code: 401 for the page, nothing changed.
		if _, err := f.s.StepUp(ctx, cur, cookie, mfa, Factor{Method: MethodTOTP, Code: "000000"}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("wrong code: %v", err)
		}
		if !f.valid(t, cookie) {
			t.Error("session ended by a wrong code")
		}

		// A passkey answer to a challenge issued to another session, or to a pending sign-in.
		other := f.cur(t, f.loginPending(t, seed, 1))
		po, err := f.s.StepUpFactors(ctx, other, mfa)
		if err != nil || po.Passkey == nil {
			t.Fatal(po, err)
		}
		if _, err := f.s.StepUp(ctx, cur, cookie, mfa, Factor{Method: MethodPasskey, State: po.Passkey.State, Credential: key.Assert(po.Passkey.JSON, true)}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("another session's challenge: %v", err)
		}
		o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/", requester, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		pp, err := f.s.PendingSignIn(ctx, o.Pending, f.defaultOf)
		if err != nil || pp.Passkey == nil {
			t.Fatal(pp, err)
		}
		if _, err := f.s.StepUp(ctx, cur, cookie, mfa, Factor{Method: MethodPasskey, State: pp.Passkey.State, Credential: key.Assert(pp.Passkey.JSON, true)}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("a pending sign-in's challenge: %v", err)
		}

		// The code: a new session, same authentication time, the methods combined.
		*f.clock = f.clock.Add(60 * time.Second)
		before := f.signins(t)
		next, err := f.s.StepUp(ctx, cur, cookie, mfa, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		s := f.cur(t, next).Session
		if f.valid(t, cookie) || s.AMR != "pwd otp mfa" || s.Passkeys != "" || !s.AuthTime.Equal(cur.Session.AuthTime) || s.ID == cur.Session.ID {
			t.Errorf("stepped up: %+v", s)
		}
		evs := f.signins(t)
		if len(evs) != len(before)+1 || evs[len(evs)-1].Action != "signin.success" ||
			!strings.Contains(evs[len(evs)-1].Detail, `"step_up":true`) || !strings.Contains(evs[len(evs)-1].Detail, `"amr":"pwd otp mfa"`) {
			t.Errorf("event: %+v", evs[len(evs)-1])
		}

		// Then a passkey is demanded: only the passkey is offered, a code refused unused.
		pk := Demand{Policy: f.defaultPolicy(t)}
		pk.Policy.RequirePasskey = true
		cur = f.cur(t, next)
		p, err = f.s.StepUpFactors(ctx, cur, pk)
		if err != nil || p.TOTP || p.Recovery || p.Passkey == nil || !p.PasskeyOnly {
			t.Fatalf("passkey factors: %+v %v", p, err)
		}
		if _, err := f.s.StepUp(ctx, cur, next, pk, Factor{Method: MethodRecovery, Code: codes[0]}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("recovery code where a passkey is demanded: %v", err)
		}
		if left, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); left != len(codes) {
			t.Errorf("recovery code used up: %d", left)
		}
		last, err := f.s.StepUp(ctx, cur, next, pk, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: key.Assert(p.Passkey.JSON, true)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		if s := f.cur(t, last).Session; s.AMR != "pwd otp hwk mfa" || s.Passkeys != "synced-uv" || !pk.Met(s) || !s.AuthTime.Equal(cur.Session.AuthTime) {
			t.Errorf("passkey step-up: %+v", s)
		}

		// A session without the password cannot step up.
		pl, err := f.s.LoginPasskeyOptions(Demand{Policy: f.defaultPolicy(t)})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.s.PasskeyLogin(ctx, pl.State, key.Assert(pl.JSON, true), "", requester, "", f.defaultDemand)
		if err != nil {
			t.Fatal(err)
		}
		alone := f.cur(t, out.Cookie)
		if _, err := f.s.StepUp(ctx, alone, out.Cookie, mfa, Factor{Method: MethodTOTP, Code: f.code(seed, 1)}, requester); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("passkey alone: %v", err)
		}
	})
}

// loginPending signs alice in with her password and the TOTP code at offset, in another browser.
func (f *fixture) loginPending(t *testing.T, seed []byte, offset int64) string {
	t.Helper()
	o, err := f.s.Login(ctx, "alice", "correct horse battery", "/profile/", requester, "", nil)
	if err != nil || o.Pending == "" {
		t.Fatal(o, err)
	}
	out, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, offset)}, requester, "", f.defaultOf)
	if err != nil {
		t.Fatal(err)
	}
	// The other browser's session holds the password: its step-up challenge is its own.
	if s := f.cur(t, out.Cookie).Session; !HasPassword(s.AMR) {
		t.Fatal(s)
	}
	return out.Cookie
}
