package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

const (
	rpCallback = "https://wiki.example.org/callback"
	rpAfter    = "https://wiki.example.org/"
	rpVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	testIssuer = "https://www.idp.acmealias.org"
)

type oidcFixture struct {
	*mfaFixture
	dir    *directory.Service
	wiki   directory.Client
	secret string
}

func newOIDCFixture(t *testing.T, gdb *gorm.DB) *oidcFixture {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	rec := &recorder{}
	f := &oidcFixture{mfaFixture: &mfaFixture{site: &site{mux: http.NewServeMux(), mail: rec}, gdb: gdb, users: map[string]directory.User{}}}
	f.dir = directory.New(gdb, log)
	hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
	f.a = auth.New(gdb, f.dir, hasher, rec,
		auth.Config{BaseURL: testIssuer, IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
	provider := oidc.New(gdb, f.dir, f.a, testKeys, testIssuer, "", log)
	if err := provider.Maintain(ctx); err != nil {
		t.Fatal(err)
	}
	provider.Mount(f.mux)
	Mount(Deps{Auth: f.a, Dir: f.dir, Access: access.New(gdb, f.dir), OIDC: provider, Log: log, Profile: testApp}).Base(f.mux)
	hash, _ := hasher.Hash(ctx, testPassword)
	for _, name := range []string{"alice", "bob"} {
		u, err := f.dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := ready(gdb, hash, "id = ?", u.ID); err != nil {
			t.Fatal(err)
		}
		f.users[name] = u
	}
	var err error
	f.wiki, f.secret, err = f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
		Slug: "wiki", Name: "Team wiki", Confidential: true, GrantTypes: []string{"authorization_code", "refresh_token"},
		RedirectURIs: []string{rpCallback}, PostLogoutURIs: []string{rpAfter}, LaunchURL: rpAfter,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.dir.AddClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
		t.Fatal(err)
	}
	f.mfaFixture.dir = f.dir
	// No second factor on: the tests sign in with the password alone unless they set their own.
	setSecondFactors(t, f.dir)
	return f
}

func authorizeURL(extra ...string) string {
	sum := sha256.Sum256([]byte(rpVerifier))
	v := url.Values{"client_id": {"wiki"}, "redirect_uri": {rpCallback}, "response_type": {"code"}, "scope": {"openid profile calendar"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "state": {"xyz"}}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i+1] == "" {
			v.Del(extra[i])
		} else {
			v.Set(extra[i], extra[i+1])
		}
	}
	return "/oauth2/authorize?" + v.Encode()
}

func location(t *testing.T, resp *http.Response) *url.URL {
	t.Helper()
	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("not a redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	return u
}

func (f *oidcFixture) token(t *testing.T, form url.Values, secret string) (*http.Response, map[string]any) {
	t.Helper()
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("wiki:"+secret))
	resp := f.do(t, "POST", "/oauth2/token", "", form, "Authorization", basic)
	m := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp, m
}

// signIn runs authorize → token for the browser cookie and returns the token response.
func (f *oidcFixture) signIn(t *testing.T, cookie string) map[string]any {
	t.Helper()
	u := location(t, f.do(t, "GET", authorizeURL(), cookie, nil))
	if u.Query().Get("code") == "" || u.Query().Get("state") != "xyz" || u.Query().Get("iss") != testIssuer {
		t.Fatalf("authorize: %s", u)
	}
	resp, m := f.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {u.Query().Get("code")},
		"redirect_uri": {rpCallback}, "code_verifier": {rpVerifier}}, f.secret)
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("token: %d %v", resp.StatusCode, m)
	}
	return m
}

