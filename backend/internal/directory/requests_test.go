package directory

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func requestCount(t *testing.T, gdb *gorm.DB, groupID, userID uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := gdb.Model(&MembershipRequest{}).Where("group_id = ? AND user_id = ?", groupID, userID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMembershipRequests(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		as := Actor{ID: alice.ID, Name: alice.Username}
		oncall := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "oncall", ""))
		editors := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		eng := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "engineering", ""))
		until := s.now().Add(30 * 24 * time.Hour)
		for _, g := range []Group{editors} {
			if err := s.AddMember(ctx, carol, g.ID, alice.ID, &until, "Temporary"); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.AddMember(ctx, carol, eng.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}

		// The rules of asking.
		_, err := s.RequestMembership(ctx, as, editors.ID, alice.ID, RequestJoin, "")
		wantErr(t, err, ErrMember)
		_, err = s.RequestMembership(ctx, as, eng.ID, alice.ID, RequestExtend, "")
		wantErr(t, err, ErrNoExpiry)
		_, err = s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestExtend, "")
		wantErr(t, err, ErrNotMember)
		_, err = s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestJoin, strings.Repeat("x", 201))
		wantInvalid(t, err, "reason")
		_, err = s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestJoin, "a\nb")
		wantInvalid(t, err, "reason")
		_, err = s.RequestMembership(ctx, as, oncall.ID, alice.ID, "leave", "")
		wantInvalid(t, err, "kind")
		if n := len(events(t, gdb, "membership.request")); n != 0 {
			t.Errorf("refused requests recorded %d events", n)
		}

		join := must[MembershipRequest](t)(s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestJoin, "I cover nights now"))
		_, err = s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestJoin, "")
		wantErr(t, err, ErrRequested)
		evs := events(t, gdb, "membership.request")
		if len(evs) != 1 || *evs[0].ActorID != alice.ID || evs[0].Target() != oncall.ID || *evs[0].RelatedID != alice.ID ||
			!strings.Contains(evs[0].Detail, `"reason":"I cover nights now"`) || !strings.Contains(evs[0].Detail, `"kind":"join"`) {
			t.Errorf("request events: %+v", evs)
		}
		ext := must[MembershipRequest](t)(s.RequestMembership(ctx, as, editors.ID, alice.ID, RequestExtend, ""))

		mine := must[map[uuid.UUID]MembershipRequest](t)(s.RequestsOf(ctx, alice.ID))
		if len(mine) != 2 || mine[oncall.ID].ID != join.ID || mine[editors.ID].Kind != RequestExtend {
			t.Errorf("RequestsOf: %+v", mine)
		}
		own, expires, err := s.OwnGroups(ctx, alice.ID, "", nil, 1)
		if err != nil || own.Total != 2 || len(own.Items) != 1 || own.Items[0].ID != eng.ID || own.Next == nil || expires[eng.ID] != nil {
			t.Errorf("OwnGroups: %+v %v %v", own, expires, err)
		}
		own, expires, err = s.OwnGroups(ctx, alice.ID, "", own.Next, 1)
		if err != nil || len(own.Items) != 1 || own.Items[0].ID != editors.ID || own.Next != nil || expires[editors.ID] == nil {
			t.Errorf("OwnGroups page 2: %+v %v %v", own, expires, err)
		}

		// The approver's listing, newest first, the extension with its suggestion.
		page := must[Rows[RequestRow]](t)(s.RequestRows(ctx, RequestQuery{Groups: Unrestricted(), Users: Unrestricted(), Limit: 1}))
		if page.Total != 2 || len(page.Items) != 1 || page.Items[0].ID != ext.ID || page.Next == nil ||
			page.Items[0].Suggested == nil || !page.Items[0].Suggested.Equal(until.Add(30*24*time.Hour)) {
			t.Fatalf("page 1: %+v", page)
		}
		page = must[Rows[RequestRow]](t)(s.RequestRows(ctx, RequestQuery{Groups: Unrestricted(), Users: Unrestricted(), After: page.Next, Limit: 1}))
		if len(page.Items) != 1 || page.Items[0].ID != join.ID || page.Items[0].Suggested != nil || page.Next != nil {
			t.Errorf("page 2: %+v", page)
		}
		none := &Condition{SQL: "1 = 0"}
		if n := must[Rows[RequestRow]](t)(s.RequestRows(ctx, RequestQuery{Groups: Unrestricted(), Users: none})).Total; n != 0 {
			t.Errorf("unreadable users counted: %d", n)
		}

		// The extension approved without a note keeps "Temporary".
		later := until.Add(60 * 24 * time.Hour)
		r, g, err := s.ApproveRequest(ctx, carol, ext.ID, &later, nil)
		if err != nil || r.ID != ext.ID || g.ID != editors.ID {
			t.Fatal(r, g, err)
		}
		ms := must[Rows[Membership]](t)(s.MembershipRows(ctx, MappingQuery{Group: &editors.ID, Limit: 5})).Items
		if len(ms) != 1 || ms[0].Note != "Temporary" || !ms[0].ExpiresAt.Equal(later) {
			t.Errorf("extended: %+v", ms)
		}
		if n := len(events(t, gdb, "membership.request.approve")); n != 1 {
			t.Errorf("approve events: %d", n)
		}
		_, _, err = s.ApproveRequest(ctx, carol, ext.ID, &later, nil)
		wantErr(t, err, ErrNotFound)

		// Approved concurrently: one wins.
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Go(func() { _, _, errs[i] = s.ApproveRequest(ctx, carol, join.ID, nil, nil) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Errorf("concurrent approvals: %v", errs)
		}
		if n := len(events(t, gdb, "membership.request.approve")); n != 2 {
			t.Errorf("approve events after the race: %d", n)
		}
		if gs := must[[]Group](t)(GroupsOfTx(s.db, alice.ID, s.now())); len(gs) != 3 {
			t.Errorf("groups after the join: %+v", gs)
		}

		// Withdraw and decline.
		bob := must[User](t)(s.CreateUser(ctx, carol, RootID, user("bob")))
		bs := Actor{ID: bob.ID, Name: bob.Username}
		must[MembershipRequest](t)(s.RequestMembership(ctx, bs, oncall.ID, bob.ID, RequestJoin, ""))
		if err := s.WithdrawRequest(ctx, bs, oncall.ID, bob.ID); err != nil {
			t.Fatal(err)
		}
		wantErr(t, s.WithdrawRequest(ctx, bs, oncall.ID, bob.ID), ErrNotFound)
		if n := len(events(t, gdb, "membership.request.withdraw")); n != 1 {
			t.Errorf("withdraw events: %d", n)
		}
		d := must[MembershipRequest](t)(s.RequestMembership(ctx, bs, oncall.ID, bob.ID, RequestJoin, ""))
		if _, _, err := s.DeclineRequest(ctx, carol, d.ID); err != nil {
			t.Fatal(err)
		}
		if requestCount(t, gdb, oncall.ID, bob.ID) != 0 || len(events(t, gdb, "membership.request.decline")) != 1 {
			t.Error("decline left the request or recorded no event")
		}
	})
}

