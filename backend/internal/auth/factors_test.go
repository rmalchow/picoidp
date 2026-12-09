package auth

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// passkeySignIn switches the server-wide passkey sign-in on or off.
func (f *fixture) passkeySignIn(t *testing.T, on bool) {
	t.Helper()
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.PolicyPatch{
		PasskeyFirstFactor: directory.Change[bool]{Set: true, Value: &on}}, nil); err != nil {
		t.Fatal(err)
	}
}

// secondFactors sets the server's setting as the former list of methods ms did, "mail" for the
// mail fallback (design.md Decision 2): a second factor required unless ms is empty, the
// methods of ms but mail (none for an empty list), the mail fallback exactly when ms names it.
func (f *fixture) secondFactors(t *testing.T, ms ...string) {
	t.Helper()
	methods := []string{}
	mail := false
	for _, m := range ms {
		if m == "mail" {
			mail = true
		} else {
			methods = append(methods, m)
		}
	}
	required := len(ms) > 0
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.PolicyPatch{
		SecondFactorMethods:  directory.Change[[]string]{Set: true, Value: &methods},
		SecondFactorRequired: directory.Change[bool]{Set: true, Value: &required},
		MailFallback:         directory.Change[bool]{Set: true, Value: &mail}}, nil); err != nil {
		t.Fatal(err)
	}
}

// setPolicy applies p to the server's setting.
func (f *fixture) setPolicy(t *testing.T, p directory.PolicyPatch) {
	t.Helper()
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, p, nil); err != nil {
		t.Fatal(err)
	}
}

// registerKey registers a new software security key for cur, answering with or without UV.
func (f *fixture) registerKey(t *testing.T, cur *Current, uv bool) (*authtest.SoftKey, protocol.UserVerificationRequirement, error) {
	t.Helper()
	return f.registerKind(t, cur, false, uv)
}

// registerKind registers a new software key, synced (backup eligible) or not, for cur.
func (f *fixture) registerKind(t *testing.T, cur *Current, synced, uv bool) (*authtest.SoftKey, protocol.UserVerificationRequirement, error) {
	t.Helper()
	k := authtest.NewSoftKey(t)
	k.BackupEligible = synced
	var requested protocol.UserVerificationRequirement
	p, _, err := f.s.AddPasskeyForTest(ctx, cur.User, "Key", func(opts *protocol.CredentialCreation) []byte {
		if sel := opts.Response.AuthenticatorSelection; sel.ResidentKey != protocol.ResidentKeyRequirementRequired ||
			sel.RequireResidentKey == nil || !*sel.RequireResidentKey {
			t.Errorf("registration options lost the resident key: %+v", sel)
		}
		requested = opts.Response.AuthenticatorSelection.UserVerification
		return k.Register(opts, uv)
	})
	if err == nil && p.UserVerified != uv {
		t.Errorf("stored user verification %v, answered %v", p.UserVerified, uv)
	}
	return k, requested, err
}

// requestedUV is the userVerification of request options (PasskeyOptions.JSON).
func requestedUV(t *testing.T, optionsJSON string) string {
	t.Helper()
	var o struct {
		UserVerification string `json:"userVerification"`
	}
	if err := json.Unmarshal([]byte(optionsJSON), &o); err != nil {
		t.Fatal(err)
	}
	return o.UserVerification
}

// TestSignInFactors: the factor kinds of each way to sign in (sign-in-methods design.md
// Decision 2).
func TestSignInFactors(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		const pw = "correct horse battery"
		level := func(what, cookie, amr string, want directory.Factors) {
			t.Helper()
			if s := f.cur(t, cookie).Session; s.AMR != amr || s.Factors != want {
				t.Errorf("%s: amr %q factors %q, want %q %q", what, s.AMR, s.Factors, amr, want)
			}
		}
		// The password alone.
		pwCookie := f.login(t, pw)
		level("password", pwCookie, "pwd", "password")

		// Password and TOTP.
		cur := f.cur(t, pwCookie)
		seed, _ := f.enrolTOTP(t, cur)
		*f.clock = f.clock.Add(90 * time.Second)
		o, err := f.s.Login(ctx, "", "alice", pw, "/profile/", requester, "")
		if err != nil || o.Flow == "" {
			t.Fatal(o, err)
		}
		out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil {
			t.Fatal(err)
		}
		level("password + TOTP", out.Cookie, "pwd otp mfa", "password totp")

		// Registration, while passkey sign-in is off: accepted, user verification preferred.
		k, v, err := f.registerKey(t, cur, false)
		if err != nil || v != protocol.VerificationPreferred {
			t.Fatalf("registration: %q %v", v, err)
		}

		// Password and a touch-only security key: passkey; user verification discouraged.
		o, err = f.s.Login(ctx, "", "alice", pw, "/profile/", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Flow)
		if err != nil || p.Passkey == nil || p.PasskeyOnly || p.Name != "alice" {
			t.Fatalf("pending: %+v %v", p, err)
		}
		if got := requestedUV(t, p.Passkey.JSON); got != string(protocol.VerificationPreferred) {
			t.Errorf("second factor requests %q", got)
		}
		out, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, false)}, requester, "")
		if err != nil {
			t.Fatal(err)
		}
		level("password + touch-only key", out.Cookie, "pwd hwk mfa", "password passkey")

		// Passkey sign-in off: no options; options sealed while on are refused after it went off.
		if _, err := f.s.LoginPasskeyOptions(ctx, ""); !errors.Is(err, ErrPasskeyOff) {
			t.Errorf("options while off: %v", err)
		}
		f.passkeySignIn(t, true)
		po, err := f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := requestedUV(t, po.JSON); got != string(protocol.VerificationRequired) {
			t.Errorf("passwordless requests %q", got)
		}
		f.passkeySignIn(t, false)
		sessions := f.count(t, &Session{})
		if _, err := f.s.PasskeyLogin(ctx, "", po.State, k.Assert(po.JSON, true), "/", requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("passwordless while off: %v", err)
		}

		// On: a touch-only answer is refused; with user verification, a passkey alone.
		f.passkeySignIn(t, true)
		po, err = f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.PasskeyLogin(ctx, "", po.State, k.Assert(po.JSON, false), "/", requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("touch-only alone: %v", err)
		}
		if f.count(t, &Session{}) != sessions {
			t.Error("a refused passkey created a session")
		}
		po, err = f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		out, err = f.s.PasskeyLogin(ctx, "", po.State, k.Assert(po.JSON, true), "/", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		level("passkey alone", out.Cookie, "hwk mfa", "passkey_alone")

		// Switched off: the passwordless session ends, those made with the password stay.
		f.passkeySignIn(t, false)
		if f.valid(t, out.Cookie) || !f.valid(t, pwCookie) {
			t.Errorf("switching off: passwordless valid %v, password valid %v", f.valid(t, out.Cookie), f.valid(t, pwCookie))
		}
	})
}

