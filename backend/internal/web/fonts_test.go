package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestFonts: the one copy of the fonts (theme-fonts): fonts.css revalidated and compressed when
// accepted, the files it names immutable, anything else 404; a theme's font heads the stack and
// picks the preloaded slice.
func TestFonts(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)

		resp := f.do(t, "GET", "/static/fonts/fonts.css", "", nil)
		css := body(resp)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/css; charset=utf-8" || resp.Header.Get("Cache-Control") != "no-cache" ||
			resp.Header.Get("ETag") == "" || resp.Header.Get("Content-Encoding") != "" ||
			!strings.Contains(css, "--font-sans:var(--font,'Roboto Condensed'),'Noto Sans Hebrew',system-ui,sans-serif") {
			t.Fatalf("fonts.css: %d %v", resp.StatusCode, resp.Header)
		}
		for _, family := range []string{"Roboto Condensed", "Noto Sans", "Noto Sans Hebrew"} {
			if !strings.Contains(css, "font-family:'"+family+"';") {
				t.Errorf("fonts.css lacks %s", family)
			}
		}
		// Chinese, Japanese and Korean are left to the system's fonts: no CJK family is embedded.
		if strings.Contains(css, "Noto Sans SC") || strings.Contains(css, "Noto Sans TC") || strings.Contains(css, "U+4e00") {
			t.Error("fonts.css covers CJK")
		}
		if resp := f.do(t, "GET", "/static/fonts/fonts.css", "", nil, "If-None-Match", resp.Header.Get("ETag")); resp.StatusCode != 304 {
			t.Errorf("fonts.css revalidated: %d", resp.StatusCode)
		}

		// Compressed when accepted, the same stylesheet.
		resp = f.do(t, "GET", "/static/fonts/fonts.css", "", nil, "Accept-Encoding", "gzip, br")
		if resp.Header.Get("Content-Encoding") != "gzip" || resp.Header.Get("Vary") != "Accept-Encoding" {
			t.Fatalf("gzip: %v", resp.Header)
		}
		zr, err := gzip.NewReader(bytes.NewReader([]byte(body(resp))))
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := io.ReadAll(zr); string(b) != css {
			t.Error("gzip: another stylesheet")
		}
		if resp := f.do(t, "GET", "/static/fonts/fonts.css", "", nil, "Accept-Encoding", "gzip;q=0"); resp.Header.Get("Content-Encoding") != "" {
			t.Error("gzip;q=0 compressed")
		}

		// Every file it names is served for a year; others are 404.
		names := regexp.MustCompile(`url\(\./([^)]+)\)`).FindAllStringSubmatch(css, -1)
		// Seven slices each of Roboto Condensed and Noto Sans, and Noto Sans Hebrew's one.
		if len(names) != 15 {
			t.Fatalf("%d font files", len(names))
		}
		resp = f.do(t, "GET", "/static/fonts/"+names[0][1], "", nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "font/woff2" ||
			resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("font file: %d %v", resp.StatusCode, resp.Header)
		}
		for _, p := range []string{"nope.woff2", "fonts.json", "noto-sans-OFL.txt", "..%2fidp.css"} {
			if resp := f.do(t, "GET", "/static/fonts/"+p, "", nil); resp.StatusCode != 404 {
				t.Errorf("%s: %d", p, resp.StatusCode)
			}
		}

		// The pages link the stylesheet and preload the head's latin slice; a theme of Noto Sans
		// alone links a theme stylesheet and preloads Noto Sans.
		page := body(f.do(t, "GET", "/login", "", nil))
		if !strings.Contains(page, `<link rel="stylesheet" href="/static/fonts/fonts.css">`) || !strings.Contains(page, fontPreload[""]) || keyOf(page) != "" {
			t.Errorf("built-in page: %s", page)
		}
		noto := "noto-sans"
		if _, err := f.dir.UpdateTheme(context.Background(), directory.System, directory.DefaultSettingsID, directory.ThemePatch{Font: &noto}); err != nil {
			t.Fatal(err)
		}
		page = body(f.do(t, "GET", "/login", "", nil))
		if !strings.Contains(page, fontPreload["noto-sans"]) || keyOf(page) != "default" {
			t.Errorf("Noto Sans page: %s", page)
		}
		if b := body(f.do(t, "GET", "/theme/default.css", "", nil)); !strings.Contains(b, "--font: 'Noto Sans';") {
			t.Errorf("theme stylesheet: %q", b)
		}
	})
}

// TestStaticFiles: the pages' stylesheet and scripts are revalidated against an ETag and
// gzip-compressed when accepted; the icon stays cached for a week.
func TestStaticFiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		for _, name := range []string{"idp.css", "passkey.js", "code.js", "digits.js", "recovery.js", "remember.js"} {
			resp := f.do(t, "GET", "/static/"+name, "", nil)
			plain := body(resp)
			if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-cache" || resp.Header.Get("ETag") == "" ||
				resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Content-Encoding") != "" || plain == "" {
				t.Fatalf("%s: %d %v", name, resp.StatusCode, resp.Header)
			}
			if r := f.do(t, "GET", "/static/"+name, "", nil, "If-None-Match", resp.Header.Get("ETag")); r.StatusCode != 304 {
				t.Errorf("%s revalidated: %d", name, r.StatusCode)
			}
			resp = f.do(t, "GET", "/static/"+name, "", nil, "Accept-Encoding", "gzip, br")
			if resp.Header.Get("Content-Encoding") != "gzip" || resp.Header.Get("Vary") != "Accept-Encoding" {
				t.Fatalf("%s gzip: %v", name, resp.Header)
			}
			zr, err := gzip.NewReader(bytes.NewReader([]byte(body(resp))))
			if err != nil {
				t.Fatal(err)
			}
			if b, _ := io.ReadAll(zr); string(b) != plain {
				t.Errorf("%s gzip: another file", name)
			}
			if r := f.do(t, "GET", "/static/"+name, "", nil, "Accept-Encoding", "gzip", "If-None-Match", resp.Header.Get("ETag")); r.StatusCode != 304 {
				t.Errorf("%s gzip revalidated: %d", name, r.StatusCode)
			}
		}
		if resp := f.do(t, "GET", "/favicon.ico", "", nil); resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "public, max-age=604800" {
			t.Errorf("favicon: %d %v", resp.StatusCode, resp.Header)
		}
	})
}
