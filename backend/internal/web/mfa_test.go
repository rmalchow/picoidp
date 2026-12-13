package web

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

const testPassword = "correct horse battery"

// totpCode is the code of seed (base32) for the step at now plus offset steps.
func totpCode(t *testing.T, secret string, offset int64) string {
	t.Helper()
	seed, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	m := hmac.New(sha1.New, seed)
	_ = binary.Write(m, binary.BigEndian, uint64(time.Now().Unix()/30+offset))
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

type mfaFixture struct {
	*site
	a     *auth.Service
	dir   *directory.Service
	gdb   *gorm.DB
	users map[string]directory.User
}

func newMFAFixture(t *testing.T, gdb *gorm.DB) *mfaFixture {
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	dir := directory.New(gdb, log)
	hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
	rec := &recorder{}
	a := auth.New(gdb, dir, hasher, rec,
		auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
	f := &mfaFixture{site: &site{mux: http.NewServeMux(), mail: rec}, a: a, dir: dir, gdb: gdb, users: map[string]directory.User{}}
	Mount(Deps{Auth: a, Dir: dir, Access: access.New(gdb, dir), OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp}).Base(f.mux)
	hash, _ := hasher.Hash(ctx, testPassword)
	for _, name := range []string{"alice", "bob"} {
		u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := ready(gdb, hash, "id = ?", u.ID); err != nil {
			t.Fatal(err)
		}
		f.users[name] = u
	}
	// No second factor required: the tests sign in to My profile, which follows the server's
	// setting (sign-in-requirement design.md Decision 6), with the password alone unless they
	// set their own. The methods stay the built-ins, so that the profile may add either.
	setRequired(t, dir, false)
	return f
}

// setRequired sets second_factor_required.
func setRequired(t *testing.T, dir *directory.Service, on bool) {
	t.Helper()
	setPolicy(t, dir, directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &on}})
}

// send posts form with the given cookies.
func (f *mfaFixture) send(t *testing.T, method, target string, form url.Values, cookies []*http.Cookie, hdr ...string) *http.Response {
	t.Helper()
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	return w.Result()
}

