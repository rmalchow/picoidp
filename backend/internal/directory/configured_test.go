package directory

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func newClient(t *testing.T, s *Service, slug string) Client {
	t.Helper()
	c, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"},
		RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func configure(t *testing.T, s *Service, c *Configured) {
	t.Helper()
	if err := s.Configure(ctx, c); err != nil {
		t.Fatal(err)
	}
}

func src(fields ...string) map[string]string {
	m := map[string]string{}
	for _, f := range fields {
		m[f] = "IDP_SETTINGS_FILE"
	}
	return m
}

// storedRow is id's stored row, raw.
func storedRow(t *testing.T, gdb *gorm.DB, id uuid.UUID) Settings {
	t.Helper()
	var rows []Settings
	if err := gdb.Select(settingsCols).Where("id = ?", id).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return Settings{}
	}
	rows[0].UpdatedAt = utc(rows[0].UpdatedAt)
	return rows[0]
}

func TestFolderByPath(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		people := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "People"))
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, people.ID, "SignUps"))
		if f := must[Folder](t)(s.FolderByPath(ctx, "/")); f.ID != RootID {
			t.Errorf("/: %v", f.ID)
		}
		for _, p := range []string{"/People/SignUps", "/people/signups", "/PEOPLE/signups"} {
			if f, err := s.FolderByPath(ctx, p); err != nil || f.ID != signups.ID {
				t.Errorf("%s: %v %v", p, f.ID, err)
			}
		}
		for _, p := range []string{"/people/nope", "/nope/signups", "/signups"} {
			_, err := s.FolderByPath(ctx, p)
			wantErr(t, err, ErrNotFound)
		}
	})
}

