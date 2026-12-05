package oidc

import (
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func pb(v bool) directory.Change[bool] { return directory.Change[bool]{Set: true, Value: &v} }

var unsetStr, unset = directory.Change[string]{Set: true}, directory.Change[bool]{Set: true}

// setPolicy writes a policy patch for id (the default or a client).
func (f *fx) setPolicy(id uuid.UUID, p directory.PolicyPatch) {
	f.t.Helper()
	if _, _, err := f.dir.UpdatePolicy(ctx, directory.System, id, p); err != nil {
		f.t.Fatal(err)
	}
}

// withAMR returns alice's session as if signed in with amr.
func (f *fx) withAMR(sess *auth.Session, amr string) *auth.Session {
	f.t.Helper()
	if err := f.gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Update("amr", amr).Error; err != nil {
		f.t.Fatal(err)
	}
	s := *sess
	s.AMR = amr
	return &s
}

func (f *fx) addTOTP() {
	f.t.Helper()
	if err := f.gdb.Table("totp_secrets").Create(map[string]any{"user_id": f.alice.ID, "secret": "x", "last_step": 0, "created_at": time.Now().UTC()}).Error; err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) addPasskey() {
	f.t.Helper()
	id := uuid.Must(uuid.NewV7())
	if err := f.gdb.Create(&auth.Passkey{ID: id, UserID: f.alice.ID, Name: "Key", CredentialID: id.String(), CredentialKey: id.String(),
		PublicKey: []byte{1}, CreatedAt: time.Now().UTC()}).Error; err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) authorize(c directory.Client, sess *auth.Session, extra ...string) Result {
	f.t.Helper()
	q := url.Values{"client_id": {c.Slug}, "redirect_uri": {c.RedirectURIs[0]}, "response_type": {"code"},
		"scope": {"openid offline_access"}, "code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}, "state": {"s1"}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	res, err := f.s.Authorize(ctx, q, sess)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func TestAuthorizePolicy(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		crm, _ := f.client(directory.ClientInput{Slug: "crm", Name: "CRM", Confidential: true,
			GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err := f.dir.AddClientPrincipal(ctx, directory.System, crm.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		_, sess := f.login("")
		pwd := f.withAMR(sess, "pwd")
		outcome := func(name string, res Result, want Outcome, passkey bool) {
			t.Helper()
			if res.Outcome != want || res.Passkey != passkey {
				t.Errorf("%s: %+v", name, res)
			}
		}
		silent := func(name string, s *auth.Session) {
			t.Helper()
			res := f.authorize(crm, s, "prompt", "none")
			if res.Outcome != Redirect || !strings.Contains(res.URL, "error=login_required") {
				t.Errorf("%s, prompt=none: %+v", name, res)
			}
		}

		// No policy: acr_values=mfa unchanged, a pwd session gets a code.
		outcome("no policy", f.authorize(crm, pwd), Redirect, false)
		outcome("acr_values, no factor", f.authorize(crm, pwd, "acr_values", "mfa"), SecondFactorNeeded, false)

		// Policy MFA on crm (the default lets clients override).
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa", "require_passkey"}})
		f.setPolicy(crm.ID, directory.PolicyPatch{RequireMFA: pb(true)})
		outcome("mfa, no factor", f.authorize(crm, pwd), SecondFactorNeeded, false)
		silent("mfa, no factor", pwd)
		outcome("wiki unaffected", f.authorize(f.wiki, pwd), Redirect, false)
		f.addTOTP()
		outcome("mfa, totp user", f.authorize(crm, pwd), StepUp, false)
		silent("mfa, totp user", pwd)

		// Passkey policy.
		f.setPolicy(crm.ID, directory.PolicyPatch{RequireMFA: unset, RequirePasskey: pb(true)})
		otp := f.withAMR(sess, "pwd otp mfa")
		outcome("passkey, none", f.authorize(crm, otp), SecondFactorNeeded, true)
		silent("passkey, none", otp)
		outcome("passkey alone demands a factor", f.authorize(crm, pwd), SecondFactorNeeded, true)
		f.addPasskey()
		outcome("passkey, has one", f.authorize(crm, otp), StepUp, false)
		silent("passkey, has one", otp)
		outcome("hwk mfa", f.authorize(crm, f.withAMR(sess, "hwk mfa")), Redirect, false)
		outcome("pwd hwk mfa", f.authorize(crm, f.withAMR(sess, "pwd hwk mfa")), Redirect, false)
		outcome("hwk", f.authorize(crm, f.withAMR(sess, "hwk")), SignIn, false)
		silent("hwk", f.withAMR(sess, "hwk"))

		// max_age=0 forces the sign-in before the policy is read.
		var reads atomic.Int64
		name := "test:count_policy"
		if err := gdb.Callback().Query().After("gorm:query").Register(name, func(db *gorm.DB) {
			if db.Statement.Table == "settings" {
				reads.Add(1)
			}
		}); err != nil {
			t.Fatal(err)
		}
		outcome("max_age=0", f.authorize(crm, otp, "max_age", "0"), SignIn, false)
		if reads.Load() != 0 {
			t.Errorf("max_age=0 read the policy %d times", reads.Load())
		}
		_ = gdb.Callback().Query().Remove(name)

		// A locked client value is ignored; idp-admin follows the default whatever the overrides.
		f.setPolicy(crm.ID, directory.PolicyPatch{RequireMFA: pb(false), RequirePasskey: unset})
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{RequireMFA: pb(true), Overridable: &[]string{}})
		outcome("locked off ignored", f.authorize(crm, pwd), StepUp, false)
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa"}})
		outcome("override off", f.authorize(crm, pwd), Redirect, false)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		outcome("idp-admin", f.authorize(admin, pwd), StepUp, false)
	})
}

