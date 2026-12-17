package directory

import (
	"strings"
	"testing"
)

func TestAccentAnyColour(t *testing.T) {
	// Every #rrggbb is accepted, light ones included: the pages derive readable text from it.
	for _, a := range []string{"#0b5cad", "#f59e0b", "#ffff00", "#ffffff"} {
		if v, err := normalizeAccent(a); err != nil || v != a {
			t.Errorf("%s: %q, %v", a, v, err)
		}
	}
}

func TestThemePatch(t *testing.T) {
	s := func(v string) *string { return &v }
	ok := func(p ThemePatch) ThemePatch {
		t.Helper()
		out, err := p.normalize()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := ok(ThemePatch{Accent: s("#C2410C")}); *got.Accent != "#c2410c" {
		t.Errorf("accent %q", *got.Accent)
	}
	if got := ok(ThemePatch{Accent: s("")}); *got.Accent != "" {
		t.Errorf("empty accent %q", *got.Accent)
	}
	if got := ok(ThemePatch{Wordmark: s(strings.Repeat("é", 40))}); *got.Wordmark != strings.Repeat("é", 40) {
		t.Error("40 characters")
	}
	if got := ok(ThemePatch{Wordmark: s(" \t\n ")}); *got.Wordmark != "" {
		t.Errorf("white space %q", *got.Wordmark)
	}
	if got := ok(ThemePatch{Wordmark: s("<b>ACME</b>")}); *got.Wordmark != "<b>ACME</b>" {
		t.Errorf("markup %q", *got.Wordmark)
	}
	for _, c := range []struct {
		p     ThemePatch
		field string
	}{
		{ThemePatch{Accent: s("#c40")}, "accent"},
		{ThemePatch{Accent: s("orange")}, "accent"},
		{ThemePatch{Accent: s("rgb(1,2,3)")}, "accent"},
		{ThemePatch{Wordmark: s(strings.Repeat("é", 41))}, "wordmark"},
		{ThemePatch{Wordmark: s("Sign in\nto CRM")}, "wordmark"},
		{ThemePatch{Wordmark: s("Sign in to ‮MRC")}, "wordmark"},
		{ThemePatch{Wordmark: s("AC⁦ME")}, "wordmark"},
	} {
		_, err := c.p.normalize()
		wantInvalid(t, err, c.field)
	}
}
