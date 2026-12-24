package web

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestAdminFactorDetails: a holder of credentials on a user is given the TOTP enrolment time and each
// passkey's identifier, name and enrolment time; a reader without it gets the counts only, and no secret
// or key material reaches anyone (admin-api, Browsing).
func TestAdminFactorDetails(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(f.eng.ID, f.erin.ID, access.Read, true)
		carol, erin, h := f.login("carol"), f.login("erin"), baseHost
		enrolled := time.Date(2026, 3, 3, 9, 12, 0, 0, time.UTC)
		if err := gdb.Exec("INSERT INTO totp_secrets (user_id, secret, last_step, created_at) VALUES (?, ?, ?, ?)", f.alice.ID, "SECRET-TOTP", 0, enrolled).Error; err != nil {
			t.Fatal(err)
		}
		names := map[uuid.UUID]string{}
		for i, name := range []string{"YubiKey 5", "Laptop"} {
			id := uuid.Must(uuid.NewV7())
			names[id] = name
			if err := gdb.Create(&auth.Passkey{ID: id, UserID: f.alice.ID, Name: name, CredentialID: "CRED-" + name, CredentialKey: id.String(),
				PublicKey: []byte("PUBKEY-" + name), CreatedAt: enrolled.AddDate(0, i+1, 0)}).Error; err != nil {
				t.Fatal(err)
			}
		}

		factors := func(cookie string) map[string]any {
			t.Helper()
			o := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, cookie))
			raw, err := json.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"SECRET-TOTP", "CRED-", "PUBKEY-"} {
				if strings.Contains(string(raw), secret) {
					t.Errorf("object carries %q: %s", secret, raw)
				}
			}
			return o["factors"].(map[string]any)
		}

		withDetails := factors(carol)
		if withDetails["totp_enrolled_at"] == nil {
			t.Errorf("carol: no TOTP enrolment time: %v", withDetails)
		}
		list, _ := withDetails["passkey_list"].([]any)
		if len(list) != 2 {
			t.Fatalf("carol: passkey_list %v", withDetails["passkey_list"])
		}
		for _, p := range list {
			item := p.(map[string]any)
			if names[uuid.MustParse(item["id"].(string))] != item["name"] || item["created_at"] == nil {
				t.Errorf("carol: passkey item %v", item)
			}
		}

		counts := factors(erin)
		if _, ok := counts["passkey_list"]; ok {
			t.Errorf("erin sees passkey_list: %v", counts)
		}
		if _, ok := counts["totp_enrolled_at"]; ok {
			t.Errorf("erin sees totp_enrolled_at: %v", counts)
		}
		if want := "map[passkeys:2 passkeys_used_at:<nil> totp:true totp_used_at:<nil>]"; fmt.Sprint(counts) != want {
			t.Errorf("erin's counts: %v, want %s", counts, want)
		}
	})
}

// TestAdminSingleFactorRemoval: DELETE /api/users/{id}/totp and /passkeys/{passkey} need credentials on
// the user, remove exactly the factor named, mail the user, record the removal with the caller as actor,
// and answer 404 for nothing to remove.
func TestAdminSingleFactorRemoval(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		carol, erin := f.login("carol"), f.login("erin")
		h := baseHost
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(f.eng.ID, f.erin.ID, access.Write, true)
		now := time.Now().UTC().Truncate(time.Microsecond)
		if err := gdb.Exec("INSERT INTO totp_secrets (user_id, secret, last_step, created_at) VALUES (?, ?, ?, ?)", f.alice.ID, "x", 0, now).Error; err != nil {
			t.Fatal(err)
		}
		var keep, drop uuid.UUID
		for _, name := range []string{"Keep", "Drop"} {
			id := uuid.Must(uuid.NewV7())
			if name == "Keep" {
				keep = id
			} else {
				drop = id
			}
			if err := gdb.Create(&auth.Passkey{ID: id, UserID: f.alice.ID, Name: name, CredentialID: "cred-" + name, CredentialKey: id.String(),
				PublicKey: []byte{1}, CreatedAt: now}).Error; err != nil {
				t.Fatal(err)
			}
		}
		base := "/api/users/" + f.alice.ID.String()

		if resp := f.req("DELETE", h, base+"/passkeys/"+drop.String(), nil, erin); resp.StatusCode != 403 {
			t.Errorf("write only, passkey: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, base+"/totp", nil, erin); resp.StatusCode != 403 {
			t.Errorf("write only, totp: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, base+"/passkeys/"+uuid.Must(uuid.NewV7()).String(), nil, carol); resp.StatusCode != 404 {
			t.Errorf("unknown passkey: %d", resp.StatusCode)
		}

		n0 := len(f.mail.sent)
		if resp := f.req("DELETE", h, base+"/passkeys/"+drop.String(), nil, carol); resp.StatusCode != 204 {
			t.Fatalf("remove passkey: %d %s", resp.StatusCode, body(resp))
		}
		if len(f.mail.sent) != n0+1 || f.mail.sent[n0].To != f.alice.Email {
			t.Errorf("mail after the passkey: %+v", f.mail.sent[n0:])
		}
		var left []auth.Passkey
		gdb.Where("user_id = ?", f.alice.ID).Find(&left)
		if len(left) != 1 || left[0].ID != keep {
			t.Errorf("passkeys left: %+v", left)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "user.mfa.passkey.remove", f.alice.ID).Take(&ev).Error; err != nil || ev.ActorName != "carol" {
			t.Errorf("passkey event: %+v %v", ev, err)
		}
		if resp := f.req("DELETE", h, base+"/passkeys/"+drop.String(), nil, carol); resp.StatusCode != 404 {
			t.Errorf("again, passkey: %d", resp.StatusCode)
		}

		if resp := f.req("DELETE", h, base+"/totp", nil, carol); resp.StatusCode != 204 {
			t.Fatalf("remove totp: %d %s", resp.StatusCode, body(resp))
		}
		var secrets int64
		gdb.Table("totp_secrets").Where("user_id = ?", f.alice.ID).Count(&secrets)
		if secrets != 0 {
			t.Errorf("totp secrets left: %d", secrets)
		}
		if resp := f.req("DELETE", h, base+"/totp", nil, carol); resp.StatusCode != 404 {
			t.Errorf("again, totp: %d", resp.StatusCode)
		}
		o := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, erin))
		if fmt.Sprint(o["factors"]) != "map[passkeys:1 passkeys_used_at:<nil> totp:false totp_used_at:<nil>]" {
			t.Errorf("factors after: %v", o["factors"])
		}
	})
}
