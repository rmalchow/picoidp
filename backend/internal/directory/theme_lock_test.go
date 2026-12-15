package directory

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// The default's theme locks (theming-follow-default): which client theme fields the default lets
// clients override, and what a lock does to a client's write.

func wantLocked(t *testing.T, err error, field string) {
	t.Helper()
	var le *LockedError
	if !errors.As(err, &le) || le.Field != field {
		t.Errorf("got %v, want locked %s", err, field)
	}
}

func TestThemeLocks(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm := addClient(t, s, "crm")
		logo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(480, 120))))

		// Everything overridable by default: nothing stored, every field.
		if got := (Theme{}).OverridableTheme(); !slices.Equal(got, ThemeFields) {
			t.Errorf("nothing stored: %v", got)
		}

		// crm keeps its own accent and logo from before any lock.
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#c2410c")}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo))

		// Validation: an unknown name, and overridable on a client.
		_, err := s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"heading", "require_mfa"}})
		wantInvalid(t, err, "overridable")
		_, err = s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Overridable: &[]string{}})
		wantInvalid(t, err, "overridable")
		if n := settingsRows(t, gdb, DefaultSettingsID); n != 0 {
			t.Errorf("refused patches stored a default: %d rows", n)
		}

		// Default holding only a lock: accent, logo and background locked, no field set; stored,
		// canonical order whatever the request's.
		st := must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"message", "wordmark", "heading"}}))
		if st.Theme.Locked != "accent font corners shadow topbar logo_plate logo background" || !slices.Equal(st.Theme.OverridableTheme(), []string{"wordmark", "heading", "message"}) {
			t.Errorf("locked %q", st.Theme.Locked)
		}
		if n := settingsRows(t, gdb, DefaultSettingsID); n != 1 {
			t.Errorf("default holding only a lock: %d rows", n)
		}
		if ev := events(t, gdb, "theme.update"); !strings.Contains(ev[len(ev)-1].Detail,
			`"overridable":[["wordmark","heading","message","accent","font","corners","shadow","topbar","logo_plate","logo","background"],["wordmark","heading","message"]]`) ||
			ev[len(ev)-1].Target() != RootID {
			t.Errorf("audit: %s", ev[len(ev)-1].Detail)
		}

		// Value kept under a lock: crm's accent and logo stay stored.
		if got := storedRow(t, gdb, crm.ID); got.Theme.Accent != "#c2410c" || got.Theme.LogoDigest != logo.Digest {
			t.Errorf("kept: %+v", got.Theme)
		}

		// Locked field refused: another value, on a text and an image; nothing changes.
		_, err = s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#0b5cad"), Heading: sp("CRM")})
		wantLocked(t, err, "accent")
		other := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(300, 80))))
		_, err = s.SetThemeImage(ctx, carol, crm.ID, "logo", &other)
		wantLocked(t, err, "logo")
		bg := must[ThemeImage](t)(NormalizeBackground(ctx, webpSolid(640, 400, 10, 120, 60)))
		_, err = s.SetThemeImage(ctx, carol, crm.ID, "background", &bg)
		wantLocked(t, err, "background")
		if got := storedRow(t, gdb, crm.ID); got.Theme.Accent != "#c2410c" || got.Theme.Heading != "" || got.Theme.LogoDigest != logo.Digest || got.Theme.BackgroundDigest != "" {
			t.Errorf("after refusals: %+v", got.Theme)
		}
		for which, want := range map[string]bool{"logo": true, "background": true, "heading": false} {
			if got, err := s.ThemeFieldLocked(ctx, crm.ID, which); err != nil || got != want {
				t.Errorf("ThemeFieldLocked(crm, %s) = %v, %v", which, got, err)
			}
		}
		if got, err := s.ThemeFieldLocked(ctx, DefaultSettingsID, "logo"); err != nil || got {
			t.Errorf("ThemeFieldLocked(default) = %v, %v", got, err)
		}
		// The current value again and an unlocked field are accepted.
		st = must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#C2410C"), Heading: sp("CRM")}))
		if st.Theme.Heading != "CRM" || st.Theme.Accent != "#c2410c" {
			t.Errorf("kept value with another field: %+v", st.Theme)
		}
		// The default itself is never locked.
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("#0b5cad")}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", &other))

		// Locked field emptied, locked image removed: accepted.
		st = must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("")}))
		if st.Theme.Accent != "" {
			t.Errorf("emptied: %+v", st.Theme)
		}
		st = must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", nil))
		if st.Theme.LogoDigest != "" {
			t.Errorf("logo not removed: %+v", st.Theme)
		}

		// Unlocked again: the logo may be set on crm again.
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"wordmark", "heading", "message", "logo"}}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo))
		_, err = s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#c2410c")})
		wantLocked(t, err, "accent")

		// The default, emptied and every field overridable again, is removed.
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("")}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", nil))
		if n := settingsRows(t, gdb, DefaultSettingsID); n != 1 {
			t.Errorf("default with a lock removed: %d rows", n)
		}
		st = must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &ThemeFields}))
		if n := settingsRows(t, gdb, DefaultSettingsID); n != 0 || !st.IsZero() {
			t.Errorf("empty default kept: %d rows", n)
		}
		// The same list again changes nothing and records nothing.
		before := len(events(t, gdb, "theme.update"))
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"background", "logo", "logo_plate", "topbar", "shadow", "corners", "font", "accent", "message", "heading", "wordmark"}}))
		if n := len(events(t, gdb, "theme.update")); n != before {
			t.Errorf("no-op recorded: %d events", n-before)
		}
	})
}

// A configured theme_overridable is the lock clients' writes are checked against, and the
// default's overridable may only be given its configured value.
func TestThemeLocksConfigured(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm := addClient(t, s, "crm")
		configure(t, s, &Configured{File: "/etc/idp/settings.yaml", Default: ConfiguredScope{
			Settings: Settings{Theme: Theme{Locked: "wordmark message accent font corners shadow topbar logo_plate logo background"}}, Source: src("theme_overridable"),
		}})
		// Nothing stored for the default: the configured lock applies.
		_, err := s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Accent: sp("#c2410c")})
		wantLocked(t, err, "accent")
		logo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(480, 120))))
		_, err = s.SetThemeImage(ctx, carol, crm.ID, "logo", &logo)
		wantLocked(t, err, "logo")
		if got, err := s.ThemeFieldLocked(ctx, crm.ID, "logo"); err != nil || !got {
			t.Errorf("ThemeFieldLocked under the configured lock: %v %v", got, err)
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("Sign in to Sales CRM")}))

		// Another overridable list refused naming overridable; the configured one dropped.
		_, err = s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"heading", "message"}})
		var ce *ConfiguredError
		if !errors.As(err, &ce) || ce.Field != "overridable" {
			t.Errorf("other overridable: %v", err)
		}
		before := len(events(t, gdb, "theme.update"))
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Overridable: &[]string{"heading"}, Wordmark: sp("ACME")}))
		evs := events(t, gdb, "theme.update")
		if len(evs) != before+1 || strings.Contains(evs[len(evs)-1].Detail, "overridable") {
			t.Errorf("configured overridable recorded: %s", evs[len(evs)-1].Detail)
		}
		if got := storedRow(t, gdb, DefaultSettingsID); got.Theme.Locked != "" || got.Theme.Wordmark != "ACME" {
			t.Errorf("configured lock stored: %+v", got.Theme)
		}
	})
}
