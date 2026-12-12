package directory

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// TestClientRequirePKCE: require_pkce (directory › Client PKCE setting): on unless set, off only for a
// confidential client, the change audited (oidc-conformance tasks 1.2).
func TestClientRequirePKCE(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		in := ClientInput{Slug: "crm", Name: "CRM", Confidential: true, GrantTypes: []string{GrantAuthorizationCode},
			RedirectURIs: []string{"https://crm.example.org/cb"}}
		crm := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if !must[Client](t)(s.ClientBySlug(ctx, "crm")).RequirePKCE {
			t.Error("new client does not require PKCE")
		}
		before := len(events(t, gdb, "client.update"))
		must[Client](t)(s.UpdateClient(ctx, carol, crm.ID, ClientPatch{RequirePKCE: bp(false)}))
		evs := events(t, gdb, "client.update")
		if len(evs) != before+1 || !strings.Contains(evs[len(evs)-1].Detail, `"require_pkce":[true,false]`) {
			t.Fatalf("audit: %d events, %v", len(evs)-before, evs)
		}
		if must[Client](t)(s.ClientBySlug(ctx, "crm")).RequirePKCE {
			t.Error("switched off: not stored")
		}

		// A public client: refused off, on creation and by update.
		var inv *InvalidError
		in.Slug, in.Name, in.Confidential, in.RequirePKCE = "spa", "SPA", false, bp(false)
		if _, _, err := s.CreateClient(ctx, carol, RootID, in); !errors.As(err, &inv) || inv.Field != "require_pkce" {
			t.Errorf("public client created without PKCE: %v", err)
		}
		in.RequirePKCE = nil
		spa := must3(t)(s.CreateClient(ctx, carol, RootID, in))
		if _, err := s.UpdateClient(ctx, carol, spa.ID, ClientPatch{RequirePKCE: bp(false)}); !errors.As(err, &inv) || inv.Field != "require_pkce" {
			t.Errorf("public client patched without PKCE: %v", err)
		}
		if !must[Client](t)(s.Client(ctx, spa.ID)).RequirePKCE {
			t.Error("public client changed")
		}
	})
}
