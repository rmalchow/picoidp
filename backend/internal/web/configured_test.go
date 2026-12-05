package web

import (
	"bytes"
	"context"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Configured settings through the admin API and the pages (settings-provisioning design.md
// Decisions 10, 11).

// failReader fails the test when a request body is read.
type failReader struct{ t *testing.T }

func (r failReader) Read([]byte) (int, error) {
	r.t.Error("the body was read")
	return 0, io.EOF
}

func bv(v bool) *bool { return &v }

func configureDir(t *testing.T, dir *directory.Service, c *directory.Configured) {
	t.Helper()
	if err := dir.Configure(context.Background(), c); err != nil {
		t.Fatal(err)
	}
}

const file = "IDP_SETTINGS_FILE"

func TestConfiguredAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin := f.login("admin")
		// Signed in with a second factor: the configured require_mfa governs this API too.
		if err := gdb.Table("sessions").Where("1 = 1").Update("amr", "pwd otp mfa").Error; err != nil {
			t.Fatal(err)
		}
		mk := func(slug string) directory.Client {
			c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
				Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		crm, notes := mk("crm"), mk("notes")
		crmTheme, crmPol := "/api/clients/"+crm.ID.String()+"/theme", "/api/clients/"+crm.ID.String()+"/policy"
		s := func(v string) *string { return &v }
		// Stored values that differ from the configured ones.
		if _, err := f.dir.UpdateTheme(ctx, f.root, directory.DefaultSettingsID, directory.ThemePatch{Accent: s("#c2410c")}); err != nil {
			t.Fatal(err)
		}
		setPolicy(t, f.dir, directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa", "require_passkey"}})
		setPolicy(t, f.dir, crm.ID, directory.PolicyPatch{RequireMFA: directory.Change[bool]{Set: true, Value: bv(false)}})
		logo := logoPNG(t, 200, 50, color.RGBA{11, 92, 173, 255})
		configureDir(t, f.dir, &directory.Configured{
			Default: directory.ConfiguredScope{
				Settings: directory.Settings{Theme: directory.Theme{Accent: "#0b5cad", Wordmark: "ACME"},
					Policy: directory.Policy{RequireMFA: bv(true), Overridable: "require_passkey"}},
				Logo: &logo, SignupFolder: "/nowhere",
				Source: map[string]string{"accent": "IDP_SETTING_ACCENT", "wordmark": file, "logo": file,
					"require_mfa": "IDP_SETTING_REQUIRE_MFA", "overridable": file, "signup_folder_id": file},
			},
			Clients: map[string]directory.ConfiguredScope{
				"crm": {Settings: directory.Settings{Theme: directory.Theme{Heading: "Sign in to Sales CRM"},
					Policy: directory.Policy{RequirePasskey: bv(true)}}, Source: map[string]string{"heading": file, "require_passkey": file}},
			},
		})
		conflict := func(name string, resp *http.Response, field string) {
			t.Helper()
			if code, fd, msg := errOf(t, resp); resp.StatusCode != 409 || code != "configured" || fd != field || msg != "set by configuration" {
				t.Errorf("%s: %d %s %s %s", name, resp.StatusCode, code, fd, msg)
			}
		}
		configured := func(name string, m map[string]any, want map[string]string) {
			t.Helper()
			got, _ := m["configured"].(map[string]any)
			if got == nil || len(got) != len(want) {
				t.Errorf("%s: configured %v, want %v", name, m["configured"], want)
				return
			}
			for k, v := range want {
				if got[k] != v {
					t.Errorf("%s: configured %v, want %v", name, got, want)
				}
			}
		}
		themeOf := map[string]string{"accent": "IDP_SETTING_ACCENT", "wordmark": file, "logo": file}

		// The answers: configured values and their sources.
		m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin))
		if m["accent"] != "#0b5cad" || m["wordmark"] != "ACME" || m["logo"] == nil {
			t.Errorf("default theme: %v", m)
		}
		configured("default theme", m, themeOf)
		m = jsonOf(t, f.req("GET", h, crmTheme, nil, admin))
		if m["heading"] != "Sign in to Sales CRM" {
			t.Errorf("crm theme: %v", m)
		}
		configured("crm theme", m, map[string]string{"heading": file})
		configured("notes theme", jsonOf(t, f.req("GET", h, "/api/clients/"+notes.ID.String()+"/theme", nil, admin)), map[string]string{})
		polOf := map[string]string{"require_mfa": "IDP_SETTING_REQUIRE_MFA", "overridable": file, "signup_folder_id": file}
		m = jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		if m["require_mfa"] != true || !equalStrings(m["overridable"], "require_passkey") || m["signup_folder_id"] != nil ||
			len(m["refs"].(map[string]any)) != 0 {
			t.Errorf("default policy: %v", m)
		}
		configured("default policy", m, polOf)
		m = jsonOf(t, f.req("GET", h, crmPol, nil, admin))
		eff := m["effective"].(map[string]any)
		if m["require_passkey"] != true || m["require_mfa"] != false || eff["require_mfa"] != true || eff["signup_folder_id"] != nil ||
			m["signup_folder_id"] != nil || !equalStrings(m["locked"], "require_mfa", "passkey_key_uv", "passkey_key", "passkey_synced_uv", "passkey_synced", "allow_signup", "require_approval", "signup_folder_id") {
			t.Errorf("crm policy: %v", m)
		}
		configured("crm policy", m, map[string]string{"require_passkey": file})

		// Theme writes.
		events := func() int64 {
			var n int64
			gdb.Table("audit_events").Where("action IN ?", []string{"theme.update", "policy.update"}).Count(&n)
			return n
		}
		before := events()
		conflict("other accent", f.req("PATCH", h, "/api/theme", map[string]any{"accent": "#c2410c", "message": "x"}, admin), "accent")
		conflict("empty accent", f.req("PATCH", h, "/api/theme", map[string]any{"accent": ""}, admin), "accent")
		conflict("crm heading", f.req("PATCH", h, crmTheme, map[string]any{"heading": "CRM", "accent": "#c2410c"}, admin), "heading")
		r := httptest.NewRequest("PUT", "https://"+h+"/api/theme/logo", failReader{t})
		r.Header.Set("Content-Type", "image/png")
		name, value, _ := strings.Cut(admin, "=")
		r.AddCookie(&http.Cookie{Name: name, Value: value})
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		conflict("logo put", w.Result(), "logo")
		conflict("logo delete", f.req("DELETE", h, "/api/theme/logo", nil, admin), "logo")
		if n := events(); n != before {
			t.Errorf("refused writes recorded %d events", n-before)
		}
		resp := f.req("PATCH", h, crmTheme, map[string]any{"heading": "Sign in to Sales CRM", "accent": "#c2410c"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["accent"] != "#c2410c" || m["heading"] != "Sign in to Sales CRM" {
			t.Errorf("same value: %d %v", resp.StatusCode, m)
		}
		if n := events(); n != before+1 {
			t.Errorf("same value: %d events", n-before)
		}
		resp = f.req("PATCH", h, "/api/theme", map[string]any{"message": "Hello"}, admin)
		m = jsonOf(t, resp)
		if resp.StatusCode != 200 || m["accent"] != "#0b5cad" || m["message"] != "Hello" || m["logo"] == nil {
			t.Errorf("patch answer: %d %v", resp.StatusCode, m)
		}
		configured("patch answer", m, themeOf)
		resp = f.upload("PUT", h, "/api/theme/background", "image/png", pngOf(t, 64, 40), admin)
		m = jsonOf(t, resp)
		if resp.StatusCode != 200 || m["accent"] != "#0b5cad" || m["background"] == nil {
			t.Errorf("put answer: %d %v", resp.StatusCode, m)
		}
		configured("put answer", m, themeOf)
		resp = f.req("DELETE", h, "/api/theme/background", nil, admin)
		m = jsonOf(t, resp)
		if resp.StatusCode != 200 || m["accent"] != "#0b5cad" || m["background"] != nil || m["logo"] == nil {
			t.Errorf("delete answer: %d %v", resp.StatusCode, m)
		}
		configured("delete answer", m, themeOf)

		// Policy writes.
		before = events()
		conflict("require_mfa off", f.req("PATCH", h, "/api/policy", map[string]any{"require_mfa": false}, admin), "require_mfa")
		conflict("require_mfa null", f.req("PATCH", h, "/api/policy", map[string]any{"require_mfa": nil}, admin), "require_mfa")
		conflict("overridable", f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{"require_passkey", "allow_signup"}}, admin), "overridable")
		conflict("folder", f.req("PATCH", h, "/api/policy", map[string]any{"signup_folder_id": f.staff.ID}, admin), "signup_folder_id")
		conflict("crm passkey null", f.req("PATCH", h, crmPol, map[string]any{"require_passkey": nil}, admin), "require_passkey")
		if code, fd, _ := errOf(t, f.req("PATCH", h, crmPol, map[string]any{"require_mfa": true}, admin)); code != "locked" || fd != "require_mfa" {
			t.Errorf("configured lock: %s %s", code, fd)
		}
		if n := events(); n != before {
			t.Errorf("refused policy writes recorded %d events", n-before)
		}
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"require_mfa": true, "signup_folder_id": nil, "require_approval": true,
			"overridable": []string{"require_passkey"}}, admin)
		m = jsonOf(t, resp)
		if resp.StatusCode != 200 || m["require_approval"] != true || m["require_mfa"] != true || m["signup_folder_id"] != nil ||
			!equalStrings(m["overridable"], "require_passkey") || len(m["refs"].(map[string]any)) != 0 {
			t.Errorf("missing folder sent back: %d %v", resp.StatusCode, m)
		}
		configured("default policy answer", m, polOf)
		if n := events(); n != before+1 {
			t.Errorf("policy write: %d events", n-before)
		}
		resp = f.req("PATCH", h, crmPol, map[string]any{"require_mfa": nil}, admin)
		m = jsonOf(t, resp)
		eff, _ = m["effective"].(map[string]any)
		if resp.StatusCode != 200 || m["require_mfa"] != nil || eff["require_mfa"] != true || eff["require_passkey"] != true ||
			!equalStrings(m["locked"], "require_mfa", "passkey_key_uv", "passkey_key", "passkey_synced_uv", "passkey_synced", "allow_signup", "require_approval", "signup_folder_id") {
			t.Errorf("crm policy answer: %d %v", resp.StatusCode, m)
		}
		configured("crm policy answer", m, map[string]string{"require_passkey": file})
	})
}

func TestConfiguredPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		crm, _, err := f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{
			Slug: "crm", Name: "Sales CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddClientPrincipal(ctx, directory.System, crm.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		accent := "#c2410c"
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Accent: &accent}); err != nil {
			t.Fatal(err)
		}
		alice := f.login(t, "alice")
		f.enrolTOTP(t, alice)
		crmAuth := authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb")
		// Before: a password session gets a code.
		if u := location(t, f.do(t, "GET", crmAuth, alice, nil)); u.Query().Get("code") == "" {
			t.Fatalf("unconfigured: %s", u)
		}

		logo := logoPNG(t, 300, 80, color.RGBA{194, 65, 12, 255})
		configureDir(t, f.dir, &directory.Configured{
			Default: directory.ConfiguredScope{
				Settings: directory.Settings{Theme: directory.Theme{Accent: "#0b5cad", Wordmark: "ACME"}, Policy: directory.Policy{RequireMFA: bv(true)}},
				Source:   map[string]string{"accent": file, "wordmark": file, "require_mfa": "IDP_SETTING_REQUIRE_MFA"},
			},
			Clients: map[string]directory.ConfiguredScope{
				"crm": {Settings: directory.Settings{Theme: directory.Theme{Heading: "Sign in to Sales CRM"}}, Logo: &logo,
					Source: map[string]string{"heading": file, "logo": file}},
			},
		})
		id := crm.ID.String()

		// crm has no stored row: its page wears its own theme files, both served.
		page := body(f.do(t, "GET", "/login?return="+url.QueryEscape(crmAuth), "", nil))
		if keyOf(page) != id || !strings.Contains(page, "<h1>Sign in to Sales CRM</h1>") || !strings.Contains(page, "<title>Sign in · ACME</title>") ||
			!strings.Contains(page, `src="/theme/`+id+`/logo?v=`) {
			t.Errorf("crm's page:\n%s", page)
		}
		resp := f.do(t, "GET", "/theme/"+id+".css", "", nil)
		if css := body(resp); resp.StatusCode != 200 || !strings.Contains(css, "#0b5cad") {
			t.Errorf("crm.css: %d %s", resp.StatusCode, css)
		}
		resp = f.do(t, "GET", "/theme/"+id+"/logo", "", nil)
		if b := body(resp); resp.StatusCode != 200 || !bytes.Equal([]byte(b), logo.Data) || resp.Header.Get("ETag") != `"`+logo.Digest+`"` {
			t.Errorf("crm's logo: %d", resp.StatusCode)
		}
		// The default: configured over stored.
		resp = f.do(t, "GET", "/theme/default.css", "", nil)
		if css := body(resp); !strings.Contains(css, "#0b5cad") || strings.Contains(css, accent) {
			t.Errorf("default.css: %s", css)
		}
		if resp := f.do(t, "GET", "/theme/default/logo", "", nil); resp.StatusCode != 404 {
			t.Errorf("default logo: %d", resp.StatusCode)
		}

		// The configured require_mfa: the same password session is sent to the step-up.
		if u := location(t, f.do(t, "GET", crmAuth, alice, nil)); u.Path != "/login/mfa" || u.Query().Get("code") != "" {
			t.Errorf("configured require_mfa: %s", u)
		}

		// crm deleted: its theme files are gone.
		if err := f.dir.DeleteClient(ctx, directory.System, crm.ID); err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{"/theme/" + id + ".css", "/theme/" + id + "/logo"} {
			if resp := f.do(t, "GET", target, "", nil); resp.StatusCode != 404 {
				t.Errorf("%s after the deletion: %d", target, resp.StatusCode)
			}
		}
	})
}

