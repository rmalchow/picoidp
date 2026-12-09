package directory

import (
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

// TestStoredConsents: the union is kept, a store adding nothing changes nothing and records nothing,
// a withdrawal is found from the client in the audit listing, and a consent ends with its user and
// its client without an event of its own (directory › Stored consents; client-consent tasks 2.3).
func TestStoredConsents(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		bob := must[User](t)(s.CreateUser(ctx, carol, RootID, user("bob")))
		notes := must3(t)(s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "notes", Name: "Notes",
			GrantTypes: []string{GrantAuthorizationCode}, RedirectURIs: []string{"https://notes.example.org/cb"}}))
		as := Actor{ID: alice.ID, Name: alice.Username}
		store := func(scopes ...string) bool {
			t.Helper()
			var grew bool
			if err := gdb.Transaction(func(tx *gorm.DB) (err error) {
				_, grew, err = s.StoreConsent(tx, as, alice.ID, notes.ID, scopes)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return grew
		}
		get := func() *Consent {
			t.Helper()
			return must[*Consent](t)(ConsentOf(gdb, alice.ID, notes.ID))
		}
		if get() != nil {
			t.Fatal("consent before any store")
		}
		t0 := s.now()
		if !store("openid", "email") {
			t.Error("first store did not grow")
		}
		c := get()
		if strings.Join(c.Scope, " ") != "email openid" || !c.GrantedAt.Equal(t0) {
			t.Errorf("after the first store: %+v", c)
		}
		s.now = func() time.Time { return t0.Add(time.Hour) }
		if store("email", "openid") {
			t.Error("unchanged store grew")
		}
		if c := get(); !c.GrantedAt.Equal(t0) {
			t.Errorf("unchanged store moved granted_at to %v", c.GrantedAt)
		}
		if !store("openid", "profile") {
			t.Error("store adding profile did not grow")
		}
		if c := get(); strings.Join(c.Scope, " ") != "email openid profile" || !c.GrantedAt.Equal(t0.Add(time.Hour)) {
			t.Errorf("union: %+v", c)
		}
		evs := events(t, gdb, "consent.grant")
		if len(evs) != 2 || !strings.Contains(evs[1].Detail, `"added":"profile"`) || !strings.Contains(evs[1].Detail, `"scope":"email openid profile"`) ||
			evs[1].ActorID == nil || *evs[1].ActorID != alice.ID || *evs[1].TargetID != alice.ID || *evs[1].RelatedID != notes.ID {
			t.Errorf("grant events: %+v", evs)
		}

		// Withdrawn: gone, recorded, found from the client.
		if err := gdb.Transaction(func(tx *gorm.DB) error { return s.WithdrawConsent(tx, as, alice.ID, notes.ID) }); err != nil {
			t.Fatal(err)
		}
		if get() != nil {
			t.Error("consent after the withdrawal")
		}
		wantErr(t, gdb.Transaction(func(tx *gorm.DB) error { return s.WithdrawConsent(tx, as, alice.ID, notes.ID) }), ErrNotFound)
		found := must[[]AuditEvent](t)(s.Audit(ctx, AuditQuery{Object: &notes.ID, Limit: 50}))
		var revoke *AuditEvent
		for i := range found {
			if found[i].Action == "consent.revoke" {
				revoke = &found[i]
			}
		}
		if revoke == nil || *revoke.TargetID != alice.ID || !strings.Contains(revoke.Detail, `"scope":"email openid profile"`) {
			t.Errorf("revoke from the client's audit: %+v", revoke)
		}

		// Cascades, without an event of their own.
		store("openid")
		bs := Actor{ID: bob.ID, Name: bob.Username}
		if err := gdb.Transaction(func(tx *gorm.DB) error {
			_, _, err := s.StoreConsent(tx, bs, bob.ID, notes.ID, []string{"openid"})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		before := len(events(t, gdb, "consent.revoke"))
		must[struct{}](t)(struct{}{}, s.DeleteUser(ctx, carol, bob.ID))
		if c := must[*Consent](t)(ConsentOf(gdb, bob.ID, notes.ID)); c != nil {
			t.Error("consent outlived its user")
		}
		must[struct{}](t)(struct{}{}, s.DeleteClient(ctx, carol, notes.ID))
		if get() != nil {
			t.Error("consent outlived its client")
		}
		if n := len(events(t, gdb, "consent.revoke")); n != before {
			t.Errorf("cascades recorded %d revoke events", n-before)
		}
	})
}

// TestConcurrentConsentStores: two first stores at the same time keep the union of both
// (design.md Decision 15).
func TestConcurrentConsentStores(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		notes := must3(t)(s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "notes", Name: "Notes",
			GrantTypes: []string{GrantAuthorizationCode}, RedirectURIs: []string{"https://notes.example.org/cb"}}))
		as := Actor{ID: alice.ID, Name: alice.Username}
		for round := range 5 {
			var wg sync.WaitGroup
			errs := make([]error, 2)
			start := make(chan struct{})
			for i, sc := range []string{"email", "profile"} {
				wg.Go(func() {
					<-start
					errs[i] = gdb.Transaction(func(tx *gorm.DB) error {
						_, _, err := s.StoreConsent(tx, as, alice.ID, notes.ID, []string{"openid", sc})
						return err
					})
				})
			}
			close(start)
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
			}
			c := must[*Consent](t)(ConsentOf(gdb, alice.ID, notes.ID))
			if c == nil || strings.Join(c.Scope, " ") != "email openid profile" {
				t.Fatalf("round %d: %+v", round, c)
			}
			if err := gdb.Transaction(func(tx *gorm.DB) error { return s.WithdrawConsent(tx, as, alice.ID, notes.ID) }); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// TestClientImplicitConsent: the client switch (directory › Client consent setting): off unless set,
// recorded in client.create, its change in client.update, an unchanged value recording nothing.
func TestClientImplicitConsent(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		in := ClientInput{Slug: "notes", Name: "Notes", GrantTypes: []string{GrantAuthorizationCode},
			RedirectURIs: []string{"https://notes.example.org/cb"}}
		notes := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if must[Client](t)(s.Client(ctx, notes.ID)).ImplicitConsent {
			t.Error("new client is implicit")
		}
		in.Slug, in.Name, in.ImplicitConsent = "gitlab", "GitLab", bp(true)
		gitlab := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if !must[Client](t)(s.ClientBySlug(ctx, "gitlab")).ImplicitConsent {
			t.Error("created implicit: not stored")
		}
		var created []string
		for _, ev := range events(t, gdb, "client.create") {
			created = append(created, ev.Detail)
		}
		if len(created) != 2 || !strings.Contains(created[0], `"implicit_consent":false`) || !strings.Contains(created[1], `"implicit_consent":true`) {
			t.Errorf("client.create details: %v", created)
		}
		before := len(events(t, gdb, "client.update"))
		must[Client](t)(s.UpdateClient(ctx, carol, gitlab.ID, ClientPatch{ImplicitConsent: bp(false)}))
		evs := events(t, gdb, "client.update")
		if len(evs) != before+1 || !strings.Contains(evs[len(evs)-1].Detail, `"implicit_consent":[true,false]`) {
			t.Fatalf("audit: %v", evs[before:])
		}
		must[Client](t)(s.UpdateClient(ctx, carol, gitlab.ID, ClientPatch{ImplicitConsent: bp(false)}))
		if n := len(events(t, gdb, "client.update")); n != before+1 {
			t.Errorf("unchanged value recorded: %d events", n-before)
		}
		if must[Client](t)(s.Client(ctx, gitlab.ID)).ImplicitConsent {
			t.Error("patched off: not stored")
		}
	})
}
