package web

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// tab is a browser with a cookie jar over the fixture's handler, and the key remember.js keeps in
// its IndexedDB.
type tab struct {
	t   *testing.T
	f   *oidcFixture
	jar map[string]*http.Cookie
	key *ecdsa.PrivateKey
	// device is the device value remember.js computes on this machine; send adds it to every post
	// that does not name one (known-browser).
	device string
}

// tabDevice is the device value of a test browser: SHA-256, base64url, of 8|Linux|AMD Radeon 780M|Europe/Berlin.
const tabDevice = "_u1T3qpLBTN4AuJ9OB8jEEZaGLo8rhQcOcxFqMGOlm8"

func (f *oidcFixture) browser(t *testing.T) *tab {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &tab{t: t, f: f, jar: map[string]*http.Cookie{}, key: k, device: tabDevice}
}

func (b *tab) send(method, target string, form url.Values, hdr ...string) *http.Response {
	b.t.Helper()
	var r *http.Request
	if form != nil && method == "POST" {
		if _, named := form["device"]; !named {
			form.Set("device", b.device)
		}
	}
	if form != nil {
		r = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	for _, c := range b.jar {
		r.AddCookie(c)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	b.f.mux.ServeHTTP(w, r)
	resp := w.Result()
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(b.jar, c.Name)
		} else {
			b.jar[c.Name] = c
		}
	}
	return resp
}

func (b *tab) value(name string) string {
	if c := b.jar[name]; c != nil {
		return c.Value
	}
	return ""
}

// restart is the browser closed and opened again: the session cookies go, the persistent
// remembered cookie and the key stay.
func (b *tab) restart() {
	for n, c := range b.jar {
		if c.MaxAge == 0 {
			delete(b.jar, n)
		}
	}
}