func TestConfigure(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		var logs bytes.Buffer
		s.log = slog.New(slog.NewTextHandler(&logs, nil))
		crm := newClient(t, s, "crm")
		wiki := newClient(t, s, "wiki")
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		// The stored default names an existing folder and opens sign-up.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{AllowSignup: change(bp(true)), SignupFolderID: change(&signups.ID)}))
		if g := must[SignUp](t)(s.SignUpFor(ctx, "")); !g.Open {
			t.Fatalf("stored sign-up: %+v", g)
		}

		if err := s.Configure(ctx, nil); err != nil || s.conf != nil || logs.Len() != 0 {
			t.Fatalf("nil: %v %v %q", err, s.conf, logs.String())
		}
		err := s.Configure(ctx, &Configured{
			File: "/etc/idp/settings.yaml",
			Default: ConfiguredScope{
				Settings: Settings{Theme: Theme{Wordmark: "ACME"}}, SignupFolder: "/people/signups",
				Source: src("wordmark", "signup_folder_id"),
			},
			Clients: map[string]ConfiguredScope{
				"crm":     {Settings: Settings{Theme: Theme{Heading: "Sign in to Sales CRM"}}, Source: src("heading")},
				"billing": {Settings: Settings{Theme: Theme{Accent: "#c2410c"}}, Source: src("accent")},
				"empty":   {Source: map[string]string{}},
				"later":   {Settings: Settings{Theme: Theme{Heading: "Later"}}, Source: src("heading")},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		log := logs.String()
		for _, want := range []string{
			`level=WARN msg="settings: folder not found" key=default.signup_folder path=/people/signups`,
			`level=WARN msg="settings: client not found" key=clients.billing`,
			`level=INFO msg="settings configured" file=/etc/idp/settings.yaml default="wordmark signup_folder" crm=heading`,
		} {
			if !strings.Contains(log, want) {
				t.Errorf("log lacks %s:\n%s", want, log)
			}
		}
		if strings.Contains(log, "clients.empty") || strings.Contains(log, "Sales CRM") {
			t.Errorf("log: %s", log)
		}
		if _, ok := s.conf.byID[crm.ID]; !ok || s.conf.bySlug["crm"] != crm.ID || len(s.conf.byID) != 1 {
			t.Errorf("overlay: %+v", s.conf)
		}

		// The folder not found closes sign-up, although the stored default names an existing one.
		if g := must[SignUp](t)(s.SignUpFor(ctx, "")); g.Open {
			t.Errorf("sign-up open into the stored folder: %+v", g)
		}
		if d := must[Settings](t)(s.Settings(ctx, DefaultSettingsID)); d.Policy.SignupFolderID == nil || *d.Policy.SignupFolderID != uuid.Nil ||
			d.Theme.Wordmark != "ACME" {
			t.Errorf("default: %+v", d)
		}
		// crm by id and by slug; wiki has nothing.
		if own := must[Settings](t)(s.Settings(ctx, crm.ID)); own.Theme.Heading != "Sign in to Sales CRM" || own.ID != crm.ID {
			t.Errorf("crm by id: %+v", own)
		}
		def, own := must2(t)(s.PageSettings(ctx, "crm"))
		if own.Theme.Heading != "Sign in to Sales CRM" || own.ID != crm.ID || def.Theme.Wordmark != "ACME" {
			t.Errorf("crm by slug: %+v %+v", def, own)
		}
		if _, own, found, err := s.SettingsPair(ctx, wiki.ID); err != nil || found || !own.IsZero() {
			t.Errorf("wiki: %v %v %+v", err, found, own)
		}
		if got := s.Configured(crm.ID); len(got) != 1 || got["heading"] != "IDP_SETTINGS_FILE" {
			t.Errorf("Configured(crm): %v", got)
		}
		if got := s.Configured(wiki.ID); got == nil || len(got) != 0 {
			t.Errorf("Configured(wiki): %v", got)
		}
		// A client created after Configure gets nothing.
		later := newClient(t, s, "later")
		if _, own, found, _ := s.SettingsPair(ctx, later.ID); found || own.Theme.Heading != "" {
			t.Errorf("later by id: %+v", own)
		}
		if _, own := must2(t)(s.PageSettings(ctx, "later")); own.Theme.Heading != "" {
			t.Errorf("later by slug: %+v", own)
		}
		// crm deleted: nothing, by id and by slug; recreated under the same client_id: nothing.
		if err := s.DeleteClient(ctx, carol, crm.ID); err != nil {
			t.Fatal(err)
		}
		if _, own, found, _ := s.SettingsPair(ctx, crm.ID); found || own.Theme.Heading != "" {
			t.Errorf("deleted crm by id: %v %+v", found, own)
		}
		if _, own := must2(t)(s.PageSettings(ctx, "crm")); own.Theme.Heading != "" {
			t.Errorf("deleted crm by slug: %+v", own)
		}
		crm2 := newClient(t, s, "crm")
		if _, own, found, _ := s.SettingsPair(ctx, crm2.ID); found || own.Theme.Heading != "" {
			t.Errorf("recreated crm by id: %+v", own)
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm2.ID, ThemePatch{Accent: sp("#c2410c")}))
		if _, own := must2(t)(s.PageSettings(ctx, "crm")); own.Theme.Heading != "" || own.Theme.Accent != "#c2410c" || own.ID != crm2.ID {
			t.Errorf("recreated crm by slug: %+v", own)
		}
		if g := s.Configured(crm2.ID); len(g) != 0 {
			t.Errorf("recreated crm configured: %v", g)
		}
	})
}

