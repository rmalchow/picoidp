package access

import (
	"slices"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestRootsAndMove(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		// carol: recursive read on staff, recursive credentials on staff/eng (below it, dropped),
		// non-recursive members on apps and on the group wiki below it (kept).
		f.grant(f.root, f.staff.ID, f.carol.ID, Read, true)
		f.grant(f.root, f.eng.ID, f.carol.ID, Credentials, true)
		f.grant(f.root, f.apps.ID, f.carol.ID, Members, false)
		f.grant(f.root, f.wiki, f.carol.ID, Members, false)
		roots, err := f.s.Roots(ctx, f.carol.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(roots) != 3 || !slices.Contains(roots, f.staff.ID) || !slices.Contains(roots, f.apps.ID) || !slices.Contains(roots, f.wiki) {
			t.Errorf("roots: %v", roots)
		}
		if roots, _ := f.s.Roots(ctx, f.root.ID); len(roots) != 1 || roots[0] != directory.RootID {
			t.Errorf("administrator's roots: %v", roots)
		}

		// erin: non-recursive admin on tools, recursive admin on staff/eng (so create there).
		f.grant(f.root, f.tools.ID, f.erin.ID, Admin, false)
		f.grant(f.root, f.eng.ID, f.erin.ID, Admin, true)
		if ok, _ := f.s.CanMove(ctx, f.erin.ID, f.tools.ID, f.eng.ID); ok {
			t.Error("folder moved with a non-recursive admin")
		}
		if ok, _ := f.s.CanMove(ctx, f.erin.ID, f.alice.ID, f.eng.ID); !ok {
			t.Error("user move refused")
		}
		if ok, _ := f.s.CanRecursively(ctx, f.root.ID, Admin, directory.RootID); !ok {
			t.Error("the administrator lacks recursive admin on the root")
		}
		es, err := f.s.EntriesFor(ctx, f.carol.ID, f.alice.ID)
		if err != nil || len(es) != 2 {
			t.Errorf("carol's entries on alice: %+v %v", es, err)
		}
	})
}
