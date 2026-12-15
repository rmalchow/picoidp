package directory

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Configured settings (settings-provisioning design.md Decisions 7, 8): values fixed by the
// settings file IDP_SETTINGS_FILE and the IDP_SETTING_* variables, read once at start by
// internal/config, installed by Configure, and laid over the stored values at every read.

// Configured is what the configuration fixes: the default's fields and, by client_id, clients'.
type Configured struct {
	File    string                     // IDP_SETTINGS_FILE, "" when only variables configure
	Default ConfiguredScope            //
	Clients map[string]ConfiguredScope // by client_id, from the file
}

// ConfiguredScope is one scope's configured fields. A field is configured when Source names it;
// its value is in Settings (a text "" is a value), its image in Logo or Background, its folder
// in SignupFolder as a path until Configure resolves it into Settings.Policy.SignupFolderID.
type ConfiguredScope struct {
	Settings         Settings
	Logo, Background *ThemeImage
	SignupFolder     string
	Source           map[string]string // API field name → "IDP_SETTINGS_FILE" | "IDP_SETTING_…"
}

// ConfiguredFields are the API's names of the configurable fields, in the order the start's log
// line lists them. theme_overridable, the theme's list of fields clients may override, keeps its
// configuration name here and in Source (theming-follow-default design.md Decision 4); the theme
// answer reports it under overridable. The sign-in setting's fields are the default's only.
var ConfiguredFields = []string{"wordmark", "heading", "message", "accent", "font", "corners", "shadow", "topbar", "logo_plate", "logo", "background", "background_preset",
	"passkey_first_factor", "second_factor_required", "second_factor_methods", "second_factor_user_verification",
	"mail_fallback", "admin_require_second_factor", "admin_second_factor_methods", "admin_require_user_verification",
	"admin_refuse_passkey_alone", "admin_refuse_mail_fallback", "allow_signup", "require_approval",
	"signup_folder_id", "theme_overridable"}

// ConfiguredError refuses a write giving a configured field another value than the configured one.
type ConfiguredError struct{ Field string }

func (e *ConfiguredError) Error() string { return e.Field + ": set by configuration" }

// overlay is the installed configuration: written once by Configure, before any other goroutine
// of the Service exists, and never again.
type overlay struct {
	def    ConfiguredScope
	byID   map[uuid.UUID]ConfiguredScope
	bySlug map[string]uuid.UUID
}

func (c ConfiguredScope) has(field string) bool { return c.Source[field] != "" }

// names lists the configured fields by the configuration's names (signup_folder).
func (c ConfiguredScope) names() string {
	var out []string
	for _, f := range ConfiguredFields {
		if c.has(f) {
			out = append(out, strings.TrimSuffix(f, "_id"))
		}
	}
	return strings.Join(out, " ")
}

// Configure installs c, resolving client ids to client objects and folder paths to folders. A
// client id that names no client is skipped and a folder path that names no folder configures
// a folder that does not exist (the nil UUID), each with a warning. Only a database error is
// returned. Called once, before the Service is shared; nil configures nothing.
func (s *Service) Configure(ctx context.Context, c *Configured) error {
	if c == nil {
		return nil
	}
	o := &overlay{byID: map[uuid.UUID]ConfiguredScope{}, bySlug: map[string]uuid.UUID{}}
	var err error
	if o.def, err = s.resolveFolder(ctx, "default", c.Default); err != nil {
		return err
	}
	logArgs := []any{"file", c.File, "default", o.def.names()}
	for _, slug := range slices.Sorted(maps.Keys(c.Clients)) {
		sc := c.Clients[slug]
		if len(sc.Source) == 0 {
			continue // configures nothing: not looked up
		}
		cl, err := s.ClientBySlug(ctx, slug)
		if errors.Is(err, ErrNotFound) {
			s.log.WarnContext(ctx, "settings: client not found", "key", "clients."+slug)
			continue
		} else if err != nil {
			return err
		}
		if sc, err = s.resolveFolder(ctx, "clients."+slug, sc); err != nil {
			return err
		}
		o.byID[cl.ID], o.bySlug[slug] = sc, cl.ID
		logArgs = append(logArgs, slug, sc.names())
	}
	s.conf = o
	s.log.InfoContext(ctx, "settings configured", logArgs...)
	return nil
}

func (s *Service) resolveFolder(ctx context.Context, key string, sc ConfiguredScope) (ConfiguredScope, error) {
	if !sc.has("signup_folder_id") {
		return sc, nil
	}
	id := uuid.Nil // names no folder: sign-up closed, as for a deleted folder
	switch f, err := s.FolderByPath(ctx, sc.SignupFolder); {
	case errors.Is(err, ErrNotFound):
		s.log.WarnContext(ctx, "settings: folder not found", "key", key+".signup_folder", "path", sc.SignupFolder)
	case err != nil:
		return sc, err
	default:
		id = f.ID
	}
	sc.Settings.Policy.SignupFolderID = &id
	return sc, nil
}

// Configured returns the configured fields of id's scope (DefaultSettingsID or a client's id)
// with their sources; empty when none.
func (s *Service) Configured(id uuid.UUID) map[string]string {
	out := map[string]string{}
	if sc, ok := s.configuredScope(id); ok {
		maps.Copy(out, sc.Source)
	}
	return out
}

// configuredScope is id's configured scope, if any.
func (s *Service) configuredScope(id uuid.UUID) (ConfiguredScope, bool) {
	if s.conf == nil {
		return ConfiguredScope{}, false
	}
	if id == DefaultSettingsID {
		return s.conf.def, len(s.conf.def.Source) > 0
	}
	sc, ok := s.conf.byID[id]
	return sc, ok
}

