package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// needing makes every sign-in require the server's setting, with a second factor demanded when
// mfa (acr_values=mfa), as the web layer's hook does.
func (f *fixture) needing(mfa bool) {
	f.requiring(func(p directory.SignInPolicy) directory.Requirement {
		if mfa {
			return p.Floor().WithMFA()
		}
		return p.Floor()
	})
}

// requiring makes every sign-in require what req computes from the setting in force.
func (f *fixture) requiring(req func(directory.SignInPolicy) directory.Requirement) {
	f.s.Requirement = func(ctx context.Context, _ string) (directory.Requirement, error) {
		p, err := f.dir.Policy(ctx)
		return req(p), err
	}
}

// enrolTOTPInFlow adds an authenticator in a flow waiting at its enrolment step.
func (f *fixture) enrolTOTPInFlow(t *testing.T, flow string) Enrolled {
	t.Helper()
	before := f.count(t, &totpSecret{})
	setup, _, err := f.s.BeginEnrolTOTP(ctx, flow)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := b32.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.EnrolTOTP(ctx, flow, setup.State, "000000x", requester, ""); !errors.Is(err, ErrWrongCode) {
		t.Errorf("wrong code: %v", err)
	}
	// After a wrong code the same set-up, its state not sealed anew; nothing stored yet.
	again, _, err := f.s.RetryEnrolTOTP(ctx, flow, setup.State)
	if err != nil || again.Secret != setup.Secret || again.State != setup.State || again.QR != setup.QR {
		t.Errorf("retry: %v", err)
	}
	if n := f.count(t, &totpSecret{}); n != before {
		t.Errorf("secrets before its code: %d, %d before", n, before)
	}
	out, _, err := f.s.EnrolTOTP(ctx, flow, setup.State, hotp(seed, uint64(totpStepAt(*f.clock))), requester, "")
	if err != nil || out.Cookie == "" {
		t.Fatalf("enrol: %+v %v", out, err)
	}
	return out
}

// TestEnrolSecondFactor: with the built-in second factors, alice, who has only a password, passes
// a confirm code (a first second factor after a password alone), then adds an authenticator app,
// gets recovery codes and a session with it; her other session ends and she is mailed.
func TestEnrolSecondFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		other := f.login(t, pw)
		f.needing(false)
		o, err := f.s.Login(ctx, "", "alice", pw, "/oauth2/authorize?client_id=crm", requester, "")
		if err != nil || o.Next != NextCode {
			t.Fatalf("password: %+v %v", o, err)
		}
		// Nothing is enrolled before the confirm code.
		if _, _, err := f.s.BeginEnrolTOTP(ctx, o.Flow); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("enrolment before the code: %v", err)
		}
		o, ret, err := f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil || o.Next != NextEnrol || ret != "/oauth2/authorize?client_id=crm" {
			t.Fatalf("confirm: %+v %v", o, err)
		}
		p, err := f.s.Enrolment(ctx, o.Flow)
		if err != nil || !p.TOTP || !p.Passkey || p.Optional || !p.Required || p.Mail {
			t.Errorf("chooser: %+v %v", p, err)
		}
		if _, _, err := f.s.SkipEnrolment(ctx, o.Flow, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("not now where the setting needs it: %v", err)
		}
		*f.clock = f.clock.Add(time.Minute)
		out := f.enrolTOTPInFlow(t, o.Flow)
		if len(out.Codes) != recoveryCount {
			t.Errorf("%d recovery codes", len(out.Codes))
		}
		s := f.cur(t, out.Cookie).Session
		if s.AMR != "pwd otp mfa" || s.Factors != "password totp" || s.ProvedAt == nil {
			t.Errorf("session %q %q %v", s.AMR, s.Factors, s.ProvedAt)
		}
		if f.valid(t, other) {
			t.Error("the other session survived the enrolment")
		}
		if m := f.mail.sent[len(f.mail.sent)-1]; m.Template != mail.SignInChanged {
			t.Errorf("last mail %s", m.Template)
		}
		// The flow is spent.
		if _, _, err := f.s.BeginEnrolTOTP(ctx, o.Flow); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("flow after the enrolment: %v", err)
		}
	})
}

