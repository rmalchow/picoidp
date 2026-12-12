package auth

import (
	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// TestUserLanguage: a completed sign-in stores the language the browser picked, without touching
// the update time; one without a pick stores nothing (authentication › Language of a user).
func TestUserLanguage(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		locale := func() string {
			u, err := f.dir.User(ctx, f.alice.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !u.UpdatedAt.Equal(f.alice.UpdatedAt) {
				t.Errorf("updated_at moved: %v -> %v", f.alice.UpdatedAt, u.UpdatedAt)
			}
			return u.Locale
		}
		hinted := requester
		hinted.Lang = "de" // the page's language alone is no pick
		if _, err := f.s.Login(ctx, "", "alice", "correct horse battery", "", hinted, ""); err != nil {
			t.Fatal(err)
		}
		if got := locale(); got != "" {
			t.Errorf("stored without a pick: %q", got)
		}
		picked := requester
		picked.Picked, picked.Lang = "de", "de"
		if _, err := f.s.Login(ctx, "", "alice", "correct horse battery", "", picked, ""); err != nil {
			t.Fatal(err)
		}
		if got := locale(); got != "de" {
			t.Errorf("after a pick: %q", got)
		}
	})
}

// TestMailLanguage: a mail goes out in the recipient's language, else in the language of the page
// that caused it, else in the default language (authentication › Mail language).
func TestMailLanguage(t *testing.T) {
	each(t, func(t *testing.T, f *fixture) {
		last := func() mail.Message { return f.mail.sent[len(f.mail.sent)-1] }
		u := f.alice
		f.s.SettingsChanged(u, "")
		if got := last().Lang; got != "en" {
			t.Errorf("no language anywhere: %q", got)
		}
		f.s.cfg.DefaultLanguage = "de"
		f.s.SettingsChanged(u, "")
		if got := last().Lang; got != "de" {
			t.Errorf("default: %q", got)
		}
		f.s.SettingsChanged(u, "en")
		if got := last().Lang; got != "en" {
			t.Errorf("page: %q", got)
		}
		u.Locale = "de"
		f.s.SettingsChanged(u, "en")
		if got := last().Lang; got != "de" {
			t.Errorf("own: %q", got)
		}
	})
}
