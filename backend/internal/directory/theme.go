package directory

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Theme text limits, in characters; also the MariaDB column lengths (login-theming design.md
// Decision 3).
const (
	maxWordmark = 40
	maxHeading  = 80
	maxMessage  = 500
)

// Theme is the login theme, the first group of columns of a Settings row. Every field is ""
// when it inherits: from the default theme for a client's, from the built-in look for the
// default's. The images' bytes are not part of it (ThemeImage).
type Theme struct {
	Wordmark string `gorm:"column:wordmark"`
	Heading  string `gorm:"column:heading"`
	Message  string `gorm:"column:message"` // may hold "\n"
	Accent   string `gorm:"column:accent"`  // "#rrggbb", lower case
	Font     string `gorm:"column:font"`    // one of Fonts
	Corners  string `gorm:"column:corners"` // one of CornersValues
	Shadow   string `gorm:"column:shadow"`  // one of ShadowValues
	// Topbar is the top bar's style, one of TopbarValues, and LogoPlate whether a logo sits on a light
	// plate, one of LogoPlateValues (topbar-style design.md Decision 1).
	Topbar    string `gorm:"column:topbar"`
	LogoPlate string `gorm:"column:logo_plate"`
	// BackgroundPreset is the background drawn by the pages' stylesheet, one of BackgroundPresets;
	// at most one of it and the background image is stored (theme-looks design.md Decision 2).
	BackgroundPreset string `gorm:"column:background_preset"`
	LogoType         string `gorm:"column:logo_type"`
	LogoDigest       string `gorm:"column:logo_digest"`
	BackgroundType   string `gorm:"column:background_type"`
	BackgroundDigest string `gorm:"column:background_digest"`
	// Locked is the default's only: the theme fields clients may NOT override, space-separated in
	// ThemeFields' order; "" lets clients override every field (theming-follow-default design.md
	// Decision 1).
	Locked string `gorm:"column:theme_locked"`
}

// IsZero reports a theme that sets nothing.
func (t Theme) IsZero() bool { return t == Theme{} }

// ThemePatch changes the non-nil fields; "" makes a field inherit again. Overridable, the
// default's only, replaces the fields clients may override when non-nil.
type ThemePatch struct {
	Wordmark, Heading, Message, Accent, Font *string
	Corners, Shadow, BackgroundPreset        *string
	Topbar, LogoPlate                        *string
	Overridable                              *[]string
}

// ThemeFields are the theme's field names, in canonical order: the API's field names and the
// names in the default's lists of fields clients may or may not override.
var ThemeFields = []string{"wordmark", "heading", "message", "accent", "font", "corners", "shadow", "topbar", "logo_plate", "logo", "background"}

// The values of the theme's choices (theme-looks design.md Decisions 3, 4), each list's built-in
// value named by BuiltinLooks. background_preset is not a name of ThemeFields: it is half of the
// background, locked and overridden with it.
var (
	BackgroundPresets = []string{"plain", "aurora", "gradient", "dots", "grid", "spectrum", "deep"}
	CornersValues     = []string{"square", "small", "medium", "large", "round"}
	ShadowValues      = []string{"none", "soft", "strong"}
	// TopbarValues: follow the colour scheme (today's look), dark in both, or the accent.
	TopbarValues    = []string{"follow", "dark", "accent"}
	LogoPlateValues = []string{"none", "light"}
	// BuiltinLooks are the values the built-in look draws, by field.
	BuiltinLooks = map[string]string{"background_preset": "aurora", "corners": "medium", "shadow": "soft", "topbar": "follow", "logo_plate": "none"}
)

// lookValues are the choices' fields with their values.
var lookValues = map[string][]string{"background_preset": BackgroundPresets, "corners": CornersValues, "shadow": ShadowValues,
	"topbar": TopbarValues, "logo_plate": LogoPlateValues}

// LockName is the name of the theme field that locks field: background_preset is locked as the
// background; every other field by its own name.
func LockName(field string) string {
	if field == "background_preset" {
		return "background"
	}
	return field
}

// Fonts are the values of a theme's font (theme-fonts design.md Decision 7): the built-in Roboto
// Condensed, stored so that a client can return to it under a default of Noto Sans, and Noto Sans.
var Fonts = []string{"roboto-condensed", "noto-sans"}

// LockedList is the default's theme fields clients may not override (empty, never nil).
func (t Theme) LockedList() []string {
	f := strings.Fields(t.Locked)
	if f == nil {
		return []string{}
	}
	return f
}

// IsLocked reports whether the default theme t does not let clients override field.
func (t Theme) IsLocked(field string) bool { return slices.Contains(strings.Fields(t.Locked), field) }

// OverridableTheme is the default's theme fields clients may override: the complement of
// t.Locked, in canonical order (never nil).
func (t Theme) OverridableTheme() []string {
	out := []string{}
	for _, f := range ThemeFields {
		if !t.IsLocked(f) {
			out = append(out, f)
		}
	}
	return out
}

// ThemeLocked is the stored, negative form of a list of theme fields clients may override: the
// fields not in it, space-separated in canonical order. A name that is not a theme field is
// refused naming overridable.
func ThemeLocked(overridable []string) (string, error) {
	for _, n := range overridable {
		if !slices.Contains(ThemeFields, n) {
			return "", invalid("overridable", "unknown_field", "unknown field "+n)
		}
	}
	var out []string
	for _, f := range ThemeFields {
		if !slices.Contains(overridable, f) {
			out = append(out, f)
		}
	}
	return strings.Join(out, " "), nil
}

// Image is the content type and digest of the logo or the background, "" when not set. which
// is "logo" or "background"; any other value has none.
func (t Theme) Image(which string) (contentType, digest string) {
	switch which {
	case "logo":
		return t.LogoType, t.LogoDigest
	case "background":
		return t.BackgroundType, t.BackgroundDigest
	}
	return "", ""
}

// normalizeText applies Decision 3's steps to a theme text: line breaks to "\n", white space at
// both ends trimmed, no control character (but "\n" where multiline), no format character, at
// most max characters.
func normalizeText(field, v string, max int, multiline bool) (string, error) {
	if !utf8.ValidString(v) {
		return "", invalid(field, "not_utf8", "not valid UTF-8")
	}
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	v = strings.TrimSpace(v)
	for _, r := range v {
		switch {
		case r == '\n' && multiline:
		case r == '\n' || r == '\t':
			return "", invalid(field, "one_line", "must be one line")
		case unicode.Is(unicode.Cc, r):
			return "", invalid(field, "control_chars", "contains control characters")
		case unicode.Is(unicode.Cf, r):
			return "", invalid(field, "invisible", "contains invisible formatting characters (such as direction overrides)")
		}
	}
	if utf8.RuneCountInString(v) > max {
		return "", invalid(field, "too_long", fmt.Sprintf("must be at most %d characters", max))
	}
	return v, nil
}

// normalizeAccent accepts "" or any "#rrggbb" in either case, stored in lower case. Contrast is
// not checked: the pages derive the text colour on the accent and its text shades from it
// (accent-any-colour design.md Decision 1, web/theme.go).
func normalizeAccent(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", nil
	}
	if _, ok := ParseAccent(v); !ok {
		return "", invalid("accent", "accent", "must be # followed by six hexadecimal digits, like #0b5cad")
	}
	return v, nil
}

