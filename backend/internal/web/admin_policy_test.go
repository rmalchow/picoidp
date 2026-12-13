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

// signedInAs rewrites the browser's sessions of cookie (name=value), My profile's and the admin
// app's, as if signed in with amr and the factor kinds fs.
func (f *adminFixture) signedInAs(cookie, amr string, fs directory.Factors) {
	f.t.Helper()
	idp, _, _ := strings.Cut(cookie, "; ")
	found := false
	for _, app := range []string{auth.AppProfile, directory.AdminClientID.String()} {
		cur, err := f.a.Session(context.Background(), strings.TrimPrefix(idp, cookieName+"="), app)
		if err != nil {
			f.t.Fatal(err)
		}
		if cur == nil {
			continue
		}
		found = true
		if err := f.gdb.Model(&auth.Session{}).Where("id = ?", cur.Session.ID).Updates(map[string]any{"amr": amr, "factors": fs}).Error; err != nil {
			f.t.Fatal(err)
		}
		// and the admin sessions made from it, which keep the factor kinds of their sign-in
		if err := f.gdb.Table("grants").Where("session_id = ?", cur.Session.ID).Updates(map[string]any{"amr": amr, "factors": fs}).Error; err != nil {
			f.t.Fatal(err)
		}
	}
	if !found {
		f.t.Fatal("no session")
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
		unmeetable := func(name string, body any, field string) {
			t.Helper()
			resp := f.req("PATCH", h, "/api/policy", body, admin)
			if code, fd, msg := errOf(t, resp); resp.StatusCode != 403 || code != "forbidden" || fd != field || msg != "nobody could sign in to the admin app with that setting" {
				t.Errorf("%s: %d %s %s %s", name, resp.StatusCode, code, fd, msg)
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

		// The fixture's setting: no second factor, no method, the admin app's requirement relaxed
		// by the break-glass variable; nothing else set. The enrolment counts.
		start := jsonOf(t, f.req("GET", h, "/api/policy", nil, admin))
		e, _ := start["enrolment"].(map[string]any)
		delete(start, "enrolment")
		want("start", start,
			`{"admin_refuse_mail_fallback":null,"admin_refuse_passkey_alone":null,"admin_require_user_verification":null,"admin_second_factor_methods":null,"allow_signup":null,`+
				`"configured":{"admin_require_second_factor":"IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR"},`+
				`"effective":{"admin_refuse_mail_fallback":false,"admin_refuse_passkey_alone":false,"admin_require_second_factor":false,"admin_require_user_verification":false,"admin_second_factor_methods":[],"allow_signup":false,"mail_fallback":false,"passkey_first_factor":false,"require_approval":false,"second_factor_methods":[],"second_factor_required":false,"second_factor_user_verification":false,"signup_folder_id":null},`+
				`"mail_fallback":false,"passkey_first_factor":null,"refs":{},"require_approval":null,"second_factor_methods":[],"second_factor_required":false,"second_factor_user_verification":null,"signup_clients":[],"signup_folder_id":null}`)
		if e == nil || e["none"].(float64) < 2 || e["totp_only"] != 0.0 || e["passkey_only"] != 0.0 || e["both"] != 0.0 {
			t.Errorf("enrolment: %v", e)
		}

		// carol reads, may not patch, and does not see the counts: they are statistics (X-05).
		if resp := f.req("GET", h, "/api/policy", nil, carol); resp.StatusCode != 200 {
			t.Errorf("carol reads: %d", resp.StatusCode)
		} else if p := jsonOf(t, resp); p["enrolment"] != nil {
			t.Errorf("carol sees the enrolment counts: %v", p["enrolment"])
		}
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"allow_signup": true}, carol); resp.StatusCode != 403 {
			t.Errorf("carol patches: %d", resp.StatusCode)
		}

		// The break-glass field: configuration alone sets it.
		resp := f.req("PATCH", h, "/api/policy", map[string]any{"admin_require_second_factor": true}, admin)
		if code, fd, msg := errOf(t, resp); resp.StatusCode != 409 || code != "configured" || fd != "admin_require_second_factor" || msg != "set only by configuration" {
			t.Errorf("break-glass written: %d %s %s %s", resp.StatusCode, code, fd, msg)
		}

		// A setting the caller's own admin session would not meet: refused, nothing changed.
		before := len(events())
		forbidden("above the password", map[string]any{"second_factor_required": true, "second_factor_methods": []string{"totp", "passkey"}}, "second_factor_methods")
		unmeetable("required, no method", map[string]any{"second_factor_required": true}, "second_factor_required")
		if n := len(events()); n != before {
			t.Errorf("refused write recorded %d events", n-before)
		}
		// Signed in with an authenticator code: a setting with the authenticator app passes, one
		// without it does not.
		f.signedInAs(admin, "pwd otp mfa", "password totp")
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"second_factor_required": true, "second_factor_methods": []string{"passkey", "totp"}}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(m["second_factor_methods"], "totp", "passkey") ||
			!sameList(m["effective"].(map[string]any)["second_factor_methods"], "totp", "passkey") {
			t.Errorf("second factor: %d %v", resp.StatusCode, m)
		}
		evs := events()
		if e := evs[len(evs)-1]; e.ActorName != "admin" ||
			e.Detail != `{"changes":{"second_factor_methods":[[],["totp","passkey"]],"second_factor_required":[false,true]},"policy":"default"}` {
			t.Errorf("audit: %s %s", e.ActorName, e.Detail)
		}
		forbidden("without the caller's method", map[string]any{"second_factor_methods": []string{"passkey"}}, "second_factor_methods")
		// With the break-glass set, the admin app would accept the password alone, but the API never
		// leaves a requirement the next start without the variable would refuse.
		unmeetable("nothing left once the break-glass goes", map[string]any{"second_factor_required": false, "second_factor_methods": []string{}}, "second_factor_methods")
		unmeetable("admin app disjoint", map[string]any{"second_factor_methods": []string{"totp"}, "admin_second_factor_methods": []string{"passkey"}}, "second_factor_methods")
		forbidden("admin app without the caller's method", map[string]any{"admin_second_factor_methods": []string{"passkey"}}, "admin_second_factor_methods")

		// carol, with the password alone, is no caller any more, and My profile, which follows
		// the server's setting, asks her to sign in again.
		if resp := f.req("GET", h, "/api/policy", nil, carol); resp.StatusCode != 401 {
			t.Errorf("carol short of the setting: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/me", nil, carol); resp.StatusCode != 401 {
			t.Errorf("carol's profile: %d", resp.StatusCode)
		}

		// Passkey sign-in on; from a passkey alone it may not be switched off, nor a passkey alone
		// refused by the admin app, though that sign-in meets any methods.
		if resp := f.req("PATCH", h, "/api/policy", map[string]any{"passkey_first_factor": true}, admin); resp.StatusCode != 200 {
			t.Errorf("passkey sign-in on: %d", resp.StatusCode)
		}
		f.signedInAs(admin, "hwk mfa", "passkey_alone")
		forbidden("off from a passkey alone", map[string]any{"passkey_first_factor": false}, "passkey_first_factor")
		forbidden("refused by the admin app", map[string]any{"admin_refuse_passkey_alone": true}, "admin_refuse_passkey_alone")
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"second_factor_methods": []string{"passkey"}}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(m["second_factor_methods"], "passkey") || m["passkey_first_factor"] != true {
			t.Errorf("only passkey from a passkey alone: %d %v", resp.StatusCode, m)
		}
		// With the password and a passkey with user verification: switched off, the built-ins
		// back; the admin app tightened to it.
		f.signedInAs(admin, "pwd hwk mfa", "password passkey passkey_uv")
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"passkey_first_factor": false, "second_factor_methods": nil}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["passkey_first_factor"] != false || m["second_factor_methods"] != nil ||
			!sameList(m["effective"].(map[string]any)["second_factor_methods"], "totp", "passkey") {
			t.Errorf("off with the password: %d %v", resp.StatusCode, m)
		}
		resp = f.req("PATCH", h, "/api/policy", map[string]any{"admin_second_factor_methods": []string{"passkey"}, "admin_require_user_verification": true}, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(m["admin_second_factor_methods"], "passkey") || m["admin_require_user_verification"] != true {
			t.Errorf("admin app tightened: %d %v", resp.StatusCode, m)
		}

		// Malformed: an unknown method, mail, one named twice, other types, the removed fields.
		for _, c := range []struct {
			body  map[string]any
			field string
		}{
			{map[string]any{"second_factor_methods": []string{"sms"}}, "second_factor_methods"},
			{map[string]any{"second_factor_methods": []string{"mail"}}, "second_factor_methods"},
			{map[string]any{"second_factor_methods": []string{"totp", "totp"}}, "second_factor_methods"},
			{map[string]any{"admin_second_factor_methods": []string{"mail"}}, "admin_second_factor_methods"},
		} {
			resp = f.req("PATCH", h, "/api/policy", c.body, admin)
			if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != c.field {
				t.Errorf("%v: %d %s %s", c.body, resp.StatusCode, code, field)
			}
		}
		for _, body := range []string{`{"second_factor_methods": "totp"}`, `{"passkey_first_factor": "yes"}`, `{"second_factors": ["totp"]}`,
			`{"passkey_sign_in": true}`, `{"require_mfa": true}`, `{"overridable": []}`, `{"sign_in": "password"}`} {
			if resp := f.req("PATCH", h, "/api/policy", body, admin); resp.StatusCode != 400 {
				t.Errorf("%s: %d", body, resp.StatusCode)
			}
		}

		// No client has a sign-in setting of its own.
		crm, _, err := f.dir.CreateClient(context.Background(), f.root, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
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
			c, _, err := f.dir.CreateClient(ctx, f.root, directory.RootID, directory.ClientInput{ImplicitConsent: implicitConsent,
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
		if err := gdb.Exec("INSERT INTO client_principals (client_id, principal_id, created_at) VALUES (?, ?, ?)",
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
