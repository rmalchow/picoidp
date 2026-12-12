// Package mail sends the idp's plain-text emails over SMTP (IDP_SMTP_URL).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"embed"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"sync"
	"text/template"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
)

// TLS modes of a Server.
const (
	TLSImplicit = "implicit" // smtps://
	TLSStartTLS = "starttls" // smtp://, STARTTLS required
	TLSNone     = "none"     // smtp://…?tls=none, no credentials
)

// Server is a parsed IDP_SMTP_URL. String() is safe to log.
type Server struct {
	Host     string // host name, for TLS verification
	Addr     string // host:port
	TLS      string
	user     string
	password string
}

func (s Server) String() string { return s.Addr + " tls=" + s.TLS }

// ParseURL reads IDP_SMTP_URL. Its errors never contain the URL, which may carry a password.
func ParseURL(raw string) (Server, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return Server{}, errors.New("must be a URL such as smtps://user:password@mail.example.org")
	}
	s := Server{Host: u.Hostname()}
	port := u.Port()
	switch u.Scheme {
	case "smtps":
		s.TLS = TLSImplicit
		if port == "" {
			port = "465"
		}
	case "smtp":
		s.TLS = TLSStartTLS
		if port == "" {
			port = "587"
		}
	default:
		return Server{}, errors.New("scheme must be smtps or smtp")
	}
	if u.Path != "" && u.Path != "/" {
		return Server{}, errors.New("must not have a path")
	}
	for k, v := range u.Query() {
		if k != "tls" || len(v) != 1 || v[0] != "none" || s.TLS != TLSStartTLS {
			return Server{}, errors.New("the only query parameter allowed is tls=none, with smtp://")
		}
		s.TLS = TLSNone
	}
	if u.User != nil {
		if s.TLS == TLSNone {
			return Server{}, errors.New("tls=none is not allowed together with credentials")
		}
		s.user = u.User.Username()
		s.password, _ = u.User.Password()
	}
	s.Addr = net.JoinHostPort(s.Host, port)
	return s, nil
}

//go:embed templates/*/*.txt
var templateFS embed.FS

// Templates of the messages.
const (
	// Code: Name, Issuer, Code (a mail code; never in the subject).
	Code = "code"
	// Welcome: Name, Username, Issuer, Link (the sign-in page); no secret.
	Welcome = "welcome"
	// SignInChanged: Name, Username, Issuer.
	SignInChanged = "signin-changed"
	// SignupVerify carries only Issuer and Link: nothing the person signing up typed.
	SignupVerify = "signup-verify"
	// SignupApproval: Name (the approver), NewName, Username, Email, Folder, Issuer, Link, ListLink.
	SignupApproval = "signup-approval"
	// SignupApproved: Name, Username, Issuer, Link.
	SignupApproved = "signup-approved"
	// EmailChanged: Name, Username, Issuer; sent to the old address, never naming the new one.
	EmailChanged = "email-changed"
	// RememberEnded: Name, Username, Issuer, Browser and System (of the remembered sign-in's last
	// good use, "" when unknown), Made, At (*time.Time: when it was made, when the mismatch
	// happened); never a device value, hash or address (known-browser design.md).
	RememberEnded = "remember-ended"
	// MembershipRequest, to a decider: Name, Requester (display name), Username, Group, Kind (join or
	// extend), Expires (*time.Time, extend: the current expiry), Issuer, Link (Pending approvals);
	// never the reason.
	MembershipRequest = "membership-request"
	// MembershipDecided, to the requester: Name, Group, Outcome (approved or declined), Expires
	// (*time.Time, approved: the new expiry, nil for none), Issuer, Link (My profile's Groups).
	MembershipDecided = "membership-decided"
)

// templates are parsed once per offered language, at start (i18n-sign-in design.md Decision 7):
// templates/<lang>/<name>.txt, each defining subject and body. A field the data lacks is an
// error, not "<no value>".
var templates = func() map[string]map[string]*template.Template {
	all := map[string]map[string]*template.Template{}
	for _, lang := range i18n.Offered {
		m := map[string]*template.Template{}
		for _, name := range Names {
			m[name] = template.Must(template.New(name+".txt").Option("missingkey=error").Funcs(funcs(lang)).
				ParseFS(templateFS, "templates/"+lang+"/"+name+".txt"))
		}
		all[lang] = m
	}
	return all
}()

