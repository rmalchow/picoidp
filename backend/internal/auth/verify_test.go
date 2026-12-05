package auth

import (
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

const pw = "correct horse battery"

// unverify clears alice's verified flag, as an upgrade or an administrator's change would.
func (f *fixture) unverify(t *testing.T) {
	t.Helper()
	if err := f.gdb.Model(&directory.User{}).Where("id = ?", f.alice.ID).Update("email_verified", false).Error; err != nil {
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

// verifyMail returns the code and link token of the last mail, which must be a verification mail.
func (f *fixture) verifyMail(t *testing.T) (code, token string) {
	t.Helper()
	if len(f.mail.sent) == 0 {
		t.Fatal("no mail sent")
	}
	m := f.mail.sent[len(f.mail.sent)-1]
	if m.Template != mail.VerifyEmail {
		t.Fatalf("last mail is %s", m.Template)
	}
	u, err := url.Parse(m.Data["Link"])
	if err != nil || u.Path != "/login/email/verify" {
		t.Fatalf("link %q", m.Data["Link"])
	}
	return m.Data["Code"], u.Query().Get("token")
}

// pendingVerify signs alice in with her password and returns the pending verification.
func (f *fixture) pendingVerify(t *testing.T, cl Requester) string {
	t.Helper()
	o, err := f.s.Login(ctx, "alice", pw, "/oauth2/authorize?client_id=crm", cl, "", nil)
	if err != nil || o.Verify == "" || o.Cookie != "" || o.Pending != "" {
		t.Fatalf("login: %+v %v", o, err)
	}
	return o.Verify
}

func (f *fixture) verifiedEvents(t *testing.T) []string {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Where("action = ? AND target_id = ?", "user.email.verified", f.alice.ID).Order("occurred_at").Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		out = append(out, e.Detail)
	}
	return out
}

func TestVerifyByCode(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		start := *f.clock
		v := f.pendingVerify(t, requester)
		if n := f.count(t, &Session{}); n != 0 {
			t.Errorf("%d sessions before verification", n)
		}
		code, token := f.verifyMail(t)
		m := f.mail.sent[len(f.mail.sent)-1]
		if m.To != "Alice@Example.org" || !regexp.MustCompile(`^\d{6}$`).MatchString(code) || m.Data["Name"] != "Alice" {
			t.Errorf("mail: %+v", m)
		}
		p, err := f.s.PendingVerification(ctx, v)
		if err != nil || p.Email != "A***@Example.org" || p.Return != "/oauth2/authorize?client_id=crm" {
			t.Errorf("pending: %+v %v", p, err)
		}

		// Stored only hashed; never logged.
		var row emailVerification
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.CodeHash == code || strings.Contains(row.CodeHash, code) || row.TokenHash == token ||
			row.TokenHash != tokenHash(token) || row.Email != "Alice@Example.org" {
			t.Errorf("row: %+v", row)
		}
		if strings.Contains(f.log.String(), token) || strings.Contains(f.log.String(), "/login/email/verify") ||
			!strings.Contains(f.log.String(), "template=verify-email") {
			t.Errorf("log: %s", f.log.String())
		}

		// Wrong and empty codes.
		if _, _, err := f.s.VerifyCode(ctx, v, "1234567", requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("wrong code: %v", err)
		}
		for range 7 {
			if _, _, err := f.s.VerifyCode(ctx, v, "  ", requester, ""); !errors.Is(err, ErrWrongCode) {
				t.Errorf("empty code: %v", err)
			}
		}
		if c := f.s.throttle.accounts["mfa:email:"+f.alice.ID.String()]; c == nil || c.n != 1 {
			t.Errorf("email-code count: %+v", c)
		}
		if f.verified(t, f.alice.ID) {
			t.Error("verified by a wrong code")
		}

		// The right code 25 minutes on: a session with the sign-in's time and methods.
		*f.clock = start.Add(25 * time.Minute)
		cookie, ret, err := f.s.VerifyCode(ctx, v, " "+code+" ", requester, "")
		if err != nil || ret != "/oauth2/authorize?client_id=crm" {
			t.Fatalf("code: %q %v", ret, err)
		}
		s := f.cur(t, cookie).Session
		if s.AMR != "pwd" || !s.AuthTime.Equal(utc(start)) {
			t.Errorf("session amr %q auth time %v, want %v", s.AMR, s.AuthTime, utc(start))
		}
		if !f.verified(t, f.alice.ID) || f.count(t, &emailVerification{}) != 0 {
			t.Error("not verified, or the pair kept")
		}
		if ev := f.verifiedEvents(t); len(ev) != 1 || ev[0] != `{"username":"alice","via":"code"}` {
			t.Errorf("events: %v", ev)
		}
		if _, ok := f.s.throttle.accounts["mfa:email:"+f.alice.ID.String()]; ok {
			t.Error("email-code count kept after success")
		}
		// The link is used up with the code.
		if f.s.ValidVerifyToken(ctx, token) {
			t.Error("link valid after the code")
		}
		// Verified now: the next sign-in has a session at once.
		f.login(t, pw)
	})
}

