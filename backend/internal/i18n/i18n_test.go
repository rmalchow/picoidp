package i18n

import (
	"slices"
	"testing"
	"time"

	"golang.org/x/text/language"
)

func TestMatch(t *testing.T) {
	for header, want := range map[string]string{
		"de-AT":           "de", // the offered tag, never de-u-rg-atzzzz
		"de-CH, en;q=0.5": "de",
		"gsw":             "de",
		"en-GB":           "en",
		"pt, de;q=0.3":    "de",
		"pt, nl":          "",
		"fr-CA":           "fr",
		"es-MX":           "es",
		"es-419":          "es",
		"pt-BR":           "",
		"ja-JP":           "ja",
		"ko-KR":           "ko",
		// Simplified Chinese: zh alone and the regions writing it; never Traditional Chinese, which
		// the matcher reaches only with confidence Low (i18n-languages design.md).
		"zh":                        "zh-Hans",
		"zh-CN":                     "zh-Hans",
		"zh-SG":                     "zh-Hans",
		"zh-Hans-CN":                "zh-Hans",
		"zh-TW":                     "",
		"zh-HK":                     "",
		"zh-MO":                     "",
		"zh-Hant":                   "",
		"zh-TW, de;q=0.5":           "de",
		"zh-HK, en;q=0.1":           "en",
		"zh-TW, zh-CN;q=0.8":        "zh-Hans",
		"":                          "",
		"!!!":                       "",
		"en;q=0.2, de-DE;q=0.9, pt": "de",
	} {
		got, ok := MatchAcceptLanguage(header)
		if got != want || ok != (want != "") {
			t.Errorf("Accept-Language %q: %q %v, want %q", header, got, ok, want)
		}
	}
	for list, want := range map[string]string{
		"gsw en": "de", "en de": "en", "pt de-AT": "de", "x!y en": "en", "pt": "", "": "",
		"zh-TW ja": "ja", "zh-TW": "", "zh-CN": "zh-Hans", "fr-CA": "fr",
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
		{"fr", 0, "Trop de tentatives. Réessayez dans 0 seconde."},
		{"fr", 1, "Trop de tentatives. Réessayez dans 1 seconde."},
		{"fr", 2, "Trop de tentatives. Réessayez dans 2 secondes."},
		{"es", 0, "Demasiados intentos. Vuelva a intentarlo en 0 segundos."},
		{"es", 1, "Demasiados intentos. Vuelva a intentarlo en 1 segundo."},
		{"es", 11, "Demasiados intentos. Vuelva a intentarlo en 11 segundos."},
		{"ja", 1, "試行回数が多すぎます。1 秒後にもう一度お試しください。"},
		{"ja", 30, "試行回数が多すぎます。30 秒後にもう一度お試しください。"},
		{"ko", 1, "시도 횟수가 너무 많습니다. 1초 후에 다시 시도하십시오."},
		{"ko", 100, "시도 횟수가 너무 많습니다. 100초 후에 다시 시도하십시오."},
		{"zh-Hans", 1, "尝试次数过多。请在 1 秒后重试。"},
		{"zh-Hans", 3, "尝试次数过多。请在 3 秒后重试。"},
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
// Arabic, one in Japanese, Korean and Chinese, two in English, German, French and Spanish (French's
// and Spanish's "many" is for millions and is not asked: it falls back to "other").
func TestPluralProbe(t *testing.T) {
	for lang, want := range map[string][]string{
		"ar":      {"few", "many", "one", "other", "two", "zero"},
		"ja":      {"other"},
		"ko":      {"other"},
		"zh-Hans": {"other"},
		"en":      {"one", "other"},
		"de":      {"one", "other"},
		"fr":      {"one", "other"},
		"es":      {"one", "other"},
	} {
		if got := forms(lang); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", lang, got, want)
		}
	}
}

// TestCategory: the plural category Go picks for a count, per offered language; the apps pick the
// same with Intl.PluralRules (French counts 0 as one, Spanish as other).
func TestCategory(t *testing.T) {
	counts := []int{0, 1, 2, 3, 11, 100}
	for lang, want := range map[string][]string{
		"en":      {"other", "one", "other", "other", "other", "other"},
		"de":      {"other", "one", "other", "other", "other", "other"},
		"fr":      {"one", "one", "other", "other", "other", "other"},
		"es":      {"other", "one", "other", "other", "other", "other"},
		"ja":      {"other", "other", "other", "other", "other", "other"},
		"ko":      {"other", "other", "other", "other", "other", "other"},
		"zh-Hans": {"other", "other", "other", "other", "other", "other"},
	} {
		for i, n := range counts {
			if got := Category(lang, n); got != want[i] {
				t.Errorf("%s %d: %s, want %s", lang, n, got, want[i])
			}
		}
	}
	for _, lang := range Offered {
		if _, ok := map[string]bool{"en": true, "de": true, "fr": true, "es": true, "ja": true, "ko": true, "zh-Hans": true}[lang]; !ok {
			t.Errorf("%s: offered, but TestCategory does not check it", lang)
		}
	}
}
