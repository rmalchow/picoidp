package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestStepUpPages is passkey-matrix's "Step-up" and "Sign-in for authorization" through the
// pages: a password session of a client requiring a second factor is sent to /login/mfa,
// completes it with a code, keeps its sign-ins and its authentication time.
func TestStepUpPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		secret, _ := f.enrolTOTP(t, cookie)
		// A code-flow sign-in of wiki made in this session, before wiki demands more.
		rt, _ := f.signIn(t, cookie)["refresh_token"].(string)
		before := f.session(t, cookie).Session

		// crm requires a second factor; wiki does not.
		crm, _, err := f.dir.CreateClient(context.Background(), directory.System, directory.RootID, directory.ClientInput{
			Slug: "crm", Name: "CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddClientPrincipal(context.Background(), directory.System, crm.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		crmURL := func(extra ...string) string {
			return authorizeURL(append([]string{"client_id", "crm", "redirect_uri", "https://crm.example.org/cb"}, extra...)...)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa"}})
		setPolicy(t, f.dir, crm.ID, directory.PolicyPatch{RequireMFA: on()})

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
			!strings.Contains(page, `value="recovery"`) || strings.Contains(page, `href="/profile/security"`) ||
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
		s := f.session(t, next).Session
		if s.AMR != "pwd otp mfa" || !s.AuthTime.Equal(before.AuthTime) {
			t.Errorf("session: %+v", s)
		}
		if cur, _ := f.a.Session(context.Background(), cookie); cur != nil {
			t.Error("old session kept")
		}
		// The request, with max_age, now gets a code; wiki's earlier sign-in still refreshes.
		if code := location(t, f.do(t, "GET", ret, next, nil)).Query().Get("code"); code == "" {
			t.Error("no code after the step-up")
		}
		if resp, m := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {rt}}, f.secret); resp.StatusCode != 200 {
			t.Errorf("refresh after the step-up: %d %v", resp.StatusCode, m)
		}

		// The return target is taken under the return target rules.
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape("//evil.example/"), next, nil)); u.String() != "/profile/" {
			t.Errorf("open redirect: %s", u)
		}
		// Without a session, or without a return target: /login.
		for _, c := range []struct{ target, cookie string }{{"/login/mfa?return=/admin/", ""}, {"/login/mfa", next}} {
			if u := location(t, f.do(t, "GET", c.target, c.cookie, nil)); u.String() != "/login" {
				t.Errorf("%s: %s", c.target, u)
			}
		}
		// A session without the password: /login with the target.
		if err := gdb.Model(&auth.Session{}).Where("id = ?", f.session(t, next).Session.ID).Updates(map[string]any{"amr": "hwk mfa", "passkeys": "synced-uv"}).Error; err != nil {
			t.Fatal(err)
		}
		var lower directory.PolicyPatch
		lower.Passkeys[directory.KindSyncedUV] = directory.Change[string]{Set: true, Value: new("second-factor")}
		setPolicy(t, f.dir, directory.DefaultSettingsID, lower)
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(ret), next, nil)); u.Path != "/login" || u.Query().Get("return") != ret {
			t.Errorf("passkey alone: %s", u)
		}
	})
}

// TestStepUpNoFactor: the user has nothing that would meet the demand; the target says so.
func TestStepUpNoFactor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		bob := f.login(t, "bob")
		f.enrolTOTP(t, bob)
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_passkey"}})
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequirePasskey: on()})
		ret := authorizeURL()
		if u := location(t, f.do(t, "GET", "/login/mfa?return="+url.QueryEscape(ret), bob, nil)); u.RequestURI() != ret {
			t.Errorf("no factor: %s", u)
		}
		if b := body(f.do(t, "GET", ret, bob, nil)); !strings.Contains(b, "Team wiki requires a passkey.") {
			t.Errorf("target: %s", b)
		}
	})
}

// TestSecondFactorNone is passkey-matrix design.md Decision 15: a pending sign-in whose factors
// the passkey uses accept none of says so and offers only the way out.
func TestSecondFactorNone(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		bob := f.login(t, "bob")
		f.addPasskey(t, bob)
		if err := gdb.Table("recovery_codes").Where("1 = 1").Delete(nil).Error; err != nil {
			t.Fatal(err)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("none", "none", "", ""))
		p := cookieOf(f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {"/profile/"}}), pendingCookie)
		if p == nil {
			t.Fatal("no pending sign-in")
		}
		resp := f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})
		b := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "None of your second factors is accepted here.") || strings.Contains(b, "<form") ||
			!strings.Contains(b, `href="/login">Cancel</a>`) {
			t.Errorf("none: %d %s", resp.StatusCode, b)
		}
	})
}

// TestProfileFirstFactor is passkey-matrix design.md Decision 5: a session whose first factor
// counts only under a client's looser passkey uses is no session for My profile, and is kept.
func TestProfileFirstFactor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		id := f.session(t, cookie).Session.ID
		if err := gdb.Model(&auth.Session{}).Where("id = ?", id).Updates(map[string]any{"amr": "hwk", "passkeys": "key"}).Error; err != nil {
			t.Fatal(err)
		}
		if u := location(t, f.do(t, "GET", "/profile/security", cookie, nil)); u.String() != "/login?return=/profile/security" {
			t.Errorf("profile: %s", u)
		}
		if resp := f.do(t, "GET", "/api/me", cookie, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("api: %d", resp.StatusCode)
		}
		if f.session(t, cookie) == nil {
			t.Error("session ended")
		}
		// Where the default lets the key sign in, the profile takes it.
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("", "sign-in", "", ""))
		if resp := f.do(t, "GET", "/api/me", cookie, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("api, default accepting: %d", resp.StatusCode)
		}
	})
}

// TestPasskeysOffAPI is passkey-matrix design.md Decision 14 in the profile API.
func TestPasskeysOffAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		setPolicy(t, f.dir, directory.DefaultSettingsID, uses("none", "none", "none", "none"))
		resp := f.do(t, "POST", "/api/me/mfa/passkeys/options", cookie, nil)
		if b := body(resp); resp.StatusCode != http.StatusConflict || !strings.Contains(b, `"error":"passkeys_off"`) {
			t.Errorf("options: %d %s", resp.StatusCode, b)
		}
	})
}
