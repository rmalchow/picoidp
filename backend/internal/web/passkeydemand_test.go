package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The texts of passkey-signin-mfa design.md Decisions 2 and 4, after the requirer.
const (
	setPIN      = " If your security key has no PIN, set one in your browser&#39;s or system&#39;s security key settings, or sign in with your password."
	twoStepHint = " requires two-step sign-in: use a passkey with its PIN or biometric." + setPIN
	shortUV     = " requires two-step sign-in, and you signed in with a passkey without its PIN or biometric."
	shortAlone  = " does not accept a sign-in with this passkey alone."
)

func requiresUV(options string) bool {
	return strings.Contains(options, `"userVerification":"required"`)
}

// TestPasskeySignInClientMFA is passkey-signin-mfa's bug (a): wiki requires a second factor and
// lets a security key sign in; the passkey sign-in requires UV, refuses an answer without it with
// the two-step text and no session, and with it gets the code without a second /login.
func TestPasskeySignInClientMFA(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		k := f.addPasskey(t, f.login(t, "alice"))
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa"}})
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequireMFA: on()})

		u := location(t, f.do(t, "GET", authorizeURL(), "", nil))
		ret := u.Query().Get("return")
		if u.Path != "/login" {
			t.Fatalf("authorize: %s", u)
		}
		page := body(f.do(t, "GET", u.RequestURI(), "", nil))
		state, opts := passkeyForm(t, page)
		if !requiresUV(opts) || !strings.Contains(page, `data-passkey-hint="This application`+twoStepHint+`"`) {
			t.Errorf("page: %s", page)
		}
		// Without UV: 401, no session, no redirect, the two-step text.
		resp := f.do(t, "POST", "/login/passkey", "", url.Values{"state": {state}, "credential": {string(k.Assert(opts, false))}, "return": {ret}})
		b := body(resp)
		if resp.StatusCode != http.StatusUnauthorized || sessionCookie(resp) != "" || resp.Header.Get("Location") != "" ||
			!strings.Contains(b, msgPasskeyFailed+" This application"+twoStepHint) {
			t.Errorf("without UV: %d %s", resp.StatusCode, b)
		}
		// With UV: the request, then the code.
		state, opts = passkeyForm(t, b)
		resp = f.do(t, "POST", "/login/passkey", "", url.Values{"state": {state}, "credential": {string(k.Assert(opts, true))}, "return": {ret}})
		c := sessionCookie(resp)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != ret || c == "" {
			t.Fatalf("with UV: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if s := f.session(t, c).Session; s.AMR != "hwk mfa" || s.Passkeys != "key-uv" {
			t.Errorf("session: %+v", s)
		}
		if u := location(t, f.do(t, "GET", ret, c, nil)); u.Query().Get("code") == "" || !strings.HasPrefix(u.String(), rpCallback) {
			t.Errorf("no code: %s", u)
		}
		// The code's ID token says two factors (acr mfa).
		parts := strings.Split(f.signIn(t, c)["id_token"].(string), ".")
		var claims map[string]any
		if raw, err := base64.RawURLEncoding.DecodeString(parts[1]); err != nil || json.Unmarshal(raw, &claims) != nil || claims["acr"] != "mfa" {
			t.Errorf("id token acr: %v", claims["acr"])
		}
		// acr_values=mfa alone also requires UV.
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequireMFA: directory.Change[bool]{Set: true}})
		if _, opts := passkeyForm(t, body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL()), "", nil))); requiresUV(opts) {
			t.Error("wiki without require_mfa requires UV")
		}
		if _, opts := passkeyForm(t, body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL("acr_values", "mfa")), "", nil))); !requiresUV(opts) {
			t.Error("acr_values=mfa does not require UV")
		}
	})
}