func TestOIDCEndpoints(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()

		var disc map[string]any
		_ = json.NewDecoder(f.do(t, "GET", "/.well-known/openid-configuration", "", nil).Body).Decode(&disc)
		if gt, _ := json.Marshal(disc["grant_types_supported"]); disc["issuer"] != testIssuer ||
			string(gt) != `["authorization_code","refresh_token","client_credentials","urn:ietf:params:oauth:grant-type:device_code"]` ||
			disc["device_authorization_endpoint"] != testIssuer+"/oauth2/device_authorization" {
			t.Errorf("discovery: %v", disc)
		}
		resp := f.do(t, "OPTIONS", "/oauth2/token", "", nil, "Origin", "https://spa.example.org", "Access-Control-Request-Method", "POST")
		if resp.Header.Get("Access-Control-Allow-Origin") != "*" || resp.Header.Get("Access-Control-Allow-Credentials") != "" ||
			!strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
			t.Errorf("preflight: %d %v", resp.StatusCode, resp.Header)
		}

		// Requests refused before any redirect, or on the redirect URI.
		resp = f.do(t, "GET", authorizeURL("redirect_uri", "https://evil.example/cb"), "", nil)
		if resp.StatusCode != 400 || resp.Header.Get("Location") != "" {
			t.Errorf("unregistered redirect: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		u := location(t, f.do(t, "GET", authorizeURL("code_challenge", ""), "", nil))
		if u.Host != "wiki.example.org" || u.Query().Get("error") != "invalid_request" || u.Query().Get("state") != "xyz" {
			t.Errorf("missing PKCE: %s", u)
		}
		for name, raw := range map[string]string{
			"repeated scope": authorizeURL() + "&scope=openid",
			"response_mode":  authorizeURL("response_mode", "form_post"),
		} {
			u = location(t, f.do(t, "GET", raw, "", nil))
			if u.Host != "wiki.example.org" || u.Query().Get("error") != "invalid_request" || u.Query().Get("state") != "xyz" {
				t.Errorf("%s: %s", name, u)
			}
		}
		if resp := f.do(t, "GET", authorizeURL()+"&client_id=wiki", "", nil); resp.StatusCode != 400 || resp.Header.Get("Location") != "" {
			t.Errorf("repeated client_id: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		u = location(t, f.do(t, "GET", authorizeURL(), "", nil))
		if u.Path != "/login" || !strings.HasPrefix(u.Query().Get("return"), "/oauth2/authorize?") {
			t.Errorf("no session: %s", u)
		}
		u = location(t, f.do(t, "GET", authorizeURL("prompt", "none"), "", nil))
		if u.Query().Get("error") != "login_required" || u.Query().Get("state") != "xyz" {
			t.Errorf("prompt=none: %s", u)
		}

		// max_age=0 and prompt=login: back through /login, then a code.
		cookie := f.login(t, "alice")
		for _, extra := range [][]string{{"max_age", "0"}, {"prompt", "login"}} {
			u = location(t, f.do(t, "GET", authorizeURL(extra...), cookie, nil))
			ret := u.Query().Get("return")
			if u.Path != "/login" || strings.Contains(ret, "max_age") || strings.Contains(ret, "prompt") {
				t.Fatalf("%v: %s", extra, u)
			}
			resp = f.do(t, "POST", "/login", cookie, url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}})
			cookie = sessionCookie(resp)
			if next := location(t, resp); next.String() != ret {
				t.Fatalf("login return: %s", next)
			}
			if code := location(t, f.do(t, "GET", ret, cookie, nil)).Query().Get("code"); code == "" {
				t.Errorf("%v: no code after the sign-in", extra)
			}
		}

		// The full happy path, with a picture.
		img := image.NewGray(image.Rect(0, 0, 64, 64))
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		av, err := directory.NormalizeAvatar(b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.SetAvatar(ctx, directory.System, f.users["alice"].ID, av); err != nil {
			t.Fatal(err)
		}
		tr := f.signIn(t, cookie)
		if tr["scope"] != "openid profile" {
			t.Errorf("scope: %v", tr["scope"])
		}
		resp = f.do(t, "GET", "/oauth2/userinfo", "", nil, "Authorization", "Bearer "+tr["access_token"].(string))
		var info map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&info)
		want := testIssuer + "/avatars/" + f.users["alice"].ID.String() + "?v=" + av.Digest[:8]
		if resp.StatusCode != 200 || info["picture"] != want || info["sub"] != f.users["alice"].ID.String() {
			t.Errorf("userinfo: %d %v", resp.StatusCode, info)
		}

		// Wrong secret; introspection of garbage; revocation.
		if resp, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tr["refresh_token"].(string)}}, "wrong"); resp.StatusCode != 401 || m["error"] != "invalid_client" {
			t.Errorf("wrong secret: %d %v", resp.StatusCode, m)
		}
		basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("wiki:"+f.secret))
		if b := body(f.do(t, "POST", "/oauth2/introspect", "", url.Values{"token": {"abc"}}, "Authorization", basic)); strings.TrimSpace(b) != `{"active":false}` {
			t.Errorf("introspect: %s", b)
		}
		// The access token in a form body, from another site (userinfo-hardening): outside
		// CrossOriginProtection, as the header form.
		inBody := url.Values{"access_token": {tr["access_token"].(string)}}
		if resp := f.do(t, "POST", "/oauth2/userinfo", "", inBody, "Sec-Fetch-Site", "cross-site", "Origin", "https://wiki.example.org"); resp.StatusCode != 200 {
			t.Errorf("userinfo, token in the body: %d", resp.StatusCode)
		}
		if resp := f.do(t, "POST", "/oauth2/revoke", "", url.Values{"token": {tr["refresh_token"].(string)}}, "Authorization", basic); resp.StatusCode != 200 {
			t.Errorf("revoke: %d", resp.StatusCode)
		}
		// The revoked sign-in's access token is refused at once (userinfo-hardening).
		if resp := f.do(t, "POST", "/oauth2/userinfo", "", inBody); resp.StatusCode != 401 {
			t.Errorf("userinfo after revocation: %d", resp.StatusCode)
		}
		if _, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tr["refresh_token"].(string)}}, f.secret); m["error"] != "invalid_grant" {
			t.Errorf("refresh after revoke: %v", m)
		}

		// A disabled user's access token is refused at userinfo.
		tr = f.signIn(t, cookie)
		off := false
		if _, err := f.dir.UpdateUser(ctx, directory.System, f.users["alice"].ID, directory.UserPatch{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		resp = f.do(t, "GET", "/oauth2/userinfo", "", nil, "Authorization", "Bearer "+tr["access_token"].(string))
		if resp.StatusCode != 401 || !strings.Contains(resp.Header.Get("WWW-Authenticate"), `error="invalid_token"`) {
			t.Errorf("userinfo of a disabled user: %d", resp.StatusCode)
		}
	})
}

