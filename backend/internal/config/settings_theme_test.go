package config

import (
	"testing"
)

// theme_overridable, the default's list of theme fields clients may override (theming-follow-default):
// stored negatively, as directory.Theme.Locked.
func TestSettingsThemeOverridable(t *testing.T) {
	// Theme overrides from the file.
	c, err := loadFile(t, "default:\n  theme_overridable: [heading, wordmark, heading]\n")
	if err != nil {
		t.Fatal(err)
	}
	if d := c.Settings.Default; d.Settings.Theme.Locked != "message accent font corners shadow logo background" || d.Source["theme_overridable"] != "IDP_SETTINGS_FILE" ||
		d.Source["overridable"] != "" {
		t.Errorf("from the file: %q %v", d.Settings.Theme.Locked, d.Source)
	}
	if got := c.Settings.Default.Settings.Theme.OverridableTheme(); len(got) != 2 || got[0] != "wordmark" || got[1] != "heading" {
		t.Errorf("overridable %v", got)
	}

	// Theme overrides by variable, over the file; an empty variable configures nothing.
	c, err = loadFile(t, "default:\n  theme_overridable: [wordmark]\n", "IDP_SETTING_THEME_OVERRIDABLE=heading, message")
	if err != nil {
		t.Fatal(err)
	}
	if d := c.Settings.Default; d.Settings.Theme.Locked != "wordmark accent font corners shadow logo background" || d.Source["theme_overridable"] != "IDP_SETTING_THEME_OVERRIDABLE" {
		t.Errorf("by variable: %q %v", d.Settings.Theme.Locked, d.Source)
	}
	c, err = loadFile(t, "default:\n  theme_overridable: [wordmark]\n", "IDP_SETTING_THEME_OVERRIDABLE=")
	if err != nil || c.Settings.Default.Source["theme_overridable"] != "IDP_SETTINGS_FILE" || c.Settings.Default.Settings.Theme.Locked != "heading message accent font corners shadow logo background" {
		t.Errorf("empty variable: %v %+v", err, c)
	}
	if c, err := loadFile(t, "", "IDP_SETTING_THEME_OVERRIDABLE="); err != nil || c.Settings != nil {
		t.Errorf("empty variable alone: %v %+v", err, c)
	}

	// The empty list locks every theme field.
	c, err = loadFile(t, "default:\n  theme_overridable: []\n")
	if err != nil || c.Settings.Default.Source["theme_overridable"] == "" || c.Settings.Default.Settings.Theme.Locked != "wordmark heading message accent font corners shadow logo background" {
		t.Errorf("empty list: %v %+v", err, c)
	}

	// A client's theme fields under the configured list: allowed ones accepted.
	c, err = loadFile(t, "default:\n  theme_overridable: [heading]\nclients:\n  crm:\n    heading: Sign in to Sales CRM\n")
	if err != nil || c.Settings.Clients["crm"].Settings.Theme.Heading != "Sign in to Sales CRM" {
		t.Errorf("allowed client field: %v", err)
	}
}

func TestSettingsThemeOverridableRefused(t *testing.T) {
	// The former policy list is no setting; a sign-in field is no theme field.
	wantIn(t, refused(t, "default:\n  overridable: [logo]\n"), "line 2: default.overridable: unknown setting")
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading, second_factor_methods]\n"),
		"line 2: default.theme_overridable: unknown theme field second_factor_methods")
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading, title]\n"), "default.theme_overridable: unknown theme field title")
	wantIn(t, refused(t, "default:\n  theme_overridable: heading\n"), "default.theme_overridable: must be a list of theme fields")

	// Theme overrides on a client.
	wantIn(t, refused(t, "clients:\n  crm:\n    theme_overridable: [heading]\n"), "line 3: clients.crm.theme_overridable: server-wide: set it under default")

	// Client theme value under a configured lock: a text and an image.
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading]\nclients:\n  crm:\n    accent: \"#c2410c\"\n"),
		"line 5: clients.crm.accent: the default does not let clients override accent")
	logo := pngFile(t, t.TempDir(), "logo.png", 200, 50)
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading]\nclients:\n  crm:\n    logo: "+logo+"\n"),
		"line 5: clients.crm.logo: the default does not let clients override logo")
	// The variable's lock contradicting the file's client.
	wantIn(t, refused(t, "clients:\n  crm:\n    message: Hello\n", "IDP_SETTING_THEME_OVERRIDABLE=heading"),
		"line 3: clients.crm.message: the default does not let clients override message")

	// The variable's refusals.
	for _, c := range []struct{ env, want string }{
		{"IDP_SETTING_THEME_OVERRIDABLE=heading,,message", "IDP_SETTING_THEME_OVERRIDABLE: must be theme field names separated by commas, without an empty item"},
		{"IDP_SETTING_THEME_OVERRIDABLE=heading,", "IDP_SETTING_THEME_OVERRIDABLE: must be theme field names separated by commas, without an empty item"},
		{"IDP_SETTING_THEME_OVERRIDABLE=allow_signup", "IDP_SETTING_THEME_OVERRIDABLE: unknown theme field allow_signup"},
		{"IDP_SETTING_THEME_OVERRIDABLE=title", "IDP_SETTING_THEME_OVERRIDABLE: unknown theme field title"},
	} {
		_, _, err := Load(with(c.env))
		if err == nil {
			t.Errorf("%s accepted", c.env)
			continue
		}
		wantIn(t, err.Error(), c.want)
	}
}

// The looks (theme-looks): three choices from the file or variables; a scope configures a
// background image or a preset, not both; the background's lock covers a client's preset.
func TestSettingsThemeLooks(t *testing.T) {
	c, err := loadFile(t, "default:\n  corners: round\n  background_preset: grid\nclients:\n  crm:\n    shadow: strong\n", "IDP_SETTING_CORNERS=small")
	if err != nil {
		t.Fatal(err)
	}
	if d := c.Settings.Default; d.Settings.Theme.Corners != "small" || d.Settings.Theme.BackgroundPreset != "grid" ||
		d.Source["corners"] != "IDP_SETTING_CORNERS" || d.Source["background_preset"] != "IDP_SETTINGS_FILE" {
		t.Errorf("default: %+v %v", d.Settings.Theme, d.Source)
	}
	if crm := c.Settings.Clients["crm"]; crm.Settings.Theme.Shadow != "strong" {
		t.Errorf("crm: %+v", crm.Settings.Theme)
	}
	wantIn(t, refused(t, "default:\n  corners: blob\n"), "default.corners")
	bg := pngFile(t, t.TempDir(), "bg.png", 64, 40)
	wantIn(t, refused(t, "default:\n  background_preset: dots\n  background: "+bg+"\n"),
		"default.background_preset: set either background or background_preset, not both")
	wantIn(t, refused(t, "", "IDP_SETTING_BACKGROUND="+bg, "IDP_SETTING_BACKGROUND_PRESET=dots"),
		"IDP_SETTING_BACKGROUND_PRESET: set either background or background_preset, not both")
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading]\nclients:\n  crm:\n    background_preset: dots\n"),
		"clients.crm.background_preset: the default does not let clients override background_preset")
}
