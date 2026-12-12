package oidc

import (
	"net/url"
	"slices"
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

// setSecondFactors sets the server's setting as the former list of methods ms did, "mail" for
// the mail fallback (design.md Decision 2): a second factor required unless ms is empty.
func (f *fx) setSecondFactors(ms ...string) {
	f.t.Helper()
	methods, mail := []string{}, false
	for _, m := range ms {
		if m == "mail" {
			mail = true
		} else {
			methods = append(methods, m)
		}
	}
	required := len(ms) > 0
	f.setPolicy(directory.PolicyPatch{
		SecondFactorMethods:  directory.Change[[]string]{Set: true, Value: &methods},
		SecondFactorRequired: directory.Change[bool]{Set: true, Value: &required},
		MailFallback:         directory.Change[bool]{Set: true, Value: &mail}})
}

// adminRequires configures admin_require_second_factor as on, as IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR
// does (design.md Decision 5).
func (f *fx) adminRequires(on bool) {
	f.t.Helper()
	if err := f.dir.Configure(ctx, &directory.Configured{Default: directory.ConfiguredScope{
		Settings: directory.Settings{Policy: directory.Policy{AdminRequireSecondFactor: &on}},
		Source:   map[string]string{"admin_require_second_factor": "IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR"},
	}}); err != nil {
		f.t.Fatal(err)
	}
}

// setPolicy applies p to the server's setting.
func (f *fx) setPolicy(p directory.PolicyPatch) {
	f.t.Helper()
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, p, nil); err != nil {
		f.t.Fatal(err)
	}
}

// passkeySignIn switches the server-wide passkey sign-in on or off.
func (f *fx) passkeySignIn(on bool) {
	f.t.Helper()
	if _, err := f.dir.UpdatePolicy(ctx, directory.System, directory.PolicyPatch{
		PasskeyFirstFactor: directory.Change[bool]{Set: true, Value: &on}}, nil); err != nil {
		f.t.Fatal(err)
	}
}

