package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// TestEnrolPages: under the built-in second factors, bob, who has only a password, signs in
// for an application: a confirm code, the chooser, the authenticator page (QR code as a data: image)
// and the recovery codes, with the session. An enrolment link's GET sets nothing.
func TestEnrolPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		alice := f.login(t, "alice")

		resp := f.do(t, "GET", "/login?enrol=totp&return=/profile/security", alice, nil)
		page := body(resp)
		if resp.StatusCode != 200 || cookieOf(resp, signInCookie) != nil || !strings.Contains(page, `name="enrol" value="totp"`) ||
			!strings.Contains(page, `alice · <a href="/profile/security">Cancel</a>`) || strings.Contains(page, `name="login" value="alice" autocomplete`) {
			t.Errorf("enrolment link: %d %s", resp.StatusCode, page)
		}

		p := toCodeStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/oauth2/authorize?client_id=crm"}}))
		code := f.mail.sent[len(f.mail.sent)-1]
		if code.Template != mail.Code {
			t.Fatalf("last mail %s", code.Template)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {code.Data["Code"]}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol" {
			t.Fatalf("confirm: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		p = cookieOf(resp, signInCookie)
		page = body(f.send(t, "GET", "/login/enrol", nil, []*http.Cookie{p}))
		if !strings.Contains(page, "This server requires a second factor.") || !strings.Contains(page, `name="choice" value="totp"`) ||
			!strings.Contains(page, `name="choice" value="passkey"`) || strings.Contains(page, "Not now") || strings.Contains(page, "Email me a code") {
			t.Errorf("chooser: %s", page)
		}
		// The choice: straight to the authenticator page (the confirm code came first).
		resp = f.send(t, "POST", "/login/enrol", url.Values{"choice": {"totp"}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol/totp" {
			t.Fatalf("choice: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		p = cookieOf(resp, signInCookie)
		resp = f.send(t, "GET", "/login/enrol/totp", nil, []*http.Cookie{p})
		page = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "img-src 'self' data:") ||
			!strings.Contains(page, `src="data:image/png;base64,`) {
			t.Fatalf("authenticator page: %d %s", resp.StatusCode, page)
		}
		secret := regexp.MustCompile(`<code>([A-Z2-7]+)</code>`).FindStringSubmatch(page)
		state := regexp.MustCompile(`name="state" value="([^"]+)"`).FindStringSubmatch(page)
		if secret == nil || state == nil {
			t.Fatalf("no key or state: %s", page)
		}
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {state[1]}, "code": {"000000"}}, []*http.Cookie{p})
		if resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("wrong code: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {state[1]}, "code": {totpCode(t, secret[1], 0)}}, []*http.Cookie{p})
		page = body(resp)
		c := sessionCookie(resp)
		if resp.StatusCode != 200 || c == "" || !strings.Contains(page, "Save your recovery codes") || !strings.Contains(page, `href="/oauth2/authorize?client_id=crm"`) {
			t.Fatalf("recovery codes: %d %s", resp.StatusCode, page)
		}
		if s := f.session(t, c).Session; s.Factors != "password totp" || s.ProvedAt == nil {
			t.Errorf("session %v %v", s.Factors, s.ProvedAt)
		}
		if cl := cookieOf(resp, signInCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("flow cookie not cleared")
		}
	})
}

// TestEnrolMailChoice: with Code by mail on, bob, who holds no factor, sees "Email me a code
// instead" on the chooser right after his password; the second-factor code signs him in.
func TestEnrolMailChoice(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		setSecondFactors(t, f.dir, "totp", "mail")
		resp := f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/oauth2/authorize?client_id=crm"}})
		p := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol" || p == nil {
			t.Fatalf("password: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		page := body(f.send(t, "GET", "/login/enrol", nil, []*http.Cookie{p}))
		if !strings.Contains(page, `name="choice" value="mail"`) || !strings.Contains(page, "Email me a code instead") ||
			strings.Contains(page, `value="passkey"`) {
			t.Errorf("chooser: %s", page)
		}
		resp = f.send(t, "POST", "/login/enrol", url.Values{"choice": {"mail"}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/code" {
			t.Fatalf("mail choice: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		p = cookieOf(resp, signInCookie)
		code := f.mail.sent[len(f.mail.sent)-1]
		if code.Template != mail.Code {
			t.Fatalf("last mail %s", code.Template)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {code.Data["Code"]}}, []*http.Cookie{p})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || c == "" {
			t.Fatalf("code: %d", resp.StatusCode)
		}
		if s := f.session(t, c).Session; s.AMR != "pwd mail" || s.Factors != "password mail" {
			t.Errorf("session %q %q", s.AMR, s.Factors)
		}
	})
}

// TestLongReturn: a return target whose flow cookie would outgrow what a browser keeps is refused
// once the flow would carry it (review L9), with no flow cookie.
func TestLongReturn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		long := "/oauth2/authorize?client_id=crm" + strings.Repeat("&", 600) // 3.6 KB in the flow's JSON
		resp := f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {long}})
		if resp.StatusCode != 400 || cookieOf(resp, signInCookie) != nil || !strings.Contains(body(resp), "too long") {
			t.Errorf("long return: %d", resp.StatusCode)
		}
		ok := "/oauth2/authorize?client_id=crm" + strings.Repeat("&", 100)
		if resp := f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ok}}); resp.StatusCode != 303 || cookieOf(resp, signInCookie) == nil {
			t.Errorf("shorter return: %d", resp.StatusCode)
		}
	})
}
