package directory

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// rawObject inserts a common row (and for a folder its kind row) bypassing the service, as a
// writer that skipped the code's checks would: the database's own constraints must hold.
func rawObject(gdb *gorm.DB, kind int, parent Folder, name, address string) error {
	id := uuid.Must(uuid.NewV7())
	path := LeafPath(parent.Path, id)
	r := objectRow{ID: id, Kind: kind, ParentID: &parent.ID, Path: path, Name: name, NameKey: strings.ToLower(name),
		CreatedAt: parent.CreatedAt, UpdatedAt: parent.CreatedAt}
	if address != "" {
		r.Address = &address
		if kind == KindUserN {
			k := strings.ToLower(address)
			r.AddressKey = &k
		}
	}
	return gdb.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		switch kind {
		case KindFolderN:
			return tx.Create(&folderRow{ID: id}).Error
		case KindUserN:
			return tx.Create(&userRow{ID: id}).Error
		case KindGroupN:
			return tx.Create(&groupRow{ID: id}).Error
		}
		return tx.Create(&clientRow{ID: id, RedirectURIs: []string{}, PostLogoutURIs: []string{}, GrantTypes: GrantClientCredentials, GroupsFormat: "name"}).Error
	})
}

// TestUniqueness: the unique keys of the common table (object-query design.md Decision 3), through
// the service and bypassing it.
func TestUniqueness(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		root := must[Folder](t)(s.Folder(ctx, RootID))
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		apps := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "apps"))
		must[User](t)(s.CreateUser(ctx, carol, staff.ID, user("alice")))
		must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "editors", ""))
		in := wiki()
		in.LaunchURL = "https://wiki.example.org/"
		if _, _, err := s.CreateClient(ctx, carol, staff.ID, in); err != nil {
			t.Fatal(err)
		}

		// Refused by the code, naming the field.
		var ce *ConflictError
		for what, err := range map[string]error{
			"username":       second(s.CreateUser(ctx, carol, apps.ID, user("ALICE"))),
			"email":          second(s.CreateUser(ctx, carol, apps.ID, UserInput{Username: "al", Email: "Alice@example.org", Enabled: true})),
			"group name":     second(s.CreateGroup(ctx, carol, apps.ID, "Editors", "")),
			"sibling folder": second(s.CreateFolder(ctx, carol, RootID, "Staff")),
		} {
			if !errors.As(err, &ce) {
				t.Errorf("%s: %v", what, err)
			}
		}
		if _, _, err := s.CreateClient(ctx, carol, apps.ID, wiki()); !errors.As(err, &ce) {
			t.Errorf("slug: %v", err)
		}

		// Refused by the database alone.
		for what, err := range map[string]error{
			"username":       rawObject(gdb, KindUserN, apps, "alice", "other@example.org"),
			"email":          rawObject(gdb, KindUserN, apps, "other", "alice@example.org"),
			"group name":     rawObject(gdb, KindGroupN, apps, "editors", ""),
			"slug":           rawObject(gdb, KindClientN, apps, in.Slug, ""),
			"sibling folder": rawObject(gdb, KindFolderN, root, "staff", ""),
		} {
			if !errors.Is(err, gorm.ErrDuplicatedKey) {
				t.Errorf("%s bypassing the code: %v", what, err)
			}
		}

		// Allowed side by side: a folder and a user, group or client of one name in one folder; folders
		// of one name in two folders; two clients with one launch URL.
		must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "alice"))
		must[Folder](t)(s.CreateFolder(ctx, carol, apps.ID, "alice"))
		must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "editors"))
		must[Group](t)(s.CreateGroup(ctx, carol, apps.ID, "alice", ""))
		other := wiki()
		other.Slug, other.LaunchURL = "wiki2", in.LaunchURL
		if _, _, err := s.CreateClient(ctx, carol, apps.ID, other); err != nil {
			t.Errorf("two clients with one launch URL: %v", err)
		}
		if err := rawObject(gdb, KindClientN, apps, "wiki3", in.LaunchURL); err != nil {
			t.Errorf("a third, bypassing the code: %v", err)
		}
	})
}

func second[T any](_ T, err error) error { return err }

