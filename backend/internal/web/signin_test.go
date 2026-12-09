package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The identifier-first sign-in (identifier-first-sign-in design.md): the first page takes the
// name, the password page is the same for every name.
func TestIdentifierFirst(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		// carl has no password.
		if _, err := directory.New(gdb, slog.New(slog.DiscardHandler)).CreateUser(context.Background(), directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		posts := 0
		name := func(login string) (*http.Response, *http.Cookie) {
			t.Helper()
			posts++
			resp := f.send(t, "POST", "/login", url.Values{"login": {login}, "return": {"/profile/"}}, nil)
			return resp, cookieOf(resp, signInCookie)
		}

		// Page 1: the same answer and cookie size for a known, an unknown, a long and an over-long name.
		var size int
		for i, login := range []string{"alice", "nobody", strings.Repeat("a", directory.MaxLogin), strings.Repeat("a", 300)} {
			resp, c := name(login)
			if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/password?return=%2Fprofile%2F" || c == nil {
				t.Fatalf("%q: %d %s %v", login, resp.StatusCode, resp.Header.Get("Location"), c)
			}
			if i == 0 {
				size = len(c.Value)
			} else if len(c.Value) != size {
				t.Errorf("%q: cookie of %d bytes, alice's %d", login[:min(len(login), 10)], len(c.Value), size)
			}
			if c.MaxAge != int(auth.FlowTTL.Seconds()) || !c.HttpOnly || !c.Secure {
				t.Errorf("cookie attributes: %+v", c)
			}
		}

		// Page 2: the same page for every name, with the name for password managers.
		_, alice := name("alice")
		_, nobody := name("nobody")
		pa := body(f.send(t, "GET", "/login/password?return=%2Fprofile%2F", nil, []*http.Cookie{alice}))
		pn := body(f.send(t, "GET", "/login/password?return=%2Fprofile%2F", nil, []*http.Cookie{nobody}))
		if !strings.Contains(pa, `<input type="text" name="username" value="alice" autocomplete="username" hidden>`) ||
			!strings.Contains(pa, `<a class="chip" href="/login?noresume=1&amp;return=%2Fprofile%2F" aria-label="Not alice?">`) || !strings.Contains(pa, `name="password"`) {
			t.Errorf("password page:\n%s", pa)
		}
		if stripPasskey(asNobody(pa)) != stripPasskey(pn) {
			t.Errorf("pages differ beyond the name:\n%s\n---\n%s", pa, pn)
		}

		// No first page: back to it.
		resp := f.send(t, "GET", "/login/password?return=%2Fprofile%2F", nil, nil)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?noresume=1&return=%2Fprofile%2F" {
			t.Errorf("without a name: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}

		// A wrong password answers the password page again, for a known and an unknown name.
		for _, c := range []*http.Cookie{alice, nobody} {
			resp := f.send(t, "POST", "/login/password", url.Values{"password": {"wrong horse battery"}, "return": {"/profile/"}}, []*http.Cookie{c})
			// The error below the heading, the password field marked (one-top-bar).
			if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgBadCredentials) || !strings.Contains(b, "Enter your password") ||
				!strings.Contains(b, `autocomplete="current-password" aria-invalid="true" aria-describedby="error"`) || strings.Index(b, `id="error"`) < strings.Index(b, "<h1>") {
				t.Errorf("wrong password: %d\n%s", resp.StatusCode, b)
			}
		}

		// The right one signs in and clears the name.
		resp = f.send(t, "POST", "/login/password", url.Values{"password": {testPassword}, "return": {"/profile/"}}, []*http.Cookie{alice})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/profile/" || sessionCookie(resp) == "" {
			t.Fatalf("sign-in: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if c := cookieOf(resp, signInCookie); c == nil || c.MaxAge >= 0 {
			t.Errorf("name cookie not cleared: %v", c)
		}

		// A name and password posted together to an account without a password: a wrong password,
		// and nothing is sent.
		sent := len(f.mail.sent)
		resp = f.send(t, "POST", "/login", url.Values{"login": {"carl"}, "password": {"any password"}}, nil)
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgBadCredentials) {
			t.Errorf("carl with a password: %d", resp.StatusCode)
		}
		if len(f.mail.sent) != sent {
			t.Errorf("carl: %d mails sent", len(f.mail.sent)-sent)
		}
		// ... and the one-step form still signs alice in.
		if c := sessionCookie(f.send(t, "POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}}, nil)); c == "" {
			t.Error("one-step sign-in failed")
		}

		// Page 1's own count: 30 a minute per client address; the password check is not slowed.
		for posts < auth.NameRate {
			if resp, _ := name("nobody"); resp.StatusCode != 303 {
				t.Fatalf("post %d refused: %d", posts, resp.StatusCode)
			}
		}
		if resp, _ := name("nobody"); resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
			t.Errorf("post %d: %d", posts, resp.StatusCode)
		}
		resp = f.send(t, "POST", "/login/password", url.Values{"password": {testPassword}, "return": {"/profile/"}}, []*http.Cookie{alice})
		if resp.StatusCode != 303 || sessionCookie(resp) == "" {
			t.Errorf("password after page 1's limit: %d", resp.StatusCode)
		}
	})
}

// stripPasskey removes the passkey form's per-request challenge and state.
func stripPasskey(page string) string {
	if i := strings.Index(page, `<form method="post" action="/login/passkey"`); i >= 0 {
		if j := strings.Index(page[i:], "</form>"); j >= 0 {
			return page[:i] + page[i+j:]
		}
	}
	return page
}
