package web

import (
	"context"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// mailCount is how many messages of template went to address.
func mailCount(rec *recorder, to, template string) int {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	n := 0
	for _, m := range rec.sent {
		if m.To == to && m.Template == template {
			n++
		}
	}
	return n
}

// TestMembershipRequestsAPI: My profile's groups and requests, and their decision on Pending
// approvals (membership-requests).
func TestMembershipRequestsAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		f.a.RequestDeciders = f.acl.RequestDeciders
		ctx := context.Background()
		h := baseHost
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		teams, err := f.dir.CreateFolder(ctx, f.root, directory.RootID, "teams")
		must(err)
		oncall, err := f.dir.CreateGroup(ctx, f.root, teams.ID, "oncall", "Pager rotation")
		must(err)
		fin, err := f.dir.CreateGroup(ctx, f.root, teams.ID, "finance-team", "")
		must(err)
		board, err := f.dir.CreateGroup(ctx, f.root, directory.RootID, "board", "")
		must(err)
		// Everyone in staff reads the teams; carol manages oncall and reads eng.
		f.grant(teams.ID, f.staff.ID, access.Read, true)
		f.grant(oncall.ID, f.carol.ID, access.Members, false)
		f.grant(f.eng.ID, f.carol.ID, access.Read, true)

		alice := f.signIn("alice")
		path := func(id string) string { return "/api/me/groups/" + id + "/request" }

		m := jsonOf(t, f.req("GET", h, "/api/me/groups/available", nil, alice))
		if !equalNames(m["items"], "finance-team", "oncall") {
			t.Errorf("available: %v", m)
		} else if p := m["items"].([]any)[0].(map[string]any)["path"]; !equalNames(p, "/", "teams") {
			t.Errorf("available path: %v", p)
		}
		if resp := f.req("POST", h, path(board.ID.String()), map[string]string{"kind": "join"}, alice); resp.StatusCode != 404 {
			t.Errorf("unreadable group: %d", resp.StatusCode)
		}
		resp := f.req("POST", h, path(fin.ID.String()), map[string]string{"kind": "join", "reason": strings.Repeat("x", 201)}, alice)
		if code, field, _ := errOf(t, resp); resp.StatusCode != 422 || field != "reason" {
			t.Errorf("long reason: %d %s %s", resp.StatusCode, code, field)
		}
		resp = f.req("POST", h, path(oncall.ID.String()), map[string]string{"kind": "join", "reason": "I cover nights now"}, alice)
		if m := jsonOf(t, resp); resp.StatusCode != 201 || m["kind"] != "join" || m["reason"] != "I cover nights now" {
			t.Fatalf("join: %d %v", resp.StatusCode, m)
		}
		resp = f.req("POST", h, path(oncall.ID.String()), map[string]string{"kind": "join"}, alice)
		if code, _, _ := errOf(t, resp); resp.StatusCode != 409 || code != "requested" {
			t.Errorf("again: %d %s", resp.StatusCode, code)
		}
		// Deciders mailed (carol, and admin through admins), never alice; no mail carries the reason.
		if mailCount(f.mail, "carol@example.org", "membership-request") != 1 || mailCount(f.mail, "admin@example.org", "membership-request") != 1 ||
			mailCount(f.mail, "alice@example.org", "membership-request") != 0 {
			t.Errorf("request mails: %+v", f.mail.sent)
		}
		for _, m := range f.mail.sent {
			for _, v := range texts(m) {
				if strings.Contains(v, "nights") {
					t.Errorf("reason mailed: %+v", m)
				}
			}
		}
		items, _ := jsonOf(t, f.req("GET", h, "/api/me/groups/available?q=onc", nil, alice))["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["request"] == nil {
			t.Errorf("available with request: %v", items)
		}

		// Pending approvals: carol decides, erin sees nothing.
		carol, erin := f.login("carol"), f.login("erin")
		if m := jsonOf(t, f.req("GET", h, "/api/approvals", nil, carol)); m["approver"] != true || m["requests"] != 1.0 || m["signups"] != 0.0 {
			t.Errorf("carol's summary: %v", m)
		}
		if m := jsonOf(t, f.req("GET", h, "/api/approvals", nil, erin)); m["approver"] != false || m["requests"] != 0.0 {
			t.Errorf("erin's summary: %v", m)
		}
		page := jsonOf(t, f.req("GET", h, "/api/requests", nil, carol))
		rows, _ := page["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("requests: %v", page)
		}
		row := rows[0].(map[string]any)
		if row["user"].(map[string]any)["name"] != "alice" || row["group"].(map[string]any)["name"] != "oncall" || row["reason"] != "I cover nights now" {
			t.Errorf("row: %v", row)
		}
		id := row["id"].(string)
		if resp := f.req("POST", h, "/api/requests/"+id+"/approve", map[string]any{}, erin); resp.StatusCode != 404 {
			t.Errorf("erin approves: %d", resp.StatusCode)
		}
		f.grant(directory.RootID, f.erin.ID, access.Read, true)
		if resp := f.req("POST", h, "/api/requests/"+id+"/approve", map[string]any{}, erin); resp.StatusCode != 403 {
			t.Errorf("erin with read approves: %d", resp.StatusCode)
		}
		resp = f.req("POST", h, "/api/requests/"+id+"/approve", map[string]any{"expires_at": "2027-06-30T21:59:59Z"}, carol)
		if resp.StatusCode != 204 {
			t.Fatalf("approve: %d", resp.StatusCode)
		}
		if mailCount(f.mail, "alice@example.org", "membership-decided") != 1 {
			t.Errorf("alice not told: %+v", f.mail.sent)
		}
		if resp := f.req("POST", h, "/api/requests/"+id+"/decline", nil, carol); resp.StatusCode != 404 {
			t.Errorf("decided twice: %d", resp.StatusCode)
		}

		// The extension: offered by expiry, suggested, declined.
		// Membership alone lists a group with its folders: alice is in board, which she cannot read.
		must(f.dir.AddMember(ctx, f.root, board.ID, f.alice.ID, nil, ""))
		page = jsonOf(t, f.req("GET", h, "/api/me/groups?limit=1", nil, alice))
		mine, _ := page["items"].([]any)
		if len(mine) != 1 || page["total"] != 2.0 || page["next"] == nil || mine[0].(map[string]any)["name"] != "board" ||
			!equalNames(mine[0].(map[string]any)["path"], "/") || mine[0].(map[string]any)["expires_at"] != nil {
			t.Fatalf("my groups: %v", page)
		}
		page = jsonOf(t, f.req("GET", h, "/api/me/groups?q=onc", nil, alice))
		mine, _ = page["items"].([]any)
		if len(mine) != 1 || mine[0].(map[string]any)["expires_at"] == nil || mine[0].(map[string]any)["request"] != nil ||
			!equalNames(mine[0].(map[string]any)["path"], "/", "teams") {
			t.Fatalf("my groups, q: %v", page)
		}
		if resp := f.req("POST", h, path(oncall.ID.String()), map[string]string{"kind": "extend"}, alice); resp.StatusCode != 201 {
			t.Fatalf("extend: %d", resp.StatusCode)
		}
		row = jsonOf(t, f.req("GET", h, "/api/requests", nil, carol))["items"].([]any)[0].(map[string]any)
		if row["kind"] != "extend" || row["expires_at"] == nil || row["suggested_expires_at"] == nil {
			t.Errorf("extend row: %v", row)
		}
		if mailCount(f.mail, "carol@example.org", "membership-request") != 1 {
			t.Error("carol mailed twice within the hour")
		}
		if resp := f.req("POST", h, "/api/requests/"+row["id"].(string)+"/decline", nil, carol); resp.StatusCode != 204 {
			t.Errorf("decline: %d", resp.StatusCode)
		}
		var declined int
		for _, m := range f.mail.sent {
			if m.Template == "membership-decided" && field(m, "Outcome") == "declined" {
				declined++
			}
		}
		if declined != 1 {
			t.Errorf("declined mails: %d", declined)
		}

		// Withdraw.
		if resp := f.req("POST", h, path(fin.ID.String()), map[string]string{"kind": "join"}, alice); resp.StatusCode != 201 {
			t.Fatalf("join finance: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, path(fin.ID.String()), nil, alice); resp.StatusCode != 204 {
			t.Errorf("withdraw: %d", resp.StatusCode)
		}
		if resp := f.req("DELETE", h, path(fin.ID.String()), nil, alice); resp.StatusCode != 404 {
			t.Errorf("withdraw again: %d", resp.StatusCode)
		}
	})
}
