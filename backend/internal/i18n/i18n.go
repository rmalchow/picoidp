// Package i18n is the language of the server-rendered pages and the mails (i18n-sign-in design.md):
// the offered languages, the embedded catalogs (catalogs/*.json: flat keys, {name} placeholders,
// counted entries with one text per CLDR plural category), matching a request's languages to an
// offered one, and dates as mails write them. The catalogs and languages.go are generated from
// i18n/ at the repository root (frontend/scripts/i18n.mjs, i18n-source design.md): edit there.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// Key names a catalog entry. Every key Go code uses is a constant in keys.go (the catalog check
// reads that file); templates name theirs as literals.
type Key string

var offeredTags = func() []language.Tag {
	t := make([]language.Tag, len(Offered))
	for i, s := range Offered {
		t[i] = language.MustParse(s)
	}
	return t
}()

var matcher = language.NewMatcher(offeredTags)

// IsOffered reports whether s is exactly an offered language.
func IsOffered(s string) bool {
	for _, o := range Offered {
		if s == o {
			return true
		}
	}
	return false
}

// Dir is the writing direction of an offered language: "ltr" for every language offered so far.
func Dir(string) string { return "ltr" }

// Match is the offered language tags match best, the matcher's ranking deciding, and false when
// none matches well enough: confidence No, or Low, which the matcher gives only across scripts
// (zh-TW, zh-HK and zh-Hant reach zh-Hans with Low; a reader of Traditional Chinese gets the next
// preference or the default instead, i18n-languages design.md). The language is Offered[index],
// never the matcher's tag, which carries extensions ("de-u-rg-atzzzz" for de-AT).
func Match(tags ...language.Tag) (string, bool) {
	if len(tags) == 0 {
		return "", false
	}
	_, i, c := matcher.Match(tags...)
	if c <= language.Low {
		return "", false
	}
	return Offered[i], true
}

// MatchAcceptLanguage matches an Accept-Language header, in its q order; a malformed header
// matches nothing.
func MatchAcceptLanguage(header string) (string, bool) {
	if strings.TrimSpace(header) == "" {
		return "", false
	}
	tags, _, err := language.ParseAcceptLanguage(header)
	if err != nil {
		return "", false
	}
	return Match(tags...)
}

// MatchEach matches a space-separated list such as ui_locales tag by tag, in the order given:
// the first tag that matches an offered language decides, malformed tags are skipped.
func MatchEach(list string) (string, bool) {
	for _, f := range strings.Fields(list) {
		t, err := language.Parse(f)
		if err != nil {
			continue
		}
		if l, ok := Match(t); ok {
			return l, true
		}
	}
	return "", false
}

//go:embed catalogs/*.json
var catalogFS embed.FS

// entry is a catalog value: a text, or for a counted entry one text per plural category.
type entry struct {
	text  string
	forms map[string]string
}

func (e *entry) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &e.text); err == nil {
		return nil
	}
	return json.Unmarshal(b, &e.forms)
}

// catalogs are the parsed catalogs by language; a catalog that does not parse stops the binary.
var catalogs = func() map[string]map[string]entry {
	m := map[string]map[string]entry{}
	for _, l := range Offered {
		b, err := catalogFS.ReadFile("catalogs/" + l + ".json")
		if err != nil {
			panic(err)
		}
		c := map[string]entry{}
		if err := json.Unmarshal(b, &c); err != nil {
			panic("i18n: catalogs/" + l + ".json: " + err.Error())
		}
		delete(c, "//") // the generator's note
		m[l] = c
	}
	return m
}()

// formNames are CLDR's plural category names by plural.Form.
var formNames = map[plural.Form]string{plural.Other: "other", plural.Zero: "zero", plural.One: "one",
	plural.Two: "two", plural.Few: "few", plural.Many: "many"}