// apply lays sc's configured fields over st.
func (sc ConfiguredScope) apply(st *Settings) {
	c := sc.Settings
	for _, f := range []struct {
		name     string
		dst, val *string
	}{
		{"wordmark", &st.Theme.Wordmark, &c.Theme.Wordmark}, {"heading", &st.Theme.Heading, &c.Theme.Heading},
		{"message", &st.Theme.Message, &c.Theme.Message}, {"accent", &st.Theme.Accent, &c.Theme.Accent},
		{"font", &st.Theme.Font, &c.Theme.Font},
		{"corners", &st.Theme.Corners, &c.Theme.Corners}, {"shadow", &st.Theme.Shadow, &c.Theme.Shadow},
		{"topbar", &st.Theme.Topbar, &c.Theme.Topbar}, {"logo_plate", &st.Theme.LogoPlate, &c.Theme.LogoPlate},
		{"theme_overridable", &st.Theme.Locked, &c.Theme.Locked}, // stored negatively, as the column
	} {
		if sc.has(f.name) {
			*f.dst = *f.val
		}
	}
	if sc.has("logo") && sc.Logo != nil {
		st.Theme.LogoType, st.Theme.LogoDigest = sc.Logo.ContentType, sc.Logo.Digest
	}
	// The background's two halves replace each other here too (theme-looks design.md Decision 2):
	// configuration sets at most one of them (internal/config).
	if sc.has("background") && sc.Background != nil {
		st.Theme.BackgroundType, st.Theme.BackgroundDigest = sc.Background.ContentType, sc.Background.Digest
		st.Theme.BackgroundPreset = ""
	}
	if sc.has("background_preset") {
		st.Theme.BackgroundPreset = c.Theme.BackgroundPreset
		if c.Theme.BackgroundPreset != "" {
			st.Theme.BackgroundType, st.Theme.BackgroundDigest = "", ""
		}
	}
	for _, f := range slices.Concat(policyBools, []string{"admin_require_second_factor"}) {
		if sc.has(f) {
			*st.Policy.Field(f) = *c.Policy.Field(f)
		}
	}
	for _, f := range policyLists {
		if sc.has(f) {
			*st.Policy.List(f) = *c.Policy.List(f)
		}
	}
	if sc.has("signup_folder_id") {
		st.Policy.SignupFolderID = c.Policy.SignupFolderID
	}
}

// image is sc's configured logo or background, nil when not configured.
func (sc ConfiguredScope) image(which string) *ThemeImage {
	switch {
	case which == "logo" && sc.has("logo"):
		return sc.Logo
	case which == "background" && sc.has("background"):
		return sc.Background
	}
	return nil
}

// themeConfigured refuses a theme patch giving a configured field another value and drops the
// fields it gives the configured value. p is normalised; locked is the patch's fields clients may
// not override (nil when not given), refused naming overridable.
func (sc ConfiguredScope) themeConfigured(p *ThemePatch, locked **string) error {
	c := sc.Settings.Theme
	for _, f := range []struct {
		name string
		v    **string
		val  string
	}{
		{"wordmark", &p.Wordmark, c.Wordmark}, {"heading", &p.Heading, c.Heading},
		{"message", &p.Message, c.Message}, {"accent", &p.Accent, c.Accent},
		{"font", &p.Font, c.Font},
		{"corners", &p.Corners, c.Corners}, {"shadow", &p.Shadow, c.Shadow},
		{"topbar", &p.Topbar, c.Topbar}, {"logo_plate", &p.LogoPlate, c.LogoPlate},
		{"background_preset", &p.BackgroundPreset, c.BackgroundPreset},
	} {
		if *f.v == nil || !sc.has(f.name) {
			continue
		}
		if **f.v != f.val {
			return &ConfiguredError{Field: f.name}
		}
		*f.v = nil
	}
	// A configured background image fixes the preset too: setting one would remove it.
	if p.BackgroundPreset != nil && *p.BackgroundPreset != "" && sc.has("background") {
		return &ConfiguredError{Field: "background"}
	}
	if *locked != nil && sc.has("theme_overridable") {
		if **locked != c.Locked {
			return &ConfiguredError{Field: "overridable"}
		}
		*locked = nil
	}
	return nil
}

// policyConfigured is themeConfigured for a policy patch. null equals a configured sign-up folder
// that was not found: that is how the answers show it.
func (sc ConfiguredScope) policyConfigured(p *PolicyPatch) error {
	c := sc.Settings.Policy
	for _, name := range policyLists {
		f := p.list(name)
		if !f.Set || !sc.has(name) {
			continue
		}
		if !eqStr(storedMethods(f.Value), *c.List(name)) {
			return &ConfiguredError{Field: name}
		}
		f.Set = false
	}
	for _, name := range policyBools {
		f := p.field(name)
		if !f.Set || !sc.has(name) {
			continue
		}
		if !eqBool(f.Value, *c.Field(name)) {
			return &ConfiguredError{Field: name}
		}
		f.Set = false
	}
	if p.SignupFolderID.Set && sc.has("signup_folder_id") {
		v, cf := p.SignupFolderID.Value, c.SignupFolderID
		missing := cf != nil && *cf == uuid.Nil
		if !(v == nil && missing) && !eqUUID(v, cf) {
			return &ConfiguredError{Field: "signup_folder_id"}
		}
		p.SignupFolderID.Set = false
	}
	return nil
}
