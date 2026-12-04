package directory

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

func bp(v bool) *bool { return &v }

// bpp is a patch value: nil (unchanged) is written as a plain nil, unset as bpp(nil).
func bpp(v *bool) **bool { return &v }

// TestEffective drives the rows of design.md Decision 2.
func TestEffective(t *testing.T) {
	on, off := bp(true), bp(false)
	type row struct {
		name                      string
		defMFA, defPK             *bool
		ovr                       string
		ownMFA, ownPK             *bool
		wantMFA, wantPK, wantMFA2 bool // wantMFA2: SignInPolicy.MFA()
	}
	for _, r := range []row{
		{"1 nothing", nil, nil, "", nil, nil, false, false, false},
		{"2 overridable, client on", off, nil, "require_mfa", on, nil, true, false, true},
		{"3 overridable, client off", on, nil, "require_mfa", off, nil, false, false, false},
		{"4 locked, client off kept", on, nil, "", off, nil, true, false, true},
		{"5 lock lifted", on, nil, "require_mfa", off, nil, false, false, false},
		{"6 passkey own", nil, nil, "require_mfa require_passkey", nil, on, false, true, true},
		{"7 passkey locked", nil, on, "", nil, off, false, true, true},
		{"8 mfa locked, passkey open", on, nil, "require_passkey", nil, nil, true, false, true},
		{"9 overridable, nothing set", nil, nil, "require_mfa", nil, nil, false, false, false},
	} {
		def := Settings{Policy: Policy{RequireMFA: r.defMFA, RequirePasskey: r.defPK, Overridable: r.ovr}}
		own := Settings{Policy: Policy{RequireMFA: r.ownMFA, RequirePasskey: r.ownPK}}
		got := Effective(def, own)
		if got.RequireMFA != r.wantMFA || got.RequirePasskey != r.wantPK || got.MFA() != r.wantMFA2 {
			t.Errorf("%s: %+v (MFA %v)", r.name, got, got.MFA())
		}
	}
	// idp-admin: never an own row, so the default's values whatever ovr says.
	def := Settings{Policy: Policy{RequireMFA: on, Overridable: "require_mfa"}}
	if got := Effective(def, Settings{}); !got.RequireMFA || got.RequirePasskey {
		t.Errorf("idp-admin: %+v", got)
	}
	if l := Locked(Settings{Policy: Policy{Overridable: "require_passkey"}}); !slices.Equal(l, []string{"require_mfa", "allow_signup", "require_approval", "signup_folder_id"}) {
		t.Errorf("Locked: %v", l)
	}
}

func TestPolicyMigration(t *testing.T) {
	dbtest.EachUpTo(t, 14, func(t *testing.T, gdb *gorm.DB) {
		now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
		if err := gdb.Exec(`INSERT INTO settings (id, wordmark, heading, message, accent, logo_type, logo_digest,
			background_type, background_digest, updated_at) VALUES (?, 'ACME', '', '', '', '', '', '', '', ?)`,
			DefaultSettingsID, now).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Migrate(context.Background(), gdb); err != nil {
			t.Fatal(err)
		}
		var st Settings
		if err := gdb.Select(settingsCols).Where("id = ?", DefaultSettingsID).Take(&st).Error; err != nil {
			t.Fatal(err)
		}
		if st.Theme.Wordmark != "ACME" || !st.Policy.IsZero() {
			t.Errorf("after 00015: %+v", st)
		}
	})
}