// TestCascades: deleting an object cascades its kind row, its entries as target and as principal,
// its admissions and memberships, while the audit trail records what it recorded before
// (object-query design.md Decision 5).
func TestCascades(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		s.ACL.Deleting = func(tx *gorm.DB, id uuid.UUID) (int64, error) {
			var n int64
			err := tx.Table("acl_entries").Where("target_id = ? OR principal_id = ?", id, id).Count(&n).Error
			return n, err
		}
		staff := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
		interns := must[Folder](t)(s.CreateFolder(ctx, carol, staff.ID, "interns"))
		alice := must[User](t)(s.CreateUser(ctx, carol, staff.ID, user("alice")))
		bob := must[User](t)(s.CreateUser(ctx, carol, staff.ID, user("bob")))
		g := must[Group](t)(s.CreateGroup(ctx, carol, staff.ID, "editors", ""))
		c, _, err := s.CreateClient(ctx, carol, staff.ID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range []uuid.UUID{alice.ID, bob.ID} {
			if err := s.AddMember(ctx, carol, g.ID, u, nil, ""); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []uuid.UUID{alice.ID, g.ID, interns.ID} {
			if err := s.AddClientPrincipal(ctx, carol, c.ID, p); err != nil {
				t.Fatal(err)
			}
		}
		entry := func(target, principal uuid.UUID, p string) {
			t.Helper()
			if err := gdb.Exec("INSERT INTO acl_entries (id, target_id, inherit, principal_id, permission, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
				uuid.Must(uuid.NewV7()), target, false, principal, p, s.ts(), s.ts()).Error; err != nil {
				t.Fatal(err)
			}
		}
		entry(alice.ID, bob.ID, "read")     // alice as target
		entry(c.ID, alice.ID, "write")      // alice as principal
		entry(staff.ID, alice.ID, "read")   // and again
		entry(staff.ID, g.ID, "members")    // the group as principal
		entry(interns.ID, bob.ID, "read")   // the folder as target
		entry(staff.ID, interns.ID, "read") // and as principal
		entry(c.ID, bob.ID, "credentials")  // the client as target
		count := func(table, cond string, args ...any) int64 {
			t.Helper()
			var n int64
			if err := gdb.Table(table).Where(cond, args...).Count(&n).Error; err != nil {
				t.Fatal(err)
			}
			return n
		}
		detail := func(action string) map[string]any {
			t.Helper()
			evs := events(t, gdb, action)
			if len(evs) != 1 {
				t.Fatalf("%d %s events", len(evs), action)
			}
			var d map[string]any
			_ = json.Unmarshal([]byte(evs[0].Detail), &d)
			return d
		}
		gone := func(id uuid.UUID) {
			t.Helper()
			for table, cond := range map[string]string{
				"directory_objects": "id = ?", "users": "id = ?", "user_groups": "id = ?", "folders": "id = ?", "clients": "id = ?",
				"acl_entries": "target_id = ? OR principal_id = ?", "memberships": "group_id = ? OR member_user_id = ?",
				"client_principals": "client_id = ? OR principal_id = ?",
			} {
				args := []any{id}
				if strings.Count(cond, "?") == 2 {
					args = append(args, id)
				}
				if n := count(table, cond, args...); n != 0 {
					t.Errorf("%s: %d rows left in %s", id, n, table)
				}
			}
		}

		if err := s.DeleteUser(ctx, carol, alice.ID); err != nil {
			t.Fatal(err)
		}
		if d := detail("user.delete"); d["acl_entries_removed"] != 3.0 || d["memberships_removed"] != 1.0 {
			t.Errorf("user.delete: %v", d)
		}
		gone(alice.ID)
		if err := s.DeleteGroup(ctx, carol, g.ID); err != nil {
			t.Fatal(err)
		}
		if d := detail("group.delete"); d["acl_entries_removed"] != 1.0 || d["memberships_removed"] != 1.0 {
			t.Errorf("group.delete: %v", d)
		}
		gone(g.ID)
		if err := s.DeleteFolder(ctx, carol, interns.ID); err != nil {
			t.Fatal(err)
		}
		if d := detail("folder.delete"); d["acl_entries_removed"] != 2.0 {
			t.Errorf("folder.delete: %v", d)
		}
		gone(interns.ID)
		// One client.principals event per removal by deletion, recorded before the cascade.
		var reasons []string
		for _, ev := range events(t, gdb, "client.principals") {
			var d map[string]any
			_ = json.Unmarshal([]byte(ev.Detail), &d)
			if r, ok := d["reason"].(string); ok {
				reasons = append(reasons, r)
			}
		}
		if !slices.Equal(reasons, []string{"user deleted", "group deleted", "folder deleted"}) {
			t.Errorf("client.principals reasons: %v", reasons)
		}
		if err := s.DeleteClient(ctx, carol, c.ID); err != nil {
			t.Fatal(err)
		}
		if d := detail("client.delete"); d["acl_entries_removed"] != 1.0 {
			t.Errorf("client.delete: %v", d)
		}
		gone(c.ID)
		if n := count("acl_entries", "1 = 1"); n != 0 {
			t.Errorf("%d entries left", n)
		}
	})
}

