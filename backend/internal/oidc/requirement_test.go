package oidc

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestRequirementFor: the admin client gets the admin app's requirement, any other client the
// setting tightened by its columns; an unknown id is a client like any other, its zero columns
// adding nothing (sign-in-requirement design.md Decision 4).
func TestRequirementFor(t *testing.T) {
	on := true
	pol := directory.SignInPolicy{
		SecondFactorRequired: false, SecondFactorMethods: []string{"totp", "passkey"}, MailFallback: true,
		AdminRequireSecondFactor: true, AdminRequirement: directory.ClientRequirement{Methods: []string{"passkey"}, RefuseMailFallback: true},
	}
	admin := requirementFor(pol, directory.Client{ID: directory.AdminClientID})
	if !admin.SecondFactor || !slices.Equal(admin.Methods, []string{"passkey"}) || admin.MailFallback {
		t.Errorf("admin client: %+v", admin)
	}
	harbor := directory.Client{ID: uuid.New(), Req: directory.ClientRequirement{RequireSecondFactor: on, RequireUV: on}}
	if r := requirementFor(pol, harbor); !r.SecondFactor || !r.UV || !r.MailFallback || !slices.Equal(r.Methods, []string{"totp", "passkey"}) {
		t.Errorf("directory client: %+v", r)
	}
	if r := requirementFor(pol, directory.Client{ID: uuid.New()}); r.SecondFactor || !r.MailFallback {
		t.Errorf("unknown id: %+v", r)
	}
	if r := requirementFor(pol, directory.Client{}); r.SecondFactor || !slices.Equal(r.Methods, pol.Floor().Methods) {
		t.Errorf("zero client: %+v", r)
	}
}

// TestClientRequirementJudged: the client's requirement at the authorization endpoint, at every
// use of a grant and in acr.
func TestClientRequirementJudged(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.setSecondFactors("totp", "passkey")
		off := false
		f.setPolicy(directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}})
		harbor, _ := f.client(directory.ClientInput{Slug: "harbor", Name: "Harbor", Confidential: true,
			GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{callback}})
		if err := f.dir.AddClientPrincipal(ctx, directory.System, harbor.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		update := func(p directory.ClientPatch) directory.Client {
			t.Helper()
			c, err := f.dir.UpdateClient(ctx, directory.System, harbor.ID, p)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		_, sess := f.login("")
		pwd := f.withFactors(sess, "pwd", "password")

		// Nothing required: a password alone gets acr pwd at both.
		wiki := f.tokens(f.wiki, pwd, "openid offline_access")
		rt := f.tokens(harbor, pwd, "openid offline_access").RefreshToken
		if a := payload(t, wiki.IDToken)["acr"]; a != "pwd" {
			t.Errorf("wiki acr %v", a)
		}

		// Harbor tightened: its refresh is refused, the grant kept; wiki's goes on.
		on := true
		harbor = update(directory.ClientPatch{RequireSecondFactor: &on})
		if _, err := f.refresh(harbor, rt); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after tightening: %v", err)
		}
		if _, err := f.refresh(f.wiki, wiki.RefreshToken); err != nil {
			t.Errorf("wiki refresh: %v", err)
		}
		if res := f.authorize(harbor, pwd); res.Outcome != SecondFactorNeeded {
			t.Errorf("harbor, password alone: %+v", res)
		}

		// acr per client: the same session's TOTP counts for wiki and Harbor alike, but a
		// passkey without user verification counts only where it is not asked.
		pk := f.withFactors(sess, "pwd hwk mfa", "password passkey")
		f.addPasskey()
		harbor = update(directory.ClientPatch{RequireUserVerification: &on})
		if a := payload(t, f.tokens(f.wiki, pk, "openid").IDToken)["acr"]; a != "mfa" {
			t.Errorf("wiki acr of a passkey %v", a)
		}
		if res := f.authorize(harbor, pk); res.Outcome != StepUp {
			t.Errorf("harbor asks user verification: %+v", res)
		}
		uv := f.withFactors(sess, "pwd hwk mfa", "password passkey passkey_uv")
		tr := f.tokens(harbor, uv, "openid offline_access")
		if a := payload(t, tr.IDToken)["acr"]; a != "mfa" {
			t.Errorf("harbor acr with user verification %v", a)
		}
		// Refreshed acr follows Harbor's requirement now: dropping user verification keeps mfa.
		harbor = update(directory.ClientPatch{RequireUserVerification: &off})
		next, err := f.refresh(harbor, tr.RefreshToken)
		if err != nil || payload(t, next.IDToken)["acr"] != "mfa" {
			t.Errorf("refreshed acr: %v", err)
		}

		// A passkey alone is refused by Harbor: sign in again, with the password.
		f.passkeySignIn(true)
		alone := f.withFactors(sess, "hwk mfa", "passkey_alone")
		if res := f.authorize(f.wiki, alone); res.Outcome != Redirect {
			t.Errorf("wiki, passkey alone: %+v", res)
		}
		harbor = update(directory.ClientPatch{RefusePasskeyAlone: &on})
		if res := f.authorize(harbor, alone); res.Outcome != SignIn {
			t.Errorf("harbor refuses a passkey alone: %+v", res)
		}
		if res := f.authorize(harbor, alone, "prompt", "none"); !strings.Contains(res.URL, "error=login_required") {
			t.Errorf("harbor refuses a passkey alone, prompt=none: %+v", res)
		}
		f.withFactors(sess, "pwd", "password")
		f.passkeySignIn(false)

		// Methods narrowed by Harbor: a TOTP no longer counts; alice, holding a passkey, steps up.
		ms := []string{"passkey"}
		harbor = update(directory.ClientPatch{SecondFactorMethods: &ms})
		otp := f.withFactors(sess, "pwd otp mfa", "password totp")
		if res := f.authorize(harbor, otp); res.Outcome != StepUp {
			t.Errorf("harbor counts passkeys only: %+v", res)
		}
		// The server narrows to totp: Harbor's [passkey] is disjoint and unmeetable, whatever
		// the mail fallback.
		f.setSecondFactors("totp", "mail")
		res := f.authorize(harbor, otp)
		if !strings.Contains(res.URL, "error=access_denied") || !strings.Contains(res.URL, "no+second+factor+is+enabled+for+this+application") {
			t.Errorf("disjoint methods: %+v", res)
		}
	})
}