func (b *tab) spki() string {
	der, err := x509.MarshalPKIXPublicKey(&b.key.PublicKey)
	if err != nil {
		b.t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(der)
}

func (b *tab) sign(challenge, id string) string {
	sum := sha256.Sum256([]byte(challenge + ":" + strings.ToLower(id)))
	r, s, err := ecdsa.Sign(rand.Reader, b.key, sum[:])
	if err != nil {
		b.t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return base64.RawURLEncoding.EncodeToString(sig)
}

// remember signs name in with "Remember me" ticked for ret.
func (b *tab) remember(name, ret string) {
	b.t.Helper()
	resp := b.send("POST", "/login", url.Values{"login": {name}, "password": {testPassword}, "return": {ret},
		"remember": {"1"}, "remember_key": {b.spki()}})
	rc := cookieOf(resp, rememberCookieName)
	if resp.StatusCode != 303 || b.value(cookieName) == "" || rc == nil || rc.MaxAge != 2592000 || rc.SameSite != http.SameSiteLaxMode ||
		!rc.Secure || !rc.HttpOnly || rc.Path != "/" {
		b.t.Fatalf("remember %s: %d %+v", name, resp.StatusCode, rc)
	}
}

var (
	reChallenge = regexp.MustCompile(`name="challenge" value="([^"]+)"`)
	reID        = regexp.MustCompile(`data-id="([^"]+)"`)
	reContinue  = regexp.MustCompile(`action="/login/continue">\s*<input type="hidden" name="return" value="[^"]*">\s*<input type="hidden" name="csrf" value="([^"]+)"`)
	reForget    = regexp.MustCompile(`action="/login/forget">\s*<input type="hidden" name="return" value="[^"]*">\s*<input type="hidden" name="csrf" value="([^"]+)"`)
)

func match(t *testing.T, re *regexp.Regexp, page string) string {
	t.Helper()
	m := re.FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("%s not in\n%s", re, page)
	}
	return html.UnescapeString(m[1])
}

// resumePage follows /login for ret to the resume page and returns its challenge and id.
func (b *tab) resumePage(ret string) (string, string) {
	b.t.Helper()
	u := location(b.t, b.send("GET", "/login?return="+url.QueryEscape(ret), nil))
	if u.Path != "/login/resume" || u.Query().Get("return") != ret {
		b.t.Fatalf("/login: %s", u)
	}
	resp := b.send("GET", u.String(), nil)
	page := body(resp)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != cspScripts || !strings.Contains(page, "data-resume") ||
		!strings.Contains(page, `<script src="/static/remember.js" defer></script>`) || strings.Contains(page, "data-manual") {
		b.t.Fatalf("resume page: %d %s", resp.StatusCode, page)
	}
	return match(b.t, reChallenge, page), match(b.t, reID, page)
}

func (f *oidcFixture) rememberedRows(t *testing.T) int64 {
	t.Helper()
	var n int64
	if err := f.gdb.Table("remembered_sign_ins").Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *oidcFixture) events(t *testing.T, action string) []directory.AuditEvent {
	t.Helper()
	var evs []directory.AuditEvent
	if err := f.gdb.Where("action = ?", action).Order("id").Find(&evs).Error; err != nil {
		t.Fatal(err)
	}
	return evs
}

// TestRememberSilentResume: "Remember me" for My profile, the browser restarted, wiki's request
// resumes silently and ends in a code whose ID token carries the remembered auth_time; prompt=none
// still answers login_required, prompt=login is forced (remember-me tasks 3.3, 4.9).
func TestRememberSilentResume(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := f.browser(t)
		page := body(b.send("GET", "/login?return=%2Fprofile%2F", nil))
		if !strings.Contains(page, `<label class="remember" hidden><input type="checkbox" name="remember" value="1"> <span>Remember me</span></label>`) ||
			!strings.Contains(page, `<script src="/static/remember.js" defer></script>`) {
			t.Fatalf("box: %s", page)
		}
		b.remember("alice", "/profile/")
		remembered := b.value(rememberCookieName)
		var row auth.Remembered
		if err := gdb.Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		b.restart()

		// prompt=none: login_required, whatever the remembered cookie; no challenge issued.
		if u := location(t, b.send("GET", authorizeURL("prompt", "none"), nil)); u.Query().Get("error") != "login_required" {
			t.Errorf("prompt=none: %s", u)
		}
		// No session: /login, the sign-in page decides; no challenge yet.
		u := location(t, b.send("GET", authorizeURL(), nil))
		ret := u.Query().Get("return")
		var open int64
		gdb.Table("remember_challenges").Count(&open)
		if u.Path != "/login" || u.Query().Has("prompt") || open != 0 {
			t.Fatalf("authorize: %s, %d challenges", u, open)
		}
		challenge, id := b.resumePage(ret)
		if id != row.ID.String() {
			t.Errorf("data-id %s, row %s", id, row.ID)
		}
		resp := b.send("POST", "/login/resume", url.Values{"return": {ret}, "challenge": {challenge}, "signature": {b.sign(challenge, strings.ToUpper(id))}})
		if u := location(t, resp); u.String() != ret {
			t.Fatalf("resumed: %s", u)
		}
		rc := cookieOf(resp, rememberCookieName)
		if rc == nil || rc.Value != remembered || rc.MaxAge != 2592000 || b.value(cookieName) == "" {
			t.Errorf("renewal: %+v", rc)
		}
		m := f.signIn(t, b.value(cookieName))
		claims := idClaims(t, m["id_token"].(string))
		if int64(claims["auth_time"].(float64)) != row.AuthTime.Unix() {
			t.Errorf("auth_time %v, remembered %v", claims["auth_time"], row.AuthTime.Unix())
		}
		if len(f.events(t, "remember.resume")) != 1 {
			t.Error("no remember.resume")
		}

		// prompt=login: forced, no card, no resume.
		u = location(t, b.send("GET", authorizeURL("prompt", "login"), nil))
		if u.Path != "/login" || u.Query().Get("prompt") != "login" || strings.Contains(u.Query().Get("return"), "prompt") {
			t.Fatalf("prompt=login: %s", u)
		}
		page = body(b.send("GET", u.String(), nil))
		if strings.Contains(page, "/login/continue") || !strings.Contains(page, `<input type="hidden" name="prompt" value="login">`) {
			t.Errorf("forced page: %s", page)
		}
		// Unforced max_age without a session keeps max_age in the return target.
		other := f.browser(t)
		if u := location(t, other.send("GET", authorizeURL("max_age", "3600"), nil)); !strings.Contains(u.Query().Get("return"), "max_age=3600") || u.Query().Has("prompt") {
			t.Errorf("unforced max_age: %s", u)
		}
	})
}

