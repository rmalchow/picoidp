package web

import (
	"fmt"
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
		setRequired(t, f.dir, true)

		resp := f.do(t, "GET", "/login?enrol=totp&return=/profile/security", alice, nil)
		page := body(resp)
		if resp.StatusCode != 200 || cookieOf(resp, signInCookie) != nil || !strings.Contains(page, `name="enrol" value="totp"`) ||
			!strings.Contains(page, `<a class="chip" href="/profile/security" aria-label="Cancel, alice">`) || strings.Contains(page, "First confirm") || strings.Contains(page, `name="login" value="alice" autocomplete`) {
			t.Errorf("enrolment link: %d %s", resp.StatusCode, page)
		}

		p := toCodeStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/oauth2/authorize?client_id=crm"}}))
		code := f.mail.sent[len(f.mail.sent)-1]
		if code.Template != mail.Code {
			t.Fatalf("last mail %s", code.Template)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {field(code, "Code")}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol" {
			t.Fatalf("confirm: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		p = cookieOf(resp, signInCookie)
		page = body(f.send(t, "GET", "/login/enrol", nil, []*http.Cookie{p}))
		if !strings.Contains(page, "<h1>Set up two-step sign-in</h1>") || strings.Contains(page, `class="lede"`) || !strings.Contains(page, `name="choice" value="totp"`) ||
			!strings.Contains(page, `name="choice" value="passkey"`) || strings.Contains(page, "Skip, sign me in") || strings.Contains(page, "Email me a code") {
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
		secret := regexp.MustCompile(`<code>([A-Z2-7 ]+)</code>`).FindStringSubmatch(page)
		state := regexp.MustCompile(`name="state" value="([^"]+)"`).FindStringSubmatch(page)
		if secret == nil || state == nil {
			t.Fatalf("no key or state: %s", page)
		}
		// A set-up state no longer valid: a new key, saying so.
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {"expired"}, "code": {"000000"}}, []*http.Cookie{p})
		page = body(resp)
		if resp.StatusCode != 400 || !strings.Contains(page, msgEnrolNewQR) || strings.Contains(page, secret[1]) || !strings.Contains(page, `src="data:image/png;base64,`) {
			t.Errorf("expired set-up: %d %s", resp.StatusCode, page)
		}
		// A wrong code: the same key and state again, nothing stored (enrol-in-sign-in-only).
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {state[1]}, "code": {"000000"}}, []*http.Cookie{p})
		page = body(resp)
		if resp.StatusCode != 401 || sessionCookie(resp) != "" || !strings.Contains(page, msgEnrolCode) || !strings.Contains(page, "<code>"+secret[1]+"</code>") ||
			!strings.Contains(page, `name="state" value="`+state[1]+`"`) || resp.Header.Get("Content-Security-Policy") != cspQR ||
			!strings.Contains(cspQR, "img-src 'self' data:") || !strings.Contains(cspQR, "script-src 'self'") ||
			!strings.Contains(page, `<script src="/static/digits.js" defer></script>`) {
			t.Errorf("wrong code: %d %s", resp.StatusCode, page)
		}
		// The error under the heading, the code field marked; signed out: no account menu (one-top-bar).
		if h, e := strings.Index(page, "<h1>"), strings.Index(page, `class="msg msg-error"`); h < 0 || e < h ||
			!strings.Contains(page, `<input class="code" name="code" placeholder="123456" autocomplete="one-time-code" inputmode="numeric" maxlength="7" aria-invalid="true" aria-describedby="error"`) ||
			strings.Contains(page, `class="account"`) {
			t.Errorf("wrong code marks: %s", page)
		}
		var stored int64
		if err := gdb.Table("totp_secrets").Where("user_id = ?", f.users["bob"].ID).Count(&stored).Error; err != nil || stored != 0 {
			t.Errorf("secret stored before a right code: %d %v", stored, err)
		}
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {state[1]}, "code": {totpCode(t, strings.ReplaceAll(secret[1], " ", ""), 0)}}, []*http.Cookie{p})
		page = body(resp)
		c := sessionCookie(resp)
		if resp.StatusCode != 200 || c == "" || !strings.Contains(page, "Save your recovery codes") || !strings.Contains(page, `href="/oauth2/authorize?client_id=crm"`) {
			t.Fatalf("recovery codes: %d %s", resp.StatusCode, page)
		}
		// Drawn for the session the answer starts: the account menu (one-top-bar), its "Sign out"
		// for the page's return target.
		if !strings.Contains(page, `<details class="account" name="top-menu">`) || !strings.Contains(page, `<a href="/logout?return=%2Foauth2%2Fauthorize%3Fclient_id%3Dcrm">`) {
			t.Errorf("recovery page without the account menu: %s", page)
		}
		if s := f.session(t, c).Session; s.Factors != "password totp" || s.ProvedAt == nil {
			t.Errorf("session %v %v", s.Factors, s.ProvedAt)
		}
		if cl := cookieOf(resp, signInCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("flow cookie not cleared")
		}
		if !strings.Contains(page, "Yes, I stored these safely") || !strings.Contains(page, `<script src="/static/recovery.js" defer></script>`) ||
			resp.Header.Get("Content-Security-Policy") != cspScripts {
			t.Errorf("recovery page: %q %s", resp.Header.Get("Content-Security-Policy"), page)
		}
		if js := f.send(t, "GET", "/static/digits.js", nil, nil); js.StatusCode != 200 || !strings.HasPrefix(js.Header.Get("Content-Type"), "text/javascript") {
			t.Errorf("digits.js: %d %q", js.StatusCode, js.Header.Get("Content-Type"))
		}
		if js := f.send(t, "GET", "/static/recovery.js", nil, nil); js.StatusCode != 200 || !strings.HasPrefix(js.Header.Get("Content-Type"), "text/javascript") {
			t.Errorf("recovery.js: %d %q", js.StatusCode, js.Header.Get("Content-Type"))
		}
		// The state is dead once the secret is stored: the flow's credential stamp changed.
		resp = f.send(t, "POST", "/login/enrol/totp", url.Values{"state": {state[1]}, "code": {totpCode(t, strings.ReplaceAll(secret[1], " ", ""), 1)}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login") || sessionCookie(resp) != "" {
			t.Errorf("replayed state: %d %q", resp.StatusCode, resp.Header.Get("Location"))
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
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {field(code, "Code")}}, []*http.Cookie{p})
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
		setRequired(t, f.dir, true)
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

