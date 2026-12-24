package web

import (
	"testing"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gorm.io/gorm"
)

// The admin API carries a folder's description as a group's: created with it, patched with it, listed
// with it, and matched by a search for its text.
func TestAdminFolderDescription(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		admin := f.login("admin")
		h := adminHost

		resp := f.req("POST", h, "/api/folders/"+f.staff.ID.String()+"/folders",
			map[string]any{"name": "signups", "description": "Waiting for approval"}, admin)
		created := jsonOf(t, resp)
		if resp.StatusCode != 201 || created["description"] != "Waiting for approval" {
			t.Fatalf("create folder: %d %v", resp.StatusCode, created)
		}
		id := created["id"].(string)

		resp = f.req("PATCH", h, "/api/objects/"+id, map[string]any{"description": "Self-service sign-ups"}, admin)
		if o := jsonOf(t, resp); resp.StatusCode != 200 || o["description"] != "Self-service sign-ups" {
			t.Fatalf("patch folder description: %d %v", resp.StatusCode, o)
		}

		resp = f.req("GET", h, "/api/search?q=sign-ups", nil, admin)
		if body := jsonOf(t, resp); resp.StatusCode != 200 || body["total"] != float64(1) {
			t.Fatalf("search by description: %d %v", resp.StatusCode, body)
		}
	})
}
