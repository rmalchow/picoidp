package directory

import (
	"errors"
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

func TestFind(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		find := func(q FindQuery) Page {
			t.Helper()
			return must[Page](t)(s.Find(ctx, q))
		}
		all := func(q FindQuery) FindQuery { q.Everywhere = true; return q }

		// Ranking: name prefix, email prefix, display-name prefix, then any other match. Emails match
		// from their start only: "ali" finds neither admin@acmealias.org nor e2e-admin@acmealias.org.
		p := find(all(FindQuery{Kind: KindUser, Q: "ali", Limit: 50}))
		if got := itemNames(p.Items); got != "alice,zed" || p.Total != 2 || p.Next != nil {
			t.Errorf("ali: %s total %d", got, p.Total)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "ali", Inactive: true, Limit: 50})).Items); got != "alice,zed" {
			t.Errorf("ali, inactive: %s", got)
		}
		// Display names and descriptions under full case folding; rank 3 before 4.
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "Öz", Limit: 50})).Items); got != "nat" {
			t.Errorf("Öz: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "na", Limit: 50})).Items); got != "nat" {
			t.Errorf("na: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "alice@ex", Limit: 50})).Items); got != "alice" {
			t.Errorf("full-address prefix: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "example.org", Limit: 50})).Items); got != "" {
			t.Errorf("domain: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Q: "smith", Limit: 50})).Items); got != "alice" {
			t.Errorf("smith: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindGroup, Q: "ALIASES", Limit: 50})).Items); got != "wiki-editors" {
			t.Errorf("group description: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindClient, Q: "aliases", Limit: 50})).Items); got != "app" {
			t.Errorf("client display name: %s", got)
		}

		// Without q: by key; inactive users only on request; the reserved client never.
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Limit: 50})).Items); got != "admin,alice,e2e-admin,nat,zed" {
			t.Errorf("active users: %s", got)
		}
		if p := find(all(FindQuery{Kind: KindUser, Inactive: true, Limit: 0})); p.Total != 7 || len(p.Items) != 0 {
			t.Errorf("limit 0: %+v", p)
		}
		if p := find(all(FindQuery{Kind: KindClient, Limit: 50})); p.Total != 1 || itemNames(p.Items) != "app" {
			t.Errorf("clients: %+v", p)
		}

		// Paging through a ranked result returns every row once, in order.
		for _, q := range []string{"ali", "a", ""} {
			whole := find(all(FindQuery{Kind: KindUser, Q: q, Inactive: true, Limit: 200}))
			var paged []Item
			var after *uuid.UUID
			for i := 0; ; i++ {
				p := find(all(FindQuery{Kind: KindUser, Q: q, Inactive: true, After: after, Limit: 2}))
				paged = append(paged, p.Items...)
				if p.Total != whole.Total || i > 10 {
					t.Fatalf("q=%q: total %d, want %d", q, p.Total, whole.Total)
				}
				if p.Next == nil {
					break
				}
				after = p.Next
			}
			if itemNames(paged) != itemNames(whole.Items) {
				t.Errorf("q=%q paged %s, whole %s", q, itemNames(paged), itemNames(whole.Items))
			}
		}

		// Reach: empty finds nothing; by prefix, by id, and folders above (Up).
		if p := find(FindQuery{Kind: KindUser, Limit: 50}); len(p.Items) != 0 || p.Total != 0 {
			t.Errorf("empty reach: %+v", p)
		}
		eng := Reach{Prefixes: []string{f.eng.Path}, Up: []uuid.UUID{RootID, f.staff.ID}}
		if p := find(FindQuery{Kind: KindUser, Reach: eng, Inactive: true, Limit: 50}); itemNames(p.Items) != "alice,bob" || p.Total != 2 {
			t.Errorf("eng users: %+v", p)
		}
		if p := find(FindQuery{Kind: KindFolder, Reach: eng, Limit: 50}); itemNames(p.Items) != "/,eng,staff" || p.Total != 3 {
			t.Errorf("eng folders: %s", itemNames(p.Items))
		}
		if p := find(FindQuery{Kind: KindUser, Reach: Reach{IDs: []uuid.UUID{f.nat.ID}}, Limit: 50}); itemNames(p.Items) != "nat" {
			t.Errorf("by id: %s", itemNames(p.Items))
		}
		// A cursor outside the reach, filtered out, or unknown, is unknown.
		for _, q := range []FindQuery{
			{Kind: KindUser, Reach: eng, After: &f.nat.ID, Limit: 50},
			{Kind: KindUser, Reach: eng, After: &f.bob.ID, Limit: 50},
			{Kind: KindGroup, Everywhere: true, After: &f.alice.ID, Limit: 50},
			{Kind: KindClient, Everywhere: true, After: &AdminClientID, Limit: 50},
		} {
			if _, err := s.Find(ctx, q); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("cursor %v: %v", q.After, err)
			}
		}

		// Under: in the folder or below; folders strictly below.
		if got := itemNames(find(all(FindQuery{Kind: KindUser, Under: f.staff.Path, Inactive: true, Limit: 50})).Items); got != "alice,bob" {
			t.Errorf("under staff: %s", got)
		}
		if got := itemNames(find(all(FindQuery{Kind: KindFolder, Under: f.staff.Path, Limit: 50})).Items); got != "eng" {
			t.Errorf("folders under staff: %s", got)
		}

		// Search: every kind merged by rank, at most Limit.
		found := must[[]Item](t)(s.Search(ctx, FindQuery{Q: "ali", Everywhere: true, Limit: 50}))
		if got := itemNames(found); !strings.HasPrefix(got, "ali,alice,zed,") || !slices.ContainsFunc(found, func(it Item) bool { return it.ID == f.app.ID }) {
			t.Errorf("search ali: %s", got)
		}
		if found := must[[]Item](t)(s.Search(ctx, FindQuery{Q: "ali", Everywhere: true, Limit: 2})); itemNames(found) != "ali,alice" {
			t.Errorf("search cut: %s", itemNames(found))
		}
		if found := must[[]Item](t)(s.Search(ctx, FindQuery{Q: "ali", Limit: 50})); len(found) != 0 {
			t.Errorf("search, empty reach: %s", itemNames(found))
		}
	})
}

