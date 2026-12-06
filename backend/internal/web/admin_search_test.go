package web

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestSearchFilters: the search's filters alone and combined (object-query design.md Decision 16,
// the admin-api Search scenarios).
func TestSearchFilters(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		ctx := context.Background()
		h, admin, carol := baseHost, f.login("admin"), f.login("carol")
		get := func(target, cookie string) map[string]any {
			t.Helper()
			resp := f.req("GET", h, target, nil, cookie)
			if resp.StatusCode != 200 {
				t.Fatalf("%s: %d", target, resp.StatusCode)
			}
			return jsonOf(t, resp)
		}
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		user := func(folder directory.Folder, name, email string, enabled bool) directory.User {
			t.Helper()
			u, err := f.dir.CreateUser(ctx, f.root, folder.ID, directory.UserInput{Username: name, Email: email, Enabled: enabled})
			must(err)
			return u
		}

		// Every kind paged, ranked: the folder ali (name equals q), alice (name starts with q), zed
		// (email starts with q); admin's address contains "ali" in its domain only.
		_, err := f.dir.CreateFolder(ctx, f.root, f.apps.ID, "ali")
		must(err)
		zed := user(f.apps, "zed", "ali@example.org", true)
		var got []string
		query := "/api/search?q=ali&limit=1"
		for range 4 {
			p := get(query, admin)
			if p["total"] != float64(3) {
				t.Fatalf("%s: %v", query, p)
			}
			got = append(got, names(p["items"])...)
			if p["next"] == nil {
				break
			}
			query = "/api/search?q=ali&limit=1&after=" + p["next"].(string)
		}
		if strings.Join(got, ",") != "ali,alice,zed" {
			t.Errorf("q=ali paged: %v", got)
		}

		// Members in a folder; inactive members only on request.
		dave := user(f.eng, "dave", "dave@example.org", false)
		for _, u := range []directory.User{f.alice, zed, dave} {
			must(f.dir.AddMember(ctx, f.root, f.wiki.ID, u.ID, nil, ""))
		}
		wiki := f.wiki.ID.String()
		if p := get("/api/search?member_of="+wiki+"&parent="+f.eng.ID.String(), admin); !equalNames(p["items"], "alice") {
			t.Errorf("members in eng: %v", names(p["items"]))
		}
		if p := get("/api/search?member_of="+wiki, admin); !equalNames(p["items"], "alice", "zed") {
			t.Errorf("active members: %v", names(p["items"]))
		}
		if p := get("/api/search?member_of="+wiki+"&inactive=1", admin); !equalNames(p["items"], "alice", "dave", "zed") || p["total"] != float64(3) {
			t.Errorf("all members: %v", names(p["items"]))
		}

		// Groups of a user: an expired membership is not current.
		engAdmins, err := f.dir.CreateGroup(ctx, f.root, f.eng.ID, "eng-admins", "")
		must(err)
		oncall, err := f.dir.CreateGroup(ctx, f.root, f.eng.ID, "oncall", "")
		must(err)
		must(f.dir.AddMember(ctx, f.root, engAdmins.ID, f.alice.ID, nil, ""))
		must(f.dir.AddMember(ctx, f.root, oncall.ID, f.alice.ID, nil, ""))
		must(gdb.Table("memberships").Where("group_id = ? AND member_user_id = ?", f.wiki.ID, f.alice.ID).
			Update("expires_at", time.Now().UTC().Add(-24*time.Hour)).Error)
		if p := get("/api/search?member="+f.alice.ID.String(), admin); !equalNames(p["items"], "eng-admins", "oncall") {
			t.Errorf("alice's groups: %v", names(p["items"]))
		}
		if p := get("/api/search?member="+f.alice.ID.String()+"&kind=user", admin); p["total"] != float64(0) {
			t.Errorf("no kind implied: %v", p)
		}

		// Members of an unreadable group: 403, as for an id that names nothing.
		financeTeam, err := f.dir.CreateGroup(ctx, f.root, f.finance.ID, "finance-team", "")
		must(err)
		if resp := f.req("GET", h, "/api/search?member_of="+financeTeam.ID.String(), nil, carol); resp.StatusCode != 403 {
			t.Errorf("members of finance-team for carol: %d", resp.StatusCode)
		}

		// Writable users below a folder: carol holds write recursively on staff, read everywhere.
		f.grant(f.staff.ID, f.carol.ID, access.Write, true)
		f.grant(directory.RootID, f.carol.ID, access.Read, true)
		root := directory.RootID.String()
		if p := get("/api/search?kind=user&permission=write&under="+root, carol); !equalNames(p["items"], "alice", "carol") {
			t.Errorf("writable users for carol: %v", names(p["items"]))
		}
		if p := get("/api/search?kind=user&under="+root, carol); !equalNames(p["items"], "admin", "alice", "carol", "erin", "zed") {
			t.Errorf("readable users for carol: %v", names(p["items"]))
		}

		// Listed attributes only: a client's list record, not its settings.
		resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", map[string]any{
			"client_id": "wikiapp", "display_name": "Team wiki", "confidential": true, "launch_url": "https://wiki.example.org/",
			"redirect_uris": []string{"https://wiki.example.org/cb"}, "grant_types": []string{"authorization_code"}}, admin)
		if resp.StatusCode != 201 {
			t.Fatalf("create client: %d %s", resp.StatusCode, body(resp))
		}
		p := get("/api/search?kind=client&q=wikiapp", admin)
		items := p["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("clients: %v", p)
		}
		c := items[0].(map[string]any)
		if c["client_id"] != "wikiapp" || c["display_name"] != "Team wiki" || c["launch_url"] != "https://wiki.example.org/" || c["logo"] == nil {
			t.Errorf("listed client: %v", c)
		}
		for _, k := range []string{"redirect_uris", "grant_types", "access_token_ttl", "confidential", "principals"} {
			if _, has := c[k]; has {
				t.Errorf("listed client carries %s", k)
			}
		}
		o := jsonOf(t, f.req("GET", h, "/api/objects/"+c["id"].(string), nil, admin))
		if o["redirect_uris"] == nil || o["grant_types"] == nil {
			t.Errorf("client object: %v", o)
		}
		// q never matches a client's launch URL.
		if p := get("/api/search?kind=client&q=wiki.example", admin); p["total"] != float64(0) {
			t.Errorf("launch URL matched: %v", p)
		}
	})
}

// TestNoUnrestrictedInWeb: handlers pass only the conditions package access renders (object-query
// design.md Decision 9): no source of this package names directory.Unrestricted or builds a
// directory.Condition by hand.
func TestNoUnrestrictedInWeb(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"directory.Unrestricted", "directory.Condition{"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s names %s", name, bad)
			}
		}
	}
}