func TestPolicyStore(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		crm, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "crm", Name: "CRM", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://crm.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		pol := func(id uuid.UUID) SignInPolicy { t.Helper(); return must[SignInPolicy](t)(s.PolicyFor(ctx, id)) }
		slug := func(c string) SignInPolicy { t.Helper(); return must[SignInPolicy](t)(s.PolicyBySlug(ctx, c)) }

		// No rows at all.
		if p := pol(crm.ID); p != (SignInPolicy{}) {
			t.Errorf("no rows: %+v", p)
		}

		// The default lets clients override require_mfa and sets it on; crm sets it off.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: bpp(bp(true)), Overridable: &[]string{"require_mfa", "require_mfa"}}))
		def, own := must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: bpp(bp(false))}))
		if def.Policy.Overridable != "require_mfa" || *own.Policy.RequireMFA {
			t.Errorf("after writes: %+v %+v", def.Policy, own.Policy)
		}
		// An admin row inserted by hand is ignored.
		if err := gdb.Create(&Settings{ID: AdminClientID, Policy: Policy{RequireMFA: bp(false)}, UpdatedAt: s.ts()}).Error; err != nil {
			t.Fatal(err)
		}
		if p := pol(crm.ID); p.MFA() {
			t.Errorf("crm: %+v", p)
		}
		for _, p := range []SignInPolicy{pol(AdminClientID), pol(DefaultSettingsID), slug("idp-admin"), slug("nobody")} {
			if !p.RequireMFA {
				t.Errorf("default's expected: %+v", p)
			}
		}
		if p := slug("crm"); p.RequireMFA {
			t.Errorf("crm by slug: %+v", p)
		}
		if p := slug(""); p != (SignInPolicy{}) {
			t.Errorf("no client: %+v", p)
		}

		// Locked: the default withdraws the override; crm's off is kept and ignored.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{}}))
		if p := pol(crm.ID); !p.RequireMFA {
			t.Errorf("locked: %+v", p)
		}
		before := len(events(t, gdb, "policy.update"))
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: bpp(bp(true))})
		var le *LockedError
		if !errors.As(err, &le) || le.Field != "require_mfa" {
			t.Errorf("locked change: %v", err)
		}
		if st := must[Settings](t)(s.Settings(ctx, crm.ID)); st.Policy.RequireMFA == nil || *st.Policy.RequireMFA {
			t.Errorf("locked change written: %+v", st.Policy)
		}
		// A locked no-op passes and records nothing.
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: bpp(bp(false))}))
		if n := len(events(t, gdb, "policy.update")); n != before {
			t.Errorf("no-op recorded: %d", n-before)
		}
		// A locked null passes; crm's row, holding nothing else, is deleted.
		_, own = must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: bpp(nil)}))
		if own.Policy.RequireMFA != nil || settingsRows(t, gdb, crm.ID) != 0 {
			t.Errorf("null on a locked field: %+v, %d rows", own.Policy, settingsRows(t, gdb, crm.ID))
		}

		// Unknown overridable name; overridable on a client.
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_mfa", "colour"}})
		wantInvalid(t, err, "overridable")
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{Overridable: &[]string{}})
		wantInvalid(t, err, "overridable")
		_, _, err = s.UpdatePolicy(ctx, carol, AdminClientID, PolicyPatch{RequireMFA: bpp(bp(true))})
		wantErr(t, err, ErrNotFound)

		// Unset → true → null: a policy-only row is deleted, one with a theme kept.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_passkey", "require_mfa"}}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: bpp(bp(true))}))
		if p := pol(crm.ID); !p.RequirePasskey || !p.MFA() {
			t.Errorf("passkey: %+v", p)
		}
		if settingsRows(t, gdb, crm.ID) != 1 {
			t.Error("no row for crm's policy")
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("CRM")}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: bpp(nil)}))
		if st := must[Settings](t)(s.Settings(ctx, crm.ID)); st.Theme.Heading != "CRM" || !st.Policy.IsZero() {
			t.Errorf("theme row: %+v", st)
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("")}))
		if settingsRows(t, gdb, crm.ID) != 0 {
			t.Error("empty row kept")
		}

		// Audit details.
		evs := events(t, gdb, "policy.update")
		var d map[string]any
		_ = json.Unmarshal([]byte(evs[0].Detail), &d)
		if d["policy"] != "default" || evs[0].TargetID != RootID || evs[0].TargetKind != KindFolder {
			t.Errorf("default event: %s", evs[0].Detail)
		}
		want := `{"changes":{"overridable":[[],["require_mfa"]],"require_mfa":[null,true]},"policy":"default"}`
		if evs[0].Detail != want {
			t.Errorf("default detail %s, want %s", evs[0].Detail, want)
		}
		var last AuditEvent
		for _, e := range evs {
			if e.TargetID == crm.ID && e.Detail == `{"changes":{"require_passkey":[null,true]},"client_id":"crm"}` {
				last = e
			}
		}
		if last.TargetKind != KindClient || last.ActorName != "carol" {
			t.Errorf("client event missing: %+v", evs)
		}

		// DeleteClient removes a policy-only row.
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: bpp(bp(true))}))
		if err := s.DeleteClient(ctx, carol, crm.ID); err != nil {
			t.Fatal(err)
		}
		if settingsRows(t, gdb, crm.ID) != 0 {
			t.Error("policy row left after DeleteClient")
		}
	})
}

func TestPolicyConcurrent(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		c, _, err := s.CreateClient(ctx, carol, RootID, wiki())
		if err != nil {
			t.Fatal(err)
		}
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_mfa"}}))
		errs := make(chan error, 2)
		go func() {
			_, _, err := s.UpdatePolicy(ctx, carol, c.ID, PolicyPatch{RequireMFA: bpp(bp(true))})
			errs <- err
		}()
		go func() { errs <- s.DeleteClient(ctx, carol, c.ID) }()
		for range 2 {
			if err := <-errs; err != nil && !errors.Is(err, ErrNotFound) {
				t.Errorf("race: %v", err)
			}
		}
		if n := settingsRows(t, gdb, c.ID); n != 0 {
			t.Errorf("%d rows left by the race", n)
		}
	})
}
