package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// Sessions per application, as the pages see them (per-app-sign-ins tasks 5.11).

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func csrfOf(t *testing.T, page string) string {
	t.Helper()
	m := csrfField.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no csrf field in\n%s", page)
	}
	return m[1]
}

// TestRootPagePerApp: / opens My profile only with My profile's session.
func TestRootPagePerApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		wiki := f.loginFor(t, "alice", authorizeURL(), "")
		if u := location(t, f.do(t, "GET", "/", wiki, nil)); u.Path != "/login" {
			t.Errorf("wiki's session only: %s", u)
		}
		both := f.loginFor(t, "alice", "/profile/", wiki)
		if u := location(t, f.do(t, "GET", "/", both, nil)); u.Path != "/profile/" {
			t.Errorf("with My profile's session: %s", u)
		}
		if u := location(t, f.do(t, "GET", "/", "", nil)); u.Path != "/login" {
			t.Errorf("no cookie: %s", u)
		}
	})
}

// TestFormOlderThanAnotherTabsSignIn: the sign-out form of My profile, loaded before a sign-in
// for wiki in another tab, is refused as expired; My profile's session stays.
func TestFormOlderThanAnotherTabsSignIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c1 := f.login(t, "alice")
		csrf := csrfOf(t, body(f.do(t, "GET", "/logout", c1, nil)))
		c2 := f.loginFor(t, "alice", authorizeURL(), c1)
		if resp := f.do(t, "POST", "/logout", c2, url.Values{"csrf": {csrf}}); resp.StatusCode != 403 {
			t.Errorf("older form: %d", resp.StatusCode)
		}
		if !f.holds(t, c2, auth.AppProfile) {
			t.Error("My profile's session ended by an expired form")
		}
	})
}

// TestPromptNoneOtherApp: a silent authorization from a browser holding only My profile's session
// answers login_required.
func TestPromptNoneOtherApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.login(t, "alice")
		u := location(t, f.do(t, "GET", authorizeURL("prompt", "none"), c, nil))
		if u.Query().Get("error") != "login_required" || !strings.HasPrefix(u.String(), rpCallback) {
			t.Errorf("prompt=none with My profile's session only: %s", u)
		}
	})
}

// TestEnrolLinkOtherApp: a browser holding only alice's session for wiki opens an enrolment link
// of My profile unlocked: the name field, not alice's name with Cancel.
func TestEnrolLinkOtherApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL(), "")
		page := body(f.do(t, "GET", "/login?enrol=password&return=/profile/security", c, nil))
		if !strings.Contains(page, `<input name="login"`) || strings.Contains(page, `type="hidden" name="login"`) {
			t.Errorf("enrolment page locked by wiki's session:\n%s", page)
		}
		// With My profile's session it is locked to alice.
		c = f.loginFor(t, "alice", "/profile/", c)
		page = body(f.do(t, "GET", "/login?enrol=password&return=/profile/security", c, nil))
		if !strings.Contains(page, `<a class="chip" href="/profile/security" aria-label="Cancel, alice">`) {
			t.Errorf("enrolment page not locked by My profile's session:\n%s", page)
		}
	})
}

// TestUnknownClientReturn: a sign-in for an unknown client's request is My profile's.
func TestUnknownClientReturn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL("client_id", "nosuch"), "")
		if !f.holds(t, c, auth.AppProfile) {
			t.Error("no session for My profile")
		}
	})
}

// TestMeSessionsPerApp: Security lists one entry per application, this browser's marked; ending
// wiki's entry ends wiki's session, its offline refresh token included, and keeps My profile's.
func TestMeSessionsPerApp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL("scope", "openid offline_access"), "")
		tokens := f.signIn(t, c)
		c = f.loginFor(t, "alice", "/profile/", c)
		other := f.loginFor(t, "alice", authorizeURL(), "") // another browser
		list := decodeBody[[]sessionOut](t, f.call(t, "GET", "/api/me/sessions", c, "", nil))
		got := map[string]sessionOut{}
		for _, s := range list {
			key := s.AppName
			if !s.ThisBrowser {
				key += " elsewhere"
			}
			got[key] = s
		}
		if len(list) != 3 || got["My profile"].App != "profile" || !got["My profile"].Current ||
			got["Team wiki"].App != "wiki" || got["Team wiki"].Current || got["Team wiki elsewhere"].ID == (got["Team wiki"].ID) {
			t.Fatalf("sessions: %+v", list)
		}
		if resp := f.call(t, "DELETE", "/api/me/sessions/"+got["Team wiki"].ID.String(), c, "", nil); resp.StatusCode != 204 || sessionCookie(resp) != "" {
			t.Fatalf("end wiki's entry: %d %v", resp.StatusCode, resp.Cookies())
		}
		if f.holds(t, c, f.wiki.ID.String()) || !f.holds(t, c, auth.AppProfile) || !f.holds(t, other, f.wiki.ID.String()) {
			t.Error("ended the wrong sessions")
		}
		resp, _ := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens["refresh_token"].(string)}}, f.secret)
		if resp.StatusCode != 400 {
			t.Errorf("offline refresh after ending wiki's entry: %d", resp.StatusCode)
		}
	})
}