// withKinds returns alice's session as if signed in with amr and the passkey kinds passkeys.
func (f *fx) withKinds(sess *auth.Session, amr, passkeys string) *auth.Session {
	f.t.Helper()
	if err := f.gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Updates(map[string]any{"amr": amr, "passkeys": passkeys}).Error; err != nil {
		f.t.Fatal(err)
	}
	s := *sess
	s.AMR, s.Passkeys = amr, passkeys
	return &s
}

func pu(v string) directory.Change[string] { return directory.Change[string]{Set: true, Value: &v} }

// TestAuthorizePasskeyUses is passkey-matrix design.md Decisions 8 and 9 at the authorization
// endpoint: the client's passkey uses judge the session, a session holding the password steps
// up keeping max_age, one without signs in again.
func TestAuthorizePasskeyUses(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		hr, _ := f.client(directory.ClientInput{Slug: "hr", Name: "HR", Confidential: true,
			GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{"https://hr.example.org/cb"}})
		if err := f.dir.AddClientPrincipal(ctx, directory.System, hr.ID, directory.RootID); err != nil {
			t.Fatal(err)
		}
		_, sess := f.login("")
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa", "passkey_synced_uv"}})
		var p directory.PolicyPatch
		p.Passkeys[directory.KindSyncedUV] = pu("second-factor")
		f.setPolicy(hr.ID, p)

		// A synced passkey alone with verification: wiki takes it, hr sends to /login.
		synced := f.withKinds(sess, "hwk mfa", "synced-uv")
		if res := f.authorize(f.wiki, synced); res.Outcome != Redirect || !strings.Contains(res.URL, "code=") {
			t.Errorf("wiki: %+v", res)
		}
		if res := f.authorize(hr, synced); res.Outcome != SignIn {
			t.Errorf("hr: %+v", res)
		}
		// The same session from before passkey-matrix: judged by its methods.
		if res := f.authorize(hr, f.withKinds(sess, "hwk mfa", "")); res.Outcome != Redirect {
			t.Errorf("legacy: %+v", res)
		}
		// A touch-only key alone, which the default lets sign in, with acr_values=mfa: /login.
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Passkeys: [4]directory.Change[string]{directory.KindKey: pu("sign-in")}})
		key := f.withKinds(sess, "hwk", "key")
		if res := f.authorize(f.wiki, key); res.Outcome != Redirect {
			t.Errorf("key alone: %+v", res)
		}
		if res := f.authorize(f.wiki, key, "acr_values", "mfa"); res.Outcome != SignIn {
			t.Errorf("key alone, acr_values=mfa: %+v", res)
		}
		// The step-up keeps max_age; /login's target does not.
		f.addTOTP()
		pwd := f.withKinds(sess, "pwd", "")
		res := f.authorize(f.wiki, pwd, "acr_values", "mfa", "max_age", "3600", "prompt", "login consent")
		if res.Outcome != SignIn || strings.Contains(res.URL, "max_age") || strings.Contains(res.URL, "login") {
			t.Errorf("prompt=login: %+v", res)
		}
		res = f.authorize(f.wiki, pwd, "acr_values", "mfa", "max_age", "3600")
		if res.Outcome != StepUp || !strings.Contains(res.URL, "max_age=3600") || !strings.Contains(res.URL, "acr_values=mfa") {
			t.Errorf("step-up target: %+v", res)
		}
		// After the step-up, 65 minutes after the password: /login.
		up := f.withKinds(sess, "pwd otp mfa", "")
		if err := gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Update("auth_time", time.Now().UTC().Add(-65*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		up.AuthTime = time.Now().UTC().Add(-65 * time.Minute)
		if res := f.authorize(f.wiki, up, "acr_values", "mfa", "max_age", "3600"); res.Outcome != SignIn {
			t.Errorf("max_age after the step-up: %+v", res)
		}
		// The grant copies the kinds.
		k := f.withKinds(sess, "pwd hwk mfa", "key")
		k.AuthTime = time.Now().UTC()
		f.code(f.wiki, k, "openid")
		var kinds []string
		if err := gdb.Table("grants").Where("session_id = ?", sess.ID).Pluck("passkeys", &kinds).Error; err != nil || len(kinds) == 0 || kinds[len(kinds)-1] != "key" {
			t.Errorf("grant kinds: %v %v", kinds, err)
		}
	})
}

