package directory

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// searchFixture:
//
//	/ (root)        admin (admin@acmealias.org), e2e-admin, zed (ali@example.org), yusuf (expired),
//	                group ali, client app ("Aliases App")
//	├─ staff        group wiki-editors ("For all aliases")
//	│  └─ eng       alice ("Alice Smith"), bob (disabled)
//	└─ hr           nat ("Özlem Natan")
type searchFixture struct {
	staff, eng, hr                          Folder
	alice, bob, admin, e2e, zed, nat, yusuf User
	ali, editors                            Group
	app                                     Client
}

func newSearchFixture(t *testing.T, s *Service) searchFixture {
	t.Helper()
	var f searchFixture
	f.staff = must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "staff"))
	f.eng = must[Folder](t)(s.CreateFolder(ctx, carol, f.staff.ID, "eng"))
	f.hr = must[Folder](t)(s.CreateFolder(ctx, carol, RootID, "hr"))
	mk := func(folder uuid.UUID, name, email, display string, enabled bool, exp *time.Time) User {
		return must[User](t)(s.CreateUser(ctx, carol, folder, UserInput{Username: name, Email: email, DisplayName: display, Enabled: enabled, ExpiresAt: exp}))
	}
	past := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.alice = mk(f.eng.ID, "alice", "alice@example.org", "Alice Smith", true, nil)
	f.bob = mk(f.eng.ID, "bob", "bob@example.org", "", false, nil)
	f.admin = mk(RootID, "admin", "admin@acmealias.org", "", true, nil)
	f.e2e = mk(RootID, "e2e-admin", "e2e-admin@acmealias.org", "E2E Admin", true, nil)
	f.zed = mk(RootID, "zed", "ali@example.org", "", true, nil)
	f.nat = mk(f.hr.ID, "nat", "nat@example.org", "Özlem Natan", true, nil)
	f.yusuf = mk(RootID, "yusuf", "yusuf@example.org", "", true, &past)
	f.ali = must[Group](t)(s.CreateGroup(ctx, carol, RootID, "ali", ""))
	f.editors = must[Group](t)(s.CreateGroup(ctx, carol, f.staff.ID, "wiki-editors", "For all aliases"))
	app, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "app", Name: "Aliases App", GrantTypes: []string{GrantClientCredentials}, Confidential: true})
	if err != nil {
		t.Fatal(err)
	}
	f.app = app
	return f
}

func itemNames(its []Item) string {
	var out []string
	for _, it := range its {
		out = append(out, it.Name)
	}
	return strings.Join(out, ",")
}

// all is q with every object allowed.
func all(q ObjectQuery) ObjectQuery { q.Allowed = Unrestricted(); return q }

func users(st UserState) ObjectQuery {
	return ObjectQuery{Kinds: []string{KindUser}, Users: st, Allowed: Unrestricted(), Limit: 50}
}

