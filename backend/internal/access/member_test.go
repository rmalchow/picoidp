package access

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestMemberReadsGroup: a current member reads its group and, upwards, the folders above it, and
// nothing else through it; on every path of the check (member-reads-group).
func TestMemberReadsGroup(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		engAdmins, engOther := f.group(f.eng.ID, "eng-admins"), f.group(f.eng.ID, "eng-other")
		past, soon := time.Now().Add(-time.Hour), time.Now().Add(time.Minute)
		member := func(g uuid.UUID, u directory.User, until *time.Time) {
			t.Helper()
			if err := f.dir.AddMember(ctx, f.root, g, u.ID, until, ""); err != nil {
				t.Fatal(err)
			}
		}
		member(engAdmins, f.alice, nil)
		member(engAdmins, f.bob, &past) // expired: counts for nothing
		member(f.wiki, f.carol, &soon)  // expires within the minute

		for _, c := range []struct {
			what string
			user uuid.UUID
			id   uuid.UUID
			want bool
		}{
			{"alice eng-admins", f.alice.ID, engAdmins, true}, {"alice staff/eng", f.alice.ID, f.eng.ID, true},
			{"alice staff", f.alice.ID, f.staff.ID, true}, {"alice root", f.alice.ID, directory.RootID, true},
			{"alice eng-other", f.alice.ID, engOther, false}, {"alice bob", f.alice.ID, f.bob.ID, false},
			{"alice sales", f.alice.ID, f.sales, false}, {"alice apps", f.alice.ID, f.apps.ID, false},
			{"bob eng-admins (expired)", f.bob.ID, engAdmins, false}, {"bob staff (expired)", f.bob.ID, f.staff.ID, false},
			{"carol wiki", f.carol.ID, f.wiki, true}, {"carol apps", f.carol.ID, f.apps.ID, true},
			{"carol tools", f.carol.ID, f.tools.ID, false}, {"carol erin", f.carol.ID, f.erin.ID, false},
		} {
			if got := f.can(c.user, Read, c.id); got != c.want {
				t.Errorf("%s: read %v, want %v", c.what, got, c.want)
			}
		}
		for _, p := range all[1:] {
			if f.can(f.alice.ID, p, engAdmins) {
				t.Errorf("alice holds %s on eng-admins", p)
			}
		}
		if ok, err := f.s.CanRecursively(ctx, f.alice.ID, Read, engAdmins); ok || err != nil {
			t.Errorf("alice reads eng-admins recursively: %v, %v", ok, err)
		}

		// The listing agrees with the check: alice's readable groups are her own.
		if got := f.found(f.alice.ID, Read, directory.KindGroup); !sameIDs(got, []uuid.UUID{engAdmins}) {
			t.Errorf("alice's readable groups = %v", got)
		}
		f.consistent([]uuid.UUID{f.alice.ID, f.bob.ID, f.carol.ID})

		// No entry and no root; explained as membership.
		if roots, err := f.s.Roots(ctx, f.alice.ID); err != nil || len(roots) != 0 {
			t.Errorf("alice's roots = %v, %v", roots, err)
		}
		if mine, err := f.s.EntriesFor(ctx, f.alice.ID, engAdmins); err != nil || len(mine) != 0 {
			t.Errorf("alice's entries on eng-admins = %v, %v", mine, err)
		}
		for _, c := range []struct {
			user, id uuid.UUID
			want     bool
		}{{f.alice.ID, engAdmins, true}, {f.alice.ID, f.eng.ID, false}, {f.bob.ID, engAdmins, false}, {f.carol.ID, engOther, false}} {
			if got, err := f.s.ReadsAsMember(ctx, c.user, c.id); err != nil || got != c.want {
				t.Errorf("ReadsAsMember(%s, %s) = %v, %v", c.user, c.id, got, err)
			}
		}

		// The granting rule's read on the principal, decided uncached: erin, holding acl and read
		// on apps, may name her group sales (in staff, otherwise unreadable to her) once she is in it.
		f.grant(f.root, f.apps.ID, f.erin.ID, ACL, false)
		if _, err := f.s.Grant(ctx, actor(f.erin), f.apps.ID, f.sales, Read, false); err == nil {
			t.Error("erin granted to sales without reading it")
		}
		member(f.sales, f.erin, nil)
		f.grant(actor(f.erin), f.apps.ID, f.sales, Read, false)

		// Removal and expiry: within the principal cache's 5 s, then gone.
		if err := f.dir.RemoveMember(ctx, f.root, engAdmins, f.alice.ID); err != nil {
			t.Fatal(err)
		}
		later := time.Now().Add(2 * time.Minute)
		f.s.now = func() time.Time { return later }
		for _, c := range []struct {
			what     string
			user, id uuid.UUID
		}{{"alice eng-admins", f.alice.ID, engAdmins}, {"alice staff", f.alice.ID, f.staff.ID}, {"carol wiki", f.carol.ID, f.wiki}} {
			if f.can(c.user, Read, c.id) {
				t.Errorf("%s: read outlives the membership", c.what)
			}
		}
		if slices.ContainsFunc([]uuid.UUID{f.alice.ID, f.carol.ID}, func(u uuid.UUID) bool {
			ok, err := f.s.ReadsAsMember(ctx, u, engAdmins)
			return ok || err != nil
		}) {
			t.Error("ReadsAsMember after removal")
		}
	})
}
