package web

import (
	"bytes"
	"context"
	"image/color"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// TestAccountContract checks GET and PATCH /api/me against the account API contract
// (picorules api-account.md): the core field set, the brand's accent and background URL, and the
// language field named `language` with `locale` kept as its alias (api-account-contract change).
func TestAccountContract(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		log := slog.New(slog.DiscardHandler)
		dir := directory.New(gdb, log)
		acl := access.New(gdb, dir)
		hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
		a := auth.New(gdb, dir, hasher, &recorder{},
			auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
		if _, err := dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
			t.Fatal(err)
		}
		s := &site{mux: http.NewServeMux()}
		Mount(Deps{Auth: a, Dir: dir, Access: acl, OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp}).Base(s.mux)
		setRequired(t, dir, false)

		pw := "correct horse battery"
		hash, _ := hasher.Hash(ctx, pw)
		alice, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "alice", Email: "alice@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := ready(gdb, hash, "id = ?", alice.ID); err != nil {
			t.Fatal(err)
		}
		cookie := sessionCookie(s.do(t, "POST", "/login", "", url.Values{"login": {"alice"}, "password": {pw}}))
		if cookie == "" {
			t.Fatal("alice not signed in")
		}
		const js = "application/json"
		sys := directory.System

		// GET /api/me answers the whole core set, brand included.
		core := []string{"id", "username", "email", "email_verified", "display_name", "given_name", "family_name", "avatar_url", "language", "brand"}
		get := func() map[string]any {
			t.Helper()
			resp := s.call(t, "GET", "/api/me", cookie, "", nil)
			if resp.StatusCode != 200 {
				t.Fatalf("GET /api/me: %d", resp.StatusCode)
			}
			return decodeBody[map[string]any](t, resp)
		}
		m := get()
		for _, k := range core {
			if _, ok := m[k]; !ok {
				t.Errorf("GET /api/me lacks %q", k)
			}
		}
		brand := func(m map[string]any) map[string]any { return m["brand"].(map[string]any) }
		for _, k := range []string{"wordmark", "logo_url", "accent", "background_url"} {
			if _, ok := brand(m)[k]; !ok {
				t.Errorf("brand lacks %q", k)
			}
		}

		// Brand without a background image: the accent set, background_url null.
		if _, err := dir.UpdateTheme(ctx, sys, directory.DefaultSettingsID, directory.ThemePatch{Accent: strPtr("#0b5cad")}); err != nil {
			t.Fatal(err)
		}
		b := brand(get())
		if b["accent"] != "#0b5cad" || b["background_url"] != nil {
			t.Errorf("accent only: accent %v, background_url %v", b["accent"], b["background_url"])
		}

		// A background preset is not an image: still null.
		if _, err := dir.UpdateTheme(ctx, sys, directory.DefaultSettingsID, directory.ThemePatch{BackgroundPreset: strPtr("aurora")}); err != nil {
			t.Fatal(err)
		}
		if b := brand(get()); b["background_url"] != nil {
			t.Errorf("preset: background_url %v", b["background_url"])
		}

		// With a background image: its versioned URL of the default theme.
		bg, err := directory.NormalizeBackground(ctx, testPNG(t, 64, 40).Data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.SetThemeImage(ctx, sys, directory.DefaultSettingsID, "background", &bg); err != nil {
			t.Fatal(err)
		}
		if u, ok := brand(get())["background_url"].(string); !ok || !strings.HasPrefix(u, "/theme/default/background?v=") {
			t.Errorf("image: background_url %v", brand(get())["background_url"])
		}

		// PATCH with language stores it and answers it.
		resp := s.call(t, "PATCH", "/api/me", cookie, js, []byte(`{"language":"fr"}`))
		if p := decodeBody[map[string]any](t, resp); resp.StatusCode != 200 || p["language"] != "fr" {
			t.Errorf("PATCH language: %d %v", resp.StatusCode, p["language"])
		}
		if u, _ := dir.User(ctx, alice.ID); u.Locale != "fr" {
			t.Errorf("stored locale %q after PATCH language", u.Locale)
		}

		// PATCH with the alias locale does the same.
		resp = s.call(t, "PATCH", "/api/me", cookie, js, []byte(`{"locale":"de"}`))
		if p := decodeBody[map[string]any](t, resp); resp.StatusCode != 200 || p["language"] != "de" {
			t.Errorf("PATCH locale: %d %v", resp.StatusCode, p["language"])
		}
		if u, _ := dir.User(ctx, alice.ID); u.Locale != "de" {
			t.Errorf("stored locale %q after PATCH locale", u.Locale)
		}

		// Both names: language is used.
		resp = s.call(t, "PATCH", "/api/me", cookie, js, []byte(`{"language":"fr","locale":"de"}`))
		if p := decodeBody[map[string]any](t, resp); resp.StatusCode != 200 || p["language"] != "fr" {
			t.Errorf("PATCH both: %d %v", resp.StatusCode, p["language"])
		}

		// A language that is not offered is refused, naming the field the caller sent.
		for body, field := range map[string]string{`{"language":"xx"}`: "language", `{"locale":"xx"}`: "locale"} {
			resp := s.call(t, "PATCH", "/api/me", cookie, js, []byte(body))
			if resp.StatusCode != 422 || decodeBody[apiErr](t, resp).Field != field {
				t.Errorf("PATCH %s: %d", body, resp.StatusCode)
			}
		}
	})
}

func strPtr(v string) *string { return &v }

// testPNG is a small plain PNG as a theme image's upload, for the background.
func testPNG(t *testing.T, w, h int) directory.ThemeImage {
	t.Helper()
	return logoPNG(t, w, h, color.RGBA{20, 120, 60, 255})
}
