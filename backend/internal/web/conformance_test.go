package web

import (
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// TestAuthorizePost: a cross-site form POST to /oauth2/authorize is answered with a 303 to the GET
// carrying the body's parameters, the query ignored; the GET then sees the browser's session
// (oidc-conformance design.md Decision 3).
func TestAuthorizePost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.loginFor(t, "alice", authorizeURL(), f.login(t, "alice"))
		get, _ := url.Parse(authorizeURL())
		form := get.Query()
		// The POST itself arrives without the Lax cookie, from another site.
		resp := f.do(t, "POST", "/oauth2/authorize?client_id=evil", "", form, "Sec-Fetch-Site", "cross-site", "Origin", "https://wiki.example.org")
		u := location(t, resp)
		if u.Path != "/oauth2/authorize" || u.Query().Encode() != form.Encode() {
			t.Fatalf("POST: %d %s", resp.StatusCode, u)
		}
		// The browser follows with a GET, which carries the cookie: a code, no sign-in.
		if code := location(t, f.do(t, "GET", u.String(), cookie, nil)).Query().Get("code"); code == "" {
			t.Error("no code after the POST")
		}
		// A parameter given twice in the body is still refused.
		form.Add("scope", "openid")
		u = location(t, f.do(t, "GET", location(t, f.do(t, "POST", "/oauth2/authorize", "", form, "Sec-Fetch-Site", "cross-site")).String(), cookie, nil))
		if u.Query().Get("error") != "invalid_request" {
			t.Errorf("repeated parameter: %s", u)
		}
	})
}

// TestRPLogoutNothingNamed: RP-initiated logout without id_token_hint and client_id asks "Sign out
// of PicoIDP?" and ends every session of the browser; without a session it goes to the signed-out
// page at once (oidc-conformance design.md Decision 5).
func TestRPLogoutNothingNamed(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		wikiApp := f.wiki.ID.String()
		cookie := f.loginFor(t, "alice", authorizeURL(), f.login(t, "alice"))
		tr := f.signIn(t, cookie)

		// Asked first; nothing ends on the GET.
		resp := f.do(t, "GET", "/oauth2/logout?state=abc", cookie, nil)
		b := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "Sign out of PicoIDP?") || !strings.Contains(b, "every application in this browser") ||
			!strings.Contains(b, `name="state" value="abc"`) || !f.holds(t, cookie, wikiApp) || !f.holds(t, cookie, auth.AppProfile) {
			t.Fatalf("confirmation: %d %s", resp.StatusCode, b)
		}
		// A post-logout URI without a client: an error page, nothing ends.
		if resp := f.do(t, "GET", "/oauth2/logout?"+url.Values{"post_logout_redirect_uri": {rpAfter}, "state": {"abc"}}.Encode(), cookie, nil); resp.StatusCode != 400 || !f.holds(t, cookie, wikiApp) {
			t.Errorf("post-logout URI without a client: %d", resp.StatusCode)
		}
		// Cancel: nothing ends, to My profile.
		if u := location(t, f.do(t, "POST", "/oauth2/logout", cookie, url.Values{"csrf": {csrfToken(cookie)}, "cancel": {"1"}, "state": {"abc"}})); u.String() != "/profile/" || !f.holds(t, cookie, wikiApp) {
			t.Errorf("cancel: %s", u)
		}
		// A stale form: refused, nothing ends.
		if resp := f.do(t, "POST", "/oauth2/logout", cookie, url.Values{"csrf": {"x"}, "state": {"abc"}}); resp.StatusCode != 403 || !f.holds(t, cookie, wikiApp) {
			t.Errorf("stale form: %d", resp.StatusCode)
		}
		// Sign out: both sessions end with their sign-ins, the cookie goes, the signed-out page.
		resp = f.do(t, "POST", "/oauth2/logout", cookie, url.Values{"csrf": {csrfToken(cookie)}, "state": {"abc"}})
		if u := location(t, resp); u.String() != "/login?noresume=1&signedout=1" {
			t.Errorf("sign-out target: %s", u)
		}
		if f.holds(t, cookie, wikiApp) || f.holds(t, cookie, auth.AppProfile) {
			t.Error("a session survived")
		}
		if c := cookieOf(resp, cookieName); c == nil || c.MaxAge >= 0 {
			t.Errorf("cookie not cleared: %+v", c)
		}
		if _, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tr["refresh_token"].(string)}}, f.secret); m["error"] != "invalid_grant" {
			t.Errorf("refresh after the sign-out: %v", m)
		}
		if b := body(f.do(t, "GET", "/login?noresume=1&signedout=1", "", nil)); !strings.Contains(b, "You have been signed out.") {
			t.Errorf("signed-out page: %s", b)
		}
		// Signed out already: straight to the signed-out page.
		if u := location(t, f.do(t, "GET", "/oauth2/logout?state=abc", "", nil)); u.String() != "/login?noresume=1&signedout=1" {
			t.Errorf("without a session: %s", u)
		}
	})
}

// TestRequirePKCEAdmin: require_pkce in the admin API (admin-api › Client administration): true unless
// created false, switched off for a confidential client, refused with 422 for a public one.
func TestRequirePKCEAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		h := baseHost
		admin := f.login("admin")
		create := func(slug string, extra map[string]any) (int, map[string]any) {
			in := map[string]any{"client_id": slug, "display_name": slug, "grant_types": []string{"authorization_code"},
				"redirect_uris": []string{"https://" + slug + ".example.org/cb"}}
			for k, v := range extra {
				in[k] = v
			}
			resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", in, admin)
			return resp.StatusCode, jsonOf(t, resp)
		}
		if code, c := create("crm", map[string]any{"confidential": true}); code != 201 || c["require_pkce"] != true {
			t.Fatalf("new client: %d %v", code, c)
		}
		code, legacy := create("legacy", map[string]any{"confidential": true, "require_pkce": false})
		if code != 201 || legacy["require_pkce"] != false {
			t.Fatalf("created off: %d %v", code, legacy)
		}
		obj := "/api/objects/" + legacy["id"].(string)
		if c := jsonOf(t, f.req("GET", h, obj, nil, admin)); c["require_pkce"] != false {
			t.Errorf("GET: %v", c["require_pkce"])
		}
		if code, c := create("spa", map[string]any{"require_pkce": false}); code != 422 || c["field"] != "require_pkce" {
			t.Errorf("public client off: %d %v", code, c)
		}
		_, spa := create("spa", nil)
		resp := f.req("PATCH", h, "/api/objects/"+spa["id"].(string), map[string]any{"require_pkce": false}, admin)
		if c := jsonOf(t, resp); resp.StatusCode != 422 || c["field"] != "require_pkce" {
			t.Errorf("public client patched off: %d %v", resp.StatusCode, c)
		}
	})
}
