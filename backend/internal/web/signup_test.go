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

// signupSetup: the default opens sign-up into signups (approval as given) and lets clients
// override everything; crm, without a settings row of its own until a theme is set, has a theme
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
	Mount(Deps{Auth: a, Dir: dir, Access: acl, Log: log, Profile: testApp,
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
	if _, _, err := dir.UpdatePolicy(ctx, s.admin, directory.DefaultSettingsID, directory.PolicyPatch{
		AllowSignup: on(), RequireApproval: directory.Change[bool]{Set: true, Value: &approval},
		SignupFolderID: directory.Change[uuid.UUID]{Set: true, Value: &s.signups.ID}, Overridable: &directory.PolicyFields,
	}); err != nil {
		t.Fatal(err)
	}
	if s.crm, _, err = dir.CreateClient(ctx, s.admin, directory.RootID, directory.ClientInput{Slug: "crm", Name: "Sales CRM",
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
	return url.Values{"username": {"nina"}, "email": {"nina@example.org"}, "display_name": {"Nina Ruiz"},
		"new": {"correct horse"}, "repeat": {"correct horse"}, "return": {ret}}
}

// lastLink is the path and query of the last mail's link.
func (s *signupSite) lastLink(t *testing.T) string {
	t.Helper()
	if len(s.mail.sent) == 0 {
		t.Fatal("no mail")
	}
	u, err := url.Parse(s.mail.sent[len(s.mail.sent)-1].Data["Link"])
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
		if !strings.Contains(b, `href="/signup?return=%2Foauth2%2Fauthorize%3Fclient_id%3Dcrm%26state%3Dx">Create one</a>`) {
			t.Errorf("no sign-up link:\n%s", b)
		}
		// The form: crm's theme, no script.
		s.themeCRM(t)
		resp := s.do(t, "GET", "/signup?return="+url.QueryEscape(crmReturn), "", nil)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "<title>Create an account · Sales CRM</title>") || strings.Contains(b, "<script") ||
			resp.Header.Get("Content-Security-Policy") != csp {
			t.Errorf("form: %d %s\n%s", resp.StatusCode, resp.Header.Get("Content-Security-Policy"), b)
		}

		// Form errors keep the values, never the passwords.
		v := ninaValues(crmReturn)
		v.Set("repeat", "other horse")
		resp = s.post(t, "/signup", v)
		b = body(resp)
		if resp.StatusCode != 400 || !strings.Contains(b, msgSignupMismatch) || !strings.Contains(b, `value="nina@example.org"`) ||
			!strings.Contains(b, `value="Nina Ruiz"`) || strings.Contains(b, "correct horse") {
			t.Errorf("mismatch: %d\n%s", resp.StatusCode, b)
		}
		v = ninaValues(crmReturn)
		v.Set("email", "Nina <nina@example.org>")
		if resp := s.post(t, "/signup", v); resp.StatusCode != 400 || !strings.Contains(body(resp), "Must be a bare address") {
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
			!strings.Contains(fresh, "Check your email. We sent a link to nina@example.org; it works for 24 hours.") || len(s.mail.sent) != 2 {
			t.Errorf("known address answered differently:\n%s\n%s", known, fresh)
		}
		link := s.lastLink(t)

		// GET creates nothing, shows the account, in crm's theme.
		resp = s.do(t, "GET", link, "", nil)
		b = body(resp)
		if resp.StatusCode != 200 || !strings.Contains(b, "Create the account <strong>nina</strong> (nina@example.org)?") ||
			!strings.Contains(b, "· Sales CRM</title>") || strings.Contains(b, "<script") {
			t.Errorf("confirmation: %d\n%s", resp.StatusCode, b)
		}
		if _, err := s.dir.UserByLogin(ctx, "nina"); err == nil {
			t.Error("GET created the user")
		}
		form := url.Values{"token": {tokenOf(t, link)}, "password": {"wrong horse"}}
		resp = s.post(t, "/signup/verify", form)
		if b := body(resp); resp.StatusCode != 400 || !strings.Contains(b, msgWrongPassword) {
			t.Errorf("wrong password: %d\n%s", resp.StatusCode, b)
		}
		form.Set("password", "correct horse")
		if resp := s.post(t, "/signup/verify", form, "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site confirmation: %d", resp.StatusCode)
		}
		if _, err := s.dir.UserByLogin(ctx, "nina"); err == nil {
			t.Error("created without the password or cross-site")
		}

		// Created, signed in, back to crm's authorization request; crm is the audit scope.
		resp = s.post(t, "/signup/verify", form)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != crmReturn || sessionCookie(resp) == "" {
			t.Fatalf("created: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		nina, err := s.dir.UserByLogin(ctx, "nina")
		if err != nil || nina.FolderID != s.signups.ID || nina.Awaiting() {
			t.Fatalf("nina: %+v %v", nina, err)
		}
		var ev directory.AuditEvent
		s.gdb.Where("action = ? AND target_id = ?", "user.create", nina.ID).Take(&ev)
		var d map[string]any
		_ = json.Unmarshal([]byte(ev.Detail), &d)
		if d["client_id"] != "crm" || d["via"] != "signup" || ev.ActorName != "nina" {
			t.Errorf("event: %s", ev.Detail)
		}
		// Again: created already, offering to sign in.
		if b := body(s.post(t, "/signup/verify", form)); !strings.Contains(b, msgSignupExists) || !strings.Contains(b, `href="/login?return=`) {
			t.Errorf("again:\n%s", b)
		}
		if b := body(s.do(t, "GET", "/signup/verify?token=nope", "", nil)); !strings.Contains(b, msgInvalidLink) || !strings.Contains(b, `href="/signup">Sign up again`) {
			t.Errorf("invalid:\n%s", b)
		}

		// A long return target is kept, and the link stays short.
		long := "/oauth2/authorize?client_id=crm&state=" + strings.Repeat("x", 2000)
		v = ninaValues(long)
		v.Set("username", "omar")
		v.Set("email", "omar@example.org")
		s.post(t, "/signup", v)
		if link := s.lastLink(t); len(tokenOf(t, link)) != 43 {
			t.Errorf("link %d characters", len(link))
		}
		resp = s.post(t, "/signup/verify", url.Values{"token": {tokenOf(t, s.lastLink(t))}, "password": {"correct horse"}})
		if resp.StatusCode != 303 || resp.Header.Get("Location") != long {
			t.Errorf("long return: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}

		// Closed: GET /signup redirects to /login, the link is gone, POST is 403.
		off := directory.PolicyPatch{AllowSignup: directory.Change[bool]{Set: true, Value: new(false)}}
		if _, _, err := s.dir.UpdatePolicy(ctx, s.admin, directory.DefaultSettingsID, off); err != nil {
			t.Fatal(err)
		}
		if resp := s.do(t, "GET", "/signup?return=/profile/", "", nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/login?return=%2Fprofile%2F" {
			t.Errorf("closed form: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if b := body(s.do(t, "GET", "/login", "", nil)); strings.Contains(b, "Create one") {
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
		resp := s.post(t, "/signup/verify", url.Values{"token": {tokenOf(t, s.lastLink(t))}, "password": {"correct horse"}})
		b := body(resp)
		if resp.StatusCode != 200 || sessionCookie(resp) != "" || !strings.Contains(b, msgCreatedAwaiting) {
			t.Fatalf("awaiting: %d\n%s", resp.StatusCode, b)
		}
		nina, _ := s.dir.UserByLogin(ctx, "nina")
		var to []string
		for _, m := range s.mail.sent {
			if m.Template == mail.SignupApproval {
				to = append(to, m.To)
				if m.Data["Link"] != "https://admin.idp.acmealias.org/admin/objects/"+nina.ID.String()+"/attributes" {
					t.Errorf("approval link: %s", m.Data["Link"])
				}
			}
		}
		slices.Sort(to)
		if !slices.Equal(to, []string{"admin@example.org", "uma@example.org"}) {
			t.Errorf("approvers mailed: %v", to)
		}
		// The awaiting sign-in page, only with the right password.
		resp = s.post(t, "/login", url.Values{"login": {"nina"}, "password": {"correct horse"}, "return": {crmReturn}})
		if b := body(resp); resp.StatusCode != 403 || !strings.Contains(b, msgAwaiting) || sessionCookie(resp) != "" {
			t.Errorf("awaiting sign-in: %d\n%s", resp.StatusCode, b)
		}
		resp = s.post(t, "/login", url.Values{"login": {"nina"}, "password": {"wrong horse"}})
		if b := body(resp); resp.StatusCode != 401 || !strings.Contains(b, msgBadCredentials) {
			t.Errorf("awaiting, wrong password: %d", resp.StatusCode)
		}
	})
}
