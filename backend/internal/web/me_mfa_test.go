package web

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func TestMeMFA(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newMFAFixture(t, gdb)
		const js = "application/json"
		alice, aliceOther, bob := f.login(t, "alice"), f.login(t, "alice"), f.login(t, "bob")

		type overview struct {
			TOTP          *struct{ CreatedAt time.Time } `json:"totp"`
			Passkeys      []passkeyOut                   `json:"passkeys"`
			RecoveryCodes int                            `json:"recovery_codes"`
		}
		resp := f.call(t, "GET", "/api/me/mfa", bob, "", nil)
		if o := decodeBody[overview](t, resp); resp.StatusCode != 200 || o.TOTP != nil || o.Passkeys == nil || len(o.Passkeys) != 0 || o.RecoveryCodes != 0 {
			t.Errorf("nothing set up: %d %+v", resp.StatusCode, o)
		}

		// TOTP set-up.
		resp = f.call(t, "POST", "/api/me/mfa/totp", alice, "", nil)
		setup := decodeBody[auth.TOTPSetup](t, resp)
		if resp.StatusCode != 200 || setup.Secret == "" || setup.State == "" {
			t.Fatalf("begin: %d", resp.StatusCode)
		}
		confirm := func(cookie, state, code string) (int, string, []string) {
			resp := f.call(t, "POST", "/api/me/mfa/totp/confirm", cookie, js, []byte(`{"state":"`+state+`","code":"`+code+`"}`))
			if resp.StatusCode != 200 {
				return resp.StatusCode, decodeBody[apiErr](t, resp).Error, nil
			}
			return 200, "", decodeBody[struct {
				RecoveryCodes []string `json:"recovery_codes"`
			}](t, resp).RecoveryCodes
		}
		if st, code, _ := confirm(alice, setup.State, "abcdef"); st != 400 || code != "wrong_code" {
			t.Errorf("wrong code: %d %s", st, code)
		}
		if st, code, _ := confirm(aliceOther, setup.State, totpCode(t, setup.Secret, 0)); st != 400 || code != "invalid_state" {
			t.Errorf("other session: %d %s", st, code)
		}
		st, _, codes := confirm(alice, setup.State, totpCode(t, setup.Secret, 0))
		if st != 200 || len(codes) != 10 {
			t.Fatalf("confirm: %d %v", st, codes)
		}
		if resp := f.call(t, "GET", "/api/me", aliceOther, "", nil); resp.StatusCode != 401 {
			t.Error("first factor kept the other session")
		}
		if resp := f.call(t, "GET", "/api/me", alice, "", nil); resp.StatusCode != 200 {
			t.Error("first factor ended the current session")
		}

		// An old session may rename, not remove.
		id := uuid.Must(uuid.NewV7())
		if err := gdb.Create(&auth.Passkey{ID: id, UserID: f.users["alice"].ID, Name: "MacBook", CredentialID: "x", CredentialKey: id.String(),
			PublicKey: []byte{1}, CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}).Error; err != nil {
			t.Fatal(err)
		}
		cur := f.session(t, alice)
		if err := gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Update("auth_time", time.Now().UTC().Add(-2*time.Hour).Truncate(time.Microsecond)).Error; err != nil {
			t.Fatal(err)
		}
		if resp := f.call(t, "DELETE", "/api/me/mfa/totp", alice, "", nil); resp.StatusCode != 403 || decodeBody[apiErr](t, resp).Error != "reauth_required" {
			t.Errorf("old session delete: %d", resp.StatusCode)
		}
		resp = f.call(t, "PATCH", "/api/me/mfa/passkeys/"+id.String(), alice, js, []byte(`{"name":"MacBook Pro"}`))
		if p := decodeBody[passkeyOut](t, resp); resp.StatusCode != 200 || p.Name != "MacBook Pro" {
			t.Errorf("rename: %d %+v", resp.StatusCode, p)
		}
		resp = f.call(t, "GET", "/api/me/mfa", alice, "", nil)
		if o := decodeBody[overview](t, resp); o.TOTP == nil || len(o.Passkeys) != 1 || o.RecoveryCodes != 10 {
			t.Errorf("overview: %+v", o)
		}

		// Passkey registration options.
		resp = f.call(t, "POST", "/api/me/mfa/passkeys/options", bob, "", nil)
		opts := decodeBody[struct {
			Options struct {
				PublicKey struct {
					RP  struct{ ID string } `json:"rp"`
					Sel struct {
						ResidentKey      string `json:"residentKey"`
						UserVerification string `json:"userVerification"`
					} `json:"authenticatorSelection"`
				} `json:"publicKey"`
			} `json:"options"`
			State string `json:"state"`
		}](t, resp)
		pk := opts.Options.PublicKey
		if resp.StatusCode != 200 || pk.RP.ID != "www.idp.acmealias.org" || pk.Sel.ResidentKey != "required" || pk.Sel.UserVerification != "preferred" {
			t.Errorf("options: %d %+v", resp.StatusCode, opts)
		}
		resp = f.call(t, "POST", "/api/me/mfa/passkeys", bob, js, []byte(`{"name":"Key","state":"`+opts.State+`","credential":{"id":"x","type":"public-key"}}`))
		if resp.StatusCode != 400 || decodeBody[apiErr](t, resp).Error != "passkey_failed" {
			t.Errorf("garbage registration: %d", resp.StatusCode)
		}
		if resp := f.call(t, "POST", "/api/me/mfa/recovery-codes", bob, "", nil); resp.StatusCode != 409 || decodeBody[apiErr](t, resp).Error != "no_second_factor" {
			t.Errorf("codes without factor: %d", resp.StatusCode)
		}
	})
}