func TestVerifyExpiredAndVoided(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		start := *f.clock
		v := f.pendingVerify(t, requester)
		code, _ := f.verifyMail(t)
		*f.clock = start.Add(31 * time.Minute)
		if _, _, err := f.s.VerifyCode(ctx, v, code, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("expired pending: %v", err)
		}
		if _, err := f.s.PendingVerification(ctx, v); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("expired page: %v", err)
		}

		// A new sign-in after the old pair expired: a new pair, the old code refused.
		v = f.pendingVerify(t, requester)
		code2, _ := f.verifyMail(t)
		if len(f.mail.sent) != 2 {
			t.Fatalf("%d mails", len(f.mail.sent))
		}
		if code2 != code {
			if _, _, err := f.s.VerifyCode(ctx, v, code, requester, ""); !errors.Is(err, ErrWrongCode) {
				t.Errorf("old code: %v", err)
			}
		}

		// A password reset meanwhile voids the pending verification.
		f.setPassword(t, f.s.hasher, "another horse battery")
		if _, _, err := f.s.VerifyCode(ctx, v, code2, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("after reset: %v", err)
		}
		if f.verified(t, f.alice.ID) {
			t.Error("verified through a void pending verification")
		}

		// Altered and missing.
		for _, bad := range []string{"", v + "x", "nonsense"} {
			if _, _, err := f.s.VerifyCode(ctx, bad, code2, requester, ""); !errors.Is(err, ErrPendingInvalid) {
				t.Errorf("%q: %v", bad, err)
			}
		}
	})
}

func TestVerifyResend(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		start := *f.clock
		v := f.pendingVerify(t, requester)
		code1, token1 := f.verifyMail(t)

		// 20 seconds on: no mail, the first pair stays valid.
		*f.clock = start.Add(20 * time.Second)
		if err := f.s.ResendVerification(ctx, v); err != nil {
			t.Fatal(err)
		}
		if len(f.mail.sent) != 1 || !f.s.ValidVerifyToken(ctx, token1) {
			t.Errorf("resend within a minute: %d mails", len(f.mail.sent))
		}
		// A sign-in also counts.
		f.pendingVerify(t, requester)
		if len(f.mail.sent) != 1 {
			t.Errorf("sign-in within a minute: %d mails", len(f.mail.sent))
		}

		// Two minutes on: a new pair replaces the old.
		*f.clock = start.Add(2 * time.Minute)
		if err := f.s.ResendVerification(ctx, v); err != nil {
			t.Fatal(err)
		}
		code2, token2 := f.verifyMail(t)
		if len(f.mail.sent) != 2 || f.s.ValidVerifyToken(ctx, token1) || !f.s.ValidVerifyToken(ctx, token2) {
			t.Errorf("replaced: %d mails", len(f.mail.sent))
		}
		if code1 != code2 {
			if _, _, err := f.s.VerifyCode(ctx, v, code1, requester, ""); !errors.Is(err, ErrWrongCode) {
				t.Errorf("old code: %v", err)
			}
		}
		if _, _, err := f.s.VerifyCode(ctx, v, code2, requester, ""); err != nil {
			t.Errorf("new code: %v", err)
		}
	})
}

func TestVerifyEmailChanged(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		v := f.pendingVerify(t, requester)
		code, token := f.verifyMail(t)
		other := "alice@example.net"
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Email: &other}); err != nil {
			t.Fatal(err)
		}
		if f.s.ValidVerifyToken(ctx, token) {
			t.Error("link valid after the email change")
		}
		if _, _, err := f.s.VerifyCode(ctx, v, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("code after the email change: %v", err)
		}
		if _, err := f.s.VerifyLink(ctx, token, "", requester, ""); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("link after the email change: %v", err)
		}
		if f.verified(t, f.alice.ID) {
			t.Error("verified")
		}
	})
}