func TestFind(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		find := func(q ObjectQuery) Page {
			t.Helper()
			return must[Page](t)(s.Find(ctx, q))
		}
		u := func(q string, st UserState) string {
			t.Helper()
			uq := users(st)
			uq.Q = q
			return itemNames(find(uq).Items)
		}

		// Ranking: name prefix, email prefix, display-name prefix, then any other match. Emails match
		// from their start only: "ali" finds neither admin@acmealias.org nor e2e-admin@acmealias.org.
		uq := users(UsersActive)
		uq.Q = "ali"
		if p := find(uq); itemNames(p.Items) != "alice,zed" || p.Total != 2 || p.Next != nil {
			t.Errorf("ali: %s total %d", itemNames(p.Items), p.Total)
		}
		if got := u("ali", UsersAll); got != "alice,zed" {
			t.Errorf("ali, inactive: %s", got)
		}
		// Display names and descriptions under full case folding; rank 3 before 4.
		for q, want := range map[string]string{"Öz": "nat", "na": "nat", "alice@ex": "alice", "example.org": "", "smith": "alice"} {
			if got := u(q, UsersActive); got != want {
				t.Errorf("%s: %s, want %s", q, got, want)
			}
		}
		if got := itemNames(find(all(ObjectQuery{Kinds: []string{KindGroup}, Q: "ALIASES", Limit: 50})).Items); got != "wiki-editors" {
			t.Errorf("group description: %s", got)
		}
		if got := itemNames(find(all(ObjectQuery{Kinds: []string{KindClient}, Q: "aliases", Limit: 50})).Items); got != "app" {
			t.Errorf("client display name: %s", got)
		}

		// Without q: by key; inactive users only on request; the reserved client never.
		if got := u("", UsersActive); got != "admin,alice,e2e-admin,nat,zed" {
			t.Errorf("active users: %s", got)
		}
		if p := find(all(ObjectQuery{Kinds: []string{KindUser}, Limit: 0})); p.Total != 7 || len(p.Items) != 0 || p.Next != nil {
			t.Errorf("limit 0: %+v", p)
		}
		if p := find(all(ObjectQuery{Kinds: []string{KindClient}, Limit: 50})); p.Total != 1 || itemNames(p.Items) != "app" {
			t.Errorf("clients: %+v", p)
		}

		// Paging through a ranked result and an unranked one returns every row once, in order; every
		// kind, every page size, the exactly full last page without next.
		for _, q := range []string{"ali", "a", ""} {
			for _, kinds := range [][]string{{KindUser}, nil} {
				whole := find(all(ObjectQuery{Kinds: kinds, Q: q, Limit: 200}))
				for limit := 1; limit <= 4; limit++ {
					var paged []Item
					var after *uuid.UUID
					for i := 0; ; i++ {
						p := find(all(ObjectQuery{Kinds: kinds, Q: q, After: after, Limit: limit}))
						paged = append(paged, p.Items...)
						if p.Total != whole.Total || i > 30 || (p.Next != nil && len(p.Items) != limit) {
							t.Fatalf("q=%q kinds %v limit %d: total %d, want %d, %d items", q, kinds, limit, p.Total, whole.Total, len(p.Items))
						}
						if p.Next == nil {
							break
						}
						after = p.Next
					}
					if itemNames(paged) != itemNames(whole.Items) {
						t.Errorf("q=%q kinds %v limit %d: paged %s, whole %s", q, kinds, limit, itemNames(paged), itemNames(whole.Items))
					}
				}
			}
		}

		// Every kind ranked together: the group ali (0), alice (1), zed's email (2), app's display
		// name (3), then wiki-editors' description (4).
		if got := itemNames(find(all(ObjectQuery{Q: "ali", Limit: 50})).Items); got != "ali,alice,zed,app,wiki-editors" {
			t.Errorf("every kind, ali: %s", got)
		}
		if p := find(all(ObjectQuery{Q: "ali", Limit: 2})); itemNames(p.Items) != "ali,alice" || p.Total != 5 || p.Next == nil || *p.Next != f.alice.ID {
			t.Errorf("every kind, cut: %s %d", itemNames(p.Items), p.Total)
		}

		// Conditions: none finds nothing; by range, by id, and folders above.
		if p := find(ObjectQuery{Kinds: []string{KindUser}, Allowed: &Condition{SQL: "1 = 0"}, Limit: 50}); len(p.Items) != 0 || p.Total != 0 {
			t.Errorf("no entry: %+v", p)
		}
		eng := &Condition{SQL: "o.path >= ? AND o.path < ? OR o.id IN ?", Args: []any{f.eng.Path, PathEnd(f.eng.Path), []uuid.UUID{RootID, f.staff.ID}}}
		if p := find(ObjectQuery{Kinds: []string{KindUser}, Allowed: eng, Limit: 50}); itemNames(p.Items) != "alice,bob" || p.Total != 2 {
			t.Errorf("eng users: %+v", p)
		}
		if p := find(ObjectQuery{Kinds: []string{KindFolder}, Allowed: eng, Limit: 50}); itemNames(p.Items) != "/,eng,staff" || p.Total != 3 {
			t.Errorf("eng folders: %s", itemNames(p.Items))
		}
		if p := find(ObjectQuery{Kinds: []string{KindUser}, Allowed: &Condition{SQL: "o.id IN ?", Args: []any{[]uuid.UUID{f.nat.ID}}}, Limit: 50}); itemNames(p.Items) != "nat" {
			t.Errorf("by id: %s", itemNames(p.Items))
		}
		// A cursor outside the condition, filtered out, of another kind, the admin client, deleted,
		// or unknown, is unknown.
		gone := must[User](t)(s.CreateUser(ctx, carol, RootID, user("gone")))
		if err := s.DeleteUser(ctx, carol, gone.ID); err != nil {
			t.Fatal(err)
		}
		unknown := uuid.Must(uuid.NewV7())
		for _, q := range []ObjectQuery{
			{Kinds: []string{KindUser}, Allowed: eng, After: &f.nat.ID, Limit: 50},
			{Kinds: []string{KindUser}, Users: UsersActive, Allowed: eng, After: &f.bob.ID, Limit: 50},
			{Kinds: []string{KindGroup}, Allowed: Unrestricted(), After: &f.alice.ID, Limit: 50},
			{Kinds: []string{KindClient}, Allowed: Unrestricted(), After: &AdminClientID, Limit: 50},
			{Allowed: Unrestricted(), After: &AdminClientID, Limit: 50},
			{Allowed: Unrestricted(), After: &gone.ID, Limit: 50},
			{Allowed: Unrestricted(), After: &unknown, Limit: 50},
			{Allowed: Unrestricted(), Q: "ali", After: &f.nat.ID, Limit: 50},
		} {
			if _, err := s.Find(ctx, q); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("cursor %v: %v", q.After, err)
			}
		}

		// Under: in the folder or below, at every depth, leaves included; folders strictly below.
		under := func(path string, kinds ...string) string {
			return itemNames(find(all(ObjectQuery{Kinds: kinds, Under: path, Limit: 50})).Items)
		}
		if got := under(f.staff.Path, KindUser); got != "alice,bob" {
			t.Errorf("users under staff: %s", got)
		}
		if got := under(f.staff.Path, KindFolder); got != "eng" {
			t.Errorf("folders under staff: %s", got)
		}
		if got := under(f.staff.Path); got != "eng,alice,bob,wiki-editors" {
			t.Errorf("under staff: %s", got)
		}
		if got := under(f.eng.Path); got != "alice,bob" {
			t.Errorf("under eng: %s", got)
		}
		if got := under("/"+RootID.String()+"/", KindFolder); got != "eng,hr,staff" {
			t.Errorf("folders under the root: %s", got)
		}

		// The admin client is never found, not even by id.
		if p := find(all(ObjectQuery{IDs: []uuid.UUID{AdminClientID}, Limit: 50})); p.Total != 0 {
			t.Errorf("admin client by id: %+v", p)
		}
		if got := itemNames(find(all(ObjectQuery{Q: "idp-admin", Limit: 50})).Items); got != "" {
			t.Errorf("admin client by name: %s", got)
		}
	})
}

