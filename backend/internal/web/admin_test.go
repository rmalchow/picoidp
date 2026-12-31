package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/docs"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
	"gitlab.rand0m.me/share/idp/backend/internal/server"
)

const (
	testAdminURL = "https://admin.idp.acmealias.org"
	adminHost    = "admin.idp.acmealias.org"
	baseHost     = "www.idp.acmealias.org"
)

// adminFixture is a bootstrapped directory:
//
//	/ (root)      admin (group admins: admin on /, recursively), group wiki
//	├─ staff
//	│  └─ eng     alice, carol
//	├─ apps       erin
//	└─ finance
type adminFixture struct {
	t                  *testing.T
	gdb                *gorm.DB
	dir                *directory.Service
	acl                *access.Service
	a                  *auth.Service
	mail               *recorder
	handler            http.Handler
	root               directory.Actor
	staff, eng         directory.Folder
	apps, finance      directory.Folder
	alice, carol, erin directory.User
	wiki               directory.Group
	// serve builds a server of the fixture's mounts with another log and client address mode.
	serve func(log *slog.Logger, mode clientaddr.Mode) http.Handler
	// entryHost serves the admin app: the admin host, or the base host in the one-host layout.
	entryHost string
}

func newAdminFixture(t *testing.T, gdb *gorm.DB, adminURL string) *adminFixture {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.DiscardHandler)
	f := &adminFixture{t: t, gdb: gdb, mail: &recorder{}, entryHost: baseHost}
	if adminURL != "" {
		f.entryHost = adminHost
	}
	f.dir = directory.New(gdb, log)
	f.acl = access.New(gdb, f.dir)
	hasher := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil)
	f.a = auth.New(gdb, f.dir, hasher, f.mail,
		auth.Config{BaseURL: testIssuer, IdleTimeout: 8 * time.Hour, MaxAge: 168 * time.Hour, Keys: testKeys}, log)
	provider := oidc.New(gdb, f.dir, f.a, testKeys, testIssuer, adminURL, log)
	if _, err := f.dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
		t.Fatal(err)
	}
	admin, _ := f.dir.UserByLogin(ctx, "admin")
	f.root = directory.Actor{ID: admin.ID, Name: admin.Username}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var err error
	f.staff, err = f.dir.CreateFolder(ctx, f.root, directory.RootID, "staff")
	must(err)
	f.eng, err = f.dir.CreateFolder(ctx, f.root, f.staff.ID, "eng")
	must(err)
	f.apps, err = f.dir.CreateFolder(ctx, f.root, directory.RootID, "apps")
	must(err)
	f.finance, err = f.dir.CreateFolder(ctx, f.root, directory.RootID, "finance")
	must(err)
	f.wiki, err = f.dir.CreateGroup(ctx, f.root, directory.RootID, "wiki", "")
	must(err)
	hash, _ := hasher.Hash(ctx, testPassword)
	mk := func(folder uuid.UUID, name string) directory.User {
		u, err := f.dir.CreateUser(ctx, f.root, folder, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: true})
		must(err)
		return u
	}
	f.alice, f.carol, f.erin = mk(f.eng.ID, "alice"), mk(f.eng.ID, "carol"), mk(f.apps.ID, "erin")
	must(ready(gdb, hash, "kind = 1 AND name IN ?", []string{"admin", "alice", "carol", "erin"}))
	// No second factor on, the admin app's included (the break-glass variable): the tests sign
	// in with the password alone unless they set their own.
	setSecondFactors(t, f.dir)
	adminRequires(t, f.dir, false)

	pages := Mount(Deps{Auth: f.a, Dir: f.dir, Access: f.acl, OIDC: provider, Log: log, Profile: testApp, Admin: testApp, Docs: testDocs,
		BaseURL: testIssuer, AdminURL: adminURL, Keys: testKeys, Version: "v0.2.1"})
	sqlDB, err := gdb.DB()
	must(err)
	f.serve = func(log *slog.Logger, mode clientaddr.Mode) http.Handler {
		return server.New(sqlDB, log, server.HostName(strings.TrimPrefix(adminURL, "https://")),
			[]func(*http.ServeMux){provider.Mount, pages.Base}, []func(*http.ServeMux){pages.Admin}, pages.ClientAddr, mode).Handler
	}
	f.handler = f.serve(log, clientaddr.Full)
	return f
}

func (f *adminFixture) grant(target, principal uuid.UUID, p access.Permission, recursive bool) access.Entry {
	f.t.Helper()
	e, err := f.acl.Grant(context.Background(), f.root, target, principal, p, recursive)
	if err != nil {
		f.t.Fatal(err)
	}
	return e
}

// req is one request to host with the given cookies (name=value) and, for a body, JSON.
func (f *adminFixture) req(method, host, target string, body any, cookies ...string) *http.Response {
	f.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		if s, ok := body.(string); ok {
			b = []byte(s)
		}
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	r := httptest.NewRequest(method, "https://"+host+target, rd)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	addCookies(r, cookies...)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Result()
}

// addCookies adds cookies given as name=value, several joined by "; " as login returns them.
func addCookies(r *http.Request, cookies ...string) {
	for _, cs := range cookies {
		for c := range strings.SplitSeq(cs, "; ") {
			if name, value, ok := strings.Cut(c, "="); ok && value != "" {
				r.AddCookie(&http.Cookie{Name: name, Value: value})
			}
		}
	}
}

// login signs name in on the base host (My profile) and enters the administration, signing in
// for the admin app on the way (per-app-sign-ins: the admin app asks its own sign-in). It returns
// the session cookie as name=value, naming both sessions, followed by "; " and the admin session
// cookie when the entry succeeded (it does not when the session does not meet the setting).
func (f *adminFixture) login(name string) string {
	f.t.Helper()
	idp, admin := f.enterAs(name, f.signIn(name))
	if admin != "" {
		return idp + "; " + admin
	}
	return idp
}

// signIn signs name in on the base host for My profile and returns the session cookie as
// name=value.
func (f *adminFixture) signIn(name string) string {
	f.t.Helper()
	return f.signInFor(name, "", "")
}

