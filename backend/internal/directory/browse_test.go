package directory

import (
	"errors"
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
		items, err := s.List(ctx, RootID)
		if err != nil {
			t.Fatal(err)
		}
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

		// Search: case-folded email fragment, wildcards literal, never the reserved row.
		search := func(q string) []Item {
			return must[[]Item](t)(s.Search(ctx, FindQuery{Q: q, Unscoped: true, Limit: 50}))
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

		ms := must[MemberList](t)(s.MembershipPage(ctx, alice.ID, MemberQuery{Limit: 50}))
		if len(ms.Items) != 1 || ms.Items[0].ID != wiki.ID || ms.Items[0].Note != "note" || ms.Total != 1 {
			t.Errorf("memberships of alice: %+v", ms)
		}
		ms = must[MemberList](t)(s.MemberPage(ctx, wiki.ID, MemberQuery{Limit: 50}))
		if len(ms.Items) != 1 || ms.Items[0].ID != alice.ID {
			t.Errorf("members of wiki: %+v", ms)
		}
	})
}
