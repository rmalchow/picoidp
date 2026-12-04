package directory

import (
	"fmt"
	"math"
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

// MinAccentContrast is the least contrast white text must have on an accent: WCAG 2's AA
// threshold for normal text.
const MinAccentContrast = 4.5

// Theme is the login theme, the first group of columns of a Settings row. Every field is ""
// when it inherits: from the default theme for a client's, from the built-in look for the
// default's. The images' bytes are not part of it (ThemeImage).
type Theme struct {
	Wordmark         string `gorm:"column:wordmark"`
	Heading          string `gorm:"column:heading"`
	Message          string `gorm:"column:message"` // may hold "\n"
	Accent           string `gorm:"column:accent"`  // "#rrggbb", lower case
	LogoType         string `gorm:"column:logo_type"`
	LogoDigest       string `gorm:"column:logo_digest"`
	BackgroundType   string `gorm:"column:background_type"`
	BackgroundDigest string `gorm:"column:background_digest"`
}

// IsZero reports a theme that sets nothing.
func (t Theme) IsZero() bool { return t == Theme{} }

// ThemePatch changes the non-nil fields; "" makes a field inherit again.
type ThemePatch struct{ Wordmark, Heading, Message, Accent *string }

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
		return "", invalid(field, "not valid UTF-8")
	}
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	v = strings.TrimSpace(v)
	for _, r := range v {
		switch {
		case r == '\n' && multiline:
		case r == '\n' || r == '\t':
			return "", invalid(field, "must be one line")
		case unicode.Is(unicode.Cc, r):
			return "", invalid(field, "contains control characters")
		case unicode.Is(unicode.Cf, r):
			return "", invalid(field, "contains invisible formatting characters (such as direction overrides)")
		}
	}
	if utf8.RuneCountInString(v) > max {
		return "", invalid(field, fmt.Sprintf("must be at most %d characters", max))
	}
	return v, nil
}

// normalizeAccent accepts "" or "#rrggbb" in either case, stored in lower case, on which white
// text has a contrast of at least MinAccentContrast.
func normalizeAccent(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "", nil
	}
	rgb, ok := ParseAccent(v)
	if !ok {
		return "", invalid("accent", "must be # followed by six hexadecimal digits, like #0b5cad")
	}
	if c := ContrastWithWhite(rgb); c < MinAccentContrast {
		return "", invalid("accent", fmt.Sprintf("white text on %s has a contrast of %s:1; at least 4.5:1 is needed", v, cutRatio(c)))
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
	return "", invalid(field, "not a theme text")
}

// NormalizeAccent is the admin API's accent rule, for settings configuration.
func NormalizeAccent(v string) (string, error) { return normalizeAccent(v) }

// cutRatio prints a contrast ratio with two decimals, cut and never rounded up: 4.478 shows as
// 4.47, not 4.48, so a refused accent never shows 4.50.
func cutRatio(c float64) string { return fmt.Sprintf("%.2f", math.Floor(c*100+1e-9)/100) }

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

// Luminance is the relative luminance of an sRGB colour as WCAG 2 defines it: 0 black, 1 white.
func Luminance(rgb [3]uint8) float64 {
	var lin [3]float64
	for i, c := range rgb {
		s := float64(c) / 255
		if s <= 0.04045 {
			lin[i] = s / 12.92
		} else {
			lin[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// Contrast is the WCAG 2 contrast ratio of two relative luminances, 1 to 21.
func Contrast(l1, l2 float64) float64 {
	return (math.Max(l1, l2) + 0.05) / (math.Min(l1, l2) + 0.05)
}

// ContrastWithWhite is the contrast ratio of white text on rgb.
func ContrastWithWhite(rgb [3]uint8) float64 { return Contrast(1, Luminance(rgb)) }

// normalize validates p, returning the normalised values.
func (p ThemePatch) normalize() (ThemePatch, error) {
	var out ThemePatch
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
	return out, nil
}
