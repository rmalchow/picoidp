package web

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// The platform "Attributions page" requirement, with IDP_ADMIN_URL set: both hosts serve it.
func TestAttributionsPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "https://"+adminHost)
		pages := map[string]string{}
		for _, host := range []string{baseHost, adminHost} {
			resp := f.req("GET", host, "/attributions", nil)
			b := body(resp)
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %d", host, resp.StatusCode)
			}
			for k, want := range map[string]string{
				"Content-Security-Policy": csp, "Cache-Control": "no-store", "Referrer-Policy": "no-referrer",
				"X-Content-Type-Options": "nosniff", "Content-Type": "text/html; charset=utf-8",
			} {
				if got := resp.Header.Get(k); got != want {
					t.Errorf("%s: %s = %q, want %q", host, k, got, want)
				}
			}
			if len(resp.Header.Values("Set-Cookie")) != 0 {
				t.Errorf("%s: sets a cookie", host)
			}
			for _, s := range []string{
				`id="logo-jellyfin"`,
				// Owner's own terms, linked.
				`<tr id="logo-harbor">`, `>Own terms</a>`, "Used under its owner's own terms.",
				// Unaltered.
				`<tr id="logo-openwebui">`, "Shown unaltered on a white disc",
				// A Go module with version, licence and source link.
				`<a href="https://pkg.go.dev/github.com/go-sql-driver/mysql@v`, `>github.com/go-sql-driver/mysql</a>`, "<td>MPL-2.0</td>",
				">Go standard library</a>",
				// The fonts and the UI icons with their licence texts.
				"SIL OPEN FONT LICENSE", "Copyright (c) 2026 Lucide Icons and Contributors",
				"Noto Sans Hebrew, Copyright 2024 The Noto Project Authors",
			} {
				if !strings.Contains(b, s) {
					t.Errorf("%s: page lacks %q", host, s)
				}
			}
			if strings.Count(b, "<script") != 1 || !strings.Contains(b, `<script src="/static/scheme.js"></script>`) {
				t.Errorf("%s: page holds a script but the scheme switch's", host)
			}
			pages[host] = b
		}
		// App lists per host: the base host links the profile app's list, the admin host the admin app's.
		if b := pages[baseHost]; !strings.Contains(b, `href="/profile/3rdpartylicenses.txt"`) || strings.Contains(b, "/admin/3rdpartylicenses.txt") {
			t.Error("base host: wrong app lists")
		}
		if b := pages[adminHost]; !strings.Contains(b, `href="/admin/3rdpartylicenses.txt"`) || strings.Contains(b, "/profile/3rdpartylicenses.txt") {
			t.Error("admin host: wrong app lists")
		}

		// A signed-in visitor gets the same page, and no cookie.
		resp := f.req("GET", baseHost, "/attributions", nil, f.login("alice"))
		if b := body(resp); b != pages[baseHost] || len(resp.Header.Values("Set-Cookie")) != 0 {
			t.Errorf("signed in: same page %v, Set-Cookie %q", b == pages[baseHost], resp.Header.Values("Set-Cookie"))
		}

		// The licence files.
		for _, host := range []string{baseHost, adminHost} {
			for target, has := range map[string]string{
				"/attributions/go-modules.txt":        "Module: github.com/go-sql-driver/mysql v",
				"/attributions/licenses/GPL-3.0.txt":  "GNU GENERAL PUBLIC LICENSE",
				"/attributions/licenses/AGPL-3.0.txt": "GNU AFFERO GENERAL PUBLIC LICENSE",
			} {
				resp := f.req("GET", host, target, nil)
				if b := body(resp); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
					resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(b, has) {
					t.Errorf("%s %s: %d %q", host, target, resp.StatusCode, resp.Header.Get("Content-Type"))
				}
			}
			for _, target := range []string{"/attributions/licenses/MIT.txt", "/attributions/licenses/GPL-3.0", "/attributions/licenses/..%2Flogos.json"} {
				if resp := f.req("GET", host, target, nil); resp.StatusCode != 404 {
					t.Errorf("%s %s: %d, want 404", host, target, resp.StatusCode)
				}
			}
		}

		// A copyleft logo links the licence text the binary carries and names the file as its own source.
		if b := pages[baseHost]; !strings.Contains(b, `<a href="/attributions/licenses/AGPL-3.0.txt">`) || !strings.Contains(b, "The logo file is its own source.") {
			t.Error("copyleft logo: no licence text link or own-source note")
		}
	})
}

// Built-in logo responses admit inline images in their sandboxing CSP; uploaded ones do not.
func TestAppLogoCSP(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "https://"+adminHost)
		resp := f.req("GET", baseHost, "/static/app-logos/openwebui.svg", nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != "default-src 'none'; img-src data:; sandbox" ||
			resp.Header.Get("Content-Type") != "image/svg+xml" {
			t.Errorf("built-in logo: %d %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
		}
		if resp := f.req("GET", baseHost, "/static/app-logos/nope.svg", nil); resp.StatusCode != 404 {
			t.Errorf("unknown logo: %d", resp.StatusCode)
		}
	})
}

// Without the web apps built, the page says so, links no package list, and still carries the
// licence text of the icon set the sign-in pages draw (signin-client-chip; platform "Icon licence
// without the apps").
func TestAttributionsWithoutApps(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		log := slog.New(slog.DiscardHandler)
		h := &handler{dir: directory.New(gdb, log), log: log}
		for _, c := range []struct {
			name  string
			apps  []appList
			lists bool
		}{
			{"without apps", nil, false},
			{"with apps", []appList{{"profile", "/profile/3rdpartylicenses.txt"}}, true},
		} {
			w := httptest.NewRecorder()
			h.attributionsPage(c.apps)(w, httptest.NewRequest("GET", "/attributions", nil).WithContext(context.Background()))
			b := w.Body.String()
			if w.Code != 200 || !strings.Contains(b, "Copyright (c) 2026 Lucide Icons and Contributors") ||
				!strings.Contains(b, "Permission to use, copy, modify, and/or distribute this software for any") {
				t.Errorf("%s: %d, no Lucide ISC text", c.name, w.Code)
			}
			if got := strings.Contains(b, "3rdpartylicenses.txt"); got != c.lists {
				t.Errorf("%s: links a package list %v", c.name, got)
			}
			if got := strings.Contains(b, "The web apps are not built into this binary."); got == c.lists {
				t.Errorf("%s: not-built note %v", c.name, got)
			}
		}
	})
}