// Names are every template's name.
var Names = []string{Code, Welcome, SignInChanged, SignupVerify, SignupApproval, SignupApproved, EmailChanged, RememberEnded,
	MembershipRequest, MembershipDecided}

// funcs are the templates' functions for lang: date writes an instant (a time.Time or a
// *time.Time; "" for nil) as a mail states it, in UTC.
func funcs(lang string) template.FuncMap {
	return template.FuncMap{"date": func(v any) string {
		switch t := v.(type) {
		case time.Time:
			return i18n.Date(lang, t)
		case *time.Time:
			if t == nil {
				return ""
			}
			return i18n.Date(lang, *t)
		}
		return fmt.Sprint(v)
	}}
}

// Message is one email: a template rendered in Lang (an offered language; anything else is
// English) with Data (Name, Issuer, Link, and the fields its template names).
type Message struct {
	To       string
	Template string
	Lang     string
	Data     map[string]any
}

// Mailer sends messages and tracks the background jobs that do.
type Mailer struct {
	srv    Server
	from   *mail.Address
	domain string // Message-ID domain: the host name of IDP_BASE_URL
	wg     sync.WaitGroup
}

// New returns a mailer sending through srv as from. domain is the host name of the public URL.
func New(srv Server, from *mail.Address, domain string) *Mailer {
	return &Mailer{srv: srv, from: from, domain: domain}
}

// Go runs job in a tracked goroutine and returns at once; Wait waits for every such job.
func (m *Mailer) Go(job func(ctx context.Context)) {
	m.wg.Go(func() { job(context.Background()) })
}

// Wait returns when every job started by Go has finished.
func (m *Mailer) Wait() { m.wg.Wait() }

// Send delivers one message synchronously, within 30 seconds.
// Every call is counted in the metrics, sent or failed.
func (m *Mailer) Send(ctx context.Context, msg Message) (err error) {
	defer func() { metrics.Mail(err) }()
	body, err := m.build(msg, time.Now())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	d := &net.Dialer{Timeout: 10 * time.Second}
	tlsConf := &tls.Config{ServerName: m.srv.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if m.srv.TLS == TLSImplicit {
		conn, err = (&tls.Dialer{NetDialer: d, Config: tlsConf}).DialContext(ctx, "tcp", m.srv.Addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", m.srv.Addr)
	}
	if err != nil {
		return err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, m.srv.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello(m.domain); err != nil {
		return err
	}
	if m.srv.TLS == TLSStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err := c.StartTLS(tlsConf); err != nil {
			return err
		}
	}
	if m.srv.user != "" {
		if err := c.Auth(smtp.PlainAuth("", m.srv.user, m.srv.password, m.srv.Host)); err != nil {
			return err
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return err
	}
	if err := c.Rcpt(msg.To); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// build renders msg into a complete RFC 5322 message.
func (m *Mailer) build(msg Message, now time.Time) ([]byte, error) {
	set, ok := templates[msg.Lang]
	if !ok {
		set = templates["en"]
	}
	t, ok := set[msg.Template]
	if !ok {
		return nil, fmt.Errorf("unknown mail template %q", msg.Template)
	}
	var subject, text bytes.Buffer
	if err := t.ExecuteTemplate(&subject, "subject", msg.Data); err != nil {
		return nil, err
	}
	if err := t.ExecuteTemplate(&text, "body", msg.Data); err != nil {
		return nil, err
	}
	to := (&mail.Address{Address: msg.To}).String()
	var b bytes.Buffer
	for _, h := range [][2]string{
		{"From", m.from.String()},
		{"To", to},
		{"Subject", mime.QEncoding.Encode("utf-8", strings.TrimSpace(subject.String()))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + m.domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "quoted-printable"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.TrimLeft(text.String(), "\n"))); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
