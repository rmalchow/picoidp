package web

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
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
	gdb   *gorm.DB
	users map[string]directory.User
}

func newMFAFixture(t *testing.T, gdb *gorm.DB) *mfaFixture {
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	dir := directory.New(gdb, log)
	hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
	a := auth.New(gdb, dir, hasher, &recorder{},
		auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
	f := &mfaFixture{site: &site{mux: http.NewServeMux()}, a: a, gdb: gdb, users: map[string]directory.User{}}
	Mount(Deps{Auth: a, Dir: dir, Access: access.New(gdb, dir), Log: log, Profile: testApp}).Base(f.mux)
	hash, _ := hasher.Hash(ctx, testPassword)
	for _, name := range []string{"alice", "bob"} {
		u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := gdb.Table("users").Where("id = ?", u.ID).Updates(map[string]any{"password_hash": hash, "email_verified": true}).Error; err != nil {
			t.Fatal(err)
		}
		f.users[name] = u
	}
	return f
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

func (f *mfaFixture) session(t *testing.T, cookie string) *auth.Current {
	t.Helper()
	cur, err := f.a.Session(context.Background(), cookie)
	if err != nil || cur == nil {
		t.Fatalf("no session: %v", err)
	}
	return cur
}

func (f *mfaFixture) login(t *testing.T, name string) string {
	t.Helper()
	c := sessionCookie(f.do(t, "POST", "/login", "", url.Values{"login": {name}, "password": {testPassword}}))
	if c == "" {
		t.Fatalf("%s not signed in", name)
	}
	return c
}

// enrolTOTP sets alice's TOTP up through the service and returns the secret and her codes.
func (f *mfaFixture) enrolTOTP(t *testing.T, cookie string) (string, []string) {
	t.Helper()
	ctx := context.Background()
	cur := f.session(t, cookie)
	setup, err := f.a.BeginTOTP(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := f.a.ConfirmTOTP(ctx, cur, setup.State, totpCode(t, setup.Secret, 0))
	if err != nil {
		t.Fatal(err)
	}
	return setup.Secret, codes
}

func TestSecondFactorPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)

		// Without a second factor: as before.
		if s := f.session(t, f.login(t, "bob")).Session; s.AMR != "pwd" || s.ACR() != "pwd" {
			t.Errorf("bob: %q", s.AMR)
		}

		secret, codes := f.enrolTOTP(t, f.login(t, "alice"))
		pwForm := url.Values{"login": {"alice"}, "password": {testPassword}, "return": {"/profile/security"}}
		pendingLogin := func() *http.Cookie {
			resp := f.do(t, "POST", "/login", "", pwForm)
			p := cookieOf(resp, pendingCookie)
			if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/mfa" || p == nil || sessionCookie(resp) != "" {
				t.Fatalf("password step: %d %q", resp.StatusCode, resp.Header.Get("Location"))
			}
			if p.MaxAge != 300 || !p.HttpOnly || !p.Secure || p.Path != "/" {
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
			strings.Contains(b, `value="passkey"`) || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src 'self'") {
			t.Errorf("mfa page: %d %s", resp.StatusCode, b)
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
		if cl := cookieOf(resp, pendingCookie); cl == nil || cl.MaxAge >= 0 {
			t.Error("pending cookie not cleared")
		}
		if s := f.session(t, c).Session; s.AMR != "pwd otp mfa" || s.ACR() != "mfa" {
			t.Errorf("amr %q", s.AMR)
		}

		p = pendingLogin()
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"recovery"}, "code": {codes[0]}}, []*http.Cookie{p})
		if c := sessionCookie(resp); resp.StatusCode != 303 || c == "" || f.session(t, c).Session.AMR != "pwd otp mfa" {
			t.Errorf("recovery: %d", resp.StatusCode)
		}

		// The passkey sign-in on /login.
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
		if resp := f.do(t, "GET", "/password/forgot", "", nil); strings.Contains(resp.Header.Get("Content-Security-Policy"), "script-src") {
			t.Error("forgot page allows scripts")
		}
		resp = f.do(t, "POST", "/login/passkey", "", url.Values{"state": {"x"}, "credential": {`{"id":"x"}`}, "return": {"/profile/"}})
		if resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("garbage passkey: %d", resp.StatusCode)
		}
	})
}