func TestRelationPages(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		f := newSearchFixture(t, s)
		g := must[Group](t)(s.CreateGroup(ctx, carol, f.eng.ID, "eng-admins", "Engineering administrators"))
		later := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
		past := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		for _, m := range []struct {
			g, u uuid.UUID
			exp  *time.Time
		}{{g.ID, f.alice.ID, &later}, {g.ID, f.bob.ID, nil}, {g.ID, f.admin.ID, nil}, {g.ID, f.zed.ID, &past},
			{f.editors.ID, f.alice.ID, nil}, {f.ali.ID, f.alice.ID, nil}} {
			if err := s.AddMember(ctx, carol, m.g, m.u, m.exp, "n"); err != nil {
				t.Fatal(err)
			}
		}
		members := func(q MemberQuery) MemberList {
			t.Helper()
			return must[MemberList](t)(s.MemberPage(ctx, g.ID, q))
		}
		ids := func(l MemberList) []uuid.UUID {
			var out []uuid.UUID
			for _, m := range l.Items {
				out = append(out, m.ID)
			}
			return out
		}
		// By username, the expired zed absent; paged.
		p := members(MemberQuery{Limit: 2})
		if !slices.Equal(ids(p), []uuid.UUID{f.admin.ID, f.alice.ID}) || p.Total != 3 || p.Next == nil || *p.Next != f.alice.ID {
			t.Errorf("page 1: %+v", p)
		}
		p = members(MemberQuery{Limit: 2, After: p.Next})
		if !slices.Equal(ids(p), []uuid.UUID{f.bob.ID}) || p.Next != nil {
			t.Errorf("page 2: %+v", p)
		}
		if p := members(MemberQuery{Expiring: true, Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.alice.ID}) || !p.Items[0].ExpiresAt.Equal(later) || p.Items[0].Note != "n" {
			t.Errorf("expiring: %+v", p)
		}
		// q: the name always, other keys only in the read reach.
		if p := members(MemberQuery{Q: "ALI", Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.alice.ID}) {
			t.Errorf("q name: %+v", p)
		}
		if p := members(MemberQuery{Q: "bob@ex", Limit: 50}); len(p.Items) != 0 || p.Total != 0 {
			t.Errorf("q email outside the reach: %+v", p)
		}
		inEng := Reach{Prefixes: []string{f.eng.Path}}
		if p := members(MemberQuery{Q: "bob@ex", ReadReach: inEng, Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.bob.ID}) {
			t.Errorf("q email in the reach: %+v", p)
		}
		if p := members(MemberQuery{Q: "example.org", ReadReach: inEng, Limit: 50}); len(p.Items) != 0 {
			t.Errorf("q email domain: %+v", p)
		}
		if p := members(MemberQuery{Q: "smith", ReadReach: Reach{IDs: []uuid.UUID{f.alice.ID}}, Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.alice.ID}) {
			t.Errorf("q display name by id reach: %+v", p)
		}
		for _, after := range []uuid.UUID{f.zed.ID, f.nat.ID} {
			if _, err := s.MemberPage(ctx, g.ID, MemberQuery{After: &after, Limit: 50}); !errors.Is(err, ErrUnknownCursor) {
				t.Errorf("cursor %s: %v", after, err)
			}
		}
		if _, err := s.MemberPage(ctx, f.alice.ID, MemberQuery{Limit: 50}); !errors.Is(err, ErrNotFound) {
			t.Errorf("members of a user: %v", err)
		}

		// alice's groups by name; the description only in reach.
		groups := func(q MemberQuery) MemberList {
			t.Helper()
			return must[MemberList](t)(s.MembershipPage(ctx, f.alice.ID, q))
		}
		if p := groups(MemberQuery{Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{f.ali.ID, g.ID, f.editors.ID}) || p.Total != 3 {
			t.Errorf("alice's groups: %+v", p)
		}
		if p := groups(MemberQuery{Q: "administrators", Limit: 50}); len(p.Items) != 0 {
			t.Errorf("description outside the reach: %+v", p)
		}
		if p := groups(MemberQuery{Q: "administrators", ReadReach: inEng, Limit: 50}); !slices.Equal(ids(p), []uuid.UUID{g.ID}) {
			t.Errorf("description in the reach: %+v", p)
		}
		if p := groups(MemberQuery{Expiring: true, Limit: 1}); !slices.Equal(ids(p), []uuid.UUID{g.ID}) || p.Next != nil {
			t.Errorf("alice's expiring: %+v", p)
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
		stored := func() (string, string, string) {
			u2 := must[User](t)(s.User(ctx, u.ID))
			g2 := must[Group](t)(s.Group(ctx, g.ID))
			c2 := must[Client](t)(s.Client(ctx, c.ID))
			return u2.DisplayNameKey, g2.DescriptionKey, c2.NameKey
		}
		if a, b, c := stored(); a != "ö two" || b != "ö two" || c != "ö two" {
			t.Errorf("updated: %q %q %q", a, b, c)
		}

		// The fill: rows as an old binary left them get their keys, once.
		for _, q := range []string{"UPDATE users SET display_name_key = ''", "UPDATE user_groups SET description_key = ''", "UPDATE clients SET name_key = ''"} {
			if err := gdb.Exec(q).Error; err != nil {
				t.Fatal(err)
			}
		}
		if n := must[int64](t)(s.FillSearchKeys(ctx)); n != 3 {
			t.Errorf("filled %d, want 3", n)
		}
		if a, b, c := stored(); a != "ö two" || b != "ö two" || c != "ö two" {
			t.Errorf("filled: %q %q %q", a, b, c)
		}
		if n := must[int64](t)(s.FillSearchKeys(ctx)); n != 0 {
			t.Errorf("second fill: %d", n)
		}
		// A row changed between the fill's read and its write keeps the writer's key.
		if err := gdb.Exec("UPDATE users SET display_name_key = '' WHERE id = ?", u.ID).Error; err != nil {
			t.Fatal(err)
		}
		other := "Changed"
		must[User](t)(s.UpdateUser(ctx, carol, u.ID, UserPatch{DisplayName: &other}))
		if n, err := fillKey(gdb, "users", "display_name", "display_name_key", u.ID, name); n != 0 || err != nil {
			t.Errorf("stale fill: %d %v", n, err)
		}
		if a, _, _ := stored(); a != "changed" {
			t.Errorf("after a stale fill: %q", a)
		}
	})
}