// TestFindFilters: every filter of ObjectQuery alone and mixed (object-query design.md Decision 9).
func TestFindFilters(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		find := func(q ObjectQuery) string {
			t.Helper()
			if q.Allowed == nil {
				q.Allowed = Unrestricted()
			}
			if q.Limit == 0 {
				q.Limit = 50
			}
			p := must[Page](t)(s.Find(ctx, q))
			if int(p.Total) != len(p.Items) {
				t.Errorf("%+v: total %d, %d items", q, p.Total, len(p.Items))
			}
			return itemNames(p.Items)
		}
		check := func(what, got, want string) {
			t.Helper()
			if got != want {
				t.Errorf("%s: %s, want %s", what, got, want)
			}
		}
		later := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
		past := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		for _, m := range []struct {
			g, u uuid.UUID
			exp  *time.Time
		}{{f.editors.ID, f.alice.ID, nil}, {f.editors.ID, f.bob.ID, nil}, {f.editors.ID, f.nat.ID, &later},
			{f.ali.ID, f.alice.ID, &past}, {f.ali.ID, f.zed.ID, nil}} {
			if err := s.AddMember(ctx, carol, m.g, m.u, m.exp, ""); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range []uuid.UUID{f.staff.ID, f.editors.ID, f.alice.ID, f.ali.ID} {
			if err := s.AddClientPrincipal(ctx, carol, f.app.ID, p); err != nil {
				t.Fatal(err)
			}
		}
		awaiting := must[User](t)(s.SignUpUser(ctx, uuid.Must(uuid.NewV7()), f.eng.ID, UserInput{Username: "nina", Email: "nina@example.org"}, true, nil))
		// A launch URL is never searched: app's is https://aliases.example.org/.
		launch := "https://zzlaunch.example.org/"
		must[Client](t)(s.UpdateClient(ctx, carol, f.app.ID, ClientPatch{LaunchURL: &launch}))

		k := func(kinds ...string) []string { return kinds }
		// Kinds × Q × Parent.
		check("kinds folder,group", find(ObjectQuery{Kinds: k(KindFolder, KindGroup)}), "/,eng,hr,staff,ali,wiki-editors")
		check("kinds all four", find(ObjectQuery{Kinds: k(KindFolder, KindUser, KindGroup, KindClient), Parent: &f.staff.ID}), "eng,wiki-editors")
		check("parent root", find(ObjectQuery{Parent: &RootID, Users: UsersActive}), "hr,staff,admin,e2e-admin,zed,ali,app")
		check("parent root, all users", find(ObjectQuery{Parent: &RootID}), "hr,staff,admin,e2e-admin,yusuf,zed,ali,app")
		check("parent × q", find(ObjectQuery{Parent: &RootID, Q: "ali"}), "ali,zed,app")
		check("parent × q × kinds", find(ObjectQuery{Parent: &RootID, Q: "ali", Kinds: k(KindUser, KindClient)}), "zed,app")
		check("q never a launch URL", find(ObjectQuery{Q: "zzlaunch"}), "")
		check("q, a percent sign literal", find(ObjectQuery{Q: "%"}), "")
		// MemberOf (current memberships only) × Parent; kinds never implied.
		check("member_of editors", find(ObjectQuery{MemberOf: &f.editors.ID}), "alice,bob,nat")
		check("member_of editors, active", find(ObjectQuery{MemberOf: &f.editors.ID, Users: UsersActive}), "alice,nat")
		check("member_of × parent", find(ObjectQuery{MemberOf: &f.editors.ID, Parent: &f.eng.ID}), "alice,bob")
		check("member_of × kind group", find(ObjectQuery{MemberOf: &f.editors.ID, Kinds: k(KindGroup)}), "")
		check("member_of ali (alice expired)", find(ObjectQuery{MemberOf: &f.ali.ID}), "zed")
		check("member_of a user", find(ObjectQuery{MemberOf: &f.alice.ID}), "")
		// Member, an expired membership left out.
		check("member alice", find(ObjectQuery{Member: &f.alice.ID}), "wiki-editors")
		check("member zed", find(ObjectQuery{Member: &f.zed.ID}), "ali")
		check("member × q", find(ObjectQuery{Member: &f.nat.ID, Q: "aliases"}), "wiki-editors")
		// PrincipalOf × Kinds × Q.
		check("principal_of", find(ObjectQuery{PrincipalOf: &f.app.ID}), "staff,alice,ali,wiki-editors")
		check("principal_of × kinds", find(ObjectQuery{PrincipalOf: &f.app.ID, Kinds: k(KindGroup)}), "ali,wiki-editors")
		check("principal_of × kinds × q", find(ObjectQuery{PrincipalOf: &f.app.ID, Kinds: k(KindGroup, KindUser), Q: "ali"}), "ali,alice,wiki-editors")
		// IDs × Kinds; an empty IDs list finds nothing.
		ids := []uuid.UUID{f.alice.ID, f.ali.ID, f.staff.ID, uuid.Must(uuid.NewV7())}
		check("ids", find(ObjectQuery{IDs: ids}), "staff,alice,ali")
		check("ids × kinds", find(ObjectQuery{IDs: ids, Kinds: k(KindUser)}), "alice")
		check("ids empty", find(ObjectQuery{IDs: []uuid.UUID{}}), "")
		// User state touches users only, on a multi-kind search.
		check("active, every kind under eng", find(ObjectQuery{Under: f.eng.Path, Users: UsersActive}), "alice")
		check("all, every kind under eng", find(ObjectQuery{Under: f.eng.Path}), "alice,bob,nina")
		check("awaiting, every kind under staff", find(ObjectQuery{Under: f.staff.Path, Users: UsersAwaiting}), "eng,nina,wiki-editors")
		check("awaiting, users", find(ObjectQuery{Kinds: k(KindUser), Users: UsersAwaiting}), awaiting.Username)
		check("awaiting × group", find(ObjectQuery{Kinds: k(KindUser, KindGroup), Users: UsersAwaiting}), "nina,ali,wiki-editors")
		check("expired user, active", find(ObjectQuery{IDs: []uuid.UUID{f.yusuf.ID}, Users: UsersActive}), "")

		// Programming errors: no Allowed; more than 500 ids; an unknown kind.
		if _, err := s.Find(ctx, ObjectQuery{Limit: 50}); err == nil {
			t.Error("nil Allowed accepted")
		}
		if _, err := s.Find(ctx, ObjectQuery{IDs: make([]uuid.UUID, idChunk+1), Allowed: Unrestricted(), Limit: 50}); err == nil {
			t.Error("501 ids accepted")
		}
		if _, err := s.Find(ctx, ObjectQuery{Kinds: k("robot"), Allowed: Unrestricted(), Limit: 50}); err == nil {
			t.Error("unknown kind accepted")
		}
		// Items chunks: more than 500 ids answered.
		many := append(make([]uuid.UUID, 0, 1200), f.alice.ID)
		for range 1100 {
			many = append(many, uuid.Must(uuid.NewV7()))
		}
		many = append(many, f.app.ID, AdminClientID)
		if its := must[map[uuid.UUID]Item](t)(s.Items(ctx, many)); len(its) != 2 || its[f.app.ID].Address != launch {
			t.Errorf("items: %v", its)
		}
	})
}

