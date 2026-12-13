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
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestPageClient(t *testing.T) {
	crmAuth := "/oauth2/authorize?client_id=crm&state=x"
	q := url.QueryEscape
	crm := "crm"
	empty := ""
	for _, c := range []struct {
		method, target string
		form           url.Values
		v              view
		want           string
	}{
		{"GET", "/login?return=" + q(crmAuth), nil, view{}, "crm"},
		{"GET", "/login?return=/profile/", nil, view{}, ""},
		{"GET", "/login?return=" + q("//evil/oauth2/authorize?client_id=crm"), nil, view{}, ""},
		{"GET", "/login?return=" + q("/oauth2/authorize/../x?client_id=crm"), nil, view{}, ""},
		{"POST", "/login", url.Values{"return": {crmAuth}}, view{}, "crm"},
		{"GET", "/login/password?return=" + q(crmAuth), nil, view{}, "crm"},
		{"POST", "/login/password", url.Values{"return": {crmAuth}}, view{}, "crm"},
		{"POST", "/login/passkey", url.Values{"return": {crmAuth}}, view{}, "crm"},
		{"GET", "/logout?return=" + q(crmAuth), nil, view{}, ""},
		{"GET", "/login/mfa", nil, view{MFA: &auth.Pending{Return: crmAuth}}, "crm"},
		{"GET", "/login/mfa", nil, view{MFA: &auth.Pending{Return: "/profile/"}}, ""},
		{"GET", "/login/code", nil, view{Flow: &auth.FlowPage{Return: crmAuth}}, "crm"},
		{"GET", "/login/code", nil, view{Flow: &auth.FlowPage{Return: "/profile/"}}, ""},
		{"GET", "/login/password-new", nil, view{Flow: &auth.FlowPage{Return: crmAuth}}, "crm"},
		{"GET", "/login/code?return=" + q(crmAuth), nil, view{}, ""},
		{"GET", "/oauth2/authorize?client_id=crm", nil, view{}, "crm"},
		{"GET", "/oauth2/logout?client_id=crm", nil, view{}, "crm"},
		{"POST", "/oauth2/logout", url.Values{"client_id": {"crm"}}, view{}, "crm"},
		{"GET", "/oauth2/logout?client_id=other", nil, view{client: &crm}, "crm"},
		{"GET", "/oauth2/logout?client_id=crm", nil, view{client: &empty}, ""},
		{"GET", "/oauth2/authorize?client_id=crm", nil, view{builtin: true}, ""},
	} {
		var r *http.Request
		if c.form != nil {
			r = httptest.NewRequest(c.method, c.target, strings.NewReader(c.form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		} else {
			r = httptest.NewRequest(c.method, c.target, nil)
		}
		if got := (&handler{}).pageClient(r, &c.v); got != c.want {
			t.Errorf("%s %s: %q, want %q", c.method, c.target, got, c.want)
		}
	}
	for in, want := range map[string]string{
		crmAuth: "crm", "/profile/": "", "/oauth2/authorize": "", "/oauth2/authorizex?client_id=crm": "",
	} {
		if got := authorizeClient(in); got != want {
			t.Errorf("authorizeClient(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestThemeCSS(t *testing.T) {
	var logged bytes.Buffer
	h := &handler{log: slog.New(slog.NewTextHandler(&logged, nil))}
	crm := uuid.MustParse("0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40")
	bg := strings.Repeat("e4", 32)
	for _, c := range []struct {
		name     string
		def, own directory.Theme
		want     string
	}{
		{"neither", directory.Theme{}, directory.Theme{}, ":root {\n}\n"},
		// A light accent: black text on it, the light scheme's shade darkened 40 % (accent-any-colour).
		{"accent", directory.Theme{Accent: "#0b5cad"}, directory.Theme{Accent: "#f59e0b"}, ":root {\n  --accent: #f59e0b;\n" +
			"  --accent-on: #000000;\n  --accent-hover: #f7b13c;\n  --accent-text: #935f07;\n  --accent-text-dark: #f59e0b;\n}\n"},
		{"background", directory.Theme{}, directory.Theme{BackgroundType: "image/jpeg", BackgroundDigest: bg},
			":root {\n  --backdrop: url(\"/theme/" + crm.String() + "/background?v=e4e4e4e4e4e4e4e4\");\n}\n"},
		{"both", directory.Theme{Accent: "#0b5cad", BackgroundType: "image/jpeg", BackgroundDigest: bg}, directory.Theme{Heading: "x"},
			":root {\n  --accent: #0b5cad;\n  --accent-on: #ffffff;\n  --accent-hover: #094a8a;\n  --accent-text: #0b5cad;\n" +
				"  --accent-text-dark: #6095ca;\n  --backdrop: url(\"/theme/default/background?v=e4e4e4e4e4e4e4e4\");\n}\n"},
		{"hand-edited accent", directory.Theme{Accent: "red;}"}, directory.Theme{}, ":root {\n}\n"},
		// The font (theme-fonts): Noto Sans heads the stack; roboto-condensed, the built-in head, writes
		// nothing, also over a default of Noto Sans; a locked font is the default's.
		{"font", directory.Theme{}, directory.Theme{Font: "noto-sans"}, ":root {\n  --font: 'Noto Sans';\n}\n"},
		{"font back to Roboto", directory.Theme{Font: "noto-sans"}, directory.Theme{Font: "roboto-condensed"}, ":root {\n}\n"},
		{"font locked", directory.Theme{Font: "noto-sans", Locked: "font"}, directory.Theme{Font: "roboto-condensed"}, ":root {\n  --font: 'Noto Sans';\n}\n"},
		{"hand-edited font", directory.Theme{Font: "x;}"}, directory.Theme{}, ":root {\n}\n"},
	} {
		m := h.merge(context.Background(), directory.Settings{Theme: c.def}, directory.Settings{ID: crm, Theme: c.own})
		if got := m.css(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if !strings.Contains(logged.String(), "theme accent not used") || strings.Contains(logged.String(), "red;}") {
		t.Errorf("log: %s", logged.String())
	}
}

// keyOf names the theme a page wears: the key of its stylesheet link, "" for none.
var cssLink = regexp.MustCompile(`<link rel="stylesheet" href="/theme/([0-9a-f-]+|default)\.css\?v=[0-9a-f]{16}">`)

func keyOf(page string) string {
	if m := cssLink.FindStringSubmatch(page); m != nil {
		return m[1]
	}
	return ""
}

func logoPNG(t *testing.T, w, h int, c color.RGBA) directory.ThemeImage {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	out, err := directory.NormalizeLogo(context.Background(), b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// themedFixture is newOIDCFixture with the worked example's themes: the default (ACME), crm
// (refuses everyone) and wiki (a background).
type themedFixture struct {
	*oidcFixture
	crm directory.Client
}

func newThemedFixture(t *testing.T, gdb *gorm.DB) *themedFixture {
	t.Helper()
	ctx := context.Background()
	f := &themedFixture{oidcFixture: newOIDCFixture(t, gdb)}
	var err error
	f.crm, _, err = f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
		Slug: "crm", Name: "Sales CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := func(v string) *string { return &v }
	sys := directory.System
	for _, step := range []func() (directory.Settings, error){
		func() (directory.Settings, error) {
			return f.dir.UpdateTheme(ctx, sys, directory.DefaultSettingsID, directory.ThemePatch{
				Wordmark: s("ACME"), Heading: s("Sign in to ACME"), Message: s("Use your company account."), Accent: s("#0b5cad")})
		},
		func() (directory.Settings, error) {
			logo := logoPNG(t, 480, 120, color.RGBA{11, 92, 173, 255})
			return f.dir.SetThemeImage(ctx, sys, directory.DefaultSettingsID, "logo", &logo)
		},
		func() (directory.Settings, error) {
			return f.dir.UpdateTheme(ctx, sys, f.crm.ID, directory.ThemePatch{Heading: s("Sign in to Sales CRM"), Accent: s("#c2410c")})
		},
		func() (directory.Settings, error) {
			logo := logoPNG(t, 300, 80, color.RGBA{194, 65, 12, 255})
			return f.dir.SetThemeImage(ctx, sys, f.crm.ID, "logo", &logo)
		},
		func() (directory.Settings, error) {
			bg, err := directory.NormalizeBackground(ctx, logoPNG(t, 64, 40, color.RGBA{20, 120, 60, 255}).Data)
			if err != nil {
				return directory.Settings{}, err
			}
			return f.dir.SetThemeImage(ctx, sys, f.wiki.ID, "background", &bg)
		},
	} {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestThemedPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		crm, wiki := f.crm.ID.String(), f.wiki.ID.String()
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		wants := func(name, page, key string, has ...string) {
			t.Helper()
			if got := keyOf(page); got != key {
				t.Errorf("%s: theme %q, want %q", name, got, key)
			}
			for _, s := range has {
				if !strings.Contains(page, s) {
					t.Errorf("%s: no %q in\n%s", name, s, page)
				}
			}
		}

		// The worked example through /login.
		resp := f.do(t, "GET", "/login?return="+url.QueryEscape(crmAuth), "", nil)
		wants("crm", body(resp), crm, "<title>Sign in · ACME</title>", "<h1>Sign in to Sales CRM</h1>",
			`<p class="lede message">Use your company account.</p>`, `<body class="auth accent bg-aurora corners-medium shadow-soft">`,
			`<img class="brand-logo" src="/theme/`+crm+`/logo?v=`, `alt="ACME"`)
		if resp.Header.Get("Content-Security-Policy") != csp {
			t.Errorf("CSP %q", resp.Header.Get("Content-Security-Policy"))
		}
		wants("profile", body(f.do(t, "GET", "/login?return=/profile/", "", nil)), "default",
			"<h1>Sign in to ACME</h1>", `src="/theme/default/logo?v=`)
		wants("unknown client", body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL("client_id", "nope")), "", nil)), "default")

		// A failed password re-renders crm's page.
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {"wrong"}, "return": {crmAuth}})
		if resp.StatusCode != 401 {
			t.Errorf("wrong password: %d", resp.StatusCode)
		}
		wants("401", body(resp), crm, "Sign in to Sales CRM")

		// The authorization's own notice: crm admits nobody.
		bob := f.loginFor(t, "bob", crmAuth, "")
		resp = f.do(t, "GET", crmAuth, bob, nil)
		if resp.StatusCode != 403 {
			t.Errorf("denied: %d", resp.StatusCode)
		}
		wants("denied", body(resp), crm, "No access to Sales CRM")

		// RP-initiated logout: a verified hint names bob's session for wiki; a refused one names
		// nothing.
		bob = f.loginFor(t, "bob", authorizeURL(), bob)
		hint := f.signIn(t, bob)["id_token"].(string)
		bob = f.loginFor(t, "bob", "", bob) // and to My profile, for /logout below
		q := url.Values{"id_token_hint": {hint}}
		wants("logout confirmation", body(f.do(t, "GET", "/oauth2/logout?"+q.Encode(), bob, nil)), wiki,
			`action="/oauth2/logout"`, `body class="auth accent backdrop corners-medium shadow-soft"`)
		q.Set("post_logout_redirect_uri", "https://evil.example/")
		resp = f.do(t, "GET", "/oauth2/logout?"+q.Encode(), bob, nil)
		if resp.StatusCode != 400 {
			t.Errorf("unknown post-logout URI: %d", resp.StatusCode)
		}
		wants("unknown post-logout URI", body(resp), wiki)
		resp = f.do(t, "GET", "/oauth2/logout?id_token_hint="+hint[:len(hint)-4]+"AAAA&client_id=wiki", bob, nil)
		wants("refused hint", body(resp), "default")
		resp = f.do(t, "POST", "/oauth2/logout", bob, url.Values{"client_id": {"wiki"}, "csrf": {"wrong"}})
		if resp.StatusCode != 403 {
			t.Errorf("expired form: %d", resp.StatusCode)
		}
		wants("expired form", body(resp), wiki)

		// The second factor: crm's look from the pending sign-in, the 429 the default's.
		f.enrolTOTP(t, f.login(t, "alice"))
		resp = f.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {testPassword}, "return": {crmAuth}})
		p := cookieOf(resp, signInCookie)
		if p == nil {
			t.Fatal("no pending sign-in")
		}
		wants("mfa", body(f.send(t, "GET", "/login/mfa", nil, []*http.Cookie{p})), crm, "Confirm it&#39;s you · ACME")
		resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {"abcdef"}}, []*http.Cookie{p})
		if resp.StatusCode != 401 {
			t.Errorf("wrong code: %d", resp.StatusCode)
		}
		wants("mfa 401", body(resp), crm)
		for range 10 {
			resp = f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {"abcdef"}}, []*http.Cookie{p})
			if resp.StatusCode == 429 {
				break
			}
		}
		if resp.StatusCode != 429 {
			t.Fatalf("never throttled: %d", resp.StatusCode)
		}
		wants("mfa 429", body(resp), "default")

		// Markup stays text; a logo replaces the built-in logo; the CSP of every page is unchanged.
		ctx := context.Background()
		mark := "<b>ACME</b>"
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Wordmark: &mark}); err != nil {
			t.Fatal(err)
		}
		page := body(f.do(t, "GET", "/logout", bob, nil))
		wants("escaped", page, "default", "Sign out · &lt;b&gt;ACME&lt;/b&gt;", `alt="&lt;b&gt;ACME&lt;/b&gt;"`)
		if strings.Contains(page, mark) || strings.Contains(page, "builtin") {
			t.Errorf("markup or built-in logo on the page:\n%s", page)
		}
		for _, target := range []string{"/login", "/login?return=" + url.QueryEscape(authorizeURL())} {
			resp := f.do(t, "GET", target, "", nil)
			if want := csp; resp.Header.Get("Content-Security-Policy") != want {
				t.Errorf("%s: CSP %q", target, resp.Header.Get("Content-Security-Policy"))
			}
		}
		resp = f.do(t, "GET", "/logout", bob, nil)
		if resp.Header.Get("Content-Security-Policy") != csp || !strings.Contains(body(resp), `<img class="brand-logo"`) {
			t.Errorf("logout page: %q", resp.Header.Get("Content-Security-Policy"))
		}

		// Without a logo: the built-in logo, the wordmark beside it as escaped text (one-top-bar).
		if _, err := f.dir.SetThemeImage(ctx, directory.System, directory.DefaultSettingsID, "logo", nil); err != nil {
			t.Fatal(err)
		}
		wants("no logo", body(f.do(t, "GET", "/logout", bob, nil)), "default",
			`aria-label="&lt;b&gt;ACME&lt;/b&gt; home"`, `<svg class="brand-logo builtin"`, `</svg><span class="wordmark">&lt;b&gt;ACME&lt;/b&gt;</span></a>`)
		// crm without a logo: the built-in logo, coloured through crm's accent stylesheet.
		if _, err := f.dir.SetThemeImage(ctx, directory.System, f.crm.ID, "logo", nil); err != nil {
			t.Fatal(err)
		}
		wants("no logo, crm", body(f.do(t, "GET", "/login?return="+url.QueryEscape(crmAuth), "", nil)), crm,
			`<body class="auth accent bg-aurora corners-medium shadow-soft">`, `<svg class="brand-logo builtin"`, `</svg><span class="wordmark">`, `href="/theme/`+crm+`.css?v=`)

		// Themes that cannot be read: the built-in look, status 200.
		failing := func(db *gorm.DB) {
			if db.Statement.Table == "settings" {
				_ = db.AddError(errors.New("settings unavailable"))
			}
		}
		if err := gdb.Callback().Query().Before("gorm:query").Register("test:fail_settings", failing); err != nil {
			t.Fatal(err)
		}
		resp = f.do(t, "GET", "/login?return="+url.QueryEscape(crmAuth), "", nil)
		if b := body(resp); resp.StatusCode != 200 || keyOf(b) != "" || !strings.Contains(b, "<title>Sign in · PicoIDP</title>") {
			t.Errorf("failing store: %d\n%s", resp.StatusCode, b)
		}
		_ = gdb.Callback().Query().Remove("test:fail_settings")
	})
}

