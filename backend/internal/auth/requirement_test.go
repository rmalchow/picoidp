package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/protocol"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"

	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestMailOnlySettingCarriedOver: the stored former setting "mail" became a second factor required,
// no method, the mail fallback on (design.md Decision 2). alice, holding only a TOTP secret, is
// asked her code, then offered the mail code, and gets in: for an application under the server's
// setting and for the admin app alike.
func TestMailOnlySettingCarriedOver(t *testing.T) {
	for _, target := range []struct {
		name string
		req  func(directory.SignInPolicy) directory.Requirement
	}{
		{"wiki", directory.SignInPolicy.Floor},
		{"admin app", directory.SignInPolicy.Admin},
	} {
		t.Run(target.name, func(t *testing.T) {
			each(t, func(t *testing.T, f *fixture) {
				seed, _ := f.enrolTOTP(t, f.current(t))
				*f.clock = f.clock.Add(30 * time.Second) // the enrolment used the current step
				f.secondFactors(t, "mail")
				f.requiring(target.req)
				o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=x", requester, "")
				if err != nil || o.Next != NextHeld {
					t.Fatalf("password: %+v %v", o, err)
				}
				if p, err := f.s.PendingSignIn(ctx, o.Flow); err != nil || !p.TOTP {
					t.Fatalf("held step: %+v %v", p, err)
				}
				out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
				if err != nil || out.Cookie != "" || out.Next != NextEnrol {
					t.Fatalf("code: %+v %v", out, err)
				}
				page, err := f.s.Enrolment(ctx, out.Flow)
				if err != nil || !page.Mail || page.TOTP || page.Passkey || !page.Required {
					t.Fatalf("enrolment: %+v %v", page, err)
				}
				m, _, err := f.s.ChooseEnrolment(ctx, out.Flow, KindMail, requester)
				if err != nil || m.Next != NextCode {
					t.Fatalf("mail: %+v %v", m, err)
				}
				in, _, err := f.s.EnterCode(ctx, m.Flow, f.lastCode(t), requester, "")
				if err != nil || in.Cookie == "" {
					t.Fatalf("mail code: %+v %v", in, err)
				}
				if s := f.cur(t, in.Cookie).Session; s.Factors != "password totp mail" {
					t.Errorf("session %q", s.Factors)
				}
			})
		})
	}
}

// TestPasskeyOnlyApplication: crm counts only passkeys and the mail fallback is on; alice,
// holding only a TOTP secret, proves it, then is offered adding a passkey and the mail code.
func TestPasskeyOnlyApplication(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		seed, _ := f.enrolTOTP(t, f.current(t))
		*f.clock = f.clock.Add(30 * time.Second) // the enrolment used the current step
		f.secondFactors(t, "totp", "passkey", "mail")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireSecondFactor: true, Methods: []string{directory.MethodPasskey}})
		})
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=crm", requester, "")
		if err != nil || o.Next != NextHeld {
			t.Fatalf("password: %+v %v", o, err)
		}
		out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil || out.Next != NextEnrol {
			t.Fatalf("code: %+v %v", out, err)
		}
		page, err := f.s.Enrolment(ctx, out.Flow)
		if err != nil || !page.Passkey || page.TOTP || !page.Mail || !page.OnlyPasskey {
			t.Errorf("enrolment: %+v %v", page, err)
		}
	})
}

// TestNothingToOffer: no method, the mail fallback refused by the application that requires a
// second factor: the sign-in ends with nothing created.
func TestNothingToOffer(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.secondFactors(t, "mail")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireSecondFactor: true, RefuseMailFallback: true})
		})
		before := f.count(t, &Session{})
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=gitlab", requester, "")
		if err != nil || o.Next != NextUnavailable || o.Cookie != "" || o.Flow != "" {
			t.Fatalf("password: %+v %v", o, err)
		}
		if n := f.count(t, &Session{}); n != before {
			t.Errorf("sessions %d → %d", before, n)
		}
	})
}