// TestVerifyFormerAddress provokes the race of design.md Decision 16 by writing the rows
// directly: a pair or a reset token mailed to an address the user no longer has.
func TestVerifyFormerAddress(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		v := f.pendingVerify(t, requester)
		code, token := f.verifyMail(t)
		// The row says it went to the old address; alice has another now (without the hook).
		if err := f.gdb.Model(&emailVerification{}).Where("user_id = ?", f.alice.ID).Update("email", "old@example.org").Error; err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.s.VerifyCode(ctx, v, code, requester, ""); !errors.Is(err, ErrWrongCode) {
			t.Errorf("code: %v", err)
		}
		if _, err := f.s.VerifyLink(ctx, token, v, requester, ""); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("link: %v", err)
		}
		// markVerified itself refuses an address that is not the user's.
		if err := f.s.markVerified(f.gdb, f.alice.ID, "old@example.org", "link"); err != nil || f.verified(t, f.alice.ID) {
			t.Errorf("markVerified with a former address: %v", err)
		}

		// A reset link mailed to a former address, and one from before the upgrade ('').
		for _, email := range []string{"old@example.org", ""} {
			tok, th := newToken()
			now := f.s.ts()
			if err := f.gdb.Where("user_id = ?", f.alice.ID).Delete(&passwordReset{}).Error; err != nil {
				t.Fatal(err)
			}
			if err := f.gdb.Create(&passwordReset{ID: uuid.Must(uuid.NewV7()), UserID: f.alice.ID, Email: email, TokenHash: th,
				CreatedAt: now, ExpiresAt: now.Add(resetValidity)}).Error; err != nil {
				t.Fatal(err)
			}
			if f.s.ValidResetToken(ctx, tok) {
				t.Errorf("%q: reset link valid", email)
			}
			if err := f.s.ResetPassword(ctx, tok, "brand new horse battery"); !errors.Is(err, ErrInvalidToken) {
				t.Errorf("%q: reset: %v", email, err)
			}
		}
		if f.verified(t, f.alice.ID) || len(f.verifiedEvents(t)) != 0 {
			t.Error("verified through a former address")
		}
	})
}

func TestVerifyByLink(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		v := f.pendingVerify(t, requester)
		_, token := f.verifyMail(t)
		if !f.s.ValidVerifyToken(ctx, token) || f.verified(t, f.alice.ID) {
			t.Fatal("token invalid, or checking it verified")
		}
		// Same browser: completes.
		res, err := f.s.VerifyLink(ctx, token, v, requester, "")
		if err != nil || res.Cookie == "" || res.Return != "/oauth2/authorize?client_id=crm" {
			t.Fatalf("link: %+v %v", res, err)
		}
		if f.cur(t, res.Cookie).Session.AMR != "pwd" || !f.verified(t, f.alice.ID) {
			t.Error("session or flag")
		}
		if ev := f.verifiedEvents(t); len(ev) != 1 || ev[0] != `{"username":"alice","via":"link"}` {
			t.Errorf("events: %v", ev)
		}
		// Used up.
		if _, err := f.s.VerifyLink(ctx, token, v, requester, ""); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("second use: %v", err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		// Another device: verified, no session; a pending verification left on the laptop
		// completes without a code.
		f.unverify(t)
		v := f.pendingVerify(t, requester)
		_, token := f.verifyMail(t)
		res, err := f.s.VerifyLink(ctx, token, "", Requester{}, "")
		if err != nil || res.Cookie != "" || res.Return != "" || !f.verified(t, f.alice.ID) {
			t.Fatalf("other device: %+v %v", res, err)
		}
		cookie, ret, err := f.s.VerifyCode(ctx, v, "", requester, "")
		if err != nil || cookie == "" || ret != "/oauth2/authorize?client_id=crm" {
			t.Errorf("continue: %q %v", ret, err)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		// A pending verification of another user is not completed; one of the same user that
		// cannot complete gives its return target.
		f.unverify(t)
		carl, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		v := f.pendingVerify(t, requester)
		f.s.issueVerification(carl)
		_, carlToken := f.verifyMail(t)
		res, err := f.s.VerifyLink(ctx, carlToken, v, requester, "")
		if err != nil || res.Cookie != "" || res.Return != "" || !f.verified(t, carl.ID) || f.verified(t, f.alice.ID) {
			t.Errorf("other user's link: %+v %v", res, err)
		}
		_, token := func() (string, string) {
			f.mail.sent = f.mail.sent[:1]
			return f.verifyMail(t)
		}()
		f.setPassword(t, f.s.hasher, "another horse battery")
		res, err = f.s.VerifyLink(ctx, token, v, requester, "")
		if err != nil || res.Cookie != "" || res.Return != "/oauth2/authorize?client_id=crm" || !f.verified(t, f.alice.ID) {
			t.Errorf("void pending: %+v %v", res, err)
		}
	})
}

