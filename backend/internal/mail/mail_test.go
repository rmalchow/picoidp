package mail

import (
	"io"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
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
	link := "https://www.idp.acmealias.org/password/reset?token=abc-DEF_123"
	b, err := m.build(Message{To: "alice@example.org", Template: Reset, Data: map[string]string{
		"Name": "Alice", "Issuer": "https://www.idp.acmealias.org", "Link": link,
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
		"Subject": "Reset your password", "Content-Transfer-Encoding": "quoted-printable",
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
