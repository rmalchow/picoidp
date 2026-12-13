package web

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// The authentication "Client band" requirement (signin-client-chip), one test per scenario.

const jellyfinCB = "https://jellyfin.example/sso/cb"

// bandFixture is newThemedFixture with jellyfin (an uploaded logo) and sign-up open
// into the root folder. wiki ("Team wiki") has no logo; crm has a theme with a logo and an accent.
type bandFixture struct {
	*themedFixture
	jellyfin directory.Client
}

func newBandFixture(t *testing.T, gdb *gorm.DB) *bandFixture {
	t.Helper()
	ctx := context.Background()
	f := &bandFixture{themedFixture: newThemedFixture(t, gdb)}
	var err error
	if f.jellyfin, _, err = f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
		Slug: "jellyfin", Name: "Jellyfin", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{jellyfinCB},
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.dir.AddClientPrincipal(ctx, directory.System, f.jellyfin.ID, directory.RootID); err != nil {
		t.Fatal(err)
	}
	if f.jellyfin, err = f.dir.SetClientLogoImage(ctx, directory.System, f.jellyfin.ID, clientLogoUpload(t)); err != nil {
		t.Fatal(err)
	}
	root := directory.RootID
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.PolicyPatch{
		AllowSignup: on(), SignupFolderID: directory.Change[uuid.UUID]{Set: true, Value: &root},
	}, nil); err != nil {
		t.Fatal(err)
	}
	return f
}

func jellyfinAuth() string {
	return authorizeURL("client_id", "jellyfin", "redirect_uri", jellyfinCB)
}

func loginFor(ret string) string { return "/login?return=" + url.QueryEscape(ret) }

// bandOf is the band's markup in page, "" for none.
func bandOf(page string) string {
	i := strings.Index(page, `<p class="client-band">`)
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], "</p>")
	return page[i : i+j+len("</p>")]
}

// wantBand checks that page shows the band for name, read with lead.
func wantBand(t *testing.T, what, page, lead, name string) string {
	t.Helper()
	b := bandOf(page)
	if b == "" {
		t.Errorf("%s: no band", what)
		return ""
	}
	// One sentence for assistive technology, the name alone for the eye (i18n-sign-in design.md
	// Decision 2): the word order is the language's.
	if !strings.Contains(b, `<span class="visually-hidden">`+lead+` `+name+`</span><span aria-hidden="true">`+name+`</span></span>`) {
		t.Errorf("%s: band does not read %q %q: %s", what, lead, name, b)
	}
	return b
}

func wantNoBand(t *testing.T, what, page string) {
	t.Helper()
	if b := bandOf(page); b != "" {
		t.Errorf("%s: band shown: %s", what, b)
	}
}

func TestBandClientWithLogo(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		page := body(f.do(t, "GET", loginFor(jellyfinAuth()), "", nil))
		b := wantBand(t, "jellyfin", page, "Signing in to", "Jellyfin")
		if !strings.Contains(b, `<img src="/client-logos/`+f.jellyfin.ID.String()+`?v=`) || !strings.Contains(b, `" alt="">`) || !strings.Contains(b, `aria-hidden="true"`) ||
			strings.Contains(b, "<a ") {
			t.Errorf("band: %s", b)
		}
		// At the top of the card, above the heading.
		if i, h := strings.Index(page, `<main class="card">`), strings.Index(page, "<h1>"); i < 0 || !strings.HasPrefix(strings.TrimSpace(page[i+len(`<main class="card">`):]), `<p class="client-band">`) || strings.Index(page, b) > h {
			t.Error("band is not the first thing in the card")
		}
	})
}

func TestBandClientWithoutLogo(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		b := wantBand(t, "wiki", body(f.do(t, "GET", loginFor(authorizeURL()), "", nil)), "Signing in to", "Team wiki")
		if !strings.Contains(b, `class="client-logo none"`) || !strings.Contains(b, "<svg viewBox=\"0 0 24 24\"") || strings.Contains(b, "<img") {
			t.Errorf("no generic icon: %s", b)
		}
	})
}

