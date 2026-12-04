package directory

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestUserActive(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, tt := range []struct {
		u    User
		want bool
	}{
		{User{Enabled: true, ApprovedAt: &past}, true},
		{User{Enabled: true, ApprovedAt: &past, ExpiresAt: &future}, true},
		{User{Enabled: true, ApprovedAt: &past, ExpiresAt: &past}, false},
		{User{Enabled: false, ApprovedAt: &past}, false},
		{User{Enabled: true}, false}, // awaiting approval
		{User{Enabled: false}, false},
	} {
		if got := tt.u.Active(now); got != tt.want {
			t.Errorf("%+v: Active = %v", tt.u, got)
		}
	}
}

func TestValidate(t *testing.T) {
	username := func(v string) error { return ValidateUsername(v) }
	email := func(v string) error { return ValidateEmail(v) }
	folder := func(v string) error { return validateName("name", v, true) }
	group := func(v string) error { return validateName("name", v, false) }
	display := func(v string) error { return validateText("display_name", v, 1) }
	note := func(v string) error { return validateLong("note", v) }
	for _, tt := range []struct {
		name    string
		check   func(string) error
		ok, nok string
		field   string
	}{
		{"username length", username, strings.Repeat("a", 64), strings.Repeat("a", 65), "username"},
		{"username @", username, "bob", "bob@example.org", "username"},
		{"username space", username, "jürgen", "bob smith", "username"},
		{"username Cf", username, "admin", "admin​", "username"},
		{"username NFKC", username, "admin", "ａｄｍｉｎ", "username"},
		{"username key length", username, strings.Repeat("s", 64), strings.Repeat("ß", 64), "username"},
		{"email bare", email, "alice@example.org", "Alice <alice@example.org>", "email"},
		{"email required", email, "a@b.c", "", "email"},
		{"email NFKC", email, "alice@example.org", "alice@ｅxample.org", "email"},
		{"folder slash", folder, "staff", "staff/engineering", "name"},
		{"folder blank edge", folder, "my staff", " staff", "name"},
		{"group slash ok", group, "wiki/editors", "", "name"},
		{"group control", group, "editors", "edi\ttors", "name"},
		{"display bidi", display, "Alice", "Alice‮", "display_name"},
		{"note new line", note, "line one\nline two", "zero​width", "note"},
		{"note length", note, strings.Repeat("x", 1024), strings.Repeat("x", 1025), "note"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.check(tt.ok); err != nil {
				t.Errorf("%q refused: %v", tt.ok, err)
			}
			var ie *InvalidError
			if err := tt.check(tt.nok); !errors.As(err, &ie) || ie.Field != tt.field {
				t.Errorf("%q: got %v, want an InvalidError on %s", tt.nok, err, tt.field)
			}
		})
	}
}