// TestNoFirstFactorRefused: no session exists without a password or a passkey alone.
func TestNoFirstFactorRefused(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		for _, fs := range []directory.Factors{"", "totp", "mail"} {
			if _, err := f.s.completeLogin(ctx, f.alice, "", methods{AMR: "pwd", Factors: fs}, f.s.ts(), "", requester, "", nil, rememberOpts{}); !errors.Is(err, errNoFirstFactor) {
				t.Errorf("factors %q: %v", fs, err)
			}
		}
		if f.count(t, &Session{}) != 0 {
			t.Error("session created")
		}
	})
}

// TestHasFactor: a held factor of a method switched on; and the enrolment counts.
func TestHasFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		both := directory.Requirement{Methods: []string{"totp", "passkey"}}
		onlyPasskey := directory.Requirement{Methods: []string{"passkey"}}
		onlyMail := directory.Requirement{SecondFactor: true, Methods: []string{}, MailFallback: true}
		has := func(p directory.Requirement) bool {
			t.Helper()
			ok, err := f.s.HasFactor(ctx, f.alice.ID, p)
			if err != nil {
				t.Fatal(err)
			}
			return ok
		}
		counts := func() Enrolment {
			t.Helper()
			e, err := f.s.EnrolmentCounts(ctx)
			if err != nil {
				t.Fatal(err)
			}
			return e
		}
		if has(both) || has(onlyPasskey) || counts().None == 0 || counts().TOTPOnly != 0 {
			t.Errorf("nothing yet: %+v", counts())
		}
		f.enrolTOTP(t, cur)
		if !has(both) || has(onlyPasskey) || has(onlyMail) || counts().TOTPOnly != 1 {
			t.Errorf("TOTP: %+v", counts())
		}
		if _, _, err := f.registerKey(t, cur, false); err != nil {
			t.Fatal(err)
		}
		if !has(both) || !has(onlyPasskey) || has(onlyMail) || counts().Both != 1 || counts().TOTPOnly != 0 {
			t.Errorf("passkey: %+v", counts())
		}
	})
}

// TestHeldFactorStep: the held-factor step accepts the factors of a method switched on, or,
// where the user holds none of those, every factor they hold (rework-sign-in §9 req. 5).
func TestHeldFactorStep(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		const pw = "correct horse battery"
		cur := f.current(t)
		seed, codes := f.enrolTOTP(t, cur)
		k, _, err := f.registerKey(t, cur, true)
		if err != nil {
			t.Fatal(err)
		}

		// Both on: every factor.
		o, err := f.s.Login(ctx, "", "alice", pw, "/oauth2/authorize?client_id=crm", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		if p, err := f.s.PendingSignIn(ctx, o.Flow); err != nil || p.PasskeyOnly || !p.TOTP || !p.Recovery || p.Passkey == nil {
			t.Errorf("both on: %+v %v", p, err)
		}

		// Only Passkey on: her TOTP secret is not offered and refused; the recovery codes stay.
		f.secondFactors(t, "passkey")
		o, err = f.s.Login(ctx, "", "alice", pw, "/oauth2/authorize?client_id=crm", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Flow)
		if err != nil || !p.PasskeyOnly || p.TOTP || !p.Recovery || p.Passkey == nil {
			t.Fatalf("passkey only: %+v %v", p, err)
		}
		*f.clock = f.clock.Add(90 * time.Second)
		if _, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("totp accepted: %v", err)
		}
		if left, err := f.s.RecoveryCodesLeft(ctx, f.alice.ID); err != nil || left != len(codes) {
			t.Errorf("recovery code used up: %d left", left)
		}
		c, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, true)}, requester, "")
		if err != nil {
			t.Fatal(err)
		}
		if s := f.cur(t, c.Cookie).Session; s.AMR != "pwd hwk mfa" || s.Factors != "password passkey passkey_uv" {
			t.Errorf("passkey: %+v", s)
		}

		// Only Code by mail on: she holds no factor of it, so every factor she holds is offered.
		f.secondFactors(t, "mail")
		o, err = f.s.Login(ctx, "", "alice", pw, "/", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		if p, err := f.s.PendingSignIn(ctx, o.Flow); err != nil || p.PasskeyOnly || !p.TOTP || !p.Recovery || p.Passkey == nil {
			t.Errorf("none of hers on: %+v %v", p, err)
		}
	})
}
