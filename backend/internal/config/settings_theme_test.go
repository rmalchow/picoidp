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
	if d := c.Settings.Default; d.Settings.Theme.Locked != "message accent logo background" || d.Source["theme_overridable"] != "IDP_SETTINGS_FILE" ||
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
	if d := c.Settings.Default; d.Settings.Theme.Locked != "wordmark accent logo background" || d.Source["theme_overridable"] != "IDP_SETTING_THEME_OVERRIDABLE" {
		t.Errorf("by variable: %q %v", d.Settings.Theme.Locked, d.Source)
	}
	c, err = loadFile(t, "default:\n  theme_overridable: [wordmark]\n", "IDP_SETTING_THEME_OVERRIDABLE=")
	if err != nil || c.Settings.Default.Source["theme_overridable"] != "IDP_SETTINGS_FILE" || c.Settings.Default.Settings.Theme.Locked != "heading message accent logo background" {
		t.Errorf("empty variable: %v %+v", err, c)
	}
	if c, err := loadFile(t, "", "IDP_SETTING_THEME_OVERRIDABLE="); err != nil || c.Settings != nil {
		t.Errorf("empty variable alone: %v %+v", err, c)
	}

	// The empty list locks every theme field.
	c, err = loadFile(t, "default:\n  theme_overridable: []\n")
	if err != nil || c.Settings.Default.Source["theme_overridable"] == "" || c.Settings.Default.Settings.Theme.Locked != "wordmark heading message accent logo background" {
		t.Errorf("empty list: %v %+v", err, c)
	}

	// A client's theme fields under the configured list: allowed ones accepted.
	c, err = loadFile(t, "default:\n  theme_overridable: [heading]\nclients:\n  crm:\n    heading: Sign in to Sales CRM\n")
	if err != nil || c.Settings.Clients["crm"].Settings.Theme.Heading != "Sign in to Sales CRM" {
		t.Errorf("allowed client field: %v", err)
	}
}

func TestSettingsThemeOverridableRefused(t *testing.T) {
	// Theme field in the policy list, and the other way round.
	wantIn(t, refused(t, "default:\n  overridable: [require_mfa, logo]\n"),
		"line 2: default.overridable: logo is a theming field; list it in theme_overridable")
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading, require_mfa]\n"),
		"line 2: default.theme_overridable: require_mfa is a policy field; list it in overridable")
	wantIn(t, refused(t, "default:\n  theme_overridable: [heading, title]\n"), "default.theme_overridable: unknown theme field title")
	wantIn(t, refused(t, "default:\n  theme_overridable: heading\n"), "default.theme_overridable: must be a list of theme fields")

	// Theme overrides on a client.
	wantIn(t, refused(t, "clients:\n  crm:\n    theme_overridable: [heading]\n"), "line 3: clients.crm.theme_overridable")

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
		{"IDP_SETTING_THEME_OVERRIDABLE=require_mfa", "IDP_SETTING_THEME_OVERRIDABLE: require_mfa is a policy field; list it in overridable"},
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