// TestUserVerificationRequired: where the application asks user verification, a passkey answer
// without it is accepted as the held factor and the sign-in goes on to the enrolment step, which
// registers a passkey with user verification required; with it, the session counts.
func TestUserVerificationRequired(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		k, _, err := f.registerKey(t, f.proved(cur), false)
		if err != nil {
			t.Fatal(err)
		}
		f.secondFactors(t, "totp", "passkey")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireSecondFactor: true, RequireUV: true})
		})
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=gitlab", requester, "")
		if err != nil || o.Next != NextHeld {
			t.Fatalf("password: %+v %v", o, err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Flow)
		if err != nil || p.Passkey == nil {
			t.Fatalf("held step: %+v %v", p, err)
		}
		// Asked, not required: the PIN-less key still answers, and the sign-in leads to enrolment.
		if got := requestedUV(t, p.Passkey.JSON); got != string(protocol.VerificationPreferred) {
			t.Errorf("held step requests %q", got)
		}
		out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, false)}, requester, "")
		if err != nil || out.Next != NextEnrol {
			t.Fatalf("passkey without user verification: %+v %v", out, err)
		}
		page, err := f.s.Enrolment(ctx, out.Flow)
		if err != nil || !page.Passkey || !page.TOTP || page.Mail {
			t.Errorf("enrolment: %+v %v", page, err)
		}
		// The registration asks user verification and refuses an answer without it.
		c, _, err := f.s.BeginEnrolPasskey(ctx, out.Flow)
		if err != nil {
			t.Fatal(err)
		}
		var opts protocol.CredentialCreation
		if err := json.Unmarshal([]byte(c.JSON), &opts.Response); err != nil {
			t.Fatal(err)
		}
		if got := opts.Response.AuthenticatorSelection.UserVerification; got != protocol.VerificationRequired {
			t.Errorf("registration asks %q", got)
		}
		id, _ := base64.RawURLEncoding.DecodeString(opts.Response.User.ID.(string))
		opts.Response.User.ID = protocol.URLEncodedBase64(id)
		if _, _, err := f.s.EnrolPasskey(ctx, out.Flow, "Key 2", c.State, authtest.NewSoftKey(t).Register(&opts, false), requester, ""); !errors.Is(err, ErrPasskeyFailed) {
			t.Errorf("unverified registration: %v", err)
		}
		// The same key with its PIN meets it.
		o, err = f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=gitlab", requester, "")
		if err != nil {
			t.Fatal(err)
		}
		p, err = f.s.PendingSignIn(ctx, o.Flow)
		if err != nil {
			t.Fatal(err)
		}
		out, _, err = f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, true)}, requester, "")
		if err != nil || out.Cookie == "" {
			t.Fatalf("passkey with user verification: %+v %v", out, err)
		}
		if s := f.cur(t, out.Cookie).Session; !s.Factors.Has(directory.FactorPasskeyUV) {
			t.Errorf("session %q", s.Factors)
		}
	})
}

// TestStepUpAsksUserVerification: a step-up for a target that asks user verification requests it
// as required; elsewhere it is discouraged.
func TestStepUpAsksUserVerification(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		cur := f.current(t)
		if _, _, err := f.registerKey(t, f.proved(cur), true); err != nil {
			t.Fatal(err)
		}
		f.secondFactors(t, "totp", "passkey")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireSecondFactor: true, RequireUV: true})
		})
		p, err := f.s.StepUpFactors(ctx, cur, "/oauth2/authorize?client_id=gitlab")
		if err != nil || p.Passkey == nil {
			t.Fatalf("step-up: %+v %v", p, err)
		}
		if got := requestedUV(t, p.Passkey.JSON); got != string(protocol.VerificationRequired) {
			t.Errorf("step-up asks %q", got)
		}
		f.needing(true)
		p, err = f.s.StepUpFactors(ctx, cur, "/oauth2/authorize?client_id=wiki")
		if err != nil || p.Passkey == nil {
			t.Fatalf("step-up: %+v %v", p, err)
		}
		if got := requestedUV(t, p.Passkey.JSON); got != string(protocol.VerificationDiscouraged) {
			t.Errorf("step-up without user verification asks %q", got)
		}
	})
}

// TestPINlessKeyGetsMailFallback: where user verification is required, a passkey that never
// answered with it does not count (design.md Decision 8): its holder is offered the mail code
// beside adding a passkey that verifies.
func TestPINlessKeyGetsMailFallback(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		k, _, err := f.registerKey(t, f.proved(f.current(t)), false)
		if err != nil {
			t.Fatal(err)
		}
		f.secondFactors(t, "passkey", "mail")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireUV: true})
		})
		o, err := f.s.Login(ctx, "", "alice", "correct horse battery", "/oauth2/authorize?client_id=gitlab", requester, "")
		if err != nil || o.Next != NextHeld {
			t.Fatalf("password: %+v %v", o, err)
		}
		p, err := f.s.PendingSignIn(ctx, o.Flow)
		if err != nil || p.Passkey == nil {
			t.Fatalf("held step: %+v %v", p, err)
		}
		out, _, err := f.s.SecondFactor(ctx, o.Flow, Factor{Method: MethodPasskey, State: p.Passkey.State, Credential: k.Assert(p.Passkey.JSON, false)}, requester, "")
		if err != nil || out.Next != NextEnrol {
			t.Fatalf("passkey without user verification: %+v %v", out, err)
		}
		if page, err := f.s.Enrolment(ctx, out.Flow); err != nil || !page.Passkey || !page.Mail {
			t.Errorf("enrolment: %+v %v", page, err)
		}
	})
}

// TestUnavailableBeforeNewPassword: a user without a password whose sign-in has nothing to offer
// ends at the code, before choosing a password (which would end their sessions).
func TestUnavailableBeforeNewPassword(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		f.secondFactors(t, "mail")
		f.requiring(func(p directory.SignInPolicy) directory.Requirement {
			return p.For(directory.ClientRequirement{RequireSecondFactor: true, RefuseMailFallback: true})
		})
		out, err := f.s.StartSignIn(ctx, "carl", "/oauth2/authorize?client_id=gitlab", requester)
		if err != nil || out.Next != NextCode {
			t.Fatalf("start: %+v %v", out, err)
		}
		o, _, err := f.s.EnterCode(ctx, out.Flow, f.lastCode(t), requester, "")
		if err != nil || o.Next != NextUnavailable || o.Cookie != "" || o.Flow != "" {
			t.Errorf("code: %+v %v", o, err)
		}
	})
}