// TestEnrolTOTPRetry: a set-up state serves only its own flow, and none once the secret is stored.
func TestEnrolTOTPRetry(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.needing(false)
		atEnrol := func() string {
			o, err := f.s.Login(ctx, "", "alice", pw, "/oauth2/authorize?client_id=crm", requester, "")
			if err != nil || o.Next != NextCode {
				t.Fatalf("password: %+v %v", o, err)
			}
			o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
			if err != nil || o.Next != NextEnrol {
				t.Fatalf("confirm: %+v %v", o, err)
			}
			*f.clock = f.clock.Add(time.Minute)
			return o.Flow
		}
		one, two := atEnrol(), atEnrol()
		setup, _, err := f.s.BeginEnrolTOTP(ctx, two)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.RetryEnrolTOTP(ctx, one, setup.State); !errors.Is(err, ErrInvalidState) {
			t.Errorf("another flow's state: %v", err)
		}
		if _, _, err := f.s.RetryEnrolTOTP(ctx, one, "x"); !errors.Is(err, ErrInvalidState) {
			t.Errorf("no state: %v", err)
		}
		f.enrolTOTPInFlow(t, two)
		if _, _, err := f.s.RetryEnrolTOTP(ctx, two, setup.State); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("after the secret was stored: %v", err)
		}
	})
}

// TestEnrolAfterCode: carl, created without a password, takes the sign-in code, chooses a
// password and, the flow having used a code, adds his factor without a confirm code.
func TestEnrolAfterCode(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.needing(false)
		o, err := f.s.StartSignIn(ctx, "carl", "/", requester)
		if err != nil || o.Next != NextCode {
			t.Fatal(o, err)
		}
		o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil || o.Next != NextNewPassword {
			t.Fatal(o, err)
		}
		n := len(f.mail.sent)
		o, _, err = f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || o.Next != NextEnrol || o.Cookie != "" {
			t.Fatalf("new password: %+v %v", o, err)
		}
		for _, m := range f.mail.sent[n:] {
			if m.Template == mail.Code {
				t.Error("a confirm code after a sign-in code")
			}
		}
		out := f.enrolTOTPInFlow(t, o.Flow)
		if s := f.cur(t, out.Cookie).Session; s.AMR != "pwd otp mfa" || s.Factors != "password totp" || len(out.Codes) == 0 {
			t.Errorf("session %q %q, %d codes", s.AMR, s.Factors, len(out.Codes))
		}
	})
}

// TestEnrolmentLink: /login?enrol=totp from alice's session: the name is hers, the password and
// her authenticator first, then a new authenticator replaces the old one; no recovery codes (not
// her first factor). Another user's password does not pass the locked flow.
func TestEnrolmentLink(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		seed, _ := f.enrolTOTP(t, cur)
		*f.clock = f.clock.Add(time.Minute)
		o, err := f.s.StartEnrolment(ctx, cur, "bob", EnrolTOTP, "/profile/security", requester)
		if err != nil || o.Next != NextPassword {
			t.Fatal(o, err)
		}
		if name, _ := f.s.SignInName(o.Flow); name != "alice" || !f.s.SignInLocked(o.Flow) {
			t.Errorf("name %q, locked %v", name, f.s.SignInLocked(o.Flow))
		}
		o, err = f.s.Login(ctx, o.Flow, "alice", pw, "/profile/security", requester, "")
		if err != nil || o.Next != NextHeld {
			t.Fatal(o, err)
		}
		// The link named one method, the only one to choose: straight to its page.
		o, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil || o.Next != NextEnrol+"/"+EnrolTOTP {
			t.Fatalf("held: %+v %v", o, err)
		}
		*f.clock = f.clock.Add(time.Minute)
		out := f.enrolTOTPInFlow(t, o.Flow)
		if len(out.Codes) != 0 || f.count(t, &totpSecret{}) != 1 {
			t.Errorf("%d codes, %d secrets", len(out.Codes), f.count(t, &totpSecret{}))
		}
		var n int64
		f.gdb.Model(&directory.AuditEvent{}).Where("action = ? AND detail = ?", "user.mfa.totp.remove", `{"replaced":true}`).Count(&n)
		if n != 1 {
			t.Errorf("%d replacement events", n)
		}
		if ok, _ := f.s.checkTOTP(f.gdb, f.alice.ID, f.code(seed, 1)); ok {
			t.Error("the old authenticator still works")
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		bob, err := f.dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "bob", Email: "bob@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		hash, _ := f.s.hasher.Hash(ctx, "bob's horse battery")
		f.gdb.Model(&credential{}).Where("id = ?", bob.ID).Update("password_hash", hash)
		o, err := f.s.StartEnrolment(ctx, cur, "", EnrolPassword, "/profile/security", requester)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Login(ctx, o.Flow, "bob", "bob's horse battery", "/", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("bob in alice's flow: %v", err)
		}
		o, err = f.s.Login(ctx, o.Flow, "alice", pw, "/profile/security", requester, "")
		if err != nil || o.Next != NextNewPassword {
			t.Fatalf("change password: %+v %v", o, err)
		}
		o, _, err = f.s.SetNewPassword(ctx, o.Flow, "new horse battery", requester, "")
		if err != nil || o.Cookie == "" || f.events(t, "enrol") != 1 {
			t.Errorf("new password: %+v %v, %d events", o, err, f.events(t, "enrol"))
		}
	})
}

