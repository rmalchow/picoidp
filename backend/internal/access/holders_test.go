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

func TestHolders(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		future := time.Now().Add(time.Hour)
		for _, m := range []struct {
			g uuid.UUID
			u directory.User
		}{{f.sales, f.alice}, {f.sales, f.carol}, {f.wiki, f.bob}} {
			if err := f.dir.AddMember(ctx, f.root, m.g, m.u.ID, &future, ""); err != nil {
				t.Fatal(err)
			}
		}
		// bob's membership of wiki has expired.
		if err := gdb.Exec("UPDATE memberships SET expires_at = ? WHERE member_user_id = ?", time.Now().Add(-time.Hour).UTC(), f.bob.ID).Error; err != nil {
			t.Fatal(err)
		}
		nina, err := f.dir.SignUpUser(ctx, uuid.Must(uuid.NewV7()), f.eng.ID, directory.UserInput{Username: "nina", Email: "nina@example.org"}, true, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		f.grant(f.root, f.apps.ID, f.sales, Write, true)          // alice, carol through sales
		f.grant(f.root, f.tools.ID, f.wiki, Write, true)          // nobody: bob's membership expired
		f.grant(f.root, f.apps.ID, f.erin.ID, Write, false)       // the folder object only
		f.grant(f.root, f.eng.ID, f.staff.ID, Write, true)        // users and group members below staff
		f.grant(f.root, f.carol.ID, f.bob.ID, Write, false)       // a user principal on a user
		f.grant(f.root, f.staff.ID, f.erin.ID, Credentials, true) // does not imply write
		if _, err := f.dir.UpdateUser(ctx, f.root, f.carol.ID, directory.UserPatch{Enabled: new(bool)}); err != nil {
			t.Fatal(err)
		}
		var users []directory.User
		if err := gdb.Find(&users).Error; err != nil {
			t.Fatal(err)
		}
		dave := f.user(f.tools.ID, "dave")
		for _, obj := range []uuid.UUID{f.alice.ID, f.carol.ID, dave.ID, nina.ID, f.apps.ID, f.tools.ID, f.eng.ID} {
			got, err := f.s.Holders(ctx, Write, obj)
			if err != nil {
				t.Fatal(err)
			}
			var want []uuid.UUID
			for _, u := range append(users, dave) {
				if u.Active(time.Now()) && f.can(u.ID, Write, obj) {
					want = append(want, u.ID)
				}
			}
			sortIDs(got)
			sortIDs(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s: Holders %v, Can %v", obj, got, want)
			}
		}
		// Spot checks of the rules themselves.
		h, _ := f.s.Holders(ctx, Write, dave.ID)
		if slices.Contains(h, f.erin.ID) || slices.Contains(h, f.carol.ID) || !slices.Contains(h, f.alice.ID) {
			t.Errorf("dave's holders: %v", h)
		}
		h, _ = f.s.Holders(ctx, Write, nina.ID)
		if slices.Contains(h, nina.ID) || !slices.Contains(h, f.alice.ID) || !slices.Contains(h, f.bob.ID) {
			t.Errorf("nina's holders: %v", h)
		}
		h, _ = f.s.Holders(ctx, Write, f.tools.ID)
		if slices.Contains(h, f.bob.ID) {
			t.Errorf("expired membership counted: %v", h)
		}
	})
}

func sortIDs(ids []uuid.UUID) {
	slices.SortFunc(ids, func(a, b uuid.UUID) int {
		if a.String() < b.String() {
			return -1
		} else if a.String() > b.String() {
			return 1
		}
		return 0
	})
}
