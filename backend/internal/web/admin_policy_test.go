package web

import (
	"context"
	"encoding/json"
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

// signedInAs rewrites the session of cookie (name=value) as if signed in with amr and the factor
// kinds fs.
func (f *adminFixture) signedInAs(cookie, amr string, fs directory.Factors) {
	f.t.Helper()
	idp, _, _ := strings.Cut(cookie, "; ")
	cur, err := f.a.Session(context.Background(), strings.TrimPrefix(idp, cookieName+"="))
	if err != nil || cur == nil {
		f.t.Fatal("no session", err)
	}
	if err := f.gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Updates(map[string]any{"amr": amr, "factors": fs}).Error; err != nil {
		f.t.Fatal(err)
	}
	// and the admin sessions made from it, which keep the factor kinds of their sign-in
	if err := f.gdb.Table("grants").Where("session_id = ?", cur.Session.ID).Updates(map[string]any{"amr": amr, "factors": fs}).Error; err != nil {
		f.t.Fatal(err)
	}
}

func TestPolicyAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		want := func(name string, m map[string]any, js string) {
			t.Helper()
			b, _ := json.Marshal(m)
			if string(b) != js {
				t.Errorf("%s: %s, want %s", name, b, js)
			}
		}
		forbidden := func(name string, body any, field string) {
			t.Helper()
			resp := f.req("PATCH", h, "/api/policy", body, admin)
			if code, fd, msg := errOf(t, resp); resp.StatusCode != 403 || code != "forbidden" || fd != field || msg != "sign in with what that setting accepts first" {
				t.Errorf("%s: %d %s %s %s", name, resp.StatusCode, code, fd, msg)
			}
		}
		events := func() []directory.AuditEvent {
			var evs []directory.AuditEvent
			if err := gdb.Where("action = ?", "policy.update").Order("occurred_at, id").Find(&evs).Error; err != nil {
				t.Fatal(err)
			}
			return evs
		}

		// The fixture's setting: no second factor; nothing else set. The enrolment counts.
		start := jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		e, _ := start["enrolment"].(map[string]any)
		delete(start, "enrolment")
		want("start", start,
			`{"allow_signup":null,"configured":{},"effective":{"allow_signup":false,"passkey_sign_in":false,"require_approval":false,"second_factors":[],"signup_folder_id":null},"passkey_sign_in":null,"refs":{},"require_approval":null,"second_factors":[],"signup_clients":[],"signup_folder_id":null}`)
		if e == nil || e["none"].(float64) < 2 || e["totp_only"] != 0.0 || e["passkey_only"] != 0.0 || e["both"] != 0.0 {
			t.Errorf("enrolment: %v", e)
		}

		// carol reads, may not patch.
		if resp := f.req("GET", h, "/api/policy", nil, carol); resp.StatusCode != 200 {
			t.Errorf("carol reads: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"allow_signup": true}, carol); resp.StatusCode != 403 {
			t.Errorf("carol patches: %d", resp.StatusCode)
		}

		// A setting the caller's own sign-in would not meet: refused, nothing changed.
		before := len(events())
		forbidden("above the password", map[string]any{"second_factors": []string{"totp", "passkey"}}, "second_factors")
		if n := len(events()); n != before {
			t.Errorf("refused write recorded %d events", n-before)
		}
		// Signed in with an authenticator code: a setting with the authenticator app passes, one
		// without it does not.
		f.signedInAs(admin, "pwd otp mfa", "password totp")
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"second_factors": []string{"passkey", "totp"}}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(m["second_factors"], "totp", "passkey") ||
			!sameList(m["effective"].(map[string]any)["second_factors"], "totp", "passkey") {
			t.Errorf("second factor: %d %v", resp.StatusCode, m)
		}
		evs := events()
		if e := evs[len(evs)-1]; e.ActorName != "admin" || e.Detail != `{"changes":{"second_factors":[[],["totp","passkey"]]},"policy":"default"}` {
			t.Errorf("audit: %s %s", e.ActorName, e.Detail)
		}
		forbidden("without the caller's method", map[string]any{"second_factors": []string{"passkey"}}, "second_factors")

		// carol, with the password alone, is no caller any more; the profile still takes her
		// session.
		if resp := f.req("GET", h, "/api/policy", nil, carol); resp.StatusCode != 401 {
			t.Errorf("carol short of the setting: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/me", nil, carol); resp.StatusCode != 200 {
			t.Errorf("carol's profile: %d", resp.StatusCode)
		}

		// Passkey sign-in on; from a passkey alone it may not be switched off, though that sign-in
		// meets any switches.
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"passkey_sign_in": true}, admin); resp.StatusCode != 200 {
			t.Errorf("passkey sign-in on: %d", resp.StatusCode)
		}
		f.signedInAs(admin, "hwk mfa", "passkey_alone")
		forbidden("off from a passkey alone", map[string]any{"passkey_sign_in": false}, "passkey_sign_in")
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"second_factors": []string{"passkey"}}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(m["second_factors"], "passkey") || m["passkey_sign_in"] != true {
			t.Errorf("only passkey from a passkey alone: %d %v", resp.StatusCode, m)
		}
		// With the password and a passkey: switched off, the built-ins back.
		f.signedInAs(admin, "pwd hwk mfa", "password passkey")
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"passkey_sign_in": false, "second_factors": nil}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["passkey_sign_in"] != false || m["second_factors"] != nil ||
			!sameList(m["effective"].(map[string]any)["second_factors"], "totp", "passkey") {
			t.Errorf("off with the password: %d %v", resp.StatusCode, m)
		}

		// Malformed: an unknown method, one named twice, other types, the removed fields.
		for _, body := range []any{map[string]any{"second_factors": []string{"sms"}}, map[string]any{"second_factors": []string{"mail", "mail"}}} {
			resp = f.req("PATCH", h, "/api/policy", body, admin)
			if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "second_factors" {
				t.Errorf("%v: %d %s %s", body, resp.StatusCode, code, field)
			}
		}
		for _, body := range []string{`{"second_factors": "totp"}`, `{"passkey_sign_in": "yes"}`, `{"require_mfa": true}`, `{"overridable": []}`, `{"sign_in": "password"}`} {
			if resp := f.req("PATCH", h, "/api/policy", body, admin); resp.StatusCode != 400 {
				t.Errorf("%s: %d", body, resp.StatusCode)
			}
		}

		// No client has a sign-in setting of its own.
		crm, _, err := f.dir.CreateClient(context.Background(), f.root, directory.RootID, directory.ClientInput{
			Slug: "crm", Name: "crm", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		if resp := f.req("GET", h, "/api/clients/"+crm.ID.String()+"/policy", nil, admin); resp.StatusCode != 404 {
			t.Errorf("client policy: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, "/api/clients/"+crm.ID.String()+"/policy", map[string]any{"allow_signup": true}, admin); resp.StatusCode != 404 {
			t.Errorf("client policy patch: %d", resp.StatusCode)
		}
	})
}

func TestPolicySignupAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin := f.login("admin")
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
		mk("crm", f.wiki.ID)           // only a group

		// The three fields set, the folder named in refs, wiki admitting.
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"allow_signup": true, "require_approval": true, "signup_folder_id": signups.ID}, admin)
		m := jsonOf(t, resp)
		refs, _ := m["refs"].(map[string]any)
		ref, _ := refs[signups.ID.String()].(map[string]any)
		clients, _ := m["signup_clients"].([]any)
		eff, _ := m["effective"].(map[string]any)
		if resp.StatusCode != 200 || m["allow_signup"] != true || m["require_approval"] != true || m["signup_folder_id"] != signups.ID.String() ||
			eff["allow_signup"] != true || eff["signup_folder_id"] != signups.ID.String() ||
			ref["kind"] != "folder" || ref["name"] != "signups" || len(clients) != 1 || clients[0].(map[string]any)["id"] != wiki.ID.String() {
			t.Fatalf("set: %d %v", resp.StatusCode, m)
		}

		// Not a folder one may create users in: a user's id and a missing id alike.
		for _, id := range []uuid.UUID{f.alice.ID, uuid.Must(uuid.NewV7())} {
			resp := f.req("PATCH", h, "/api/policy", map[string]any{"signup_folder_id": id}, admin)
			if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "signup_folder_id" {
				t.Errorf("%s: %d %s %s", id, resp.StatusCode, code, field)
			}
		}
		// idp-admin never listed.
		if err := gdb.Exec("INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at) VALUES (?, ?, 'folder', ?)",
			directory.AdminClientID, directory.RootID, time.Now().UTC()).Error; err != nil {
			t.Fatal(err)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/policy", nil, admin)); len(m["signup_clients"].([]any)) != 1 {
			t.Errorf("idp-admin listed: %v", m["signup_clients"])
		}
		// Deleted folder: the id without a ref, no clients.
		if err := f.dir.DeleteFolder(ctx, f.root, signups.ID); err != nil {
			t.Fatal(err)
		}
		m = jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		if m["signup_folder_id"] != signups.ID.String() || len(m["refs"].(map[string]any)) != 0 || len(m["signup_clients"].([]any)) != 0 {
			t.Errorf("deleted folder: %v", m)
		}
	})
}

// sameList reports a JSON list holding exactly want, in order.
func sameList(v any, want ...string) bool {
	l, ok := v.([]any)
	if !ok || len(l) != len(want) {
		return false
	}
	for i, w := range want {
		if l[i] != w {
			return false
		}
	}
	return true
}