func TestConfiguredReads(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm := newClient(t, s, "crm")
		wiki := newClient(t, s, "wiki")
		signups := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "signups"))
		other := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "other"))
		storedLogo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(100, 50))))
		confLogo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(200, 50))))
		confBg := must[ThemeImage](t)(NormalizeBackground(ctx, pngBytes(t, testImage(300, 200))))

		// Stored values differing from every configured one.
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Wordmark: sp("Stored"), Heading: sp("Stored heading"),
			Message: sp("Stored message"), Accent: sp("#c2410c")}))
		must[Settings](t)(s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", &storedLogo))
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: change(bp(false)), RequirePasskey: change(bp(false)),
			AllowSignup: change(bp(false)), RequireApproval: change(bp(false)), SignupFolderID: change(&other.ID),
			Overridable: &[]string{"require_mfa", "require_passkey", "allow_signup", "require_approval", "signup_folder_id"}}))
		must2(t)(s.UpdatePolicy(ctx, carol, wiki.ID, PolicyPatch{RequireMFA: change(bp(false))}))
		storedDef := storedRow(t, gdb, DefaultSettingsID)
		storedWiki := storedRow(t, gdb, wiki.ID)

		configure(t, s, &Configured{
			Default: ConfiguredScope{
				Settings: Settings{
					Theme:  Theme{Wordmark: "ACME", Heading: "", Message: "Hello\nthere", Accent: "#0b5cad"},
					Policy: Policy{RequireMFA: bp(true), RequirePasskey: bp(false), AllowSignup: bp(true), RequireApproval: bp(true), Overridable: "allow_signup"},
				},
				Logo: &confLogo, Background: &confBg, SignupFolder: "/signups",
				Source: map[string]string{"wordmark": "IDP_SETTINGS_FILE", "heading": "IDP_SETTINGS_FILE", "message": "IDP_SETTINGS_FILE",
					"accent": "IDP_SETTING_ACCENT", "logo": "IDP_SETTINGS_FILE", "background": "IDP_SETTINGS_FILE",
					"require_mfa": "IDP_SETTING_REQUIRE_MFA", "require_passkey": "IDP_SETTINGS_FILE", "allow_signup": "IDP_SETTINGS_FILE",
					"require_approval": "IDP_SETTINGS_FILE", "signup_folder_id": "IDP_SETTINGS_FILE", "overridable": "IDP_SETTINGS_FILE"},
			},
			Clients: map[string]ConfiguredScope{
				"crm": {Settings: Settings{Theme: Theme{Heading: "Sign in to Sales CRM"}, Policy: Policy{AllowSignup: bp(false)}},
					Logo: &confLogo, Source: src("heading", "logo", "allow_signup")},
			},
		})

		d := must[Settings](t)(s.Settings(ctx, DefaultSettingsID))
		if d.Theme.Wordmark != "ACME" || d.Theme.Heading != "" || d.Theme.Message != "Hello\nthere" || d.Theme.Accent != "#0b5cad" ||
			d.Theme.LogoDigest != confLogo.Digest || d.Theme.BackgroundDigest != confBg.Digest || d.Theme.BackgroundType != "image/jpeg" {
			t.Errorf("default theme: %+v", d.Theme)
		}
		if p := d.Policy; !*p.RequireMFA || *p.RequirePasskey || !*p.AllowSignup || !*p.RequireApproval || *p.SignupFolderID != signups.ID ||
			p.Overridable != "allow_signup" {
			t.Errorf("default policy: %+v", p)
		}
		// Images: digest and bytes from memory.
		for which, want := range map[string]ThemeImage{"logo": confLogo, "background": confBg} {
			got := must[ThemeImage](t)(s.ThemeImage(ctx, DefaultSettingsID, which))
			if !bytes.Equal(got.Data, want.Data) || got.Digest != want.Digest {
				t.Errorf("default %s not the configured one", which)
			}
			_, dg := must2s(t)(s.ThemeImageDigest(ctx, DefaultSettingsID, which))
			if dg != want.Digest {
				t.Errorf("default %s digest", which)
			}
		}
		// EffectivePolicy and Locked under the configured overridable: wiki's own require_mfa off is
		// locked.
		if l := Locked(d); !slices.Equal(l, []string{"require_mfa", "require_passkey", "passkey_key_uv", "passkey_key", "passkey_synced_uv", "passkey_synced", "require_approval", "signup_folder_id"}) {
			t.Errorf("Locked: %v", l)
		}
		if p := must[SignInPolicy](t)(s.PolicyFor(ctx, wiki.ID)); !p.RequireMFA || !p.AllowSignup || *p.SignupFolderID != signups.ID {
			t.Errorf("wiki's policy: %+v", p)
		}
		if p := must[SignInPolicy](t)(s.PolicyBySlug(ctx, "wiki")); !p.RequireMFA {
			t.Errorf("wiki by slug: %+v", p)
		}
		if p := must[SignInPolicy](t)(s.PolicyFor(ctx, AdminClientID)); !p.RequireMFA || !p.RequireApproval {
			t.Errorf("idp-admin: %+v", p)
		}
		// SignUpFor: the default's configured folder; crm's own allow_signup off (overridable).
		if g := must[SignUp](t)(s.SignUpFor(ctx, "")); !g.Open || g.Folder.ID != signups.ID || !g.Approval {
			t.Errorf("default sign-up: %+v", g)
		}
		if g := must[SignUp](t)(s.SignUpFor(ctx, "crm")); g.Open || g.ClientID != "crm" {
			t.Errorf("crm sign-up: %+v", g)
		}
		// crm has no stored row: found, own.ID crm's, its configured values; its logo from memory.
		_, own, found, err := s.SettingsPair(ctx, crm.ID)
		if err != nil || !found || own.ID != crm.ID || own.Theme.Heading != "Sign in to Sales CRM" || own.Theme.LogoDigest != confLogo.Digest ||
			own.Policy.AllowSignup == nil || *own.Policy.AllowSignup {
			t.Errorf("crm: %v %v %+v", err, found, own)
		}
		_, own = must2(t)(s.PageSettings(ctx, "crm"))
		if own.ID != crm.ID || own.Theme.Heading != "Sign in to Sales CRM" {
			t.Errorf("crm's page: %+v", own)
		}
		if img := must[ThemeImage](t)(s.ThemeImage(ctx, crm.ID, "logo")); img.Digest != confLogo.Digest {
			t.Error("crm's logo")
		}
		_, err = s.ThemeImage(ctx, crm.ID, "background")
		wantErr(t, err, ErrNotFound)
		if settingsRows(t, gdb, crm.ID) != 0 {
			t.Error("a row was written for crm")
		}
		// The stored rows are untouched.
		if got := storedRow(t, gdb, DefaultSettingsID); got.Theme != storedDef.Theme || got.Policy.Overridable != storedDef.Policy.Overridable ||
			*got.Policy.RequireMFA || *got.Policy.SignupFolderID != other.ID {
			t.Errorf("stored default changed: %+v", got)
		}
		if got := storedRow(t, gdb, wiki.ID); *got.Policy.RequireMFA != *storedWiki.Policy.RequireMFA {
			t.Errorf("stored wiki changed: %+v", got)
		}
		if n := len(events(t, gdb, "theme.update")) + len(events(t, gdb, "policy.update")); n != 4 {
			t.Errorf("%d events: Configure or a read recorded one", n)
		}

		// crm deleted: nothing configured answers for it.
		if err := s.DeleteClient(ctx, carol, crm.ID); err != nil {
			t.Fatal(err)
		}
		if _, own, found, err := s.SettingsPair(ctx, crm.ID); err != nil || found || own.Theme.Heading != "" {
			t.Errorf("deleted crm: %v %v %+v", err, found, own)
		}
		if _, own := must2(t)(s.PageSettings(ctx, "crm")); own.Theme.Heading != "" {
			t.Errorf("deleted crm by slug: %+v", own)
		}
		_, err = s.ThemeImage(ctx, crm.ID, "logo")
		wantErr(t, err, ErrNotFound)
		_, _, err = s.ThemeImageDigest(ctx, crm.ID, "logo")
		wantErr(t, err, ErrNotFound)
	})
}

