package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// TestNothingToOfferPage: no method, the mail fallback on but refused by wiki, which requires a
// second factor: bob's password ends at the "can't sign in" page, with no session and no flow.
func TestNothingToOfferPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		setSecondFactors(t, f.dir, "mail")
		on := true
		if _, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{RequireSecondFactor: &on, RefuseMailFallback: &on}); err != nil {
			t.Fatal(err)
		}
		ret := authorizeURL()
		resp := f.do(t, "POST", "/login", "", url.Values{"login": {"bob"}, "password": {testPassword}, "return": {ret}})
		loc := resp.Header.Get("Location")
		if resp.StatusCode != 303 || loc != "/login/unavailable?return="+url.QueryEscape(ret) || sessionCookie(resp) != "" {
			t.Fatalf("password: %d %q", resp.StatusCode, loc)
		}
		if c := cookieOf(resp, signInCookie); c == nil || c.MaxAge >= 0 {
			t.Error("flow cookie not cleared")
		}
		resp = f.do(t, "GET", loc, "", nil)
		if b := body(resp); resp.StatusCode != http.StatusForbidden || !strings.Contains(b, "Can&#39;t sign in to Team wiki") ||
			!strings.Contains(b, `href="/login?return=%2foauth2%2fauthorize`) {
			t.Errorf("page: %d %s", resp.StatusCode, b)
		}
		var n int64
		gdb.Table("sessions").Where("user_id = ?", f.users["bob"].ID).Count(&n)
		if n != 0 {
			t.Errorf("%d sessions", n)
		}
	})
}

// TestRequirementOf: the requirement of a return target, as the sign-in flow judges it.
func TestRequirementOf(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newOIDCFixture(t, gdb)
		ctx := context.Background()
		h := &handler{dir: f.dir}
		setSecondFactors(t, f.dir, "totp", "passkey")
		off := false
		setPolicy(t, f.dir, directory.PolicyPatch{SecondFactorRequired: directory.Change[bool]{Set: true, Value: &off}})
		passkey := []string{"passkey"}
		if _, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{SecondFactorMethods: &passkey}); err != nil {
			t.Fatal(err)
		}
		req := func(ret string) directory.Requirement {
			t.Helper()
			r, err := h.requirementOf(ctx, ret)
			if err != nil {
				t.Fatal(err)
			}
			return r
		}
		if r := req("/profile/"); r.SecondFactor || len(r.Methods) != 2 {
			t.Errorf("profile: %+v", r)
		}
		if r := req("/oauth2/authorize?client_id=" + oidc.AdminClientSlug); !r.SecondFactor {
			t.Errorf("admin client: %+v", r)
		}
		if r := req("/oauth2/authorize?client_id=wiki"); r.SecondFactor || !slices.Equal(r.Methods, passkey) {
			t.Errorf("wiki: %+v", r)
		}
		if r := req("/oauth2/authorize?client_id=wiki&acr_values=mfa"); !r.SecondFactor {
			t.Errorf("wiki with mfa: %+v", r)
		}
		if r := req("/oauth2/authorize?client_id=nobody"); r.SecondFactor || len(r.Methods) != 2 {
			t.Errorf("unknown client: %+v", r)
		}
	})
}

// TestClientRequirementAdmin: the client's requirement fields, their refusal, and the server's
// requirement in every client answer, whatever the caller may read of the setting.
func TestClientRequirementAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		f.grant(f.apps.ID, f.carol.ID, access.Read, true)
		setSecondFactors(t, f.dir, "totp", "passkey")
		f.signedInAs(admin, "pwd otp mfa", "password totp")
		f.signedInAs(carol, "pwd otp mfa", "password totp")

		resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", map[string]any{
			"client_id": "gitlab", "display_name": "GitLab", "grant_types": []string{"authorization_code"},
			"redirect_uris": []string{"https://gitlab.example.org/cb"}, "require_second_factor": true}, admin)
		c := jsonOf(t, resp)
		if resp.StatusCode != 201 || c["require_second_factor"] != true || !sameList(c["second_factor_methods"]) || c["refuse_mail_fallback"] != false {
			t.Fatalf("create: %d %v", resp.StatusCode, c)
		}
		obj := "/api/objects/" + c["id"].(string)
		resp = f.req("PATCH", h, obj, map[string]any{"second_factor_methods": []string{"passkey"}, "require_user_verification": true}, admin)
		if c := jsonOf(t, resp); resp.StatusCode != 200 || !sameList(c["second_factor_methods"], "passkey") || c["require_user_verification"] != true {
			t.Errorf("patch: %d %v", resp.StatusCode, c)
		}
		// A method the server does not offer, or none of the two.
		setSecondFactors(t, f.dir, "totp")
		for _, ms := range [][]string{{"totp", "passkey"}, {"mail"}, {"totp", "totp"}} {
			resp = f.req("PATCH", h, obj, map[string]any{"second_factor_methods": ms}, admin)
			if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || code != "invalid" || field != "second_factor_methods" {
				t.Errorf("%v: %d %s %s", ms, resp.StatusCode, code, field)
			}
		}
		// carol, holding read on apps only, reads the server's requirement in the client's answer.
		resp = f.req("GET", h, obj, nil, carol)
		got := jsonOf(t, resp)
		sr, _ := got["server_requirement"].(map[string]any)
		if resp.StatusCode != 200 || sr["second_factor_required"] != true || !sameList(sr["second_factor_methods"], "totp") || sr["mail_fallback"] != false ||
			!sameList(got["second_factor_methods"], "passkey") {
			t.Errorf("carol's answer: %d %v", resp.StatusCode, got)
		}
	})
}