func TestBandUnvalidatedRequest(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		wantNoBand(t, "unknown client", body(f.do(t, "GET", loginFor(authorizeURL("client_id", "payroll")), "", nil)))
		wantNoBand(t, "no redirect_uri", body(f.do(t, "GET", loginFor("/oauth2/authorize?client_id=jellyfin"), "", nil)))
		// A foreign redirect URI: no band, the client's theme still.
		page := body(f.do(t, "GET", loginFor(authorizeURL("client_id", "crm", "redirect_uri", "https://evil.example/cb")), "", nil))
		wantNoBand(t, "foreign redirect URI", page)
		if keyOf(page) != f.crm.ID.String() {
			t.Errorf("foreign redirect URI: theme %q, want crm's", keyOf(page))
		}
	})
}

func TestBandLaterPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		// alice: second factor pending.
		f.enrolTOTP(t, f.login(t, "alice"))
		resp := f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {jellyfinAuth()}})
		p := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != "/login/mfa" || p == nil {
			t.Fatalf("password step: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		wantBand(t, "/login/mfa", body(f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})), "Signing in to", "Jellyfin")

		// bob: his address is not verified, a confirm code is pending.
		f.setVerified(t, "bob", false)
		v := toCodeStep(t, f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {jellyfinAuth()}}))
		wantBand(t, "/login/code", body(f.send(t, "GET", "/login/code", nil, []*http.Cookie{v})), "Signing in to", "Jellyfin")
	})
}

func TestBandSignupPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		wantBand(t, "/signup", body(f.do(t, "GET", "/signup?return="+url.QueryEscape(jellyfinAuth()), "", nil)), "Creating an account for", "Jellyfin")
		resp := f.do(t, "POST", "/signup", "", ninaValues(jellyfinAuth()))
		if resp.StatusCode != 200 || len(f.mail.sent) != 1 {
			t.Fatalf("sign-up: %d, %d mails", resp.StatusCode, len(f.mail.sent))
		}
		link, err := url.Parse(field(f.mail.sent[0], "Link"))
		if err != nil {
			t.Fatal(err)
		}
		resp = f.do(t, "GET", link.RequestURI(), "", nil)
		if page := body(resp); resp.StatusCode != 200 || !strings.Contains(page, "<strong>nina</strong>") {
			t.Fatalf("confirmation: %d\n%s", resp.StatusCode, page)
		} else {
			wantBand(t, "/signup/verify", page, "Creating an account for", "Jellyfin")
		}
		// "Signing in to" on the sign-in page of the same request.
		wantBand(t, "/login", body(f.do(t, "GET", loginFor(jellyfinAuth()), "", nil)), "Signing in to", "Jellyfin")
		// And on the password page that follows the first page.
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "return": {jellyfinAuth()}})
		name := cookieOf(resp, signInCookie)
		if resp.StatusCode != 303 || name == nil {
			t.Fatalf("first page: %d", resp.StatusCode)
		}
		page := body(f.do(t, "GET", resp.Header.Get("Location"), "", nil, "Cookie", signInCookie+"="+name.Value))
		wantBand(t, "/login/password", page, "Signing in to", "Jellyfin")
	})
}

func TestBandPagesWithout(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		for _, target := range []string{
			"/login",
			loginFor("/profile/"),
		} {
			resp := f.do(t, "GET", target, "", nil)
			if page := body(resp); resp.StatusCode != 200 {
				t.Errorf("%s: %d", target, resp.StatusCode)
			} else {
				wantNoBand(t, target, page)
			}
		}
		// The sign-out confirmation for jellyfin.
		resp := f.do(t, "GET", "/oauth2/logout?client_id=jellyfin", f.loginFor(t, "bob", jellyfinAuth(), ""), nil)
		if page := body(resp); resp.StatusCode != 200 || !strings.Contains(page, `action="/oauth2/logout"`) {
			t.Errorf("sign-out confirmation: %d", resp.StatusCode)
		} else {
			wantNoBand(t, "sign-out confirmation", page)
		}
	})
}

