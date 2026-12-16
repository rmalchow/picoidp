package web

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// upload sends body with content type ct to host.
func (f *adminFixture) upload(method, host, target, ct string, body []byte, cookies ...string) *http.Response {
	f.t.Helper()
	r := httptest.NewRequest(method, "https://"+host+target, bytes.NewReader(body))
	r.Header.Set("Content-Type", ct)
	addCookies(r, cookies...)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Result()
}

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, x%h, color.RGBA{11, 92, 173, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// errOf is an error answer's code, field and reason (the machine token that refines the code; the API sends no text).
func errOf(t *testing.T, resp *http.Response) (code, field, reason string) {
	t.Helper()
	m := jsonOf(t, resp)
	code, _ = m["error"].(string)
	field, _ = m["field"].(string)
	reason, _ = m["reason"].(string)
	return code, field, reason
}

func TestThemeAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin, carol, erin, alice := f.login("admin"), f.login("carol"), f.login("erin"), f.login("alice")
		mk := func(slug string) directory.Client {
			c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
				Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		crm, wiki := mk("crm"), mk("wiki")
		crmTheme, wikiTheme := "/api/clients/"+crm.ID.String()+"/theme", "/api/clients/"+wiki.ID.String()+"/theme"
		// carol: entries below staff only, and read on crm; erin: only write on wiki.
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(crm.ID, f.carol.ID, access.Read, false)
		f.grant(wiki.ID, f.erin.ID, access.Write, false)

		// The default theme: read by every administrator, changed with write on the root folder.
		if m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin)); m["wordmark"] != "" || m["logo"] != nil || m["updated_at"] != nil {
			t.Errorf("empty default: %v", m)
		}
		brand := func(path, cookie string) map[string]any {
			return jsonOf(t, f.req("GET", h, path, nil, cookie))["brand"].(map[string]any)
		}
		if b := brand("/api/me", alice); b["wordmark"] != "" || b["logo_url"] != nil {
			t.Errorf("brand without a theme: %v", b)
		}
		resp := f.req("PATCH", h, "/api/theme", map[string]any{"wordmark": "ACME", "accent": "#0B5CAD"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["wordmark"] != "ACME" || m["accent"] != "#0b5cad" || m["updated_at"] == nil {
			t.Errorf("patch default: %d %v", resp.StatusCode, m)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/theme", nil, carol)); m["wordmark"] != "ACME" {
			t.Errorf("carol reads the default: %v", m)
		}
		// The font (theme-fonts): one of two values, else 422 naming it.
		if m := jsonOf(t, f.req("PATCH", h, "/api/theme", map[string]any{"font": "noto-sans"}, admin)); m["font"] != "noto-sans" {
			t.Errorf("font patched: %v", m)
		}
		if code, field, _ := errOf(t, f.req("PATCH", h, "/api/theme", map[string]any{"font": "comic-sans"}, admin)); code == "" || field != "font" {
			t.Errorf("unknown font: %s %s", code, field)
		}
		if m := jsonOf(t, f.req("PATCH", h, "/api/theme", map[string]any{"font": ""}, admin)); m["font"] != "" {
			t.Errorf("font emptied: %v", m)
		}
		// The apps' top bars show the default's brand: every user's /api/me, every admin's /api/session.
		if b := brand("/api/me", alice); b["wordmark"] != "ACME" || b["logo_url"] != nil {
			t.Errorf("alice's brand: %v", b)
		}
		if b := brand("/api/session", carol); b["wordmark"] != "ACME" {
			t.Errorf("carol's session brand: %v", b)
		}
		if resp := f.req("PATCH", h, "/api/theme", map[string]any{"wordmark": "Evil"}, carol); resp.StatusCode != 403 {
			t.Errorf("carol patches the default: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/theme", nil, alice); resp.StatusCode != 404 {
			t.Errorf("alice, no ACL entry: %d", resp.StatusCode)
		}

		// Malformed patches.
		resp = f.req("PATCH", h, crmTheme, map[string]any{"heading": "Sign in to Sales CRM"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["heading"] != "Sign in to Sales CRM" || m["wordmark"] != "" ||
			m["accent"] != "" || m["message"] != "" || m["logo"] != nil || m["background"] != nil {
			t.Errorf("crm's heading: %d %v", resp.StatusCode, m)
		}
		if resp := f.req("PATCH", h, crmTheme, `{"heading": null}`, admin); resp.StatusCode != 400 {
			t.Errorf("null: %d", resp.StatusCode)
		} else if _, field, _ := errOf(t, resp); field != "heading" {
			t.Errorf("null names %q", field)
		}
		if m := jsonOf(t, f.req("GET", h, crmTheme, nil, carol)); m["heading"] != "Sign in to Sales CRM" {
			t.Errorf("after null: %v", m)
		}
		if resp := f.req("PATCH", h, crmTheme, `{"title": "x"}`, admin); resp.StatusCode != 400 {
			t.Errorf("unknown field: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": "#f59e0b"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["accent"] != "#f59e0b" {
			t.Errorf("light accent: %d %v", resp.StatusCode, m)
		}
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": "#f59e0"}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "accent" {
			t.Errorf("malformed accent: %d %s %s", resp.StatusCode, code, field)
		}

		// Permissions on a client's theme.
		if resp := f.req("PATCH", h, crmTheme, map[string]any{"accent": "#c2410c"}, alice); resp.StatusCode != 404 {
			t.Errorf("unreadable client: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/clients/"+f.alice.ID.String()+"/theme", nil, admin); resp.StatusCode != 404 {
			t.Errorf("a user's id: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/clients/"+directory.AdminClientID.String()+"/theme", nil, admin); resp.StatusCode != 404 {
			t.Errorf("the admin client: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, wikiTheme, map[string]any{"accent": "#0b5cad"}, erin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["accent"] != "#0b5cad" {
			t.Errorf("write-only owner: %d %v", resp.StatusCode, m)
		}

		// Uploads: nothing is decoded for a caller without write.
		var decoded int
		orig := normalizers["logo"]
		normalizers["logo"] = func(ctx context.Context, b []byte) (directory.ThemeImage, error) { decoded++; return orig(ctx, b) }
		defer func() { normalizers["logo"] = orig }()
		big := make([]byte, 2<<20)
		copy(big, pngOf(t, 8, 8))
		if resp := f.upload("PUT", h, crmTheme+"/logo", "image/png", big, carol); resp.StatusCode != 403 || decoded != 0 {
			t.Errorf("reader's upload: %d, decoded %d", resp.StatusCode, decoded)
		}
		if resp := f.upload("PUT", h, "/api/theme/logo", "multipart/form-data; boundary=x", pngOf(t, 8, 8), admin); resp.StatusCode != 415 || decoded != 0 {
			t.Errorf("multipart: %d", resp.StatusCode)
		}
		resp = f.upload("PUT", h, "/api/theme/logo", "image/png", pngOf(t, 2000, 400), admin)
		m := jsonOf(t, resp)
		logo, _ := m["logo"].(map[string]any)
		if resp.StatusCode != 200 || logo == nil || logo["content_type"] != "image/png" || decoded != 1 {
			t.Fatalf("logo: %d %v", resp.StatusCode, m)
		}
		img := f.req("GET", h, logo["url"].(string), nil)
		if cfg, err := png.DecodeConfig(img.Body); img.StatusCode != 200 || err != nil || cfg.Width != 512 || cfg.Height != 102 {
			t.Errorf("stored logo: %d %v %+v", img.StatusCode, err, cfg)
		}
		if b := brand("/api/me", alice); b["logo_url"] != logo["url"] {
			t.Errorf("brand's logo %v, theme's %v", b["logo_url"], logo["url"])
		}
		var j bytes.Buffer
		_ = jpeg.Encode(&j, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil)
		tooBig := append(j.Bytes(), make([]byte, 3<<20)...)
		if resp := f.upload("PUT", h, crmTheme+"/background", "image/jpeg", tooBig, admin); resp.StatusCode != 413 {
			t.Errorf("3 MiB: %d", resp.StatusCode)
		} else if _, field, _ := errOf(t, resp); field != "background" {
			t.Errorf("3 MiB names %q", field)
		}
		if resp := f.upload("PUT", h, crmTheme+"/background", "image/png", []byte("<svg/>"), admin); resp.StatusCode != 422 {
			t.Errorf("not an image: %d", resp.StatusCode)
		} else if _, field, _ := errOf(t, resp); field != "background" {
			t.Errorf("not an image names %q", field)
		}
		if m := jsonOf(t, f.req("GET", h, crmTheme, nil, admin)); m["background"] != nil {
			t.Errorf("crm's background after refusals: %v", m["background"])
		}
		resp = f.req("DELETE", h, "/api/theme/logo", nil, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["logo"] != nil || m["wordmark"] != "ACME" {
			t.Errorf("logo removed: %d %v", resp.StatusCode, m)
		}

		// Field made to inherit.
		resp = f.req("PATCH", h, wikiTheme, map[string]any{"accent": ""}, erin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["accent"] != "" || m["updated_at"] != nil {
			t.Errorf("inherit: %d %v", resp.StatusCode, m)
		}

		// Audited: the root folder for the default, without image bytes.
		var evs []directory.AuditEvent
		if err := gdb.Where("action = ?", "theme.update").Order("occurred_at, id").Find(&evs).Error; err != nil {
			t.Fatal(err)
		}
		if len(evs) != 9 { // two of them the font's, set and emptied
			t.Fatalf("%d theme.update events", len(evs))
		}
		if e := evs[0]; e.Target() != directory.RootID || e.ActorName != "admin" || !strings.Contains(e.Detail, `"accent":["","#0b5cad"]`) {
			t.Errorf("patch event: %+v", e)
		}
		if e := evs[1]; !strings.Contains(e.Detail, `"font":["","noto-sans"]`) {
			t.Errorf("font event: %+v", e)
		}
		if e := evs[6]; e.Target() != directory.RootID || !strings.Contains(e.Detail, `"logo":[null,{"bytes":`) ||
			!strings.Contains(e.Detail, `"height":102,"width":512}`) || len(e.Detail) > 300 {
			t.Errorf("upload event: %+v", e)
		}
	})
}

func TestThemeFilesOnAdminHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		ctx := context.Background()
		logo, err := directory.NormalizeLogo(ctx, pngOf(t, 100, 40))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.SetThemeImage(ctx, f.root, directory.DefaultSettingsID, "logo", &logo); err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{"/theme/default.css", "/theme/default/logo"} {
			if resp := f.req("GET", adminHost, target, nil); resp.StatusCode != 200 {
				t.Errorf("%s on the admin host: %d", target, resp.StatusCode)
			}
		}
		// The admin host's own pages (here the entry's failure page) wear the default theme.
		if b := body(f.req("GET", adminHost, "/admin/login/callback?error=access_denied", nil)); !strings.Contains(b, `src="/theme/default/logo?v=`+logo.Digest[:16]+`"`) {
			t.Errorf("admin host /admin/login/callback:\n%s", b)
		}
	})
}

// putUnread puts to target on host with a body that fails the test when read.
func (f *adminFixture) putUnread(host, target, ct string, cookies ...string) *http.Response {
	f.t.Helper()
	r := httptest.NewRequest("PUT", "https://"+host+target, failReader{f.t})
	r.Header.Set("Content-Type", ct)
	addCookies(r, cookies...)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Result()
}

// The default's overridable fields and the locks on a client's theme through the admin API
// (theming-follow-default).
func TestThemeAdminLocks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		crm, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
			Slug: "crm", Name: "crm", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		crmTheme := "/api/clients/" + crm.ID.String() + "/theme"
		f.grant(crm.ID, f.carol.ID, access.Read, false) // carol: read on crm, nothing on the root folder

		// Nothing stored: every field overridable, none locked.
		if m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin)); !equalStrings(m["overridable"], directory.ThemeFields...) {
			t.Errorf("default overridable: %v", m["overridable"])
		}
		if m := jsonOf(t, f.req("GET", h, crmTheme, nil, admin)); m["locked"] == nil || !equalStrings(m["locked"]) {
			t.Errorf("crm locked: %v", m["locked"])
		}
		// crm keeps its own accent and logo from before any lock.
		if resp := f.req("PATCH", h, crmTheme, map[string]any{"accent": "#c2410c"}, admin); resp.StatusCode != 200 {
			t.Fatalf("crm accent: %d", resp.StatusCode)
		}
		if resp := f.upload("PUT", h, crmTheme+"/logo", "image/png", pngOf(t, 100, 40), admin); resp.StatusCode != 200 {
			t.Fatalf("crm logo: %d", resp.StatusCode)
		}

		// Overrides replaced, canonical order; the wordmark set too.
		resp := f.req("PATCH", h, "/api/theme", map[string]any{"overridable": []string{"heading", "wordmark"}, "wordmark": "ACME"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !equalStrings(m["overridable"], "wordmark", "heading") || m["wordmark"] != "ACME" {
			t.Errorf("overrides replaced: %d %v", resp.StatusCode, m)
		}
		// Unknown overridable field: 422 naming overridable, nothing changed.
		resp = f.req("PATCH", h, "/api/theme", map[string]any{"overridable": []string{"heading", "require_mfa"}}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "overridable" {
			t.Errorf("unknown overridable: %d %s %s", resp.StatusCode, code, field)
		}
		if resp := f.req("PATCH", h, "/api/theme", `{"overridable": null}`, admin); resp.StatusCode != 400 {
			t.Errorf("null overridable: %d", resp.StatusCode)
		}
		// Overridable not on a client.
		if resp := f.req("PATCH", h, crmTheme, map[string]any{"overridable": []string{}}, admin); resp.StatusCode != 400 {
			t.Errorf("overridable on a client: %d", resp.StatusCode)
		}
		// Default read with overrides.
		if m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin)); !equalStrings(m["overridable"], "wordmark", "heading") {
			t.Errorf("default after refusals: %v", m["overridable"])
		}

		// Client read carries the default: carol, without read on the root folder.
		resp = f.req("GET", h, crmTheme, nil, carol)
		m := jsonOf(t, resp)
		def, _ := m["default"].(map[string]any)
		if resp.StatusCode != 200 || def == nil || def["wordmark"] != "ACME" ||
			!equalStrings(m["locked"], "message", "accent", "font", "corners", "shadow", "topbar", "logo_plate", "logo", "background") || m["accent"] != "#c2410c" || m["logo"] == nil {
			t.Errorf("carol reads crm: %d %v", resp.StatusCode, m)
		}

		// Locked field refused: 409 naming it, crm unchanged.
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": "#0b5cad", "heading": "CRM"}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 409 || code != "locked" || field != "accent" {
			t.Errorf("locked accent: %d %s %s", resp.StatusCode, code, field)
		}
		// Locked image upload: 409 naming it, the body not read.
		if code, field, _ := errOf(t, f.putUnread(h, crmTheme+"/logo", "image/png", admin)); code != "locked" || field != "logo" {
			t.Errorf("locked logo upload: %s %s", code, field)
		}
		if m := jsonOf(t, f.req("GET", h, crmTheme, nil, admin)); m["accent"] != "#c2410c" || m["heading"] != "" || m["logo"] == nil {
			t.Errorf("crm after refusals: %v", m)
		}
		// The kept value with another field is accepted.
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": "#c2410c", "heading": "CRM"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["heading"] != "CRM" {
			t.Errorf("kept value: %d %v", resp.StatusCode, m)
		}
		// Locked field emptied, locked image removed: 200, nothing stored.
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": ""}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["accent"] != "" {
			t.Errorf("locked accent emptied: %d %v", resp.StatusCode, m)
		}
		resp = f.req("DELETE", h, crmTheme+"/logo", nil, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["logo"] != nil {
			t.Errorf("locked logo removed: %d %v", resp.StatusCode, m)
		}
		if own, err := f.dir.Settings(ctx, crm.ID); err != nil || own.Theme.Accent != "" || own.Theme.LogoDigest != "" {
			t.Errorf("crm stored: %+v %v", own.Theme, err)
		}

		// Audited as old and new lists of names.
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND detail LIKE ?", "theme.update", "%overridable%").Take(&ev).Error; err != nil {
			t.Fatal(err)
		}
		if ev.Target() != directory.RootID || !strings.Contains(ev.Detail, `"overridable":[["wordmark","heading","message","accent","font","corners","shadow","topbar","logo_plate","logo","background"],["wordmark","heading"]]`) {
			t.Errorf("overridable event: %+v", ev)
		}
	})
}