func TestConfiguredWrites(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm := newClient(t, s, "crm")
		logo := must[ThemeImage](t)(NormalizeLogo(ctx, pngBytes(t, testImage(100, 50))))
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("#c2410c")}))
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_mfa", "require_passkey"}}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change(bp(false))}))
		storedDef, storedCrm := storedRow(t, gdb, DefaultSettingsID), storedRow(t, gdb, crm.ID)
		nEvents := func() int { return len(events(t, gdb, "theme.update")) + len(events(t, gdb, "policy.update")) }
		before := nEvents()

		configure(t, s, &Configured{
			Default: ConfiguredScope{
				Settings:     Settings{Theme: Theme{Accent: "#0b5cad"}, Policy: Policy{RequireMFA: bp(true), Overridable: "require_passkey"}},
				Logo:         &logo,
				SignupFolder: "/nowhere",
				Source:       src("accent", "logo", "require_mfa", "overridable", "signup_folder_id"),
			},
			Clients: map[string]ConfiguredScope{
				"crm": {Settings: Settings{Theme: Theme{Heading: "Sign in to Sales CRM"}, Policy: Policy{RequirePasskey: bp(true)}},
					Source: src("heading", "require_passkey")},
			},
		})
		conf := func(err error, field string) {
			t.Helper()
			var ce *ConfiguredError
			if !errors.As(err, &ce) || ce.Field != field {
				t.Errorf("got %v, want configured %s", err, field)
			}
		}
		// Refused: another value, "" and null, images, overridable; before locked.
		_, err := s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("#C2410C"), Wordmark: sp("ACME")})
		conf(err, "accent")
		_, err = s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("")})
		conf(err, "accent")
		_, err = s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("CRM"), Accent: sp("#c2410c")})
		conf(err, "heading")
		_, err = s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", &logo)
		conf(err, "logo")
		_, err = s.SetThemeImage(ctx, carol, DefaultSettingsID, "logo", nil)
		conf(err, "logo")
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: change(bp(false)), RequireApproval: change(bp(true))})
		conf(err, "require_mfa")
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: change[bool](nil)})
		conf(err, "require_mfa")
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_passkey", "allow_signup"}})
		conf(err, "overridable")
		other := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "other"))
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{SignupFolderID: change(&other.ID)})
		conf(err, "signup_folder_id")
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change[bool](nil)})
		conf(err, "require_passkey")
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change(bp(false))})
		conf(err, "require_passkey")
		if nEvents() != before {
			t.Errorf("refused writes recorded events")
		}
		if got := storedRow(t, gdb, DefaultSettingsID); got.Theme != storedDef.Theme || got.Policy.Overridable != storedDef.Policy.Overridable ||
			got.Policy.RequireMFA != nil || got.Policy.RequireApproval != nil || got.Policy.SignupFolderID != nil {
			t.Errorf("stored default changed: %+v", got)
		}
		if got := storedRow(t, gdb, crm.ID); got.Theme != storedCrm.Theme || got.Policy.RequirePasskey != nil {
			t.Errorf("stored crm changed: %+v", got)
		}

		// The same value: accepted, only the other fields changed and recorded.
		must[Settings](t)(s.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("#0B5CAD"), Wordmark: sp("ACME")}))
		evs := events(t, gdb, "theme.update")
		if d := evs[len(evs)-1].Detail; !strings.Contains(d, `"wordmark":["","ACME"]`) || strings.Contains(d, "accent") {
			t.Errorf("event: %s", d)
		}
		if got := storedRow(t, gdb, DefaultSettingsID); got.Theme.Accent != "#c2410c" || got.Theme.Wordmark != "ACME" {
			t.Errorf("stored after the same value: %+v", got.Theme)
		}
		// null for the configured folder that was not found counts as its value.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: change(bp(true)), SignupFolderID: change[uuid.UUID](nil),
			Overridable: &[]string{"require_passkey"}, RequireApproval: change(bp(true))}))
		evs = events(t, gdb, "policy.update")
		if d := evs[len(evs)-1].Detail; !strings.Contains(d, `"require_approval":[null,true]`) || strings.Contains(d, "require_mfa") ||
			strings.Contains(d, "overridable") || strings.Contains(d, "signup_folder_id") {
			t.Errorf("event: %s", d)
		}
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change(bp(true))}))
		if got := storedRow(t, gdb, crm.ID); got.Policy.RequirePasskey != nil {
			t.Errorf("configured value stored: %+v", got.Policy)
		}

		// The lock check uses the configured overridable: require_mfa locked though stored overridable.
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change(bp(true))})
		var le *LockedError
		if !errors.As(err, &le) || le.Field != "require_mfa" {
			t.Errorf("lock under the configured overridable: %v", err)
		}
		// Unsetting a locked value stays possible.
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change[bool](nil)}))

		// A Service without Configure (the seed) writes stored values as before.
		plain := New(gdb, slog.New(slog.DiscardHandler))
		must[Settings](t)(plain.UpdateTheme(ctx, carol, DefaultSettingsID, ThemePatch{Accent: sp("#767676")}))
		if got := must[Settings](t)(s.Settings(ctx, DefaultSettingsID)); got.Theme.Accent != "#0b5cad" {
			t.Errorf("hidden stored value shown: %+v", got.Theme)
		}
	})
}
