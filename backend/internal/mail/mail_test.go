package mail

import (
	"context"
	"io"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/metrics/metricstest"
)

func TestParseURL(t *testing.T) {
	for raw, want := range map[string]string{
		"smtps://idp:secret@mail.example.org":    "mail.example.org:465 tls=implicit",
		"smtp://idp:secret@mail.example.org:587": "mail.example.org:587 tls=starttls",
		"smtp://mailpit:1025?tls=none":           "mailpit:1025 tls=none",
	} {
		s, err := ParseURL(raw)
		if err != nil || s.String() != want {
			t.Errorf("%s: %v %v", raw, s, err)
		}
	}
	for _, raw := range []string{
		"smtp://idp:s3cret@mail.example.org:587?tls=none",
		"smtps://mail.example.org?tls=none",
		"http://mail.example.org",
		"smtp://mail.example.org/x",
	} {
		_, err := ParseURL(raw)
		if err == nil {
			t.Errorf("%s accepted", raw)
		} else if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error quotes the password: %v", err)
		}
	}
}

func TestBuild(t *testing.T) {
	m := New(Server{}, &mail.Address{Name: "idp", Address: "noreply@www.idp.acmealias.org"}, "www.idp.acmealias.org")
	link := "https://www.idp.acmealias.org/login"
	b, err := m.build(Message{To: "alice@example.org", Template: Welcome, Data: map[string]string{
		"Name": "Alice", "Username": "alice", "Issuer": "https://www.idp.acmealias.org", "Link": link,
	}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"From": `"idp" <noreply@www.idp.acmealias.org>`, "To": "<alice@example.org>",
		"Subject": "Welcome to https://www.idp.acmealias.org: your account is ready", "Content-Transfer-Encoding": "quoted-printable",
	} {
		if got := msg.Header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if id := msg.Header.Get("Message-ID"); !strings.HasSuffix(id, "@www.idp.acmealias.org>") {
		t.Errorf("Message-ID = %q", id)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if !strings.Contains(string(body), link) {
		t.Errorf("body lacks the link:\n%s", body)
	}
}

func TestSignupTemplates(t *testing.T) {
	m := New(Server{}, &mail.Address{Name: "idp", Address: "noreply@www.idp.acmealias.org"}, "www.idp.acmealias.org")
	issuer := "https://www.idp.acmealias.org"
	for _, tt := range []struct {
		template, subject string
		data              map[string]string
		want              []string
	}{
		{SignupVerify, "Please confirm your email address for " + issuer,
			map[string]string{"Issuer": issuer, "Link": issuer + "/signup/verify?token=AQ8x"},
			[]string{"Hello,\n", "/signup/verify?token=AQ8x", "within\n24 hours", "no account is created"}},
		{SignupApproval, "A new account on " + issuer + " is waiting for your approval",
			map[string]string{"Name": "Uma Lindqvist", "NewName": "Nina Ruiz", "Username": "nina", "Email": "nina@example.org",
				"Folder": "/signups", "Issuer": issuer, "Link": "https://admin.idp.acmealias.org/admin/objects/x/attributes",
				"ListLink": "https://admin.idp.acmealias.org/admin/approvals"},
			[]string{"Hi Uma Lindqvist,", "Nina Ruiz (username nina,\nnina@example.org)", "in the folder\n/signups",
				"/admin/objects/x/attributes", "There may be more", "/admin/approvals"}},
		{SignupApproved, "Good news: your account on " + issuer + " has been approved",
			map[string]string{"Name": "Nina Ruiz", "Username": "nina", "Issuer": issuer, "Link": issuer + "/login"},
			[]string{"Hi Nina Ruiz,", `your account "nina"`, "you can sign in now", issuer + "/login"}},
		{MembershipRequest, "A group request on " + issuer + " is waiting for your approval",
			map[string]string{"Name": "Bob", "Requester": "Alice Smith", "Username": "alice", "Group": "oncall", "Kind": "join",
				"Expires": "", "Issuer": issuer, "Link": "https://admin.idp.acmealias.org/admin/approvals"},
			[]string{"Hi Bob,", "Alice Smith (username alice) would like to join the\ngroup \"oncall\".", "/admin/approvals"}},
		{MembershipRequest, "A group request on " + issuer + " is waiting for your approval",
			map[string]string{"Name": "Bob", "Requester": "Alice Smith", "Username": "alice", "Group": "oncall", "Kind": "extend",
				"Expires": "31 January 2027", "Issuer": issuer, "Link": "https://admin.idp.acmealias.org/admin/approvals"},
			[]string{"extend their membership in the group \"oncall\",\nwhich ends on 31 January 2027."}},
		{MembershipDecided, "Your group request on " + issuer + " was approved",
			map[string]string{"Name": "Alice", "Group": "oncall", "Outcome": "approved", "Expires": "30 June 2027", "Issuer": issuer,
				"Link": issuer + "/profile/groups"},
			[]string{"Hi Alice,", "\"oncall\"", "lasts until 30 June 2027.", "/profile/groups"}},
		{MembershipDecided, "Your group request on " + issuer + " was approved",
			map[string]string{"Name": "Alice", "Group": "oncall", "Outcome": "approved", "Expires": "", "Issuer": issuer, "Link": issuer + "/profile/groups"},
			[]string{"has no end date."}},
		{MembershipDecided, "Your group request on " + issuer + " was declined",
			map[string]string{"Name": "Alice", "Group": "oncall", "Outcome": "declined", "Expires": "", "Issuer": issuer, "Link": issuer + "/profile/groups"},
			[]string{"was\ndeclined."}},
		// The code is in the body only: a subject shows on a lock screen. No link.
		{Code, "Your sign-in code for " + issuer,
			map[string]string{"Name": "Bob", "Issuer": issuer, "Code": "482913"},
			[]string{"Hi Bob,", "the code you asked for", "    482913\n", "next 10 minutes",
				"safely ignore this email"}},
		// A user without a display name: the greeting stays well-formed.
		{Code, "Your sign-in code for " + issuer,
			map[string]string{"Name": "", "Issuer": issuer, "Code": "482913"},
			[]string{"Hi,\n", "    482913\n"}},
		{Welcome, "Welcome to " + issuer + ": your account is ready",
			map[string]string{"Name": "Dave", "Username": "dave", "Issuer": issuer, "Link": issuer + "/login"},
			[]string{"Hi Dave,", `Your account "dave"`, "start using it right away", issuer + "/login"}},
		{SignInChanged, "Your sign-in settings on " + issuer + " were changed",
			map[string]string{"Name": "Bob", "Username": "bob", "Issuer": issuer},
			[]string{"Hi Bob,", `account "bob"`, "every other session", "contact your administrator"}},
		{EmailChanged, "The email address for your account on " + issuer + " was changed",
			map[string]string{"Name": "Bob", "Username": "bob", "Issuer": issuer},
			[]string{"Hi Bob,", `"bob" on`, "instead of this one", "your administrator"}},
		// No device value, hash or address of the attempt: the browser of the last good use and two times.
		{RememberEnded, "A browser on " + issuer + " no longer remembers you",
			map[string]string{"Name": "Alice", "Username": "alice", "Issuer": issuer, "Browser": "Firefox on Linux",
				"Made": "1 December 2026, 10:00 UTC", "At": "22 December 2026, 08:30 UTC"},
			[]string{"Hi Alice,", "(Firefox on Linux)", `"alice"`, "since 1 December 2026, 10:00 UTC", "On 22 December 2026, 08:30 UTC",
				"travelling, just sign in again", "change your\npassword, or ask your administrator to end your sign-ins"}},
	} {
		b, err := m.build(Message{To: "x@example.org", Template: tt.template, Data: tt.data}, time.Now())
		if err != nil {
			t.Fatalf("%s: %v", tt.template, err)
		}
		msg, err := mail.ReadMessage(strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		if got := msg.Header.Get("Subject"); got != tt.subject {
			t.Errorf("%s: subject %q", tt.template, got)
		}
		body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
		text := strings.ReplaceAll(string(body), "\r\n", "\n")
		for _, w := range tt.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", tt.template, w, text)
			}
		}
		if strings.Contains(text, "<no value>") {
			t.Errorf("%s: missing data:\n%s", tt.template, text)
		}
	}
}

// TestSendCounted: a send that fails, here at rendering and at connecting, counts as failed.
func TestSendCounted(t *testing.T) {
	srv, err := ParseURL("smtp://127.0.0.1:1?tls=none")
	if err != nil {
		t.Fatal(err)
	}
	m := New(srv, &mail.Address{Address: "idp@example.org"}, "example.org")
	const failed = `picoidp_mails_total{outcome="failed"}`
	before := metricstest.Scrape()
	_ = m.Send(context.Background(), Message{To: "a@example.org", Template: "no-such-template"})
	_ = m.Send(context.Background(), Message{To: "a@example.org", Template: Code, Data: map[string]string{"Code": "abcd-efgh"}})
	after := metricstest.Scrape()
	if d := metricstest.Value(after, failed) - metricstest.Value(before, failed); d != 2 {
		t.Errorf("failed moved by %v, want 2", d)
	}
}
