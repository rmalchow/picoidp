package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// TestStepUpPages is the step-up through the pages: a password session, once the authenticator
// app is switched on, is sent to /login/mfa, completes it with a code, keeps its authentication
// time; its earlier sign-in, made with the password alone, no longer refreshes.
func TestStepUpPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		wikiApp := f.wiki.ID.String()
		// Signed in to My profile and to wiki, with the password alone.
		cookie := f.loginFor(t, "alice", authorizeURL(), f.login(t, "alice"))
		secret, _ := f.enrolTOTP(t, cookie)
		// A code-flow sign-in of wiki made in wiki's session.
		rt, _ := f.signIn(t, cookie)["refresh_token"].(string)
		before := f.sessionFor(t, cookie, wikiApp).Session
		other := f.login(t, "bob") // signed in to My profile only
		setSecondFactors(t, f.dir, "totp")

		// wiki's request, asking for mfa too, needs a second factor.
		crmURL := func(extra ...string) string {
			return authorizeURL(append([]string{"acr_values", "mfa"}, extra...)...)
		}

		// prompt=none: still login_required.
		if u := location(t, f.do(t, "GET", crmURL("prompt", "none"), cookie, nil)); u.Query().Get("error") != "login_required" {
			t.Errorf("prompt=none: %s", u)
		}
		u := location(t, f.do(t, "GET", crmURL("max_age", "3600"), cookie, nil))
		ret := u.Query().Get("return")
		if u.Path != "/login/mfa" || !strings.Contains(ret, "max_age=3600") {
			t.Fatalf("authorize: %s", u)
		}
		page := body(f.do(t, "GET", u.RequestURI(), cookie, nil))
		if !strings.Contains(page, "This application requires two-step sign-in.") || !strings.Contains(page, `value="totp"`) ||
			!strings.Contains(page, `href="/login/mfa?use=recovery&amp;return=`) || strings.Contains(page, `href="/profile/security"`) ||
			!strings.Contains(page, `name="return" value="`) || !strings.Contains(page, ">Sign in again</a>") {
			t.Errorf("page: %s", page)
		}

		// A cross-origin post is refused before anything is checked.
		form := url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}, "return": {ret}}
		if resp := f.do(t, "POST", "/login/mfa", cookie, form, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != http.StatusForbidden {
			t.Errorf("cross-origin: %d", resp.StatusCode)
		}
		// A wrong code: 401, the session unchanged.
		resp := f.do(t, "POST", "/login/mfa", cookie, url.Values{"method": {"totp"}, "code": {"000000"}, "return": {ret}})
		if resp.StatusCode != http.StatusUnauthorized || sessionCookie(resp) != "" || f.session(t, cookie) == nil {
			t.Errorf("wrong code: %d", resp.StatusCode)
		}
		// The code.
		resp = f.do(t, "POST", "/login/mfa", cookie, form)
		next := sessionCookie(resp)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != ret || next == "" {
			t.Fatalf("step-up: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		// The same session, its id and authentication time kept, under a new browser token; My
		// profile's session moved with it, not stepped up.
		s := f.sessionFor(t, next, wikiApp).Session
		if s.AMR != "pwd otp mfa" || s.Factors != "password totp" || !s.AuthTime.Equal(before.AuthTime) || s.ID != before.ID {
			t.Errorf("session: %+v", s)
		}
		if f.holds(t, cookie, wikiApp) || f.holds(t, cookie, auth.AppProfile) {
			t.Error("the old browser token still names a session")
		}
		if p := f.session(t, next).Session; p.Factors != "password" {
			t.Errorf("My profile's session stepped up too: %+v", p)
		}
		// The request, with max_age, now gets a code; wiki's earlier sign-in, with the password
		// alone, does not meet the setting.
		if code := location(t, f.do(t, "GET", ret, next, nil)).Query().Get("code"); code == "" {
			t.Error("no code after the step-up")
		}
		if resp, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}}, f.secret); resp.StatusCode != 400 || m["error"] != "invalid_grant" {
			t.Errorf("refresh after the step-up: %d %v", resp.StatusCode, m)
		}

		// The return target is taken under the return target rules: My profile's step-up, whose
		// session (the password alone) falls short of the setting now.
		if resp := f.do(t, "GET", "/login/mfa?return="+url.QueryEscape("//evil.example/"), next, nil); resp.StatusCode != http.StatusOK ||
			!strings.Contains(body(resp), `name="return" value="/profile/"`) {
			t.Errorf("open redirect: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		// Without a session for the target's application: its sign-in; without a target: /login.
		for _, c := range []struct{ target, cookie, want string }{
			{"/login/mfa?return=/admin/", "", "/login?return=%2Fadmin%2F"},
			{"/login/mfa", next, "/login"},
		} {
			if u := location(t, f.do(t, "GET", c.target, c.cookie, nil)); u.String() != c.want {
				t.Errorf("%s: %s", c.target, u)
			}
		}
		// My profile's session alone does not step up for wiki (per-app-sign-ins design.md
		// Decision 10).
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(authorizeURL()), other, nil)); u.Path != "/login" ||
			u.Query().Get("return") != authorizeURL() {
			t.Errorf("no session for wiki: %s", u)
		}
	})
}

// TestStepUpNoFactor: the user has nothing that would meet the demand; the target says so.
func TestStepUpNoFactor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		bob := f.loginFor(t, "bob", authorizeURL(), "")
		f.enrolTOTP(t, bob)
		setSecondFactors(t, f.dir, "passkey")
		ret := authorizeURL()
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(ret), bob, nil)); u.RequestURI() != ret {
			t.Errorf("no factor: %s", u)
		}
		if b := body(f.do(t, "GET", ret, bob, nil)); !strings.Contains(b, "Team wiki requires a passkey.") {
			t.Errorf("target: %s", b)
		}
	})
}

// TestProfileShortOfSetting: My profile's API follows the server's setting (sign-in-requirement
// design.md Decision 6): a session short of it is answered 401 and kept.
func TestProfileShortOfSetting(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.loginFor(t, "alice", authorizeURL(), f.login(t, "alice"))
		setSecondFactors(t, f.dir, "passkey")
		if resp := f.do(t, "GET", "/profile/security", cookie, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("profile: %d", resp.StatusCode)
		}
		if resp := f.do(t, "GET", "/api/me", cookie, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("api: %d", resp.StatusCode)
		}
		if f.session(t, cookie) == nil {
			t.Error("session ended")
		}
		// The applications still need the setting.
		if resp := f.do(t, "GET", authorizeURL(), cookie, nil); resp.StatusCode != http.StatusForbidden ||
			!strings.Contains(body(resp), "Team wiki requires a passkey.") {
			t.Errorf("authorize short of the setting: %d", resp.StatusCode)
		}
	})
}