// TestEnrolPasskeyHint: with only Passkey on, alice adds a security key that answers without
// user verification: the PIN hint shows only while passkeys may sign in on their own.
func TestEnrolPasskeyHint(t *testing.T) {
	for _, alone := range []bool{false, true} {
		each(t, func(t *testing.T, f *fixture) {
			f.passkeySignIn(t, alone)
			f.secondFactors(t, "passkey")
			f.needing(false)
			o, err := f.s.Login(ctx, "", "alice", pw, "/", requester, "")
			if err != nil || o.Next != NextCode {
				t.Fatal(o, err)
			}
			o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
			if err != nil || o.Next != NextEnrol {
				t.Fatal(o, err)
			}
			if p, _ := f.s.Enrolment(ctx, o.Flow); p.TOTP || !p.Passkey || !p.OnlyPasskey {
				t.Errorf("chooser: %+v", p)
			}
			if _, _, err := f.s.BeginEnrolTOTP(ctx, o.Flow); !errors.Is(err, ErrPendingInvalid) {
				t.Errorf("authenticator where a passkey is needed: %v", err)
			}
			c, _, err := f.s.BeginEnrolPasskey(ctx, o.Flow)
			if err != nil {
				t.Fatal(err)
			}
			var opts protocol.CredentialCreation
			if err := json.Unmarshal([]byte(c.JSON), &opts.Response); err != nil {
				t.Fatal(err)
			}
			id, _ := base64.RawURLEncoding.DecodeString(opts.Response.User.ID.(string))
			opts.Response.User.ID = protocol.URLEncodedBase64(id)
			k := authtest.NewSoftKey(t)
			out, _, err := f.s.EnrolPasskey(ctx, o.Flow, "YubiKey 5", c.State, k.Register(&opts, false), requester, "")
			if err != nil {
				t.Fatal(err)
			}
			if out.PINHint != alone || len(out.Codes) != recoveryCount {
				t.Errorf("passkey sign-in %v: hint %v, %d codes", alone, out.PINHint, len(out.Codes))
			}
			if s := f.cur(t, out.Cookie).Session; s.Factors != "password passkey" || s.AMR != "pwd hwk mfa" {
				t.Errorf("session %q %q", s.AMR, s.Factors)
			}
		})
	}
}