// signInFor signs name in on the base host for the return target ret ("": My profile) in the
// browser of the session cookie idp (name=value, "" for none) and returns the new session cookie
// as name=value.
func (f *adminFixture) signInFor(name, ret, idp string) string {
	f.t.Helper()
	form := url.Values{"login": {name}, "password": {testPassword}}
	if ret != "" {
		form.Set("return", ret)
	}
	r := httptest.NewRequest("POST", "https://"+baseHost+"/login", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	addCookies(r, idp)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	c := sessionCookie(w.Result())
	if c == "" {
		f.t.Fatalf("%s not signed in: %d %s", name, w.Code, w.Header().Get("Location"))
	}
	return cookieName + "=" + c
}

// enter runs the admin entry (/admin/login, the base host's authorization, the callback) with the
// idp session cookie idp and returns the admin session cookie as name=value, "" when none was set
// (no session for the admin app in idp's browser included); the callback also carries the
// browser's current admin cookie, when given.
func (f *adminFixture) enter(idp string, current ...string) string {
	f.t.Helper()
	_, admin := f.enterAs("", idp, current...)
	return admin
}

// enterAs is enter that, when the authorization asks for a sign-in (the browser holds no session
// for the admin app), signs name in there with the password and goes on. It returns the browser's
// session cookie afterwards (a sign-in issues a new browser token) and the admin session cookie.
func (f *adminFixture) enterAs(name, idp string, current ...string) (string, string) {
	f.t.Helper()
	resp := f.req("GET", f.entryHost, adminEntry+"?return=/admin/", nil)
	loc, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != 303 || err != nil || loc.Query().Get("state") == "" {
		f.t.Fatalf("admin entry: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	flowName := adminFlowPrefix + loc.Query().Get("state")[:8]
	flow, _ := cookieValue(resp, flowName)
	resp = f.req("GET", baseHost, loc.RequestURI(), nil, idp)
	if name != "" && resp.StatusCode == 303 && strings.HasPrefix(resp.Header.Get("Location"), "/login?") {
		idp = f.signInFor(name, loc.RequestURI(), idp)
		resp = f.req("GET", baseHost, loc.RequestURI(), nil, idp)
	}
	cb, _ := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != 303 || cb == nil || cb.Query().Get("code") == "" {
		return idp, ""
	}
	v, ok := cookieValue(f.req("GET", f.entryHost, cb.RequestURI(), nil, strings.Join(append([]string{flowName + "=" + flow}, current...), "; ")), adminCookie)
	if !ok || v == "" {
		return idp, ""
	}
	return idp, adminCookie + "=" + v
}

func cookieValue(resp *http.Response, name string) (string, bool) {
	if c := cookieOf(resp, name); c != nil {
		return c.Value, true
	}
	return "", false
}

func jsonOf(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil {
		t.Fatalf("%d: %v", resp.StatusCode, err)
	}
	return v
}

func names(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, it := range items {
		out = append(out, it.(map[string]any)["name"].(string))
	}
	return out
}

func TestAdminAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, carol, alice := f.login("admin"), f.login("carol"), f.login("alice")
		h := baseHost
		obj := func(id uuid.UUID) string { return "/api/objects/" + id.String() }

		// carol: recursive credentials on staff/eng, non-recursive read on apps, read on wiki.
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(f.apps.ID, f.carol.ID, access.Read, false)
		f.grant(f.wiki.ID, f.carol.ID, access.Members, false)

		if p := jsonOf(t, f.req("GET", h, "/api/me", nil, admin)); p["admin_url"] != testIssuer+"/admin/" || p["version"] != "v0.2.1" {
			t.Errorf("admin's admin_url, version: %v %v", p["admin_url"], p["version"])
		}
		if p := jsonOf(t, f.req("GET", h, "/api/me", nil, alice)); p["admin_url"] != nil {
			t.Errorf("alice's admin_url: %v", p["admin_url"])
		}
		if resp := f.req("GET", h, "/api/session", nil); resp.StatusCode != 401 {
			t.Errorf("no session: %d", resp.StatusCode)
		}
		s := jsonOf(t, f.req("GET", h, "/api/session", nil, carol))
		if got := names(s["roots"]); len(got) != 3 || s["profile_url"] != testIssuer+"/profile/" || s["version"] != "v0.2.1" {
			t.Errorf("carol's session: %v %v %v", got, s["profile_url"], s["version"])
		}

		// Listing: permissions on each; the unreadable erin left out of apps.
		resp := f.req("GET", h, "/api/search?inactive=1&parent="+f.eng.ID.String(), nil, carol)
		items := jsonOf(t, resp)["items"].([]any)
		if len(items) != 2 || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("eng: %v", items)
		}
		if p := items[0].(map[string]any)["permissions"].([]any); len(p) != 2 || p[0] != "read" || p[1] != "credentials" {
			t.Errorf("alice's permissions for carol: %v", p)
		}
		if items := jsonOf(t, f.req("GET", h, "/api/search?inactive=1&parent="+f.apps.ID.String(), nil, carol))["items"].([]any); len(items) != 0 {
			t.Errorf("apps for carol: %v", items)
		}

		// Unreadable is 404, readable without the permission 403; the root folder lies above
		// carol's objects, so she reads it (read-upwards).
		if resp := f.req("GET", h, obj(directory.RootID), nil, carol); resp.StatusCode != 200 {
			t.Errorf("root for carol: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, obj(f.finance.ID), nil, carol); resp.StatusCode != 404 {
			t.Errorf("finance for carol: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, obj(f.alice.ID), nil, carol); resp.StatusCode != 403 {
			t.Errorf("delete with credentials: %d", resp.StatusCode)
		}
		if o := jsonOf(t, f.req("GET", h, obj(f.alice.ID), nil, carol)); !equalNames(o["path"], "/", "staff", "eng") || o["second_factor"] != false ||
			fmt.Sprint(o["factors"]) != "map[passkeys:0 passkeys_used_at:<nil> totp:false totp_used_at:<nil>]" {
			t.Errorf("alice for carol: %v", o)
		}

		// Create, patch, move.
		resp = f.req("POST", h, "/api/folders/"+f.staff.ID.String()+"/users", map[string]any{"username": "dave", "email": "dave@example.org"}, admin)
		dave := jsonOf(t, resp)
		if resp.StatusCode != 201 || dave["username"] != "dave" || dave["folder_id"] != f.staff.ID.String() || dave["enabled"] != true {
			t.Fatalf("create dave: %d %v", resp.StatusCode, dave)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "user.create", dave["id"]).Take(&ev).Error; err != nil || ev.ActorName != "admin" {
			t.Errorf("user.create: %+v %v", ev, err)
		}
		if resp := f.req("PATCH", h, obj(f.wiki.ID), map[string]any{"email": "x@example.org"}, admin); resp.StatusCode != 400 {
			t.Errorf("group patch with email: %d", resp.StatusCode)
		}
		// Times: any offset in, UTC with Z out; a date alone refused naming the field (platform "Times in UTC").
		if o := jsonOf(t, f.req("PATCH", h, obj(f.alice.ID), map[string]any{"expires_at": "2030-01-01T02:00:00+02:00"}, admin)); o["expires_at"] != "2030-01-01T00:00:00Z" {
			t.Errorf("patched expiry: %v", o["expires_at"])
		}
		if o := jsonOf(t, f.req("GET", h, obj(f.alice.ID), nil, admin)); o["expires_at"] != "2030-01-01T00:00:00Z" {
			t.Errorf("read expiry: %v", o["expires_at"])
		}
		for _, c := range []struct{ target, body, field string }{
			{obj(f.alice.ID), `{"expires_at":"2030-01-01"}`, "expires_at"},
			{obj(f.alice.ID), `{"expires_at":"2030-01-01T00:00:00"}`, "expires_at"},
			{obj(f.alice.ID), `{"enabled":"yes"}`, "enabled"},
			{"/api/groups/" + f.wiki.ID.String() + "/members", `{"member_id":"` + f.erin.ID.String() + `","expires_at":"2030-01-01"}`, "expires_at"},
		} {
			resp := f.req(map[bool]string{true: "POST", false: "PATCH"}[strings.HasSuffix(c.target, "/members")], h, c.target, c.body, admin)
			if e := decodeBody[apiErr](t, resp); resp.StatusCode != 400 || e.Field != c.field {
				t.Errorf("%s: %d %+v", c.body, resp.StatusCode, e)
			}
		}
		if o := jsonOf(t, f.req("GET", h, obj(f.alice.ID), nil, admin)); o["expires_at"] != "2030-01-01T00:00:00Z" {
			t.Errorf("expiry changed by a refused patch: %v", o["expires_at"])
		}
		if o := jsonOf(t, f.req("PATCH", h, obj(f.alice.ID), `{"expires_at":null}`, admin)); o["expires_at"] != nil {
			t.Errorf("expiry not cleared: %v", o["expires_at"])
		}
		if resp := f.req("POST", h, obj(f.alice.ID)+"/move", map[string]any{"folder_id": f.apps.ID}, carol); resp.StatusCode != 403 {
			t.Errorf("move without admin: %d", resp.StatusCode)
		}
		if o := jsonOf(t, f.req("POST", h, obj(f.erin.ID)+"/move", map[string]any{"folder_id": f.finance.ID}, admin)); o["folder_id"] != f.finance.ID.String() {
			t.Errorf("move: %v", o)
		}

		// Members: an unreadable member is refused like a missing one.
		if resp := f.req("POST", h, "/api/groups/"+f.wiki.ID.String()+"/members", map[string]any{"member_id": f.erin.ID}, carol); resp.StatusCode != 403 {
			t.Errorf("unreadable member: %d", resp.StatusCode)
		}
		if resp := f.req("POST", h, "/api/groups/"+f.wiki.ID.String()+"/members", map[string]any{"member_id": f.alice.ID, "note": "n"}, carol); resp.StatusCode != 204 {
			t.Errorf("add alice: %d", resp.StatusCode)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/principals/"+f.alice.ID.String()+"/memberships", nil, carol)); len(m["items"].([]any)) != 1 || m["total"] != float64(1) || m["direct"] != nil {
			t.Errorf("alice's memberships: %v", m)
		}
		// Groups do not nest: a readable group is invalid as member, an unreadable one forbidden.
		engAdmins, err := f.dir.CreateGroup(context.Background(), f.root, f.eng.ID, "eng-admins", "")
		if err != nil {
			t.Fatal(err)
		}
		finance, err := f.dir.CreateGroup(context.Background(), f.root, f.finance.ID, "finance-team", "")
		if err != nil {
			t.Fatal(err)
		}
		resp = f.req("POST", h, "/api/groups/"+f.wiki.ID.String()+"/members", map[string]any{"member_id": engAdmins.ID}, carol)
		if e := jsonOf(t, resp); resp.StatusCode != 422 || e["field"] != "member_id" {
			t.Errorf("group as member: %d %v", resp.StatusCode, e)
		}
		if resp := f.req("POST", h, "/api/groups/"+f.wiki.ID.String()+"/members", map[string]any{"member_id": finance.ID}, carol); resp.StatusCode != 403 {
			t.Errorf("unreadable group as member: %d", resp.StatusCode)
		}
		if items := jsonOf(t, f.req("GET", h, "/api/groups/"+f.wiki.ID.String()+"/members", nil, carol))["items"].([]any); len(items) != 1 {
			t.Errorf("wiki's members: %v", items)
		}
		if resp := f.req("GET", h, "/api/principals/"+f.wiki.ID.String()+"/memberships", nil, admin); resp.StatusCode != 404 {
			t.Errorf("memberships of a group: %d", resp.StatusCode)
		}

		// ACLs: grant and list; revoking through another object is 404.
		resp = f.req("POST", h, obj(f.eng.ID)+"/acl", map[string]any{"principal_id": f.erin.ID, "permission": "read", "recursive": true}, admin)
		entry := jsonOf(t, resp)
		if resp.StatusCode != 201 || entry["permission"] != "read" {
			t.Fatalf("grant: %d %v", resp.StatusCode, entry)
		}
		if items := jsonOf(t, f.req("GET", h, obj(f.eng.ID)+"/acl", nil, admin))["items"].([]any); len(items) != 3 {
			t.Errorf("eng's ACL: %v", items)
		}
		if resp := f.req("DELETE", h, obj(f.alice.ID)+"/acl/"+entry["id"].(string), nil, admin); resp.StatusCode != 404 {
			t.Errorf("revoke through alice: %d", resp.StatusCode)
		}
		eff := jsonOf(t, f.req("GET", h, obj(f.alice.ID)+"/effective?user="+f.carol.ID.String(), nil, admin))
		if len(eff["permissions"].([]any)) != 2 || len(eff["entries"].([]any)) != 1 {
			t.Errorf("why carol may: %v", eff)
		}

		// Credentials: "Send sign-in" is audited with carol as actor and mails no secret.
		resp = f.req("POST", h, "/api/users/"+f.alice.ID.String()+"/sign-in-mail", nil, carol)
		if b := body(resp); resp.StatusCode != 202 || len(f.mail.sent) != 1 || field(f.mail.sent[0], "Code") != "" {
			t.Errorf("send sign-in: %d %s, %d mails", resp.StatusCode, b, len(f.mail.sent))
		}
		ev = directory.AuditEvent{}
		if err := gdb.Where("action = ? AND target_id = ?", "user.signin.mail", f.alice.ID).Take(&ev).Error; err != nil || ev.ActorName != "carol" {
			t.Errorf("send sign-in event: %+v %v", ev, err)
		}
		// A second one within the minute is refused, mails nothing and records nothing (X-03).
		resp = f.req("POST", h, "/api/users/"+f.alice.ID.String()+"/sign-in-mail", nil, carol)
		if code, _, _ := errOf(t, resp); resp.StatusCode != 429 || code != "too_soon" || resp.Header.Get("Retry-After") != "60" || len(f.mail.sent) != 1 {
			t.Errorf("send sign-in again: %d %s, %d mails", resp.StatusCode, code, len(f.mail.sent))
		}
		var signInMails int64
		if err := gdb.Model(&directory.AuditEvent{}).Where("action = ? AND target_id = ?", "user.signin.mail", f.alice.ID).Count(&signInMails).Error; err != nil || signInMails != 1 {
			t.Errorf("events after a refused send: %d %v", signInMails, err)
		}
		if resp := f.req("POST", h, "/api/users/"+f.alice.ID.String()+"/password-reset", nil, carol); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("retired password-reset: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, "/api/users/"+f.alice.ID.String()+"/mfa", nil, carol); resp.StatusCode != 204 {
			t.Errorf("remove second factors: %d", resp.StatusCode)
		}
		resp = f.req("POST", h, "/api/folders/"+directory.RootID.String()+"/clients", map[string]any{
			"client_id": "app", "display_name": "App", "confidential": true, "grant_types": []string{"client_credentials"}}, admin)
		client := jsonOf(t, resp)
		if resp.StatusCode != 201 || client["secret"] == nil || client["display_name"] != "App" {
			t.Fatalf("create client: %d %v", resp.StatusCode, client)
		}
		cid := uuid.MustParse(client["id"].(string))
		if s := jsonOf(t, f.req("POST", h, "/api/clients/"+cid.String()+"/secret", nil, admin)); s["secret"] == "" || s["secret"] == client["secret"] {
			t.Errorf("rotation: %v", s)
		}
		if o := jsonOf(t, f.req("GET", h, obj(cid), nil, admin)); o["secret"] != nil {
			t.Error("secret in a GET")
		}

		// Audit: carol, holding credentials but no admin on alice, reads none of her events; the
		// whole trail is the root's (more in TestAuditAdminOnly).
		if resp := f.req("GET", h, "/api/audit?object="+f.alice.ID.String(), nil, carol); resp.StatusCode != 403 {
			t.Errorf("alice's trail for carol: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/audit", nil, carol); resp.StatusCode != 403 {
			t.Errorf("whole trail for carol: %d", resp.StatusCode)
		}
		if resp := f.req("GET", h, "/api/audit?limit=5", nil, admin); resp.StatusCode != 200 || jsonOf(t, resp)["next"] == nil {
			t.Errorf("whole trail for admin: %d", resp.StatusCode)
		}
		// A time range: an empty one finds nothing; a malformed time is refused.
		if p := jsonOf(t, f.req("GET", h, "/api/audit?since=2999-01-01T00:00:00Z", nil, admin)); len(p["items"].([]any)) != 0 {
			t.Errorf("future since: %v", p["items"])
		}
		if resp := f.req("GET", h, "/api/audit?until=yesterday", nil, admin); resp.StatusCode != 400 {
			t.Errorf("bad until: %d", resp.StatusCode)
		}
		// The last page carries no cursor, also when it is exactly full.
		all := jsonOf(t, f.req("GET", h, "/api/audit?limit=200", nil, admin))["items"].([]any)
		if p := jsonOf(t, f.req("GET", h, "/api/audit?limit="+strconv.Itoa(len(all)), nil, admin)); p["next"] != nil || len(p["items"].([]any)) != len(all) {
			t.Errorf("full last page: next %v, %d of %d items", p["next"], len(p["items"].([]any)), len(all))
		}

		// Actor and action filters: an unknown action and a malformed actor are refused by name; the
		// filters select their events, and the action list is the enum the filter takes.
		for _, bad := range []string{"action=nope", "actor=not-an-id"} {
			resp := f.req("GET", h, "/api/audit?"+bad, nil, admin)
			field := strings.SplitN(bad, "=", 2)[0]
			if resp.StatusCode != 400 || jsonOf(t, resp)["field"] != field {
				t.Errorf("%s: %d", bad, resp.StatusCode)
			}
		}
		if acts := jsonOf(t, f.req("GET", h, "/api/audit/actions", nil, admin))["actions"].([]any); !slices.Contains(acts, any("signin.success")) {
			t.Errorf("actions: %v", acts)
		}
		for _, e := range jsonOf(t, f.req("GET", h, "/api/audit?action=user.update&limit=200", nil, admin))["items"].([]any) {
			if e.(map[string]any)["action"] != "user.update" {
				t.Errorf("action filter: %v", e)
			}
		}
		for _, e := range all {
			actor := e.(map[string]any)["actor"].(map[string]any)["id"]
			if actor == nil {
				continue
			}
			for _, x := range jsonOf(t, f.req("GET", h, "/api/audit?actor="+actor.(string)+"&limit=200", nil, admin))["items"].([]any) {
				if id := x.(map[string]any)["actor"].(map[string]any)["id"]; id != actor {
					t.Errorf("actor filter: %v", x)
				}
			}
			break
		}
		// Search.
		if items := jsonOf(t, f.req("GET", h, "/api/search?q=ALI", nil, carol))["items"].([]any); len(items) != 1 {
			t.Errorf("search: %v", items)
		}
		if resp := f.req("GET", h, "/api/search?q="+strings.Repeat("a", 101), nil, carol); resp.StatusCode != 400 {
			t.Errorf("long query: %d", resp.StatusCode)
		}

		// Own email: refused on /api/me, changed through the admin API with the same session by
		// a user holding write on herself, audited with her as actor.
		f.grant(f.alice.ID, f.alice.ID, access.Write, false)
		if resp := f.req("PATCH", h, "/api/me", map[string]any{"email": "alice.smith@example.org"}, alice); resp.StatusCode != 403 {
			t.Errorf("own email on /api/me: %d", resp.StatusCode)
		}
		resp = f.req("PATCH", h, obj(f.alice.ID), map[string]any{"email": "alice.smith@example.org"}, alice)
		if o := jsonOf(t, resp); resp.StatusCode != 200 || o["email"] != "alice.smith@example.org" {
			t.Errorf("own email on the admin API: %d %v", resp.StatusCode, o)
		}
		if u, _ := f.dir.User(context.Background(), f.alice.ID); u.Email != "alice.smith@example.org" {
			t.Errorf("stored email: %q", u.Email)
		}
		ev = directory.AuditEvent{}
		if err := gdb.Where("action = ? AND target_id = ? AND actor_name = ?", "user.update", f.alice.ID, "alice").Take(&ev).Error; err != nil {
			t.Errorf("own email event: %v", err)
		}
		if !mailedTo(f.mail, "alice@example.org", mail.EmailChanged) {
			t.Errorf("own email: no notice to the old address")
		}

		// Another user's email needs credentials on top of write; the old address is told.
		f.grant(f.erin.ID, f.carol.ID, access.Write, false)
		if resp := f.req("PATCH", h, obj(f.erin.ID), map[string]any{"display_name": "Erin E."}, carol); resp.StatusCode != 200 {
			t.Errorf("erin's display name with write: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, obj(f.erin.ID), map[string]any{"email": "erin.e@example.org"}, carol); resp.StatusCode != 403 {
			t.Errorf("erin's email with write only: %d", resp.StatusCode)
		}
		if mailedTo(f.mail, "erin@example.org", mail.EmailChanged) {
			t.Errorf("refused email change: notice sent")
		}
		f.grant(f.erin.ID, f.carol.ID, access.Credentials, false)
		if resp := f.req("PATCH", h, obj(f.erin.ID), map[string]any{"email": "erin.e@example.org"}, carol); resp.StatusCode != 200 {
			t.Errorf("erin's email with write and credentials: %d", resp.StatusCode)
		}
		if !mailedTo(f.mail, "erin@example.org", mail.EmailChanged) || mailedTo(f.mail, "erin.e@example.org", mail.EmailChanged) {
			t.Errorf("email change notice: %v", f.mail.sent)
		}
	})
}

// mailedTo reports whether rec holds a message of template to address.
func mailedTo(rec *recorder, to, template string) bool {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, m := range rec.sent {
		if m.To == to && m.Template == template {
			return true
		}
	}
	return false
}

func TestAdminHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		alice := f.login("alice")

		if resp := f.req("GET", baseHost, "/api/session", nil, alice); resp.StatusCode != 404 {
			t.Errorf("admin API on the base host: %d", resp.StatusCode)
		}
		if resp := f.req("GET", adminHost, "/api/me", nil, alice); resp.StatusCode != 404 {
			t.Errorf("/api/me on the admin host: %d", resp.StatusCode)
		}
		for _, h := range []string{baseHost, adminHost} {
			if resp := f.req("GET", h, "/favicon.ico", nil); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" {
				t.Errorf("/favicon.ico on %s: %d %s", h, resp.StatusCode, resp.Header.Get("Content-Type"))
			}
		}
		// The documentation is served on the base host; the admin host redirects to it with 302 (platform spec:
		// Embedded documentation).
		if resp := f.req("GET", baseHost, "/docs/", nil); resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != docs.CSP {
			t.Errorf("/docs/ on the base host: %d", resp.StatusCode)
		}
		for _, c := range []struct{ path, to string }{
			{"/docs/", testIssuer + "/docs/"},
			{"/docs", testIssuer + "/docs"},
			{"/docs/signing-in/?x=1", testIssuer + "/docs/signing-in/?x=1"},
		} {
			if resp := f.req("GET", adminHost, c.path, nil); resp.StatusCode != 302 || resp.Header.Get("Location") != c.to {
				t.Errorf("%s on the admin host: %d %s, want 302 to %s", c.path, resp.StatusCode, resp.Header.Get("Location"), c.to)
			}
		}
		if resp := f.req("GET", baseHost, "/admin/folders?x=1", nil); resp.StatusCode != 308 || resp.Header.Get("Location") != testAdminURL+"/admin/folders" {
			t.Errorf("/admin on the base host: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := f.req("GET", adminHost, "/admin/folders", nil); resp.Header.Get("Location") != "/admin/login?return=/admin/folders" {
			t.Errorf("admin app signed out: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}

		// start begins a flow and returns the flow cookie and the authorize URL.
		start := func(ret string) (string, *url.URL) {
			resp := f.req("GET", adminHost, adminEntry+"?return="+url.QueryEscape(ret), nil)
			loc, _ := url.Parse(resp.Header.Get("Location"))
			if resp.StatusCode != 303 || loc.Host != baseHost || loc.Query().Get("client_id") != "idp-admin" {
				t.Fatalf("start: %d %s", resp.StatusCode, loc)
			}
			name := adminFlowPrefix + loc.Query().Get("state")[:8]
			v, ok := cookieValue(resp, name)
			if !ok {
				t.Fatal("no flow cookie")
			}
			return name + "=" + v, loc
		}
		// authorize runs the authorize request on the base host and returns the callback.
		authorize := func(loc *url.URL) *url.URL {
			resp := f.req("GET", baseHost, loc.RequestURI(), nil, alice)
			cb, _ := url.Parse(resp.Header.Get("Location"))
			if resp.StatusCode != 303 || cb.Host != adminHost || cb.Query().Get("code") == "" {
				t.Fatalf("authorize: %d %s", resp.StatusCode, cb)
			}
			return cb
		}

		// A wrong state (same cookie prefix) sets nothing and redeems nothing: it restarts the
		// sign-in, or, for a restarted flow's state, shows the error page (admin-flow-restart).
		flow, loc := start("/admin/")
		cb := authorize(loc)
		q := cb.Query()
		q.Set("state", q.Get("state")[:8]+"tampered")
		resp := f.req("GET", adminHost, "/admin/login/callback?"+q.Encode(), nil, flow)
		if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 303 || set || resp.Header.Get("Location") != "/admin/login?restart=1" {
			t.Errorf("wrong state: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		q.Set("state", q.Get("state")+restartMark)
		resp = f.req("GET", adminHost, "/admin/login/callback?"+q.Encode(), nil, flow)
		if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 400 || set {
			t.Errorf("wrong marked state: %d", resp.StatusCode)
		}
		if codeUsed(t, gdb, q.Get("code")) {
			t.Error("wrong state: code redeemed")
		}

		// Two flows started one after the other both complete; a foreign return becomes /admin/.
		flow1, loc1 := start("/admin/folders")
		flow2, loc2 := start("//evil.example/")
		var admins []string
		for i, x := range []struct {
			flow string
			loc  *url.URL
			want string
		}{{flow1, loc1, "/admin/folders"}, {flow2, loc2, "/admin/"}} {
			cb := authorize(x.loc)
			resp := f.req("GET", adminHost, cb.RequestURI(), nil, x.flow)
			v, ok := cookieValue(resp, adminCookie)
			if resp.StatusCode != 303 || !ok || resp.Header.Get("Location") != x.want {
				t.Fatalf("callback %d: %d %s", i, resp.StatusCode, resp.Header.Get("Location"))
			}
			admins = append(admins, adminCookie+"="+v)
		}
		s := jsonOf(t, f.req("GET", adminHost, "/api/session", nil, admins[0]))
		if s["user"].(map[string]any)["username"] != "alice" {
			t.Errorf("session: %v", s)
		}
		if resp := f.req("GET", adminHost, "/admin/folders", nil, admins[0]); resp.StatusCode != 200 {
			t.Errorf("admin app: %d", resp.StatusCode)
		}

		// Her language on the admin host: the browser's, then the one she chooses there, stored as hers
		// and kept as this host's pick only while it differs from the browser's default; the update
		// time stays, an unoffered tag is refused (i18n-admin, language-pick).
		lang := func(resp *http.Response) string { return body(resp) }
		if b := lang(f.req("GET", adminHost, "/admin/folders", nil, admins[0])); b != `<html lang="en" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("start language: %s", b)
		}
		prior, _ := f.dir.User(context.Background(), f.alice.ID)
		for _, c := range pickCases {
			r := httptest.NewRequest("PATCH", "https://"+adminHost+"/api/session", strings.NewReader(`{"language":"`+c.chosen+`"}`))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Accept-Language", c.accept)
			addCookies(r, admins[0])
			if c.held != "" {
				r.AddCookie(&http.Cookie{Name: langCookie, Value: c.held})
			}
			w := httptest.NewRecorder()
			f.handler.ServeHTTP(w, r)
			resp := w.Result()
			if got := pickOutcome(resp); resp.StatusCode != 204 || got != c.want {
				t.Errorf("%s: %d, cookie %q", c.what, resp.StatusCode, got)
			}
			if u, _ := f.dir.User(context.Background(), f.alice.ID); u.Locale != c.chosen || !u.UpdatedAt.Equal(prior.UpdatedAt) {
				t.Errorf("%s: stored %q", c.what, u.Locale)
			}
		}
		// Her stored language (de) decides no app; the pick does, and GET /api/session says which.
		f.req("PATCH", adminHost, "/api/session", map[string]string{"language": "de"}, admins[0])
		if b := lang(f.req("GET", adminHost, "/admin/", nil, admins[0])); b != `<html lang="en" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("stored language decided the app: %s", b)
		}
		if b := lang(f.req("GET", adminHost, "/admin/", nil, admins[0], langCookie+"=de")); b != `<html lang="de" dir="ltr"><app-root></app-root></html>` {
			t.Errorf("picked language: %s", b)
		}
		if s := jsonOf(t, f.req("GET", adminHost, "/api/session", nil, admins[0], langCookie+"=de")); s["language"] != "de" {
			t.Errorf("GET /api/session language: %v", s["language"])
		}
		if resp := f.req("PATCH", adminHost, "/api/session", map[string]string{"language": "de-AT"}, admins[0]); resp.StatusCode != 422 {
			t.Errorf("unoffered: %d", resp.StatusCode)
		}

		// Admin sign-out ends the admin session and the admin app's session, and lands on the admin
		// entry, which leads to the sign-in page; My profile's session stays (per-app-sign-ins
		// design.md Decision 8).
		if resp := f.req("GET", adminHost, "/logout", nil, admins[0]); resp.StatusCode != 404 {
			t.Errorf("GET /logout on the admin host: %d", resp.StatusCode)
		}
		// With a body over the form cap (request-limits): the sign-out needs no field.
		resp = f.req("POST", adminHost, "/admin/logout", strings.Repeat("x", maxFormBody+1), admins[0])
		if _, cleared := cookieValue(resp, adminCookie); resp.StatusCode != 303 || resp.Header.Get("Location") != adminEntry || !cleared {
			t.Errorf("logout: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if c := cookieOf(resp, cookieName); c != nil {
			t.Errorf("the idp cookie touched by the admin sign-out: %+v", c)
		}
		if resp := f.req("GET", adminHost, "/api/session", nil, admins[0]); resp.StatusCode != 401 {
			t.Errorf("admin API after the admin sign-out: %d", resp.StatusCode)
		}
		if resp := f.req("GET", baseHost, "/api/me", nil, alice); resp.StatusCode != 200 {
			t.Errorf("My profile after the admin sign-out: %d", resp.StatusCode)
		}
		// Entering again is a new sign-in for the administration.
		_, loc = start("/admin/")
		if resp := f.req("GET", baseHost, loc.RequestURI(), nil, alice); resp.StatusCode != 303 ||
			!strings.HasPrefix(resp.Header.Get("Location"), "/login?return=%2Foauth2%2Fauthorize") {
			t.Errorf("entry after the admin sign-out: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}

		// Signing out of the admin app on the base host (/logout with the admin app's request as
		// return target) ends the admin session.
		idp, _, _ := strings.Cut(alice, "; ")
		idp, session := f.enterAs("alice", idp)
		if resp := f.req("GET", adminHost, "/api/session", nil, session); resp.StatusCode != 200 {
			t.Fatalf("second admin session: %d", resp.StatusCode)
		}
		raw := strings.TrimPrefix(idp, cookieName+"=")
		r := httptest.NewRequest("POST", "https://"+baseHost+"/logout", strings.NewReader(url.Values{"csrf": {csrfToken(raw)}, "return": {loc.RequestURI()}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: cookieName, Value: raw})
		f.handler.ServeHTTP(httptest.NewRecorder(), r)
		if resp := f.req("GET", adminHost, "/api/session", nil, session); resp.StatusCode != 401 {
			t.Errorf("admin API after the base sign-out: %d", resp.StatusCode)
		} else if _, cleared := cookieValue(resp, adminCookie); !cleared {
			t.Error("ended admin cookie not cleared")
		}
	})
}

// TestAdminAppOneHost: without an admin URL the base host serves the admin app behind the admin
// session, entered as on a separate host; the idp session alone opens nothing.
func TestAdminAppOneHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		deep := "/admin/objects/" + f.alice.ID.String() + "/access"
		if resp := f.req("GET", baseHost, deep, nil); resp.StatusCode != 303 || resp.Header.Get("Location") != "/admin/login?return="+deep {
			t.Errorf("signed out: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		idp := f.signIn("alice")
		if resp := f.req("GET", baseHost, deep, nil, idp); resp.StatusCode != 303 || resp.Header.Get("Location") != "/admin/login?return="+deep {
			t.Errorf("idp session only: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if resp := f.req("GET", baseHost, "/api/session", nil, idp); resp.StatusCode != 401 {
			t.Errorf("admin API with the idp session only: %d", resp.StatusCode)
		}
		// My profile's session does not enter the administration: the entry asks a sign-in.
		if admin := f.enter(idp); admin != "" {
			t.Error("entered with My profile's session")
		}
		idp, admin := f.enterAs("alice", idp)
		if admin == "" {
			t.Fatal("no admin session")
		}
		if resp := f.req("GET", baseHost, deep, nil, admin); resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("entered: %d %s", resp.StatusCode, resp.Header.Get("Cache-Control"))
		}
		if resp := f.req("GET", baseHost, "/admin/chunk-AAAAAAAA.js", nil, admin); resp.StatusCode != 404 {
			t.Errorf("stale asset: %d", resp.StatusCode)
		}
		// A navigation from another site carries no SameSite=Strict cookie: the page loads the
		// address again from this origin.
		r := httptest.NewRequest("GET", "https://"+baseHost+deep, nil)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		w := httptest.NewRecorder()
		f.handler.ServeHTTP(w, r)
		if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, `<meta http-equiv="refresh" content="0;url=`+deep+`">`) {
			t.Errorf("cross-site navigation: %d %s", w.Code, b)
		}
		// The cookie: Strict, host-only, HttpOnly. The sign-out ends the administration only and
		// lands on the entry; My profile's session and the idp cookie stay.
		resp := f.req("POST", baseHost, "/admin/logout", nil, admin, idp)
		c := cookieOf(resp, adminCookie)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != adminEntry || c == nil || c.SameSite != http.SameSiteStrictMode || !c.HttpOnly || !c.Secure || c.Domain != "" {
			t.Errorf("admin sign-out: %d %+v", resp.StatusCode, c)
		}
		if resp := f.req("GET", baseHost, "/api/me", nil, idp); resp.StatusCode != 200 {
			t.Errorf("My profile after the admin sign-out: %d", resp.StatusCode)
		}
		if c := cookieOf(resp, cookieName); c != nil {
			t.Errorf("idp cookie touched on one host: %+v", c)
		}
		// The entry it lands on leads to the sign-in page for the administration.
		if admin := f.enter(idp); admin != "" {
			t.Error("entered again without signing in")
		}
	})
}

// TestAdminSessionEnds: an admin session ends after an hour without a request, eight hours after
// it was made, and on any credential change (rework-sign-in §5).
func TestAdminSessionEnds(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		valid := func(c string) bool {
			return f.req("GET", baseHost, "/api/session", nil, c).StatusCode == 200
		}
		grants := gdb.Table("grants").Where("client_id = ?", directory.AdminClientID)

		admin := f.login("admin")
		if !valid(admin) {
			t.Fatal("no admin session")
		}
		if err := grants.Session(&gorm.Session{}).Update("expires_at", time.Now().UTC().Add(-time.Second)).Error; err != nil {
			t.Fatal(err)
		}
		if valid(admin) {
			t.Error("idle hour: still valid")
		}

		admin = f.login("admin")
		if err := grants.Session(&gorm.Session{}).Updates(map[string]any{"expires_at": time.Now().UTC().Add(30 * time.Second),
			"max_expires_at": time.Now().UTC().Add(2 * time.Minute)}).Error; err != nil {
			t.Fatal(err)
		}
		if !valid(admin) {
			t.Fatal("before the end")
		}
		var g struct{ ExpiresAt, MaxExpiresAt time.Time }
		if err := grants.Session(&gorm.Session{}).Select("expires_at", "max_expires_at").Order("created_at DESC").Take(&g).Error; err != nil || !g.ExpiresAt.Equal(g.MaxExpiresAt) {
			t.Errorf("the idle end moved on, capped at the eight hours: %v %v %v", err, g.ExpiresAt, g.MaxExpiresAt)
		}

		// A removal in My profile ends the admin session too: it was made from the admin app's
		// session, another session of alice's in the same browser (per-app-sign-ins design.md
		// Decision 11). The session that removes stays. Any other credential change ends it as well.
		idp, alice := f.enterAs("alice", f.signIn("alice"))
		if !valid(alice) {
			t.Fatal("alice: no admin session")
		}
		if _, _, err := f.a.AddTOTPForTest(ctx, f.alice); err != nil {
			t.Fatal(err)
		}
		cur, err := f.a.Session(ctx, strings.TrimPrefix(idp, cookieName+"="), auth.AppProfile)
		if err != nil || cur == nil {
			t.Fatal(err)
		}
		if err := f.a.RemoveTOTP(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if valid(alice) {
			t.Error("after a removal in My profile: the admin session is still valid")
		}
		if held, _ := f.a.Session(ctx, strings.TrimPrefix(idp, cookieName+"="), directory.AdminClientID.String()); held != nil {
			t.Error("after a removal in My profile: the admin app's session is still valid")
		}
		if resp := f.req("GET", baseHost, "/api/me", nil, idp); resp.StatusCode != 200 {
			t.Errorf("the session that made the change: %d", resp.StatusCode)
		}
		idp, alice = f.enterAs("alice", idp)
		if !valid(alice) {
			t.Fatal("alice: no admin session after entering again")
		}
		if err := f.a.DeletePassword(ctx, f.root, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		if valid(alice) {
			t.Error("after an administrator's change: still valid")
		}
	})
}

// TestAdminReentry: entering again ends the browser's previous admin session (review L3); signing
// out ends the current one.
func TestAdminReentry(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		valid := func(c string) bool {
			return f.req("GET", baseHost, "/api/session", nil, c).StatusCode == 200
		}
		idp, first := f.enterAs("admin", f.signIn("admin"))
		if !valid(first) {
			t.Fatal("no admin session")
		}
		second := f.enter(idp, first)
		if second == "" || !valid(second) || valid(first) {
			t.Errorf("entering again: new valid %v, old valid %v", valid(second), valid(first))
		}
	})
}

func TestAdminClientPrincipals(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, carol, erin := f.login("admin"), f.login("carol"), f.login("erin")
		h := baseHost
		resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", map[string]any{
			"client_id": "wiki", "display_name": "Wiki", "confidential": true, "grant_types": []string{"client_credentials"}}, admin)
		created := jsonOf(t, resp)
		if _, has := created["principals"]; resp.StatusCode != 201 || has || created["restricted"] != nil {
			t.Fatalf("create: %d %v", resp.StatusCode, created)
		}
		cid := created["id"].(string)
		other := jsonOf(t, f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", map[string]any{
			"client_id": "crm", "display_name": "CRM", "confidential": true, "grant_types": []string{"client_credentials"}}, admin))
		principals := "/api/clients/" + cid + "/principals"
		add := func(id string, cookie string) *http.Response {
			return f.req("POST", h, principals, map[string]any{"principal_id": id}, cookie)
		}
		// rows lists the principal rows as "kind:id" (GET /api/clients/{id}/principals), newest first.
		rows := func(cookie, query string) ([]string, map[string]any) {
			t.Helper()
			resp := f.req("GET", h, principals+query, nil, cookie)
			if resp.StatusCode != 200 {
				t.Fatalf("principals%s: %d", query, resp.StatusCode)
			}
			o := jsonOf(t, resp)
			var out []string
			for _, r := range o["items"].([]any) {
				r := r.(map[string]any)
				if _, has := r["name"]; has || r["client_id"] != cid || r["created_at"] == nil {
					t.Errorf("principal row: %v", r)
				}
				out = append(out, r["principal_kind"].(string)+":"+r["principal_id"].(string))
			}
			return out, o
		}
		row := func(kind string, id uuid.UUID) string { return kind + ":" + id.String() }
		isClient := func(resp *http.Response) bool {
			o := jsonOf(t, resp)
			_, has := o["principals"]
			return o["id"] == cid && !has
		}
		events := func(related uuid.UUID) int64 {
			var n int64
			if err := gdb.Model(&directory.AuditEvent{}).Where("action = ? AND related_id = ?", "client.principals", related).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			return n
		}

		// carol: write on the client, read on staff/eng and below; erin: read on the client only.
		f.grant(uuid.MustParse(cid), f.carol.ID, access.Write, false)
		f.grant(f.eng.ID, f.carol.ID, access.Read, true)
		f.grant(uuid.MustParse(cid), f.erin.ID, access.Read, false)

		// A folder: its path is the folders above it.
		// Principal added: the answer is the client; the listing names eng by id and kind.
		if resp = add(f.eng.ID.String(), admin); resp.StatusCode != 200 || !isClient(resp) {
			t.Fatalf("add eng: %d", resp.StatusCode)
		}
		if got, o := rows(admin, ""); strings.Join(got, ",") != row("folder", f.eng.ID) || o["total"] != float64(1) || o["next"] != nil {
			t.Errorf("after eng: %v %v", got, o)
		}
		// Resolved through the search: its path is the folders above it.
		if p := jsonOf(t, f.req("GET", h, "/api/search?id="+f.eng.ID.String()+"&inactive=1", nil, carol))["items"].([]any); len(p) != 1 ||
			!equalNames(p[0].(map[string]any)["path"], "/", "staff") {
			t.Errorf("eng for carol: %v", p)
		}
		// Added twice: 200, unchanged, still one event.
		if resp := add(f.eng.ID.String(), admin); resp.StatusCode != 200 || events(f.eng.ID) != 1 {
			t.Errorf("add eng again: %d, %d events", resp.StatusCode, events(f.eng.ID))
		}
		if got, _ := rows(admin, ""); len(got) != 1 {
			t.Errorf("eng listed twice: %v", got)
		}
		// The group wiki, which carol cannot read: 403 for her, no path in what she sees.
		if resp := add(f.wiki.ID.String(), carol); resp.StatusCode != 403 {
			t.Errorf("carol adds wiki: %d", resp.StatusCode)
		}
		if resp := add(uuid.Must(uuid.NewV7()).String(), carol); resp.StatusCode != 403 {
			t.Errorf("carol adds a missing id: %d", resp.StatusCode)
		}
		if resp := add(f.wiki.ID.String(), admin); resp.StatusCode != 200 {
			t.Fatalf("admin adds wiki: %d", resp.StatusCode)
		}
		// Principals listed, readable or not: wiki (added last) first, by id and kind only.
		if got, o := rows(carol, ""); strings.Join(got, ",") != row("group", f.wiki.ID)+","+row("folder", f.eng.ID) || o["total"] != float64(2) {
			t.Errorf("principals for carol: %v %v", got, o)
		}
		// Filtered by text: wiki matches, but carol cannot read it; the admin can.
		if got, o := rows(carol, "?q=wik"); len(got) != 0 || o["total"] != float64(0) {
			t.Errorf("q=wik for carol: %v", got)
		}
		if got, _ := rows(admin, "?q=wik"); strings.Join(got, ",") != row("group", f.wiki.ID) {
			t.Errorf("q=wik for admin: %v", got)
		}
		// kind, repeatable; a bad kind is 400.
		if got, _ := rows(admin, "?kind=folder"); strings.Join(got, ",") != row("folder", f.eng.ID) {
			t.Errorf("kind=folder: %v", got)
		}
		if got, _ := rows(admin, "?kind=folder&kind=group"); len(got) != 2 {
			t.Errorf("kind=folder&kind=group: %v", got)
		}
		if resp := f.req("GET", h, principals+"?kind=team", nil, admin); resp.StatusCode != 400 {
			t.Errorf("kind=team: %d", resp.StatusCode)
		}
		// Paged by the principal's id; an unknown cursor is 400.
		got, o := rows(admin, "?limit=1")
		if len(got) != 1 || o["next"] != f.wiki.ID.String() || o["total"] != float64(2) {
			t.Errorf("page 1: %v %v", got, o)
		}
		if got, o := rows(admin, "?limit=1&after="+f.wiki.ID.String()); strings.Join(got, ",") != row("folder", f.eng.ID) || o["next"] != nil {
			t.Errorf("page 2: %v %v", got, o)
		}
		if resp := f.req("GET", h, principals+"?after="+f.alice.ID.String(), nil, admin); resp.StatusCode != 400 {
			t.Errorf("unknown cursor: %d", resp.StatusCode)
		}
		// Readable only: erin reads the client, carol cannot read finance's client.
		if got, _ := rows(erin, ""); len(got) != 2 {
			t.Errorf("principals for erin: %v", got)
		}
		if resp := f.req("GET", h, "/api/clients/"+other["id"].(string)+"/principals", nil, carol); resp.StatusCode != 404 {
			t.Errorf("principals of an unreadable client: %d", resp.StatusCode)
		}
		// The search's principal_of: readable principals only, neither listed nor counted otherwise.
		if p := jsonOf(t, f.req("GET", h, "/api/search?principal_of="+cid, nil, carol)); !equalNames(p["items"], "eng") || p["total"] != float64(1) {
			t.Errorf("principal_of for carol: %v", p)
		}
		if p := jsonOf(t, f.req("GET", h, "/api/search?principal_of="+cid+"&kind=group&q=wik", nil, admin)); !equalNames(p["items"], "wiki") {
			t.Errorf("principal_of&kind=group&q=wik: %v", p)
		}
		// The client carries no principals, neither as an object nor listed.
		if o := jsonOf(t, f.req("GET", h, "/api/objects/"+cid, nil, carol)); o["principals"] != nil {
			t.Errorf("principals in the object: %v", o["principals"])
		}
		for _, it := range jsonOf(t, f.req("GET", h, "/api/search?parent="+f.apps.ID.String(), nil, admin))["items"].([]any) {
			if _, has := it.(map[string]any)["principals"]; has {
				t.Errorf("principals in a listing: %v", it)
			}
		}
		// A client is not a principal.
		resp = add(other["id"].(string), admin)
		if e := jsonOf(t, resp); resp.StatusCode != 422 || e["field"] != "principal_id" {
			t.Errorf("client as principal: %d %v", resp.StatusCode, e)
		}
		// Without write: 403 both ways (erin reads the client).
		if resp := add(f.eng.ID.String(), erin); resp.StatusCode != 403 {
			t.Errorf("erin adds: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, principals+"/"+f.eng.ID.String(), nil, erin); resp.StatusCode != 403 {
			t.Errorf("erin removes: %d", resp.StatusCode)
		}

		// Two administrators from the same earlier read: admin adds staff, carol removes wiki
		// (which she cannot read). Both take effect.
		if resp := add(f.staff.ID.String(), admin); resp.StatusCode != 200 {
			t.Errorf("admin adds staff: %d", resp.StatusCode)
		}
		if resp = f.req("DELETE", h, principals+"/"+f.wiki.ID.String(), nil, carol); resp.StatusCode != 200 || !isClient(resp) {
			t.Errorf("carol removes wiki: %d", resp.StatusCode)
		}
		if got, _ := rows(admin, ""); strings.Join(got, ",") != row("folder", f.staff.ID)+","+row("folder", f.eng.ID) {
			t.Errorf("after both: %v", got)
		}
		if resp := f.req("DELETE", h, principals+"/"+f.wiki.ID.String(), nil, carol); resp.StatusCode != 404 {
			t.Errorf("remove unlisted: %d", resp.StatusCode)
		}

		// restricted is gone; so is the replace-the-list endpoint.
		if resp := f.req("PATCH", h, "/api/objects/"+cid, map[string]any{"restricted": true}, admin); resp.StatusCode != 400 {
			t.Errorf("patch restricted: %d", resp.StatusCode)
		}
		if resp := f.req("PUT", h, "/api/clients/"+cid+"/groups", map[string]any{"group_ids": []string{}}, admin); resp.StatusCode != 404 && resp.StatusCode != 405 {
			t.Errorf("PUT …/groups: %d", resp.StatusCode)
		}
	})
}

