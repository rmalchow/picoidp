package oidc

import (
	"net/url"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// Identify: step 1 of Authorize, and what the sign-in pages' client band shows.
func TestIdentify(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		for _, c := range []struct {
			name, clientID, redirectURI string
			ok                          bool
		}{
			{"registered pair", "wiki", callback, true},
			{"admin client", AdminClientSlug, adminURL + "/admin/login/callback", true},
			{"unknown client", "payroll", callback, false},
			{"missing redirect_uri", "wiki", "", false},
			{"foreign redirect_uri", "wiki", "https://evil.example/cb", false},
			{"redirect_uri of another client", AdminClientSlug, callback, false},
			{"redirect_uri compared exactly", "wiki", callback + "/", false},
		} {
			q := url.Values{"client_id": {c.clientID}}
			if c.redirectURI != "" {
				q.Set("redirect_uri", c.redirectURI)
			}
			got, ok, err := f.s.Identify(ctx, q)
			if err != nil || ok != c.ok {
				t.Errorf("%s: ok = %v, err = %v; want %v", c.name, ok, err, c.ok)
				continue
			}
			if ok && got.Slug != c.clientID {
				t.Errorf("%s: client %q", c.name, got.Slug)
			}
			if !ok && got.ID != [16]byte{} {
				t.Errorf("%s: a client returned with not ok", c.name)
			}
		}
	})
}
