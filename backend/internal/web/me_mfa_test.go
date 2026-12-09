package web

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// TestMeMFA: My profile lists what the user holds and removes after a recent proof; it enrols
// nothing (profile-show-remove).
func TestMeMFA(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		const js = "application/json"
		alice, aliceOther, bob := f.login(t, "alice"), f.login(t, "alice"), f.login(t, "bob")

		type overview struct {
			Password      bool                           `json:"password"`
			TOTP          *struct{ CreatedAt time.Time } `json:"totp"`
			Passkeys      []passkeyOut                   `json:"passkeys"`
			RecoveryCodes int                            `json:"recovery_codes"`
			Required      bool                           `json:"second_factor_required"`
			SecondFactors []string                       `json:"second_factor_methods"`
			MailFallback  bool                           `json:"mail_fallback"`
			PasskeySignIn bool                           `json:"passkey_first_factor"`
			ProvedUntil   *time.Time                     `json:"proved_until"`
		}
		// bob holds no second factor: his password sign-in is his proof (admin-session design.md
		// Decision 2).
		resp := f.call(t, "GET", "/api/me/mfa", bob, "", nil)
		if o := decodeBody[overview](t, resp); resp.StatusCode != 200 || !o.Password || o.TOTP != nil || o.Passkeys == nil ||
			len(o.Passkeys) != 0 || o.RecoveryCodes != 0 || !slices.Equal(o.SecondFactors, []string{"totp", "passkey"}) || o.Required || o.MailFallback || o.PasskeySignIn || o.ProvedUntil == nil {
			t.Errorf("nothing set up: %d %+v", resp.StatusCode, o)
		}

		// Enrolment over the API is gone.
		for _, path := range []string{"/api/me/mfa/totp", "/api/me/mfa/totp/confirm", "/api/me/mfa/passkeys/options", "/api/me/mfa/passkeys"} {
			if resp := f.call(t, "POST", path, bob, js, []byte(`{}`)); resp.StatusCode < 400 {
				t.Errorf("POST %s: %d", path, resp.StatusCode)
			}
		}

		f.enrolTOTP(t, alice)
		id := uuid.Must(uuid.NewV7())
		if err := gdb.Create(&auth.Passkey{ID: id, UserID: f.users["alice"].ID, Name: "MacBook", CredentialID: "x", CredentialKey: id.String(),
			PublicKey: []byte{1}, UserVerified: true, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}).Error; err != nil {
			t.Fatal(err)
		}
		// The sign-in, made before alice held a factor, proved her password (admin-session design.md
		// Decision 2); the proof is taken as long gone here.
		if err := gdb.Model(&auth.Session{}).Where("id = ?", f.session(t, alice).Session.ID).Update("proved_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		resp = f.call(t, "GET", "/api/me/mfa", alice, "", nil)
		if o := decodeBody[overview](t, resp); o.TOTP == nil || len(o.Passkeys) != 1 || !o.Passkeys[0].TwoFactors || o.RecoveryCodes != 10 || o.ProvedUntil != nil {
			t.Errorf("overview: %+v", o)
		}

		// No proof: renaming yes, removing and new codes no.
		resp = f.call(t, "PATCH", "/api/me/mfa/passkeys/"+id.String(), alice, js, []byte(`{"name":"MacBook Pro"}`))
		if p := decodeBody[passkeyOut](t, resp); resp.StatusCode != 200 || p.Name != "MacBook Pro" {
			t.Errorf("rename: %d %+v", resp.StatusCode, p)
		}
		for _, c := range []struct{ method, path string }{
			{"DELETE", "/api/me/mfa/totp"}, {"DELETE", "/api/me/mfa/passkeys/" + id.String()}, {"POST", "/api/me/mfa/recovery-codes"},
		} {
			if resp := f.call(t, c.method, c.path, alice, "", nil); resp.StatusCode != 403 || decodeBody[apiErr](t, resp).Error != "proof_required" {
				t.Errorf("%s %s without a proof: %d", c.method, c.path, resp.StatusCode)
			}
		}

		// A proof four minutes ago: the removal passes, ends the other session, keeps this one
		// and mails alice.
		cur := f.session(t, alice)
		proved := time.Now().UTC().Add(-4 * time.Minute).Truncate(time.Microsecond)
		if err := gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Update("proved_at", proved).Error; err != nil {
			t.Fatal(err)
		}
		if o := decodeBody[overview](t, f.call(t, "GET", "/api/me/mfa", alice, "", nil)); o.ProvedUntil == nil {
			t.Error("no proved_until within the window")
		}
		n := len(f.mail.sent)
		if resp := f.call(t, "DELETE", "/api/me/mfa/passkeys/"+id.String(), alice, "", nil); resp.StatusCode != 204 {
			t.Fatalf("remove: %d", resp.StatusCode)
		}
		if resp := f.call(t, "GET", "/api/me", aliceOther, "", nil); resp.StatusCode != 401 {
			t.Error("the removal kept the other session")
		}
		if resp := f.call(t, "GET", "/api/me", alice, "", nil); resp.StatusCode != 200 {
			t.Error("the removal ended the current session")
		}
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.SignInChanged {
			t.Errorf("%d mails after the removal", len(f.mail.sent)-n)
		}

		// Six minutes ago: refused again.
		if err := gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Update("proved_at", proved.Add(-2*time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		if resp := f.call(t, "DELETE", "/api/me/mfa/totp", alice, "", nil); resp.StatusCode != 403 {
			t.Errorf("old proof: %d", resp.StatusCode)
		}

		if resp := f.call(t, "POST", "/api/me/mfa/recovery-codes", bob, "", nil); resp.StatusCode != 409 || decodeBody[apiErr](t, resp).Error != "no_second_factor" {
			t.Errorf("codes without a second factor: %d", resp.StatusCode)
		}
	})
}