func equalNames(v any, want ...string) bool {
	return strings.Join(names(v), ",") == strings.Join(want, ",")
}

// TestMemberReadsGroupAPI: a member opens its group and the folders above it, and nothing beside
// them; Check a user explains the read as membership (member-reads-group).
func TestMemberReadsGroupAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		oncall, err := f.dir.CreateGroup(ctx, f.root, f.staff.ID, "oncall", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.CreateGroup(ctx, f.root, f.staff.ID, "finance-team", ""); err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddMember(ctx, f.root, oncall.ID, f.erin.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		admin, erin := f.login("admin"), f.login("erin")
		h := baseHost
		obj := func(id uuid.UUID) string { return "/api/objects/" + id.String() }
		for _, c := range []struct {
			what string
			id   uuid.UUID
			want int
		}{{"oncall", oncall.ID, 200}, {"staff", f.staff.ID, 200}, {"root", directory.RootID, 200},
			{"eng", f.eng.ID, 404}, {"alice", f.alice.ID, 404}, {"apps", f.apps.ID, 404}} {
			if resp := f.req("GET", h, obj(c.id), nil, erin); resp.StatusCode != c.want {
				t.Errorf("erin GET %s: %d, want %d", c.what, resp.StatusCode, c.want)
			}
		}
		if o := jsonOf(t, f.req("GET", h, obj(oncall.ID), nil, erin)); !equalStrings(o["permissions"], "read") {
			t.Errorf("oncall for erin: %v", o["permissions"])
		}
		p := jsonOf(t, f.req("GET", h, "/api/search?parent="+f.staff.ID.String(), nil, erin))
		if !equalNames(p["items"], "oncall") || p["total"] != float64(1) {
			t.Errorf("staff for erin: %v", p)
		}
		if roots := jsonOf(t, f.req("GET", h, "/api/session", nil, erin))["roots"]; roots != nil && len(roots.([]any)) != 0 {
			t.Errorf("erin's roots: %v", roots)
		}

		why := func(id uuid.UUID) map[string]any {
			return jsonOf(t, f.req("GET", h, obj(id)+"/effective?user="+f.erin.ID.String(), nil, admin))
		}
		if e := why(oncall.ID); !equalStrings(e["permissions"], "read") || len(e["entries"].([]any)) != 0 ||
			e["read_as_member"] != true || e["read_from_below"] != false {
			t.Errorf("erin on oncall: %v", e)
		}
		if e := why(f.staff.ID); e["read_as_member"] != false || e["read_from_below"] != true {
			t.Errorf("erin on staff: %v", e)
		}
	})
}