// TestMailSecondFactor: with Code by mail on, alice, who holds no factor, is offered "Email me a
// code instead" beside the enabled methods without a confirm code first; the second-factor code
// completes her sign-in with acr mfa and amr pwd mail. Choosing an authenticator app instead asks
// the confirm code first. Code by mail switched off voids a code sent before. A holder of only
// factors switched off is offered it too, after the held step.
func TestMailSecondFactor(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t, "totp", "mail")
		f.needing(false)
		o, err := f.s.Login(ctx, "", "alice", pw, "/oauth2/authorize?client_id=crm", requester, "")
		if err != nil || o.Next != NextEnrol {
			t.Fatalf("password: %+v %v", o, err)
		}
		p, err := f.s.Enrolment(ctx, o.Flow)
		if err != nil || !p.TOTP || p.Passkey || !p.Mail || !p.Required {
			t.Errorf("chooser: %+v %v", p, err)
		}
		// The authenticator app waits for the confirm code.
		if _, _, err := f.s.BeginEnrolTOTP(ctx, o.Flow); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("authenticator before the confirm code: %v", err)
		}
		c, _, err := f.s.ChooseEnrolment(ctx, o.Flow, KindTOTP, requester)
		if err != nil || c.Next != NextCode {
			t.Fatalf("choose totp: %+v %v", c, err)
		}
		c, _, err = f.s.EnterCode(ctx, c.Flow, f.lastCode(t), requester, "")
		if err != nil || c.Next != NextEnrol+"/totp" {
			t.Fatalf("confirm: %+v %v", c, err)
		}

		// The mail code: no confirm code, its own purpose.
		*f.clock = f.clock.Add(2 * time.Minute)
		m, _, err := f.s.ChooseEnrolment(ctx, o.Flow, KindMail, requester)
		if err != nil || m.Next != NextCode {
			t.Fatalf("choose mail: %+v %v", m, err)
		}
		if page, err := f.s.CodePage(ctx, m.Flow); err != nil || page.Purpose != PurposeSecondFactor {
			t.Errorf("code page: %+v %v", page, err)
		}
		out, _, err := f.s.EnterCode(ctx, m.Flow, f.lastCode(t), requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("mail code: %+v %v", out, err)
		}
		s := f.cur(t, out.Cookie).Session
		pol := directory.SignInPolicy{SecondFactorRequired: true, SecondFactorMethods: []string{"totp"}, MailFallback: true}
		if s.AMR != "pwd mail" || s.Factors != "password mail" || pol.Floor().ACR(s.Factors) != "mfa" {
			t.Errorf("session %q %q", s.AMR, s.Factors)
		}

		// Switched off: a code sent before no longer counts.
		*f.clock = f.clock.Add(2 * time.Minute)
		o, err = f.s.Login(ctx, "", "alice", pw, "/", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		m, _, err = f.s.ChooseEnrolment(ctx, o.Flow, KindMail, requester)
		if err != nil {
			t.Fatal(err)
		}
		f.secondFactors(t, "totp")
		if _, _, err := f.s.EnterCode(ctx, m.Flow, f.lastCode(t), requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("mail code after switching off: %v", err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		// A holder of a factor of a method switched off proves it at the held step, never by the
		// mail code there; then, holding nothing that counts, is offered the mail code beside
		// what is on (review M1: otherwise stuck).
		seed, _ := f.enrolTOTP(t, f.current(t))
		f.secondFactors(t, "passkey", "mail")
		f.needing(false)
		*f.clock = f.clock.Add(time.Minute)
		o, err := f.s.Login(ctx, "", "alice", pw, "/", requester, "")
		if err != nil || o.Next != NextHeld {
			t.Fatal(o, err)
		}
		if _, _, err := f.s.ChooseEnrolment(ctx, o.Flow, KindMail, requester); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("mail code at the held step: %v", err)
		}
		o, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil || o.Next != NextEnrol {
			t.Fatalf("held: %+v %v", o, err)
		}
		if p, err := f.s.Enrolment(ctx, o.Flow); err != nil || p.TOTP || !p.Passkey || !p.Mail || !p.Required {
			t.Errorf("chooser: %+v %v", p, err)
		}
		m, _, err := f.s.ChooseEnrolment(ctx, o.Flow, KindMail, requester)
		if err != nil || m.Next != NextCode {
			t.Fatalf("choose mail: %+v %v", m, err)
		}
		out, _, err := f.s.EnterCode(ctx, m.Flow, f.lastCode(t), requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("mail code: %+v %v", out, err)
		}
		if s := f.cur(t, out.Cookie).Session; s.Factors != "password totp mail" {
			t.Errorf("session %q", s.Factors)
		}
	})
}

// TestRecoveryNeedsConfirm: a recovery code proves nothing without the confirm code after it,
// whatever the setting offers to enrol: no password written, no session, no proof (review H1).
func TestRecoveryNeedsConfirm(t *testing.T) {
	for _, methods := range [][]string{nil, {"mail"}} {
		each(t, func(t *testing.T, f *fixture) {
			cur := f.current(t)
			_, codes := f.enrolTOTP(t, cur)
			f.secondFactors(t, methods...)

			// An enrolment link naming the password: the confirm code comes before the new password.
			o, err := f.s.StartEnrolment(ctx, cur, "", EnrolPassword, "/profile/security", requester)
			if err != nil {
				t.Fatal(err)
			}
			if o, err = f.s.Login(ctx, o.Flow, "alice", pw, "/profile/security", requester, ""); err != nil || o.Next != NextHeld {
				t.Fatal(o, err)
			}
			o, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: codes[0]}, requester, "")
			if err != nil || o.Next != NextCode || o.Cookie != "" {
				t.Fatalf("%v: recovery before a new password: %+v %v", methods, o, err)
			}
			if o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, ""); err != nil || o.Next != NextNewPassword {
				t.Fatalf("%v: confirm: %+v %v", methods, o, err)
			}

			// A plain sign-in: the confirm code before the session, which then records the proof.
			*f.clock = f.clock.Add(time.Minute) // past the confirm code's send cap
			o, err = f.s.Login(ctx, "", "alice", pw, "/", requester, "")
			if err != nil || o.Next != NextHeld {
				t.Fatal(o, err)
			}
			o, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodRecovery, Code: codes[1]}, requester, "")
			if err != nil || o.Next != NextCode || o.Cookie != "" {
				t.Fatalf("%v: recovery before a session: %+v %v", methods, o, err)
			}
			o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
			if err != nil || o.Cookie == "" {
				t.Fatalf("%v: confirm: %+v %v", methods, o, err)
			}
			if s := f.cur(t, o.Cookie).Session; s.ProvedAt == nil || s.Factors != "password recovery" {
				t.Errorf("%v: session %q, proof %v", methods, s.Factors, s.ProvedAt)
			}
		})
	}
}