// TestBareLogoutWithOtherFlow: My profile's "Sign out" (/logout without return) ends My profile's
// session even while a sign-in for wiki is half done in another tab of the browser.
func TestBareLogoutWithOtherFlow(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.login(t, "alice")
		f.enrolTOTP(t, c)
		resp := f.do(t, "POST", "/login", c, url.Values{"login": {"alice"}, "password": {testPassword}, "return": {authorizeURL()}})
		p := cookieOf(resp, signInCookie)
		if p == nil {
			t.Fatal("no pending sign-in for wiki")
		}
		both := []*http.Cookie{{Name: cookieName, Value: c}, p}
		page := body(f.send(t, "GET", "/logout", nil, both))
		if !strings.Contains(page, "Sign out of My profile?") {
			t.Fatalf("confirmation:\n%s", page)
		}
		resp = f.send(t, "POST", "/logout", url.Values{"csrf": {csrfOf(t, page)}}, both)
		if resp.StatusCode != 303 || f.holds(t, c, auth.AppProfile) {
			t.Errorf("sign-out with a wiki flow open: %d, My profile held %v", resp.StatusCode, f.holds(t, c, auth.AppProfile))
		}
	})
}

// TestReturnFromItsSource: a POST's return target is read from the form, as its handler reads
// it; a return in the query string does not pick another application's session.
func TestReturnFromItsSource(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL(), "")
		c = f.loginFor(t, "alice", "/profile/", c)
		csrf := csrfOf(t, body(f.do(t, "GET", "/logout", c, nil)))
		resp := f.do(t, "POST", "/logout?return="+url.QueryEscape(authorizeURL()), c, url.Values{"csrf": {csrf}})
		if resp.StatusCode != 303 || f.holds(t, c, auth.AppProfile) || !f.holds(t, c, f.wiki.ID.String()) {
			t.Errorf("query return: %d; My profile %v, wiki %v", resp.StatusCode, f.holds(t, c, auth.AppProfile), f.holds(t, c, f.wiki.ID.String()))
		}
	})
}

// TestWikiOnlyBrowser: a browser holding only wiki's session is signed out of My profile: the API
// answers 401, the app's pages send it to sign in, the sign-in page shows no account menu.
func TestWikiOnlyBrowser(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL(), "")
		if resp := f.call(t, "GET", "/api/me", c, "", nil); resp.StatusCode != 401 {
			t.Errorf("/api/me: %d", resp.StatusCode)
		}
		if resp := f.do(t, "GET", "/profile/security", c, nil); resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login?return=") || !strings.Contains(resp.Header.Get("Location"), "profile") {
			t.Errorf("/profile/security: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if page := body(f.do(t, "GET", "/login?return=/profile/", c, nil)); strings.Contains(page, `<details class="account" name="top-menu">`) {
			t.Error("account menu from wiki's session on My profile's sign-in page")
		}
		// wiki's own sign-in page shows it, its Sign out acting on wiki.
		page := body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL()), c, nil))
		if !strings.Contains(page, `<details class="account" name="top-menu">`) || !strings.Contains(page, `href="/logout?return=%2Foauth2%2Fauthorize`) {
			t.Errorf("wiki's sign-in page:\n%s", page)
		}
	})
}

// TestLogoutKeepsWiki: My profile's sign-out ends My profile only; wiki's session and the cookie
// stay.
func TestLogoutKeepsWiki(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		c := f.loginFor(t, "alice", authorizeURL(), "")
		c = f.loginFor(t, "alice", "/profile/", c)
		csrf := csrfOf(t, body(f.do(t, "GET", "/logout", c, nil)))
		resp := f.do(t, "POST", "/logout", c, url.Values{"csrf": {csrf}})
		if resp.StatusCode != 303 || cookieOf(resp, cookieName) != nil {
			t.Errorf("sign-out: %d %v", resp.StatusCode, resp.Cookies())
		}
		if f.holds(t, c, auth.AppProfile) || !f.holds(t, c, f.wiki.ID.String()) {
			t.Error("ended the wrong session")
		}
	})
}

// TestRPLogoutHints: a hint naming another browser's or another user's session ends nothing and
// asks nothing; one naming the browser's session after a step-up still names it.
func TestRPLogoutHints(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		a := f.loginFor(t, "alice", authorizeURL(), "")
		elsewhere := f.signIn(t, f.loginFor(t, "alice", authorizeURL(), ""))["id_token"].(string)
		bobs := f.signIn(t, f.loginFor(t, "bob", authorizeURL(), ""))["id_token"].(string)
		for name, hint := range map[string]string{"another browser's": elsewhere, "bob's": bobs} {
			q := url.Values{"id_token_hint": {hint}, "post_logout_redirect_uri": {rpAfter}}
			if resp := f.do(t, "GET", "/oauth2/logout?"+q.Encode(), a, nil); resp.StatusCode != 303 || resp.Header.Get("Location") != rpAfter {
				t.Errorf("%s hint: %d %s", name, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
		if !f.holds(t, a, f.wiki.ID.String()) {
			t.Fatal("a foreign hint ended the session")
		}

		// After a step-up the session keeps its id: the earlier hint still names it.
		hint := f.signIn(t, a)["id_token"].(string)
		secret, _ := f.enrolTOTP(t, a)
		setSecondFactors(t, f.dir, "totp")
		u := location(t, f.do(t, "GET", authorizeURL("acr_values", "mfa"), a, nil))
		ret := u.Query().Get("return")
		if u.Path != "/login/mfa" {
			t.Fatalf("authorize with acr_values=mfa: %s", u)
		}
		resp := f.do(t, "POST", "/login/mfa", a, url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}, "return": {ret}})
		next := sessionCookie(resp)
		if resp.StatusCode != 303 || next == "" {
			t.Fatalf("step-up: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		q := url.Values{"id_token_hint": {hint}}
		if page := body(f.do(t, "GET", "/oauth2/logout?"+q.Encode(), next, nil)); !strings.Contains(page, "Sign out of Team wiki?") {
			t.Errorf("hint after the step-up:\n%s", page)
		}
	})
}