// TestShortfallNotice is passkey-signin-mfa design.md Decision 4 and the step-up for a passkey
// session: /login says why a session without the password that falls short is asked to sign in.
func TestShortfallNotice(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		id := f.session(t, cookie).Session.ID
		set := func(amr, kinds string) {
			t.Helper()
			if err := gdb.Model(&auth.Session{}).Where("id = ?", id).Updates(map[string]any{"amr": amr, "passkeys": kinds}).Error; err != nil {
				t.Fatal(err)
			}
		}
		page := func(ret string) string {
			t.Helper()
			resp := f.do(t, "GET", "/login?return="+url.QueryEscape(ret), cookie, nil)
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %d", ret, resp.StatusCode)
			}
			return body(resp)
		}
		noNotice := func(what, b string) {
			t.Helper()
			if strings.Contains(b, "msg-notice") {
				t.Errorf("%s: notice: %s", what, b)
			}
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa"}})
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequireMFA: on()})
		wiki := authorizeURL()

		// A key without UV: the two-step text, the session kept.
		set("hwk", "key")
		if b := page(wiki); !strings.Contains(b, "This application"+shortUV) || !strings.Contains(b, "PIN or biometric."+setPIN) {
			t.Errorf("hwk key: %s", b)
		}
		if f.session(t, cookie) == nil {
			t.Error("session ended")
		}
		// The step-up with max_age sends it to /login with the target, which says the same.
		withAge := authorizeURL("max_age", "3600")
		u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(withAge), cookie, nil))
		if u.Path != "/login" || u.Query().Get("return") != withAge {
			t.Fatalf("step-up: %s", u)
		}
		b := body(f.do(t, "GET", u.RequestURI(), cookie, nil))
		if _, opts := passkeyForm(t, b); !strings.Contains(b, "This application"+shortUV) || !requiresUV(opts) {
			t.Errorf("after the step-up: %s", b)
		}
		// My profile: nothing governs it.
		noNotice("profile", page("/profile/"))
		// A session that meets wiki (after prompt=login): no notice.
		set("hwk mfa", "key-uv")
		noNotice("meeting", page(wiki))
		// A password session: no notice.
		set("pwd", "")
		noNotice("password", page(wiki))
		// key alone only with its PIN: still the two-step text.
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "second-factor", "", ""))
		set("hwk", "key")
		if b := page(wiki); !strings.Contains(b, "This application"+shortUV) {
			t.Errorf("key-uv sign-in, key second-factor: %s", b)
		}
		// A synced passkey that may not sign in even with UV: not accepted alone.
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("", "", "second-factor", ""))
		set("hwk mfa", "synced-uv")
		if b := page(wiki); !strings.Contains(b, "This application"+shortAlone) || strings.Contains(b, shortUV) {
			t.Errorf("synced-uv second-factor: %s", b)
		}
		// A failed post shows its error, not the notice.
		set("hwk", "key")
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		resp := f.do(t, "POST", "/login/passkey", cookie, url.Values{"state": {"x"}, "credential": {`{"id":"x"}`}, "return": {wiki}})
		if b := body(resp); resp.StatusCode != 401 || strings.Contains(b, shortUV) || !strings.Contains(b, msgPasskeyFailed+" This application"+twoStepHint) {
			t.Errorf("failed post: %d %s", resp.StatusCode, b)
		}
	})
}