func TestGrantPolicy(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa", "require_passkey"}})
		_, sess := f.login("")
		otp := f.withAMR(sess, "pwd otp mfa")
		rt := f.tokens(f.wiki, otp, "openid offline_access").RefreshToken

		// Tightened: refused, grant kept, introspection inactive.
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: pb(true)})
		if _, err := f.refresh(f.wiki, rt); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after tightening: %v", err)
		}
		if got, err := f.s.Introspect(ctx, f.wiki, rt); err != nil || got != nil {
			t.Errorf("introspection: %v %v", got, err)
		}
		// Relaxed: the same token works again.
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: unset})
		tr, err := f.refresh(f.wiki, rt)
		if err != nil {
			t.Fatalf("refresh after relaxing: %v", err)
		}

		// A passkey sign-in meets it.
		hwk := f.withAMR(sess, "pwd hwk mfa")
		rt2 := f.tokens(f.wiki, hwk, "openid offline_access").RefreshToken
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: pb(true)})
		if _, err := f.refresh(f.wiki, rt2); err != nil {
			t.Errorf("refresh with pwd hwk mfa: %v", err)
		}
		if _, err := f.refresh(f.wiki, tr.RefreshToken); errCode(err) != "invalid_grant" {
			t.Errorf("otp grant: %v", err)
		}

		// passkey-matrix: a passkey use lowered refuses the refresh; a grant without recorded
		// kinds is judged by its methods; a key after the password still meets a passkey demand.
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: unset})
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Overridable: &[]string{"require_mfa", "require_passkey", "passkey_synced_uv"}})
		rt3 := f.tokens(f.wiki, f.withKinds(sess, "hwk mfa", "synced-uv"), "openid offline_access").RefreshToken
		legacy := f.tokens(f.wiki, f.withKinds(sess, "pwd hwk mfa", ""), "openid offline_access").RefreshToken
		keyRT := f.tokens(f.wiki, f.withKinds(sess, "pwd hwk mfa", "key"), "openid offline_access").RefreshToken
		var lower directory.PolicyPatch
		lower.Passkeys[directory.KindSyncedUV] = pu("second-factor")
		f.setPolicy(f.wiki.ID, lower)
		if _, err := f.refresh(f.wiki, rt3); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after a use lowered: %v", err)
		}
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Passkeys: [4]directory.Change[string]{directory.KindKey: pu("none"), directory.KindSynced: pu("none")}})
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: pb(true)})
		if _, err := f.refresh(f.wiki, legacy); err != nil {
			t.Errorf("legacy refresh: %v", err)
		}
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{Passkeys: [4]directory.Change[string]{directory.KindKey: unsetStr, directory.KindSynced: unsetStr}})
		if _, err := f.refresh(f.wiki, keyRT); err != nil {
			t.Errorf("key refresh: %v", err)
		}
		f.withKinds(sess, "pwd", "")

		// A code in flight: issued for pwd, the policy tightens, the exchange is refused.
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequirePasskey: unset})
		code := f.code(f.wiki, f.withAMR(sess, "pwd"), "openid")
		f.setPolicy(f.wiki.ID, directory.PolicyPatch{RequireMFA: pb(true)})
		if _, err := f.exchange(f.wiki, code, verifier); errCode(err) != "invalid_grant" {
			t.Errorf("code exchange after tightening: %v", err)
		}
	})
}

func TestAdminSessionPolicy(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		_, sess := f.login("")
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, f.withAMR(sess, "pwd"), "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		f.setPolicy(directory.DefaultSettingsID, directory.PolicyPatch{RequireMFA: pb(true)})
		as, meets, err := f.s.AdminSession(ctx, cookie)
		if err != nil || as == nil || meets {
			t.Errorf("after tightening: %+v %v %v", as, meets, err)
		}
		// Still found next time: nothing revoked.
		if as, _, _ := f.s.AdminSession(ctx, cookie); as == nil {
			t.Error("admin session revoked")
		}
	})
}