func idClaims(t *testing.T, jwt string) map[string]any {
	t.Helper()
	parts := strings.Split(jwt, ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestRememberCard: the card where the resume is not automatic (noresume=1, another user's
// session, the admin app), Continue past it, the step-up for an own session, × ending the
// browser's sessions and grants, tokens required (remember-me tasks 4.9).
func TestRememberCard(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		profile := "/profile/"

		// An own session for the target: GET /login/resume goes to the step-up; /login shows the card.
		if u := location(t, b.send("GET", "/login/resume?return=%2Fprofile%2F", nil)); u.String() != "/login/mfa?return=%2Fprofile%2F" {
			t.Errorf("own session: %s", u)
		}
		resp := b.send("GET", "/login?return=%2Fprofile%2F", nil)
		if page := body(resp); resp.StatusCode != 200 || !strings.Contains(page, `aria-label="Continue as alice"`) ||
			!strings.Contains(page, `aria-label="Forget alice on this browser"`) {
			t.Fatalf("card: %d %s", resp.StatusCode, page)
		}
		// Sign-out lands with noresume=1 and shows the card.
		if u := location(t, b.send("POST", "/logout", url.Values{"csrf": {csrfToken(b.value(cookieName))}})); u.String() != "/login?noresume=1" {
			t.Errorf("sign-out: %s", u)
		}
		page := body(b.send("GET", "/login?noresume=1&return=%2Fprofile%2F", nil))
		if !strings.Contains(page, `aria-label="Continue as alice"`) {
			t.Errorf("noresume page: %s", page)
		}
		// The card is the page: no name field, no passkey button; "Use a different account" is the
		// name page without the card, and a failed name there keeps the form.
		other := "/login?noresume=1&amp;other=1&amp;return=%2Fprofile%2F"
		if strings.Contains(page, `name="login"`) || strings.Contains(page, `action="/login/passkey"`) ||
			!strings.Contains(page, `href="`+other+`">Use a different account</a>`) {
			t.Errorf("card page: %s", page)
		}
		page = body(b.send("GET", "/login?noresume=1&other=1&return=%2Fprofile%2F", nil))
		if strings.Contains(page, `aria-label="Continue as alice"`) || !strings.Contains(page, `name="login"`) {
			t.Errorf("other account page: %s", page)
		}
		if strings.Contains(body(b.send("GET", "/login?other=1&return=%2Fprofile%2F", nil)), "data-resume") {
			t.Error("other=1 resumed")
		}
		// The admin app: the card, never the resume.
		admin := "/oauth2/authorize?client_id=" + oidc.AdminClientSlug + "&response_type=code"
		if resp := b.send("GET", "/login?return="+url.QueryEscape(admin), nil); resp.StatusCode != 200 {
			t.Errorf("admin app: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		// bob's session in the browser: GET /login/resume refuses, Continue goes past.
		b.send("POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {profile}})
		if u := location(t, b.send("GET", "/login/resume?return=%2Fprofile%2F", nil)); u.String() != "/login?noresume=1&return=%2Fprofile%2F" {
			t.Errorf("bob's session: %s", u)
		}
		page = body(b.send("GET", "/login?return=%2Fprofile%2F", nil))
		token := match(t, reContinue, page)
		if resp := b.send("POST", "/login/continue", url.Values{"return": {profile}}); resp.StatusCode != 403 {
			t.Errorf("Continue without token: %d", resp.StatusCode)
		}
		resp = b.send("POST", "/login/continue", url.Values{"return": {profile}, "csrf": {token}})
		page = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(page, "data-resume") {
			t.Fatalf("Continue: %d %s", resp.StatusCode, page)
		}
		challenge, id := match(t, reChallenge, page), match(t, reID, page)
		if u := location(t, b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}})); u.String() != profile {
			t.Fatalf("explicit resume: %s", u)
		}
		if f.userOf(t, b.value(cookieName)).Username != "alice" {
			t.Error("the browser is not alice's")
		}
		// The token stays valid after a renewal; ×: alice's sessions and the cookies go.
		b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {authorizeURL()}})
		cookie := b.value(cookieName)
		f.signIn(t, cookie)
		page = body(b.send("GET", "/login?noresume=1&return=%2Fprofile%2F", nil))
		if resp := b.send("POST", "/login/forget", url.Values{"return": {profile}}); resp.StatusCode != 403 {
			t.Errorf("× without token: %d", resp.StatusCode)
		}
		if resp := b.send("POST", "/login/forget", url.Values{"return": {profile}, "csrf": {match(t, reForget, page)}}, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site ×: %d", resp.StatusCode)
		}
		resp = b.send("POST", "/login/forget", url.Values{"return": {profile}, "csrf": {match(t, reForget, page)}})
		if u := location(t, resp); u.String() != "/login?noresume=1&return=%2Fprofile%2F" || b.value(rememberCookieName) != "" ||
			f.holds(t, cookie, auth.AppProfile) || f.holds(t, cookie, f.wiki.ID.String()) || f.rememberedRows(t) != 0 {
			t.Errorf("×: %s, remembered %q", u, b.value(rememberCookieName))
		}
		if evs := f.events(t, "remember.forget"); len(evs) != 1 || !strings.Contains(evs[0].Detail, `"via":"page"`) {
			t.Errorf("forget events: %+v", evs)
		}
		if page := body(b.send("GET", "/login?return=%2Fprofile%2F", nil)); strings.Contains(page, "/login/continue") {
			t.Error("card after ×")
		}
	})
}