// TestFolderNotEmpty: a folder with anything in it cannot be deleted, by the code and, bypassing
// it, by the database (directory_objects.parent_id → folders, no cascade).
func TestFolderNotEmpty(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		for _, fill := range []func(parent uuid.UUID) error{
			func(p uuid.UUID) error { return second(s.CreateFolder(ctx, carol, p, "sub")) },
			func(p uuid.UUID) error { return second(s.CreateUser(ctx, carol, p, user("alice"))) },
			func(p uuid.UUID) error { return second(s.CreateGroup(ctx, carol, p, "editors", "")) },
			func(p uuid.UUID) error { _, _, err := s.CreateClient(ctx, carol, p, wiki()); return err },
		} {
			f := must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "f"+uuid.NewString()[:8]))
			if err := fill(f.ID); err != nil {
				t.Fatal(err)
			}
			wantErr(t, s.DeleteFolder(ctx, carol, f.ID), ErrNotEmpty)
			if err := gdb.Exec("DELETE FROM directory_objects WHERE id = ?", f.ID).Error; err == nil {
				t.Error("the database deleted a non-empty folder")
			}
			if err := gdb.Exec("DELETE FROM folders WHERE id = ?", f.ID).Error; err == nil {
				t.Error("the database deleted a non-empty folder's kind row")
			}
			if _, err := s.Folder(ctx, f.ID); err != nil {
				t.Errorf("folder gone: %v", err)
			}
		}
	})
}

// TestKindModelsTrap: the exported object types are no GORM models; a query through one fails on
// every dialect instead of reading a kind table alone (object-query design.md Decision 1).
func TestKindModelsTrap(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		gdb = gdb.Session(&gorm.Session{Logger: logger.Discard}) // the failures are expected
		for _, model := range []any{&[]Folder{}, &[]User{}, &[]Group{}, &[]Client{}} {
			if err := gdb.Find(model).Error; err == nil {
				t.Errorf("%T read through GORM", model)
			}
		}
		var n int64
		if err := gdb.Model(&User{}).Count(&n).Error; err == nil {
			t.Error("users counted through User")
		}
	})
}

// TestGORMModels lists the GORM model types of package directory (the types with a TableName),
// and fails when a source of the backend uses one of the four assembled types as a GORM model.
func TestGORMModels(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var models []string
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Name.Name != "TableName" || fn.Recv == nil {
					continue
				}
				if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
					models = append(models, id.Name)
				}
			}
		}
	}
	slices.Sort(models)
	want := []string{"AuditEvent", "Avatar", "Client", "ClientLogo", "ClientPrincipal", "Folder", "Group", "Membership", "MembershipRequest",
		"Settings", "User", "bulkUserRow", "clientRow", "consentRow", "folderRow", "groupRow", "objectRow", "userRow"}
	if !slices.Equal(models, want) {
		t.Errorf("GORM models: %v, want %v", models, want)
	}
	for _, m := range []interface{ TableName() string }{Folder{}, User{}, Group{}, Client{}} {
		if !strings.HasPrefix(m.TableName(), "use directory loaders: ") {
			t.Errorf("%T names the table %q", m, m.TableName())
		}
	}

	// No source passes a Folder, User, Group or Client to GORM as its model.
	stray := regexp.MustCompile(`\.(Model|Find|Take|First|Last|Create|Save|Delete|Updates?|Scan)\(&(directory\.)?(\[\])?(Folder|User|Group|Client)\{`)
	err = filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range stray.FindAllString(string(b), -1) {
			t.Errorf("%s: %s", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
