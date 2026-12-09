package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestStepUp: the factor tops the session up in place, its id and authentication time kept,
// the union of the methods and of the factor kinds.
func TestStepUp(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, "correct horse battery")
		cur := f.cur(t, cookie)
		seed, codes := f.enrolTOTP(t, cur)
		key, _, err := f.registerKind(t, cur, true, true)
		if err != nil {
			t.Fatal(err)
		}
		cur = f.cur(t, cookie)
		if cur.Session.Factors != "password" {
			t.Fatalf("password alone: %q", cur.Session.Factors)
		}
		*f.clock = f.clock.Add(90 * time.Second)

		// The page: TOTP, recovery and the passkey.
		p, err := f.s.StepUpFactors(ctx, cur, "")
		if err != nil || !p.TOTP || !p.Recovery || p.Passkey == nil || p.PasskeyOnly {
			t.Fatalf("factors: %+v %v", p, err)
		}

		// A wrong code: 401 for the page, nothing changed.
		if _, err := f.s.StepUp(ctx, cur, cookie, "", Factor{Method: MethodTOTP, Code: "000000"}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("wrong code: %v", err)
		}
		if !f.valid(t, cookie) {
			t.Error("session ended by a wrong code")
		}

		// A passkey answer to a challenge issued to another session, or to a pending sign-in.
		other := f.cur(t, f.loginPending(t, seed, 1))
		po, err := f.s.StepUpFactors(ctx, other, "")
		if err != nil || po.Passkey == nil {
			t.Fatal(po, err)
		}
		if _, err := f.s.StepUp(ctx, cur, cookie, "", Factor{Method: MethodPasskey, State: po.Passkey.State, Credential: key.Assert(po.Passkey.JSON, true)}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("another session's challenge: %v", err)
		}
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		pp, err := f.s.PendingSignIn(ctx, o.Flow)
		if err != nil || pp.Passkey == nil {
			t.Fatal(pp, err)
		}
		if _, err := f.s.StepUp(ctx, cur, cookie, "", Factor{Method: MethodPasskey, State: pp.Passkey.State, Credential: key.Assert(pp.Passkey.JSON, true)}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("a pending sign-in's challenge: %v", err)
		}

		// The code: the same session, its id and authentication time kept, the methods combined,
		// under a new browser token (per-app-sign-ins design.md Decision 4).
		*f.clock = f.clock.Add(60 * time.Second)
		before := f.signins(t)
		next, err := f.s.StepUp(ctx, cur, cookie, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		s := f.cur(t, next).Session
		if f.valid(t, cookie) || s.AMR != "pwd otp mfa" || s.Factors != "password totp" || !s.AuthTime.Equal(cur.Session.AuthTime) || s.ID != cur.Session.ID {
			t.Errorf("stepped up: %+v", s)
		}
		evs := f.signins(t)
		if len(evs) != len(before)+1 || evs[len(evs)-1].Action != "signin.success" ||
			!strings.Contains(evs[len(evs)-1].Detail, `"step_up":true`) || !strings.Contains(evs[len(evs)-1].Detail, `"amr":"pwd otp mfa"`) {
			t.Errorf("event: %+v", evs[len(evs)-1])
		}

		// Then only Passkey is on: only the passkey is offered, a code refused unused.
		f.secondFactors(t, "passkey")
		cur = f.cur(t, next)
		p, err = f.s.StepUpFactors(ctx, cur, "")
		if err != nil || p.TOTP || p.Recovery || p.Passkey == nil || !p.PasskeyOnly {
			t.Fatalf("passkey factors: %+v %v", p, err)
		}
		if _, err := f.s.StepUp(ctx, cur, next, "", Factor{Method: MethodRecovery, Code: codes[0]}, requester); !errors.Is(err, ErrWrongCode) {
			t.Errorf("recovery code where a passkey is demanded: %v", err)
		}
		if left, _ := f.s.RecoveryCodesLeft(ctx, f.alice.ID); left != len(codes) {
			t.Errorf("recovery code used up: %d", left)
		}
		last, err := f.s.StepUp(ctx, cur, next, "", Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: key.Assert(p.Passkey.JSON, true)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		if s := f.cur(t, last).Session; s.AMR != "pwd otp hwk mfa" || s.Factors != "password totp passkey passkey_uv" || !s.AuthTime.Equal(cur.Session.AuthTime) {
			t.Errorf("passkey step-up: %+v", s)
		}
		evs = f.signins(t)
		if d := evs[len(evs)-1].Detail; !strings.Contains(d, `"passkeys":"synced-uv"`) {
			t.Errorf("passkey step-up event: %s", d)
		}

		// A step-up only adds kinds: with both on again, a code keeps the passkey.
		f.secondFactors(t, "totp", "passkey")
		cur = f.cur(t, last)
		*f.clock = f.clock.Add(60 * time.Second)
		again, err := f.s.StepUp(ctx, cur, last, "", Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester)
		if err != nil {
			t.Fatal(err)
		}
		if s := f.cur(t, again).Session; s.Factors != "password totp passkey passkey_uv" {
			t.Errorf("step-up dropped a kind: %+v", s)
		}
	})
}

// loginPending signs alice in with her password and the TOTP code at offset, in another browser.
func (f *fixture) loginPending(t *testing.T, seed []byte, offset int64) string {
	t.Helper()
	o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/profile/", requester, "")
	if err != nil || o.Flow == "" {
		t.Fatal(o, err)
	}
	out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, offset)}, requester, "")
	if err != nil {
		t.Fatal(err)
	}
	// The other browser's session holds the password: its step-up challenge is its own.
	if s := f.cur(t, out.Cookie).Session; !s.Factors.Has(directory.FactorPassword) {
		t.Fatal(s)
	}
	return out.Cookie
}
