package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// setVerified writes a user's verified flag directly.
func (f *mfaFixture) setVerified(t *testing.T, name string, v bool) {
	t.Helper()
	if err := f.gdb.Model(&directory.User{}).Where("id = ?", f.users[name].ID).Update("email_verified", v).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *mfaFixture) isVerified(t *testing.T, name string) bool {
	t.Helper()
	var u directory.User
	if err := f.gdb.Where("id = ?", f.users[name].ID).Take(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u.EmailVerified
}

// verifyMail is the code and link path of the last mail, a verification mail.
func (s *site) verifyMail(t *testing.T) (code, link string) {
	t.Helper()
	if len(s.mail.sent) == 0 {
		t.Fatal("no mail sent")
	}
	m := s.mail.sent[len(s.mail.sent)-1]
	u, err := url.Parse(m.Data["Link"])
	if m.Template != mail.VerifyEmail || err != nil {
		t.Fatalf("last mail: %+v", m)
	}
	return m.Data["Code"], u.RequestURI()
}

// toEmailStep checks that resp ends a sign-in at the email verification step and returns the
// pending verification cookie.
func toEmailStep(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	v := cookieOf(resp, verifyCookie)
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/email" || v == nil || sessionCookie(resp) != "" {
		t.Fatalf("not sent to /login/email: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if v.MaxAge != 1800 || !v.HttpOnly || !v.Secure || v.Path != "/" || v.SameSite != http.SameSiteLaxMode {
		t.Errorf("verify cookie: %+v", v)
	}
	return v
}

func TestEmailVerificationPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		crm := f.crm.ID.String()
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		f.setVerified(t, "bob", false)

		// Password only.
		v := toEmailStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {crmAuth}}))
		code, link := f.verifyMail(t)
		if resp := f.do(t, "GET", "/login/email", "", nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" {
			t.Errorf("no pending: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp := f.send(t, "GET", "/login/email", nil, []*http.Cookie{v})
		b := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "<strong>b***@example.org</strong>") || strings.Contains(b, "bob@example.org") ||
			!strings.Contains(b, `name="resend"`) || keyOf(b) != crm || resp.Header.Get("Content-Security-Policy") != csp ||
			strings.Contains(b, "<script") {
			t.Errorf("page: %d %q\n%s", resp.StatusCode, resp.Header.Get("Content-Security-Policy"), b)
		}

		wrong := "999999"
		if code == wrong {
			wrong = "999998"
		}
		resp = f.send(t, "POST", "/login/email", url.Values{"code": {wrong}}, []*http.Cookie{v})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgEmailWrongCode) || sessionCookie(resp) != "" || keyOf(b) != crm {
			t.Errorf("wrong code: %d", resp.StatusCode)
		}
		for range 6 { // not counted: no 429
			resp = f.send(t, "POST", "/login/email", url.Values{"code": {""}}, []*http.Cookie{v})
			if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgEmailNoCode) {
				t.Errorf("empty code: %d", resp.StatusCode)
			}
		}
		resp = f.send(t, "POST", "/login/email", url.Values{"code": {code}}, []*http.Cookie{v}, "Sec-Fetch-Site", "cross-site")
		if resp.StatusCode != 403 || sessionCookie(resp) != "" || f.isVerified(t, "bob") {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/email", url.Values{"resend": {"1"}}, []*http.Cookie{v})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, msgEmailResent) || len(f.mail.sent) != 1 {
			t.Errorf("resend: %d, %d mails", resp.StatusCode, len(f.mail.sent))
		}
		// The link page changes nothing on GET and shows the default theme.
		resp = f.do(t, "GET", link, "", nil)
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, "Confirm this address only if you are signing in right now.") ||
			!strings.Contains(b, `action="/login/email/verify"`) || keyOf(b) != "default" || f.isVerified(t, "bob") {
			t.Errorf("link page: %d\n%s", resp.StatusCode, b)
		}

		resp = f.send(t, "POST", "/login/email", url.Values{"code": {code}}, []*http.Cookie{v})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != crmAuth || c == "" || !f.isVerified(t, "bob") {
			t.Fatalf("code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if cl := cookieOf(resp, verifyCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("verify cookie not cleared")
		}
		if s := f.session(t, c).Session; s.AMR != "pwd" {
			t.Errorf("amr %q", s.AMR)
		}
		// The link was used up with the code.
		if b := body(f.do(t, "GET", link, "", nil)); !strings.Contains(b, msgInvalidLink) {
			t.Errorf("used link: %s", b)
		}
		token, _ := url.ParseQuery(strings.SplitN(link, "?", 2)[1])
		if b := body(f.do(t, "POST", "/login/email/verify", "", url.Values{"token": {token.Get("token")}})); !strings.Contains(b, msgInvalidLink) {
			t.Errorf("used link posted: %s", b)
		}

		// After a second factor, the link in the same browser completes the sign-in.
		secret, _ := f.enrolTOTP(t, f.login(t, "alice"))
		f.setVerified(t, "alice", false)
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {"/profile/security"}})
		p := cookieOf(resp, pendingCookie)
		if p == nil {
			t.Fatal("no pending sign-in")
		}
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{p})
		v = toEmailStep(t, resp)
		if cl := cookieOf(resp, pendingCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("pending sign-in not cleared")
		}
		_, link = f.verifyMail(t)
		token, _ = url.ParseQuery(strings.SplitN(link, "?", 2)[1])
		resp = f.send(t, "POST", "/login/email/verify", url.Values{"token": {token.Get("token")}}, []*http.Cookie{v})
		c = sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/security" || c == "" || !f.isVerified(t, "alice") {
			t.Fatalf("same-browser link: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if s := f.session(t, c).Session; s.AMR != "pwd otp mfa" {
			t.Errorf("amr %q", s.AMR)
		}

		// A passkey alone; the link on another device; Continue without a code on the first.
		k := f.addPasskey(t, f.login(t, "bob"))
		f.setVerified(t, "bob", false)
		po, err := f.a.LoginPasskeyOptions(auth.Demand{Policy: directory.EffectivePolicy(directory.Settings{}, directory.Settings{})})
		if err != nil {
			t.Fatal(err)
		}
		v = toEmailStep(t, f.do(t, "POST", "/login/passkey", "", url.Values{"state": {po.State}, "credential": {string(k.Assert(po.JSON, true))},
			"return": {"/profile/"}}))
		_, link = f.verifyMail(t)
		token, _ = url.ParseQuery(strings.SplitN(link, "?", 2)[1])
		resp = f.do(t, "POST", "/login/email/verify", "", url.Values{"token": {token.Get("token")}})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, msgEmailVerified) || !strings.Contains(b, `href="/login"`) ||
			sessionCookie(resp) != "" || keyOf(b) != "default" || !f.isVerified(t, "bob") {
			t.Errorf("other device: %d\n%s", resp.StatusCode, b)
		}
		resp = f.send(t, "POST", "/login/email", url.Values{"code": {""}}, []*http.Cookie{v})
		if c := sessionCookie(resp); resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || c == "" ||
			f.session(t, c).Session.AMR != "hwk mfa" {
			t.Errorf("continue after the link: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}

		// Unknown link.
		if b := body(f.do(t, "GET", "/login/email/verify?token=nonsense", "", nil)); !strings.Contains(b, msgInvalidLink) {
			t.Errorf("unknown link: %s", b)
		}
	})
}

