package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth/authtest"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The form request limits (request-limits design Decisions 1, 2 and 7).

// countingBody counts the bytes read from it.
type countingBody struct {
	r io.Reader
	n int
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func (c *countingBody) Close() error { return nil }

// over is a form posted under name whose encoding is larger than the body cap.
func over(name string) url.Values { return url.Values{name: {strings.Repeat("a", maxFormBody)}} }

func TestFormBodyCap(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		empty := f.do(t, "POST", "/login", "", url.Values{"login": {""}, "password": {""}})
		want := body(empty)

		// 1 MiB to /login: at most the cap read, a form without fields: the first page's answer to an
		// empty (unknown) name.
		emptyName := f.do(t, "POST", "/login", "", url.Values{"login": {""}})
		cb := &countingBody{r: strings.NewReader("login=" + strings.Repeat("a", 1<<20) + "&password=x")}
		r := httptest.NewRequest("POST", "/login", nil)
		r.Body = cb
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, r)
		if resp := w.Result(); resp.StatusCode != 303 || resp.Header.Get("Location") != emptyName.Header.Get("Location") || sessionCookie(resp) != "" {
			t.Errorf("1 MiB sign-in: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if cb.n > maxFormBody+1 {
			t.Errorf("read %d bytes of the body", cb.n)
		}

		// A name over its maximum is refused like an unknown one and not shown back.
		long := strings.Repeat("n", 300)
		resp := f.do(t, "POST", "/login", "", url.Values{"login": {long}, "password": {"x"}})
		if b := body(resp); resp.StatusCode != 401 || strings.Contains(b, long) || !sameLogin(b, want) {
			t.Errorf("300-character name: %d, shown back %v", resp.StatusCode, strings.Contains(b, long))
		}

		// Over-cap bodies on the other forms: each form's ordinary answer to missing input.
		alice := f.login(t, "alice")
		f.enrolTOTP(t, alice)
		pending := cookieOf(f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}}), signInCookie)
		if pending == nil {
			t.Fatal("no pending sign-in")
		}
		f.setVerified(t, "bob", false)
		confirm := toCodeStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}}))
		for _, c := range []struct {
			target  string
			form    url.Values
			cookies []*http.Cookie
			status  int
			text    string
		}{
			{"/login/mfa", over("code"), []*http.Cookie{pending}, 401, msgWrongFactor},
			{"/login/code", over("code"), []*http.Cookie{confirm}, 401, msgCodeEmpty},
			{"/logout", over("csrf"), []*http.Cookie{{Name: cookieName, Value: alice}}, 403, msgFormExpired},
			{"/login/passkey", over("credential"), nil, 401, msgPasskeyFailed},
		} {
			resp := f.send(t, "POST", c.target, c.form, c.cookies)
			if b := body(resp); resp.StatusCode != c.status || !strings.Contains(b, c.text) {
				t.Errorf("%s over the cap: %d", c.target, resp.StatusCode)
			}
		}
		f.session(t, alice) // the over-cap sign-out ended nothing
	})
}

// A name no user can have (NUL, invalid UTF-8) is refused like an unknown one on every dialect;
// PostgreSQL refuses such a parameter, which was a 500 there.
func TestLoginUnstorableName(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		for _, odd := range []string{"alice\x00", "al\xffice"} {
			resp := f.do(t, "POST", "/login", "", url.Values{"login": {odd}, "password": {testPassword}})
			if resp.StatusCode != 401 || sessionCookie(resp) != "" {
				t.Errorf("name %q: %d", odd, resp.StatusCode)
			}
		}
	})
}

// A real server closes the connection after an over-cap body instead of reading the rest.
func TestFormBodyCapClosesConnection(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		srv := httptest.NewServer(f.mux)
		defer srv.Close()
		// The first page's redirect is not followed: its answer is the one of the over-cap post.
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Post(srv.URL+"/login", "application/x-www-form-urlencoded",
			strings.NewReader("login="+strings.Repeat("a", 1<<20)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != 303 || !resp.Close {
			t.Errorf("status %d, connection closed %v", resp.StatusCode, resp.Close)
		}
	})
}