// TestRememberRefused: no script (empty signature) keeps the row; nokey and a bad signature end it,
// and lead to the password page; a stale challenge leads to the manual page; a foreign return
// target is never followed; a cross-site post is refused (remember-me tasks 4.9).
func TestRememberRefused(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		b.restart()
		profile := "/profile/"

		challenge, _ := b.resumePage(profile)
		if resp := b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}}, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site resume: %d", resp.StatusCode)
		}
		// No script: the password page, the row kept.
		if u := location(t, b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {""}})); u.Path != "/login/password" ||
			f.rememberedRows(t) != 1 || b.value(rememberCookieName) == "" {
			t.Errorf("no script: %s", u)
		}
		// Stale (the challenge used): a fresh one, waiting for the button.
		u := location(t, b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {"x"}}))
		if u.Path != "/login/resume" || u.Query().Get("retry") != "1" {
			t.Fatalf("stale: %s", u)
		}
		if page := body(b.send("GET", u.String(), nil)); !strings.Contains(page, "data-manual") {
			t.Errorf("manual page: %s", page)
		}
		// A foreign return target: taken under the rules first, never followed.
		challenge, id := b.resumePage(profile)
		resp := b.send("POST", "/login/resume", url.Values{"return": {"https://evil.example/"}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}})
		if loc := resp.Header.Get("Location"); strings.Contains(loc, "evil") {
			t.Errorf("foreign target followed: %s", loc)
		}
		b.restart()
		// nokey (the cookie copied into a browser without the key): the row ends.
		for _, sig := range []string{"nokey", "bad"} {
			if f.rememberedRows(t) == 0 {
				b.remember("alice", profile)
				b.restart()
			}
			challenge, id := b.resumePage(profile)
			if sig == "bad" {
				sig = f.browser(t).sign(challenge, id)
			}
			resp := b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {sig}})
			if u := location(t, resp); u.Path != "/login/password" || f.rememberedRows(t) != 0 || b.value(rememberCookieName) != "" {
				t.Errorf("%.5s: %s, %d rows", sig, u, f.rememberedRows(t))
			}
		}
		if evs := f.events(t, "remember.forget"); len(evs) != 2 || !strings.Contains(evs[0].Detail, `"via":"signature"`) {
			t.Errorf("forget events: %+v", evs)
		}
		// An unopenable remembered cookie: the plain sign-in page, the cookie cleared.
		b.jar[rememberCookieName] = &http.Cookie{Name: rememberCookieName, Value: "forged"}
		resp = b.send("GET", "/login?return=%2Fprofile%2F", nil)
		if resp.StatusCode != 200 || strings.Contains(body(resp), "/login/continue") || b.value(rememberCookieName) != "" {
			t.Errorf("forged cookie: %d", resp.StatusCode)
		}
	})
}