// The looks through the admin API (theme-looks): corners, shadow and the background preset patched
// and checked; a preset and an image replace each other; the background's lock and configuration
// cover the preset.
func TestThemeAdminLooks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin := f.login("admin")
		crm, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
			Slug: "crm", Name: "crm", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		crmTheme := "/api/clients/" + crm.ID.String() + "/theme"

		m := jsonOf(t, f.req("PATCH", h, "/api/theme", map[string]any{"corners": "round", "shadow": "none", "background_preset": "dots"}, admin))
		if m["corners"] != "round" || m["shadow"] != "none" || m["background_preset"] != "dots" {
			t.Errorf("looks patched: %v", m)
		}
		for _, k := range []string{"corners", "shadow", "background_preset"} {
			resp := f.req("PATCH", h, "/api/theme", map[string]any{k: "blob"}, admin)
			if _, field, _ := errOf(t, resp); resp.StatusCode != 422 || field != k {
				t.Errorf("unknown %s: %d %s", k, resp.StatusCode, field)
			}
		}
		// An image replaces the preset; a preset the image.
		resp := f.upload("PUT", h, "/api/theme/background", "image/png", pngOf(t, 64, 40), admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["background"] == nil || m["background_preset"] != "" {
			t.Errorf("image over preset: %d %v", resp.StatusCode, m)
		}
		if m := jsonOf(t, f.req("PATCH", h, "/api/theme", map[string]any{"background_preset": "grid"}, admin)); m["background"] != nil || m["background_preset"] != "grid" {
			t.Errorf("preset over image: %v", m)
		}

		// Locking the background locks its preset: a client's preset is refused naming it.
		if resp := f.req("PATCH", h, "/api/theme", map[string]any{"overridable": []string{"heading"}}, admin); resp.StatusCode != 200 {
			t.Fatalf("lock: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, crmTheme, map[string]any{"background_preset": "plain"}, admin)
		if _, field, _ := errOf(t, resp); resp.StatusCode != 409 || field != "background_preset" {
			t.Errorf("locked preset: %d %s", resp.StatusCode, field)
		}

		// A configured background image refuses a preset; a configured preset refuses an image.
		off := false
		pol := directory.Policy{AdminRequireSecondFactor: &off} // the fixture's break-glass
		bg, err := directory.NormalizeBackground(ctx, pngOf(t, 64, 40))
		if err != nil {
			t.Fatal(err)
		}
		configureDir(t, f.dir, &directory.Configured{Default: directory.ConfiguredScope{Settings: directory.Settings{Policy: pol},
			Background: &bg, Source: map[string]string{"background": "IDP_SETTING_BACKGROUND", "admin_require_second_factor": "IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR"}}})
		resp = f.req("PATCH", h, "/api/theme", map[string]any{"background_preset": "aurora"}, admin)
		if _, field, _ := errOf(t, resp); resp.StatusCode != 409 || field != "background" {
			t.Errorf("preset under a configured image: %d %s", resp.StatusCode, field)
		}
		configureDir(t, f.dir, &directory.Configured{Default: directory.ConfiguredScope{
			Settings: directory.Settings{Policy: pol, Theme: directory.Theme{BackgroundPreset: "gradient"}},
			Source:   map[string]string{"background_preset": "IDP_SETTING_BACKGROUND_PRESET", "admin_require_second_factor": "IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR"}}})
		if m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin)); m["background_preset"] != "gradient" || m["background"] != nil {
			t.Errorf("configured preset: %v", m)
		}
		resp = f.upload("PUT", h, "/api/theme/background", "image/png", pngOf(t, 64, 40), admin)
		if _, field, _ := errOf(t, resp); resp.StatusCode != 409 || field != "background" {
			t.Errorf("image under a configured preset: %d %s", resp.StatusCode, field)
		}
	})
}