// zeros is an endless reader of zero bytes.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// A multipart post is not parsed: alice's right password in it signs nobody in, and no part
// is spilled to a temporary file.
func TestFormMultipart(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		var head bytes.Buffer
		mw := multipart.NewWriter(&head)
		_ = mw.WriteField("login", "alice")
		_ = mw.WriteField("password", testPassword)
		if _, err := mw.CreateFormFile("file", "big.bin"); err != nil {
			t.Fatal(err)
		}
		tail := "\r\n--" + mw.Boundary() + "--\r\n"
		r := httptest.NewRequest("POST", "/login", io.MultiReader(&head, io.LimitReader(zeros{}, 33<<20), strings.NewReader(tail)))
		r.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, r)
		// Read as a form without fields: the first page's answer, no session.
		if resp := w.Result(); resp.StatusCode != 303 || sessionCookie(resp) != "" {
			t.Errorf("multipart sign-in: %d", resp.StatusCode)
		}
		if files, _ := filepath.Glob(filepath.Join(tmp, "multipart-*")); len(files) != 0 {
			t.Errorf("temporary files: %v", files)
		}
	})
}

func TestSignupLimits(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		s := signupSetup(t, gdb, false)
		long := strings.Repeat("u", 5000)
		resp := s.post(t, "/signup", url.Values{"username": {long}, "email": {"nina@example.org"}, "new": {"correct horse"}, "repeat": {"correct horse"}})
		b := body(resp)
		if resp.StatusCode != 400 || strings.Contains(b, long) || !strings.Contains(b, `value="nina@example.org"`) ||
			!strings.Contains(b, "Too long.") || len(s.mail.sent) != 0 {
			t.Errorf("5000-character username: %d, %d mails", resp.StatusCode, len(s.mail.sent))
		}
		resp = s.post(t, "/signup", over("username"))
		if b := body(resp); resp.StatusCode != 400 || !strings.Contains(b, "Required.") {
			t.Errorf("over-cap sign-up: %d", resp.StatusCode)
		}

		// The worst-case legitimate form (design Decision 1) reaches the sign-up logic: four-byte
		// characters everywhere the rules allow them, a 2048-byte return target.
		c4 := "\U00020000" // a CJK ideograph, four bytes in UTF-8, unchanged by NFKC
		pw := strings.Repeat(c4, 1024)
		ret := "/" + strings.Repeat("é", 1023) + "x"
		form := url.Values{"username": {strings.Repeat(c4, 64)}, "email": {strings.Repeat(c4, 64) + "@" + strings.Repeat(c4, 63) + ".org"},
			"display_name": {strings.Repeat(c4, 128)}, "new": {pw}, "repeat": {pw}, "return": {ret}}
		if n := len(form.Encode()); n < 32<<10 || n > maxFormBody {
			t.Fatalf("worst-case sign-up form is %d bytes", n)
		}
		resp = s.post(t, "/signup", form)
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, "Check your email: ") {
			t.Errorf("worst-case sign-up: %d %.300s", resp.StatusCode, b)
		}
	})
}