func cookieOf(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// session is the browser's session for My profile.
func (f *mfaFixture) session(t *testing.T, cookie string) *auth.Current {
	t.Helper()
	return f.sessionFor(t, cookie, auth.AppProfile)
}

// sessionFor is the browser's session for the application app.
func (f *mfaFixture) sessionFor(t *testing.T, cookie, app string) *auth.Current {
	t.Helper()
	cur, err := f.a.Session(context.Background(), cookie, app)
	if err != nil || cur == nil {
		t.Fatalf("no session for %s: %v", app, err)
	}
	return cur
}

// userOf is the user of the browser's sessions, whichever applications they are for.
func (f *mfaFixture) userOf(t *testing.T, cookie string) directory.User {
	t.Helper()
	sum := sha256.Sum256([]byte(cookie))
	var s auth.Session
	if err := f.gdb.Where("token_hash = ?", hex.EncodeToString(sum[:])).Take(&s).Error; err != nil {
		t.Fatalf("no session of the browser: %v", err)
	}
	u, err := f.dir.User(context.Background(), s.UserID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// holds reports whether the browser of cookie holds a valid session for app.
func (f *mfaFixture) holds(t *testing.T, cookie, app string) bool {
	t.Helper()
	cur, err := f.a.Session(context.Background(), cookie, app)
	if err != nil {
		t.Fatal(err)
	}
	return cur != nil
}

// login signs name in for My profile in a browser without a session.
func (f *mfaFixture) login(t *testing.T, name string) string {
	t.Helper()
	return f.loginFor(t, name, "", "")
}

// loginFor signs name in with the password for the return target ret ("": My profile) in the
// browser of cookie ("" for none) and returns the new browser token.
func (f *mfaFixture) loginFor(t *testing.T, name, ret, cookie string) string {
	t.Helper()
	form := url.Values{"login": {name}, "password": {testPassword}}
	if ret != "" {
		form.Set("return", ret)
	}
	c := sessionCookie(f.do(t, "POST", "/login", cookie, form))
	if c == "" {
		t.Fatalf("%s not signed in", name)
	}
	return c
}

// enrolTOTP gives the session's user a TOTP secret through the service, its current step used,
// and returns the secret and the recovery codes.
func (f *mfaFixture) enrolTOTP(t *testing.T, cookie string) (string, []string) {
	t.Helper()
	secret, codes, err := f.a.AddTOTPForTest(context.Background(), f.userOf(t, cookie))
	if err != nil {
		t.Fatal(err)
	}
	return secret, codes
}

func TestSecondFactorPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)

		// Without a second factor: as before.
		if s := f.session(t, f.login(t, "bob")).Session; s.AMR != "pwd" || s.Factors != "password" {
			t.Errorf("bob: %q", s.AMR)
		}

		secret, codes := f.enrolTOTP(t, f.login(t, "alice"))
		pwForm := url.Values{"login": {"alice"}, "password": {testPassword}, "return": {"/profile/security"}}
		pendingLogin := func() *http.Cookie {
			resp := f.do(t, "POST", "/login", "", pwForm)
			p := cookieOf(resp, signInCookie)
			if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/mfa" || p == nil || sessionCookie(resp) != "" {
				t.Fatalf("password step: %d %q", resp.StatusCode, resp.Header.Get("Location"))
			}
			if p.MaxAge != 900 || !p.HttpOnly || !p.Secure || p.Path != "/" {
				t.Errorf("pending cookie: %+v", p)
			}
			return p
		}
		p := pendingLogin()

		if resp := f.do(t, "GET", "/login/mfa", "", nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" {
			t.Errorf("no pending: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp := f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, `name="method" value="totp"`) || !strings.Contains(b, "Use a recovery code") ||
			strings.Contains(b, `value="passkey"`) || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") ||
			!strings.Contains(b, `<a class="chip" href="/login?noresume=1" aria-label="Not alice?">`) || strings.Contains(b, `>Cancel</a>`) ||
			!strings.Contains(b, `Code from your authenticator app<span class="visually-hidden">, 6 digits</span>`) {
			t.Errorf("mfa page: %d %s", resp.StatusCode, b)
		}
		// The recovery-code form replaces the authenticator's, asked for or after a wrong recovery code.
		for _, tc := range []struct {
			name, method string
			form         url.Values
			status       int
		}{
			{"asked for", "GET", nil, 200},
			{"wrong recovery code", "POST", url.Values{"method": {"recovery"}, "code": {"nope-nope"}}, 401},
		} {
			path := "/login/mfa?use=recovery"
			if tc.method == "POST" {
				path = "/login/mfa"
			}
			resp := f.send(t, tc.method, path, tc.form, []*http.Cookie{p})
			if b := body(resp); resp.StatusCode != tc.status || !strings.Contains(b, `name="method" value="recovery"`) ||
				strings.Contains(b, `name="method" value="totp"`) || !strings.Contains(b, "Use your authenticator app</a>") {
				t.Errorf("%s: %d %s", tc.name, resp.StatusCode, b)
			}
		}

		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {"abcdef"}}, []*http.Cookie{p})
		if resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("wrong code: %d", resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{p}, "Sec-Fetch-Site", "cross-site")
		if resp.StatusCode != 403 || sessionCookie(resp) != "" {
			t.Errorf("cross-site: %d", resp.StatusCode)
		}
		altered := *p
		altered.Value = p.Value[:len(p.Value)-3] + "AAA"
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{&altered})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login" || sessionCookie(resp) != "" {
			t.Errorf("altered pending: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}

		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{p})
		c := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/security" || c == "" {
			t.Fatalf("totp: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if cl := cookieOf(resp, signInCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("pending cookie not cleared")
		}
		if s := f.session(t, c).Session; s.AMR != "pwd otp mfa" || s.Factors != "password totp" {
			t.Errorf("amr %q", s.AMR)
		}

		p = pendingLogin()
		// A recovery code leads to a confirm code before the offer of a replacement.
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"recovery"}, "code": {codes[0]}}, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/code" || sessionCookie(resp) != "" {
			t.Errorf("recovery: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}

		// The passkey sign-in on /login, while passkey sign-in is on.
		setPasskeySignIn(t, f.dir, true)
		resp = f.do(t, "GET", "/login?return=/profile/security", "", nil)
		b := body(resp)
		if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") || strings.Contains(resp.Header.Get("Content-Security-Policy"), "unsafe-inline") ||
			!strings.Contains(b, `action="/login/passkey"`) || strings.Count(b, `name="return" value="/profile/security"`) != 2 {
			t.Errorf("login page: %s", b)
		}
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {"wrong"}})
		if resp.StatusCode != 401 || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") {
			t.Errorf("401 login CSP: %q", resp.Header.Get("Content-Security-Policy"))
		}
		resp = f.do(t, "POST", "/login/passkey", "", url.Values{"state": {"x"}, "credential": {`{"id":"x"}`}, "return": {"/profile/"}})
		if resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("garbage passkey: %d", resp.StatusCode)
		}
	})
}

