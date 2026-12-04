package web

import (
	"context"
	"encoding/json"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestPolicyAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		// Both signed in with a second factor: the default's policy, once tightened, governs
		// this API too.
		if err := gdb.Table("sessions").Where("1 = 1").Update("amr", "pwd otp mfa").Error; err != nil {
			t.Fatal(err)
		}
		mk := func(slug string) directory.Client {
			c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
				Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		crm, wiki := mk("crm"), mk("wiki")
		crmPol := "/api/clients/" + crm.ID.String() + "/policy"
		// carol: entries below staff, and write on crm.
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(crm.ID, f.carol.ID, access.Write, false)
		want := func(name string, m map[string]any, js string) {
			t.Helper()
			b, _ := json.Marshal(m)
			if string(b) != js {
				t.Errorf("%s: %s, want %s", name, b, js)
			}
		}

		// Empty.
		want("empty default", jsonOf(t, f.req("GET", h, "/api/policy", nil, admin)),
			`{"overridable":[],"require_mfa":null,"require_passkey":null}`)
		want("empty client", jsonOf(t, f.req("GET", h, crmPol, nil, admin)),
			`{"effective":{"require_mfa":false,"require_passkey":false},"locked":["require_mfa","require_passkey"],"require_mfa":null,"require_passkey":null}`)

		// The default: carol reads, may not patch.
		if resp := f.req("GET", h, "/api/policy", nil, carol); resp.StatusCode != 200 {
			t.Errorf("carol reads the default: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"require_mfa": true}, carol); resp.StatusCode != 403 {
			t.Errorf("carol patches the default: %d", resp.StatusCode)
		}
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"require_mfa": true, "overridable": []string{"require_mfa"}}, admin)
		if resp.StatusCode != 200 {
			t.Fatalf("patch default: %d", resp.StatusCode)
		}
		want("default read", jsonOf(t, resp), `{"overridable":["require_mfa"],"require_mfa":true,"require_passkey":null}`)

		// crm sets off while it may, then the default locks it: worked row 4.
		resp = f.req("PATCH", h, crmPol, map[string]any{"require_mfa": false}, carol)
		want("crm off", jsonOf(t, resp), `{"effective":{"require_mfa":false,"require_passkey":false},"locked":["require_passkey"],"require_mfa":false,"require_passkey":null}`)
		f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{}}, admin)
		want("row 4", jsonOf(t, f.req("GET", h, crmPol, nil, carol)),
			`{"effective":{"require_mfa":true,"require_passkey":false},"locked":["require_mfa","require_passkey"],"require_mfa":false,"require_passkey":null}`)

		// Locked: another value 409, the same value and null pass.
		resp = f.req("PATCH", h, crmPol, map[string]any{"require_mfa": true}, carol)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 409 || code != "locked" || field != "require_mfa" {
			t.Errorf("locked: %d %s %s", resp.StatusCode, code, field)
		}
		if resp := f.req("PATCH", h, crmPol, map[string]any{"require_mfa": false}, carol); resp.StatusCode != 200 {
			t.Errorf("locked no-op: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, crmPol, `{"require_mfa": null}`, carol)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["require_mfa"] != nil {
			t.Errorf("locked null: %d %v", resp.StatusCode, m)
		}

		// Malformed.
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{"require_mfa", "colour"}}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || field != "overridable" {
			t.Errorf("unknown overridable: %d %s %s", resp.StatusCode, code, field)
		}
		if resp := f.req("PATCH", h, "/api/policy", `{"overridable": null}`, admin); resp.StatusCode != 400 {
			t.Errorf("overridable null: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, crmPol, map[string]any{"overridable": []string{}}, admin); resp.StatusCode != 400 {
			t.Errorf("overridable on a client: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, crmPol, map[string]any{"require_mfa": "yes"}, admin); resp.StatusCode != 400 {
			t.Errorf("non-boolean: %d", resp.StatusCode)
		}

		// 404: a user's id, a client carol cannot read.
		if resp := f.req("GET", h, "/api/clients/"+f.alice.ID.String()+"/policy", nil, admin); resp.StatusCode != 404 {
			t.Errorf("user's id: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, "/api/clients/"+wiki.ID.String()+"/policy", map[string]any{"require_mfa": true}, carol); resp.StatusCode != 404 {
			t.Errorf("unreadable client: %d", resp.StatusCode)
		}

		// Audit: carol sets crm's require_passkey.
		f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{"require_passkey"}}, admin)
		if resp := f.req("PATCH", h, crmPol, map[string]any{"require_passkey": true}, carol); resp.StatusCode != 200 {
			t.Fatalf("passkey: %d", resp.StatusCode)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "policy.update", crm.ID).Order("occurred_at DESC, id DESC").First(&ev).Error; err != nil {
			t.Fatal(err)
		}
		if ev.ActorName != "carol" || ev.Detail != `{"changes":{"require_passkey":[null,true]},"client_id":"crm"}` {
			t.Errorf("audit: %s %s", ev.ActorName, ev.Detail)
		}
	})
}
