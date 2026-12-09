package directory

import (
	"strings"
	"testing"

	"gorm.io/gorm"
)

// TestClientAskEveryTime: the client's account choice switch (directory › Client account choice):
// off unless set, set on creation and by update, the change audited, an unchanged value recording
// nothing (account-choice tasks 2.4).
func TestClientAskEveryTime(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		in := ClientInput{Slug: "crm", Name: "CRM", GrantTypes: []string{GrantAuthorizationCode},
			RedirectURIs: []string{"https://crm.example.org/cb"}}
		crm := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if must[Client](t)(s.Client(ctx, crm.ID)).AskEveryTime {
			t.Error("new client asks every time")
		}
		in.Slug, in.Name, in.AskEveryTime = "harbor", "Harbor", bp(true)
		harbor := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if !must[Client](t)(s.Client(ctx, harbor.ID)).AskEveryTime {
			t.Error("created with ask_every_time: not stored")
		}

		before := len(events(t, gdb, "client.update"))
		must[Client](t)(s.UpdateClient(ctx, carol, crm.ID, ClientPatch{AskEveryTime: bp(true)}))
		evs := events(t, gdb, "client.update")
		if len(evs) != before+1 || !strings.Contains(evs[len(evs)-1].Detail, `"ask_every_time":[false,true]`) {
			t.Fatalf("audit: %d events, %v", len(evs)-before, evs)
		}
		if !must[Client](t)(s.Client(ctx, crm.ID)).AskEveryTime {
			t.Error("patched: not stored")
		}
		must[Client](t)(s.UpdateClient(ctx, carol, crm.ID, ClientPatch{AskEveryTime: bp(true)}))
		if n := len(events(t, gdb, "client.update")); n != before+1 {
			t.Errorf("unchanged value recorded: %d events", n-before)
		}
		// Found by its client_id as well, the loader the authorization endpoint uses.
		if !must[Client](t)(s.ClientBySlug(ctx, "crm")).AskEveryTime {
			t.Error("by slug: not stored")
		}
		// The built-in admin client carries none.
		if adm, err := s.Client(ctx, AdminClientID); err == nil && adm.AskEveryTime {
			t.Error("admin client asks every time")
		}
	})
}