// form posts v to host with the given cookies (name=value).
func (f *adminFixture) form(host, target string, v url.Values, cookies ...string) *http.Response {
	f.t.Helper()
	r := httptest.NewRequest("POST", "https://"+host+target, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		if name, value, ok := strings.Cut(c, "="); ok && value != "" {
			r.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Result()
}

// TestPasskeyAdminOneHost is passkey-signin-mfa's bug (b): the default requires a second factor
// and lets a security key sign in; a profile sign-in without UV reaches the admin app through one
// explained sign-in, a refusal there keeps the profile session, a sign-in there replaces it.
func TestPasskeyAdminOneHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		admin := f.login("admin")
		cur, err := f.a.Session(ctx, strings.TrimPrefix(admin, cookieName+"="))
		if err != nil || cur == nil {
			t.Fatal(err)
		}
		opts, state, err := f.a.BeginPasskeyRegistration(ctx, cur)
		if err != nil {
			t.Fatal(err)
		}
		k := authtest.NewSoftKey(t)
		if _, _, err := f.a.FinishPasskeyRegistration(ctx, cur, "Key", state, k.Register(opts, true)); err != nil {
			t.Fatal(err)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{RequireMFA: on()})
		get := func(target string, cookies ...string) *http.Response {
			t.Helper()
			return f.req("GET", baseHost, target, nil, cookies...)
		}
		gone := func(what, cookie string) {
			t.Helper()
			if c, _ := f.a.Session(ctx, strings.TrimPrefix(cookie, cookieName+"=")); c != nil {
				t.Errorf("%s: old session kept", what)
			}
		}
		// passkey signs in on /login?return=ret with or without UV and returns the response.
		passkey := func(ret string, uv bool, cookies ...string) *http.Response {
			t.Helper()
			state, opts := passkeyForm(t, body(get("/login?return="+url.QueryEscape(ret), cookies...)))
			return f.form(baseHost, "/login/passkey", url.Values{"state": {state}, "credential": {string(k.Assert(opts, uv))}, "return": {ret}}, cookies...)
		}
		profile := func(uv bool) string {
			t.Helper()
			resp := passkey("/profile/", uv)
			if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || sessionCookie(resp) == "" {
				t.Fatalf("profile sign-in (uv %v): %d %s", uv, resp.StatusCode, resp.Header.Get("Location"))
			}
			return cookieName + "=" + sessionCookie(resp)
		}

		// Profile sign-in without UV: My profile served, /admin/ through /login, explained.
		_, opts0 := passkeyForm(t, body(get("/login?return=/profile/")))
		if requiresUV(opts0) {
			t.Error("profile sign-in requires UV")
		}
		p1 := profile(false)
		if resp := get("/profile/", p1); resp.StatusCode != 200 {
			t.Errorf("profile: %d", resp.StatusCode)
		}
		if resp := get("/admin/", p1); resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?return=/admin/" {
			t.Fatalf("admin: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		b := body(get("/login?return=/admin/", p1))
		if _, opts := passkeyForm(t, b); !strings.Contains(b, "The administration"+shortUV) || !requiresUV(opts) ||
			!strings.Contains(b, `data-passkey-hint="The administration`+twoStepHint+`"`) {
			t.Errorf("login page: %s", b)
		}
		// Refused there: the profile session stays.
		if resp := passkey("/admin/", false, p1); resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("refused: %d", resp.StatusCode)
		}
		if resp := get("/profile/", p1); resp.StatusCode != 200 {
			t.Errorf("profile after the refusal: %d", resp.StatusCode)
		}
		// With UV there: the admin app, the old session gone.
		resp := passkey("/admin/", true, p1)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/admin/" || sessionCookie(resp) == "" {
			t.Fatalf("with UV: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := get("/admin/", cookieName+"="+sessionCookie(resp)); resp.StatusCode != 200 {
			t.Errorf("admin after UV: %d", resp.StatusCode)
		}
		gone("passkey", p1)

		// Password and the key as second factor instead: the old session gone too.
		p3 := profile(false)
		resp = f.form(baseHost, "/login", url.Values{"login": {"admin"}, "password": {testPassword}, "return": {"/admin/"}}, p3)
		pending, ok := cookieValue(resp, pendingCookie)
		if resp.StatusCode != 303 || !ok {
			t.Fatalf("password: %d", resp.StatusCode)
		}
		pc := pendingCookie + "=" + pending
		mstate, mopts := passkeyForm(t, body(get("/login/mfa", pc, p3)))
		resp = f.form(baseHost, "/login/mfa", url.Values{"method": {"passkey"}, "state": {mstate}, "credential": {string(k.Assert(mopts, false))}}, pc, p3)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/admin/" || sessionCookie(resp) == "" {
			t.Fatalf("second factor: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := get("/admin/", cookieName+"="+sessionCookie(resp)); resp.StatusCode != 200 {
			t.Errorf("admin after password and key: %d", resp.StatusCode)
		}
		gone("password", p3)

		// Profile sign-in with UV: the admin app directly.
		if resp := get("/admin/", profile(true)); resp.StatusCode != 200 {
			t.Errorf("admin after a UV profile sign-in: %d", resp.StatusCode)
		}
	})
}

// TestPasskeyAdminHost: on the separate admin host the sign-in page's notice and the step-up name
// the administration for the built-in admin client's request (passkey-signin-mfa design.md
// Decision 5).
func TestPasskeyAdminHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		ctx := context.Background()
		alice := f.login("alice")
		cur, err := f.a.Session(ctx, strings.TrimPrefix(alice, cookieName+"="))
		if err != nil || cur == nil {
			t.Fatal(err)
		}
		setup, err := f.a.BeginTOTP(ctx, cur)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.a.ConfirmTOTP(ctx, cur, setup.State, totpCode(t, setup.Secret, 0)); err != nil {
			t.Fatal(err)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{RequireMFA: on()})
		ret := "/oauth2/authorize?" + url.Values{"client_id": {oidc.AdminClientSlug}, "response_type": {"code"}, "scope": {"openid"}}.Encode()

		// The step-up of a password session.
		if b := body(f.req("GET", baseHost, "/login/mfa?return="+url.QueryEscape(ret), nil, alice)); !strings.Contains(b, "The administration requires two-step sign-in.") {
			t.Errorf("step-up: %s", b)
		}
		// The sign-in page for a key session without UV.
		if err := gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Updates(map[string]any{"amr": "hwk", "passkeys": "key"}).Error; err != nil {
			t.Fatal(err)
		}
		if b := body(f.req("GET", baseHost, "/login?return="+url.QueryEscape(ret), nil, alice)); !strings.Contains(b, "The administration"+shortUV) {
			t.Errorf("login: %s", b)
		}
	})
}