func TestVerifyAfterFactors(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		seed, _ := f.enrolTOTP(t, f.current(t))
		f.unverify(t)
		o, err := f.s.Login(ctx, "alice", pw, "/profile/", requester, "", nil)
		if err != nil || o.Pending == "" {
			t.Fatal(o, err)
		}
		*f.clock = f.clock.Add(time.Minute)
		at := f.s.ts()
		out, ret, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, 0)}, requester, "", f.defaultOf)
		if err != nil || out.Cookie != "" || out.Verify == "" || ret != "/profile/" {
			t.Fatalf("second factor: %+v %v", out, err)
		}
		code, _ := f.verifyMail(t)
		*f.clock = f.clock.Add(10 * time.Minute)
		cookie, _, err := f.s.VerifyCode(ctx, out.Verify, code, requester, "")
		if err != nil {
			t.Fatal(err)
		}
		s := f.cur(t, cookie).Session
		if s.AMR != "pwd otp mfa" || s.ACR() != "mfa" || !s.AuthTime.Equal(at) {
			t.Errorf("session: %q %v", s.AMR, s.AuthTime)
		}
	})
	each(t, func(t *testing.T, f *fixture) {
		// carl's case (passkey-matrix design.md Decision 7): the kind travels with the pending
		// verification.
		k, _, err := f.registerKind(t, f.current(t), true, true)
		if err != nil {
			t.Fatal(err)
		}
		f.unverify(t)
		po, err := f.s.LoginPasskeyOptions(Demand{Policy: f.defaultPolicy(t)})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.s.PasskeyLogin(ctx, po.State, k.Assert(po.JSON, true), "/profile/security", requester, "", f.defaultDemand)
		if err != nil || out.Cookie != "" || out.Verify == "" {
			t.Fatalf("passkey: %+v %v", out, err)
		}
		p, err := f.s.PendingVerification(ctx, out.Verify)
		if err != nil || p.Return != "/profile/security" {
			t.Errorf("pending: %+v %v", p, err)
		}
		code, _ := f.verifyMail(t)
		cookie, _, err := f.s.VerifyCode(ctx, out.Verify, code, requester, "")
		if s := f.cur(t, cookie).Session; err != nil || s.AMR != "hwk mfa" || s.Passkeys != "synced-uv" {
			t.Errorf("code after passkey: %+v %v", s, err)
		}
		// A pending verification sealed before passkey-matrix names no kind: it signs in again.
		old, err := f.s.cfg.Keys.Seal(verifyPurpose, verifyState{User: f.alice.ID, AMR: "hwk mfa", At: f.s.ts(), Return: "/"}, VerifyTTL)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.completeVerifyToken(t, old); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("pre-upgrade verification: %v", err)
		}
	})
}

// completeVerifyToken opens and completes a sealed pending verification.
func (s *Service) completeVerifyToken(t *testing.T, token string) (string, error) {
	t.Helper()
	st, u, err := s.openVerify(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return s.completeVerify(ctx, st, u, requester, "")
}

func TestVerifyThrottle(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		seed, _ := f.enrolTOTP(t, f.current(t))
		f.unverify(t)
		*f.clock = f.clock.Add(30 * time.Second) // past the step the enrolment used
		a := Requester{Addr: netip.MustParseAddr("198.51.100.20")}
		b := Requester{Addr: netip.MustParseAddr("198.51.100.21")}
		pendingAt := func(cl Requester, offset int64) string {
			o, err := f.s.Login(ctx, "alice", pw, "", cl, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			out, _, err := f.s.SecondFactor(ctx, o.Pending, Factor{Method: MethodTOTP, Code: f.code(seed, offset)}, cl, "", f.defaultOf)
			if err != nil || out.Verify == "" {
				t.Fatal(out, err)
			}
			return out.Verify
		}
		v := pendingAt(a, 0)
		code, _ := f.verifyMail(t)
		wrong := "999999"
		if code == wrong {
			wrong = "999998"
		}
		for i := range 5 {
			if _, _, err := f.s.VerifyCode(ctx, v, wrong, a, ""); !errors.Is(err, ErrWrongCode) {
				t.Fatalf("guess %d: %v", i, err)
			}
		}
		var th *ThrottledError
		if _, _, err := f.s.VerifyCode(ctx, v, code, a, ""); !errors.As(err, &th) {
			t.Errorf("sixth: %v", err)
		}
		// A fresh sign-in with password and TOTP from another address does not clear the
		// email-code count (the TOTP's success clears only mfa:<id>).
		v2 := pendingAt(b, 1)
		if _, _, err := f.s.VerifyCode(ctx, v2, code, b, ""); !errors.As(err, &th) {
			t.Errorf("after a second factor: %v", err)
		}
		if f.verified(t, f.alice.ID) {
			t.Error("verified while throttled")
		}
	})
}