// TestFindBracketing: every fragment the builder emits is bracketed, so a condition spanning
// lines with a top-level OR cannot escape the conjunction (review C1).
func TestFindBracketing(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		multi := &Condition{SQL: "o.kind = 0\n\tOR o.kind = 1", Args: nil}
		q := ObjectQuery{
			Kinds: []string{KindGroup}, IDs: []uuid.UUID{f.ali.ID}, Q: "ali", Under: f.staff.Path, Parent: &f.staff.ID,
			MemberOf: &f.editors.ID, Member: &f.alice.ID, PrincipalOf: &f.app.ID, Users: UsersActive, Allowed: multi,
		}
		p, err := q.where(s.now(), false)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.parts) != 11 {
			t.Errorf("%d fragments: %v", len(p.parts), p.parts)
		}
		for _, part := range p.parts {
			if !strings.HasPrefix(part, "(") || !strings.HasSuffix(part, ")") {
				t.Errorf("unbracketed: %q", part)
			}
		}
		dry, err := Query(gdb.Session(&gorm.Session{DryRun: true}), q, s.now())
		if err != nil {
			t.Fatal(err)
		}
		stmt := dry.Find(&[]objectRow{}).Statement
		if sql := stmt.SQL.String(); !strings.Contains(sql, "(o.kind = 0\n\tOR o.kind = 1)") || !regexp.MustCompile(`AND \(o\.kind <> (\?|\$\d+) OR \(o\.enabled = `).MatchString(sql) {
			t.Errorf("rendered: %s", sql)
		}
		// In effect: groups only, with an OR over folders and users, finds no folder.
		if p := must[Page](t)(s.Find(ctx, ObjectQuery{Kinds: []string{KindGroup}, Allowed: multi, Limit: 50})); p.Total != 0 {
			t.Errorf("escaped: %s", itemNames(p.Items))
		}
		if p := must[Page](t)(s.Find(ctx, ObjectQuery{IDs: []uuid.UUID{f.ali.ID}, Allowed: &Condition{SQL: "1 = 0\nOR 1 = 0"}, Limit: 50})); p.Total != 0 {
			t.Errorf("check escaped: %s", itemNames(p.Items))
		}
	})
}