// TestRememberProfileAPI: GET /api/me/remembered lists the user's entries, this browser's marked;
// DELETE of another's ends that one, of this browser's ends its sessions too (remember-me tasks 4.8).
func TestRememberProfileAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		other := f.browser(t)
		other.remember("alice", "/profile/")
		b := f.browser(t)
		b.remember("alice", "/profile/")
		cookie := b.value(cookieName)
		resp := b.send("GET", "/api/me/remembered", nil)
		var list []struct {
			ID          uuid.UUID `json:"id"`
			ThisBrowser bool      `json:"this_browser"`
			ExpiresAt   time.Time `json:"expires_at"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&list); err != nil || len(list) != 2 {
			t.Fatalf("list: %d %v %+v", resp.StatusCode, err, list)
		}
		var mine, theirs uuid.UUID
		for _, e := range list {
			if e.ThisBrowser {
				mine = e.ID
			} else {
				theirs = e.ID
			}
		}
		if mine == uuid.Nil || theirs == uuid.Nil {
			t.Fatalf("this_browser: %+v", list)
		}
		var hdr []string
		if resp := b.send("DELETE", "/api/me/remembered/"+uuid.NewString(), nil, hdr...); resp.StatusCode != 204 || f.rememberedRows(t) != 2 {
			t.Errorf("foreign id: %d", resp.StatusCode)
		}
		if resp := b.send("DELETE", "/api/me/remembered/"+theirs.String(), nil, hdr...); resp.StatusCode != 204 || f.rememberedRows(t) != 1 ||
			!f.holds(t, cookie, auth.AppProfile) {
			t.Errorf("another browser's: %d", resp.StatusCode)
		}
		resp = b.send("DELETE", "/api/me/remembered/"+mine.String(), nil, hdr...)
		if resp.StatusCode != 204 || f.rememberedRows(t) != 0 || f.holds(t, cookie, auth.AppProfile) || b.value(rememberCookieName) != "" {
			t.Errorf("this browser's: %d", resp.StatusCode)
		}
		if evs := f.events(t, "remember.forget"); len(evs) != 2 || !strings.Contains(evs[1].Detail, `"via":"profile"`) {
			t.Errorf("forget events: %+v", evs)
		}
	})
}

// expireFlow replaces the browser's flow cookie with the same flow, expired.
func (b *tab) expireFlow() {
	b.t.Helper()
	c := b.jar[signInCookie]
	if c == nil {
		b.t.Fatal("no flow cookie")
	}
	var v map[string]json.RawMessage
	if err := testKeys.OpenStale("signin-flow", c.Value, &v); err != nil {
		b.t.Fatal(err)
	}
	old, err := testKeys.Seal("signin-flow", v, -time.Minute)
	if err != nil {
		b.t.Fatal(err)
	}
	b.jar[signInCookie] = &http.Cookie{Name: signInCookie, Value: old}
}

// TestRememberFlowEnded: a flow that expires sends the browser back to the first page with
// noresume=1, and prompt=login for a forced one, never into a silent resume (review M1).
func TestRememberFlowEnded(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := f.browser(t)
		b.remember("alice", "/profile/")
		b.restart()
		// A forced sign-in for wiki: the chip back keeps it forced; expired, the flow lands forced.
		u := location(t, b.send("GET", authorizeURL("prompt", "login"), nil))
		ret := u.Query().Get("return")
		resp := b.send("POST", "/login", url.Values{"login": {"alice"}, "prompt": {"login"}, "return": {ret}})
		next := resp.Header.Get("Location")
		page := body(b.send("GET", next, nil))
		if !strings.Contains(page, `href="/login?noresume=1&amp;prompt=login&amp;return=`) {
			t.Errorf("forced chip: %s", page)
		}
		b.expireFlow()
		u = location(t, b.send("POST", "/login/password", url.Values{"password": {testPassword}, "return": {ret}}))
		if u.Path != "/login" || u.Query().Get("noresume") != "1" || u.Query().Get("prompt") != "login" || u.Query().Get("return") != ret {
			t.Fatalf("forced flow expired: %s", u)
		}
		if resp := b.send("GET", u.String(), nil); resp.StatusCode != 200 || strings.Contains(body(resp), "/login/continue") {
			t.Errorf("forced landing: %d", resp.StatusCode)
		}
		// "Forgot your password?" of an expired flow: the same landing.
		b.send("POST", "/login", url.Values{"login": {"alice"}, "prompt": {"login"}, "return": {ret}})
		b.expireFlow()
		if u := location(t, b.send("POST", "/login/forgot", url.Values{"return": {ret}})); u.Query().Get("noresume") != "1" || u.Query().Get("prompt") != "login" {
			t.Errorf("forgot with an expired flow: %s", u)
		}

		// bob remembered; alice signs in as herself, her flow expires: no resume as bob.
		c := f.browser(t)
		c.remember("bob", "/profile/")
		c.restart()
		c.send("POST", "/login", url.Values{"login": {"alice"}, "return": {"/profile/"}})
		c.expireFlow()
		u = location(t, c.send("POST", "/login/password", url.Values{"password": {testPassword}, "return": {"/profile/"}}))
		if u.Query().Get("noresume") != "1" || u.Query().Has("prompt") {
			t.Fatalf("alice's flow expired: %s", u)
		}
		resp = c.send("GET", u.String(), nil)
		if resp.StatusCode != 200 || !strings.Contains(body(resp), `aria-label="Continue as bob"`) || c.value(cookieName) != "" {
			t.Errorf("landing after alice's flow: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
	})
}

