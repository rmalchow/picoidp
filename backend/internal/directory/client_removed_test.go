package directory

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TestClientRemoved: DeleteClient tells its subscribers the deleted client's id inside its
// transaction (the client's row is gone there already, the deletion not yet committed); a failing
// subscriber rolls the deletion back (per-app-sign-ins tasks 2.1, 2.2).
func TestClientRemoved(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c := must[Client](t)(func() (Client, error) { c, _, err := s.CreateClient(ctx, carol, RootID, wiki()); return c, err }())
		boom := errors.New("subscriber failed")
		var seen []uuid.UUID
		s.ClientRemoved = append(s.ClientRemoved, func(tx *gorm.DB, id uuid.UUID) error {
			seen = append(seen, id)
			var n int64
			if err := tx.Table("clients").Where("id = ?", id).Count(&n).Error; err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("the client's row is still there inside the deletion")
			}
			return boom
		})
		if err := s.DeleteClient(ctx, carol, c.ID); !errors.Is(err, boom) {
			t.Fatalf("deletion with a failing subscriber: %v", err)
		}
		if len(seen) != 1 || seen[0] != c.ID {
			t.Errorf("subscriber saw %v, want [%s]", seen, c.ID)
		}
		if _, err := s.Client(ctx, c.ID); err != nil {
			t.Errorf("the deletion was not rolled back: %v", err)
		}
		if ev := events(t, gdb, "client.delete"); len(ev) != 0 {
			t.Errorf("client.delete recorded although rolled back: %+v", ev)
		}

		s.ClientRemoved = s.ClientRemoved[:0]
		s.ClientRemoved = append(s.ClientRemoved, func(_ *gorm.DB, id uuid.UUID) error { seen = append(seen, id); return nil })
		if err := s.DeleteClient(ctx, carol, c.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Client(ctx, c.ID); !errors.Is(err, ErrNotFound) || len(seen) != 2 {
			t.Errorf("deleted: %v, seen %v", err, seen)
		}
	})
}