func TestMembershipRequestsEnd(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		as := Actor{ID: alice.ID, Name: alice.Username}
		oncall := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "oncall", ""))
		editors := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "wiki-editors", ""))
		finance := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "finance", ""))
		until := s.now().Add(24 * time.Hour)
		if err := s.AddMember(ctx, carol, editors.ID, alice.ID, &until, ""); err != nil {
			t.Fatal(err)
		}

		// Renewed by hand: the extension request is moot, and nothing records an approval.
		must[MembershipRequest](t)(s.RequestMembership(ctx, as, editors.ID, alice.ID, RequestExtend, ""))
		if err := s.AddMember(ctx, carol, editors.ID, alice.ID, &until, ""); err != nil {
			t.Fatal(err)
		}
		if requestCount(t, gdb, editors.ID, alice.ID) != 0 || len(events(t, gdb, "membership.request.approve")) != 0 {
			t.Error("renewal kept the request or recorded an approval")
		}

		// Removed: an extend request ends.
		must[MembershipRequest](t)(s.RequestMembership(ctx, as, editors.ID, alice.ID, RequestExtend, ""))
		if err := s.RemoveMember(ctx, carol, editors.ID, alice.ID); err != nil {
			t.Fatal(err)
		}
		if requestCount(t, gdb, editors.ID, alice.ID) != 0 {
			t.Error("removal kept the extend request")
		}

		// Purged: a join request of an expired member survives; an extend request ends.
		past := s.now().Add(-time.Hour)
		if err := s.AddMember(ctx, carol, oncall.ID, alice.ID, &past, ""); err != nil {
			t.Fatal(err)
		}
		must[MembershipRequest](t)(s.RequestMembership(ctx, as, oncall.ID, alice.ID, RequestJoin, ""))
		if err := s.AddMember(ctx, carol, finance.ID, alice.ID, &until, ""); err != nil {
			t.Fatal(err)
		}
		must[MembershipRequest](t)(s.RequestMembership(ctx, as, finance.ID, alice.ID, RequestExtend, ""))
		if err := gdb.Model(&Membership{}).Where("group_id = ?", finance.ID).Update("expires_at", past).Error; err != nil {
			t.Fatal(err)
		}
		if n := must[int](t)(s.PurgeExpired(ctx, s.now())); n != 2 {
			t.Fatalf("purged %d", n)
		}
		if requestCount(t, gdb, oncall.ID, alice.ID) != 1 || requestCount(t, gdb, finance.ID, alice.ID) != 0 {
			t.Error("purge: join request lost or extend request kept")
		}

		// The user deleted: the request goes with her.
		if err := s.DeleteUser(ctx, carol, alice.ID); err != nil {
			t.Fatal(err)
		}
		if requestCount(t, gdb, oncall.ID, alice.ID) != 0 {
			t.Error("request outlived its user")
		}
	})
}