// The second-factor passkey answer of a user with 20 passkeys of 1023-byte credential ids, the
// largest legitimate form, fits under the cap and signs in.
func TestPasskeyWorstCase(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		ctx := context.Background()
		cur := f.session(t, f.login(t, "alice"))
		var k *authtest.SoftKey
		for i := range 20 {
			k = authtest.NewSoftKeyID(t, 1023)
			register := func(opts *protocol.CredentialCreation) []byte { return k.Register(opts, true) }
			if _, _, err := f.a.AddPasskeyForTest(ctx, cur.User, fmt.Sprintf("Key %d", i), register); err != nil {
				t.Fatalf("key %d: %v", i, err)
			}
		}
		p := cookieOf(f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}}), signInCookie)
		if p == nil {
			t.Fatal("no pending sign-in")
		}
		pend, err := f.a.PendingSignIn(ctx, p.Value)
		if err != nil || pend.Passkey == nil {
			t.Fatalf("%+v %v", pend, err)
		}
		form := url.Values{"method": {"passkey"}, "state": {pend.Passkey.State}, "credential": {string(k.Assert(pend.Passkey.JSON, true))}}
		if n := len(form.Encode()); n < 36<<10 || n > maxFormBody { // design Decision 1: ~40 KB
			t.Fatalf("worst-case passkey form is %d bytes", n)
		}
		resp := f.send(t, "POST", "/login/mfa", form, []*http.Cookie{p})
		if resp.StatusCode != 303 || sessionCookie(resp) == "" {
			t.Errorf("worst-case passkey answer: %d", resp.StatusCode)
		}
	})
}

func TestRPLogoutLimits(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.login(t, "alice")
		long := strings.Repeat("c", 10_000)
		for _, q := range []url.Values{
			{"client_id": {long}},
			{"client_id": {"wiki"}, "post_logout_redirect_uri": {rpAfter + strings.Repeat("p", 600)}},
			{"client_id": {"wiki"}, "post_logout_redirect_uri": {rpAfter}, "state": {strings.Repeat("s", 600)}},
		} {
			resp := f.do(t, "GET", "/oauth2/logout?"+q.Encode(), cookie, nil)
			b := body(resp)
			if resp.StatusCode != 400 || !strings.Contains(b, msgBadLogout) || strings.Contains(b, strings.Repeat("c", 100)) ||
				strings.Contains(b, strings.Repeat("p", 100)) || strings.Contains(b, strings.Repeat("s", 100)) {
				t.Errorf("%.40s…: %d", q.Encode(), resp.StatusCode)
			}
		}
		f.session(t, cookie)
	})
}

// random are the parts of the sign-in page that differ per request: the passkey challenge and
// its sealed state.
var random = regexp.MustCompile(`data-passkey="[^"]*"|name="state" value="[^"]*"`)

// sameLogin reports whether two sign-in pages differ other than in their random parts.
func sameLogin(got, want string) bool {
	return random.ReplaceAllString(got, "") == random.ReplaceAllString(want, "")
}

// JSON bodies are capped at 64 KiB and answered 413; image uploads keep their own limits.
func TestJSONLimits(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, alice := f.login("admin"), f.login("alice")
		big := `{"display_name":"` + strings.Repeat("a", 100<<10) + `"}`
		for _, target := range []string{"/api/me", "/api/objects/" + f.alice.ID.String()} {
			resp := f.req("PATCH", baseHost, target, big, admin)
			if e := jsonOf(t, resp); resp.StatusCode != 413 || e["error"] != "too_large" {
				t.Errorf("100 KiB PATCH %s: %d %v", target, resp.StatusCode, e["error"])
			}
		}
		for _, name := range []string{"admin", "alice"} {
			u, err := f.dir.UserByLogin(context.Background(), name)
			if err != nil || u.DisplayName != name {
				t.Errorf("%s changed: %q %v", name, u.DisplayName, err)
			}
		}

		// A noise PNG of about 250 KiB, over the JSON cap, under the avatar's own.
		img := image.NewRGBA(image.Rect(0, 0, 256, 256))
		_, _ = rand.Read(img.Pix)
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 0xff
		}
		var b bytes.Buffer
		_ = png.Encode(&b, img)
		if n := b.Len(); n <= maxJSON || n > directory.MaxAvatarBytes {
			t.Fatalf("avatar of %d bytes", n)
		}
		r := httptest.NewRequest("PUT", "https://"+baseHost+"/api/me/avatar", bytes.NewReader(b.Bytes()))
		r.Header.Set("Content-Type", "image/png")
		addCookies(r, alice)
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		if w.Code != 204 {
			t.Errorf("%d-byte avatar: %d %s", b.Len(), w.Code, w.Body)
		}
	})
}