// TestReadUpwardsAPI: a delegate reads the folders above its objects and nothing beside them
// (read-upwards design.md Decisions 1, 4 to 6).
func TestReadUpwardsAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, carol, alice, erin := f.login("admin"), f.login("carol"), f.login("alice"), f.login("erin")
		h := baseHost
		obj := func(id uuid.UUID) string { return "/api/objects/" + id.String() }
		ctx := context.Background()
		sales, err := f.dir.CreateFolder(ctx, f.root, f.staff.ID, "sales")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.CreateGroup(ctx, f.root, f.staff.ID, "oncall", ""); err != nil {
			t.Fatal(err)
		}
		f.grant(f.eng.ID, f.carol.ID, access.Write, true)

		// Only the way down, each with read alone.
		for _, c := range []struct {
			folder uuid.UUID
			want   string
		}{{directory.RootID, "staff"}, {f.staff.ID, "eng"}} {
			p := jsonOf(t, f.req("GET", h, "/api/search?inactive=1&parent="+c.folder.String(), nil, carol))
			if !equalNames(p["items"], c.want) || p["total"] != float64(1) || p["next"] != nil {
				t.Errorf("children of %s: %v", c.want, p)
			}
		}
		if o := jsonOf(t, f.req("GET", h, obj(f.staff.ID), nil, carol)); !equalNames(o["path"], "/") || len(o["permissions"].([]any)) != 1 {
			t.Errorf("staff for carol: %v", o)
		}
		if resp := f.req("GET", h, obj(sales.ID), nil, carol); resp.StatusCode != 404 {
			t.Errorf("sales for carol: %d", resp.StatusCode)
		}
		if resp := f.req("PATCH", h, obj(f.staff.ID), map[string]any{"name": "x"}, carol); resp.StatusCode != 403 {
			t.Errorf("patch staff: %d", resp.StatusCode)
		}

		// Roots unchanged, now with their path; the root folder's path is [].
		s := jsonOf(t, f.req("GET", h, "/api/session", nil, carol))
		roots := s["roots"].([]any)
		if len(roots) != 1 || !equalNames(roots, "eng") || !equalNames(roots[0].(map[string]any)["path"], "/", "staff") {
			t.Errorf("carol's roots: %v", roots)
		}
		as := jsonOf(t, f.req("GET", h, "/api/session", nil, admin))["roots"].([]any)
		if p, ok := as[0].(map[string]any)["path"].([]any); len(as) != 1 || !ok || len(p) != 0 {
			t.Errorf("admin's roots: %v", as)
		}

		// Why: read from below, and not where an entry gives read.
		why := func(id uuid.UUID) map[string]any {
			return jsonOf(t, f.req("GET", h, obj(id)+"/effective?user="+f.carol.ID.String(), nil, admin))
		}
		if e := why(f.staff.ID); !equalStrings(e["permissions"], "read") || len(e["entries"].([]any)) != 0 || e["read_from_below"] != true {
			t.Errorf("carol on staff: %v", e)
		}
		if e := why(f.eng.ID); e["read_from_below"] != false {
			t.Errorf("carol on eng: %v", e)
		}

		// A folder above as principal of a grant on the delegated folder.
		f.grant(f.eng.ID, f.alice.ID, access.ACL, true)
		resp := f.req("POST", h, obj(f.eng.ID)+"/acl", map[string]any{"principal_id": f.staff.ID, "permission": "read"}, alice)
		if resp.StatusCode != 201 {
			t.Errorf("grant to staff: %d %s", resp.StatusCode, body(resp))
		}

		// A client owner with write alone admits the root folder (everybody).
		client := jsonOf(t, f.req("POST", h, "/api/folders/"+directory.RootID.String()+"/clients", map[string]any{
			"client_id": "tool", "display_name": "Tool", "confidential": true, "grant_types": []string{"client_credentials"}}, admin))
		cid := uuid.MustParse(client["id"].(string))
		f.grant(cid, f.erin.ID, access.Write, false)
		resp = f.req("POST", h, "/api/clients/"+cid.String()+"/principals", map[string]any{"principal_id": directory.RootID}, erin)
		if resp.StatusCode != 200 {
			t.Errorf("erin admits the root folder: %d", resp.StatusCode)
		}
		if p := jsonOf(t, f.req("GET", h, "/api/clients/"+cid.String()+"/principals", nil, erin))["items"].([]any); len(p) != 1 ||
			p[0].(map[string]any)["principal_id"] != directory.RootID.String() {
			t.Errorf("tool's principals: %v", p)
		}

		// Audit of a folder above: read upwards is no admin, so none of its events.
		if resp := f.req("GET", h, "/api/audit?object="+f.staff.ID.String(), nil, carol); resp.StatusCode != 403 {
			t.Errorf("staff's audit for carol: %d", resp.StatusCode)
		}
	})
}

