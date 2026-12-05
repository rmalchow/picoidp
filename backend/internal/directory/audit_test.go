package directory

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
)

// TestAuditClientAddress: an event recorded while serving a request carries the request's
// recorded client address; one of the system, outside a request, carries none.
func TestAuditClientAddress(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, System, RootID, user("alice")))
		req := clientaddr.With(ctx, "198.51.100.4")
		off := false
		must[User](t)(s.UpdateUser(req, carol, alice.ID, UserPatch{Enabled: &off}))
		if evs := events(t, gdb, "user.update"); len(evs) != 1 || evs[0].ClientAddr == nil || *evs[0].ClientAddr != "198.51.100.4" {
			t.Errorf("user.update events %+v", evs)
		}
		if evs := events(t, gdb, "user.create"); len(evs) != 1 || evs[0].ClientAddr != nil {
			t.Errorf("system event carries an address: %+v", evs)
		}
	})
}

// TestAuditWithoutTarget: an anonymous event without a target is stored with neither actor id
// nor target, listed in the whole trail and in no object's.
func TestAuditWithoutTarget(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		// A user named "anonymous" exists; the anonymous actor is still told apart from it.
		named := must[User](t)(s.CreateUser(ctx, System, RootID, user("anonymous")))
		err := gdb.Transaction(func(tx *gorm.DB) error {
			return s.Record(tx, Anonymous, "signin.failure", uuid.Nil, "", nil, map[string]any{"step": "password", "reason": "unknown"})
		})
		if err != nil {
			t.Fatal(err)
		}
		evs := events(t, gdb, "signin.failure")
		if len(evs) != 1 || evs[0].TargetID != nil || evs[0].TargetKind != nil || evs[0].ActorID != nil || evs[0].ActorName != "anonymous" {
			t.Fatalf("events %+v", evs)
		}
		all := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Limit: 10}))
		found := false
		for _, e := range all {
			found = found || e.ID == evs[0].ID
		}
		if !found {
			t.Error("not in the whole trail")
		}
		for _, obj := range []uuid.UUID{RootID, named.ID, uuid.Nil} {
			for _, e := range must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &obj, Limit: 10})) {
				if e.ID == evs[0].ID {
					t.Errorf("listed for object %s", obj)
				}
			}
		}
	})
}