// While passkey sign-in is off (the built-in), /login offers no passkey sign-in and logs nothing
// for it, and an answer posted all the same is answered like a garbage one.
func TestLoginPasskeyOff(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		var logs bytes.Buffer
		log := slog.New(slog.NewTextHandler(&logs, nil))
		dir := directory.New(gdb, log)
		hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
		cfg := auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}
		a := auth.New(gdb, dir, hasher, &recorder{}, cfg, log)
		s := &site{mux: http.NewServeMux()}
		Mount(Deps{Auth: a, Dir: dir, Access: access.New(gdb, dir), OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp}).Base(s.mux)

		resp := s.do(t, "GET", "/login", "", nil)
		if b := body(resp); resp.StatusCode != 200 || strings.Contains(b, `action="/login/passkey"`) || strings.Contains(b, "passkey.js") ||
			strings.Contains(b, "data-passkey-hint=") {
			t.Errorf("login page: %d %s", resp.StatusCode, b)
		}
		if logs.Len() != 0 {
			t.Errorf("logged: %s", logs.String())
		}

		// A state sealed by the same keys while passkey sign-in was on.
		setPasskeySignIn(t, dir, true)
		if b := body(s.do(t, "GET", "/login", "", nil)); !strings.Contains(b, `action="/login/passkey"`) || !strings.Contains(b, "data-passkey-hint=") {
			t.Errorf("login page while on: %s", b)
		}
		po, err := a.LoginPasskeyOptions(context.Background(), "")
		if err != nil {
			t.Fatal(err)
		}
		setPasskeySignIn(t, dir, false)
		logs.Reset()
		form := func(state string) url.Values {
			return url.Values{"state": {state}, "credential": {`{"id":"x"}`}, "return": {"/profile/"}}
		}
		garbage := s.do(t, "POST", "/login/passkey", "", form("x"))
		posted := s.do(t, "POST", "/login/passkey", "", form(po.State))
		gb, pb := body(garbage), body(posted)
		if garbage.StatusCode != 401 || posted.StatusCode != garbage.StatusCode || pb != gb || sessionCookie(posted) != "" {
			t.Errorf("posted while off: %d vs %d\n%s\n%s", posted.StatusCode, garbage.StatusCode, pb, gb)
		}
		if strings.Contains(logs.String(), "level=ERROR") {
			t.Errorf("logged: %s", logs.String())
		}
	})
}