func equalStrings(v any, want ...string) bool {
	var got []string
	items, _ := v.([]any)
	for _, it := range items {
		got = append(got, it.(string))
	}
	return strings.Join(got, ",") == strings.Join(want, ",")
}

// TestAdminUX covers the listing, reference and principal-ACL additions of admin-ux.
func TestAdminUX(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, carol, erin := f.login("admin"), f.login("carol"), f.login("erin")
		h := baseHost
		ctx := context.Background()
		get := func(target, cookie string) (int, map[string]any) {
			t.Helper()
			resp := f.req("GET", h, target, nil, cookie)
			if resp.StatusCode != 200 {
				return resp.StatusCode, jsonOf(t, resp)
			}
			return 200, jsonOf(t, resp)
		}
		ok := func(target, cookie string) map[string]any {
			t.Helper()
			code, v := get(target, cookie)
			if code != 200 {
				t.Fatalf("%s: %d %v", target, code, v)
			}
			return v
		}
		// carol: recursive credentials on staff/eng, members on wiki.
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(f.wiki.ID, f.carol.ID, access.Members, false)
		smith := "Alice Smith"
		if _, err := f.dir.UpdateUser(ctx, f.root, f.alice.ID, directory.UserPatch{DisplayName: &smith}); err != nil {
			t.Fatal(err)
		}

		// A kind with an empty q lists, paged to next: null.
		p := ok("/api/search?kind=user&limit=2", admin)
		if !equalNames(p["items"], "admin", "alice") || p["total"] != float64(4) || p["next"] == nil {
			t.Fatalf("page 1: %v", p)
		}
		p = ok("/api/search?kind=user&limit=2&after="+p["next"].(string), admin)
		if !equalNames(p["items"], "carol", "erin") || p["next"] != nil {
			t.Errorf("page 2: %v", p)
		}
		// Path on every result; a display-name match.
		p = ok("/api/search?kind=user&q=smith", admin)
		if items := p["items"].([]any); len(items) != 1 || !equalNames(items[0].(map[string]any)["path"], "/", "staff", "eng") {
			t.Errorf("smith: %v", p)
		}
		if items := ok("/api/search?q=smith", admin)["items"].([]any); len(items) != 1 || items[0].(map[string]any)["path"] == nil {
			t.Errorf("smith, every kind: %v", items)
		}
		// A delegated caller's full first page and total.
		if p := ok("/api/search?kind=user", carol); !equalNames(p["items"], "alice", "carol") || p["total"] != float64(2) {
			t.Errorf("carol's users: %v", p)
		}
		if p := ok("/api/search?kind=folder&limit=0", carol); p["total"] != float64(3) || len(p["items"].([]any)) != 0 {
			t.Errorf("carol's folders: %v", p)
		}
		// Refusals.
		for _, c := range []struct {
			target, cookie string
			code           int
			field          string
		}{
			{"/api/search?kind=user&after=" + f.erin.ID.String(), carol, 400, "after"},
			{"/api/search?kind=user&after=" + uuid.Must(uuid.NewV7()).String(), carol, 400, "after"},
			{"/api/search?q=ali&after=" + f.erin.ID.String(), admin, 400, "after"},
			{"/api/search?parent=" + f.staff.ID.String() + "&parent=" + f.apps.ID.String(), admin, 400, "parent"},
			{"/api/search?q=a&q=b", admin, 400, "q"},
			{"/api/search?kind=user&kind=person", admin, 400, "kind"},
			{"/api/search?id=x", admin, 400, "id"},
			{"/api/search?id=" + strings.Repeat(f.alice.ID.String()+"&id=", 100) + f.alice.ID.String(), admin, 400, "id"},
			{"/api/search?limit=-1", admin, 400, "limit"},
			{"/api/search?member_of=" + f.alice.ID.String(), admin, 403, ""},
			{"/api/search?member=" + f.wiki.ID.String(), admin, 403, ""},
			{"/api/search?principal_of=" + f.wiki.ID.String(), admin, 403, ""},
			{"/api/search?parent=" + f.alice.ID.String(), admin, 403, ""},
			{"/api/search?parent=" + f.finance.ID.String(), carol, 403, ""},
			{"/api/search?kind=user&limit=201", admin, 400, "limit"},
			{"/api/search?kind=person", admin, 400, "kind"},
			{"/api/search?kind=group&permission=owner", admin, 400, "permission"},
			{"/api/search?kind=user&under=" + f.finance.ID.String(), carol, 403, ""},
			{"/api/search?kind=user&under=" + f.alice.ID.String(), carol, 403, ""},
			{"/api/search?kind=user&under=" + uuid.Must(uuid.NewV7()).String(), carol, 403, ""},
		} {
			code, v := get(c.target, c.cookie)
			if code != c.code || (c.field != "" && v["field"] != c.field) {
				t.Errorf("%s: %d %v", c.target, code, v)
			}
		}
		if p := ok("/api/search?kind=user&under="+f.staff.ID.String(), admin); !equalNames(p["items"], "alice", "carol") {
			t.Errorf("under staff: %v", p)
		}
		if p := ok("/api/search?kind=group&permission=members", carol); !equalNames(p["items"], "wiki") {
			t.Errorf("groups with members for carol: %v", p)
		}

		// Members: paged, expiring; q on an unreadable member's email finds nothing.
		later := time.Date(2030, 1, 31, 0, 0, 0, 0, time.UTC)
		for _, m := range []struct {
			id  uuid.UUID
			exp *time.Time
		}{{f.alice.ID, &later}, {f.carol.ID, nil}, {f.erin.ID, nil}} {
			if err := f.dir.AddMember(ctx, f.root, f.wiki.ID, m.id, m.exp, "n"); err != nil {
				t.Fatal(err)
			}
		}
		members := "/api/groups/" + f.wiki.ID.String() + "/members"
		// rowsOf is the member ids of a page of membership rows, checking each row's shape: erin,
		// whom carol cannot read, comes without the note.
		memberIDs := func(p map[string]any) []string {
			var out []string
			for _, r := range p["items"].([]any) {
				r := r.(map[string]any)
				readable := r["member_user_id"] != f.erin.ID.String()
				if r["id"] == nil || r["group_id"] != f.wiki.ID.String() || r["created_at"] == nil ||
					(readable && (len(r) != 6 || r["note"] != "n")) || (!readable && (len(r) != 5 || r["note"] != nil)) {
					t.Errorf("membership row: %v", r)
				}
				out = append(out, r["member_user_id"].(string))
			}
			return out
		}
		// Newest first: erin, carol, then alice.
		p = ok(members+"?limit=2", carol)
		if got := memberIDs(p); strings.Join(got, ",") != f.erin.ID.String()+","+f.carol.ID.String() || p["total"] != float64(3) || p["next"] == nil {
			t.Fatalf("members page 1: %v", p)
		}
		p = ok(members+"?limit=2&after="+p["next"].(string), carol)
		if got := memberIDs(p); strings.Join(got, ",") != f.alice.ID.String() || p["next"] != nil {
			t.Fatalf("members page 2: %v", p)
		}
		// erin lies in apps, which carol cannot read: her row names her by id only, and resolving
		// the page through the search returns the readable members alone.
		resolved := ok("/api/search?inactive=1&limit=3&id="+f.erin.ID.String()+"&id="+f.carol.ID.String()+"&id="+f.alice.ID.String(), carol)
		if !equalNames(resolved["items"], "alice", "carol") || resolved["total"] != float64(2) {
			t.Errorf("resolved members: %v", resolved)
		}
		if m := resolved["items"].([]any)[0].(map[string]any); m["email"] != "alice@example.org" || !equalNames(m["path"], "/", "staff", "eng") || m["display_name"] != smith {
			t.Errorf("readable member: %v", m)
		}
		if p := ok(members+"?expiring=1", carol); strings.Join(memberIDs(p), ",") != f.alice.ID.String() || p["total"] != float64(1) {
			t.Errorf("expiring: %v", p)
		}
		for q, want := range map[string]int{"erin@example": 0, "erin": 0, "alice@example": 1, "": 3} {
			if p := ok(members+"?q="+q, carol); len(p["items"].([]any)) != want || p["total"] != float64(want) {
				t.Errorf("q=%s: %v", q, p)
			}
		}
		if p := ok(members+"?q=erin", admin); len(p["items"].([]any)) != 1 {
			t.Errorf("q=erin for admin: %v", p)
		}
		if code, v := get(members+"?after="+f.root.ID.String(), carol); code != 400 || v["field"] != "after" {
			t.Errorf("members cursor of a non-member: %d %v", code, v)
		}
		if code, v := get(members+"?expiring=1&expiring=1", carol); code != 400 || v["field"] != "expiring" {
			t.Errorf("expiring twice: %d %v", code, v)
		}
		// Memberships: rows naming the group by id.
		p = ok("/api/principals/"+f.alice.ID.String()+"/memberships", carol)
		if items := p["items"].([]any); len(items) != 1 || p["total"] != float64(1) || p["next"] != nil ||
			items[0].(map[string]any)["member_user_id"] != f.alice.ID.String() || items[0].(map[string]any)["group"] != nil ||
			items[0].(map[string]any)["note"] != "n" {
			t.Errorf("alice's memberships: %v", p)
		}

		// Principal ACL: eng-admins holds write on eng and admin on the root; alice is a member.
		engAdmins, err := f.dir.CreateGroup(ctx, f.root, f.eng.ID, "eng-admins", "Engineering administrators")
		if err != nil {
			t.Fatal(err)
		}
		if err := f.dir.AddMember(ctx, f.root, engAdmins.ID, f.alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		f.grant(f.eng.ID, engAdmins.ID, access.Write, true)
		f.grant(directory.RootID, engAdmins.ID, access.Read, true)
		f.grant(f.staff.ID, f.erin.ID, access.ACL, true) // acl below staff only
		acl := func(id uuid.UUID) string { return "/api/principals/" + id.String() + "/acl" }
		if items := ok(acl(engAdmins.ID), admin)["items"].([]any); len(items) != 2 {
			t.Errorf("admin sees: %v", items)
		}
		items := ok(acl(engAdmins.ID), erin)["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("erin sees: %v", items)
		}
		e := items[0].(map[string]any)
		if tg := e["target"].(map[string]any); tg["name"] != "eng" || tg["kind"] != "folder" || !equalNames(tg["path"], "/", "staff") || e["via"] != nil || e["permission"] != "write" {
			t.Errorf("erin's entry: %v", e)
		}
		client := jsonOf(t, f.req("POST", h, "/api/folders/"+directory.RootID.String()+"/clients", map[string]any{
			"client_id": "app", "display_name": "App", "confidential": true, "grant_types": []string{"client_credentials"}}, admin))
		for _, c := range []struct {
			target, cookie string
			code           int
		}{
			{acl(uuid.MustParse(client["id"].(string))), admin, 404},
			{acl(f.erin.ID), carol, 404},
			{acl(f.alice.ID) + "?scope=some", admin, 400},
		} {
			if code, _ := get(c.target, c.cookie); code != c.code {
				t.Errorf("%s: %d", c.target, code)
			}
		}
		if items := ok(acl(f.alice.ID), admin)["items"].([]any); len(items) != 0 {
			t.Errorf("alice direct: %v", items)
		}
		items = ok(acl(f.alice.ID)+"?scope=all", admin)["items"].([]any)
		var vias []string
		for _, it := range items {
			if v, ok := it.(map[string]any)["via"].(map[string]any); ok {
				vias = append(vias, v["name"].(string))
			}
		}
		// The root entry (path first), eng-admins' write on eng; plus the bootstrap's admins on the
		// root does not apply to alice; carol's and erin's entries name others.
		if strings.Join(vias, ",") != "eng-admins,eng-admins" {
			t.Errorf("alice all: %v", items)
		}

		// Audit: a deleted target keeps its recorded name; actors are references.
		dave, err := f.dir.CreateUser(ctx, f.root, f.staff.ID, directory.UserInput{Username: "dave", Email: "dave@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if resp := f.req("DELETE", h, "/api/objects/"+dave.ID.String(), nil, admin); resp.StatusCode != 204 {
			t.Fatalf("delete dave: %d", resp.StatusCode)
		}
		var del, actor map[string]any
		for _, ev := range ok("/api/audit?limit=200", admin)["items"].([]any) {
			ev := ev.(map[string]any)
			if ev["action"] == "user.delete" {
				del, actor = ev["target"].(map[string]any), ev["actor"].(map[string]any)
			}
		}
		if del["name"] != "dave" || del["deleted"] != true || del["kind"] != "user" || actor["name"] != "admin" || actor["path"] == nil {
			t.Errorf("deleted target: %v, actor %v", del, actor)
		}
		f.grant(f.alice.ID, f.carol.ID, access.Admin, false)
		ev := ok("/api/audit?object="+f.alice.ID.String()+"&limit=200", carol)["items"].([]any)
		for _, e := range ev {
			e := e.(map[string]any)
			if tg := e["target"].(map[string]any); tg["deleted"] != nil {
				t.Errorf("deleted in an object's trail: %v", e)
			}
			if a := e["actor"].(map[string]any); a["name"] == "admin" && (a["path"] != nil || a["deleted"] != nil) {
				t.Errorf("unreadable actor for carol: %v", a)
			}
		}
	})
}