// A configured theme_overridable through the admin API (theming-follow-default): reported under
// overridable with its source, another list refused, the configured list accepted, and clients'
// writes checked against it.
func TestConfiguredThemeOverridable(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin := f.login("admin")
		crm, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
			Slug: "crm", Name: "crm", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		crmTheme := "/api/clients/" + crm.ID.String() + "/theme"
		configureDir(t, f.dir, &directory.Configured{File: "/etc/idp/settings.yaml", Default: directory.ConfiguredScope{
			Settings: directory.Settings{Theme: directory.Theme{Locked: "wordmark message accent logo background"}},
			Source:   map[string]string{"theme_overridable": file},
		}})

		// Configured overrides reported: the list, and its source under overridable.
		m := jsonOf(t, f.req("GET", h, "/api/theme", nil, admin))
		if got, _ := m["configured"].(map[string]any); !equalStrings(m["overridable"], "heading") || got["overridable"] != file || len(got) != 1 {
			t.Errorf("default: overridable %v, configured %v", m["overridable"], m["configured"])
		}
		m = jsonOf(t, f.req("GET", h, crmTheme, nil, admin))
		if got, _ := m["configured"].(map[string]any); !equalStrings(m["locked"], "wordmark", "message", "accent", "logo", "background") || len(got) != 0 {
			t.Errorf("crm: locked %v, configured %v", m["locked"], m["configured"])
		}

		// Configured overrides refused: another list is 409 naming overridable; nothing recorded.
		resp := f.req("PATCH", h, "/api/theme", map[string]any{"overridable": []string{"heading", "message"}}, admin)
		if code, field, msg := errOf(t, resp); resp.StatusCode != 409 || code != "configured" || field != "overridable" || msg != "set by configuration" {
			t.Errorf("other overridable: %d %s %s %s", resp.StatusCode, code, field, msg)
		}
		var n int64
		gdb.Table("audit_events").Where("action = ?", "theme.update").Count(&n)
		if n != 0 {
			t.Errorf("refused write recorded: %d", n)
		}
		// The configured list again, with another field: 200, the field alone written.
		resp = f.req("PATCH", h, "/api/theme", map[string]any{"overridable": []string{"heading"}, "wordmark": "ACME"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["wordmark"] != "ACME" || !equalStrings(m["overridable"], "heading") {
			t.Errorf("configured list repeated: %d %v", resp.StatusCode, m)
		}

		// Clients' writes are checked against the configured lock.
		resp = f.req("PATCH", h, crmTheme, map[string]any{"accent": "#c2410c"}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 409 || code != "locked" || field != "accent" {
			t.Errorf("crm accent under the configured lock: %d %s %s", resp.StatusCode, code, field)
		}
		if code, field, _ := errOf(t, f.putUnread(h, crmTheme+"/logo", "image/png", admin)); code != "locked" || field != "logo" {
			t.Errorf("crm logo under the configured lock: %s %s", code, field)
		}
		resp = f.req("PATCH", h, crmTheme, map[string]any{"heading": "Sign in to Sales CRM"}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["heading"] != "Sign in to Sales CRM" {
			t.Errorf("crm heading: %d %v", resp.StatusCode, m)
		}
	})
}
