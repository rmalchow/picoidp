package web

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"net/http"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// TestMeMFA: My profile lists what the user holds and removes after a recent proof
// (profile-show-remove).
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

// TestMeProveAndAdd: My profile proves a factor in place and adds one after a recent proof
// (profile-factors).
func TestMeProveAndAdd(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		const js = "application/json"
		alice := f.login(t, "alice")
		sid := f.session(t, alice).Session.ID
		forget := func() {
			t.Helper()
			if err := gdb.Model(&auth.Session{}).Where("id = ?", sid).Update("proved_at", nil).Error; err != nil {
				t.Fatal(err)
			}
		}
		status := func(resp *http.Response, want int, code string) {
			t.Helper()
			if resp.StatusCode != want {
				t.Fatalf("%s %s: %d, want %d", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want)
			}
			if code != "" {
				if e := decodeBody[apiErr](t, resp); e.Error != code {
					t.Fatalf("%s: %q, want %q", resp.Request.URL.Path, e.Error, code)
				}
			}
		}

		// Holding nothing, right after a sign-in with the password alone: that proof does not add a
		// first factor (profile-first-factor-mail), only a mailed code does.
		if p := f.session(t, alice).Session.ProvedAt; p == nil {
			t.Fatal("the sign-in set no proof")
		}
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", alice, "", nil), 403, "proof_required")
		status(f.call(t, "POST", "/api/me/mfa/passkeys/setup", alice, "", nil), 403, "proof_required")

		// Holding nothing, without a recent proof: no set-up; a mailed code proves.
		forget()
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", alice, "", nil), 403, "proof_required")
		status(f.call(t, "POST", "/api/me/proof/passkey", alice, "", nil), 409, "no_second_factor")
		status(f.call(t, "POST", "/api/me/proof", alice, js, []byte(`{"method":"mail","code":"000000"}`)), 400, "wrong_code")
		n := len(f.mail.sent)
		status(f.call(t, "POST", "/api/me/proof/mail", alice, "", nil), 202, "")
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.Code {
			t.Fatalf("%d mails after the proof mail", len(f.mail.sent)-n)
		}
		body, _ := json.Marshal(map[string]string{"method": "mail", "code": field(f.mail.sent[n], "Code")})
		resp := f.call(t, "POST", "/api/me/proof", alice, js, body)
		status(resp, 200, "")
		o := decodeBody[struct {
			ProvedUntil *time.Time `json:"proved_until"`
			MailProof   string     `json:"mail_proof"`
		}](t, resp)
		if o.ProvedUntil == nil || o.ProvedUntil.Before(time.Now()) || o.MailProof == "" {
			t.Fatalf("proof: %+v", o)
		}
		withProof := func(p string) []byte {
			b, _ := json.Marshal(map[string]string{"mail_proof": p})
			return b
		}
		// The set-up needs the mail proof itself, of this session: not merely the recent proof.
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", alice, "", nil), 403, "proof_required")
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", alice, js, withProof("garbage")), 403, "proof_required")
		bob := f.login(t, "bob")
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", bob, js, withProof(o.MailProof)), 403, "proof_required")

		// The authenticator app: set up, a wrong code, the right one; the first factor brings codes.
		resp = f.call(t, "POST", "/api/me/mfa/totp/setup", alice, js, withProof(o.MailProof))
		status(resp, 200, "")
		setup := decodeBody[auth.TOTPSetup](t, resp)
		if setup.Secret == "" || setup.State == "" || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
			t.Fatalf("setup: %+v", setup)
		}
		add := func(code string) *http.Response {
			b, _ := json.Marshal(map[string]string{"state": setup.State, "code": code})
			return f.call(t, "POST", "/api/me/mfa/totp", alice, js, b)
		}
		status(add("000000"), 400, "wrong_code")
		n = len(f.mail.sent)
		resp = add(totpCode(t, setup.Secret, 0))
		status(resp, 200, "")
		if c := decodeBody[struct {
			Codes []string `json:"recovery_codes"`
		}](t, resp); len(c.Codes) != 10 {
			t.Errorf("recovery codes: %d", len(c.Codes))
		}
		if len(f.mail.sent) != n+1 || f.mail.sent[n].Template != mail.SignInChanged {
			t.Errorf("%d mails after adding", len(f.mail.sent)-n)
		}
		status(f.call(t, "POST", "/api/me/mfa/totp/setup", alice, "", nil), 409, "totp_exists")
		// A set-up state is for its session only: not even for an equally proved one.
		b, _ := json.Marshal(map[string]string{"state": setup.State, "code": totpCode(t, setup.Secret, 1)})
		status(f.call(t, "POST", "/api/me/mfa/totp", bob, js, b), 409, "")

		// Holding a factor: no mailed code; the authenticator proves, and the passkey set-up opens.
		forget()
		status(f.call(t, "POST", "/api/me/proof/mail", alice, "", nil), 409, "has_second_factor")
		status(f.call(t, "POST", "/api/me/mfa/passkeys/setup", alice, "", nil), 403, "proof_required")
		status(f.call(t, "POST", "/api/me/proof", alice, js, []byte(`{"method":"totp","code":"000000"}`)), 400, "wrong_code")
		status(f.call(t, "POST", "/api/me/proof", alice, js, []byte(`{"method":"recovery","code":"abcde-fghij"}`)), 400, "wrong_code")
		b, _ = json.Marshal(map[string]string{"method": "totp", "code": totpCode(t, setup.Secret, 1)})
		status(f.call(t, "POST", "/api/me/proof", alice, js, b), 200, "")
		resp = f.call(t, "POST", "/api/me/mfa/passkeys/setup", alice, "", nil)
		status(resp, 200, "")
		if c := decodeBody[struct {
			Options json.RawMessage `json:"options"`
			State   string          `json:"state"`
		}](t, resp); len(c.Options) == 0 || c.State == "" {
			t.Errorf("passkey setup: %+v", c)
		}
	})
}
