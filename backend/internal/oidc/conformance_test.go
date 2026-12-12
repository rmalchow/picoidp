package oidc

import (
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestPKCEPerClient: a confidential client with require_pkce off is answered without a challenge and
// exchanges without a verifier; a challenge it sends is still held to S256; a verifier for a code
// without a challenge, or PKCE switched back on before the exchange, is refused (oidc-conformance
// design.md Decisions 1, 2).
func TestPKCEPerClient(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		off := false
		legacy, _ := f.client(directory.ClientInput{Slug: "legacy", Name: "Legacy", Confidential: true, RequirePKCE: &off,
			GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://legacy.example.org/cb"}})
		if err := f.dir.AddClientPrincipal(ctx, directory.System, legacy.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		if legacy.RequirePKCE || !f.wiki.RequirePKCE {
			t.Fatalf("require_pkce: legacy %v, wiki %v", legacy.RequirePKCE, f.wiki.RequirePKCE)
		}
		req := func(c directory.Client, kv ...string) Result {
			t.Helper()
			q := url.Values{"client_id": {c.Slug}, "redirect_uri": {c.RedirectURIs[0]}, "response_type": {"code"},
				"scope": {"openid"}, "state": {"s1"}}
			for i := 0; i+1 < len(kv); i += 2 {
				q.Set(kv[i], kv[i+1])
			}
			res, err := f.s.Authorize(ctx, q, anyApp(sess))
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		codeOf := func(res Result) string {
			t.Helper()
			u, _ := url.Parse(res.URL)
			if res.Outcome != Redirect || u.Query().Get("code") == "" {
				t.Fatalf("no code: %+v", res)
			}
			return u.Query().Get("code")
		}
		refused := func(name string, res Result) {
			t.Helper()
			if res.Outcome != Redirect || !strings.Contains(res.URL, "error=invalid_request") {
				t.Errorf("%s: %+v", name, res)
			}
		}
		exchange := func(c directory.Client, code string, form ...string) error {
			v := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {c.RedirectURIs[0]}}
			for i := 0; i+1 < len(form); i += 2 {
				v.Set(form[i], form[i+1])
			}
			_, err := f.s.token(ctx, c, v)
			return err
		}

		// wiki requires PKCE: refused without a challenge.
		refused("wiki without a challenge", req(f.wiki))
		// legacy: a code without a challenge, exchanged without a verifier.
		if err := exchange(legacy, codeOf(req(legacy))); err != nil {
			t.Errorf("exchange without PKCE: %v", err)
		}
		// A verifier for a code without a challenge: refused.
		if err := exchange(legacy, codeOf(req(legacy)), "code_verifier", verifier); errCode(err) != "invalid_grant" {
			t.Errorf("verifier without a challenge: %v", err)
		}
		// A challenge sent is held to S256 and checked at the exchange.
		refused("plain", req(legacy, "code_challenge", s256(verifier), "code_challenge_method", "plain"))
		refused("method alone", req(legacy, "code_challenge_method", "S256"))
		refused("challenge alone", req(legacy, "code_challenge", s256(verifier)))
		code := codeOf(req(legacy, "code_challenge", s256(verifier), "code_challenge_method", "S256"))
		if err := exchange(legacy, code); errCode(err) != "invalid_grant" {
			t.Errorf("challenge sent, no verifier: %v", err)
		}
		code = codeOf(req(legacy, "code_challenge", s256(verifier), "code_challenge_method", "S256"))
		if err := exchange(legacy, code, "code_verifier", verifier); err != nil {
			t.Errorf("challenge sent, verifier right: %v", err)
		}
		// Switched back on before the exchange: the code without a challenge is refused.
		code = codeOf(req(legacy))
		on := true
		if legacy, _ = f.dir.UpdateClient(ctx, directory.System, legacy.ID, directory.ClientPatch{RequirePKCE: &on}); !legacy.RequirePKCE {
			t.Fatal("not switched on")
		}
		if err := exchange(legacy, code); errCode(err) != "invalid_grant" {
			t.Errorf("exchange after switching on: %v", err)
		}
		refused("legacy switched on, without a challenge", req(legacy))
		// The built-in admin client always requires PKCE.
		if admin, err := f.s.Client(ctx, AdminClientSlug); err != nil || !admin.RequirePKCE {
			t.Errorf("admin client: %v %v", admin.RequirePKCE, err)
		}
	})
}

// TestACRPreference: acr_values=mfa asks a second factor of a user who holds one and of nobody else
// (oidc-conformance design.md Decision 4).
func TestACRPreference(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		pwd := f.withFactors(sess, "pwd", "password")
		totp, off := []string{"totp"}, false
		f.setPolicy(directory.PolicyPatch{SecondFactorMethods: directory.Change[[]string]{Set: true, Value: &totp},
			SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}})

		// No factor held: a code, acr pwd.
		res := f.authorize(f.wiki, pwd, "acr_values", "mfa")
		if res.Outcome != Redirect || !strings.Contains(res.URL, "code=") {
			t.Fatalf("preferred, no factor: %+v", res)
		}
		if tok := payload(t, f.tokens(f.wiki, pwd, "openid").IDToken); tok["acr"] != "pwd" {
			t.Errorf("acr %v", tok["acr"])
		}
		if res := f.authorize(f.wiki, pwd, "acr_values", "mfa", "prompt", "none"); !strings.Contains(res.URL, "code=") {
			t.Errorf("preferred, no factor, prompt=none: %+v", res)
		}
		// A factor held: the step-up, as before.
		f.addTOTP()
		if res := f.authorize(f.wiki, pwd, "acr_values", "mfa"); res.Outcome != StepUp {
			t.Errorf("preferred, factor held: %+v", res)
		}
		if res := f.authorize(f.wiki, pwd); res.Outcome != Redirect {
			t.Errorf("no acr_values, factor held: %+v", res)
		}
		// The client's own requirement stays hard: a user without a factor must add one.
		_ = f.gdb.Exec("DELETE FROM totp_secrets").Error
		on := true
		if _, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{RequireSecondFactor: &on}); err != nil {
			t.Fatal(err)
		}
		wiki, err := f.s.Client(ctx, "wiki")
		if err != nil {
			t.Fatal(err)
		}
		if res := f.authorize(wiki, pwd, "acr_values", "mfa"); res.Outcome != SecondFactorNeeded {
			t.Errorf("client requirement, no factor: %+v", res)
		}
	})
}
