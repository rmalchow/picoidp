package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// deviceStart asks for a device authorization of the public client kubectl and returns the answer.
func (f *oidcFixture) deviceStart(t *testing.T) map[string]any {
	t.Helper()
	resp := f.do(t, "POST", "/oauth2/device_authorization", "", url.Values{"client_id": {"kubectl"}, "scope": {"openid profile offline_access"}})
	m := map[string]any{}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	if resp.StatusCode != 200 {
		t.Fatalf("device authorization: %d %v", resp.StatusCode, m)
	}
	return m
}

// TestDevicePages: /device prefilled without a look-up, its answers and cookie, the confirmation
// bound to the browser that entered the code, the sign-in for the client in between, the page's
// band and form, and the picker after each post (device-code design.md Decisions 6, 13).
func TestDevicePages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		kc, _, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
			Slug: "kubectl", Name: "kubectl", GrantTypes: []string{directory.GrantDeviceCode, directory.GrantRefreshToken}})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddClientPrincipal(ctx, directory.System, kc.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		m := f.deviceStart(t)
		userCode := m["user_code"].(string)

		// GET /device: prefilled, the script allowed, no band, nothing looked up or counted.
		resp := f.do(t, "GET", "/device?user_code="+url.QueryEscape(strings.ToLower(userCode)), "", nil)
		b := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, `value="`+userCode[:4]+`"`) || !strings.Contains(b, `value="`+userCode[5:]+`"`) ||
			!strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") || strings.Contains(b, "client-band") {
			t.Errorf("GET /device: %d %s\n%s", resp.StatusCode, resp.Header.Get("Content-Security-Policy"), b)
		}
		var bound int64
		_ = gdb.Table("device_authorizations").Where("browser_hash IS NOT NULL").Count(&bound).Error
		if bound != 0 {
			t.Error("GET /device bound a row")
		}

		post := func(code string, cookies []*http.Cookie, hdr ...string) *http.Response {
			first, last, _ := strings.Cut(code, "-")
			return f.send(t, "POST", "/device", url.Values{"code": {first, last}}, cookies, hdr...)
		}
		// Malformed: 400; wrong: 401, the same for any wrong code.
		if resp := post("KDRT-WQP", nil); resp.StatusCode != 400 || !strings.Contains(body(resp), "A device code is 8 letters") {
			t.Errorf("malformed: %d", resp.StatusCode)
		}
		resp = post("BBBB-BBBB", nil)
		wrong := body(resp)
		if resp.StatusCode != 401 || !strings.Contains(wrong, "That code was not accepted") || cookieOf(resp, deviceCookie) != nil {
			t.Errorf("wrong: %d", resp.StatusCode)
		}
		if p := picker(wrong); !strings.Contains(p, `href="/device?lang=de"`) {
			t.Errorf("picker after POST /device: %s", p)
		}
		// Cross-site: refused before anything.
		if resp := post(userCode, nil, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != http.StatusForbidden {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}

		// Right: the cookie, and the confirmation by id.
		resp = post(strings.ToLower(userCode), nil)
		dev := cookieOf(resp, deviceCookie)
		target := location(t, resp)
		if dev == nil || !dev.Secure || !dev.HttpOnly || dev.Path != "/" || dev.SameSite != http.SameSiteLaxMode || dev.MaxAge != 600 || len(dev.Value) != 43 ||
			target.Path != "/device/confirm" {
			t.Fatalf("right code: %+v %v", dev, target)
		}
		id := uuid.MustParse(target.Query().Get("id"))
		ret := oidc.DeviceTarget(id)

		// Another browser with the confirmation's address: back to the empty entry page.
		if u := location(t, f.do(t, "GET", ret, "", nil)); u.String() != "/device" {
			t.Errorf("forwarded: %v", u)
		}
		// The binding browser, no session for kubectl: sign in for it, back to the confirmation.
		u := location(t, f.send(t, "GET", ret, nil, []*http.Cookie{dev}))
		if u.Path != "/login" || u.Query().Get("return") != ret {
			t.Fatalf("sign-in: %v", u)
		}
		// The sign-in page is kubectl's: its band.
		if b := body(f.do(t, "GET", "/login?return="+url.QueryEscape(ret), "", nil)); !strings.Contains(b, "Signing in to kubectl") {
			t.Errorf("sign-in page without the band:\n%s", b)
		}
		cookie := f.loginFor(t, "alice", ret, "")
		if f.sessionFor(t, cookie, kc.ID.String()) == nil {
			t.Fatal("the session made is not kubectl's")
		}
		browser := []*http.Cookie{dev, {Name: cookieName, Value: cookie}}
		resp = f.send(t, "GET", ret, nil, browser)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "Sign in to kubectl on a device?") || !strings.Contains(b, "Only allow this if you started it yourself") ||
			!strings.Contains(b, "Signing in to kubectl") || !strings.Contains(b, `href="/logout?return=`+url.QueryEscape(ret)) {
			t.Fatalf("confirmation: %d\n%s", resp.StatusCode, b)
		}
		sess := f.sessionFor(t, cookie, kc.ID.String()).Session.ID.String()
		form := url.Values{"id": {id.String()}, "session": {sess}, "scope": {"openid profile offline_access"}, "csrf": {csrfToken(cookie)}, "answer": {"allow"}}
		// A stale form token of the same session: back to the page.
		stale := url.Values{}
		for k, v := range form {
			stale[k] = v
		}
		stale.Set("csrf", "stale")
		if u := location(t, f.send(t, "POST", "/device/confirm", stale, browser)); u.String() != ret {
			t.Errorf("stale token: %v", u)
		}
		// Another session shown: 403.
		other := url.Values{}
		for k, v := range form {
			other[k] = v
		}
		other.Set("session", uuid.NewString())
		if resp := f.send(t, "POST", "/device/confirm", other, browser); resp.StatusCode != http.StatusForbidden {
			t.Errorf("other session: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/device/confirm", form, browser)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "Your device is signed in") || !strings.Contains(picker(b), `href="/device?lang=de"`) {
			t.Errorf("allowed: %d\n%s", resp.StatusCode, b)
		}
		if !strings.Contains(b, `class="mark"`) || strings.Contains(b, `<a class="button" href="/">`) {
			t.Errorf("allowed page is not a finished result: %s", b)
		}

		// A second code entered in the same browser keeps its cookie's value.
		m = f.deviceStart(t)
		resp = post(m["user_code"].(string), []*http.Cookie{dev})
		if c := cookieOf(resp, deviceCookie); c == nil || c.Value != dev.Value {
			t.Errorf("cookie not kept: %+v", c)
		}
		// The page answering a refused POST of an undecided confirmation keeps its address in the picker.
		ret2 := location(t, resp).String()
		id2 := strings.TrimPrefix(ret2, "/device/confirm?id=")
		if p := picker(body(f.send(t, "POST", "/device/confirm", url.Values{"id": {id2}, "session": {uuid.NewString()}}, browser))); !strings.Contains(p, `href="/device/confirm?id=`+id2+`&amp;lang=de"`) {
			t.Errorf("picker of an undecided confirmation: %s", p)
		}
		// Deny: cancelled.
		resp = f.send(t, "POST", "/device/confirm", url.Values{"id": {id2}, "session": {sess}, "csrf": {csrfToken(cookie)}, "answer": {"deny"}}, browser)
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, "Your device was not signed in") || strings.Contains(b, `<a class="button" href="/">`) {
			t.Errorf("denied: %d\n%s", resp.StatusCode, b)
		}

		// Throttled after the free entries: 429.
		var last *http.Response
		for range 7 {
			last = post("BBBB-CCCC", nil)
		}
		if last.StatusCode != http.StatusTooManyRequests || last.Header.Get("Retry-After") == "" {
			t.Errorf("throttle: %d", last.StatusCode)
		}

		// A device target as a return target: kubectl's session, sign-out carries it.
		if got := (&view{Return: ret}).SignOutURL(); got != "/logout?return="+url.QueryEscape(ret) {
			t.Errorf("SignOutURL: %q", got)
		}
	})
}
