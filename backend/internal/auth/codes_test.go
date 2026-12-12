package auth

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

const pw = "correct horse battery"

// unverify clears alice's verified flag, as an administrator's change would.
func (f *fixture) unverify(t *testing.T) {
	t.Helper()
	if err := f.gdb.Table("directory_objects").Where("id = ?", f.alice.ID).Update("email_verified", false).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) verified(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	u, err := f.dir.User(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return u.EmailVerified
}

// lastCode is the code of the last mail, which must be a code mail; its subject data has none.
func (f *fixture) lastCode(t *testing.T) string {
	t.Helper()
	if len(f.mail.sent) == 0 {
		t.Fatal("no mail sent")
	}
	m := f.mail.sent[len(f.mail.sent)-1]
	if m.Template != mail.Code || len(field(m, "Code")) != 9 {
		t.Fatalf("last mail %s %v", m.Template, len(field(m, "Code")))
	}
	return field(m, "Code")
}

// wrongCode is a well-formed mail code other than code, so it is counted and compared.
func wrongCode(code string) string {
	if code == "zzzz-zzzz" {
		return "zzzz-zzzy"
	}
	return "zzzz-zzzz"
}

// carl is a user an administrator just created: no password, no factor, an unverified address in
// its seven-day window.
func (f *fixture) carl(t *testing.T) directory.User {
	t.Helper()
	u, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
		directory.UserInput{Username: "carl", Email: "carl@example.org", DisplayName: "Carl", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// forgot starts a flow for name and asks "Forgot your password?".
func (f *fixture) forgot(t *testing.T, name string, cl Requester) Outcome {
	t.Helper()
	out, err := f.s.StartSignIn(ctx, name, "/profile/", cl)
	if err != nil || out.Next != NextPassword {
		t.Fatalf("start: %+v %v", out, err)
	}
	out, err = f.s.Forgot(ctx, out.Flow, "/oauth2/authorize?client_id=crm", cl)
	if err != nil || out.Next != NextCode || out.Flow == "" {
		t.Fatalf("forgot: %+v %v", out, err)
	}
	return out
}

// TestCheckYourEmail: an account without a first factor gets the code page; the code, then a new
// password, signs in with the factor password and the methods pwd.
func TestCheckYourEmail(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		carl := f.carl(t)
		out, err := f.s.StartSignIn(ctx, "Carl", "/oauth2/authorize?client_id=crm", requester)
		if err != nil || out.Next != NextCode {
			t.Fatalf("start: %+v %v", out, err)
		}
		p, err := f.s.CodePage(ctx, out.Flow)
		if err != nil || p.Purpose != PurposeSignIn || p.Return != "/oauth2/authorize?client_id=crm" || p.Name != "Carl" { // the name as entered, for the chip
			t.Fatalf("page: %+v %v", p, err)
		}
		code := f.lastCode(t)
		if m := f.mail.sent[0]; m.To != "carl@example.org" || strings.Contains(f.log.String(), code) {
			t.Errorf("mail to %s, or the code in the log", m.To)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, wrongCode(code), requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("wrong code: %v", err)
		}
		next, ret, err := f.s.EnterCode(ctx, out.Flow, " "+code+" ", requester, "")
		if err != nil || next.Next != NextNewPassword || next.Cookie != "" || ret != "/oauth2/authorize?client_id=crm" {
			t.Fatalf("code: %+v %v", next, err)
		}
		if !f.verified(t, carl.ID) {
			t.Error("a correct code did not verify the address")
		}
		// The code is used up: the flow that held it cannot use it again.
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("second use: %v", err)
		}
		pp, err := f.s.NewPasswordPage(ctx, next.Flow)
		if err != nil || pp.Name != "carl" {
			t.Errorf("new password page: %+v %v", pp, err)
		}
		var pe *PasswordError
		if _, _, err := f.s.SetNewPassword(ctx, next.Flow, "carl", requester, ""); !errors.As(err, &pe) {
			t.Errorf("the name as password: %v", err)
		}
		o, ret, err := f.s.SetNewPassword(ctx, next.Flow, "carl's horse battery", requester, "")
		cookie := o.Cookie
		if err != nil || cookie == "" || ret != "/oauth2/authorize?client_id=crm" {
			t.Fatal(cookie, err)
		}
		s := f.cur(t, cookie).Session
		if s.AMR != "pwd" || s.Factors != "password" {
			t.Errorf("session %q %v", s.AMR, s.Factors)
		}
		if f.eventsFor(t, carl.ID, "code") != 1 {
			t.Error("no user.password.set via code")
		}
		if m := f.mail.sent[len(f.mail.sent)-1]; m.Template != mail.SignInChanged || m.To != "carl@example.org" {
			t.Errorf("last mail %s to %s", m.Template, m.To)
		}
		// The flow is spent: the password is written once.
		if _, _, err := f.s.SetNewPassword(ctx, next.Flow, "other horse battery", requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("second password: %v", err)
		}
		// With a password, carl gets the password page like everybody.
		if out, err := f.s.StartSignIn(ctx, "carl", "", requester); err != nil || out.Next != NextPassword {
			t.Errorf("after the password: %+v %v", out, err)
		}
	})
}