// TestMembershipRows: the members and memberships listings return mapping rows, newest first,
// every row of the relation whether readable or not; q keeps readable matches only (Decision 17).
func TestMembershipRows(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		g := must[Group](t)(s.CreateGroup(ctx, carol, f.eng.ID, "eng-admins", "Engineering administrators"))
		later := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
		past := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		base := s.now()
		tick := 0
		s.now = func() time.Time { return base.Add(time.Duration(tick) * time.Minute) }
		for _, m := range []struct {
			g, u uuid.UUID
			exp  *time.Time
		}{{g.ID, f.alice.ID, &later}, {g.ID, f.bob.ID, nil}, {g.ID, f.admin.ID, nil}, {g.ID, f.zed.ID, &past},
			{f.editors.ID, f.alice.ID, nil}, {f.ali.ID, f.alice.ID, nil}, {g.ID, f.nat.ID, nil}} {
			tick++
			if err := s.AddMember(ctx, carol, m.g, m.u, m.exp, "n"); err != nil {
				t.Fatal(err)
			}
		}
		rows := func(q MappingQuery) Rows[Membership] {
			t.Helper()
			return must[Rows[Membership]](t)(s.MembershipRows(ctx, q))
		}
		users := func(r Rows[Membership]) []uuid.UUID {
			var out []uuid.UUID
			for _, m := range r.Items {
				out = append(out, m.MemberUserID)
			}
			return out
		}
		groups := func(r Rows[Membership]) []uuid.UUID {
			var out []uuid.UUID
			for _, m := range r.Items {
				out = append(out, m.GroupID)
			}
			return out
		}
		// Newest first, the expired zed absent; paged by the membership id.
		p := rows(MappingQuery{Group: &g.ID, Limit: 2})
		if !slices.Equal(users(p), []uuid.UUID{f.nat.ID, f.admin.ID}) || p.Total != 4 || p.Next == nil || *p.Next != p.Items[1].ID {
			t.Errorf("page 1: %+v", p)
		}
		p = rows(MappingQuery{Group: &g.ID, Limit: 2, After: p.Next})
		if !slices.Equal(users(p), []uuid.UUID{f.bob.ID, f.alice.ID}) || p.Next != nil || p.Total != 4 {
			t.Errorf("page 2 (exactly full): %+v", p)
		}
		if p := rows(MappingQuery{Group: &g.ID, Limit: 0}); p.Total != 4 || len(p.Items) != 0 {
			t.Errorf("limit 0: %+v", p)
		}
		if p := rows(MappingQuery{Group: &g.ID, Expiring: true, Limit: 50}); !slices.Equal(users(p), []uuid.UUID{f.alice.ID}) ||
			!p.Items[0].ExpiresAt.Equal(later) || p.Items[0].Note != "n" || p.Items[0].GroupID != g.ID {
			t.Errorf("expiring: %+v", p)
		}
		// Rows of unreadable members are listed without q; q needs the read condition and keeps
		// readable matches only.
		none := &Condition{SQL: "1 = 0"}
		if p := rows(MappingQuery{Group: &g.ID, Read: none, Limit: 50}); p.Total != 4 {
			t.Errorf("unreadable rows: %+v", p)
		}
		if _, err := s.MembershipRows(ctx, MappingQuery{Group: &g.ID, Q: "ali", Limit: 50}); err == nil {
			t.Error("q without a read condition accepted")
		}
		if p := rows(MappingQuery{Group: &g.ID, Q: "ALI", Read: Unrestricted(), Limit: 50}); !slices.Equal(users(p), []uuid.UUID{f.alice.ID}) || p.Total != 1 {
			t.Errorf("q name: %+v", p)
		}
		if p := rows(MappingQuery{Group: &g.ID, Q: "ALI", Read: none, Limit: 50}); len(p.Items) != 0 || p.Total != 0 {
			t.Errorf("q, unreadable: %+v", p)
		}
		inEng := &Condition{SQL: "o.path >= ? AND o.path < ?", Args: []any{f.eng.Path, PathEnd(f.eng.Path)}}
		if p := rows(MappingQuery{Group: &g.ID, Q: "bob@ex", Read: inEng, Limit: 50}); !slices.Equal(users(p), []uuid.UUID{f.bob.ID}) {
			t.Errorf("q email in the condition: %+v", p)
		}
		if p := rows(MappingQuery{Group: &g.ID, Q: "nat", Read: inEng, Limit: 50}); len(p.Items) != 0 {
			t.Errorf("q outside the condition: %+v", p)
		}
		if p := rows(MappingQuery{Group: &g.ID, Q: "example.org", Read: Unrestricted(), Limit: 50}); len(p.Items) != 0 {
			t.Errorf("q email domain: %+v", p)
		}
		// Cursors: an expired row, another group's row, an unknown id.
		var zedRow, otherRow Membership
		if err := gdb.Where("group_id = ? AND member_user_id = ?", g.ID, f.zed.ID).Take(&zedRow).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Where("group_id = ? AND member_user_id = ?", f.editors.ID, f.alice.ID).Take(&otherRow).Error; err != nil {
			t.Fatal(err)
		}
		for _, after := range []uuid.UUID{zedRow.ID, otherRow.ID, uuid.Must(uuid.NewV7())} {
			if _, err := s.MembershipRows(ctx, MappingQuery{Group: &g.ID, After: &after, Limit: 50}); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("cursor %s: %v", after, err)
			}
		}
		if _, err := s.MembershipRows(ctx, MappingQuery{Limit: 50}); err == nil {
			t.Error("no anchor accepted")
		}

		// alice's memberships, newest first; the description only within the condition.
		if p := rows(MappingQuery{User: &f.alice.ID, Limit: 50}); !slices.Equal(groups(p), []uuid.UUID{f.ali.ID, f.editors.ID, g.ID}) || p.Total != 3 {
			t.Errorf("alice's groups: %+v", p)
		}
		if p := rows(MappingQuery{User: &f.alice.ID, Q: "administrators", Read: none, Limit: 50}); len(p.Items) != 0 {
			t.Errorf("description outside the condition: %+v", p)
		}
		if p := rows(MappingQuery{User: &f.alice.ID, Q: "administrators", Read: inEng, Limit: 50}); !slices.Equal(groups(p), []uuid.UUID{g.ID}) {
			t.Errorf("description in the condition: %+v", p)
		}
		if p := rows(MappingQuery{User: &f.alice.ID, Expiring: true, Limit: 1}); !slices.Equal(groups(p), []uuid.UUID{g.ID}) || p.Next != nil {
			t.Errorf("alice's expiring: %+v", p)
		}
		// A renewal keeps the row and its place.
		if err := s.AddMember(ctx, carol, g.ID, f.alice.ID, nil, "renewed"); err != nil {
			t.Fatal(err)
		}
		if p := rows(MappingQuery{Group: &g.ID, Limit: 50}); !slices.Equal(users(p), []uuid.UUID{f.nat.ID, f.admin.ID, f.bob.ID, f.alice.ID}) || p.Items[3].Note != "renewed" {
			t.Errorf("after renewal: %+v", p)
		}
	})
}