// countQueries counts the queries on table, and those reading an image's bytes, from now on.
func countQueries(t *testing.T, gdb *gorm.DB) (settings, blobs *atomic.Int64) {
	t.Helper()
	settings, blobs = &atomic.Int64{}, &atomic.Int64{}
	name := "test:count_" + uuid.NewString()
	err := gdb.Callback().Query().After("gorm:query").Register(name, func(db *gorm.DB) {
		if db.Statement.Table == "settings" {
			settings.Add(1)
			if strings.Contains(db.Statement.SQL.String(), " AS data") {
				blobs.Add(1)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gdb.Callback().Query().Remove(name) })
	return settings, blobs
}

func TestErrorPageLooksNothingUp(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		settings, _ := countQueries(t, gdb)
		h := &handler{dir: f.dir, log: slog.New(slog.DiscardHandler)}
		w := httptest.NewRecorder()
		h.fail(w, httptest.NewRequest("GET", "/login?return="+url.QueryEscape("/oauth2/authorize?client_id=crm"), nil), errors.New("database down"))
		if b := w.Body.String(); w.Code != 500 || !strings.Contains(b, "<title>PicoIDP</title>") || keyOf(b) != "" || settings.Load() != 0 {
			t.Errorf("500 page: %d, %d theme queries\n%s", w.Code, settings.Load(), b)
		}
	})
}

func TestThemeFiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		ctx := context.Background()
		crm := f.crm.ID.String()
		page := body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")), "", nil))
		css := regexp.MustCompile(`href="(/theme/[^"]+\.css)\?v=([0-9a-f]{16})"`).FindStringSubmatch(page)
		logo := regexp.MustCompile(`src="(/theme/[^"]+/logo)\?v=([0-9a-f]{16})"`).FindStringSubmatch(page)
		if css == nil || logo == nil || css[1] != "/theme/"+crm+".css" {
			t.Fatalf("links: %v %v", css, logo)
		}

		// The stylesheet: immutable only for the current version, exactly.
		resp := f.do(t, "GET", css[1]+"?v="+css[2], "", nil)
		if b := body(resp); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/css; charset=utf-8" ||
			resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || !strings.HasPrefix(b, ":root {\n  --accent: #c2410c;\n") ||
			resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(resp.Header.Get("ETag"), `"`+css[2]) {
			t.Errorf("current css: %d %v %q", resp.StatusCode, resp.Header, b)
		}
		etag := resp.Header.Get("ETag")
		for _, v := range []string{"?v=0000000000000000", "?v=" + css[2][:4], "?v=" + strings.ToUpper(css[2]), "?v=" + css[2] + "0", ""} {
			resp := f.do(t, "GET", css[1]+v, "", nil)
			if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-cache" || resp.Header.Get("ETag") != etag {
				t.Errorf("css%s: %d %q", v, resp.StatusCode, resp.Header.Get("Cache-Control"))
			}
		}
		if resp := f.do(t, "GET", css[1], "", nil, "If-None-Match", etag); resp.StatusCode != 304 {
			t.Errorf("css revalidation: %d", resp.StatusCode)
		}

		// Images: the 304 and the caching decision come without reading the bytes.
		_, blobs := countQueries(t, gdb)
		resp = f.do(t, "GET", logo[1]+"?v="+logo[2], "", nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" ||
			resp.Header.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || resp.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" ||
			resp.Header.Get("X-Content-Type-Options") != "nosniff" || blobs.Load() != 1 {
			t.Errorf("logo: %d %v, %d blob reads", resp.StatusCode, resp.Header, blobs.Load())
		}
		ietag := resp.Header.Get("ETag")
		resp = f.do(t, "GET", logo[1]+"?v="+logo[2], "", nil, "If-None-Match", ietag)
		if resp.StatusCode != 304 || blobs.Load() != 1 {
			t.Errorf("logo revalidation: %d, %d blob reads", resp.StatusCode, blobs.Load())
		}
		resp = f.do(t, "GET", logo[1]+"?v=old", "", nil, "If-None-Match", ietag)
		if resp.StatusCode != 304 || resp.Header.Get("Cache-Control") != "no-cache" || blobs.Load() != 1 {
			t.Errorf("stale logo revalidation: %d %q, %d blob reads", resp.StatusCode, resp.Header.Get("Cache-Control"), blobs.Load())
		}

		// 404s: a client without a theme, a missing image, malformed keys, the nil UUID spelled out.
		other, _, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
			Slug: "other", Name: "Other", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://other.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{
			"/theme/" + other.ID.String() + ".css", "/theme/" + crm + "/background", "/theme/default/background",
			"/theme/" + strings.ToUpper(crm) + ".css", "/theme/crm.css", "/theme/default", "/theme/default.js",
			"/theme/00000000-0000-0000-0000-000000000000.css", "/theme/00000000-0000-0000-0000-000000000000/logo",
			"/theme/" + directory.AdminClientID.String() + ".css", "/theme/nope/logo",
		} {
			if resp := f.do(t, "GET", target, "", nil); resp.StatusCode != 404 {
				t.Errorf("%s: %d", target, resp.StatusCode)
			}
		}

		// The default's accent changes the stylesheet of a client that inherits it (wiki).
		wikiCSS := "/theme/" + f.wiki.ID.String() + ".css"
		before := f.do(t, "GET", wikiCSS, "", nil).Header.Get("ETag")
		accent := "#1e40af"
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Accent: &accent}); err != nil {
			t.Fatal(err)
		}
		resp = f.do(t, "GET", wikiCSS, "", nil)
		if b := body(resp); resp.Header.Get("ETag") == before || !strings.Contains(b, "--accent: #1e40af;") {
			t.Errorf("wiki css after the default's change: %s", b)
		}

		// The default's stylesheet answers even when nothing is set.
		if _, err := f.dir.SetThemeImage(ctx, directory.System, directory.DefaultSettingsID, "logo", nil); err != nil {
			t.Fatal(err)
		}
		empty := ""
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{
			Wordmark: &empty, Heading: &empty, Message: &empty, Accent: &empty}); err != nil {
			t.Fatal(err)
		}
		if resp := f.do(t, "GET", "/theme/default.css", "", nil); resp.StatusCode != 200 || body(resp) != ":root {\n}\n" {
			t.Errorf("empty default css: %d", resp.StatusCode)
		}

		// Deleting crm: its theme files are gone.
		if err := f.dir.DeleteClient(ctx, directory.System, f.crm.ID); err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{css[1], logo[1]} {
			if resp := f.do(t, "GET", target, "", nil); resp.StatusCode != 404 {
				t.Errorf("after deleting crm, %s: %d", target, resp.StatusCode)
			}
		}
	})
}

