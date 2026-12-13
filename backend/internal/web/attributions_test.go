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
		// The admin app's logo catalogue credits, linked where the admin app is served.
		if !strings.Contains(pages[adminHost], `href="/admin/app-logo-credits.html"`) || strings.Contains(pages[baseHost], "app-logo-credits") {
			t.Error("logo credits linked on the wrong host")
		}

		// A signed-in visitor gets the same page, and no cookie.
		resp := f.req("GET", baseHost, "/attributions", nil, f.login("alice"))
		if b := body(resp); b != pages[baseHost] || len(resp.Header.Values("Set-Cookie")) != 0 {
			t.Errorf("signed in: same page %v, Set-Cookie %q", b == pages[baseHost], resp.Header.Values("Set-Cookie"))
		}

		// The Go licence texts; no other licence file.
		for _, host := range []string{baseHost, adminHost} {
			resp := f.req("GET", host, "/attributions/go-modules.txt", nil)
			if b := body(resp); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/plain; charset=utf-8" ||
				resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(b, "Module: github.com/go-sql-driver/mysql v") {
				t.Errorf("%s go-modules.txt: %d %q", host, resp.StatusCode, resp.Header.Get("Content-Type"))
			}
			if resp := f.req("GET", host, "/attributions/licenses/GPL-3.0.txt", nil); resp.StatusCode != 404 {
				t.Errorf("%s licences: %d, want 404", host, resp.StatusCode)
			}
			if resp := f.req("GET", host, "/static/app-logos/jellyfin.svg", nil); resp.StatusCode != 404 {
				t.Errorf("%s built-in logo: %d, want 404", host, resp.StatusCode)
			}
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
			{"with apps", []appList{{Name: "profile", URL: "/profile/3rdpartylicenses.txt"}}, true},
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