// TestAdminRequiresSecondFactor: by default the admin app requires a second factor, whatever the
// server requires.
func TestAdminRequiresSecondFactor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.setSecondFactors("totp", "passkey")
		off := false
		f.setPolicy(directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}})
		f.adminRequires(true)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		_, sess := f.adminLogin("")
		if res := f.authorize(admin, f.withFactors(sess, "pwd", "password")); res.Outcome != SecondFactorNeeded {
			t.Errorf("admin, password alone: %+v", res)
		}
		if res := f.authorize(f.wiki, f.withFactors(sess, "pwd", "password")); res.Outcome != Redirect {
			t.Errorf("wiki, password alone: %+v", res)
		}
		otp := f.withFactors(sess, "pwd otp mfa", "password totp")
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, otp, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if as, meets, err := f.s.AdminSession(ctx, cookie); err != nil || as == nil || !meets {
			t.Errorf("admin session with totp: %+v %v %v", as, meets, err)
		}
		// The admin app narrowed to passkeys: the same admin session falls short.
		ms := []string{"passkey"}
		f.setPolicy(directory.PolicyPatch{AdminSecondFactorMethods: directory.Change[[]string]{Set: true, Value: &ms}})
		if as, meets, err := f.s.AdminSession(ctx, cookie); err != nil || as == nil || meets {
			t.Errorf("admin session after narrowing: %+v %v %v", as, meets, err)
		}
	})
}

// TestAdminBreakGlass: with IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false the admin app accepts
// what the server's floor accepts: a password alone while the floor requires no second factor, a
// factor of the server's methods while it does.
func TestAdminBreakGlass(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.setSecondFactors("totp", "passkey")
		off := false
		f.setPolicy(directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}})
		f.adminRequires(false)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		_, sess := f.adminLogin("")
		pwd := f.withFactors(sess, "pwd", "password")
		if res := f.authorize(admin, pwd); res.Outcome != Redirect {
			t.Fatalf("admin, password alone: %+v", res)
		}
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, pwd, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		if as, meets, err := f.s.AdminSession(ctx, cookie); err != nil || as == nil || !meets {
			t.Errorf("admin session with the password: %+v %v %v", as, meets, err)
		}
		// The floor requires a second factor again: the admin app with it.
		on := true
		f.setPolicy(directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &on}})
		if res := f.authorize(admin, pwd); res.Outcome == Redirect {
			t.Errorf("admin, password alone, floor requiring: %+v", res)
		}
		if res := f.authorize(admin, f.withFactors(sess, "pwd otp mfa", "password totp")); res.Outcome != Redirect {
			t.Errorf("admin with totp: %+v", res)
		}
	})
}