// Where the default's passkey uses let no kind sign in, /login offers no passkey sign-in and logs
// nothing for it, and an answer posted all the same is answered like a garbage one.
func TestLoginPasskeyOff(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		var logs bytes.Buffer
		log := slog.New(slog.NewTextHandler(&logs, nil))
		dir := directory.New(gdb, log)
		hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
		cfg := auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}
		a := auth.New(gdb, dir, hasher, &recorder{}, cfg, log)
		s := &site{mux: http.NewServeMux()}
		Mount(Deps{Auth: a, Dir: dir, Access: access.New(gdb, dir), Log: log, Profile: testApp}).Base(s.mux)
		setPolicy(t, dir, directory.DefaultSettingsID, uses("second-factor", "none", "second-factor", "second-factor"))

		resp := s.do(t, "GET", "/login", "", nil)
		if b := body(resp); resp.StatusCode != 200 || strings.Contains(b, `action="/login/passkey"`) || strings.Contains(b, "passkey.js") {
			t.Errorf("login page: %d %s", resp.StatusCode, b)
		}
		if logs.Len() != 0 {
			t.Errorf("logged: %s", logs.String())
		}

		// A state sealed by the same keys under uses that offer passkey sign-in.
		po, err := a.LoginPasskeyOptions(auth.Demand{Policy: directory.EffectivePolicy(directory.Settings{}, directory.Settings{})})
		if err != nil {
			t.Fatal(err)
		}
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

// uses is a policy patch of the passkey uses in the order key-uv key synced-uv synced; "" unsets.
func uses(u ...string) directory.PolicyPatch {
	var p directory.PolicyPatch
	for i, n := range u {
		p.Passkeys[i] = directory.Change[string]{Set: true, Value: new(n)}
		if n == "" {
			p.Passkeys[i].Value = nil
		}
	}
	return p
}

// defaultOf is the PolicyOf of a return target no policy governs.
func defaultOf(gdb *gorm.DB) auth.PolicyOf {
	dir := directory.New(gdb, slog.New(slog.DiscardHandler))
	return func(ctx context.Context, _ string) (directory.SignInPolicy, error) {
		return dir.PolicyFor(ctx, directory.DefaultSettingsID)
	}
}

// addPasskey registers a software passkey for the session's user through the service.
func (f *mfaFixture) addPasskey(t *testing.T, cookie string) *authtest.SoftKey {
	t.Helper()
	ctx := context.Background()
	cur := f.session(t, cookie)
	opts, state, err := f.a.BeginPasskeyRegistration(ctx, cur)
	if err != nil {
		t.Fatal(err)
	}
	k := authtest.NewSoftKey(t)
	if _, _, err := f.a.FinishPasskeyRegistration(ctx, cur, "Key", state, k.Register(opts, true)); err != nil {
		t.Fatal(err)
	}
	return k
}

// setPolicy writes a sign-in policy patch for id.
func setPolicy(t *testing.T, dir *directory.Service, id uuid.UUID, p directory.PolicyPatch) {
	t.Helper()
	if _, _, err := dir.UpdatePolicy(context.Background(), directory.System, id, p); err != nil {
		t.Fatal(err)
	}
}

func on() directory.Change[bool] { return directory.Change[bool]{Set: true, Value: new(true)} }

// The passkey-only second-factor step (sign-in-policy design.md Decision 6).
func TestPasskeyOnlyStep(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		secret, _ := f.enrolTOTP(t, cookie)
		f.addPasskey(t, cookie)
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_passkey"}})
		setPolicy(t, f.dir, f.wiki.ID, directory.PolicyPatch{RequirePasskey: on()})

		pending := func(ret string) *http.Cookie {
			t.Helper()
			resp := f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {ret}})
			p := cookieOf(resp, pendingCookie)
			if resp.StatusCode != 303 || p == nil {
				t.Fatalf("password step: %d", resp.StatusCode)
			}
			return p
		}
		p := pending(authorizeURL())
		resp := f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})
		b := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "This application requires a passkey.") || !strings.Contains(b, `value="passkey"`) ||
			strings.Contains(b, `name="code"`) || strings.Contains(b, "Use a recovery code") ||
			!strings.Contains(b, `href="/login/mfa/cancel">Lost your passkey? Sign in to My profile with another factor</a>`) {
			t.Errorf("passkey-only page: %d %s", resp.StatusCode, b)
		}
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}}, []*http.Cookie{p})
		if resp.StatusCode != 401 || sessionCookie(resp) != "" {
			t.Errorf("code where a passkey is required: %d", resp.StatusCode)
		}

		// The way out.
		resp = f.send(t, "GET", "/login/mfa/cancel", nil, []*http.Cookie{p})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?return=/profile/security" {
			t.Errorf("way out: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if c := cookieOf(resp, pendingCookie); c == nil || c.MaxAge >= 0 {
			t.Error("pending cookie not cleared")
		}

		// The default requires a passkey: the profile is not governed, the admin app is.
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{RequirePasskey: on()})
		b = body(f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{pending("/profile/")}))
		if !strings.Contains(b, `value="totp"`) || !strings.Contains(b, `value="passkey"`) || strings.Contains(b, "requires a passkey") {
			t.Errorf("profile sign-in: %s", b)
		}
		b = body(f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{pending("/admin/objects")}))
		if !strings.Contains(b, "The administration requires a passkey.") || strings.Contains(b, `value="totp"`) {
			t.Errorf("admin sign-in: %s", b)
		}
	})
}
