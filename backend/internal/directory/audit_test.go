package directory

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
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

// TestAuditFilters: the actor and action filters select the events they name, and together.
func TestAuditFilters(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, System, RootID, user("alice")))
		off, on := false, true
		must[User](t)(s.UpdateUser(ctx, carol, alice.ID, UserPatch{Enabled: &off}))
		must[User](t)(s.UpdateUser(ctx, System, alice.ID, UserPatch{Enabled: &on}))
		count := func(q AuditQuery) int {
			q.Limit = 50
			return len(must[[]AuditEvent](t)(s.Audit(ctx, q)))
		}
		if n := count(AuditQuery{Actor: &carol.ID}); n != 1 {
			t.Errorf("events by carol: %d, want 1", n)
		}
		if n := count(AuditQuery{Action: "user.update"}); n != 2 {
			t.Errorf("user.update events: %d, want 2", n)
		}
		if n := count(AuditQuery{Actor: &carol.ID, Action: "user.update"}); n != 1 {
			t.Errorf("user.update by carol: %d, want 1", n)
		}
		if n := count(AuditQuery{Actor: &carol.ID, Action: "user.create"}); n != 0 {
			t.Errorf("user.create by carol: %d, want 0", n)
		}
	})
}

// TestAuditActionsListed: every action literal passed to a record call in the backend is in
// AuditActions. The actions built from a kind ("<kind>.move", "<kind>.delete") and the request
// decisions passed as a variable are not literals here and are listed by hand.
func TestAuditActionsListed(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 3 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "record", "Record", "event":
				if lit, ok := call.Args[2].(*ast.BasicLit); ok {
					action, _ := strconv.Unquote(lit.Value)
					if !ValidAuditAction(action) {
						t.Errorf("%s: action %q is not in AuditActions", fset.Position(lit.Pos()), action)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