// The page reporting an internal error is drawn in the built-in look and looks nothing up: no band
// even for a request the endpoint identifies.
func TestBandErrorPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		log := slog.New(slog.DiscardHandler)
		h := &handler{dir: f.dir, oidc: oidc.New(gdb, f.dir, f.a, testKeys, testIssuer, "", log), log: log}
		r := httptest.NewRequest("GET", jellyfinAuth(), nil)
		if h.clientBand(r, &view{}) == nil {
			t.Fatal("no band for the identified request")
		}
		if b := h.clientBand(r, &view{builtin: true}); b != nil {
			t.Errorf("error page: band %+v", b)
		}
		w := httptest.NewRecorder()
		h.fail(w, r, errors.New("test failure"))
		if w.Code != 500 {
			t.Errorf("fail: %d", w.Code)
		}
		wantNoBand(t, "error page", w.Body.String())
	})
}

func TestBandAdminClient(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "https://"+adminHost)
		ret := "/oauth2/authorize?" + url.Values{"client_id": {oidc.AdminClientSlug}, "redirect_uri": {"https://" + adminHost + "/admin/login/callback"},
			"response_type": {"code"}, "scope": {"openid"}, "state": {"s"}}.Encode()
		resp := f.req("GET", baseHost, loginFor(ret), nil)
		if page := body(resp); resp.StatusCode != 200 {
			t.Errorf("admin sign-in: %d", resp.StatusCode)
		} else {
			wantNoBand(t, "admin sign-in", page)
		}
	})
}

func TestBandClientChangedDuringFlow(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		f.enrolTOTP(t, f.login(t, "alice"))
		p := cookieOf(f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {jellyfinAuth()}}), signInCookie)
		if p == nil {
			t.Fatal("no pending sign-in")
		}
		wantBand(t, "before", body(f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})), "Signing in to", "Jellyfin")
		other := []string{"https://jellyfin.example/other"}
		if _, err := f.dir.UpdateClient(context.Background(), directory.System, f.jellyfin.ID, directory.ClientPatch{RedirectURIs: &other}); err != nil {
			t.Fatal(err)
		}
		resp := f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {"abcdef"}}, []*http.Cookie{p})
		if page := body(resp); resp.StatusCode != 401 {
			t.Errorf("wrong code: %d", resp.StatusCode)
		} else {
			wantNoBand(t, "after the redirect URI is removed", page)
		}
	})
}

// clientLogoUpload is an uploaded client logo, normalised as the admin API stores it.
func clientLogoUpload(t *testing.T) directory.ThemeImage {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for x := range 64 {
		for y := range 64 {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	out, err := directory.NormalizeClientLogo(context.Background(), b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBandBesideThemedPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		if _, err := f.dir.SetClientLogoImage(context.Background(), directory.System, f.crm.ID, clientLogoUpload(t)); err != nil {
			t.Fatal(err)
		}
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		resp := f.do(t, "GET", loginFor(crmAuth), "", nil)
		page := body(resp)
		b := wantBand(t, "crm", page, "Signing in to", "Sales CRM")
		if !strings.Contains(b, `<img src="/client-logos/`+f.crm.ID.String()+`?v=`) || strings.Contains(b, "style=") {
			t.Errorf("band: %s", b)
		}
		// The theme's logo stays in the header.
		if !strings.Contains(page, `<img class="brand-logo" src="/theme/`) || keyOf(page) != f.crm.ID.String() {
			t.Error("theme logo not in the header")
		}
		plain := f.do(t, "GET", "/login", "", nil)
		if got, want := resp.Header.Get("Content-Security-Policy"), plain.Header.Get("Content-Security-Policy"); got != want || got == "" {
			t.Errorf("CSP with band %q, without %q", got, want)
		}
	})
}

func TestBandNameEscaped(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		name := "<b>Wiki</b>" + strings.Repeat("x", 110)
		if _, _, err := f.dir.CreateClient(context.Background(), directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
			Slug: "long", Name: name, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://long.example/cb"},
		}); err != nil {
			t.Fatal(err)
		}
		page := body(f.do(t, "GET", loginFor(authorizeURL("client_id", "long", "redirect_uri", "https://long.example/cb")), "", nil))
		wantBand(t, "long name", page, "Signing in to", "&lt;b&gt;Wiki&lt;/b&gt;"+strings.Repeat("x", 110))
		if strings.Contains(page, "<b>Wiki</b>") {
			t.Error("name not escaped")
		}
	})
}