// TestCodeWindow: an unverified address an administrator set gets sign-in codes for seven days;
// the bootstrap address while it has no password; a password posted for carl sends nothing.
func TestCodeWindow(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		if _, err := f.s.Login(ctx, "", "carl", "anything at all", "", requester, ""); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("password for carl: %v", err)
		}
		if len(f.mail.sent) != 0 {
			t.Error("a password post sent a mail")
		}
		*f.clock = f.clock.Add(directory.CodeWindow + time.Minute)
		if out, err := f.s.StartSignIn(ctx, "carl", "", requester); err != nil || out.Next != NextPassword || len(f.mail.sent) != 0 {
			t.Errorf("after the window: %+v %v, %d mails", out, err, len(f.mail.sent))
		}
		// The bootstrap address alone is not enough: only the bootstrap user has the exemption.
		f.s.cfg.BootstrapEmail = "CARL@example.org"
		if out, err := f.s.StartSignIn(ctx, "carl", "", requester); err != nil || out.Next != NextPassword || len(f.mail.sent) != 0 {
			t.Errorf("bootstrap address, another user: %+v %v, %d mails", out, err, len(f.mail.sent))
		}
		carl, _ := f.dir.UserByLogin(ctx, "carl")
		f.s.BootstrapUser = carl.ID
		if out, err := f.s.StartSignIn(ctx, "carl", "", requester); err != nil || out.Next != NextCode || len(f.mail.sent) != 1 {
			t.Errorf("bootstrap user: %+v %v, %d mails", out, err, len(f.mail.sent))
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		// "Send sign-in" opens the window again and mails no secret.
		carl := f.carl(t)
		*f.clock = f.clock.Add(directory.CodeWindow + time.Minute)
		if err := f.s.SendSignIn(ctx, directory.Actor{ID: f.alice.ID, Name: "alice"}, carl.ID); err != nil {
			t.Fatal(err)
		}
		m := f.mail.sent[0]
		if m.Template != mail.Welcome || field(m, "Link") != "https://www.idp.acmealias.org/login" || field(m, "Code") != "" {
			t.Errorf("mail %+v", m)
		}
		var evs []directory.AuditEvent
		if err := f.gdb.Where("action = ? AND target_id = ?", "user.signin.mail", carl.ID).Find(&evs).Error; err != nil || len(evs) != 1 || evs[0].ActorName != "alice" {
			t.Errorf("events %+v %v", evs, err)
		}
		if out, err := f.s.StartSignIn(ctx, "carl", "", requester); err != nil || out.Next != NextCode {
			t.Errorf("after send sign-in: %+v %v", out, err)
		}
	})
}