// withFactors returns the session sess as if signed in with amr and the factor kinds fs.
func (f *fx) withFactors(sess *auth.Session, amr string, fs directory.Factors) *auth.Session {
	f.t.Helper()
	if err := f.gdb.Model(&auth.Session{}).Where("id = ?", sess.ID).Updates(map[string]any{"amr": amr, "factors": fs}).Error; err != nil {
		f.t.Fatal(err)
	}
	s := *sess
	s.AMR, s.Factors = amr, fs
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
	res, err := f.s.Authorize(ctx, q, anyApp(sess))
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

// TestAuthorizeFactors: the session's factor kinds against the switches and acr_values=mfa.
func TestAuthorizeFactors(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		if sess.Factors != "password" {
			t.Fatalf("password sign-in: %q", sess.Factors)
		}
		pwd := sess
		otp := func() *auth.Session { return f.withFactors(sess, "pwd otp mfa", "password totp") }
		outcome := func(name string, res Result, want Outcome, passkey bool) {
			t.Helper()
			if res.Outcome != want || res.Passkey != passkey {
				t.Errorf("%s: %+v", name, res)
			}
		}
		silent := func(name string, s *auth.Session) {
			t.Helper()
			res := f.authorize(f.wiki, s, "prompt", "none")
			if res.Outcome != Redirect || !strings.Contains(res.URL, "error=login_required") {
				t.Errorf("%s, prompt=none: %+v", name, res)
			}
		}

		// No second factor on: a password session gets a code; acr_values=mfa, a preference nothing
		// could meet, is dropped: a code too (oidc-conformance design.md Decision 4).
		outcome("password", f.authorize(f.wiki, pwd), Redirect, false)
		res := f.authorize(f.wiki, pwd, "acr_values", "pwd mfa")
		if res.Outcome != Redirect || !strings.Contains(res.URL, "code=") {
			t.Errorf("mfa with nothing on: %+v", res)
		}
		if res := f.authorize(f.wiki, nil, "acr_values", "mfa"); res.Outcome != SignIn {
			t.Errorf("mfa with nothing on, no session: %+v", res)
		}
		// Passkey alone on: only a passkey alone meets mfa; a user holding no factor of the
		// methods goes on with the password.
		f.passkeySignIn(true)
		outcome("mfa, passkey alone on", f.authorize(f.wiki, pwd, "acr_values", "mfa"), Redirect, false)
		outcome("mfa, passkey alone", f.authorize(f.wiki, f.withFactors(sess, "hwk mfa", "passkey_alone"), "acr_values", "mfa"), Redirect, false)
		// Back to the password before switching off, which would end a passwordless session.
		pwd = f.withFactors(sess, "pwd", "password")
		f.passkeySignIn(false)

		// The built-in second factors: authenticator app and passkey.
		f.setPolicy(directory.PolicyPatch{SecondFactorMethods: directory.Change[[]string]{Set: true},
			SecondFactorRequired: directory.Change[bool]{Set: true}, MailFallback: directory.Change[bool]{Set: true}})
		outcome("built-in, no factor", f.authorize(f.wiki, pwd), SecondFactorNeeded, false)
		f.addTOTP()
		outcome("built-in, totp user", f.authorize(f.wiki, pwd), StepUp, false)
		silent("built-in, totp user", pwd)
		outcome("built-in, second factor", f.authorize(f.wiki, otp()), Redirect, false)

		// Only Passkey on: a TOTP no longer counts.
		f.setSecondFactors("passkey")
		outcome("passkey, none", f.authorize(f.wiki, otp()), SecondFactorNeeded, true)
		outcome("passkey, password alone", f.authorize(f.wiki, pwd), SecondFactorNeeded, true)
		f.addPasskey()
		outcome("passkey, has one", f.authorize(f.wiki, otp()), StepUp, false)
		silent("passkey, has one", otp())
		outcome("pwd hwk mfa", f.authorize(f.wiki, f.withFactors(sess, "pwd hwk mfa", "password passkey")), Redirect, false)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		outcome("idp-admin", f.authorize(admin, otp()), StepUp, false)

		// max_age=0 forces the sign-in: the setting is read once, for the requirement's
		// unmeetable case only (sign-in-requirement design.md Decision 4).
		var reads atomic.Int64
		name := "test:count_policy"
		if err := gdb.Callback().Query().After("gorm:query").Register(name, func(db *gorm.DB) {
			if db.Statement.Table == "settings" {
				reads.Add(1)
			}
		}); err != nil {
			t.Fatal(err)
		}
		outcome("max_age=0", f.authorize(f.wiki, otp(), "max_age", "0"), SignIn, false)
		if reads.Load() > 1 {
			t.Errorf("max_age=0 read the setting %d times", reads.Load())
		}
		_ = gdb.Callback().Query().Remove(name)

		// The step-up keeps max_age; /login's target does not.
		f.setSecondFactors("totp")
		pwd = f.withFactors(sess, "pwd", "password")
		res = f.authorize(f.wiki, pwd, "acr_values", "mfa", "max_age", "3600", "prompt", "login consent")
		if res.Outcome != SignIn || strings.Contains(res.URL, "max_age") || strings.Contains(res.URL, "login") {
			t.Errorf("prompt=login: %+v", res)
		}
		res = f.authorize(f.wiki, pwd, "acr_values", "mfa", "max_age", "3600")
		if res.Outcome != StepUp || !strings.Contains(res.URL, "max_age=3600") || !strings.Contains(res.URL, "acr_values=mfa") {
			t.Errorf("step-up target: %+v", res)
		}

		// acr from the factor kinds and the switches; the grant copies the kinds.
		f.setSecondFactors()
		if tok := payload(t, f.tokens(f.wiki, pwd, "openid").IDToken); tok["acr"] != "pwd" {
			t.Errorf("password acr %v", tok["acr"])
		}
		f.setSecondFactors("passkey", "mail")
		pk := f.withFactors(sess, "pwd hwk mfa", "password passkey")
		if tok := payload(t, f.tokens(f.wiki, pk, "openid").IDToken); tok["acr"] != "mfa" {
			t.Errorf("passkey acr %v", tok["acr"])
		}
		ml := f.withFactors(sess, "pwd mail", "password mail")
		if tok := payload(t, f.tokens(f.wiki, ml, "openid").IDToken); tok["acr"] != "mfa" || len(tok["amr"].([]any)) != 2 {
			t.Errorf("mail acr %v amr %v", tok["acr"], tok["amr"])
		}
		var kinds []string
		if err := gdb.Table("grants").Where("session_id = ? AND amr = ?", sess.ID, "pwd hwk mfa").Pluck("factors", &kinds).Error; err != nil ||
			len(kinds) == 0 || slices.ContainsFunc(kinds, func(k string) bool { return k != "password passkey" }) {
			t.Errorf("grant factors: %v %v", kinds, err)
		}
	})
}