// TestStepUpRecoveryNoProof: a step-up with a recovery code keeps the session's proof as it was.
func TestStepUpRecoveryNoProof(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cookie := f.login(t, pw)
		_, codes := f.enrolTOTP(t, f.cur(t, cookie))
		// The sign-in, made before alice held a factor, proved her password; taken as gone here.
		if err := f.gdb.Model(&Session{}).Where("user_id = ?", f.alice.ID).Update("proved_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		next, err := f.s.StepUp(ctx, f.cur(t, cookie), cookie, "", Factor{Method: MethodRecovery, Code: codes[0]}, requester)
		if err != nil || next == "" {
			t.Fatal(next, err)
		}
		if s := f.cur(t, next).Session; s.ProvedAt != nil || !s.Factors.Has(directory.FactorRecovery) {
			t.Errorf("step-up by recovery code: factors %q, proof %v", s.Factors, s.ProvedAt)
		}
	})
}

// TestMailSecondFactorLink: with Code by mail on, /login?enrol=second-factor from the session of
// alice, who holds no factor, offers "Email me a code instead"; the mailed code completes the
// sign-in rather than coming back to the chooser. With Code by mail off it is not offered.
func TestMailSecondFactorLink(t *testing.T) {
	const ret = "/oauth2/authorize?client_id=crm&acr_values=mfa"
	// toChooser follows the link from alice's session to the chooser (a password or a confirm
	// code first, where the flow asks for one).
	toChooser := func(t *testing.T, f *fixture) string {
		t.Helper()
		cur := f.current(t) // signed in before the setting needs more
		f.needing(true)
		o, err := f.s.StartEnrolment(ctx, cur, "", EnrolSecondFactor, ret, requester)
		for err == nil && o.Next != NextEnrol {
			switch o.Next {
			case NextPassword:
				o, err = f.s.Login(ctx, o.Flow, "alice", pw, ret, requester, "")
			case NextCode:
				o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
			default:
				t.Fatalf("step %+v", o)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		return o.Flow
	}
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t, "totp", "mail")
		flow := toChooser(t, f)
		if p, err := f.s.Enrolment(ctx, flow); err != nil || !p.TOTP || !p.Mail {
			t.Errorf("chooser: %+v %v", p, err)
		}
		m, _, err := f.s.ChooseEnrolment(ctx, flow, KindMail, requester)
		if err != nil || m.Next != NextCode {
			t.Fatalf("choose mail: %+v %v", m, err)
		}
		out, _, err := f.s.EnterCode(ctx, m.Flow, f.lastCode(t), requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("mail code: %+v %v", out, err)
		}
		if s := f.cur(t, out.Cookie).Session; s.Factors != "password mail" {
			t.Errorf("session factors %q", s.Factors)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t, "totp", "passkey")
		if p, err := f.s.Enrolment(ctx, toChooser(t, f)); err != nil || p.Mail {
			t.Errorf("chooser with Code by mail off: %+v %v", p, err)
		}
	})
}

// codeMails counts the code mails sent since n.
func (f *fixture) codeMails(n int) int {
	c := 0
	for _, m := range f.mail.sent[n:] {
		if m.Template == mail.Code {
			c++
		}
	}
	return c
}