// TestClientPrincipalRows: a client's principals as rows, newest first, by kind, q readable only.
func TestClientPrincipalRows(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		base := s.now()
		tick := 0
		s.now = func() time.Time { return base.Add(time.Duration(tick) * time.Minute) }
		for _, p := range []uuid.UUID{f.staff.ID, f.editors.ID, f.alice.ID, f.ali.ID} {
			tick++
			if err := s.AddClientPrincipal(ctx, carol, f.app.ID, p); err != nil {
				t.Fatal(err)
			}
		}
		rows := func(q MappingQuery) Rows[ClientPrincipalRow] {
			t.Helper()
			return must[Rows[ClientPrincipalRow]](t)(s.ClientPrincipalRows(ctx, f.app.ID, q))
		}
		ids := func(r Rows[ClientPrincipalRow]) []uuid.UUID {
			var out []uuid.UUID
			for _, p := range r.Items {
				out = append(out, p.PrincipalID)
			}
			return out
		}
		p := rows(MappingQuery{Limit: 3})
		if !slices.Equal(ids(p), []uuid.UUID{f.ali.ID, f.alice.ID, f.editors.ID}) || p.Total != 4 || p.Next == nil || *p.Next != f.editors.ID ||
			p.Items[0].PrincipalKind != KindGroup || p.Items[1].PrincipalKind != KindUser || p.Items[0].ClientID != f.app.ID ||
			!p.Items[0].CreatedAt.Equal(base.Add(4*time.Minute)) {
			t.Errorf("page 1: %+v", p)
		}
		p = rows(MappingQuery{Limit: 3, After: p.Next})
		if !slices.Equal(ids(p), []uuid.UUID{f.staff.ID}) || p.Next != nil || p.Items[0].PrincipalKind != KindFolder {
			t.Errorf("page 2: %+v", p)
		}
		if p := rows(MappingQuery{Kinds: []string{KindGroup, KindFolder}, Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.ali.ID, f.editors.ID, f.staff.ID}) || p.Total != 3 {
			t.Errorf("kinds: %+v", p)
		}
		none := &Condition{SQL: "1 = 0"}
		if p := rows(MappingQuery{Read: none, Limit: 50}); p.Total != 4 {
			t.Errorf("unreadable rows without q: %+v", p)
		}
		if p := rows(MappingQuery{Q: "edit", Read: Unrestricted(), Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.editors.ID}) {
			t.Errorf("q: %+v", p)
		}
		if p := rows(MappingQuery{Q: "edit", Read: none, Limit: 50}); p.Total != 0 {
			t.Errorf("q, unreadable: %+v", p)
		}
		if _, err := s.ClientPrincipalRows(ctx, f.app.ID, MappingQuery{Q: "edit", Limit: 50}); err == nil {
			t.Error("q without a read condition accepted")
		}
		for _, after := range []uuid.UUID{f.bob.ID, uuid.Must(uuid.NewV7())} {
			if _, err := s.ClientPrincipalRows(ctx, f.app.ID, MappingQuery{After: &after, Limit: 50}); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("cursor %s: %v", after, err)
			}
		}
		if _, err := s.ClientPrincipalRows(ctx, f.app.ID, MappingQuery{Kinds: []string{"robot"}, Limit: 50}); err == nil {
			t.Error("unknown kind accepted")
		}
	})
}

