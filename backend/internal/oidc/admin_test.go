package oidc

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestAdminSession(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil || admin.RedirectURIs[0] != adminURL+"/login/callback" {
			t.Fatalf("built-in client: %+v %v", admin, err)
		}
		_, sess := f.login("")
		code := f.code(admin, sess, "openid")

		// The wrong verifier ends the grant; a fresh code signs in.
		if _, err := f.s.AdminSignIn(ctx, code, "wrong-verifier-wrong-verifier-wrong-verifier"); !errors.Is(err, ErrAdminSignIn) {
			t.Fatalf("wrong verifier: %v", err)
		}
		code = f.code(admin, sess, "openid")
		cookie, err := f.s.AdminSignIn(ctx, code, verifier)
		if err != nil || cookie == "" {
			t.Fatalf("sign-in: %v", err)
		}
		as, meets, err := f.s.AdminSession(ctx, cookie)
		if err != nil || as == nil || !meets || as.User.ID != f.alice.ID || as.SessionID != sess.ID {
			t.Fatalf("session: %+v %v", as, err)
		}
		alt := "A"
		if strings.HasSuffix(cookie, alt) {
			alt = "B"
		}
		if as, _, _ := f.s.AdminSession(ctx, cookie[:len(cookie)-1]+alt); as != nil {
			t.Error("altered cookie accepted")
		}

		// A code seen twice is refused and ends its sign-in, as at the token endpoint.
		if _, err := f.s.AdminSignIn(ctx, code, verifier); !errors.Is(err, ErrAdminSignIn) {
			t.Errorf("code used twice: %v", err)
		}
		if as, _, _ := f.s.AdminSession(ctx, cookie); as != nil {
			t.Error("session survives a replayed code")
		}
		cookie, err = f.s.AdminSignIn(ctx, f.code(admin, sess, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}

		// Ending the idp session's sign-ins ends the admin session.
		if err := f.s.EndSessionGrants(ctx, sess.ID); err != nil {
			t.Fatal(err)
		}
		if as, _, err := f.s.AdminSession(ctx, cookie); as != nil || err != nil {
			t.Errorf("after the idp session's sign-out: %+v %v", as, err)
		}

		// Not at the token endpoint, and not available to directory clients.
		r := httptest.NewRequest("POST", "/oauth2/token", strings.NewReader(""))
		if _, err := f.s.authenticate(ctx, r, url.Values{"client_id": {AdminClientSlug}}); errCode(err) != "invalid_client" {
			t.Errorf("token endpoint: %v", err)
		}
		_, _, err = f.dir.CreateClient(ctx, directory.System, directory.RootID, directory.ClientInput{
			Slug: AdminClientSlug, Name: "Mine", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{callback}})
		var ce *directory.ConflictError
		if !errors.As(err, &ce) || ce.Field != "client_id" {
			t.Errorf("directory client idp-admin: %v", err)
		}

		// Without IDP_ADMIN_URL there is no built-in client.
		plain := New(gdb, f.dir, f.a, f.s.keys, issuer, "", f.s.log)
		if _, err := plain.Client(ctx, AdminClientSlug); !errors.Is(err, directory.ErrNotFound) {
			t.Errorf("one host: %v", err)
		}
	})
}