// TestRecentCodeCounts (mail-code-carries-over): a sign-in or confirm code accepted in the flow
// within 5 minutes stands in for "Email me a code instead"; only one code mail in the sign-in.
func TestRecentCodeCounts(t *testing.T) {
	// carl, no password: sign-in code, then a password 2 minutes later.
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t, "totp", "mail")
		f.needing(false)
		n := len(f.mail.sent)
		o, err := f.s.StartSignIn(ctx, "carl", "/", requester)
		if err != nil || o.Next != NextCode {
			t.Fatal(o, err)
		}
		o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil || o.Next != NextNewPassword {
			t.Fatal(o, err)
		}
		*f.clock = f.clock.Add(2 * time.Minute)
		out, _, err := f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("new password: %+v %v", out, err)
		}
		if s := f.cur(t, out.Cookie).Session; s.AMR != "pwd mail" || s.Factors != "password mail" {
			t.Errorf("session %q %q", s.AMR, s.Factors)
		}
		if c := f.codeMails(n); c != 1 {
			t.Errorf("%d code mails", c)
		}
	})
	// Too late: 6 minutes after the code, the choice as without it.
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t, "totp", "mail")
		f.needing(false)
		o, _ := f.s.StartSignIn(ctx, "carl", "/", requester)
		o, _, err := f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil {
			t.Fatal(err)
		}
		*f.clock = f.clock.Add(6 * time.Minute)
		o, _, err = f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || o.Next != NextEnrol {
			t.Fatalf("new password: %+v %v", o, err)
		}
		if p, err := f.s.Enrolment(ctx, o.Flow); err != nil || !p.TOTP || !p.Mail {
			t.Errorf("chooser: %+v %v", p, err)
		}
	})
	// Mail code off: the authenticator app, no further code.
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t, "totp")
		f.needing(false)
		n := len(f.mail.sent)
		o, _ := f.s.StartSignIn(ctx, "carl", "/", requester)
		o, _, err := f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil {
			t.Fatal(err)
		}
		o, _, err = f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || o.Next != NextEnrol || f.codeMails(n) != 1 {
			t.Fatalf("new password: %+v %v, %d mails", o, err, f.codeMails(n))
		}
	})
	// Nothing needed: no kind mail.
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t)
		o, _ := f.s.StartSignIn(ctx, "carl", "/", requester)
		o, _, _ = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		out, _, err := f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatal(out, err)
		}
		if s := f.cur(t, out.Cookie).Session; s.Factors != "password" {
			t.Errorf("session %q", s.Factors)
		}
	})
	// Unverified alice: password, confirm code, then a session of password mail.
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		f.secondFactors(t, "totp", "mail")
		f.needing(false)
		n := len(f.mail.sent)
		o, err := f.s.Login(ctx, "", "alice", pw, "/", requester, "")
		if err != nil || o.Next != NextCode {
			t.Fatal(o, err)
		}
		out, _, err := f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("confirm: %+v %v", out, err)
		}
		if s := f.cur(t, out.Cookie).Session; s.Factors != "password mail" {
			t.Errorf("session %q", s.Factors)
		}
		if c := f.codeMails(n); c != 1 {
			t.Errorf("%d code mails", c)
		}
	})
	// A factor chosen before the (deferred) confirm code: still that factor.
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t, "totp", "mail")
		f.needing(false)
		o, _ := f.s.Login(ctx, "", "alice", pw, "/", requester, "")
		c, _, err := f.s.ChooseEnrolment(ctx, o.Flow, KindTOTP, requester)
		if err != nil || c.Next != NextCode {
			t.Fatal(c, err)
		}
		c, _, err = f.s.EnterCode(ctx, c.Flow, f.lastCode(t), requester, "")
		if err != nil || c.Next != NextEnrol+"/totp" || c.Cookie != "" {
			t.Fatalf("confirm: %+v %v", c, err)
		}
	})
	// An enrolment link naming a second factor keeps the choice.
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t, "totp", "mail")
		o, err := f.s.StartEnrolment(ctx, nil, "carl", EnrolSecondFactor, "/", requester)
		if err != nil || o.Next != NextCode {
			t.Fatal(o, err)
		}
		o, _, err = f.s.EnterCode(ctx, o.Flow, f.lastCode(t), requester, "")
		if err != nil {
			t.Fatal(err)
		}
		o, _, err = f.s.SetNewPassword(ctx, o.Flow, "carl's horse battery", requester, "")
		if err != nil || o.Next != NextEnrol || o.Cookie != "" {
			t.Fatalf("new password: %+v %v", o, err)
		}
		if p, err := f.s.Enrolment(ctx, o.Flow); err != nil || !p.TOTP || !p.Mail {
			t.Errorf("chooser: %+v %v", p, err)
		}
	})
}
