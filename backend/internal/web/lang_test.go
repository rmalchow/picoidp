package web

import (
	"bytes"
	"context"
	"encoding/json"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// germanOnly are the English catalog texts that a German page must not show: every English text
// that differs from its German one, without placeholders, long enough not to be a common word.
func germanOnly(t *testing.T) []string {
	t.Helper()
	read := func(lang string) map[string]any {
		b, err := os.ReadFile("../i18n/catalogs/" + lang + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	en, de := read("en"), read("de")
	var out []string
	for k, v := range en {
		s, ok := v.(string)
		if !ok || s == de[k] || strings.Contains(s, "{") || len(s) < 8 {
			continue
		}
		out = append(out, html.EscapeString(s))
	}
	return out
}

var rawKey = regexp.MustCompile(`>[a-z_]+\.[a-z_]+(\.[a-z0-9_]+)?<|"[a-z_]+\.[a-z_]+"`)

// TestPagesInGerman: every page in German, with lang and dir, without a key or an English
// catalog text.
func TestPagesInGerman(t *testing.T) {
	english := germanOnly(t)
	for name, g := range goldenViews() {
		g.v.Theme = builtinTheme()
		g.v.Lang, g.v.Dir = "de", "ltr"
		var b bytes.Buffer
		if err := pages["de"][g.page].ExecuteTemplate(&b, "layout", g.v); err != nil {
			t.Fatal(err)
		}
		page := b.String()
		if !strings.Contains(page, `<html lang="de" dir="ltr">`) {
			t.Errorf("%s: no lang and dir", name)
		}
		if m := rawKey.FindString(page); m != "" {
			t.Errorf("%s: a key rendered: %s", name, m)
		}
		for _, s := range english {
			if strings.Contains(page, s) {
				t.Errorf("%s: English %q", name, s)
			}
		}
	}
}

// TestLanguageChoice: the pick (parameter, then cookie) before ui_locales before Accept-Language
// before the default; the cookie set by a valid parameter only; the picker's links.
func TestLanguageChoice(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		lang := func(resp *http.Response) string {
			b := body(resp)
			i := strings.Index(b, `<html lang="`)
			if i < 0 {
				return ""
			}
			return b[i+len(`<html lang="`) : i+len(`<html lang="`)+2]
		}
		de := &http.Cookie{Name: langCookie, Value: "de"}
		ret := "/oauth2/authorize?" + url.Values{"client_id": {"wiki"}, "ui_locales": {"pt de-AT"}}.Encode()
		for _, c := range []struct {
			what, target string
			cookies      []*http.Cookie
			hdr          []string
			want         string
		}{
			{"default", "/login", nil, nil, "en"},
			{"Accept-Language", "/login", nil, []string{"Accept-Language", "pt, de-CH;q=0.8"}, "de"},
			{"unmatched Accept-Language", "/login", nil, []string{"Accept-Language", "pt, nl"}, "en"},
			{"ui_locales of the return target", "/login?return=" + url.QueryEscape(ret), nil, []string{"Accept-Language", "en"}, "de"},
			{"cookie before ui_locales", "/login?return=" + url.QueryEscape(strings.Replace(ret, "de-AT", "en", 1)), []*http.Cookie{de}, nil, "de"},
			{"parameter before cookie", "/login?lang=en", []*http.Cookie{de}, nil, "en"},
			{"unknown parameter ignored", "/login?lang=pt", []*http.Cookie{de}, nil, "de"},
			{"unknown cookie ignored", "/login", []*http.Cookie{{Name: langCookie, Value: "xx"}}, nil, "en"},
			{"attributions in English", "/attributions", []*http.Cookie{de}, nil, "en"},
		} {
			if got := lang(f.send(t, "GET", c.target, nil, c.cookies, c.hdr...)); got != c.want {
				t.Errorf("%s: %q, want %q", c.what, got, c.want)
			}
		}

		// A valid lang parameter sets the cookie; an unknown one does not.
		resp := f.send(t, "GET", "/login?lang=de", nil, nil)
		c := cookieOf(resp, langCookie)
		if c == nil || c.Value != "de" || c.Path != "/" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 365*24*60*60 {
			t.Errorf("cookie: %+v", c)
		}
		if cookieOf(f.send(t, "GET", "/login?lang=pt", nil, nil), langCookie) != nil {
			t.Error("cookie set for an unknown language")
		}
		if b := body(f.send(t, "GET", "/attributions", nil, nil)); strings.Contains(b, `class="lang"`) {
			t.Error("a picker on /attributions")
		}

		// The picker: a GET page links to its own address; a refused password to the password page
		// with the return target; a sign-up confirmation never carries its token.
		b := body(f.send(t, "GET", "/login?return=%2Fprofile%2F", nil, nil))
		if !strings.Contains(b, `<summary aria-label="Language: English">`) || !strings.Contains(b, `<span lang="en" aria-current="true">English<svg`) ||
			!strings.Contains(b, `<a lang="de" hreflang="de" href="/login?lang=de&amp;return=%2Fprofile%2F">Deutsch</a>`) {
			t.Errorf("GET picker:\n%s", b)
		}
		resp = f.send(t, "POST", "/login", url.Values{"login": {"alice"}, "password": {"wrong horse battery"}, "return": {"/profile/"}}, nil)
		if b := body(resp); !strings.Contains(b, `href="/login?lang=de&amp;return=%2Fprofile%2F"`) {
			t.Errorf("POST picker:\n%s", b)
		}
		for _, resp := range []*http.Response{
			f.send(t, "POST", "/signup/verify", url.Values{"token": {"secret-token"}}, nil),
			f.send(t, "GET", "/signup/verify?token=secret-token", nil, nil),
		} {
			if p := picker(body(resp)); p == "" || strings.Contains(p, "secret-token") || !strings.Contains(p, `href="/login?lang=de"`) {
				t.Errorf("sign-up picker: %s", p)
			}
		}

		// A sign-in after a pick stores the language, without touching updated_at; one without a
		// pick, or with only a hint, stores nothing.
		f.send(t, "POST", "/login", url.Values{"login": {"bob"}, "password": {testPassword},
			"return": {"/profile/?ui_locales=de"}}, nil, "Accept-Language", "de")
		if u := userNamed(t, f, "bob"); u.Locale != "" {
			t.Errorf("stored without a pick: %q", u.Locale)
		}
		resp = f.send(t, "POST", "/login", url.Values{"login": {"alice"}, "password": {testPassword}}, []*http.Cookie{de})
		if sessionCookie(resp) == "" {
			t.Fatalf("alice not signed in: %d", resp.StatusCode)
		}
		alice := userNamed(t, f, "alice")
		if alice.Locale != "de" || !alice.UpdatedAt.Equal(f.users["alice"].UpdatedAt) {
			t.Errorf("stored: %q, updated %v -> %v", alice.Locale, f.users["alice"].UpdatedAt, alice.UpdatedAt)
		}

		// Signed in, her language decides no page: the browser's does (language-pick).
		if got := lang(f.send(t, "GET", "/login?return=%2Fprofile%2F", nil, []*http.Cookie{{Name: cookieName, Value: sessionCookie(resp)}}, "Accept-Language", "en")); got != "en" {
			t.Errorf("signed-in page: %q", got)
		}
		// A name typed on the sign-in page decides nothing: the browser's language stays.
		resp = f.send(t, "POST", "/login", url.Values{"login": {"alice"}}, nil, "Accept-Language", "en")
		if loc := resp.Header.Get("Location"); loc != "" {
			resp = f.send(t, "GET", loc, nil, []*http.Cookie{cookieOf(resp, signInCookie)}, "Accept-Language", "en")
		}
		if got := lang(resp); got != "en" {
			t.Errorf("name typed: %q", got)
		}
	})
}

// pickOutcome is what a response did to the pick cookie: its value when set, "deleted", or "" when
// untouched.
func pickOutcome(resp *http.Response) string {
	switch c := cookieOf(resp, langCookie); {
	case c == nil:
		return ""
	case c.MaxAge < 0:
		return "deleted"
	default:
		return c.Value
	}
}

// pickCase is one of the owner's cases (language-pick design.md): the browser's Accept-Language, the
// pick cookie it holds ("" for none), the language chosen, and what becomes of the cookie. German
// stands in for French and Spanish, English and German being the offered languages.
type pickCase struct{ what, accept, held, chosen, want string }

var pickCases = []pickCase{
	{"English browser, English chosen", "en-GB,en;q=0.9", "", "en", ""},
	{"English browser, English chosen over an earlier pick", "en-GB,en;q=0.9", "de", "en", "deleted"},
	{"English browser, German chosen", "en-GB,en;q=0.9", "", "de", "de"},
	{"Catalan browser, English (the default) chosen", "ca", "de", "en", "deleted"},
	{"Catalan browser, German chosen", "ca", "", "de", "de"},
	{"German browser, English chosen", "de", "", "en", "en"},
}

// TestPickKeptOnlyOffDefault: a language chosen on a page is kept in the cookie only while it differs
// from the one the server would give the browser (language-pick).
func TestPickKeptOnlyOffDefault(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		for _, c := range pickCases {
			var cookies []*http.Cookie
			if c.held != "" {
				cookies = append(cookies, &http.Cookie{Name: langCookie, Value: c.held})
			}
			resp := f.send(t, "GET", "/login?lang="+c.chosen, nil, cookies, "Accept-Language", c.accept)
			b := body(resp)
			if got := pickOutcome(resp); got != c.want || !strings.Contains(b, `<html lang="`+c.chosen+`"`) {
				t.Errorf("%s: cookie %q, want %q", c.what, got, c.want)
			}
		}
		// A pick over an application's ui_locales is kept even when it is the browser's language, so
		// that the flow's next page keeps it (language-pick design.md Decision 3).
		ret := "/oauth2/authorize?" + url.Values{"client_id": {"wiki"}, "ui_locales": {"de"}}.Encode()
		resp := f.send(t, "GET", "/login?lang=en&return="+url.QueryEscape(ret), nil, nil, "Accept-Language", "en")
		if got := pickOutcome(resp); got != "en" {
			t.Errorf("pick over the hint: cookie %q", got)
		}
		if b := body(f.send(t, "GET", "/login?return="+url.QueryEscape(ret), nil, []*http.Cookie{cookieOf(resp, langCookie)}, "Accept-Language", "en")); !strings.Contains(b, `<html lang="en"`) {
			t.Error("the next page of the flow lost the pick")
		}
		// IDP_DEFAULT_LANGUAGE is the default of a browser no offered language matches.
		mux := http.NewServeMux()
		Mount(Deps{Auth: f.a, Dir: f.dir, Access: access.New(gdb, f.dir), OIDC: oidc.New(gdb, f.dir, f.a, testKeys, testIssuer, "", slog.New(slog.DiscardHandler)), Log: slog.New(slog.DiscardHandler), Profile: testApp, DefaultLanguage: "de"}).Base(mux)
		f = &mfaFixture{site: &site{mux: mux, mail: f.mail}}
		if got := pickOutcome(f.send(t, "GET", "/login?lang=de", nil, []*http.Cookie{{Name: langCookie, Value: "en"}}, "Accept-Language", "ca")); got != "deleted" {
			t.Errorf("default language chosen: %q", got)
		}
		if got := pickOutcome(f.send(t, "GET", "/login?lang=en", nil, nil, "Accept-Language", "ca")); got != "en" {
			t.Errorf("English chosen over the default German: %q", got)
		}
	})
}