// TestPasskeyAdminHostFlow is passkey-signin-mfa's bug on the separate admin host: the admin
// host's sign-in goes through the built-in admin client's authorization request, whose /login
// requires user verification where the default requires a second factor; a key without it is
// refused there with no session, with it the admin app is reached without a second /login.
func TestPasskeyAdminHostFlow(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		ctx := context.Background()
		admin := f.login("admin")
		cur, err := f.a.Session(ctx, strings.TrimPrefix(admin, cookieName+"="))
		if err != nil || cur == nil {
			t.Fatal(err)
		}
		opts, state, err := f.a.BeginPasskeyRegistration(ctx, cur)
		if err != nil {
			t.Fatal(err)
		}
		k := authtest.NewSoftKey(t)
		if _, _, err := f.a.FinishPasskeyRegistration(ctx, cur, "Key", state, k.Register(opts, true)); err != nil {
			t.Fatal(err)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{RequireMFA: on()})

		// The admin host starts the flow; the base host has no session yet.
		resp := f.req("GET", adminHost, "/login?return=/admin/", nil)
		loc, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != 303 || loc.Host != baseHost || loc.Query().Get("client_id") != oidc.AdminClientSlug {
			t.Fatalf("start: %d %s", resp.StatusCode, loc)
		}
		name := adminFlowPrefix + loc.Query().Get("state")[:8]
		fv, ok := cookieValue(resp, name)
		if !ok {
			t.Fatal("no flow cookie")
		}
		flow := name + "=" + fv
		u := location(t, f.req("GET", baseHost, loc.RequestURI(), nil))
		ret := u.Query().Get("return")
		if u.Path != "/login" || authorizeClient(ret) != oidc.AdminClientSlug {
			t.Fatalf("authorize: %s", u)
		}
		page := body(f.req("GET", baseHost, u.RequestURI(), nil))
		pstate, popts := passkeyForm(t, page)
		if !requiresUV(popts) || !strings.Contains(page, `data-passkey-hint="The administration`+twoStepHint+`"`) {
			t.Errorf("login page: %s", page)
		}
		// Without UV: 401, no session, the two-step text naming the administration.
		resp = f.form(baseHost, "/login/passkey", url.Values{"state": {pstate}, "credential": {string(k.Assert(popts, false))}, "return": {ret}})
		b := body(resp)
		if resp.StatusCode != 401 || sessionCookie(resp) != "" || resp.Header.Get("Location") != "" ||
			!strings.Contains(b, msgPasskeyFailed+" The administration"+twoStepHint) {
			t.Errorf("without UV: %d %s", resp.StatusCode, b)
		}
		// With UV: the authorization request, the callback, the admin app.
		pstate, popts = passkeyForm(t, b)
		resp = f.form(baseHost, "/login/passkey", url.Values{"state": {pstate}, "credential": {string(k.Assert(popts, true))}, "return": {ret}})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != ret || c == "" {
			t.Fatalf("with UV: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp = f.req("GET", baseHost, ret, nil, cookieName+"="+c)
		cb, _ := url.Parse(resp.Header.Get("Location"))
		if resp.StatusCode != 303 || cb.Host != adminHost || cb.Query().Get("code") == "" {
			t.Fatalf("authorize after UV: %d %s", resp.StatusCode, cb)
		}
		resp = f.req("GET", adminHost, cb.RequestURI(), nil, flow)
		ac, ok := cookieValue(resp, adminCookie)
		if resp.StatusCode != 303 || !ok || resp.Header.Get("Location") != "/admin/" {
			t.Fatalf("callback: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := f.req("GET", adminHost, "/admin/", nil, adminCookie+"="+ac); resp.StatusCode != 200 {
			t.Errorf("admin app: %d", resp.StatusCode)
		}
	})
}

// TestPasskeyDemandOfPostedReturn: the demand is that of the return target posted with the answer
// (passkey-signin-mfa design.md Decision 1): options served for My profile (preferred), an answer
// without UV posted with wiki's request is refused, posted with My profile's accepted.
func TestPasskeyDemandOfPostedReturn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		k := f.addPasskey(t, f.login(t, "alice"))
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("sign-in", "sign-in", "", ""))
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa"}})
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequireMFA: on()})
		post := func(ret string) *http.Response {
			t.Helper()
			state, opts := passkeyForm(t, body(f.do(t, "GET", "/login?return=/profile/", "", nil)))
			if requiresUV(opts) {
				t.Fatal("profile options require UV")
			}
			return f.do(t, "POST", "/login/passkey", "", url.Values{"state": {state}, "credential": {string(k.Assert(opts, false))}, "return": {ret}})
		}
		if resp := post(authorizeURL()); resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("posted with wiki's request: %d", resp.StatusCode)
		}
		if resp := post("/profile/"); resp.StatusCode != 303 || sessionCookie(resp) == "" {
			t.Errorf("posted with My profile: %d", resp.StatusCode)
		}
	})
}