// TestForgot: the same code page for every name; a code only for a verified address; the held
// factor comes before any password write.
func TestForgot(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		other := f.login(t, pw)
		unknown := f.forgot(t, "nobody@example.org", requester)
		if len(f.mail.sent) != 0 {
			t.Error("mail for an unknown name")
		}
		known := f.forgot(t, "alice", requester)
		if len(known.Flow) != len(unknown.Flow) {
			t.Errorf("flow cookies of %d and %d bytes", len(known.Flow), len(unknown.Flow))
		}
		code := f.lastCode(t)
		if _, _, err := f.s.EnterCode(ctx, unknown.Flow, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("alice's code in the unknown name's flow: %v", err)
		}
		next, _, err := f.s.EnterCode(ctx, known.Flow, code, requester, "")
		if err != nil || next.Next != NextNewPassword {
			t.Fatal(next, err)
		}
		o, ret, err := f.s.SetNewPassword(ctx, next.Flow, "reset horse battery", requester, "")
		cookie := o.Cookie
		if err != nil || ret != "/oauth2/authorize?client_id=crm" {
			t.Fatal(err)
		}
		if f.valid(t, other) || !f.valid(t, cookie) {
			t.Error("the other session survived, or the new one is not valid")
		}
		f.login(t, "reset horse battery")
	})
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		f.forgot(t, "alice", requester)
		if len(f.mail.sent) != 0 {
			t.Error("Forgot mailed an unverified address")
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		seed, _ := f.enrolTOTP(t, f.current(t))
		*f.clock = f.clock.Add(30 * time.Second)
		out := f.forgot(t, "alice", requester)
		held, _, err := f.s.EnterCode(ctx, out.Flow, f.lastCode(t), requester, "")
		if err != nil || held.Next != NextHeld {
			t.Fatal(held, err)
		}
		// No password write before the held factor.
		if _, _, err := f.s.SetNewPassword(ctx, held.Flow, "thief horse battery", requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("password before the factor: %v", err)
		}
		if _, err := f.s.Login(ctx, "", "alice", pw, "", requester, ""); err != nil {
			t.Errorf("the password changed: %v", err)
		}
		next, _, err := f.s.SecondFactor(ctx, held.Flow, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "")
		if err != nil || next.Next != NextNewPassword {
			t.Fatal(next, err)
		}
		o, _, err := f.s.SetNewPassword(ctx, next.Flow, "reset horse battery", requester, "")
		cookie := o.Cookie
		if err != nil {
			t.Fatal(err)
		}
		if s := f.cur(t, cookie).Session; s.AMR != "pwd otp mfa" || s.Factors != "password totp" {
			t.Errorf("session %q %v", s.AMR, s.Factors)
		}
	})
}

// TestConfirmCode: an unverified address after the password gets a confirm code; a correct one
// verifies it and signs in with the methods of the sign-in; a sign-in flow never accepts it.
func TestConfirmCode(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		at := f.s.ts()
		out, err := f.s.Login(ctx, "", "alice", pw, "/profile/", requester, "")
		if err != nil || out.Next != NextCode || out.Cookie != "" {
			t.Fatal(out, err)
		}
		if p, _ := f.s.CodePage(ctx, out.Flow); p.Purpose != PurposeConfirm {
			t.Errorf("purpose %q", p.Purpose)
		}
		code := f.lastCode(t)
		// The same flow, asking for a sign-in code: the confirm code is not one.
		var st flowState
		if err := testKeys.Open(flowPurpose, out.Flow, &st); err != nil {
			t.Fatal(err)
		}
		st.P = PurposeSignIn
		forged, _ := f.s.sealFlow(st)
		if _, _, err := f.s.EnterCode(ctx, forged, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("confirm code as a sign-in code: %v", err)
		}
		*f.clock = f.clock.Add(5 * time.Minute)
		done, ret, err := f.s.EnterCode(ctx, out.Flow, code, requester, "")
		if err != nil || done.Cookie == "" || ret != "/profile/" {
			t.Fatal(done, err)
		}
		s := f.cur(t, done.Cookie).Session
		if s.AMR != "pwd" || !s.AuthTime.Equal(at) || !f.verified(t, f.alice.ID) {
			t.Errorf("session %q %v", s.AMR, s.AuthTime)
		}
		var evs []directory.AuditEvent
		f.gdb.Where("action = ? AND target_id = ?", "signin.code.send", f.alice.ID).Find(&evs)
		if len(evs) != 1 || evs[0].Detail != `{"purpose":"confirm"}` {
			t.Errorf("send events %+v", evs)
		}
	})
}

