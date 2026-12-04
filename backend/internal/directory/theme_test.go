package directory

import (
	"strings"
	"testing"
)

func TestAccentContrast(t *testing.T) {
	for _, c := range []struct {
		accent, ratio string
		ok            bool
	}{
		{"#0b5cad", "6.66", true},
		{"#c2410c", "5.17", true},
		{"#767676", "4.54", true},
		{"#777777", "4.47", false},
		{"#f59e0b", "2.14", false},
	} {
		rgb, _ := ParseAccent(c.accent)
		if got := ContrastWithWhite(rgb); cutRatio(got) != c.ratio {
			t.Errorf("%s: contrast %.4f, want %s", c.accent, got, c.ratio)
		}
		v, err := normalizeAccent(c.accent)
		if c.ok && (err != nil || v != c.accent) {
			t.Errorf("%s refused: %v", c.accent, err)
		}
		if !c.ok {
			wantInvalid(t, err, "accent")
			if err == nil || !strings.Contains(err.Error(), c.ratio+":1") || !strings.Contains(err.Error(), "4.5:1") {
				t.Errorf("%s: message %v", c.accent, err)
			}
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
	if got := ok(ThemePatch{Message: s("Use your\r\ncompany\raccount.")}); *got.Message != "Use your\ncompany\naccount." {
		t.Errorf("message %q", *got.Message)
	}
	if got := ok(ThemePatch{Heading: s(" \t\n ")}); *got.Heading != "" {
		t.Errorf("white space %q", *got.Heading)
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
		{ThemePatch{Heading: s("Sign in\nto CRM")}, "heading"},
		{ThemePatch{Heading: s("Sign in to ‮MRC")}, "heading"},
		{ThemePatch{Wordmark: s("AC⁦ME")}, "wordmark"},
		{ThemePatch{Message: s("a\tb")}, "message"},
		{ThemePatch{Message: s(strings.Repeat("x", 501))}, "message"},
	} {
		_, err := c.p.normalize()
		wantInvalid(t, err, c.field)
	}
}
