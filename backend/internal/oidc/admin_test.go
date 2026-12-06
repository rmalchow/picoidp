package oidc

import (
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestAdminSession(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil || admin.RedirectURIs[0] != adminURL+"/admin/login/callback" {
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

		// Without IDP_ADMIN_URL the built-in client calls back on the issuer.
		plain := New(gdb, f.dir, f.a, f.s.keys, issuer, "", f.s.log)
		if c, err := plain.Client(ctx, AdminClientSlug); err != nil || c.RedirectURIs[0] != issuer+"/admin/login/callback" {
			t.Errorf("one host: %v %v", c.RedirectURIs, err)
		}
	})
}

// TestAdminEntry: an admin session is made only from a proof within auth.ProofWindow, ends after
// AdminIdle without a use and AdminMax after it was made, and its sign-out clears the proof
// (rework-sign-in §5).
func TestAdminEntry(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		_, sess := f.login("")
		code := f.code(admin, sess, "openid") // the password sign-in of a user without a second factor is the proof

		// The proof gone between the authorization and the exchange: refused, the grant gone.
		if err := f.a.ClearProof(ctx, sess.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.AdminSignIn(ctx, code, verifier); !errors.Is(err, ErrAdminSignIn) {
			t.Errorf("exchange without a proof: %v", err)
		}
		if res := f.authorize(admin, sess); res.Outcome != Proof || !strings.HasPrefix(res.URL, "/oauth2/authorize?") {
			t.Errorf("authorize without a proof: %+v", res)
		}
		if res := f.authorize(admin, sess, "prompt", "none"); res.Outcome != Redirect || !strings.Contains(res.URL, "error=login_required") {
			t.Errorf("prompt=none without a proof: %+v", res)
		}
		// Other clients do not ask for it.
		if res := f.authorize(f.wiki, sess); res.Outcome != Redirect || !strings.Contains(res.URL, "code=") {
			t.Errorf("wiki without a proof: %+v", res)
		}
		// A proof older than the window is no proof.
		old := time.Now().UTC().Add(-auth.ProofWindow - time.Second)
		if err := gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Update("proved_at", old).Error; err != nil {
			t.Fatal(err)
		}
		if res := f.authorize(admin, sess); res.Outcome != Proof {
			t.Errorf("old proof: %+v", res)
		}

		// A fresh one: the admin session, an hour without use, eight hours at most.
		_, sess = f.login("")
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, sess, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		start := *f.clock
		*f.clock = start.Add(50 * time.Minute)
		if as, _, err := f.s.AdminSession(ctx, cookie); as == nil || err != nil {
			t.Fatalf("used after 50 minutes: %v", err)
		}
		*f.clock = start.Add(50*time.Minute + AdminIdle - time.Second)
		if as, _, _ := f.s.AdminSession(ctx, cookie); as == nil {
			t.Error("idle end not moved on by the use")
		}
		*f.clock = start.Add(50*time.Minute + 2*AdminIdle)
		if as, _, _ := f.s.AdminSession(ctx, cookie); as != nil {
			t.Error("valid after an hour without use")
		}

		*f.clock = time.Now()
		_, sess = f.login("")
		cookie, err = f.s.AdminSignIn(ctx, f.code(admin, sess, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		start = *f.clock
		for d := 50 * time.Minute; d < AdminMax; d += 50 * time.Minute {
			*f.clock = start.Add(d)
			if err := gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Update("last_seen_at", f.clock.UTC()).Error; err != nil {
				t.Fatal(err)
			}
			if as, _, _ := f.s.AdminSession(ctx, cookie); as == nil {
				t.Fatalf("ended after %v of use", d)
			}
		}
		*f.clock = start.Add(AdminMax + time.Second)
		if as, _, _ := f.s.AdminSession(ctx, cookie); as != nil {
			t.Error("valid after eight hours")
		}

		// Sign-out: the admin session ends, the idp session stays, its proof is gone.
		*f.clock = time.Now()
		_, sess = f.login("")
		cookie, err = f.s.AdminSignIn(ctx, f.code(admin, sess, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.AdminSignOut(ctx, cookie); err != nil {
			t.Fatal(err)
		}
		if as, _, _ := f.s.AdminSession(ctx, cookie); as != nil {
			t.Error("valid after the sign-out")
		}
		if ok, err := f.a.SessionValid(ctx, sess.ID); !ok || err != nil {
			t.Errorf("idp session after the admin sign-out: %v %v", ok, err)
		}
		if res := f.authorize(admin, sess); res.Outcome != Proof {
			t.Errorf("entry after the sign-out: %+v", res)
		}
	})
}