// TestCodeEnds: five wrong entries, expiry, a changed credential stamp, an email change and an
// expired flow each end a code.
func TestCodeEnds(t *testing.T) {
	start := func(t *testing.T, f *fixture) (Outcome, string) {
		f.carl(t)
		out, err := f.s.StartSignIn(ctx, "carl", "", requester)
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		return out, f.lastCode(t)
	}
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		for i := range codeWrongMax {
			cl := Requester{Addr: netip.AddrFrom4([4]byte{198, 51, 100, byte(60 + i)})}
			if _, _, err := f.s.EnterCode(ctx, out.Flow, wrongCode(code), cl, ""); !errors.Is(err, ErrWrongCode) {
				t.Fatalf("%d: %v", i, err)
			}
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, addrN(70), ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("after five wrong: %v", err)
		}
		if f.count(t, &mailCode{}) != 0 {
			t.Error("the code survived five wrong entries")
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		*f.clock = f.clock.Add(CodeTTL + time.Second)
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("expired: %v", err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		email := "carl@acmealias.org"
		carl, _ := f.dir.UserByLogin(ctx, "carl")
		if _, err := f.dir.UpdateUser(ctx, directory.System, carl.ID, directory.UserPatch{Email: &email}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrWrongCode) && !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("email changed: %v", err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		carl, _ := f.dir.UserByLogin(ctx, "carl")
		h, _ := f.s.hasher.Hash(ctx, "set elsewhere horse")
		if err := f.gdb.Model(&credential{}).Where("id = ?", carl.ID).Update("password_hash", h).Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("stamp changed: %v", err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		// The sealed flow's own expiry runs on the keyring's clock (kek's tests); the fixture's
		// clock moves only the code, which ends before the flow does. Either way it is refused.
		*f.clock = f.clock.Add(FlowTTL + time.Second)
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrPendingInvalid) && !errors.Is(err, ErrWrongCode) {
			t.Errorf("flow expired: %v", err)
		}
	})
}

// TestCodeGuessesInParallel: entries are counted before they are compared, so parallel wrong
// entries end the code after codeWrongMax compares in all (review M1): a code whose count is
// already used up by entries in flight refuses even the right code, and a burst of parallel wrong
// entries leaves no code behind.
func TestCodeGuessesInParallel(t *testing.T) {
	start := func(t *testing.T, f *fixture) (Outcome, string) {
		f.carl(t)
		out, err := f.s.StartSignIn(ctx, "carl", "", requester)
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		return out, f.lastCode(t)
	}
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		if err := f.gdb.Model(&mailCode{}).Where("1 = 1").Update("wrong", codeWrongMax).Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("right code after the count ran out: %v", err)
		}
		if f.count(t, &mailCode{}) != 0 {
			t.Error("the code survived its count")
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		out, code := start(t, f)
		var wg sync.WaitGroup
		for i := range 3 * codeWrongMax {
			wg.Go(func() {
				if _, _, err := f.s.EnterCode(ctx, out.Flow, wrongCode(code), addrN(100+i), ""); !errors.Is(err, ErrWrongCode) {
					t.Errorf("%d: %v", i, err)
				}
			})
		}
		wg.Wait()
		if f.count(t, &mailCode{}) != 0 {
			t.Error("the code survived the burst")
		}
	})
}

// TestResendRate: resends beyond NameRate a minute from one address start no work; the answer
// stays the same.
func TestResendRate(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		out, err := f.s.StartSignIn(ctx, "carl", "", requester)
		if err != nil || out.Next != NextCode {
			t.Fatal(out, err)
		}
		for range NameRate + 10 {
			if err := f.s.ResendCode(ctx, out.Flow, requester); err != nil {
				t.Fatal(err)
			}
		}
		// Each admitted resend reached the send caps (one a minute: all refused there).
		if n := strings.Count(f.log.String(), "mail code not sent: send limit"); n != NameRate {
			t.Errorf("%d resends reached the send caps", n)
		}
	})
}

// TestSendCaps: one sign-in code a minute per user and address, whoever asks; confirm codes are
// counted apart.
func TestSendCaps(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.carl(t)
		out, err := f.s.StartSignIn(ctx, "carl", "", requester)
		if err != nil || len(f.mail.sent) != 1 {
			t.Fatal(err, len(f.mail.sent))
		}
		if err := f.s.ResendCode(ctx, out.Flow, requester); err != nil || len(f.mail.sent) != 1 {
			t.Errorf("resend within the minute: %v, %d mails", err, len(f.mail.sent))
		}
		if err := f.s.ResendCode(ctx, out.Flow, addrN(80)); err != nil || len(f.mail.sent) != 2 {
			t.Errorf("another address: %v, %d mails", err, len(f.mail.sent))
		}
		*f.clock = f.clock.Add(time.Minute)
		for range 10 {
			*f.clock = f.clock.Add(time.Minute)
			_ = f.s.ResendCode(ctx, out.Flow, requester)
		}
		if n := len(f.mail.sent); n != 2+4 { // 5 a day per user and address
			t.Errorf("%d mails", n)
		}
	})
}

// TestPasskeyAloneConfirm: a passkey alone of an unverified address continues at a confirm code,
// void once passkeys may no longer sign in on their own.
func TestPasskeyAloneConfirm(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.passkeySignIn(t, true)
		k, _, err := f.registerKind(t, f.current(t), true, true)
		if err != nil {
			t.Fatal(err)
		}
		f.unverify(t)
		po, err := f.s.LoginPasskeyOptions(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.s.PasskeyLogin(ctx, "", po.State, k.Assert(po.JSON, true), "/profile/security", requester, "")
		if err != nil || out.Next != NextCode {
			t.Fatalf("passkey: %+v %v", out, err)
		}
		code := f.lastCode(t)
		f.passkeySignIn(t, false)
		if _, _, err := f.s.EnterCode(ctx, out.Flow, code, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("switched off: %v", err)
		}
	})
}
