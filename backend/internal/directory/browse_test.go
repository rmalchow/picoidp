package directory

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func TestBrowse(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		alice := must[User](t)(s.CreateUser(ctx, carol, staff.ID, UserInput{Username: "alice", Email: "alice@example.org", Enabled: true}))
		pct := must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "a%b", ""))
		must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "axb", ""))
		wiki := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki", ""))
		if _, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "app", Name: "App", GrantTypes: []string{GrantClientCredentials}, Confidential: true}); err != nil {
			t.Fatal(err)
		}

		// The root's listing: folders first, the reserved client row absent.
		root, err := s.Find(ctx, ObjectQuery{Parent: &RootID, Allowed: Unrestricted(), Limit: 50})
		if err != nil {
			t.Fatal(err)
		}
		items := root.Items
		var names []string
		for _, it := range items {
			names = append(names, it.Kind+":"+it.Name)
			if it.ID == AdminClientID {
				t.Error("the reserved client is listed")
			}
		}
		if len(names) != 3 || names[0] != "folder:staff" || names[1] != "group:wiki" || names[2] != "client:app" {
			t.Errorf("root listing: %v", names)
		}
		if _, err := s.Locate(ctx, AdminClientID); !errors.Is(err, ErrNotFound) {
			t.Errorf("Locate of the reserved client: %v", err)
		}
		// Paths in one read: the reserved client and unknown ids left out.
		paths, err := s.Paths(ctx, []uuid.UUID{alice.ID, wiki.ID, AdminClientID, uuid.New()})
		if err != nil || len(paths) != 2 || paths[alice.ID] != LeafPath(staff.Path, alice.ID) || paths[wiki.ID] != wiki.Path {
			t.Errorf("Paths: %v %v", paths, err)
		}

		// Search: case-folded email fragment, wildcards literal, never the reserved row.
		search := func(q string) []Item {
			return must[Page](t)(s.Find(ctx, ObjectQuery{Q: q, Allowed: Unrestricted(), Limit: 50})).Items
		}
		found := search("ALICE@Example")
		if len(found) != 1 || found[0].ID != alice.ID || found[0].Path != LeafPath(staff.Path, alice.ID) {
			t.Errorf("by email: %+v", found)
		}
		found = search("a%")
		if len(found) != 1 || found[0].ID != pct.ID {
			t.Errorf("wildcard: %+v", found)
		}
		if found := search("idp-admin"); len(found) != 0 {
			t.Errorf("reserved client found: %+v", found)
		}

		// Audit: a membership event from both sides, paged with before.
		if err := s.AddMember(ctx, carol, wiki.ID, alice.ID, nil, "note"); err != nil {
			t.Fatal(err)
		}
		for _, id := range []uuid.UUID{wiki.ID, alice.ID} {
			evs := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &id, Limit: 1}))
			if len(evs) != 1 || evs[0].Action != "membership.add" {
				t.Errorf("events of %s: %+v", id, evs)
			}
		}
		page := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &alice.ID, Limit: 1}))
		next := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &alice.ID, Before: &page[0].ID, Limit: 10}))
		if len(next) != 1 || next[0].Action != "user.create" {
			t.Errorf("second page: %+v", next)
		}
		// A time range: since is inclusive, until exclusive.
		later := page[0].OccurredAt.Add(time.Second)
		if evs := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &alice.ID, Since: &page[0].OccurredAt, Until: &later, Limit: 10})); len(evs) == 0 || evs[0].ID != page[0].ID {
			t.Errorf("since..until: %+v", evs)
		}
		if evs := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &alice.ID, Until: &page[0].OccurredAt, Limit: 10})); len(evs) != 0 && evs[0].ID == page[0].ID {
			t.Errorf("until excludes: %+v", evs)
		}
		if evs := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &alice.ID, Since: &later, Limit: 10})); len(evs) != 0 {
			t.Errorf("since: %+v", evs)
		}
		unknown := uuid.Must(uuid.NewV7())
		if _, err := s.Audit(ctx, AuditQuery{Before: &unknown, Limit: 10}); !errors.Is(err, ErrUnknownEvent) {
			t.Errorf("unknown cursor: %v", err)
		}

		ms := must[Rows[Membership]](t)(s.MembershipRows(ctx, MappingQuery{User: &alice.ID, Limit: 50}))
		if len(ms.Items) != 1 || ms.Items[0].GroupID != wiki.ID || ms.Items[0].Note != "note" || ms.Total != 1 {
			t.Errorf("memberships of alice: %+v", ms)
		}
		ms = must[Rows[Membership]](t)(s.MembershipRows(ctx, MappingQuery{Group: &wiki.ID, Limit: 50}))
		if len(ms.Items) != 1 || ms.Items[0].MemberUserID != alice.ID {
			t.Errorf("members of wiki: %+v", ms)
		}
	})
}