func TestEmailVerificationThrottle(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		f.setVerified(t, "bob", false)
		v := toEmailStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}}))
		code, _ := f.verifyMail(t)
		wrong := "999999"
		if code == wrong {
			wrong = "999998"
		}
		for range 5 {
			if resp := f.send(t, "POST", "/login/email", url.Values{"code": {wrong}}, []*http.Cookie{v}); resp.StatusCode != 401 {
				t.Fatalf("wrong code: %d", resp.StatusCode)
			}
		}
		resp := f.send(t, "POST", "/login/email", url.Values{"code": {code}}, []*http.Cookie{v})
		if resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" || sessionCookie(resp) != "" || f.isVerified(t, "bob") {
			t.Errorf("sixth: %d", resp.StatusCode)
		}
	})
}

// TestVerificationLinkOtherUser: a pending verification of another user in the browser is not
// completed by a link.
func TestVerificationLinkOtherUser(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		f.setVerified(t, "alice", false)
		f.setVerified(t, "bob", false)
		va := toEmailStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {"/profile/"}}))
		toEmailStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}}))
		_, link := f.verifyMail(t)
		token, _ := url.ParseQuery(strings.SplitN(link, "?", 2)[1])
		resp := f.send(t, "POST", "/login/email/verify", url.Values{"token": {token.Get("token")}}, []*http.Cookie{va})
		if b := body(resp); resp.StatusCode != 200 || sessionCookie(resp) != "" || !strings.Contains(b, msgEmailVerified) ||
			!f.isVerified(t, "bob") || f.isVerified(t, "alice") {
			t.Errorf("other user's pending: %d\n%s", resp.StatusCode, b)
		}
	})
}

// TestVerificationLinkCrossSite: confirming a verification link from another site is refused
// and changes nothing.
func TestVerificationLinkCrossSite(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		f.setVerified(t, "bob", false)
		v := toEmailStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}}))
		_, link := f.verifyMail(t)
		token, _ := url.ParseQuery(strings.SplitN(link, "?", 2)[1])
		resp := f.send(t, "POST", "/login/email/verify", url.Values{"token": {token.Get("token")}}, []*http.Cookie{v}, "Sec-Fetch-Site", "cross-site")
		if resp.StatusCode != 403 || sessionCookie(resp) != "" || f.isVerified(t, "bob") {
			t.Errorf("cross-site link: %d", resp.StatusCode)
		}
		if b := body(f.do(t, "GET", link, "", nil)); !strings.Contains(b, "Confirm this address only if you are signing in right now.") {
			t.Errorf("link used up by a refused post: %s", b)
		}
	})
}