func userNamed(t *testing.T, f *mfaFixture, name string) directory.User {
	t.Helper()
	u, err := f.dir.User(context.Background(), f.users[name].ID)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// picker is the language picker's markup in page, "" for none.
func picker(page string) string {
	i := strings.Index(page, `<details class="lang"`)
	if i < 0 {
		return ""
	}
	j := strings.Index(page[i:], "</details>")
	return page[i : i+j]
}

// TestRPLogoutLanguage: the RP sign-out confirmation is in the hinted language and keeps the hint,
// reduced to the matched language, for its post.
func TestRPLogoutLanguage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		cookie := f.loginFor(t, "alice", authorizeURL(), "")
		q := url.Values{"client_id": {"wiki"}, "ui_locales": {"pt de-AT"}}
		b := body(f.do(t, "GET", "/oauth2/logout?"+q.Encode(), cookie, nil, "Accept-Language", "en"))
		if !strings.Contains(b, `<html lang="de"`) || !strings.Contains(b, `<input type="hidden" name="ui_locales" value="de">`) {
			t.Errorf("confirmation:\n%s", b)
		}

		// A step-up with a pick stores nothing: only a completed sign-in does.
		secret, _ := f.enrolTOTP(t, cookie)
		setSecondFactors(t, f.dir, "totp")
		u := location(t, f.do(t, "GET", authorizeURL("acr_values", "mfa"), cookie, nil))
		if u.Path != "/login/mfa" {
			t.Fatalf("authorize with acr_values=mfa: %s", u)
		}
		resp := f.send(t, "POST", "/login/mfa", url.Values{"method": {"totp"}, "code": {totpCode(t, secret, 1)}, "return": {u.Query().Get("return")}},
			[]*http.Cookie{{Name: cookieName, Value: cookie}, {Name: langCookie, Value: "de"}})
		if resp.StatusCode != 303 {
			t.Fatalf("step-up: %d", resp.StatusCode)
		}
		if u := userNamed(t, f.mfaFixture, "alice"); u.Locale != "" {
			t.Errorf("stored at a step-up: %q", u.Locale)
		}
	})
}