// The administration follows the sign-in setting without an admin URL; the profile does not.
func TestAdminPolicyOneHost(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		alice, carol := f.login("alice"), f.login("carol")
		if _, _, err := f.a.AddTOTPForTest(ctx, f.alice); err != nil {
			t.Fatal(err)
		}
		if resp := f.req("GET", baseHost, "/api/session", nil, alice); resp.StatusCode != 200 {
			t.Errorf("meeting the setting: %d", resp.StatusCode)
		}

		// The built-in second factors: no caller; My profile follows the server's setting too
		// (sign-in-requirement design.md Decision 6), the idp session kept.
		setSecondFactors(t, f.dir, "totp", "passkey")
		if resp := f.req("GET", baseHost, "/api/session", nil, alice); resp.StatusCode != 401 {
			t.Errorf("pwd admin session as caller: %d", resp.StatusCode)
		}
		if resp := f.req("GET", baseHost, "/api/me", nil, alice); resp.StatusCode != 401 {
			t.Errorf("profile short of the setting: %d", resp.StatusCode)
		}
		// Entering again: alice has a factor, the step-up (passkey-matrix design.md Decision 8);
		// carol has none, the page linking to the enrolment.
		start := func() *url.URL {
			resp := f.req("GET", baseHost, "/admin/", nil, alice)
			if resp.StatusCode != 303 || resp.Header.Get("Location") != adminEntry+"?return=/admin/" {
				t.Fatalf("gate: %d %s", resp.StatusCode, resp.Header.Get("Location"))
			}
			loc, _ := url.Parse(f.req("GET", baseHost, adminEntry+"?return=/admin/", nil).Header.Get("Location"))
			return loc
		}
		if resp := f.req("GET", baseHost, start().RequestURI(), nil, alice); resp.StatusCode != 303 || !strings.HasPrefix(resp.Header.Get("Location"), "/login/mfa?return=") {
			t.Errorf("alice: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		resp := f.req("GET", baseHost, start().RequestURI(), nil, carol)
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		if resp.StatusCode != 403 || !strings.Contains(b.String(), "requires two-step sign-in.") ||
			!strings.Contains(b.String(), `href="/login?enrol=second-factor&amp;return=%2Foauth2%2Fauthorize`) {
			t.Errorf("carol: %d %s", resp.StatusCode, b.String())
		}
		// An admin session made with a second factor passes, and is checked on every request.
		// (Both of the browser's sessions, My profile's and the admin app's, as if signed in so.)
		idp, _, _ := strings.Cut(alice, "; ")
		f.signedInAs(idp, "pwd otp mfa", "password totp")
		admin := f.enter(idp)
		if resp := f.req("GET", baseHost, "/admin/", nil, admin); resp.StatusCode != 200 {
			t.Errorf("mfa admin session: %d", resp.StatusCode)
		}
		if resp := f.req("GET", baseHost, "/api/session", nil, admin); resp.StatusCode != 200 {
			t.Errorf("mfa admin session as caller: %d", resp.StatusCode)
		}
		// The admin app narrowed to passkeys: no caller, the idp session kept for the profile.
		passkey := []string{"passkey"}
		setPolicy(t, f.dir, directory.PolicyPatch{AdminSecondFactorMethods: directory.Change[[]string]{Set: true, Value: &passkey}})
		if resp := f.req("GET", baseHost, "/api/session", nil, admin); resp.StatusCode != 401 {
			t.Errorf("after narrowing the admin app: %d", resp.StatusCode)
		}
		if resp := f.req("GET", baseHost, "/api/me", nil, idp); resp.StatusCode != 200 {
			t.Errorf("profile after the admin app's 401: %d", resp.StatusCode)
		}
		setSecondFactors(t, f.dir, "passkey")
		if resp := f.req("GET", baseHost, "/api/session", nil, admin); resp.StatusCode != 401 {
			t.Errorf("after switching the authenticator app off: %d", resp.StatusCode)
		}
	})
}

// On the admin host, an admin session short of the setting is refused, and its sign-out ends
// the admin session only.
func TestAdminHostPolicy(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		alice, session := f.enterAs("alice", f.signIn("alice"))
		if session == "" {
			t.Fatal("no admin session")
		}
		if resp := f.req("GET", adminHost, "/api/session", nil, session); resp.StatusCode != 200 {
			t.Fatalf("admin session: %d", resp.StatusCode)
		}

		setSecondFactors(t, f.dir, "totp", "passkey")
		if resp := f.req("GET", adminHost, "/api/session", nil, session); resp.StatusCode != 401 {
			t.Errorf("after raising: %d", resp.StatusCode)
		}
		resp := f.req("POST", adminHost, "/admin/logout", nil, session)
		if resp.StatusCode != 303 || resp.Header.Get("Location") != adminEntry {
			t.Errorf("logout: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		raw := strings.TrimPrefix(alice, cookieName+"=")
		if cur, _ := f.a.Session(context.Background(), raw, directory.AdminClientID.String()); cur != nil {
			t.Error("the admin app's session after the admin sign-out")
		}
		if cur, _ := f.a.Session(context.Background(), raw, auth.AppProfile); cur == nil {
			t.Error("My profile's session ended by the admin sign-out")
		}
		var n int64
		if err := gdb.Table("grants").Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%d sign-ins left: %v", n, err)
		}
	})
}

func TestApproveAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h := baseHost
		admin, carol := f.login("admin"), f.login("carol")
		nina, err := f.dir.SignUpUser(ctx, uuid.Must(uuid.NewV7()), f.eng.ID, directory.UserInput{Username: "nina", Email: "nina@example.org", DisplayName: "Nina Ruiz"}, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		f.grant(f.eng.ID, f.carol.ID, access.Read, true)
		approve := "/api/users/" + nina.ID.String() + "/approve"

		// approved_at in answers: null while awaiting, inactive.
		if m := jsonOf(t, f.req("GET", h, "/api/objects/"+nina.ID.String(), nil, admin)); m["approved_at"] != nil || m["active"] != false {
			t.Errorf("awaiting object: %v", m)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, admin)); m["approved_at"] == nil {
			t.Errorf("alice without approved_at: %v", m)
		}
		// Search: hidden by default, alone with awaiting=1 (inactive or not); other kinds stay.
		names := func(m map[string]any) []string {
			var out []string
			items, _ := m["items"].([]any)
			for _, it := range items {
				out = append(out, it.(map[string]any)["name"].(string))
			}
			return out
		}
		if got := names(jsonOf(t, f.req("GET", h, "/api/search?kind=user&limit=50", nil, admin))); slices.Contains(got, "nina") {
			t.Errorf("default list: %v", got)
		}
		if got := names(jsonOf(t, f.req("GET", h, "/api/search?kind=user&awaiting=1&inactive=1", nil, admin))); !slices.Equal(got, []string{"nina"}) {
			t.Errorf("awaiting list: %v", got)
		}
		if got := names(jsonOf(t, f.req("GET", h, "/api/search?kind=user&awaiting=1&inactive=0", nil, admin))); !slices.Equal(got, []string{"nina"}) {
			t.Errorf("awaiting without inactive: %v", got)
		}
		if got := names(jsonOf(t, f.req("GET", h, "/api/search?kind=user&kind=group&awaiting=1", nil, admin))); !slices.Equal(got, []string{"nina", "admins", "wiki"}) {
			t.Errorf("awaiting with groups: %v", got)
		}
		if resp := f.req("GET", h, "/api/search?kind=user&awaiting=2", nil, admin); resp.StatusCode != 400 {
			t.Errorf("awaiting=2: %d", resp.StatusCode)
		}

		// carol holds only read: 403, still awaiting.
		if resp := f.req("POST", h, approve, nil, carol); resp.StatusCode != 403 {
			t.Errorf("without write: %d", resp.StatusCode)
		}
		resp := f.req("POST", h, approve, nil, admin)
		if m := jsonOf(t, resp); resp.StatusCode != 200 || m["active"] != true || m["approved_at"] == nil {
			t.Fatalf("approve: %d %v", resp.StatusCode, m)
		}
		var evs []directory.AuditEvent
		gdb.Where("action = ? AND target_id = ?", "user.approve", nina.ID).Find(&evs)
		if len(evs) != 1 || evs[0].ActorName != "admin" {
			t.Errorf("events: %+v", evs)
		}
		if len(f.mail.sent) != 1 || f.mail.sent[0].Template != "signup-approved" || f.mail.sent[0].To != "nina@example.org" {
			t.Errorf("mail: %+v", f.mail.sent)
		}
		resp = f.req("POST", h, approve, nil, admin)
		if code, _, _ := errOf(t, resp); resp.StatusCode != 409 || code != "not_awaiting" {
			t.Errorf("again: %d %s", resp.StatusCode, code)
		}
	})
}

// TestUserFactors: a reader sees a user's factor kinds and passkey count on the object, in listings and
// on member references it can read, and never a passkey's name or id (user-factor-status).
func TestUserFactors(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		f.grant(f.eng.ID, f.carol.ID, access.Read, true)
		f.grant(f.wiki.ID, f.carol.ID, access.Read, false)
		carol, h := f.login("carol"), baseHost
		now := time.Now().UTC().Truncate(time.Microsecond)
		if err := gdb.Exec("INSERT INTO totp_secrets (user_id, secret, last_step, created_at) VALUES (?, ?, ?, ?)", f.alice.ID, "x", 0, now).Error; err != nil {
			t.Fatal(err)
		}
		var keyIDs []string
		for _, name := range []string{"MacBook", "Phone"} {
			id := uuid.Must(uuid.NewV7())
			keyIDs = append(keyIDs, id.String())
			if err := gdb.Create(&auth.Passkey{ID: id, UserID: f.alice.ID, Name: name, CredentialID: "cred-" + name, CredentialKey: id.String(),
				PublicKey: []byte{1}, CreatedAt: now}).Error; err != nil {
				t.Fatal(err)
			}
		}
		for _, u := range []uuid.UUID{f.alice.ID, f.erin.ID} {
			if err := f.dir.AddMember(ctx, f.root, f.wiki.ID, u, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		want := "map[passkeys:2 passkeys_used_at:<nil> totp:true totp_used_at:<nil>]"
		check := func(what, body string) {
			t.Helper()
			for _, secret := range append(keyIDs, "MacBook", "Phone", "cred-") {
				if strings.Contains(body, secret) {
					t.Errorf("%s carries %q", what, secret)
				}
			}
		}
		resp := f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, carol)
		b, _ := io.ReadAll(resp.Body)
		var o map[string]any
		_ = json.Unmarshal(b, &o)
		if o["second_factor"] != true || fmt.Sprint(o["factors"]) != want {
			t.Errorf("alice: %v %v", o["second_factor"], o["factors"])
		}
		check("object", string(b))

		resp = f.req("GET", h, "/api/search?inactive=1&parent="+f.eng.ID.String(), nil, carol)
		b, _ = io.ReadAll(resp.Body)
		var kids struct{ Items []map[string]any }
		_ = json.Unmarshal(b, &kids)
		found := false
		for _, it := range kids.Items {
			if it["name"] == "alice" {
				found = fmt.Sprint(it["factors"]) == want
			}
		}
		if !found {
			t.Errorf("children: %s", b)
		}
		check("children", string(b))

		// Members: rows by id; the factors come with the resolving search, readable members only.
		resp = f.req("GET", h, "/api/groups/"+f.wiki.ID.String()+"/members", nil, carol)
		b, _ = io.ReadAll(resp.Body)
		check("members", string(b))
		if strings.Contains(string(b), "factors") {
			t.Errorf("members carry factors: %s", b)
		}
		resp = f.req("GET", h, "/api/search?inactive=1&id="+f.alice.ID.String()+"&id="+f.erin.ID.String(), nil, carol)
		b, _ = io.ReadAll(resp.Body)
		var resolved struct{ Items []map[string]any }
		_ = json.Unmarshal(b, &resolved)
		if len(resolved.Items) != 1 || resolved.Items[0]["id"] != f.alice.ID.String() || fmt.Sprint(resolved.Items[0]["factors"]) != want {
			t.Errorf("resolved members: %s", b) // erin, unreadable to carol, is absent
		}
		check("resolved members", string(b))
	})
}