func TestOIDCGateAndLogout(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		editors, err := f.dir.CreateGroup(ctx, directory.System, directory.RootID, "wiki-editors", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddMember(ctx, directory.System, editors.ID, f.users["alice"].ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.RemoveClientPrincipal(ctx, directory.System, f.wiki.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddClientPrincipal(ctx, directory.System, f.wiki.ID, editors.ID); err != nil {
			t.Fatal(err)
		}
		// bob, refused by the gate: the page signs him out of wiki only, back to wiki's sign-in.
		wikiApp := f.wiki.ID.String()
		bob := f.loginFor(t, "bob", authorizeURL(), f.login(t, "bob"))
		resp := f.do(t, "GET", authorizeURL(), bob, nil)
		b := body(resp)
		m := regexp.MustCompile(`href="(/logout\?return=[^"]+)"`).FindStringSubmatch(b)
		if resp.StatusCode != 403 || m == nil {
			t.Fatalf("not admitted: %d %s", resp.StatusCode, b)
		}
		out := html.UnescapeString(m[1])
		if b := body(f.do(t, "GET", out, bob, nil)); !strings.Contains(b, "Sign out of Team wiki?") || !strings.Contains(b, ">Cancel<") ||
			strings.Contains(b, "This ends your session") {
			t.Errorf("sign-out of wiki: %s", b)
		}
		ret, _ := url.Parse(out)
		u := location(t, f.do(t, "POST", "/logout", bob, url.Values{"csrf": {csrfToken(bob)}, "return": {ret.Query().Get("return")}}))
		if u.Path != "/login" || !strings.HasPrefix(u.Query().Get("return"), "/oauth2/authorize?") || f.holds(t, bob, wikiApp) || !f.holds(t, bob, auth.AppProfile) {
			t.Errorf("signed out of wiki: %s, wiki %v, My profile %v", u, f.holds(t, bob, wikiApp), f.holds(t, bob, auth.AppProfile))
		}

		cookie := f.loginFor(t, "alice", authorizeURL(), f.login(t, "alice"))
		tr := f.signIn(t, cookie)
		hint := tr["id_token"].(string)
		// Unregistered post-logout URI, or a hint with a bad signature: an error page, the session stays.
		for _, q := range []url.Values{
			{"id_token_hint": {hint}, "post_logout_redirect_uri": {"https://evil.example/"}},
			{"id_token_hint": {hint[:len(hint)-4] + "AAAA"}, "post_logout_redirect_uri": {rpAfter}},
		} {
			if resp := f.do(t, "GET", "/oauth2/logout?"+q.Encode(), cookie, nil); resp.StatusCode != 400 || resp.Header.Get("Location") != "" {
				t.Errorf("bad logout: %d", resp.StatusCode)
			}
		}
		f.sessionFor(t, cookie, wikiApp)
		// Naming nothing: asked first, nothing ended yet (oidc-conformance design.md Decision 5).
		if resp := f.do(t, "GET", "/oauth2/logout", cookie, nil); resp.StatusCode != 200 ||
			!strings.Contains(body(resp), "Sign out of PicoIDP?") || !f.holds(t, cookie, wikiApp) {
			t.Errorf("nothing named: %d", resp.StatusCode)
		}
		// A crafted link naming the client: the confirmation, nothing ended yet.
		if resp := f.do(t, "GET", "/oauth2/logout?client_id=wiki", cookie, nil); resp.StatusCode != 200 ||
			!strings.Contains(body(resp), "Sign out of Team wiki?") || !f.holds(t, cookie, wikiApp) {
			t.Errorf("client_id only: %d", resp.StatusCode)
		}
		// With a hint: "Sign out of Team wiki?", Sign out or Cancel.
		q := url.Values{"id_token_hint": {hint}, "post_logout_redirect_uri": {rpAfter}, "state": {"abc"}}
		if b := body(f.do(t, "GET", "/oauth2/logout?"+q.Encode(), cookie, nil)); !strings.Contains(b, "Sign out of Team wiki?") ||
			!strings.Contains(b, `name="cancel"`) || strings.Contains(b, "Stay signed in") || strings.Contains(b, "Also sign out") {
			t.Errorf("hint: %s", b)
		}
		refreshed := func(tr map[string]any) any {
			_, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tr["refresh_token"].(string)}}, f.secret)
			if rt, ok := m["refresh_token"].(string); ok {
				tr["refresh_token"] = rt
			}
			return m["error"]
		}
		// Cancel: nothing ends, back to the application with its state.
		form := url.Values{"csrf": {csrfToken(cookie)}, "cancel": {"1"}}
		for k, v := range q {
			form[k] = v
		}
		if u := location(t, f.do(t, "POST", "/oauth2/logout", cookie, form)); u.String() != rpAfter+"?state=abc" {
			t.Errorf("cancel redirect: %s", u)
		}
		if !f.holds(t, cookie, wikiApp) {
			t.Error("wiki's session ended although cancelled")
		}
		if e := refreshed(tr); e != nil {
			t.Errorf("refresh after cancelling: %v", e)
		}
		// Sign out: wiki's session and its sign-ins end, My profile's stays, back to the client.
		form.Del("cancel")
		resp = f.do(t, "POST", "/oauth2/logout", cookie, form)
		if u := location(t, resp); u.String() != rpAfter+"?state=abc" {
			t.Errorf("logout redirect: %s", u)
		}
		if f.holds(t, cookie, wikiApp) || !f.holds(t, cookie, auth.AppProfile) {
			t.Error("logout: wiki's session survived, or My profile's ended")
		}
		if c := cookieOf(resp, cookieName); c != nil {
			t.Errorf("cookie touched while My profile's session remains: %+v", c)
		}
		if e := refreshed(tr); e != "invalid_grant" {
			t.Errorf("refresh after logout: %v", e)
		}
		// The hint now names a session the browser no longer holds: nothing asked, back to the client.
		if u := location(t, f.do(t, "GET", "/oauth2/logout?"+q.Encode(), cookie, nil)); u.String() != rpAfter+"?state=abc" {
			t.Errorf("hint of an ended session: %s", u)
		}
		// Signing out of My profile, the last session: the cookie goes.
		resp = f.do(t, "POST", "/logout", cookie, url.Values{"csrf": {csrfToken(cookie)}})
		if u := location(t, resp); u.String() != "/login?noresume=1" || f.holds(t, cookie, auth.AppProfile) {
			t.Errorf("last sign-out: %s", u)
		}
		if c := cookieOf(resp, cookieName); c == nil || c.MaxAge >= 0 {
			t.Errorf("cookie not cleared after the last session: %+v", c)
		}
	})
}

