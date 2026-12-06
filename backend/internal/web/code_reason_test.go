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

// TestCodeReasons: "Check your email" says why by the flow alone (enrol-in-sign-in-only): Forgot
// alike for a known and an unknown name, no password yet, a confirm code; the resend notice is the
// same whether a mail went out or the minute's cap held it back.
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
		const reset = "To reset your password, enter the code we sent. Valid for 10 minutes."
		if pu, pk := page(forgot("nobody")), page(forgot("alice")); !strings.Contains(pu, reset) || pu != pk {
			t.Errorf("Forgot pages:\n%s\n%s", pu, pk)
		}

		if _, err := f.dir.CreateUser(context.Background(), directory.System, directory.RootID,
			directory.UserInput{Username: "carl", Email: "carl@example.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}
		carl := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"carl"}}, nil))
		if p := page(carl); !strings.Contains(p, "You have no password yet. Enter the code we sent.") {
			t.Errorf("no password: %s", p)
		}

		f.setVerified(t, "bob", false)
		bob := toCodeStep(t, f.send(t, "POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword}}, nil))
		if p := page(bob); !strings.Contains(p, "To make sure it's you, enter the code we sent.") {
			t.Errorf("confirm: %s", p)
		}
		sent := len(f.mail.sent)
		resp := f.send(t, "POST", "/login/code", url.Values{"resend": {"1"}}, []*http.Cookie{bob})
		if b := body(resp); resp.StatusCode != 200 || !strings.Contains(b, msgCodeResent) || len(f.mail.sent) != sent {
			t.Errorf("resend within the minute: %d, %d mails", resp.StatusCode, len(f.mail.sent)-sent)
		}
	})
}