// TestLockedChip: in an enrolment link of a signed-in user, the second-factor and code pages' chip
// is "Cancel" to the return target, as on the password page (sign-in-pages-situation).
func TestLockedChip(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		const want = `<a class="chip" href="/profile/security" aria-label="Cancel, %s">`
		// step follows an enrolment link of the signed-in name up to the page after the password.
		step := func(name, cookie, wish string) (string, *http.Response) {
			sess := &http.Cookie{Name: cookieName, Value: cookie}
			resp := f.send(t, "POST", "/login", url.Values{"login": {name}, "enrol": {wish}, "return": {"/profile/security"}}, []*http.Cookie{sess})
			flow := cookieOf(resp, signInCookie)
			resp = f.send(t, "POST", "/login/password", url.Values{"password": {testPassword}, "return": {"/profile/security"}}, []*http.Cookie{sess, flow})
			next := resp.Header.Get("Location")
			return next, f.send(t, "GET", next, nil, []*http.Cookie{sess, cookieOf(resp, signInCookie)})
		}
		alice := f.login(t, "alice")
		f.enrolTOTP(t, alice)
		if next, resp := step("alice", alice, "password"); next != "/login/mfa" || !strings.Contains(body(resp), fmt.Sprintf(want, "alice")) {
			t.Errorf("mfa: %q", next)
		}
		if next, resp := step("bob", f.login(t, "bob"), "totp"); next != "/login/code" || !strings.Contains(body(resp), fmt.Sprintf(want, "bob")) {
			t.Errorf("code: %q", next)
		}
	})
}