// NormalizeThemeText checks and normalises a theme text ("wordmark", "heading" or "message") by
// the admin API's own rules; settings configuration uses it so that the two cannot drift.
func NormalizeThemeText(field, v string) (string, error) {
	switch field {
	case "wordmark":
		return normalizeText(field, v, maxWordmark, false)
	case "heading":
		return normalizeText(field, v, maxHeading, false)
	case "message":
		return normalizeText(field, v, maxMessage, true)
	}
	return "", invalid(field, "not_text", "not a theme text")
}

// NormalizeFont accepts "" or one of Fonts.
func NormalizeFont(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v != "" && !slices.Contains(Fonts, v) {
		return "", invalid("font", "one_of", "must be one of "+strings.Join(Fonts, ", "))
	}
	return v, nil
}

// NormalizeLook accepts "" or one of the values of the choice field ("background_preset",
// "corners", "shadow", "topbar" or "logo_plate").
func NormalizeLook(field, v string) (string, error) {
	v = strings.TrimSpace(v)
	vals, ok := lookValues[field]
	if !ok {
		return "", invalid(field, "not_choice", "not a theme choice")
	}
	if v != "" && !slices.Contains(vals, v) {
		return "", invalid(field, "one_of", "must be one of "+strings.Join(vals, ", "))
	}
	return v, nil
}

// NormalizeAccent is the admin API's accent rule, for settings configuration.
func NormalizeAccent(v string) (string, error) { return normalizeAccent(v) }

// ParseAccent reads "#rrggbb" (lower case only) into its channels.
func ParseAccent(v string) ([3]uint8, bool) {
	var rgb [3]uint8
	if len(v) != 7 || v[0] != '#' {
		return rgb, false
	}
	for i := range 3 {
		s := v[1+2*i : 3+2*i]
		if strings.ToLower(s) != s {
			return rgb, false
		}
		n, err := strconv.ParseUint(s, 16, 8)
		if err != nil {
			return rgb, false
		}
		rgb[i] = uint8(n)
	}
	return rgb, true
}

// normalize validates p, returning the normalised values.
func (p ThemePatch) normalize() (ThemePatch, error) {
	out := ThemePatch{Overridable: p.Overridable}
	for _, f := range []struct {
		field     string
		in        *string
		out       **string
		max       int
		multiline bool
	}{
		{"wordmark", p.Wordmark, &out.Wordmark, maxWordmark, false},
		{"heading", p.Heading, &out.Heading, maxHeading, false},
		{"message", p.Message, &out.Message, maxMessage, true},
	} {
		if f.in == nil {
			continue
		}
		v, err := normalizeText(f.field, *f.in, f.max, f.multiline)
		if err != nil {
			return out, err
		}
		*f.out = &v
	}
	if p.Accent != nil {
		v, err := normalizeAccent(*p.Accent)
		if err != nil {
			return out, err
		}
		out.Accent = &v
	}
	if p.Font != nil {
		v, err := NormalizeFont(*p.Font)
		if err != nil {
			return out, err
		}
		out.Font = &v
	}
	for _, f := range []struct {
		field string
		in    *string
		out   **string
	}{
		{"corners", p.Corners, &out.Corners}, {"shadow", p.Shadow, &out.Shadow}, {"background_preset", p.BackgroundPreset, &out.BackgroundPreset},
		{"topbar", p.Topbar, &out.Topbar}, {"logo_plate", p.LogoPlate, &out.LogoPlate},
	} {
		if f.in == nil {
			continue
		}
		v, err := NormalizeLook(f.field, *f.in)
		if err != nil {
			return out, err
		}
		*f.out = &v
	}
	return out, nil
}