// The /oauth2/authorize page refusing a signed-in user continues that request: it shows the band.
func TestBandDeniedPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		resp := f.do(t, "GET", crmAuth, f.loginFor(t, "alice", crmAuth, ""), nil)
		page := body(resp)
		if resp.StatusCode != 403 || !strings.Contains(page, "No access to Sales CRM") {
			t.Fatalf("denied: %d\n%s", resp.StatusCode, page)
		}
		// The refused account as a card, a no-entry sign and no sentence about signing out (sign-in-pages-situation).
		if !strings.Contains(page, `<span class="mark deny" aria-hidden="true"><svg`) || !strings.Contains(page, `<span class="who-sub">alice</span>`) ||
			strings.Contains(page, "wrong account") {
			t.Errorf("denied page: %s", page)
		}
		wantBand(t, "denied", page, "Signing in to", "Sales CRM")
	})
}

// A band whose client cannot be read is left out; the page is served, and the log names the error
// only, never the request (it carries state, nonce and code_challenge).
func TestBandLookupError(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		lb := &bytes.Buffer{}
		log := slog.New(slog.NewTextHandler(lb, nil))
		mux := http.NewServeMux()
		Mount(Deps{Auth: f.a, Dir: f.dir, Access: access.New(gdb, f.dir), OIDC: oidc.New(gdb, f.dir, f.a, testKeys, testIssuer, "", log),
			Log: log, Profile: testApp}).Base(mux)
		var fail atomic.Bool
		if err := gdb.Callback().Query().Before("gorm:query").Register("test:fail-clients", func(db *gorm.DB) {
			if !fail.Load() {
				return
			}
			for _, j := range db.Statement.Joins { // the loaders join the kind row: "JOIN clients k …"
				if strings.Contains(j.Name, "JOIN clients ") {
					_ = db.AddError(errors.New("clients unreadable"))
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		fail.Store(true)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", loginFor(jellyfinAuth()), nil))
		fail.Store(false)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `name="login"`) {
			t.Fatalf("page not served: %d", w.Code)
		}
		wantNoBand(t, "lookup error", w.Body.String())
		logged := lb.String()
		if !strings.Contains(logged, "client band not read") || !strings.Contains(logged, "clients unreadable") {
			t.Errorf("not logged: %s", logged)
		}
		for _, s := range []string{"jellyfin.example", "state=", "xyz", "code_challenge"} {
			if strings.Contains(logged, s) {
				t.Errorf("log holds %q: %s", s, logged)
			}
		}
	})
}

// A signed-in session stepped up for jellyfin's validated request at /login/mfa?return=… shows the
// band, as the pending sign-in's page does ("Later pages of the flow").
func TestBandStepUp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newBandFixture(t, gdb)
		cookie := f.loginFor(t, "alice", jellyfinAuth(), "")
		f.enrolTOTP(t, cookie)
		setSecondFactors(t, f.dir, "totp", "passkey")
		u := location(t, f.do(t, "GET", jellyfinAuth(), cookie, nil))
		if u.Path != "/login/mfa" || u.Query().Get("return") == "" {
			t.Fatalf("authorize: %s", u)
		}
		resp := f.do(t, "GET", u.RequestURI(), cookie, nil)
		page := body(resp)
		if resp.StatusCode != 200 || !strings.Contains(page, `value="totp"`) {
			t.Fatalf("step-up page: %d\n%s", resp.StatusCode, page)
		}
		wantBand(t, "step-up", page, "Signing in to", "Jellyfin")
	})
}