func TestSearchKeys(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		u := must[User](t)(s.CreateUser(ctx, carol, RootID, UserInput{Username: "alice", Email: "alice@example.org", DisplayName: "Straße", Enabled: true}))
		g := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki", "Wiki Ä"))
		c, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		if u.DisplayNameKey != "strasse" || g.DescriptionKey != "wiki ä" || c.NameKey != strings.ToLower(c.Name) {
			t.Errorf("created: %q %q %q", u.DisplayNameKey, g.DescriptionKey, c.NameKey)
		}
		name := "Ö Two"
		must[User](t)(s.UpdateUser(ctx, carol, u.ID, UserPatch{DisplayName: &name}))
		must[Group](t)(s.UpdateGroup(ctx, carol, g.ID, GroupPatch{Description: &name}))
		must[Client](t)(s.UpdateClient(ctx, carol, c.ID, ClientPatch{Name: &name}))
		u2 := must[User](t)(s.User(ctx, u.ID))
		g2 := must[Group](t)(loadGroup(s.db, g.ID))
		c2 := must[Client](t)(s.Client(ctx, c.ID))
		if u2.DisplayNameKey != "ö two" || g2.DescriptionKey != "ö two" || c2.NameKey != "ö two" {
			t.Errorf("updated: %q %q %q", u2.DisplayNameKey, g2.DescriptionKey, c2.NameKey)
		}
	})
}