// Category is the CLDR plural category of the integer n in language lang.
func Category(lang string, n int) string {
	return formNames[plural.Cardinal.MatchPlural(language.MustParse(lang), abs(n), 0, 0, 0, 0)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// lookup is k's entry in lang, else in English; ok false when neither has it.
func lookup(lang string, k Key) (entry, bool) {
	if e, ok := catalogs[lang][string(k)]; ok {
		return e, true
	}
	e, ok := catalogs["en"][string(k)]
	return e, ok
}

// T is k's text in lang with the placeholders of pairs (name, value, …) filled in; the key
// itself when no catalog has it. A counted entry gives its "other" text.
func T(lang string, k Key, pairs ...string) string {
	e, ok := lookup(lang, k)
	if !ok {
		return string(k)
	}
	s := e.text
	if e.forms != nil {
		s = e.forms["other"]
	}
	return fill(s, pairs)
}

// N is the counted entry k in lang for n, with {n} and the placeholders of pairs filled in. A
// missing category falls back to the language's "other", never to English.
func N(lang string, k Key, n int, pairs ...string) string {
	e, ok := lookup(lang, k)
	if !ok {
		return string(k)
	}
	s := e.text
	if e.forms != nil {
		var found bool
		if s, found = e.forms[Category(lang, n)]; !found {
			s = e.forms["other"]
		}
	}
	return fill(s, append([]string{"n", strconv.Itoa(n)}, pairs...))
}

// fill replaces each {name} of pairs in s; values are taken as plain text.
func fill(s string, pairs []string) string {
	if len(pairs) == 0 || !strings.Contains(s, "{") {
		return s
	}
	r := make([]string, 0, len(pairs))
	for i := 0; i+1 < len(pairs); i += 2 {
		r = append(r, "{"+pairs[i]+"}", pairs[i+1])
	}
	return strings.NewReplacer(r...).Replace(s)
}

// months are the month names' keys, January first: literal, so that the catalog check sees them.
var months = [12]Key{DateMonth1, DateMonth2, DateMonth3, DateMonth4, DateMonth5, DateMonth6, DateMonth7,
	DateMonth8, DateMonth9, DateMonth10, DateMonth11, DateMonth12}

// Date writes the instant t as a mail states it, in UTC: "12 December 2026, 08:30 UTC".
func Date(lang string, t time.Time) string {
	t = t.UTC()
	return T(lang, DateLong, "day", strconv.Itoa(t.Day()), "month", T(lang, months[t.Month()-1]),
		"year", strconv.Itoa(t.Year()), "time", t.Format("15:04"))
}

// Message is what a page shows as its error or notice: a Key, or a *Msg with values.
type Message interface{ In(lang string) string }

// In is k's text in lang.
func (k Key) In(lang string) string { return T(lang, k) }

// Msg is a catalog entry with its values, translated where it is shown (a page's error or
// notice). Counted entries carry N.
type Msg struct {
	Key     Key
	N       int
	Counted bool
	Args    []string
}

// M is the message k with the placeholders of pairs.
func M(k Key, pairs ...string) *Msg { return &Msg{Key: k, Args: pairs} }

// MN is the counted message k for n.
func MN(k Key, n int, pairs ...string) *Msg { return &Msg{Key: k, N: n, Counted: true, Args: pairs} }

// In is m's text in lang; "" for nil.
func (m *Msg) In(lang string) string {
	switch {
	case m == nil:
		return ""
	case m.Counted:
		return N(lang, m.Key, m.N, m.Args...)
	}
	return T(lang, m.Key, m.Args...)
}

// Funcs are the templates' functions for lang: t (a key, then name/value pairs), tn (a key, a
// count, then pairs), msg (a *Msg) and text (a Text). Every result is a string, so html/template
// escapes it where it lands.
func Funcs(lang string) template.FuncMap {
	return template.FuncMap{
		"t": func(k any, pairs ...any) string {
			return T(lang, keyOf(k), strs(pairs)...)
		},
		"tn": func(k any, n int, pairs ...any) string {
			return N(lang, keyOf(k), n, strs(pairs)...)
		},
		"msg": func(m Message) string {
			if m == nil {
				return ""
			}
			return m.In(lang)
		},
		"text": func(x Text) string { return x.In(lang) },
	}
}

func keyOf(k any) Key {
	switch v := k.(type) {
	case Key:
		return v
	case string:
		return Key(v)
	}
	return Key(fmt.Sprint(k))
}

func strs(v []any) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i] = fmt.Sprint(x)
	}
	return out
}

// Text is a name a page shows that is either a catalog entry (a built-in name such as "My
// profile") or a plain value (a client's display name).
type Text struct {
	Key   Key
	Plain string
}

// Plain is the value s, shown as it is.
func Plain(s string) Text { return Text{Plain: s} }

// Of is the catalog entry k.
func Of(k Key) Text { return Text{Key: k} }

// In is x in lang.
func (x Text) In(lang string) string {
	if x.Key != "" {
		return T(lang, x.Key)
	}
	return x.Plain
}

// IsZero reports a Text that names nothing.
func (x Text) IsZero() bool { return x.Key == "" && x.Plain == "" }
