package oidc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestRevokedGrantEndsAccessTokens: userinfo and introspection refuse a user's access token once its
// grant is gone (code reuse, revocation, sign-out); a token without a grant reference (issued before
// references) and a machine token are judged as before (userinfo-hardening design.md Decisions 2, 3).
func TestRevokedGrantEndsAccessTokens(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		live := func(at string) (info, active bool) {
			t.Helper()
			_, err := f.s.UserInfo(ctx, at)
			if err != nil && err != errToken {
				t.Fatal(err)
			}
			m, ierr := f.s.Introspect(ctx, f.wiki, at)
			if ierr != nil {
				t.Fatal(ierr)
			}
			return err == nil, m != nil
		}

		// Code reuse: the second exchange revokes the grant, and the first access token with it.
		code := f.code(f.wiki, sess, "openid profile")
		first, err := f.exchange(f.wiki, code, verifier)
		if err != nil {
			t.Fatal(err)
		}
		if p := payload(t, first.AccessToken); p["grant_ref"] == nil || p["grant_ref"] == "" {
			t.Fatalf("no grant reference: %v", p)
		}
		if p := payload(t, first.IDToken); p["grant_ref"] != nil {
			t.Errorf("grant reference in the ID token: %v", p)
		}
		// The rotated access token of the same grant carries the same reference.
		other := f.tokens(f.wiki, sess, "openid")
		if info, active := live(first.AccessToken); !info || !active {
			t.Fatalf("fresh token: userinfo %v, introspection %v", info, active)
		}
		if _, err := f.exchange(f.wiki, code, verifier); errCode(err) != "invalid_grant" {
			t.Fatalf("second exchange: %v", err)
		}
		if info, active := live(first.AccessToken); info || active {
			t.Errorf("after code reuse: userinfo %v, introspection %v", info, active)
		}
		// Another grant of the same session and client is untouched.
		if info, active := live(other.AccessToken); !info || !active {
			t.Errorf("other grant: userinfo %v, introspection %v", info, active)
		}

		// Revocation of the refresh token ends its family's access tokens.
		next, err := f.refresh(f.wiki, other.RefreshToken)
		if err != nil {
			t.Fatal(err)
		}
		if payload(t, next.AccessToken)["grant_ref"] != payload(t, other.AccessToken)["grant_ref"] {
			t.Error("refreshed access token names another grant")
		}
		if err := f.s.Revoke(ctx, f.wiki, next.RefreshToken); err != nil {
			t.Fatal(err)
		}
		for _, at := range []string{other.AccessToken, next.AccessToken} {
			if info, active := live(at); info || active {
				t.Errorf("after revocation: userinfo %v, introspection %v", info, active)
			}
		}

		// A token without a reference (issued before the upgrade) is judged as before: its grant
		// gone, it still works until it expires.
		old := f.tokens(f.wiki, sess, "openid")
		cl, err := f.s.verifyAccess(ctx, old.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		cl.GrantRef = ""
		legacy, err := f.s.signToken(ctx, typAccess, cl, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.Revoke(ctx, f.wiki, old.RefreshToken); err != nil {
			t.Fatal(err)
		}
		if info, active := live(legacy); !info || !active {
			t.Errorf("token without reference: userinfo %v, introspection %v", info, active)
		}

		// Sign-out ends the session's grants, and their access tokens at once.
		tr := f.tokens(f.wiki, sess, "openid")
		if err := f.s.EndSession(ctx, f.alice.ID, sess.ID); err != nil {
			t.Fatal(err)
		}
		if info, active := live(tr.AccessToken); info || active {
			t.Errorf("after sign-out: userinfo %v, introspection %v", info, active)
		}

		// An online grant ends with its session however the session ends (X-02): deleted without a
		// sign-out (idle or expired, purged), or ended with the other sessions by a password change.
		_, gone := f.login("")
		tg := f.tokens(f.wiki, gone, "openid")
		if err := gdb.Where("id = ?", gone.ID).Delete(&auth.Session{}).Error; err != nil {
			t.Fatal(err)
		}
		if info, active := live(tg.AccessToken); info || active {
			t.Errorf("session gone: userinfo %v, introspection %v", info, active)
		}
		_, kept := f.login("")
		_, ended := f.login("")
		tk, te := f.tokens(f.wiki, kept, "openid"), f.tokens(f.wiki, ended, "openid")
		if err := f.a.CredentialChanged(gdb, f.alice.ID, &kept.ID); err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := gdb.Model(&grant{}).Where("session_id = ?", ended.ID).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("grants of an ended session after a password change: %d %v", n, err)
		}
		if info, active := live(te.AccessToken); info || active {
			t.Errorf("after a password change: userinfo %v, introspection %v", info, active)
		}
		if info, active := live(tk.AccessToken); !info || !active {
			t.Errorf("the changing session's token: userinfo %v, introspection %v", info, active)
		}

		// A machine token has no grant: introspection keeps reporting it active.
		gts := []string{"authorization_code", "refresh_token", "client_credentials"}
		if _, err := f.dir.UpdateClient(ctx, directory.System, f.wiki.ID, directory.ClientPatch{GrantTypes: &gts}); err != nil {
			t.Fatal(err)
		}
		wiki, _ := f.dir.Client(ctx, f.wiki.ID)
		mt, err := f.s.token(ctx, wiki, url.Values{"grant_type": {"client_credentials"}})
		if err != nil {
			t.Fatal(err)
		}
		if m, err := f.s.Introspect(ctx, wiki, mt.AccessToken); err != nil || m == nil {
			t.Errorf("machine token: %v %v", m, err)
		}
	})
}