// setSecondFactors sets the server's setting as the former list of methods ms did, "mail" for
// the mail fallback (sign-in-requirement design.md Decision 2): a second factor required unless
// ms is empty, the methods of ms but mail, the mail fallback exactly when ms names it.
func setSecondFactors(t *testing.T, dir *directory.Service, ms ...string) {
	t.Helper()
	methods, mail := []string{}, false
	for _, m := range ms {
		if m == "mail" {
			mail = true
		} else {
			methods = append(methods, m)
		}
	}
	required := len(ms) > 0
	setPolicy(t, dir, directory.PolicyPatch{
		SecondFactorMethods:  directory.Change[[]string]{Set: true, Value: &methods},
		SecondFactorRequired: directory.Change[bool]{Set: true, Value: &required},
		MailFallback:         directory.Change[bool]{Set: true, Value: &mail}})
}

// setPasskeySignIn switches the server-wide passkey sign-in (passkey_first_factor) on or off.
func setPasskeySignIn(t *testing.T, dir *directory.Service, on bool) {
	t.Helper()
	setPolicy(t, dir, directory.PolicyPatch{PasskeyFirstFactor: directory.Change[bool]{Set: true, Value: &on}})
}

// adminRequires configures admin_require_second_factor as IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR
// does (design.md Decision 5), replacing any other configuration.
func adminRequires(t *testing.T, dir *directory.Service, on bool) {
	t.Helper()
	if err := dir.Configure(context.Background(), &directory.Configured{Default: directory.ConfiguredScope{
		Settings: directory.Settings{Policy: directory.Policy{AdminRequireSecondFactor: &on}},
		Source:   map[string]string{"admin_require_second_factor": "IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR"},
	}}); err != nil {
		t.Fatal(err)
	}
}

// addPasskey registers a software passkey for the session's user through the service.
func (f *mfaFixture) addPasskey(t *testing.T, cookie string) *authtest.SoftKey {
	t.Helper()
	k := authtest.NewSoftKey(t)
	if _, _, err := f.a.AddPasskeyForTest(context.Background(), f.userOf(t, cookie), "Key", func(opts *protocol.CredentialCreation) []byte {
		return k.Register(opts, true)
	}); err != nil {
		t.Fatal(err)
	}
	return k
}

// setPolicy writes a patch of the sign-in setting.
func setPolicy(t *testing.T, dir *directory.Service, p directory.PolicyPatch) {
	t.Helper()
	if _, err := dir.UpdatePolicy(context.Background(), directory.System, p, nil); err != nil {
		t.Fatal(err)
	}
}

func on() directory.Change[bool] { return directory.Change[bool]{Set: true, Value: new(true)} }

// The held-factor step offers the factors of a method switched on (rework-sign-in §9 req. 5),
// wherever the sign-in goes; the user's recovery codes stay offered.
func TestPasskeyOnlyStep(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		secret, _ := f.enrolTOTP(t, cookie)
		f.addPasskey(t, cookie)
		setSecondFactors(t, f.dir, "passkey")

		pending := func(ret string) *http.Cookie {
			t.Helper()
			resp := f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}})
			p := cookieOf(resp, signInCookie)
			if resp.StatusCode != 303 || p == nil {
				t.Fatalf("password step: %d", resp.StatusCode)
			}
			return p
		}
		for _, ret := range []string{authorizeURL(), "/profile/"} {
			p := pending(ret)
			resp := f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})
			b := body(resp)
			if resp.StatusCode != 200 || !strings.Contains(b, "Only a passkey is accepted here.") || !strings.Contains(b, `value="passkey"`) ||
				strings.Contains(b, `name="code" placeholder="123456" autocomplete="one-time-code"`) || !strings.Contains(b, "Use a recovery code") ||
				strings.Contains(b, "/login/mfa/cancel") {
				t.Errorf("%s: passkey-only page: %d %s", ret, resp.StatusCode, b)
			}
			resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{p})
			if resp.StatusCode != 401 || sessionCookie(resp) != "" {
				t.Errorf("%s: code where only a passkey counts: %d", ret, resp.StatusCode)
			}
		}
		if resp := f.send(t, "GET", "/login/mfa/cancel", nil, nil); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("the old way out: %d", resp.StatusCode)
		}
	})
}