func TestApplications(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		g, err := f.dir.CreateGroup(ctx, directory.System, directory.RootID, "grafana-users", "")
		if err != nil {
			t.Fatal(err)
		}
		// grafana lists a group alice is not in; api lists the root folder but has no launch URL.
		for _, c := range []struct {
			in        directory.ClientInput
			principal uuid.UUID
		}{
			{directory.ClientInput{Slug: "grafana", Name: "Grafana", LaunchURL: "https://grafana.example.org/", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://grafana.example.org/cb"}}, g.ID},
			{directory.ClientInput{Slug: "api", Name: "API", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://api.example.org/cb"}}, directory.RootID},
		} {
			cl, _, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.dir.AddClientPrincipal(ctx, directory.System, cl.ID, c.principal); err != nil {
				t.Fatal(err)
			}
		}
		resp := f.do(t, "GET", "/api/me/applications", f.login(t, "alice"), nil)
		if b := strings.TrimSpace(body(resp)); resp.StatusCode != 200 ||
			b != `[{"client_id":"wiki","name":"Team wiki","launch_url":"https://wiki.example.org/"}]` {
			t.Errorf("applications: %d %s", resp.StatusCode, b)
		}
	})
}

// The worked trace of the step-up: only Passkey is on; alice, signed in with a TOTP code, adds her passkey on the step-up and gets
// a code; bob, without a passkey, gets the page offering to add one.
func TestPolicyPasskeyTrace(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		wikiApp := f.wiki.ID.String()
		amr := func(cookie, v string) {
			t.Helper()
			if err := gdb.Model(&auth.Session{}).Where("id = ?", f.sessionFor(t, cookie, wikiApp).Session.ID).
				Updates(map[string]any{"amr": v, "factors": "password totp"}).Error; err != nil {
				t.Fatal(err)
			}
		}
		cookie, bob := f.loginFor(t, "alice", authorizeURL(), ""), f.loginFor(t, "bob", authorizeURL(), "")
		f.enrolTOTP(t, cookie)
		k := f.addPasskey(t, cookie)
		amr(cookie, "pwd otp mfa")
		setSecondFactors(t, f.dir, "passkey")

		// 1. Authorize: the session lacks a passkey, alice has one → the step-up, keeping her
		// session (passkey-matrix design.md Decision 8).
		u := location(t, f.do(t, "GET", authorizeURL(), cookie, nil))
		ret := u.Query().Get("return")
		if u.Path != "/login/mfa" || !strings.HasPrefix(ret, "/oauth2/authorize?") {
			t.Fatalf("step 1: %s", u)
		}
		// 2. The step-up page: only her passkey, and the way back to /login ("Lost your passkey?"
		// is gone, sign-in-methods).
		resp := f.do(t, "GET", u.RequestURI(), cookie, nil)
		page := body(resp)
		if resp.StatusCode != 200 || strings.Contains(page, `value="totp"`) || strings.Contains(page, `value="recovery"`) ||
			!strings.Contains(page, "This application requires a passkey.") || strings.Contains(page, `href="/profile/security"`) ||
			!strings.Contains(page, `href="/login?return=%2foauth2%2fauthorize`) {
			t.Fatalf("step 2: %d %s", resp.StatusCode, page)
		}
		// 3. The passkey.
		state, opts := passkeyForm(t, page)
		before := f.sessionFor(t, cookie, wikiApp).Session
		resp = f.do(t, "POST", "/login/mfa", cookie, url.Values{"method": {"passkey"}, "state": {state},
			"credential": {string(k.Assert(opts, true))}, "return": {ret}})
		next := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != ret || next == "" || next == cookie {
			t.Fatalf("step 3: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if s := f.sessionFor(t, next, wikiApp).Session; s.AMR != "pwd otp hwk mfa" || s.Factors != "password totp passkey passkey_uv" || !s.AuthTime.Equal(before.AuthTime) {
			t.Errorf("stepped up: %+v", s)
		}
		// 4. The code.
		if code := location(t, f.do(t, "GET", ret, next, nil)).Query().Get("code"); code == "" {
			t.Error("step 4: no code")
		}
		// Nothing left to step up: straight back to the request.
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(ret), next, nil)); u.RequestURI() != ret {
			t.Errorf("met: %s", u)
		}

		// bob: TOTP only.
		bobSecret, _ := f.enrolTOTP(t, bob)
		amr(bob, "pwd otp mfa")
		resp = f.do(t, "GET", authorizeURL(), bob, nil)
		if b := body(resp); resp.StatusCode != 403 || !strings.Contains(b, "Team wiki requires a passkey.</p>") ||
			!strings.Contains(b, `href="/login?enrol=passkey&amp;return=%2Foauth2%2Fauthorize%3F`) || !strings.Contains(b, `>Add a passkey</a>`) {
			t.Errorf("bob: %d %s", resp.StatusCode, b)
		}
		// With the mail fallback on, the link leads to the chooser: the passkey, and "Email me a
		// code instead" as a fresh sign-in would offer (bob's TOTP does not count here).
		setSecondFactors(t, f.dir, "passkey", "mail")
		b := body(f.do(t, "GET", authorizeURL(), bob, nil))
		m := regexp.MustCompile(`href="/login\?enrol=second-factor&amp;return=([^"]*)"`).FindStringSubmatch(b)
		if m == nil || !strings.Contains(b, "Team wiki requires a passkey.</p>") {
			t.Fatalf("bob with the fallback: %s", b)
		}
		back, _ := url.QueryUnescape(html.UnescapeString(m[1]))
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "enrol": {"second-factor"}, "return": {back}})
		p := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/mfa" || p == nil {
			t.Fatalf("bob's password: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		// He proves what he holds, then chooses.
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, bobSecret, 1)}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol" {
			t.Fatalf("bob's code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if c := cookieOf(resp, signInCookie); c != nil {
			p = c
		}
		if page := body(f.send(t, "GET", "/login/enrol", nil, []*http.Cookie{p})); !strings.Contains(page, "Email me a code instead") ||
			!strings.Contains(page, `value="passkey"`) || strings.Contains(page, `value="totp"`) {
			t.Errorf("bob's chooser: %s", page)
		}
	})
}

// passkeyForm reads the passkey form of a page: its state and its request options.
func passkeyForm(t *testing.T, page string) (state, options string) {
	t.Helper()
	st := regexp.MustCompile(`name="state" value="([^"]*)"`).FindStringSubmatch(page)
	op := regexp.MustCompile(`data-passkey="([^"]*)"`).FindStringSubmatch(page)
	if st == nil || op == nil {
		t.Fatalf("no passkey form: %s", page)
	}
	return html.UnescapeString(st[1]), html.UnescapeString(op[1])
}
