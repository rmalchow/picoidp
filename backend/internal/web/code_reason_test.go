package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestCodeReasons: "Check your email" says no reason and no validity (sign-in-pages-situation): Forgot
// for a known and an unknown name, no password yet and a confirm code give the same page but for
// the name on the chip; the validity is in the wrong-code error; the resend notice is the same
// whether a mail went out or the minute's cap held it back.
func TestCodeReasons(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		page := func(flow *http.Cookie) string {
			return body(f.send(t, "GET", "/login/code", nil, []*http.Cookie{flow}))
		}
		forgot := func(name string) *http.Cookie {
			first := cookieOf(f.send(t, "POST", "/login", url.Values{"login": {name}}, nil), signInCookie)
			return toCodeStep(t, f.send(t, "POST", "/login/forgot", url.Values{"return": {"/profile/"}}, []*http.Cookie{first}))
		}
		pu, pk := page(forgot("nobody")), page(forgot("alice"))
		if !strings.Contains(pu, "<h1>Check your email</h1></div>\n<form") || strings.Contains(pu, "Valid for") || strings.Contains(pu, `class="lede"`) ||
			!strings.Contains(pk, `<a class="chip" href="/login?noresume=1&amp;return=%2Fprofile%2F" aria-label="Not alice?">`) || pu != asNobody(pk) {
			t.Errorf("Forgot pages:\n%s\n%s", pu, pk)
		}
		if !strings.Contains(pu, `<span class="label" id="code-label">Code<span class="visually-hidden">, 8 characters</span></span>`) || !strings.Contains(pu, `placeholder="ab2c"`) || !strings.Contains(pu, `placeholder="d3ef"`) ||
			!strings.Contains(pu, `<span class="mark" aria-hidden="true"><svg`) {
			t.Errorf("code field or mark: %s", pu)
		}

		if _, err := f.dir.CreateUser(context.Background(), directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		carl := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"carl"}}, nil))
		if p := page(carl); strings.ReplaceAll(strings.ReplaceAll(p, "carl", "nobody"), `aria-hidden="true">C<`, `aria-hidden="true">N<`) != pu {
			t.Errorf("no password: %s", p)
		}
		resp := f.send(t, "POST", "/login/code", url.Values{"code": {"zzzz", "zzzz"}}, []*http.Cookie{carl})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, "That code was not accepted. A code is valid for 10 minutes.") {
			t.Errorf("wrong code: %d %s", resp.StatusCode, b)
		}
		resp = f.send(t, "POST", "/login/code", url.Values{"code": {"123456", ""}}, []*http.Cookie{carl})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgCodeDigit) {
			t.Errorf("authenticator code: %d %s", resp.StatusCode, b)
		}

		f.setVerified(t, "bob", false)
		bob := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}}, nil))
		if p := page(bob); strings.ReplaceAll(strings.ReplaceAll(p, "bob", "nobody"), `aria-hidden="true">B<`, `aria-hidden="true">N<`) != pu {
			t.Errorf("confirm: %s", p)
		}
		sent := len(f.mail.sent)
		resp = f.send(t, "POST", "/login/code", url.Values{"resend": {"1"}}, []*http.Cookie{bob})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, msgCodeResent) || len(f.mail.sent) != sent {
			t.Errorf("resend within the minute: %d, %d mails", resp.StatusCode, len(f.mail.sent)-sent)
		}
	})
}

// asNobody is a page for alice as it reads for nobody: the name and the chip's initial.
func asNobody(page string) string {
	return strings.ReplaceAll(strings.ReplaceAll(page, "alice", "nobody"), `aria-hidden="true">A<`, `aria-hidden="true">N<`)
}
