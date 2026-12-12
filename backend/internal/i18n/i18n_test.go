package i18n

import (
	"slices"
	"testing"
	"time"

	"golang.org/x/text/language"
)

func TestMatch(t *testing.T) {
	for header, want := range map[string]string{
		"de-AT":                     "de", // the offered tag, never de-u-rg-atzzzz
		"de-CH, en;q=0.5":           "de",
		"gsw":                       "de",
		"en-GB":                     "en",
		"fr, de;q=0.3":              "de",
		"fr, nl":                    "",
		"zh-TW":                     "",
		"":                          "",
		"!!!":                       "",
		"en;q=0.2, de-DE;q=0.9, fr": "de",
	} {
		got, ok := MatchAcceptLanguage(header)
		if got != want || ok != (want != "") {
			t.Errorf("Accept-Language %q: %q %v, want %q", header, got, ok, want)
		}
	}
	for list, want := range map[string]string{
		"gsw en": "de", "en de": "en", "fr de-AT": "de", "x!y en": "en", "fr": "", "": "",
	} {
		got, ok := MatchEach(list)
		if got != want || ok != (want != "") {
			t.Errorf("ui_locales %q: %q %v, want %q", list, got, ok, want)
		}
	}
	if got, _ := Match(language.MustParse("de-AT")); got != "de" {
		t.Errorf("de-AT: %q", got)
	}
}

func TestTexts(t *testing.T) {
	for _, c := range []struct {
		lang string
		n    int
		want string
	}{
		{"en", 0, "Too many attempts. Try again in 0 seconds."},
		{"en", 1, "Too many attempts. Try again in 1 second."},
		{"en", 2, "Too many attempts. Try again in 2 seconds."},
		{"en", 30, "Too many attempts. Try again in 30 seconds."},
		{"de", 0, "Zu viele Versuche. Versuchen Sie es in 0 Sekunden erneut."},
		{"de", 1, "Zu viele Versuche. Versuchen Sie es in 1 Sekunde erneut."},
		{"de", 2, "Zu viele Versuche. Versuchen Sie es in 2 Sekunden erneut."},
		{"de", 30, "Zu viele Versuche. Versuchen Sie es in 30 Sekunden erneut."},
	} {
		if got := N(c.lang, MsgThrottled, c.n); got != c.want {
			t.Errorf("%s %d: %q", c.lang, c.n, got)
		}
	}
	if got := T("de", BandSigningIn, "app", "Jellyfin"); got != "Anmeldung bei Jellyfin" {
		t.Errorf("T: %q", got)
	}
	if got := M(MsgErrorRef, "id", "r-1").In("en"); got != "Something went wrong. Please try again later. Reference: r-1" {
		t.Errorf("M: %q", got)
	}
	// Values are plain text, never placeholders filled again.
	if got := T("en", MsgNoAccess, "app", "{app}<b>"); got != "No access to {app}<b>" {
		t.Errorf("value: %q", got)
	}
}

// TestFallback: a key missing in a language falls back to English, then to the key; a plural
// category missing in a language falls back to that language's other, never to English.
func TestFallback(t *testing.T) {
	saved := catalogs["de"]
	defer func() { catalogs["de"] = saved }()
	de := map[string]entry{}
	for k, v := range saved {
		de[k] = v
	}
	delete(de, string(MsgError))
	de[string(MsgThrottled)] = entry{forms: map[string]string{"other": "{n} Sekunden"}}
	catalogs["de"] = de
	if got := T("de", MsgError); got != "Something went wrong. Please try again later." {
		t.Errorf("missing key: %q", got)
	}
	if got := N("de", MsgThrottled, 1); got != "1 Sekunden" {
		t.Errorf("missing category: %q", got)
	}
	if got := T("de", "no.such_key"); got != "no.such_key" {
		t.Errorf("unknown key: %q", got)
	}
}

func TestDate(t *testing.T) {
	at := time.Date(2027, 3, 5, 9, 30, 0, 0, time.FixedZone("CET", 3600))
	if got := Date("en", at); got != "5 March 2027, 08:30 UTC" {
		t.Errorf("en: %q", got)
	}
	if got := Date("de", at); got != "5. März 2027, 08:30 UTC" {
		t.Errorf("de: %q", got)
	}
}

// TestPluralProbe: the catalog check's probe finds every category a language uses: six in
// Arabic, one in Japanese, two in English and German.
func TestPluralProbe(t *testing.T) {
	for lang, want := range map[string][]string{
		"ar": {"few", "many", "one", "other", "two", "zero"},
		"ja": {"other"},
		"en": {"one", "other"},
		"de": {"one", "other"},
	} {
		if got := forms(lang); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", lang, got, want)
		}
	}
}
