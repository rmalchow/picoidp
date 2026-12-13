package web

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

type signupSite struct {
	*site
	dir     *directory.Service
	acl     *access.Service
	gdb     *gorm.DB
	admin   directory.Actor
	signups directory.Folder
	crm     directory.Client
	log     *bytes.Buffer
	next    int
}

// post posts from an address not used before (through a trusted proxy), so that the sign-up
// address count of one test step does not throttle the next.
func (s *signupSite) post(t *testing.T, target string, form url.Values, hdr ...string) *http.Response {
	t.Helper()
	s.next++
	return s.do(t, "POST", target, "", form, append(hdr, "X-Forwarded-For", "198.51.100."+strconv.Itoa(s.next))...)
}

const crmReturn = "/oauth2/authorize?client_id=crm&state=x"

// signupSetup: the default opens sign-up into signups (approval as given); crm, without a settings row of its own until a theme is set, has a theme
// with the wordmark "Sales CRM"; uma holds write recursively on signups.
func signupSetup(t *testing.T, gdb *gorm.DB, approval bool) *signupSite {
	ctx := context.Background()
	lb := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(lb, nil))
	dir := directory.New(gdb, log)
	acl := access.New(gdb, dir)
	rec := &recorder{}
	a := auth.New(gdb, dir, auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil), rec,
		auth.Config{BaseURL: "https://www.idp.acmealias.org", AdminURL: "https://admin.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
	a.Approvers = func(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
		return acl.Holders(ctx, access.Write, id)
	}
	s := &signupSite{site: &site{mux: http.NewServeMux(), mail: rec}, dir: dir, acl: acl, gdb: gdb, log: lb}
	Mount(Deps{Auth: a, Dir: dir, Access: acl, OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp,
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}}).Base(s.mux)
	if _, err := dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
		t.Fatal(err)
	}
	admin, _ := dir.UserByLogin(ctx, "admin")
	s.admin = directory.Actor{ID: admin.ID, Name: "admin"}
	var err error
	if s.signups, err = dir.CreateFolder(ctx, s.admin, directory.RootID, "signups"); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.UpdatePolicy(ctx, s.admin, directory.PolicyPatch{
		AllowSignup: on(), RequireApproval: directory.Change[bool]{Set: true, Value: &approval},
		SignupFolderID: directory.Change[uuid.UUID]{Set: true, Value: &s.signups.ID},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if s.crm, _, err = dir.CreateClient(ctx, s.admin, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent, Slug: "crm", Name: "Sales CRM",
		GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}}); err != nil {
		t.Fatal(err)
	}
	uma, err := dir.CreateUser(ctx, s.admin, directory.RootID, directory.UserInput{Username: "uma", Email: "uma@example.org", DisplayName: "Uma Lindqvist", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acl.GrantAsSystem(ctx, s.signups.ID, uma.ID, access.Write, true); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *signupSite) themeCRM(t *testing.T) {
	t.Helper()
	w := "Sales CRM"
	if _, err := s.dir.UpdateTheme(context.Background(), s.admin, s.crm.ID, directory.ThemePatch{Wordmark: &w}); err != nil {
		t.Fatal(err)
	}
}

func ninaValues(ret string) url.Values {
	return url.Values{"username": {"nina"}, "email": {"nina@example.org"}, "display_name": {"Nina Ruiz"}, "return": {ret}}
}

// lastLink is the path and query of the last mail's link.
func (s *signupSite) lastLink(t *testing.T) string {
	t.Helper()
	if len(s.mail.sent) == 0 {
		t.Fatal("no mail")
	}
	u, err := url.Parse(field(s.mail.sent[len(s.mail.sent)-1], "Link"))
	if err != nil {
		t.Fatal(err)
	}
	return u.RequestURI()
}

func tokenOf(t *testing.T, link string) string {
	u, _ := url.Parse(link)
	return u.Query().Get("token")
}

func TestSignupPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		s := signupSetup(t, gdb, false)
		ctx := context.Background()

		// The link on /login, with the return target; hidden when closed.
		b := body(s.do(t, "GET", "/login?return="+url.QueryEscape(crmReturn), "", nil))
		if !strings.Contains(b, `href="/signup?return=%2Foauth2%2Fauthorize%3Fclient_id%3Dcrm%26state%3Dx">Create account</a>`) {
			t.Errorf("no sign-up link:\n%s", b)
		}
		// The form: crm's theme, no script.
		s.themeCRM(t)
		resp := s.do(t, "GET", "/signup?return="+url.QueryEscape(crmReturn), "", nil)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "<title>Create an account · Sales CRM</title>") || strings.Count(b, "<script") != 1 ||
			resp.Header.Get("Content-Security-Policy") != csp {
			t.Errorf("form: %d %s\n%s", resp.StatusCode, resp.Header.Get("Content-Security-Policy"), b)
		}

		// No password on the form; form errors keep the values.
		if strings.Contains(b, `type="password"`) {
			t.Error("a password field on the sign-up form")
		}
		v := ninaValues(crmReturn)
		v.Set("email", "Nina <nina@example.org>")
		resp = s.post(t, "/signup", v)
		if b := body(resp); resp.StatusCode != 400 || !strings.Contains(b, "Must be a bare address") || !strings.Contains(b, `value="Nina Ruiz"`) {
			t.Error("invalid email not refused at its field")
		}
		v = ninaValues(crmReturn)
		v.Set("username", "uma")
		if b := body(s.post(t, "/signup", v)); !strings.Contains(b, msgUsernameTaken) {
			t.Error("taken username")
		}
		if len(s.mail.sent) != 0 {
			t.Fatalf("mail for a refused form: %d", len(s.mail.sent))
		}
		// A known address: the same answer and a mail.
		v = ninaValues(crmReturn)
		v.Set("email", "uma@example.org")
		known := body(s.post(t, "/signup", v))
		resp = s.post(t, "/signup", ninaValues(crmReturn))
		fresh := body(resp)
		if resp.StatusCode != 200 || strings.ReplaceAll(known, "uma@example.org", "nina@example.org") != fresh ||
			!strings.Contains(fresh, "Check your email: nina@example.org") || len(s.mail.sent) != 2 {
			t.Errorf("known address answered differently:\n%s\n%s", known, fresh)
		}
		link := s.lastLink(t)

		// GET creates nothing, shows the account, in crm's theme.
		resp = s.do(t, "GET", link, "", nil)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, `<strong>nina</strong> <span class="who-sub">nina@example.org</span>`) ||
			!strings.Contains(b, "· Sales CRM</title>") || strings.Count(b, "<script") != 1 {
			t.Errorf("confirmation: %d\n%s", resp.StatusCode, b)
		}
		if _, err := s.dir.UserByLogin(ctx, "nina"); err == nil {
			t.Error("GET created the user")
		}
		form := url.Values{"token": {tokenOf(t, link)}}
		if resp := s.post(t, "/signup/verify", form, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site confirmation: %d", resp.StatusCode)
		}
		if _, err := s.dir.UserByLogin(ctx, "nina"); err == nil {
			t.Error("created cross-site")
		}

		// Created without a password; the sign-in flow continues at "Choose a password", then at
		// what the sign-in setting requires for crm (a second factor), without a confirm code.
		resp = s.post(t, "/signup/verify", form)
		flow := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/password-new" || sessionCookie(resp) != "" || flow == nil {
			t.Fatalf("created: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		n := len(s.mail.sent)
		resp = s.post(t, "/login/password-new", url.Values{"new": {"correct horse"}, "repeat": {"correct horse"}}, "Cookie", signInCookie+"="+flow.Value)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/enrol" || len(s.mail.sent) != n+1 || s.mail.sent[n].Template != mail.SignInChanged {
			t.Fatalf("password: %d %q, %d mails", resp.StatusCode, resp.Header.Get("Location"), len(s.mail.sent)-n)
		}
		nina, err := s.dir.UserByLogin(ctx, "nina")
		if err != nil || nina.FolderID != s.signups.ID || nina.Awaiting() {
			t.Fatalf("nina: %+v %v", nina, err)
		}
		var ev directory.AuditEvent
		s.gdb.Where("action = ? AND target_id = ?", "user.create", nina.ID).Take(&ev)
		var d map[string]any
		_ = json.Unmarshal([]byte(ev.Detail), &d)
		if d["via"] != "signup" || ev.ActorName != "nina" {
			t.Errorf("event: %s", ev.Detail)
		}
		// Again: created already, offering to sign in.
		if b := body(s.post(t, "/signup/verify", form)); !strings.Contains(b, msgSignupExists) || !strings.Contains(b, `href="/login?return=`) {
			t.Errorf("again:\n%s", b)
		}
		if b := body(s.do(t, "GET", "/signup/verify?token=nope", "", nil)); !strings.Contains(b, msgInvalidLink) || !strings.Contains(b, `href="/signup">Sign up again`) {
			t.Errorf("invalid:\n%s", b)
		}

		// A long return target is kept, and the link stays short (up to auth.MaxFlowReturn, which
		// keeps the flow cookie within what a browser keeps).
		long := "/oauth2/authorize?client_id=crm&state=" + strings.Repeat("x", 900)
		v = ninaValues(long)
		v.Set("username", "omar")
		v.Set("email", "omar@example.org")
		s.post(t, "/signup", v)
		if link := s.lastLink(t); len(tokenOf(t, link)) != 43 {
			t.Errorf("link %d characters", len(link))
		}
		resp = s.post(t, "/signup/verify", url.Values{"token": {tokenOf(t, s.lastLink(t))}})
		if flow := cookieOf(resp, signInCookie); resp.StatusCode != 303 || flow == nil {
			t.Fatalf("long return: %d", resp.StatusCode)
		} else if b := body(s.do(t, "GET", "/login/password-new", "", nil, "Cookie", signInCookie+"="+flow.Value)); !strings.Contains(b, strings.Repeat("x", 900)) {
			t.Errorf("long return lost:\n%.300s", b)
		}

		// Closed: GET /signup redirects to /login, the link is gone, POST is 403.
		off := directory.PolicyPatch{AllowSignup: directory.Change[bool]{Set: true, Value: new(false)}}
		if _, err := s.dir.UpdatePolicy(ctx, s.admin, off, nil); err != nil {
			t.Fatal(err)
		}
		if resp := s.do(t, "GET", "/signup?return=/profile/", "", nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?return=%2Fprofile%2F" {
			t.Errorf("closed form: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if b := body(s.do(t, "GET", "/login", "", nil)); strings.Contains(b, `href="/signup`) || strings.Contains(b, ">Create account</a>") {
			t.Error("link shown while closed")
		}
		v = ninaValues("/profile/")
		v.Set("username", "pat")
		if resp := s.post(t, "/signup", v); resp.StatusCode != 403 {
			t.Errorf("closed post: %d", resp.StatusCode)
		}
		if strings.Contains(s.log.String(), tokenOf(t, link)) {
			t.Error("token logged")
		}
	})
}

func TestSignupWithApproval(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		s := signupSetup(t, gdb, true)
		ctx := context.Background()
		s.post(t, "/signup", ninaValues(crmReturn))
		resp := s.post(t, "/signup/verify", url.Values{"token": {tokenOf(t, s.lastLink(t))}})
		b := body(resp)
		if resp.StatusCode != 200 || sessionCookie(resp) != "" || cookieOf(resp, signInCookie) != nil || !strings.Contains(b, msgCreatedAwaiting) {
			t.Fatalf("awaiting: %d\n%s", resp.StatusCode, b)
		}
		nina, _ := s.dir.UserByLogin(ctx, "nina")
		var to []string
		for _, m := range s.mail.sent {
			if m.Template == mail.SignupApproval {
				to = append(to, m.To)
				if field(m, "Link") != "https://admin.idp.acmealias.org/admin/objects/"+nina.ID.String()+"/attributes" {
					t.Errorf("approval link: %s", field(m, "Link"))
				}
			}
		}
		slices.Sort(to)
		if !slices.Equal(to, []string{"admin@example.org", "uma@example.org"}) {
			t.Errorf("approvers mailed: %v", to)
		}
		// No password yet, and no sign-in code while awaiting: the password page, which refuses.
		n := len(s.mail.sent)
		resp = s.post(t, "/login", url.Values{"login": {"nina"}, "return": {crmReturn}})
		if resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login/password") || len(s.mail.sent) != n {
			t.Errorf("awaiting, page 1: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp = s.post(t, "/login", url.Values{"login": {"nina"}, "password": {"wrong horse"}})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgBadCredentials) {
			t.Errorf("awaiting, wrong password: %d", resp.StatusCode)
		}
	})
}
