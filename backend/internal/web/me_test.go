package web

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
)

// call sends one API request with a body of content type ctype ("" for none).
func (s *site) call(t *testing.T, method, target, cookie, ctype string, body []byte, hdr ...string) *http.Response {
	t.Helper()
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	return w.Result()
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	var v T
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestMe(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		log := slog.New(slog.DiscardHandler)
		dir := directory.New(gdb, log)
		acl := access.New(gdb, dir)
		hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
		a := auth.New(gdb, dir, hasher, &recorder{},
			auth.Config{BaseURL: "https://www.idp.acmealias.org", IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
		if _, err := dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
			t.Fatal(err)
		}
		admin, _ := dir.UserByLogin(ctx, "admin")
		s := &site{mux: http.NewServeMux()}
		Mount(Deps{Auth: a, Dir: dir, Access: acl, OIDC: oidc.New(gdb, dir, a, testKeys, testIssuer, "", log), Log: log, Profile: testApp}).Base(s.mux)
		setRequired(t, dir, false) // My profile follows the server's setting; these sign in with the password alone

		pw := "correct horse battery"
		hash, _ := hasher.Hash(ctx, pw)
		users := map[string]directory.User{}
		for _, name := range []string{"alice", "bob"} {
			u, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
			if err != nil {
				t.Fatal(err)
			}
			if err := ready(gdb, hash, "id = ?", u.ID); err != nil {
				t.Fatal(err)
			}
			users[name] = u
		}
		login := func(name string) string {
			c := sessionCookie(s.do(t, "POST", "/login", "", url.Values{"login": {name}, "password": {pw}}))
			if c == "" {
				t.Fatalf("%s not signed in", name)
			}
			return c
		}
		alice, aliceOther, bob := login("alice"), login("alice"), login("bob")
		const js = "application/json"

		if resp := s.call(t, "GET", "/api/me", "", "", nil); resp.StatusCode != 401 || decodeBody[apiErr](t, resp).Error != "unauthenticated" {
			t.Errorf("no session: %d", resp.StatusCode)
		}

		// Own names: no grant needed; the whole form sent back with only the name changed is fine.
		resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"username":"alice","email":"alice@example.org","display_name":"Alice Smith"}`))
		p := decodeBody[profileOut](t, resp)
		if resp.StatusCode != 200 || p.DisplayName != "Alice Smith" || p.AvatarURL != nil || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("own name: %d %+v", resp.StatusCode, p)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "user.update", users["alice"].ID).Take(&ev).Error; err != nil || ev.ActorName != "alice" {
			t.Errorf("update event: %+v %v", ev, err)
		}
		// Name and email without write: 403, nothing changes.
		resp = s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"display_name":"A","email":"a@example.org"}`))
		if resp.StatusCode != 403 {
			t.Errorf("email without write: %d", resp.StatusCode)
		}
		if u, _ := dir.User(ctx, users["alice"].ID); u.DisplayName != "Alice Smith" || u.DisplayNameKey != "alice smith" || u.Email != "alice@example.org" {
			t.Errorf("changed anyway: %+v", u)
		}
		if resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"display_name":"X"}`), "Sec-Fetch-Site", "cross-site"); resp.StatusCode != 403 {
			t.Errorf("cross-site patch: %d", resp.StatusCode)
		}
		if resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"displayname":"X"}`)); resp.StatusCode != 400 {
			t.Errorf("unknown field: %d", resp.StatusCode)
		}
		// Whether the email is verified: returned, never settable here.
		if p := decodeBody[profileOut](t, s.call(t, "GET", "/api/me", alice, "", nil)); !p.EmailVerified {
			t.Errorf("verified alice: %+v", p)
		}
		if err := gdb.Table("directory_objects").Where("id = ?", users["bob"].ID).Update("email_verified", false).Error; err != nil {
			t.Fatal(err)
		}
		if p := decodeBody[profileOut](t, s.call(t, "GET", "/api/me", bob, "", nil)); p.EmailVerified {
			t.Errorf("unverified bob: %+v", p)
		}
		if resp := s.call(t, "PATCH", "/api/me", bob, js, []byte(`{"email_verified":true}`)); resp.StatusCode != 400 {
			t.Errorf("patch email_verified: %d", resp.StatusCode)
		}
		if u, _ := dir.User(ctx, users["bob"].ID); u.EmailVerified {
			t.Error("verified through /api/me")
		}
		// With write on herself (and no admin), neither the username nor the email is editable here: the email
		// is refused naming the field, also when it differs only in case.

		if _, err := acl.Grant(ctx, directory.Actor{ID: admin.ID, Name: "admin"}, users["alice"].ID, users["alice"].ID, access.Write, false); err != nil {
			t.Fatal(err)
		}
		p = decodeBody[profileOut](t, s.call(t, "GET", "/api/me", alice, "", nil))
		if slices.Contains(p.Editable, "username") || slices.Contains(p.Editable, "email") {
			t.Errorf("editable with write: %v", p.Editable)
		}
		updates := func() (n int64) {
			gdb.Model(&directory.AuditEvent{}).Where("action = ? AND target_id = ?", "user.update", users["alice"].ID).Count(&n)
			return n
		}
		before := updates()
		for _, email := range []string{"alice.smith@example.org", "Alice@Example.org"} {
			resp = s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"email":"`+email+`"}`))
			if e := decodeBody[apiErr](t, resp); resp.StatusCode != 403 || e.Error != "forbidden" || e.Field != "email" {
				t.Errorf("email %s with write: %d %+v", email, resp.StatusCode, e)
			}
		}
		if u, _ := dir.User(ctx, users["alice"].ID); u.Email != "alice@example.org" {
			t.Errorf("email changed anyway: %q", u.Email)
		}
		if n := updates(); n != before {
			t.Errorf("refused email change audited: %d events, was %d", n, before)
		}
		// The whole form sent back with the current email and only the name edited still works.
		resp = s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"username":"alice","email":"alice@example.org","display_name":"Alice S."}`))
		if p := decodeBody[profileOut](t, resp); resp.StatusCode != 200 || p.DisplayName != "Alice S." || p.Email != "alice@example.org" {
			t.Errorf("whole form with write: %d %+v", resp.StatusCode, p)
		}
		// A username is changed by an admin of the account only: with write alone it is refused as a whole.
		resp = s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"username":"alice2"}`))
		if e := decodeBody[apiErr](t, resp); resp.StatusCode != 403 || e.Error != "forbidden" {
			t.Errorf("username with write only: %d %+v", resp.StatusCode, e)
		}
		if u, _ := dir.User(ctx, users["alice"].ID); u.Username != "alice" {
			t.Errorf("username changed with write only: %q", u.Username)
		}
		// With admin on herself she may change it.
		if _, err := acl.Grant(ctx, directory.Actor{ID: admin.ID, Name: "admin"}, users["alice"].ID, users["alice"].ID, access.Admin, false); err != nil {
			t.Fatal(err)
		}
		resp = s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"username":"alice2"}`))
		if p := decodeBody[profileOut](t, resp); resp.StatusCode != 200 || p.Username != "alice2" {
			t.Errorf("username with admin: %d %+v", resp.StatusCode, p)
		}
		if _, err := dir.UpdateUser(ctx, directory.System, users["alice"].ID, directory.UserPatch{Username: new("alice")}); err != nil {
			t.Fatal(err)
		}
		if resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"username":"bob"}`)); resp.StatusCode != 409 || decodeBody[apiErr](t, resp).Field != "username" {
			t.Errorf("taken username: %d", resp.StatusCode)
		}

		// The password is not changed here: the endpoint is gone (a link into the sign-in flow
		// instead), and a form post is refused by type.
		body, _ := json.Marshal(map[string]string{"current": pw, "new": "new horse battery"})
		if resp := s.call(t, "POST", "/api/me/password", alice, js, body); resp.StatusCode < 400 {
			t.Errorf("password change over the API: %d", resp.StatusCode)
		}
		if resp := s.call(t, "PATCH", "/api/me", alice, "application/x-www-form-urlencoded", []byte("display_name=x")); resp.StatusCode != 415 {
			t.Errorf("form post: %d", resp.StatusCode)
		}
		login("alice") // the old password still signs in
		if resp := s.call(t, "GET", "/api/me", aliceOther, "", nil); resp.StatusCode != 200 {
			t.Errorf("other session ended: %d", resp.StatusCode)
		}

		// Her language: My profile starts in her browser's language; one she chooses is stored as hers
		// and kept as the browser's pick only while it differs from the browser's default; the update
		// time stays (language-pick).
		prior := mustUser(t, dir, users["alice"].ID)
		if b := pageOf(s.call(t, "GET", "/profile/security", alice, "", nil, "Accept-Language", "de-AT")); b != `<html lang="de" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("start language: %s", b)
		}
		for _, c := range pickCases {
			hdr := []string{"Accept-Language", c.accept}
			if c.held != "" {
				hdr = append(hdr, "Cookie", cookieName+"="+alice+"; "+langCookie+"="+c.held)
			}
			resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"language":"`+c.chosen+`"}`), hdr...)
			got := pickOutcome(resp)
			if p := decodeBody[profileOut](t, resp); resp.StatusCode != 200 || got != c.want || p.Language != c.chosen {
				t.Errorf("%s: %d, cookie %q, language %q", c.what, resp.StatusCode, got, p.Language)
			}
			if u := mustUser(t, dir, users["alice"].ID); u.Locale != c.chosen || !u.UpdatedAt.Equal(prior.UpdatedAt) {
				t.Errorf("%s: stored %q, updated %v -> %v", c.what, u.Locale, prior.UpdatedAt, u.UpdatedAt)
			}
		}
		// Her stored language decides no app: without the pick the browser's language does, and
		// GET /api/me says so; with the pick, the pick.
		s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"language":"de"}`), "Accept-Language", "en")
		if b := pageOf(s.call(t, "GET", "/profile/", alice, "", nil, "Accept-Language", "en")); b != `<html lang="en" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("stored language decided the app: %s", b)
		}
		if p := decodeBody[profileOut](t, s.call(t, "GET", "/api/me", alice, "", nil, "Accept-Language", "en")); p.Language != "en" {
			t.Errorf("GET /api/me language without a pick: %q", p.Language)
		}
		picked := []string{"Accept-Language", "en", "Cookie", cookieName + "=" + alice + "; " + langCookie + "=de"}
		if b := pageOf(s.call(t, "GET", "/profile/", alice, "", nil, picked...)); b != `<html lang="de" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("picked language: %s", b)
		}
		if p := decodeBody[profileOut](t, s.call(t, "GET", "/api/me", alice, "", nil, picked...)); p.Language != "de" {
			t.Errorf("GET /api/me language with a pick: %q", p.Language)
		}
		if resp := s.call(t, "PATCH", "/api/me", alice, js, []byte(`{"language":"pt"}`)); resp.StatusCode != 422 || decodeBody[apiErr](t, resp).Field != "language" {
			t.Errorf("unoffered: %d", resp.StatusCode)
		}

		// Sessions: bob's id ends nothing; her own current one clears the cookie (below).
		bobSessions := decodeBody[[]sessionOut](t, s.call(t, "GET", "/api/me/sessions", bob, "", nil))
		if resp := s.call(t, "DELETE", "/api/me/sessions/"+bobSessions[0].ID.String(), alice, "", nil); resp.StatusCode != 204 {
			t.Errorf("foreign session: %d", resp.StatusCode)
		}
		if resp := s.call(t, "GET", "/api/me", bob, "", nil); resp.StatusCode != 200 {
			t.Error("bob's session ended")
		}

		// Avatar.
		var img bytes.Buffer
		_ = png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 256, 256)))
		if resp := s.call(t, "PUT", "/api/me/avatar", alice, "image/png", img.Bytes()); resp.StatusCode != 204 {
			t.Fatalf("avatar upload: %d", resp.StatusCode)
		}
		p = decodeBody[profileOut](t, s.call(t, "GET", "/api/me", alice, "", nil))
		if p.AvatarURL == nil {
			t.Fatal("no avatar URL")
		}
		var avatarReads atomic.Int64 // the image's bytes: read for a 200, never for a 304
		countName := "test:avatars_" + uuid.NewString()
		if err := gdb.Callback().Query().After("gorm:query").Register(countName, func(db *gorm.DB) {
			if strings.Contains(db.Statement.SQL.String(), "avatars.*") {
				avatarReads.Add(1)
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = gdb.Callback().Query().Remove(countName) })
		resp = s.call(t, "GET", *p.AvatarURL, "", "", nil)
		etag := resp.Header.Get("ETag")
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || etag == "" || resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("avatar: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp := s.call(t, "GET", "/avatars/"+users["alice"].ID.String(), "", "", nil, "If-None-Match", etag); resp.StatusCode != 304 || avatarReads.Load() != 1 {
			t.Errorf("revalidation: %d, %d reads of the bytes", resp.StatusCode, avatarReads.Load())
		}
		var jp bytes.Buffer
		_ = jpeg.Encode(&jp, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil)
		if resp := s.call(t, "PUT", "/api/me/avatar", alice, "image/png", jp.Bytes()); resp.StatusCode != 204 {
			t.Errorf("jpeg upload: %d", resp.StatusCode)
		}
		if resp := s.call(t, "GET", "/avatars/"+users["alice"].ID.String(), "", "", nil); resp.Header.Get("Content-Type") != "image/jpeg" {
			t.Errorf("jpeg served as %q", resp.Header.Get("Content-Type"))
		}
		if resp := s.call(t, "PUT", "/api/me/avatar", alice, "image/png", []byte("<html></html>")); resp.StatusCode != 422 {
			t.Errorf("html avatar: %d", resp.StatusCode)
		}
		if resp := s.call(t, "GET", "/avatars/"+users["bob"].ID.String(), "", "", nil); resp.StatusCode != 404 {
			t.Errorf("no avatar: %d", resp.StatusCode)
		}
		if resp := s.call(t, "GET", "/avatars/nonsense", "", "", nil); resp.StatusCode != 404 {
			t.Errorf("unknown id: %d", resp.StatusCode)
		}
		off := false
		if _, err := dir.UpdateUser(ctx, directory.System, users["alice"].ID, directory.UserPatch{Enabled: &off}); err != nil {
			t.Fatal(err)
		}
		if resp := s.call(t, "GET", "/avatars/"+users["alice"].ID.String(), "", "", nil); resp.StatusCode != 404 {
			t.Errorf("disabled user's avatar: %d", resp.StatusCode)
		}

		// Ending the current session clears the cookie.
		cur := decodeBody[[]sessionOut](t, s.call(t, "GET", "/api/me/sessions", bob, "", nil))
		resp = s.call(t, "DELETE", "/api/me/sessions/"+cur[0].ID.String(), bob, "", nil)
		if resp.StatusCode != 204 || len(resp.Cookies()) != 1 || resp.Cookies()[0].MaxAge >= 0 {
			t.Errorf("end current: %d %v", resp.StatusCode, resp.Cookies())
		}
	})
}

func mustUser(t *testing.T, dir *directory.Service, id uuid.UUID) directory.User {
	t.Helper()
	u, err := dir.User(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// pageOf is a response's body as a string.
func pageOf(resp *http.Response) string { return body(resp) }