// TestUserEmailVerified: the flag is read on objects, listings and member references, never
// written through the API; a reset needs credentials, not write, and is sent to an unverified
// address (email-verification design.md Decisions 9, 10, 11).
func TestUserEmailVerified(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h, admin := baseHost, f.login("admin")
		dave, err := f.dir.CreateUser(ctx, f.root, f.eng.ID, directory.UserInput{Username: "dave", Email: "dave@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range []uuid.UUID{f.alice.ID, dave.ID} {
			if err := f.dir.AddMember(ctx, f.root, f.wiki.ID, u, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		if o := jsonOf(t, f.req("GET", h, "/api/objects/"+dave.ID.String(), nil, admin)); o["email_verified"] != false {
			t.Errorf("dave: %v", o["email_verified"])
		}
		if o := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, admin)); o["email_verified"] != true {
			t.Errorf("alice: %v", o["email_verified"])
		}
		resp := f.req("GET", h, "/api/search?inactive=1&parent="+f.eng.ID.String(), nil, admin)
		var kids struct{ Items []map[string]any }
		_ = json.NewDecoder(resp.Body).Decode(&kids)
		for _, it := range kids.Items {
			if it["kind"] == "user" && it["email_verified"] != (it["name"] != "dave") {
				t.Errorf("children: %s %v", it["name"], it["email_verified"])
			}
		}
		resp = f.req("GET", h, "/api/search?member_of="+f.wiki.ID.String(), nil, admin)
		var members struct{ Items []map[string]any }
		_ = json.NewDecoder(resp.Body).Decode(&members)
		if len(members.Items) != 2 {
			t.Fatalf("members: %v", members)
		}
		for _, m := range members.Items {
			if m["email_verified"] != (m["id"] != dave.ID.String()) {
				t.Errorf("member %v: %v", m["name"], m["email_verified"])
			}
		}

		// Not settable.
		resp = f.req("PATCH", h, "/api/objects/"+dave.ID.String(), map[string]any{"email_verified": true}, admin)
		if resp.StatusCode != 400 {
			t.Errorf("patch email_verified: %d", resp.StatusCode)
		}
		if u, _ := f.dir.User(ctx, dave.ID); u.EmailVerified {
			t.Error("verified through the API")
		}
		// Nor on creation: the user is not created.
		resp = f.req("POST", h, "/api/folders/"+f.eng.ID.String()+"/users",
			map[string]any{"username": "ella", "email": "ella@example.org", "email_verified": true}, admin)
		if resp.StatusCode != 400 {
			t.Errorf("create with email_verified: %d", resp.StatusCode)
		}
		if _, err := f.dir.UserByLogin(ctx, "ella"); err == nil {
			t.Error("user created with email_verified in the body")
		}

		// write alone sends no sign-in; credentials does, to the unverified address.
		f.grant(f.eng.ID, f.carol.ID, access.Write, true)
		carol := f.login("carol")
		send := "/api/users/" + dave.ID.String() + "/sign-in-mail"
		if resp := f.req("POST", h, send, nil, carol); resp.StatusCode != 403 || len(f.mail.sent) != 0 {
			t.Errorf("send sign-in with write only: %d, %d mails", resp.StatusCode, len(f.mail.sent))
		}
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		if resp := f.req("POST", h, send, nil, carol); resp.StatusCode != 202 || len(f.mail.sent) != 1 || f.mail.sent[0].To != "dave@example.org" {
			t.Errorf("send sign-in with credentials: %d, %d mails", resp.StatusCode, len(f.mail.sent))
		}
	})
}

// TestFolderChildren: the children listing is paged by the listing cursor, filtered by the read
// reach in SQL, and lists users of every state (folder-children-pagination design.md Decisions 1–6).
func TestFolderChildren(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h, admin, carol := baseHost, f.login("admin"), f.login("carol")
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		f.grant(f.apps.ID, f.carol.ID, access.Read, false)
		children := func(folder uuid.UUID, query, cookie string) (int, map[string]any) {
			t.Helper()
			resp := f.req("GET", h, "/api/search?inactive=1&parent="+folder.String()+strings.Replace(query, "?", "&", 1), nil, cookie)
			return resp.StatusCode, jsonOf(t, resp)
		}
		mk := func(folder uuid.UUID, name string, enabled bool) directory.User {
			t.Helper()
			u, err := f.dir.CreateUser(ctx, f.root, folder, directory.UserInput{Username: name, Email: name + "@example.org", Enabled: enabled})
			if err != nil {
				t.Fatal(err)
			}
			return u
		}

		// 300 users in staff that carol cannot read: she sees eng alone, counted alone.
		for i := range 300 {
			mk(f.staff.ID, fmt.Sprintf("s%03d", i), true)
		}
		if code, p := children(f.staff.ID, "", carol); code != 200 || !equalNames(p["items"], "eng") || p["next"] != nil || p["total"] != float64(1) {
			t.Errorf("staff for carol: %d %v %v", code, names(p["items"]), p["total"])
		}
		// apps: carol reads the folder, not erin in it.
		if code, p := children(f.apps.ID, "", carol); code != 200 || len(p["items"].([]any)) != 0 || p["next"] != nil || p["total"] != float64(0) {
			t.Errorf("apps for carol: %d %v", code, p)
		}

		// The default page of 50 out of 60.
		for i := range 60 {
			mk(f.finance.ID, fmt.Sprintf("f%02d", i), true)
		}
		// The default page: users active by default, as inactive=1 lists them all here.
		if p := jsonOf(t, f.req("GET", h, "/api/search?parent="+f.finance.ID.String(), nil, admin)); len(p["items"].([]any)) != 50 || p["total"] != float64(60) || p["next"] == nil {
			t.Errorf("finance without inactive: %v %v", len(p["items"].([]any)), p["total"])
		}
		code, p := children(f.finance.ID, "", admin)
		if items := names(p["items"]); code != 200 || len(items) != 50 || items[0] != "f00" || items[49] != "f49" || p["next"] == nil || p["total"] != float64(60) {
			t.Errorf("finance: %d %v %v %v", code, len(items), p["next"], p["total"])
		}
		code, p = children(f.finance.ID, "?after="+p["next"].(string), admin)
		if items := names(p["items"]); code != 200 || len(items) != 10 || items[0] != "f50" || p["next"] != nil || p["total"] != float64(60) {
			t.Errorf("finance, page 2: %d %v %v", code, items, p["next"])
		}

		// limit=2 across kinds in eng (folder qa, users alice, carol, dave disabled, nina awaiting,
		// group oncall); inactive users listed.
		if _, err := f.dir.CreateFolder(ctx, f.root, f.eng.ID, "qa"); err != nil {
			t.Fatal(err)
		}
		mk(f.eng.ID, "dave", false)
		nina := mk(f.eng.ID, "nina", true)
		if err := gdb.Table("directory_objects").Where("id = ?", nina.ID).Update("approved_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := f.dir.CreateGroup(ctx, f.root, f.eng.ID, "oncall", ""); err != nil {
			t.Fatal(err)
		}
		var got []string
		query := "?limit=2"
		for range 4 {
			code, p := children(f.eng.ID, query, admin)
			if code != 200 || p["total"] != float64(6) {
				t.Fatalf("eng %s: %d %v", query, code, p)
			}
			got = append(got, strings.Join(names(p["items"]), ","))
			if p["next"] == nil {
				break
			}
			query = "?limit=2&after=" + p["next"].(string)
		}
		if strings.Join(got, "|") != "qa,alice|carol,dave|nina,oncall" {
			t.Errorf("eng paged: %v", got)
		}

		// Refusals, each naming its parameter.
		for _, c := range []struct{ query, cookie, field string }{
			{"?limit=-1", admin, "limit"}, {"?limit=201", admin, "limit"}, {"?limit=x", admin, "limit"},
			{"?after=x", admin, "after"},
			{"?after=" + f.erin.ID.String(), admin, "after"},               // another folder
			{"?after=" + uuid.Must(uuid.NewV7()).String(), admin, "after"}, // nothing
		} {
			if code, v := children(f.eng.ID, c.query, c.cookie); code != 400 || v["field"] != c.field {
				t.Errorf("eng%s: %d %v", c.query, code, v)
			}
		}
		// A cursor carol cannot read: a user of staff.
		s0, err := f.dir.UserByLogin(ctx, "s000")
		if err != nil {
			t.Fatal(err)
		}
		if code, v := children(f.staff.ID, "?after="+s0.ID.String(), carol); code != 400 || v["field"] != "after" {
			t.Errorf("staff after an unreadable user for carol: %d %v", code, v)
		}
		// limit=0: the total alone.
		if code, p := children(f.eng.ID, "?limit=0", admin); code != 200 || len(p["items"].([]any)) != 0 || p["total"] != float64(6) {
			t.Errorf("eng limit=0: %d %v", code, p)
		}
		// Child moved between pages: the cursor names alice, moved to apps since.
		_, p = children(f.eng.ID, "?limit=2", admin)
		if p["next"] != f.alice.ID.String() {
			t.Fatalf("eng next: %v", p["next"])
		}
		if err := f.dir.Move(ctx, f.root, f.alice.ID, f.apps.ID); err != nil {
			t.Fatal(err)
		}
		if code, v := children(f.eng.ID, "?limit=2&after="+f.alice.ID.String(), admin); code != 400 || v["field"] != "after" {
			t.Errorf("after a moved child: %d %v", code, v)
		}
		// The children endpoint is gone.
		if resp := f.req("GET", h, "/api/folders/"+f.eng.ID.String()+"/children", nil, admin); resp.StatusCode != 404 {
			t.Errorf("children endpoint: %d", resp.StatusCode)
		}
	})
}

// codeUsed reports whether the grant of an authorization code has been redeemed.
func codeUsed(t *testing.T, gdb *gorm.DB, code string) bool {
	t.Helper()
	sum := sha256.Sum256([]byte(code))
	var all, used int64
	q := gdb.Table("grants").Where("code_hash = ?", hex.EncodeToString(sum[:]))
	if err := q.Session(&gorm.Session{}).Count(&all).Error; err != nil || all != 1 {
		t.Fatalf("grant of code: %v %d", err, all)
	}
	if err := q.Where("code_used_at IS NOT NULL").Count(&used).Error; err != nil {
		t.Fatal(err)
	}
	return used == 1
}

