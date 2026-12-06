package directory

import (
	"encoding/json"
	"testing"
	"time"

	"gorm.io/gorm"
)

// TestInstantsInUTC: an instant given at another offset is stored and read back as the same
// instant, in UTC, on every database (platform "Times in UTC"); without the PostgreSQL scan
// location the Location check fails there, as pgx answers in time.Local.
func TestInstantsInUTC(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		in := time.Date(2027, 1, 31, 23, 59, 59, 0, time.FixedZone("", 2*3600))
		u := must[User](t)(s.CreateUser(ctx, carol, RootID, UserInput{Username: "alice", Email: "alice@example.org", Enabled: true, ExpiresAt: &in}))
		got := must[User](t)(s.User(ctx, u.ID))
		if got.ExpiresAt == nil || !got.ExpiresAt.Equal(in) || got.ExpiresAt.Location() != time.UTC {
			t.Fatalf("read back %v (%v), want %v in UTC", got.ExpiresAt, got.ExpiresAt.Location(), in)
		}
		if got.CreatedAt.Location() != time.UTC {
			t.Errorf("created_at in %v", got.CreatedAt.Location())
		}
		if b, _ := json.Marshal(got.ExpiresAt); string(b) != `"2027-01-31T21:59:59Z"` {
			t.Errorf("serialised %s", b)
		}
	})
}

// TestExpiryBoundary: an expiry at T holds until just before T and ends at T, in SQL on every
// database (text comparison on SQLite) as in Go, also for a T with a fractional second.
func TestExpiryBoundary(t *testing.T) {
	for _, T := range []time.Time{
		time.Date(2027, 1, 31, 22, 59, 59, 0, time.UTC),
		time.Date(2027, 1, 31, 22, 59, 59, 500_000_000, time.UTC),
	} {
		each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
			u := must[User](t)(s.CreateUser(ctx, carol, RootID, UserInput{Username: "zoe", Email: "zoe@example.org", Enabled: true, ExpiresAt: &T}))
			g := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
			if err := s.AddMember(ctx, carol, g.ID, u.ID, &T, ""); err != nil {
				t.Fatal(err)
			}
			before := T.Add(-time.Microsecond)
			for _, c := range []struct {
				at     time.Time
				counts bool
			}{{before, true}, {T, false}} {
				gs := must[[]Group](t)(GroupsOfTx(s.db, u.ID, c.at))
				if (len(gs) == 1) != c.counts {
					t.Errorf("membership at %v: %d groups", c.at, len(gs))
				}
				s.now = func() time.Time { return c.at }
				p := must[Page](t)(s.Find(ctx, ObjectQuery{Kinds: []string{KindUser}, Q: "zoe", Users: UsersActive, Allowed: Unrestricted(), Limit: 50}))
				if (len(p.Items) == 1) != c.counts {
					t.Errorf("active search at %v: %d users", c.at, len(p.Items))
				}
				if got := must[User](t)(s.User(ctx, u.ID)); got.Active(c.at) != c.counts {
					t.Errorf("Active at %v: %v", c.at, !c.counts)
				}
			}
		})
	}
}
