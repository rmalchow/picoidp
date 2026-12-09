package web

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestAskEveryTimeAdmin: the client field ask_every_time in the admin API (admin-api › Client
// administration): false unless created with true, set by PATCH and audited from false to true, an
// unchanged value recording nothing (account-choice tasks 2.4).
func TestAskEveryTimeAdmin(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		h := baseHost
		admin := f.login("admin")
		updates := func() []directory.AuditEvent {
			var evs []directory.AuditEvent
			if err := gdb.Where("action = ?", "client.update").Order("occurred_at, id").Find(&evs).Error; err != nil {
				t.Fatal(err)
			}
			return evs
		}
		create := func(slug string, extra map[string]any) map[string]any {
			in := map[string]any{"client_id": slug, "display_name": slug, "grant_types": []string{"authorization_code"},
				"redirect_uris": []string{"https://" + slug + ".example.org/cb"}}
			for k, v := range extra {
				in[k] = v
			}
			resp := f.req("POST", h, "/api/folders/"+f.apps.ID.String()+"/clients", in, admin)
			c := jsonOf(t, resp)
			if resp.StatusCode != 201 {
				t.Fatalf("create %s: %d %v", slug, resp.StatusCode, c)
			}
			return c
		}
		crm := create("crm", nil)
		if crm["ask_every_time"] != false {
			t.Errorf("new client: %v", crm["ask_every_time"])
		}
		if c := create("harbor", map[string]any{"ask_every_time": true}); c["ask_every_time"] != true {
			t.Errorf("created with true: %v", c["ask_every_time"])
		}
		obj := "/api/objects/" + crm["id"].(string)
		if c := jsonOf(t, f.req("GET", h, obj, nil, admin)); c["ask_every_time"] != false {
			t.Errorf("GET: %v", c["ask_every_time"])
		}
		before := len(updates())
		resp := f.req("PATCH", h, obj, map[string]any{"ask_every_time": true}, admin)
		if c := jsonOf(t, resp); resp.StatusCode != 200 || c["ask_every_time"] != true {
			t.Fatalf("patch: %d %v", resp.StatusCode, c)
		}
		evs := updates()
		if len(evs) != before+1 || !strings.Contains(evs[len(evs)-1].Detail, `"ask_every_time":[false,true]`) {
			t.Errorf("audit: %d new events", len(evs)-before)
		}
		f.req("PATCH", h, obj, map[string]any{"ask_every_time": true}, admin)
		if n := len(updates()); n != before+1 {
			t.Errorf("unchanged value recorded: %d new events", n-before)
		}
		if c := jsonOf(t, f.req("GET", h, obj, nil, admin)); c["ask_every_time"] != true {
			t.Errorf("GET after patch: %v", c["ask_every_time"])
		}
	})
}