// TestRememberMoreFlows: a user without a password (carl) is remembered from the new-password page;
// the flow cookie is as long for a name that exists as for one that does not, with the choice; an
// unverified email's Continue leads to the password page.
func TestRememberMoreFlows(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		carl, err := f.dir.CreateUser(context.Background(), directory.System, directory.RootID, directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		b := f.browser(t)
		resp := b.send("POST", "/login", url.Values{"login": {"carl"}, "return": {"/profile/"}, "remember": {"1"}, "remember_key": {b.spki()}})
		if loc := resp.Header.Get("Location"); !strings.HasPrefix(loc, "/login/code") {
			t.Fatalf("carl: %s", loc)
		}
		sent := f.mail.sent
		resp = b.send("POST", "/login/code", url.Values{"code": {field(sent[len(sent)-1], "Code")}})
		if loc := resp.Header.Get("Location"); loc != "/login/password-new" {
			t.Fatalf("code: %s", loc)
		}
		page := body(b.send("GET", "/login/password-new", nil))
		if !strings.Contains(page, `name="remember" value="1" checked`) {
			t.Errorf("box not ticked on password-new: %s", page)
		}
		resp = b.send("POST", "/login/password-new", url.Values{"new": {"carl-Pw-0123"}, "repeat": {"carl-Pw-0123"}, "remember": {"1"}})
		if cookieOf(resp, rememberCookieName) == nil || f.rememberedRows(t) != 1 {
			t.Errorf("carl not remembered: %s", resp.Header.Get("Location"))
		}
		var row auth.Remembered
		if err := gdb.Where("user_id = ?", carl.ID).Take(&row).Error; err != nil || row.Factors != "password" {
			t.Errorf("carl's row: %+v %v", row, err)
		}

		// Flow cookies of equal length, with the choice and a key.
		lengths := map[string]int{}
		for _, name := range []string{"alice", "nobody-at-all"} {
			c := f.browser(t)
			r := c.send("POST", "/login", url.Values{"login": {name}, "return": {"/profile/"}, "remember": {"1"}, "remember_key": {b.spki()}})
			lengths[name] = len(cookieOf(r, signInCookie).Value)
		}
		if lengths["alice"] != lengths["nobody-at-all"] {
			t.Errorf("flow cookie lengths: %v", lengths)
		}

		// Unverified email: the card, Continue leads to the password page, the row kept.
		a := f.browser(t)
		a.remember("alice", "/profile/")
		a.restart()
		gdb.Table("directory_objects").Where("id = ?", f.users["alice"].ID).Update("email_verified", false)
		page = body(a.send("GET", "/login?return=%2Fprofile%2F", nil))
		resp = a.send("POST", "/login/continue", url.Values{"return": {"/profile/"}, "csrf": {match(t, reContinue, page)}})
		if loc := resp.Header.Get("Location"); !strings.HasPrefix(loc, "/login/password") || a.value(rememberCookieName) == "" {
			t.Errorf("unverified Continue: %d %s", resp.StatusCode, loc)
		}
	})
}