// Nothing stored: the pages link no theme file and show the built-in look.
func TestUnthemedPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		b := body(f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL()), "", nil))
		if strings.Contains(b, "/theme/") || !strings.Contains(b, "<h1>Sign in</h1>") || !strings.Contains(b, `<body class="auth bg-aurora corners-medium shadow-soft">`) {
			t.Errorf("unthemed page:\n%s", b)
		}
	})
}

// The looks (theme-looks): the background as one unit, image or preset, client over default over
// built-in; corners and shadow field by field; each a body class.
func TestThemeLooks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		ctx := context.Background()
		sys := directory.System
		s := func(v string) *string { return &v }
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		was := patchTurn
		patchTurn = func() int { return 7 }
		t.Cleanup(func() { patchTurn = was })
		page := func(ret string) string {
			t.Helper()
			return body(f.do(t, "GET", "/login?return="+url.QueryEscape(ret), "", nil))
		}
		if _, err := f.dir.UpdateTheme(ctx, sys, directory.DefaultSettingsID, directory.ThemePatch{
			Corners: s("round"), Shadow: s("strong"), BackgroundPreset: s("grid")}); err != nil {
			t.Fatal(err)
		}
		if b := page("/profile/"); !strings.Contains(b, `<body class="auth accent bg-grid turn-7 corners-round shadow-strong">`) {
			t.Errorf("default's looks:\n%s", b)
		}
		// crm: its own preset and corners; its shadow inherited.
		if _, err := f.dir.UpdateTheme(ctx, sys, f.crm.ID, directory.ThemePatch{Corners: s("square"), BackgroundPreset: s("dots")}); err != nil {
			t.Fatal(err)
		}
		if b := page(crmAuth); !strings.Contains(b, `<body class="auth accent bg-dots turn-7 corners-square shadow-strong">`) {
			t.Errorf("crm's looks:\n%s", b)
		}
		// A client's image beats the default's preset; no bg class then.
		if b := page(authorizeURL()); !strings.Contains(b, `<body class="auth accent backdrop corners-round shadow-strong">`) {
			t.Errorf("wiki's image:\n%s", b)
		}
		// A preset stored removes the image, in the same audit event; an image removes the preset.
		st, err := f.dir.UpdateTheme(ctx, sys, f.wiki.ID, directory.ThemePatch{BackgroundPreset: s("gradient")})
		if err != nil || st.Theme.BackgroundDigest != "" || st.Theme.BackgroundPreset != "gradient" {
			t.Fatalf("preset over image: %v %+v", err, st.Theme)
		}
		if b := page(authorizeURL()); !strings.Contains(b, `bg-gradient corners-round`) || strings.Contains(b, "backdrop") {
			t.Errorf("wiki's preset:\n%s", b)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "theme.update", f.wiki.ID).Order("occurred_at DESC").First(&ev).Error; err != nil {
			t.Fatal(err)
		}
		if d := ev.Detail; !strings.Contains(d, `"background"`) || !strings.Contains(d, `"background_preset"`) {
			t.Errorf("preset's audit: %s", d)
		}
		bg, err := directory.NormalizeBackground(ctx, logoPNG(t, 64, 40, color.RGBA{20, 120, 60, 255}).Data)
		if err != nil {
			t.Fatal(err)
		}
		if st, err = f.dir.SetThemeImage(ctx, sys, f.wiki.ID, "background", &bg); err != nil || st.Theme.BackgroundPreset != "" {
			t.Fatalf("image over preset: %v %+v", err, st.Theme)
		}
		// Unknown values (hand-edited rows) are left out: the built-in classes show.
		if err := gdb.Exec("UPDATE settings SET corners = 'blob', background_preset = 'blob' WHERE id = ?", f.crm.ID).Error; err != nil {
			t.Fatal(err)
		}
		if b := page(crmAuth); !strings.Contains(b, `bg-aurora corners-medium shadow-strong">`) {
			t.Errorf("unknown values:\n%s", b)
		}
		// Unknown values are refused when stored.
		for _, p := range []directory.ThemePatch{{Corners: s("blob")}, {Shadow: s("blob")}, {BackgroundPreset: s("blob")}} {
			if _, err := f.dir.UpdateTheme(ctx, sys, f.crm.ID, p); err == nil {
				t.Errorf("stored %+v", p)
			}
		}
	})
}