// TestChildren pages a folder's listing (ObjectQuery.Parent) across kinds, every user state
// (object-query design.md Decisions 9, 10):
//
//	staff    folders engineering, sales; users alice, bob (disabled), carol (awaiting); group staff-all
//	apps     erin
func TestChildren(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		apps := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		eng := must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "engineering"))
		must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "sales"))
		user := func(folder uuid.UUID, name string, enabled bool) User {
			return must[User](t)(s.CreateUser(ctx, carol, folder, UserInput{Username: name, Email: name + "@example.org", Enabled: enabled}))
		}
		user(staff.ID, "alice", true)
		bob := user(staff.ID, "bob", false)
		cu := user(staff.ID, "carol", true)
		if err := gdb.Table("directory_objects").Where("id = ?", cu.ID).Update("approved_at", nil).Error; err != nil {
			t.Fatal(err)
		}
		erin := user(apps.ID, "erin", true)
		must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "staff-all", ""))

		names := func(p Page) string {
			var out []string
			for _, it := range p.Items {
				out = append(out, it.Name)
			}
			return strings.Join(out, ",")
		}
		page := func(q ObjectQuery) Page {
			t.Helper()
			q.Parent = &staff.ID
			if q.Allowed == nil {
				q.Allowed = Unrestricted()
			}
			p, err := s.Find(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}

		// Three pages of two, one cursor across the kinds; the exactly full last page has no next.
		q := ObjectQuery{Limit: 2}
		want := []string{"engineering,sales", "alice,bob", "carol,staff-all"}
		var cursors []uuid.UUID
		for i, w := range want {
			p := page(q)
			if names(p) != w || p.Total != 6 {
				t.Errorf("page %d: %s, total %d", i+1, names(p), p.Total)
			}
			if last := i == len(want)-1; last != (p.Next == nil) {
				t.Errorf("page %d: next %v", i+1, p.Next)
			}
			if p.Next != nil {
				if *p.Next != p.Items[len(p.Items)-1].ID {
					t.Errorf("page %d: next is not the last item", i+1)
				}
				cursors = append(cursors, *p.Next)
			}
			q.After = p.Next
		}
		if p := page(ObjectQuery{Limit: 50}); names(p) != "engineering,sales,alice,bob,carol,staff-all" || p.Next != nil {
			t.Errorf("one page: %s, next %v", names(p), p.Next)
		}

		// An insert before the cursor shifts nothing after it.
		must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "admin"))
		if p := page(ObjectQuery{Limit: 2, After: &cursors[0]}); names(p) != "alice,bob" || p.Total != 7 {
			t.Errorf("after an insert: %s, total %d", names(p), p.Total)
		}

		// Cursors outside the listing: another folder's object, a deleted one, the admin client, nothing.
		if err := s.DeleteUser(ctx, carol, bob.ID); err != nil {
			t.Fatal(err)
		}
		unknown := uuid.Must(uuid.NewV7())
		for what, id := range map[string]uuid.UUID{"erin": erin.ID, "deleted bob": bob.ID, "admin client": AdminClientID, "unknown": unknown} {
			if _, err := s.Find(ctx, ObjectQuery{Parent: &staff.ID, Allowed: Unrestricted(), Limit: 2, After: &id}); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("after %s: %v", what, err)
			}
		}

		// A condition holding one sub-folder (a range and the folders above it): that one alone,
		// counted alone.
		cond := &Condition{SQL: "o.path >= ? AND o.path < ? OR o.id IN ?", Args: []any{eng.Path, PathEnd(eng.Path), []uuid.UUID{RootID, staff.ID}}}
		if p := page(ObjectQuery{Allowed: cond, Limit: 50}); names(p) != "engineering" || p.Total != 1 || p.Next != nil {
			t.Errorf("one folder: %s, total %d, next %v", names(p), p.Total, p.Next)
		}
		// No entry lists nothing; nor does an empty condition.
		for _, c := range []*Condition{{SQL: "1 = 0"}, {SQL: ""}, {SQL: "  "}} {
			if p := page(ObjectQuery{Allowed: c, Limit: 50}); len(p.Items) != 0 || p.Total != 0 {
				t.Errorf("condition %q: %s, total %d", c.SQL, names(p), p.Total)
			}
		}

		// Every page size walks the same listing, clients included, with the same total: the cursor
		// continues across every kind boundary, and next is nil exactly on the last page.
		if _, _, err := s.CreateClient(ctx, carol, staff.ID, ClientInput{Slug: "wiki", Name: "Wiki", GrantTypes: []string{GrantClientCredentials}, Confidential: true}); err != nil {
			t.Fatal(err)
		}
		whole := page(ObjectQuery{Limit: 200})
		if names(whole) != "admin,engineering,sales,alice,carol,staff-all,wiki" || whole.Next != nil || whole.Total != 7 {
			t.Fatalf("whole: %s, next %v, total %d", names(whole), whole.Next, whole.Total)
		}
		for limit := 1; limit <= 8; limit++ {
			q := ObjectQuery{Limit: limit}
			var all []string
			for n := 0; ; n++ {
				p := page(q)
				if p.Total != 7 || len(p.Items) > limit || (p.Next != nil && len(p.Items) != limit) {
					t.Errorf("limit %d, page %d: %s, total %d, next %v", limit, n+1, names(p), p.Total, p.Next)
				}
				if names(p) != "" {
					all = append(all, names(p))
				}
				if p.Next == nil || n > 8 {
					break
				}
				q.After = p.Next
			}
			if got := strings.Join(all, ","); got != names(whole) {
				t.Errorf("limit %d: %s", limit, got)
			}
		}
	})
}