func TestForgotNeedsVerified(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		if err := f.s.RequestReset(ctx, "alice", requester); err != nil {
			t.Fatal(err)
		}
		if len(f.mail.sent) != 0 || f.count(t, &passwordReset{}) != 0 {
			t.Fatalf("unverified: %d mails", len(f.mail.sent))
		}
		// An administrator's reset is sent all the same, and using it verifies, once.
		if err := f.s.SendReset(ctx, directory.System, f.alice.ID); err != nil || len(f.mail.sent) != 1 {
			t.Fatalf("admin reset: %v", err)
		}
		var r passwordReset
		if err := f.gdb.Where("user_id = ?", f.alice.ID).Take(&r).Error; err != nil || r.Email != "Alice@Example.org" {
			t.Errorf("reset row: %+v %v", r, err)
		}
		if err := f.s.ResetPassword(ctx, f.mail.token(t), "brand new horse battery"); err != nil {
			t.Fatal(err)
		}
		if !f.verified(t, f.alice.ID) {
			t.Error("reset did not verify")
		}
		*f.clock = f.clock.Add(2 * time.Minute)
		if err := f.s.RequestReset(ctx, "alice", requester); err != nil || len(f.mail.sent) != 2 {
			t.Fatalf("verified: %v, %d mails", err, len(f.mail.sent))
		}
		if err := f.s.ResetPassword(ctx, f.mail.token(t), "yet another horse battery"); err != nil {
			t.Fatal(err)
		}
		if ev := f.verifiedEvents(t); len(ev) != 1 || ev[0] != `{"username":"alice","via":"reset"}` {
			t.Errorf("events: %v", ev)
		}
	})
}

func TestVerifyPurge(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		f.pendingVerify(t, requester)
		if n, err := f.s.PurgeExpired(ctx, f.clock.Add(10*time.Minute)); err != nil || f.count(t, &emailVerification{}) != 1 {
			t.Errorf("purged early: %d %v", n, err)
		}
		if _, err := f.s.PurgeExpired(ctx, f.clock.Add(31*time.Minute)); err != nil || f.count(t, &emailVerification{}) != 0 {
			t.Errorf("not purged: %v", err)
		}
	})
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"bob@example.org": "b***@example.org", "b@x.org": "b***@x.org", "élise@example.org": "é***@example.org",
	} {
		if got := MaskEmail(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

// TestVerifyInactiveUser: a user disabled after the sign-in can neither complete the pending
// verification nor use the code or link, and their address stays unverified.
func TestVerifyInactiveUser(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		f.unverify(t)
		v := f.pendingVerify(t, requester)
		code, token := f.verifyMail(t)
		disabled := false
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.alice.ID, directory.UserPatch{Enabled: &disabled}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.PendingVerification(ctx, v); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("page: %v", err)
		}
		if err := f.s.ResendVerification(ctx, v); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("resend: %v", err)
		}
		if _, _, err := f.s.VerifyCode(ctx, v, code, requester, ""); !errors.Is(err, ErrPendingInvalid) {
			t.Errorf("code: %v", err)
		}
		if f.s.ValidVerifyToken(ctx, token) {
			t.Error("link valid for a disabled user")
		}
		if _, err := f.s.VerifyLink(ctx, token, v, requester, ""); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("link: %v", err)
		}
		if f.verified(t, f.alice.ID) || f.count(t, &Session{}) != 0 || len(f.verifiedEvents(t)) != 0 {
			t.Error("verified, or a session, for a disabled user")
		}
	})
}
