package web

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// The dark rules come twice (signin-scheme-switch design.md): for the system's preference, under
// :root:not([data-theme="light"]) in a prefers-color-scheme media block, and for a stored choice,
// under :root[data-theme="dark"]. Each must have its twin, with the same declarations.
func TestSchemeTwins(t *testing.T) {
	css := string(stylesheet) + string(presetsStylesheet)
	rule := regexp.MustCompile(`(?s)([^{}]+?)\{([^{}]*)\}`)
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	pref, chosen := map[string]string{}, map[string]string{}
	for _, m := range regexp.MustCompile(`(?s)@media \(prefers-color-scheme: dark\) \{(.*?)\n\}`).FindAllStringSubmatch(css, -1) {
		for _, r := range rule.FindAllStringSubmatch(m[1], -1) {
			sel := norm(r[1])
			rest, ok := strings.CutPrefix(sel, `:root:not([data-theme="light"])`)
			if !ok {
				t.Errorf("dark rule %q not under :root:not([data-theme=\"light\"])", sel)
				continue
			}
			pref[strings.TrimSpace(rest)] = norm(r[2])
		}
	}
	for _, r := range rule.FindAllStringSubmatch(css, -1) {
		if rest, ok := strings.CutPrefix(norm(r[1]), `:root[data-theme="dark"]`); ok {
			chosen[strings.TrimSpace(rest)] = norm(r[2])
		}
	}
	if len(pref) < 5 {
		t.Fatalf("found %d dark rules", len(pref))
	}
	for sel, decl := range pref {
		if chosen[sel] != decl {
			t.Errorf("dark rule %q: preference %q, stored choice %q", sel, decl, chosen[sel])
		}
	}
	for sel := range chosen {
		if _, ok := pref[sel]; !ok && sel != "" {
			t.Errorf("stored-choice rule %q has no preference twin", sel)
		}
	}
}

// Every page loads the switch's script in <head>, without defer, and carries the hidden button;
// the one policy lets the idp's own scripts run.
func TestSchemeSwitchOnPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		resp := f.do(t, "GET", "/login?return="+url.QueryEscape(authorizeURL()), "", nil)
		b := body(resp)
		head, _, _ := strings.Cut(b, "</head>")
		if !strings.Contains(head, `<script src="/static/scheme.js"></script>`) {
			t.Errorf("no blocking scheme script in <head>:\n%s", head)
		}
		if !strings.Contains(b, `<button type="button" class="scheme" hidden>`) || !strings.Contains(b, "Dark mode") || !strings.Contains(b, "Light mode") {
			t.Errorf("no scheme switch:\n%s", b)
		}
		if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self'") || strings.Contains(got, "unsafe-inline") {
			t.Errorf("CSP %q", got)
		}
		if r := f.do(t, "GET", "/static/scheme.js", "", nil); r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/javascript") {
			t.Errorf("scheme.js: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
		}
	})
}