// TestUserInfoTokenPlacement: the access token in the header or in a form body, never in the query
// string, never both ways at once (RFC 6750 section 2).
func TestUserInfoTokenPlacement(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		at := f.tokens(f.wiki, sess, "openid profile").AccessToken
		mux := http.NewServeMux()
		f.s.Mount(mux)
		call := func(method, target, body, ctype, auth string) (int, map[string]any) {
			t.Helper()
			r := httptest.NewRequest(method, target, strings.NewReader(body))
			if ctype != "" {
				r.Header.Set("Content-Type", ctype)
			}
			if auth != "" {
				r.Header.Set("Authorization", auth)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			m := map[string]any{}
			_ = json.NewDecoder(w.Body).Decode(&m)
			return w.Code, m
		}
		const form = "application/x-www-form-urlencoded"
		body := url.Values{"access_token": {at}}.Encode()
		for _, tc := range []struct {
			name, method, target, body, ctype, auth string
			status                                  int
			err                                     string
		}{
			{"GET header", "GET", "/oauth2/userinfo", "", "", "Bearer " + at, 200, ""},
			{"POST header", "POST", "/oauth2/userinfo", "", "", "Bearer " + at, 200, ""},
			{"POST body", "POST", "/oauth2/userinfo", body, form, "", 200, ""},
			{"POST body, charset", "POST", "/oauth2/userinfo", body, form + "; charset=UTF-8", "", 200, ""},
			{"both", "POST", "/oauth2/userinfo", body, form, "Bearer " + at, 400, "invalid_request"},
			{"query", "GET", "/oauth2/userinfo?access_token=" + url.QueryEscape(at), "", "", "", 401, ""},
			{"POST query", "POST", "/oauth2/userinfo?access_token=" + url.QueryEscape(at), "", form, "", 401, ""},
			{"body, not a form", "POST", "/oauth2/userinfo", body, "text/plain", "", 401, ""},
			{"body twice", "POST", "/oauth2/userinfo", body + "&" + body, form, "", 400, "invalid_request"},
			{"body too large", "POST", "/oauth2/userinfo", body + "&pad=" + strings.Repeat("a", 100<<10), form, "", 400, "invalid_request"},
			{"nothing", "POST", "/oauth2/userinfo", "", form, "", 401, ""},
		} {
			status, m := call(tc.method, tc.target, tc.body, tc.ctype, tc.auth)
			if status != tc.status || (tc.err != "" && m["error"] != tc.err) || (status == 200 && m["sub"] != f.alice.ID.String()) {
				t.Errorf("%s: %d %v", tc.name, status, m)
			}
		}
	})
}

// TestProfileLocaleUpdatedAt: the profile scope carries locale when the user has one, and
// updated_at always, in userinfo and the ID token; Discovery lists both.
func TestProfileLocaleUpdatedAt(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		_, sess := f.login("")
		u, err := f.dir.User(ctx, f.alice.ID)
		if err != nil {
			t.Fatal(err)
		}
		tr := f.tokens(f.wiki, sess, "openid profile")
		info, err := f.s.UserInfo(ctx, tr.AccessToken)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := info["locale"]; ok || info["updated_at"] != u.UpdatedAt.Unix() {
			t.Errorf("no locale: %v", info)
		}
		if err := f.dir.SetLocale(ctx, f.alice.ID, "de"); err != nil {
			t.Fatal(err)
		}
		tr = f.tokens(f.wiki, sess, "openid profile")
		info, _ = f.s.UserInfo(ctx, tr.AccessToken)
		id := payload(t, tr.IDToken)
		if info["locale"] != "de" || id["locale"] != "de" || id["updated_at"] != float64(u.UpdatedAt.Unix()) {
			t.Errorf("locale: userinfo %v, id token %v", info, id)
		}
		// Without profile, neither.
		info, _ = f.s.UserInfo(ctx, f.tokens(f.wiki, sess, "openid email").AccessToken)
		if _, ok := info["updated_at"]; ok {
			t.Errorf("updated_at without profile: %v", info)
		}
		var d map[string]any
		if err := json.Unmarshal(f.s.discovery, &d); err != nil {
			t.Fatal(err)
		}
		cs, _ := json.Marshal(d["claims_supported"])
		if !strings.Contains(string(cs), `"locale"`) || !strings.Contains(string(cs), `"updated_at"`) {
			t.Errorf("claims_supported: %s", cs)
		}
	})
}
