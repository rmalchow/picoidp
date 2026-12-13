package web

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

type recorder struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (r *recorder) Go(job func(ctx context.Context)) { job(context.Background()) }
func (r *recorder) Send(_ context.Context, m mail.Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sent = append(r.sent, m)
	return nil
}

var testKeys = kek.New(bytes.Repeat([]byte("k"), 32))

// testApp stands in for the profile app's build.
var testApp = fstest.MapFS{
	"index.html":       {Data: []byte(`<html lang="en"><app-root></app-root></html>`)},
	"main-7Q2ZK4LD.js": {Data: []byte("console.log(1)")},
}

// testDocs stands in for the documentation build, so the tests do not depend on a local one.
var testDocs = fstest.MapFS{"index.html": {Data: []byte("<h1>Documentation</h1>")}}

type site struct {
	mux  *http.ServeMux
	mail *recorder
}

// do sends one request; form is posted when not nil.
func (s *site) do(t *testing.T, method, target, cookie string, form url.Values, hdr ...string) *http.Response {
	t.Helper()
	var r *http.Request
	if form != nil {
		r = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, target, nil)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	return w.Result()
}

func sessionCookie(resp *http.Response) string {
	for _, c := range resp.Cookies() {
		if c.Name == cookieName {
			return c.Value
		}
	}
	return ""
}

func body(resp *http.Response) string {
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return b.String()
}

func TestPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		log := slog.New(slog.DiscardHandler)
		dir := directory.New(gdb, log)
		alice, err := dir.CreateUser(ctx, directory.System, directory.RootID,
			directory.UserInput{Username: "alice", Email: "alice@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		rec := &recorder{}
		a := auth.New(gdb, dir, auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil), rec,
			auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
		s := &site{mux: http.NewServeMux(), mail: rec}
		Mount(Deps{Auth: a, Dir: dir, Access: access.New(gdb, dir), OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp}).Base(s.mux)
		// No second factor on: this walks the plain sign-in; a sign-in to an application would
		// otherwise go on to enrol one (enrol_test.go).
		setSecondFactors(t, dir)

		// alice was just created by an administrator: no password, an unverified address in its
		// window. Her first sign-in is a mail code, then her password.
		resp := s.do(t, "POST", "/login", "", url.Values{"login": {"alice"}})
		flow := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/code" || flow == nil || len(rec.sent) != 1 {
			t.Fatalf("first page: %d %q, %d mails", resp.StatusCode, resp.Header.Get("Location"), len(rec.sent))
		}
		withFlow := func(method, target string, form url.Values, c *http.Cookie) *http.Response {
			r := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.AddCookie(c)
			w := httptest.NewRecorder()
			s.mux.ServeHTTP(w, r)
			return w.Result()
		}
		resp = withFlow("POST", "/login/code", url.Values{"code": {field(rec.sent[0], "Code")}}, flow)
		if flow = cookieOf(resp, signInCookie); resp.Header.Get("Location") != "/login/password-new" || flow == nil {
			t.Fatalf("code: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp = withFlow("GET", "/login/password-new", url.Values{}, flow)
		for k, want := range map[string]string{
			"Cache-Control": "no-store", "Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff", "Content-Security-Policy": csp,
		} {
			if got := resp.Header.Get(k); got != want {
				t.Errorf("%s = %q", k, got)
			}
		}
		pw := "correct horse battery"
		resp = withFlow("POST", "/login/password-new", url.Values{"new": {pw}, "repeat": {pw}}, flow)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || sessionCookie(resp) == "" {
			t.Fatalf("new password: %d %s", resp.StatusCode, body(resp))
		}
		if u, _ := dir.User(ctx, alice.ID); !u.EmailVerified {
			t.Error("the code did not verify the address")
		}

		if resp := s.do(t, "GET", "/", "", nil); resp.Header.Get("Location") != "/login" {
			t.Errorf("GET / → %q", resp.Header.Get("Location"))
		}
		resp = s.do(t, "POST", "/login", "", url.Values{"login": {"Alice@Example.org"}, "password": {"wrong horse battery"}})
		if resp.StatusCode != 401 {
			t.Errorf("wrong password: %d", resp.StatusCode)
		}
		resp = s.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {pw}, "return": {"/oauth2/authorize?client_id=wiki"}})
		cookie := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/oauth2/authorize?client_id=wiki" || cookie == "" {
			t.Fatalf("sign-in: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		// The flow cookie is cleared first; the session cookie follows.
		if sc := resp.Header.Values("Set-Cookie"); !slices.ContainsFunc(sc, func(c string) bool {
			return strings.HasPrefix(c, "__Host-idp_session=") && strings.Contains(c, "HttpOnly; Secure; SameSite=Lax")
		}) {
			t.Errorf("cookie: %s", sc)
		}
		if resp := s.do(t, "GET", "/", cookie, nil); resp.Header.Get("Location") != "/profile/" {
			t.Errorf("GET / signed in → %q", resp.Header.Get("Location"))
		}
		if resp := s.do(t, "GET", "/account", cookie, nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" {
			t.Errorf("GET /account → %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		// Signed in, the top bar carries the account menu (one-top-bar).
		if b := body(s.do(t, "GET", "/login", cookie, nil)); !strings.Contains(b, `<span class="name">`+alice.DisplayName+`</span>`) ||
			!strings.Contains(b, `<a href="/profile/">`) || !strings.Contains(b, `<a href="/logout">`) {
			t.Error("top bar lacks the account menu")
		}

		// A post carrying a session but no token signs in again and rotates.
		resp = s.do(t, "POST", "/login", cookie, url.Values{"login": {"alice"}, "password": {pw}, "return": {"//evil.example/"}})
		rotated := sessionCookie(resp)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || rotated == "" || rotated == cookie {
			t.Errorf("second sign-in: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}

		if resp := s.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {pw}}, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site sign-in: %d", resp.StatusCode)
		}
		if resp := s.do(t, "POST", "/logout", rotated, url.Values{}); resp.StatusCode != 403 {
			t.Errorf("sign-out without token: %d", resp.StatusCode)
		}
		if resp := s.do(t, "GET", "/profile/security", rotated, nil); resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" ||
			!strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("profile entry page: %d %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
		}

		resp = s.do(t, "POST", "/logout", rotated, url.Values{"csrf": {csrfToken(rotated)}})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?noresume=1" {
			t.Errorf("sign-out: %d", resp.StatusCode)
		}
		for target, want := range map[string]string{
			"/profile/security":   "/login?return=/profile/security",
			"/profile/index.html": "/login?return=/profile/index.html",
			"/profile/a&b":        "/login?return=/profile/a%26b",
		} {
			if resp := s.do(t, "GET", target, rotated, nil); resp.Header.Get("Location") != want {
				t.Errorf("%s after sign-out → %q", target, resp.Header.Get("Location"))
			}
		}
		if resp := s.do(t, "GET", "/profile/main-7Q2ZK4LD.js", "", nil); resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
			t.Errorf("hashed file: %d %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
	})
}