// TestRememberMismatch: a resume signed by the browser key but posting another device value ends
// the remembered sign-in, clears its cookie and leads to the password page with the name; the
// device value posted by the box's page is what the row is made with (known-browser).
func TestRememberMismatch(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := f.browser(t)
		profile := "/profile/"
		// Without a device value nothing is remembered.
		resp := b.send("POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {profile},
			"remember": {"1"}, "remember_key": {b.spki()}, "device": {""}})
		if resp.StatusCode != 303 || b.value(rememberCookieName) != "" || f.rememberedRows(t) != 0 {
			t.Fatalf("remembered without a device value: %d", resp.StatusCode)
		}
		b.remember("alice", profile)
		b.restart()
		// The same device: resumed.
		challenge, id := b.resumePage(profile)
		if u := location(t, b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}})); u.String() != profile {
			t.Fatalf("same device: %s", u)
		}
		b.restart()
		// Another machine holding a copy of the profile: the key signs, the device differs.
		b.device = "jGplYth3roOidVBwie32OXRF-X31BphgYXdsJ2SxYaE"
		challenge, id = b.resumePage(profile)
		resp = b.send("POST", "/login/resume", url.Values{"return": {profile}, "challenge": {challenge}, "signature": {b.sign(challenge, id)}})
		if u := location(t, resp); u.Path != "/login/password" || f.rememberedRows(t) != 0 || b.value(rememberCookieName) != "" {
			t.Errorf("mismatch: %s, %d rows", u, f.rememberedRows(t))
		}
		if evs := f.events(t, "remember.mismatch"); len(evs) != 1 || evs[0].Detail != `{"check":"device"}` {
			t.Errorf("mismatch events: %+v", evs)
		}
	})
}