// TestAdminFlowRestart: a callback without a valid flow cookie restarts the admin sign-in once
// (admin-flow-restart).
func TestAdminFlowRestart(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		alice, carol := f.login("alice"), f.login("carol")

		// start begins a flow (target is /admin/login or /admin/login?restart=1) and returns the flow
		// cookie and the authorize URL.
		start := func(target string) (string, *url.URL) {
			t.Helper()
			resp := f.req("GET", adminHost, target, nil)
			loc, _ := url.Parse(resp.Header.Get("Location"))
			if resp.StatusCode != 303 || loc.Host != baseHost || loc.Query().Get("client_id") != "idp-admin" {
				t.Fatalf("start: %d %s", resp.StatusCode, loc)
			}
			name := adminFlowPrefix + loc.Query().Get("state")[:8]
			v, ok := cookieValue(resp, name)
			if !ok {
				t.Fatal("no flow cookie")
			}
			return name + "=" + v, loc
		}
		// authorize runs the authorize request with an idp session and returns the callback.
		authorize := func(loc *url.URL, session string) *url.URL {
			t.Helper()
			resp := f.req("GET", baseHost, loc.RequestURI(), nil, session)
			cb, _ := url.Parse(resp.Header.Get("Location"))
			if resp.StatusCode != 303 || cb.Host != adminHost || cb.Query().Get("code") == "" {
				t.Fatalf("authorize: %d %s", resp.StatusCode, cb)
			}
			return cb
		}
		// browse follows redirects from an admin host path like a browser holding session on
		// the base host; with keep it keeps the admin host's cookies, without it none. It returns
		// the last response, the admin host paths requested and the admin host's cookies.
		browse := func(target, session string, keep bool) (*http.Response, []string, map[string]string) {
			t.Helper()
			jar := map[string]string{}
			var paths []string
			u, _ := url.Parse("https://" + adminHost + target)
			for range 10 {
				var resp *http.Response
				if u.Host == adminHost {
					paths = append(paths, u.RequestURI())
					var cs []string
					for k, v := range jar {
						cs = append(cs, k+"="+v)
					}
					resp = f.req("GET", adminHost, u.RequestURI(), nil, cs...)
					if keep {
						for _, c := range resp.Cookies() {
							if c.MaxAge < 0 {
								delete(jar, c.Name)
							} else {
								jar[c.Name] = c.Value
							}
						}
					}
				} else {
					resp = f.req("GET", u.Host, u.RequestURI(), nil, session)
				}
				if resp.StatusCode != 303 {
					return resp, paths, jar
				}
				u, _ = u.Parse(resp.Header.Get("Location"))
			}
			t.Fatalf("redirect loop: %v", paths)
			return nil, nil, nil
		}
		restarts := func(paths []string) int {
			n := 0
			for _, p := range paths {
				if p == "/admin/login?restart=1" {
					n++
				}
			}
			return n
		}

		// Expired flow cookie: the callback arrives without it and the sign-in restarts.
		_, loc := start("/admin/login?return=/admin/folders")
		cb := authorize(loc, alice)
		resp := f.req("GET", adminHost, cb.RequestURI(), nil)
		if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 303 || set || resp.Header.Get("Location") != "/admin/login?restart=1" {
			t.Fatalf("expired flow: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if len(resp.Cookies()) != 0 {
			t.Errorf("restart set cookies: %v", resp.Cookies())
		}
		flow, loc2 := start("/admin/login?restart=1")
		if !strings.HasSuffix(loc2.Query().Get("state"), restartMark) {
			t.Errorf("restarted state: %s", loc2.Query().Get("state"))
		}
		cb2 := authorize(loc2, alice)
		resp = f.req("GET", adminHost, cb2.RequestURI(), nil, flow)
		v, ok := cookieValue(resp, adminCookie)
		if resp.StatusCode != 303 || !ok || resp.Header.Get("Location") != "/admin/" {
			t.Fatalf("restarted callback: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if s := jsonOf(t, f.req("GET", adminHost, "/api/session", nil, adminCookie+"="+v)); s["user"].(map[string]any)["username"] != "alice" {
			t.Errorf("session: %v", s)
		}
		if codeUsed(t, gdb, cb.Query().Get("code")) || !codeUsed(t, gdb, cb2.Query().Get("code")) {
			t.Error("expired flow: wrong code redeemed")
		}

		// Cookies blocked on the admin host: exactly one restart, then the error page.
		resp, paths, _ := browse("/admin/login", alice, false)
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 400 || resp.Header.Get("Location") != "" || !strings.Contains(string(body), msgAdminFailed) || restarts(paths) != 1 {
			t.Errorf("cookies blocked: %d %v", resp.StatusCode, paths)
		}

		// Forged callback (login CSRF): carol's code and state with alice's cookies only.
		carolFlow, carolLoc := start("/admin/login")
		carolCB := authorize(carolLoc, carol)
		resp = f.req("GET", adminHost, carolCB.RequestURI(), nil, alice)
		if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 303 || set || resp.Header.Get("Location") != "/admin/login?restart=1" {
			t.Fatalf("forged callback: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
		if codeUsed(t, gdb, carolCB.Query().Get("code")) {
			t.Error("forged callback: carol's code redeemed")
		}
		resp, paths, jar := browse("/admin/login?restart=1", alice, true)
		if resp.StatusCode != 200 || jar[adminCookie] == "" || restarts(paths) != 1 {
			t.Fatalf("after the forged callback: %d %v", resp.StatusCode, paths)
		}
		if s := jsonOf(t, f.req("GET", adminHost, "/api/session", nil, adminCookie+"="+jar[adminCookie])); s["user"].(map[string]any)["username"] != "alice" {
			t.Errorf("session after the forged callback: %v", s)
		}
		resp = f.req("GET", adminHost, carolCB.RequestURI(), nil, carolFlow)
		if v, ok := cookieValue(resp, adminCookie); resp.StatusCode != 303 || !ok {
			t.Errorf("carol's own callback: %d", resp.StatusCode)
		} else if s := jsonOf(t, f.req("GET", adminHost, "/api/session", nil, adminCookie+"="+v)); s["user"].(map[string]any)["username"] != "carol" {
			t.Errorf("carol's session: %v", s)
		}

		// Refusals and a wrong issuer stay the error page; an unreadable cookie restarts.
		_, loc = start("/admin/login")
		state := loc.Query().Get("state")
		for _, x := range []struct {
			name, query string
			want        int
		}{
			{"error", url.Values{"error": {"access_denied"}, "state": {state}, "iss": {testIssuer}}.Encode(), 400},
			{"wrong iss", url.Values{"code": {"x"}, "state": {state}, "iss": {"https://other.example"}}.Encode(), 400},
		} {
			if resp := f.req("GET", adminHost, "/admin/login/callback?"+x.query, nil); resp.StatusCode != x.want {
				t.Errorf("%s: %d", x.name, resp.StatusCode)
			}
		}
		foreign, err := testKeys.Seal("idp/other", adminFlow{State: state, Verifier: "v", Return: "/admin/"}, adminFlowTTL)
		if err != nil {
			t.Fatal(err)
		}
		resp = f.req("GET", adminHost, "/admin/login/callback?"+url.Values{"code": {"x"}, "state": {state}, "iss": {testIssuer}}.Encode(), nil,
			adminFlowPrefix+state[:8]+"="+foreign)
		if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 303 || set || resp.Header.Get("Location") != "/admin/login?restart=1" {
			t.Errorf("unreadable cookie: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}

		// A flow cookie the browser still sends after its seal expired (a clock that let it live):
		// a restart for an unmarked flow, the error page for a marked one; its code is not redeemed.
		for _, x := range []struct {
			target string
			want   int
		}{{"/admin/login", 303}, {"/admin/login?restart=1", 400}} {
			_, loc := start(x.target)
			cb := authorize(loc, alice)
			st := cb.Query().Get("state")
			expired, err := testKeys.Seal(adminFlowPurpose, adminFlow{State: st, Verifier: "v", Return: "/admin/"}, -time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			resp := f.req("GET", adminHost, cb.RequestURI(), nil, adminFlowPrefix+st[:8]+"="+expired)
			if _, set := cookieValue(resp, adminCookie); resp.StatusCode != x.want || set {
				t.Errorf("expired seal %s: %d %s", x.target, resp.StatusCode, resp.Header.Get("Location"))
			}
			if codeUsed(t, gdb, cb.Query().Get("code")) {
				t.Errorf("expired seal %s: code redeemed", x.target)
			}
		}

		// A valid flow whose code AdminSignIn refuses (replayed after use) is the error page, not a
		// restart (design Decision 5), for an unmarked and a marked flow alike.
		for _, target := range []string{"/admin/login", "/admin/login?restart=1"} {
			flow, loc := start(target)
			cb := authorize(loc, alice)
			if resp := f.req("GET", adminHost, cb.RequestURI(), nil, flow); resp.StatusCode != 303 {
				t.Fatalf("first callback %s: %d", target, resp.StatusCode)
			}
			resp := f.req("GET", adminHost, cb.RequestURI(), nil, flow)
			if _, set := cookieValue(resp, adminCookie); resp.StatusCode != 400 || set {
				t.Errorf("replayed code %s: %d %s", target, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
	})
}

// TestAdminDeletePassword: DELETE /api/users/{id}/password needs credentials on the user, is
// refused on the caller's own, ends the user's sessions, mails the user, and is 409 once none is
// left; the user object tells whether a password is set.
func TestAdminDeletePassword(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin, carol, erin, alice := f.login("admin"), f.login("carol"), f.login("erin"), f.login("alice")
		h := baseHost
		path := "/api/users/" + f.alice.ID.String() + "/password"
		f.grant(f.eng.ID, f.erin.ID, access.Write, true)
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		if o := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, admin)); o["has_password"] != true {
			t.Errorf("has_password: %v", o["has_password"])
		}
		if resp := f.req("DELETE", h, path, nil, erin); resp.StatusCode != 403 {
			t.Errorf("write only: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, "/api/users/"+f.root.ID.String()+"/password", nil, admin); resp.StatusCode != 409 {
			t.Errorf("own password: %d", resp.StatusCode)
		}
		n0 := len(f.mail.sent)
		if resp := f.req("DELETE", h, path, nil, carol); resp.StatusCode != 204 {
			t.Fatalf("delete: %d %s", resp.StatusCode, body(resp))
		}
		if len(f.mail.sent) != n0+1 || f.mail.sent[n0].To != f.alice.Email {
			t.Errorf("mails: %+v", f.mail.sent[n0:])
		}
		if resp := f.req("GET", h, "/api/session", nil, alice); resp.StatusCode != 401 {
			t.Errorf("alice's session after the deletion: %d", resp.StatusCode)
		}
		var ev directory.AuditEvent
		if err := gdb.Where("action = ? AND target_id = ?", "user.password.remove", f.alice.ID).Take(&ev).Error; err != nil || ev.ActorName != "carol" {
			t.Errorf("event: %+v %v", ev, err)
		}
		o := jsonOf(t, f.req("GET", h, "/api/objects/"+f.alice.ID.String(), nil, admin))
		if o["has_password"] != false || o["code_window_until"] == nil {
			t.Errorf("after: has_password %v, code_window_until %v", o["has_password"], o["code_window_until"])
		}
		if resp := f.req("DELETE", h, path, nil, carol); resp.StatusCode != 409 {
			t.Errorf("again: %d", resp.StatusCode)
		}
	})
}

// TestAdminGateKeepsQuery: the admin entry returns to the whole deep link, its query included.
func TestAdminGateKeepsQuery(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		resp := f.req("GET", baseHost, "/admin/audit?from=2026-12-01&kind=user", nil)
		if want := adminEntry + "?return=/admin/audit%3Ffrom%3D2026-12-01%26kind%3Duser"; resp.StatusCode != 303 || resp.Header.Get("Location") != want {
			t.Errorf("gate: %d %s", resp.StatusCode, resp.Header.Get("Location"))
		}
	})
}

// ready gives the users whose common row matches cond the password hash and a verified email.
func ready(gdb *gorm.DB, hash, cond string, args ...any) error {
	ids := gdb.Table("directory_objects").Select("id").Where(cond, args...)
	if err := gdb.Table("users").Where("id IN (?)", ids).Update("password_hash", hash).Error; err != nil {
		return err
	}
	return gdb.Table("directory_objects").Where(cond, args...).Update("email_verified", true).Error
}

// TestAuditAdminOnly: an event is shown only to whoever holds admin on its target, ACL events
// alike; write, members or membership read show no history (audit-admin-only).
func TestAuditAdminOnly(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		if err := f.dir.AddMember(ctx, f.root, f.wiki.ID, f.alice.ID, nil, "n"); err != nil {
			t.Fatal(err)
		}
		f.grant(f.finance.ID, f.alice.ID, access.Read, false)
		f.grant(f.staff.ID, f.erin.ID, access.Admin, true)
		f.grant(f.wiki.ID, f.carol.ID, access.Write, false)
		admin, alice, carol, erin := f.login("admin"), f.login("alice"), f.login("carol"), f.login("erin")
		h := baseHost
		actions := func(object uuid.UUID, cookie string) map[string]bool {
			t.Helper()
			resp := f.req("GET", h, "/api/audit?limit=200&object="+object.String(), nil, cookie)
			if resp.StatusCode != 200 {
				t.Fatalf("audit of %s: %d", object, resp.StatusCode)
			}
			out := map[string]bool{}
			for _, e := range jsonOf(t, resp)["items"].([]any) {
				out[e.(map[string]any)["action"].(string)] = true
			}
			return out
		}
		// erin, admin below staff: alice's own events, not those on wiki or finance.
		if a := actions(f.alice.ID, erin); !a["user.create"] || a["membership.add"] || a["acl.grant"] {
			t.Errorf("alice's events for erin: %v", a)
		}
		// An ACL event on staff, admin implying acl.
		if a := actions(f.staff.ID, erin); !a["acl.grant"] || !a["folder.create"] {
			t.Errorf("staff's events for erin: %v", a)
		}
		// The root administrator sees wiki's membership.
		if a := actions(f.wiki.ID, admin); !a["membership.add"] {
			t.Errorf("wiki's events for admin: %v", a)
		}
		// write (carol) or membership (alice) reads wiki but none of its history; no whole trail.
		for _, c := range []struct{ who, cookie, target string }{
			{"carol", carol, "/api/audit?object=" + f.wiki.ID.String()},
			{"alice", alice, "/api/audit?object=" + f.wiki.ID.String()},
			{"erin", erin, "/api/audit"},
		} {
			if resp := f.req("GET", h, c.target, nil, c.cookie); resp.StatusCode != 403 {
				t.Errorf("%s %s: %d", c.who, c.target, resp.StatusCode)
			}
		}
		if resp := f.req("GET", h, "/api/objects/"+f.wiki.ID.String(), nil, alice); resp.StatusCode != 200 {
			t.Errorf("alice reads wiki: %d", resp.StatusCode)
		}
	})
}

// TestAdminFlowCookiesBounded: /admin/login keeps a browser's flow cookies at two (the newest earlier
// one and its own), however often it is opened, and a return too long for a flow is replaced by the
// admin app's start (admin-flow-cookies).
func TestAdminFlowCookiesBounded(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, testAdminURL)
		held := map[string]string{} // the browser's flow cookies
		open := func(target string) string {
			t.Helper()
			var cs []string
			for n, v := range held {
				cs = append(cs, n+"="+v)
			}
			resp := f.req("GET", adminHost, target, nil, cs...)
			loc, _ := url.Parse(resp.Header.Get("Location"))
			if resp.StatusCode != 303 || loc.Host != baseHost {
				t.Fatalf("start: %d %s", resp.StatusCode, loc)
			}
			for _, c := range resp.Cookies() {
				if !strings.HasPrefix(c.Name, adminFlowPrefix) {
					continue
				}
				if c.MaxAge < 0 {
					delete(held, c.Name)
				} else {
					held[c.Name] = c.Value
				}
			}
			return adminFlowPrefix + loc.Query().Get("state")[:8]
		}
		var names []string
		for range 6 {
			names = append(names, open("/admin/login"))
			time.Sleep(time.Millisecond)
		}
		if len(held) != 2 || held[names[4]] == "" || held[names[5]] == "" {
			t.Errorf("flow cookies after six starts: %v", slices.Collect(maps.Keys(held)))
		}
		// A cookie that does not open (another key, garbage) goes too.
		held[adminFlowPrefix+"zzzzzzzz"] = "garbage"
		last := open("/admin/login")
		if len(held) != 2 || held[last] == "" || held[names[5]] == "" {
			t.Errorf("after garbage: %v", slices.Collect(maps.Keys(held)))
		}

		long := "/admin/users?q=" + strings.Repeat("<", 400)
		name := open("/admin/login?return=" + url.QueryEscape(long))
		var fl adminFlow
		if err := testKeys.Open(adminFlowPurpose, held[name], &fl); err != nil || fl.Return != adminDefault {
			t.Errorf("long return: %q %v", fl.Return, err)
		}
		name = open("/admin/login?return=" + url.QueryEscape("/admin/users?q=x"))
		if err := testKeys.Open(adminFlowPurpose, held[name], &fl); err != nil || fl.Return != "/admin/users?q=x" {
			t.Errorf("short return: %q %v", fl.Return, err)
		}
	})
}