func TestSuggestedExpiry(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse(time.DateOnly, s); return v }
	for _, c := range []struct{ exp, set, now, want string }{
		{"2027-01-01", "2026-12-01", "2026-12-20", "2027-02-01"},
		{"2027-04-25", "2027-01-25", "2027-04-01", "2027-07-24"},
		{"2027-01-01", "2027-01-05", "2026-12-20", "2027-01-02"}, // a term of zero or less: one day
		{"2027-01-01", "2026-12-01", "2027-01-10", "2027-02-10"}, // expired: from now
	} {
		if got := SuggestedExpiry(d(c.exp), d(c.set), d(c.now)); !got.Equal(d(c.want)) {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestNotMemberQuery(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		a := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "a-team", ""))
		b := must[Group](t)(s.CreateGroup(ctx, carol, RootID, "b-team", ""))
		if err := s.AddMember(ctx, carol, a.ID, alice.ID, nil, ""); err != nil {
			t.Fatal(err)
		}
		p := must[Page](t)(s.Find(ctx, ObjectQuery{Kinds: []string{KindGroup}, NotMember: &alice.ID, Allowed: Unrestricted(), Limit: 10}))
		if p.Total != 1 || p.Items[0].ID != b.ID {
			b, _ := json.Marshal(p)
			t.Errorf("not member: %s", b)
		}
		ok := must[bool](t)(s.Exists(ctx, ObjectQuery{Kinds: []string{KindGroup}, NotMember: &alice.ID, Allowed: Unrestricted()}))
		if !ok {
			t.Error("Exists: false")
		}
	})
}
