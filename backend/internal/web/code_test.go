package web

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// setVerified writes a user's verified flag directly.
func (f *mfaFixture) setVerified(t *testing.T, name string, v bool) {
	t.Helper()
	if err := f.gdb.Table("directory_objects").Where("id = ?", f.users[name].ID).Update("email_verified", v).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *mfaFixture) isVerified(t *testing.T, name string) bool {
	t.Helper()
	u, err := directory.LoadUser(f.gdb, f.users[name].ID)
	if err != nil {
		t.Fatal(err)
	}
	return u.EmailVerified
}

// lastCode is the code of the last mail, a code mail.
func (s *site) lastCode(t *testing.T) string {
	t.Helper()
	if len(s.mail.sent) == 0 {
		t.Fatal("no mail sent")
	}
	m := s.mail.sent[len(s.mail.sent)-1]
	if m.Template != mail.Code || len(field(m, "Code")) != 9 {
		t.Fatalf("last mail: %s", m.Template)
	}
	return field(m, "Code")
}

// toCodeStep checks that resp continues the flow at "Check your email" and returns the flow cookie.
func toCodeStep(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	c := cookieOf(resp, signInCookie)
	if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/code" || c == nil || sessionCookie(resp) != "" {
		t.Fatalf("not sent to /login/code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if c.MaxAge != 900 || !c.HttpOnly || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("flow cookie: %+v", c)
	}
	return c
}

// TestCodePages: page 2's exception, the code page, the new password and Forgot, through the pages.
func TestCodePages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		ctx := context.Background()
		// carl: created by an administrator, no password.
		if _, err := f.dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		ret := "/profile/security"
		flow := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"carl"}, "return": {ret}}, nil))
		code := f.lastCode(t)
		resp := f.send(t, "GET", "/login/code", nil, []*http.Cookie{flow})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, "<h1>Check your email</h1>") || strings.Contains(b, "carl@example.org") ||
			resp.Header.Get("Content-Security-Policy") != cspScripts || !strings.Contains(b, `<script src="/static/code.js" defer></script>`) {
			t.Errorf("code page: %d\n%s", resp.StatusCode, b)
		}
		if resp := f.send(t, "GET", "/login/code", nil, nil); resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
			t.Errorf("no flow: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {""}}, []*http.Cookie{flow})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgCodeEmpty) {
			t.Errorf("empty code: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {code}}, []*http.Cookie{flow}, "Sec-Fetch-Site", "cross-site")
		if resp.StatusCode != 403 {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {code}}, []*http.Cookie{flow})
		next := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/password-new" || next == nil {
			t.Fatalf("code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp = f.send(t, "GET", "/login/password-new", nil, []*http.Cookie{next})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, `aria-describedby="new-hint" required autofocus></label>
  <p class="field-hint" id="new-hint">At least 8 characters. Not your name or email.</p>`) ||
			!strings.Contains(b, `aria-label="Not carl?"`) || strings.Contains(b, "Your username is") ||
			!strings.Contains(b, `value="carl" autocomplete="username"`) || !strings.Contains(b, `autocomplete="new-password"`) {
			t.Errorf("new password page: %d\n%s", resp.StatusCode, b)
		}
		resp = f.send(t, "POST", "/login/password-new", url.Values{"new": {"carl horse battery"}, "repeat": {"other"}}, []*http.Cookie{next})
		if b := body(resp); resp.StatusCode != 400 || !strings.Contains(b, html.EscapeString(msgMismatch)) ||
			!strings.Contains(b, `name="repeat" autocomplete="new-password" minlength="8" maxlength="1024" aria-invalid="true" aria-describedby="error"`) {
			t.Errorf("mismatch: %d", resp.StatusCode)
		}
		pw := "carl horse battery"
		resp = f.send(t, "POST", "/login/password-new", url.Values{"new": {pw}, "repeat": {pw}}, []*http.Cookie{next})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != ret || c == "" {
			t.Fatalf("new password: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if cl := cookieOf(resp, signInCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("flow cookie not cleared")
		}
		if s := f.session(t, c).Session; s.AMR != "pwd" || s.Factors != "password" {
			t.Errorf("session %q %v", s.AMR, s.Factors)
		}

		// Forgot: the same page for every name; a code only for a verified address.
		forgot := func(name string) (*http.Response, int) {
			first := cookieOf(f.send(t, "POST", "/login", url.Values{"login": {name}}, nil), signInCookie)
			n := len(f.mail.sent)
			resp := f.send(t, "POST", "/login/forgot", url.Values{"return": {"/profile/"}}, []*http.Cookie{first})
			return resp, len(f.mail.sent) - n
		}
		resp, sent := forgot("nobody")
		unknown := toCodeStep(t, resp)
		if sent != 0 {
			t.Error("mail for an unknown name")
		}
		resp, sent = forgot("alice")
		known := toCodeStep(t, resp)
		if sent != 1 || len(known.Value) != len(unknown.Value) {
			t.Errorf("alice: %d mails, flow cookies of %d and %d bytes", sent, len(known.Value), len(unknown.Value))
		}
		pu := body(f.send(t, "GET", "/login/code", nil, []*http.Cookie{unknown}))
		pk := body(f.send(t, "GET", "/login/code", nil, []*http.Cookie{known}))
		if pu != asNobody(pk) {
			t.Error("the code pages differ beyond the name")
		}
		f.setVerified(t, "bob", false)
		if _, sent := forgot("bob"); sent != 0 {
			t.Error("Forgot mailed an unverified address")
		}
		if resp := f.send(t, "POST", "/login/forgot", url.Values{}, nil); resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
			t.Errorf("Forgot without a flow: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
	})
}

// TestConfirmPage: an unverified address after the password: the code verifies it and signs in.
func TestConfirmPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		f.setVerified(t, "bob", false)
		flow := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/profile/"}}, nil))
		code := f.lastCode(t)
		resp := f.send(t, "POST", "/login/code", url.Values{"resend": {"1"}}, []*http.Cookie{flow})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, msgCodeResent) || len(f.mail.sent) != 1 {
			t.Errorf("resend within the minute: %d, %d mails", resp.StatusCode, len(f.mail.sent))
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {code}}, []*http.Cookie{flow})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || c == "" || !f.isVerified(t, "bob") {
			t.Fatalf("code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if s := f.session(t, c).Session; s.AMR != "pwd" {
			t.Errorf("amr %q", s.AMR)
		}
	})
}
