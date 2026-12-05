package web

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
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
			`{"allow_signup":null,"configured":{},"effective":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":false,"require_passkey":false,"signup_folder_id":null},"overridable":[],"passkey_key":null,"passkey_key_uv":null,"passkey_synced":null,"passkey_synced_uv":null,"refs":{},"require_approval":null,"require_mfa":null,"require_passkey":null,"signup_clients":[],"signup_folder_id":null}`)
		want("empty client", jsonOf(t, f.req("GET", h, crmPol, nil, admin)),
			`{"allow_signup":null,"configured":{},"default":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":false,"require_passkey":false,"signup_folder_id":null},"effective":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":false,"require_passkey":false,"signup_folder_id":null},"locked":["require_mfa","require_passkey","passkey_key_uv","passkey_key","passkey_synced_uv","passkey_synced","allow_signup","require_approval","signup_folder_id"],"passkey_key":null,"passkey_key_uv":null,"passkey_synced":null,"passkey_synced_uv":null,"refs":{},"require_approval":null,"require_mfa":null,"require_passkey":null,"signup_admitted":null,"signup_clients":[],"signup_folder_id":null}`)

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
		want("default read", jsonOf(t, resp), `{"allow_signup":null,"configured":{},"effective":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":true,"require_passkey":false,"signup_folder_id":null},"overridable":["require_mfa"],"passkey_key":null,"passkey_key_uv":null,"passkey_synced":null,"passkey_synced_uv":null,"refs":{},"require_approval":null,"require_mfa":true,"require_passkey":null,"signup_clients":[],"signup_folder_id":null}`)

		// crm sets off while it may, then the default locks it: worked row 4.
		resp = f.req("PATCH", h, crmPol, map[string]any{"require_mfa": false}, carol)
		want("crm off", jsonOf(t, resp), `{"allow_signup":null,"configured":{},"default":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":true,"require_passkey":false,"signup_folder_id":null},"effective":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":false,"require_passkey":false,"signup_folder_id":null},"locked":["require_passkey","passkey_key_uv","passkey_key","passkey_synced_uv","passkey_synced","allow_signup","require_approval","signup_folder_id"],"passkey_key":null,"passkey_key_uv":null,"passkey_synced":null,"passkey_synced_uv":null,"refs":{},"require_approval":null,"require_mfa":false,"require_passkey":null,"signup_admitted":null,"signup_clients":[],"signup_folder_id":null}`)
		f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{}}, admin)
		want("row 4", jsonOf(t, f.req("GET", h, crmPol, nil, carol)),
			`{"allow_signup":null,"configured":{},"default":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":true,"require_passkey":false,"signup_folder_id":null},"effective":{"allow_signup":false,"passkey_key":"second-factor","passkey_key_uv":"sign-in","passkey_synced":"second-factor","passkey_synced_uv":"sign-in","require_approval":false,"require_mfa":true,"require_passkey":false,"signup_folder_id":null},"locked":["require_mfa","require_passkey","passkey_key_uv","passkey_key","passkey_synced_uv","passkey_synced","allow_signup","require_approval","signup_folder_id"],"passkey_key":null,"passkey_key_uv":null,"passkey_synced":null,"passkey_synced_uv":null,"refs":{},"require_approval":null,"require_mfa":false,"require_passkey":null,"signup_admitted":null,"signup_clients":[],"signup_folder_id":null}`)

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

func TestPolicySignupAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		mk := func(slug string, principals ...uuid.UUID) directory.Client {
			c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
				Slug: slug, Name: slug, GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://" + slug + ".example.org/cb"}})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range principals {
				if err := f.dir.AddClientPrincipal(ctx, f.root, c.ID, p); err != nil {
					t.Fatal(err)
				}
			}
			return c
		}
		signups, err := f.dir.CreateFolder(ctx, f.root, f.staff.ID, "signups")
		if err != nil {
			t.Fatal(err)
		}
		wiki := mk("wiki", f.staff.ID) // a folder above signups
		crm := mk("crm", f.wiki.ID)    // only a group
		crmPol := "/api/clients/" + crm.ID.String() + "/policy"
		wikiPol := "/api/clients/" + wiki.ID.String() + "/policy"
		f.grant(crm.ID, f.carol.ID, access.Write, false)
		f.grant(f.apps.ID, f.carol.ID, access.Create, false)

		// The default: the three fields set, the folder named in refs, wiki admitting.
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"allow_signup": true, "require_approval": true,
			"signup_folder_id": signups.ID, "overridable": directory.PolicyFields}, admin)
		m := jsonOf(t, resp)
		refs, _ := m["refs"].(map[string]any)
		ref, _ := refs[signups.ID.String()].(map[string]any)
		clients, _ := m["signup_clients"].([]any)
		if resp.StatusCode != 200 || m["allow_signup"] != true || m["require_approval"] != true || m["signup_folder_id"] != signups.ID.String() ||
			ref["kind"] != "folder" || ref["name"] != "signups" || len(clients) != 1 || clients[0].(map[string]any)["id"] != wiki.ID.String() {
			t.Fatalf("default: %d %v", resp.StatusCode, m)
		}
		if m := jsonOf(t, f.req("GET", h, wikiPol, nil, admin)); m["signup_admitted"] != true || m["effective"].(map[string]any)["signup_folder_id"] != signups.ID.String() {
			t.Errorf("wiki: %v", m)
		}
		if m := jsonOf(t, f.req("GET", h, crmPol, nil, admin)); m["signup_admitted"] != false {
			t.Errorf("crm: %v", m)
		}

		// carol on crm: create needed on the folder named; a user's id and a missing id alike.
		for _, id := range []uuid.UUID{f.staff.ID, f.alice.ID, uuid.Must(uuid.NewV7())} {
			resp := f.req("PATCH", h, crmPol, map[string]any{"signup_folder_id": id}, carol)
			if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "signup_folder_id" {
				t.Errorf("%s: %d %s %s", id, resp.StatusCode, code, field)
			}
		}
		resp = f.req("PATCH", h, crmPol, map[string]any{"allow_signup": false, "signup_folder_id": f.apps.ID}, carol)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["allow_signup"] != false || m["signup_folder_id"] != f.apps.ID.String() ||
			m["signup_admitted"] != false || m["refs"].(map[string]any)[f.apps.ID.String()] == nil {
			t.Errorf("crm own: %d %v", resp.StatusCode, m)
		}
		// Locked sign-up field: 409.
		f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{}}, admin)
		resp = f.req("PATCH", h, crmPol, map[string]any{"allow_signup": true}, carol)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 409 || code != "locked" || field != "allow_signup" {
			t.Errorf("locked: %d %s %s", resp.StatusCode, code, field)
		}
		// idp-admin never listed.
		if err := gdb.Exec("INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at) VALUES (?, ?, 'folder', ?)",
			directory.AdminClientID, directory.RootID, time.Now().UTC()).Error; err != nil {
			t.Fatal(err)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/policy", nil, admin)); len(m["signup_clients"].([]any)) != 1 {
			t.Errorf("idp-admin listed: %v", m["signup_clients"])
		}
		// Deleted folder: the id without a ref, no clients, admitted null.
		if err := f.dir.DeleteFolder(ctx, f.root, signups.ID); err != nil {
			t.Fatal(err)
		}
		m = jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		if m["signup_folder_id"] != signups.ID.String() || len(m["refs"].(map[string]any)) != 0 || len(m["signup_clients"].([]any)) != 0 {
			t.Errorf("deleted folder: %v", m)
		}
		if m := jsonOf(t, f.req("GET", h, wikiPol, nil, admin)); m["signup_admitted"] != nil {
			t.Errorf("wiki after deletion: %v", m)
		}
	})
}

// TestPolicyAdminPasskeyUses is passkey-matrix design.md Decision 12: the four fields with their
// effective values, the default's built-ins included, an override and an unknown use.
func TestPolicyAdminPasskeyUses(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin := f.login("admin")
		hr, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{
			Slug: "hr", Name: "HR", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://hr.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		hrPol := "/api/clients/" + hr.ID.String() + "/policy"

		m := jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		eff := m["effective"].(map[string]any)
		if m["passkey_key"] != nil || eff["passkey_key"] != "second-factor" || eff["passkey_key_uv"] != "sign-in" {
			t.Errorf("built-ins: %v", m)
		}
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"passkey_key": "always"}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "passkey_key" {
			t.Errorf("unknown use: %d %s %s", resp.StatusCode, code, field)
		}
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"overridable": []string{"passkey_synced_uv"}}, admin); resp.StatusCode != 200 {
			t.Fatalf("overridable: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, hrPol, map[string]any{"passkey_synced_uv": "second-factor"}, admin)
		m = jsonOf(t, resp)
		eff = m["effective"].(map[string]any)
		if resp.StatusCode != 200 || m["passkey_synced_uv"] != "second-factor" || eff["passkey_synced_uv"] != "second-factor" ||
			eff["passkey_synced"] != "second-factor" {
			t.Errorf("hr: %d %v", resp.StatusCode, m)
		}
		var evs []directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "policy.update", hr.ID).Find(&evs).Error; err != nil || len(evs) != 1 ||
			evs[0].Detail != `{"changes":{"passkey_synced_uv":[null,"second-factor"]},"client_id":"hr"}` {
			t.Errorf("event: %+v %v", evs, err)
		}
		resp = f.req("PATCH", h, hrPol, map[string]any{"passkey_key": "sign-in"}, admin)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 409 || field != "passkey_key" {
			t.Errorf("locked: %d %s %s", resp.StatusCode, code, field)
		}
	})
}