// TestGrantFactors: a grant whose factors stopped counting is refused at refresh, exchange and
// introspection, and kept (rework-sign-in §9 req. 25).
func TestGrantFactors(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		f.setSecondFactors("totp", "passkey")
		otp := f.withFactors(sess, "pwd otp mfa", "password totp")
		rt := f.tokens(f.wiki, otp, "openid offline_access").RefreshToken

		// The authenticator app switched off: refused, grant kept, introspection inactive.
		f.setSecondFactors("passkey")
		if _, err := f.refresh(f.wiki, rt); errCode(err) != "invalid_grant" {
			t.Errorf("refresh after switching off: %v", err)
		}
		if got, err := f.s.Introspect(ctx, f.wiki, rt); err != nil || got != nil {
			t.Errorf("introspection: %v %v", got, err)
		}
		// On again: the same token works again.
		f.setSecondFactors("totp")
		if _, err := f.refresh(f.wiki, rt); err != nil {
			t.Fatalf("refresh after switching on: %v", err)
		}

		// A code in flight: issued with the password alone, a method switched on, the exchange
		// refused.
		f.setSecondFactors()
		code := f.code(f.wiki, f.withFactors(sess, "pwd", "password"), "openid")
		f.setSecondFactors("mail")
		if _, err := f.exchange(f.wiki, code, verifier); errCode(err) != "invalid_grant" {
			t.Errorf("code exchange after switching on: %v", err)
		}

		// Passkey sign-in switched off: the grants of a passwordless sign-in end, the others stay.
		f.setSecondFactors("passkey")
		f.passkeySignIn(true)
		_, other := f.login("")
		alone := f.tokens(f.wiki, f.withFactors(other, "hwk mfa", "passkey_alone"), "openid offline_access").RefreshToken
		withPwd := f.tokens(f.wiki, f.withFactors(sess, "pwd hwk mfa", "password passkey"), "openid offline_access").RefreshToken
		f.passkeySignIn(false)
		if _, err := f.refresh(f.wiki, alone); errCode(err) != "invalid_grant" {
			t.Errorf("passwordless grant after switching off: %v", err)
		}
		if _, err := f.refresh(f.wiki, withPwd); err != nil {
			t.Errorf("grant with the password after switching off: %v", err)
		}
	})
}

func TestAdminSessionFactors(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		admin, err := f.s.Client(ctx, AdminClientSlug)
		if err != nil {
			t.Fatal(err)
		}
		_, sess := f.adminLogin("")
		cookie, err := f.s.AdminSignIn(ctx, f.code(admin, sess, "openid"), verifier)
		if err != nil {
			t.Fatal(err)
		}
		as, meets, err := f.s.AdminSession(ctx, cookie)
		if err != nil || as == nil || !meets || as.Factors != "password" {
			t.Errorf("no second factor on: %+v %v %v", as, meets, err)
		}
		f.setSecondFactors("totp")
		as, meets, err = f.s.AdminSession(ctx, cookie)
		if err != nil || as == nil || meets {
			t.Errorf("after raising: %+v %v %v", as, meets, err)
		}
		// Still found next time: nothing revoked.
		if as, _, _ := f.s.AdminSession(ctx, cookie); as == nil {
			t.Error("admin session revoked")
		}
	})
}
