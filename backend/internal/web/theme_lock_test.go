package web

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// merge with the default's locks (theming-follow-default): a client's value of a locked field is
// kept but not applied, and applies again once unlocked.
func TestThemeLocksOnPages(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newThemedFixture(t, gdb)
		ctx := context.Background()
		crm := f.crm.ID.String()
		crmLogin := "/login?return=" + url.QueryEscape(authorizeURL("client_id", "crm", "redirect_uri", "https://crm.example.org/cb"))
		// The accent the page's stylesheet carries.
		accentOf := func(page string) string {
			t.Helper()
			m := cssLink.FindStringSubmatch(page)
			if m == nil {
				t.Fatalf("no theme stylesheet:\n%s", page)
			}
			href := strings.TrimPrefix(strings.TrimSuffix(m[0], `">`), `<link rel="stylesheet" href="`)
			css := body(f.do(t, "GET", href, "", nil))
			for _, a := range []string{"#0b5cad", "#c2410c"} {
				if strings.Contains(css, a) {
					return a
				}
			}
			return ""
		}

		crmName := "Sales CRM"
		if _, err := f.dir.UpdateTheme(ctx, directory.System, f.crm.ID, directory.ThemePatch{Wordmark: &crmName}); err != nil {
			t.Fatal(err)
		}

		// Unlocked: crm's own accent and logo.
		page := body(f.do(t, "GET", crmLogin, "", nil))
		if accentOf(page) != "#c2410c" || !strings.Contains(page, `<img class="brand-logo" src="/theme/`+crm+`/logo?v=`) {
			t.Fatalf("crm's own look not shown:\n%s", page)
		}

		// Accent and logo locked: the default's, crm's wordmark still its own; crm's values stay stored.
		lock := []string{"wordmark", "background"}
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Overridable: &lock}); err != nil {
			t.Fatal(err)
		}
		page = body(f.do(t, "GET", crmLogin, "", nil))
		if got := accentOf(page); got != "#0b5cad" {
			t.Errorf("locked accent: page uses %q", got)
		}
		if !strings.Contains(page, `<img class="brand-logo" src="/theme/default/logo?v=`) || strings.Contains(page, "/theme/"+crm+"/logo") {
			t.Errorf("locked logo: not the default's\n%s", page)
		}
		if !strings.Contains(page, "<title>Sign in · Sales CRM</title>") {
			t.Error("crm's wordmark not applied")
		}
		if own, err := f.dir.Settings(ctx, f.crm.ID); err != nil || own.Theme.Accent != "#c2410c" || own.Theme.LogoDigest == "" {
			t.Errorf("crm's values not kept: %+v %v", own.Theme, err)
		}

		// Unlocked again: crm's own accent and logo.
		all := directory.ThemeFields
		if _, err := f.dir.UpdateTheme(ctx, directory.System, directory.DefaultSettingsID, directory.ThemePatch{Overridable: &all}); err != nil {
			t.Fatal(err)
		}
		page = body(f.do(t, "GET", crmLogin, "", nil))
		if accentOf(page) != "#c2410c" || !strings.Contains(page, `<img class="brand-logo" src="/theme/`+crm+`/logo?v=`) {
			t.Errorf("unlocked: crm's look not back\n%s", page)
		}
	})
}
