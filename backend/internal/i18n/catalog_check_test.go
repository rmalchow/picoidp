package i18n

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"text/template"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// The catalog check (i18n-sign-in design.md Decision 13): what a translator could break, found
// before a release. backend/scripts/check.sh runs this package's tests.

var (
	templateKey = regexp.MustCompile(`(?:\{\{-?|\()\s*tn?\s+"([^"]+)"`)
	constKey    = regexp.MustCompile(`(?m)^\s*\w+\s+Key\s*=\s*"([^"]+)"|^\s*\w+\s*=\s*"([^"]+)"`)
	placeholder = regexp.MustCompile(`\{[a-z_]+\}`)
)

// usedKeys are the keys the templates name as t's or tn's first literal argument, and the values
// of the Key constants in keys.go, each with where it was found.
func usedKeys(t *testing.T) map[string]string {
	t.Helper()
	used := map[string]string{}
	files, err := filepath.Glob("../web/templates/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("no templates: %v", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range templateKey.FindAllStringSubmatch(string(b), -1) {
			used[m[1]] = filepath.Base(f)
		}
	}
	b, err := os.ReadFile("keys.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range constKey.FindAllStringSubmatch(string(b), -1) {
		used[m[1]+m[2]] = "keys.go"
	}
	return used
}

// forms are the plural categories lang uses, found by asking for 0 to 1000, and "other", the
// fallback every counted entry carries (Polish uses it for fractions only). The generator
// (frontend/scripts/i18n.mjs) asks the same.
func forms(lang string) []string {
	tag := language.MustParse(lang)
	set := map[string]bool{"other": true}
	for n := 0; n <= 1000; n++ {
		set[formNames[plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0)]] = true
	}
	return slices.Sorted(maps.Keys(set))
}

func placeholders(s string) []string {
	p := placeholder.FindAllString(s, -1)
	slices.Sort(p)
	return slices.Compact(p)
}

func TestCatalogs(t *testing.T) {
	en := catalogs["en"]
	used := usedKeys(t)
	// 2. Every English key is used; 3. every used key exists.
	for k := range en {
		if _, ok := used[k]; !ok {
			t.Errorf("en.json: %s is used nowhere", k)
		}
	}
	for k, where := range used {
		if _, ok := en[k]; !ok {
			t.Errorf("%s: %s is not in en.json", where, k)
		}
	}
	for _, lang := range Offered {
		c, ok := catalogs[lang]
		if !ok {
			t.Errorf("%s: no catalog", lang)
			continue
		}
		want := forms(lang)
		// 1. The same keys as English.
		for k := range en {
			if _, ok := c[k]; !ok {
				t.Errorf("%s.json lacks %s", lang, k)
			}
		}
		for k, e := range c {
			ref, ok := en[k]
			if !ok {
				t.Errorf("%s.json: %s is not in en.json", lang, k)
				continue
			}
			texts := []string{e.text}
			refText := ref.text
			if e.forms != nil || ref.forms != nil {
				if e.forms == nil || ref.forms == nil {
					t.Errorf("%s.json: %s is plural in one catalog only", lang, k)
					continue
				}
				// 6. Exactly the categories the language uses.
				if got := slices.Sorted(maps.Keys(e.forms)); !slices.Equal(got, want) {
					t.Errorf("%s.json: %s has forms %v, the language uses %v", lang, k, got, want)
				}
				texts = slices.Collect(maps.Values(e.forms))
				refText = ref.forms["other"]
			}
			for _, s := range texts {
				// 4. The English entry's placeholders.
				if got, w := placeholders(s), placeholders(refText); !slices.Equal(got, w) {
					t.Errorf("%s.json: %s has placeholders %v, English has %v", lang, k, got, w)
				}
				// 5. No markup.
				if strings.ContainsAny(s, "<&") {
					t.Errorf("%s.json: %s holds markup: %q", lang, k, s)
				}
			}
		}
	}
}

// 7. Every mail template in every language, each defining subject and body.
func TestMailTemplates(t *testing.T) {
	names := map[string][]string{}
	for _, lang := range Offered {
		files, err := filepath.Glob("../mail/templates/" + lang + "/*.txt")
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no mail templates: %v", lang, err)
		}
		for _, f := range files {
			names[lang] = append(names[lang], filepath.Base(f))
			tt, err := template.New("").Funcs(template.FuncMap{"date": func(any) string { return "" }}).ParseFiles(f)
			if err != nil {
				t.Errorf("%s: %v", f, err)
				continue
			}
			for _, d := range []string{"subject", "body"} {
				if tt.Lookup(d) == nil {
					t.Errorf("%s lacks %q", f, d)
				}
			}
		}
		slices.Sort(names[lang])
	}
	for _, lang := range Offered[1:] {
		if !slices.Equal(names[lang], names["en"]) {
			t.Errorf("mail templates: %s has %v, en has %v", lang, names[lang], names["en"])
		}
	}
}
