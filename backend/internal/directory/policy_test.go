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

// change is a patch field set to v; change[T](nil) unsets it.
func change[T any](v *T) Change[T] { return Change[T]{Set: true, Value: v} }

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
		got := EffectivePolicy(def, own)
		if got.RequireMFA != r.wantMFA || got.RequirePasskey != r.wantPK || got.MFA() != r.wantMFA2 {
			t.Errorf("%s: %+v (MFA %v)", r.name, got, got.MFA())
		}
	}
	// idp-admin: never an own row, so the default's values whatever ovr says.
	def := Settings{Policy: Policy{RequireMFA: on, Overridable: "require_mfa"}}
	if got := EffectivePolicy(def, Settings{}); !got.RequireMFA || got.RequirePasskey {
		t.Errorf("idp-admin: %+v", got)
	}
	if l := Locked(Settings{Policy: Policy{Overridable: "require_passkey"}}); !slices.Equal(l, []string{"require_mfa", "passkey_key_uv", "passkey_key",
		"passkey_synced_uv", "passkey_synced", "allow_signup", "require_approval", "signup_folder_id"}) {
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

		// No rows at all: the built-ins.
		if p := pol(crm.ID); p != (SignInPolicy{Passkeys: builtinPasskeys}) {
			t.Errorf("no rows: %+v", p)
		}

		// The default lets clients override require_mfa and sets it on; crm sets it off.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{RequireMFA: change(bp(true)), Overridable: &[]string{"require_mfa", "require_mfa"}}))
		def, own := must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change(bp(false))}))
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
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change(bp(true))})
		var le *LockedError
		if !errors.As(err, &le) || le.Field != "require_mfa" {
			t.Errorf("locked change: %v", err)
		}
		if st := must[Settings](t)(s.Settings(ctx, crm.ID)); st.Policy.RequireMFA == nil || *st.Policy.RequireMFA {
			t.Errorf("locked change written: %+v", st.Policy)
		}
		// A locked no-op passes and records nothing.
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change(bp(false))}))
		if n := len(events(t, gdb, "policy.update")); n != before {
			t.Errorf("no-op recorded: %d", n-before)
		}
		// A locked null passes; crm's row, holding nothing else, is deleted.
		_, own = must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequireMFA: change[bool](nil)}))
		if own.Policy.RequireMFA != nil || settingsRows(t, gdb, crm.ID) != 0 {
			t.Errorf("null on a locked field: %+v, %d rows", own.Policy, settingsRows(t, gdb, crm.ID))
		}

		// Unknown overridable name; overridable on a client.
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_mfa", "colour"}})
		wantInvalid(t, err, "overridable")
		_, _, err = s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{Overridable: &[]string{}})
		wantInvalid(t, err, "overridable")
		_, _, err = s.UpdatePolicy(ctx, carol, AdminClientID, PolicyPatch{RequireMFA: change(bp(true))})
		wantErr(t, err, ErrNotFound)

		// Unset → true → null: a policy-only row is deleted, one with a theme kept.
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, PolicyPatch{Overridable: &[]string{"require_passkey", "require_mfa"}}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change(bp(true))}))
		if p := pol(crm.ID); !p.RequirePasskey || !p.MFA() {
			t.Errorf("passkey: %+v", p)
		}
		if settingsRows(t, gdb, crm.ID) != 1 {
			t.Error("no row for crm's policy")
		}
		must[Settings](t)(s.UpdateTheme(ctx, carol, crm.ID, ThemePatch{Heading: sp("CRM")}))
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change[bool](nil)}))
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
		if d["policy"] != "default" || evs[0].Target() != RootID || evs[0].Kind() != KindFolder {
			t.Errorf("default event: %s", evs[0].Detail)
		}
		want := `{"changes":{"overridable":[[],["require_mfa"]],"require_mfa":[null,true]},"policy":"default"}`
		if evs[0].Detail != want {
			t.Errorf("default detail %s, want %s", evs[0].Detail, want)
		}
		var last AuditEvent
		for _, e := range evs {
			if e.Target() == crm.ID && e.Detail == `{"changes":{"require_passkey":[null,true]},"client_id":"crm"}` {
				last = e
			}
		}
		if last.Kind() != KindClient || last.ActorName != "carol" {
			t.Errorf("client event missing: %+v", evs)
		}

		// DeleteClient removes a policy-only row.
		must2(t)(s.UpdatePolicy(ctx, carol, crm.ID, PolicyPatch{RequirePasskey: change(bp(true))}))
		if err := s.DeleteClient(ctx, carol, crm.ID); err != nil {
			t.Fatal(err)
		}
		if settingsRows(t, gdb, crm.ID) != 0 {
			t.Error("policy row left after DeleteClient")
		}
	})
}

// TestPasskeyUses is passkey-matrix design.md Decisions 1, 2 and 4: the built-ins, the override
// and the lock per passkey field, refusal of an unknown use, the audit, the UV rule, and the
// columns' round trip on every database.
func TestPasskeyUses(t *testing.T) {
	sign, second, none := UseSignIn, UseSecondFactor, UseNone
	// EffectivePolicy: built-ins, a default's value, an override, a lock.
	def := Settings{Policy: Policy{PasskeySynced: sp("none"), PasskeyKeyUV: sp("second-factor"), Overridable: "passkey_synced_uv"}}
	own := Settings{Policy: Policy{PasskeySyncedUV: sp("second-factor"), PasskeyKey: sp("sign-in")}}
	if got := EffectivePolicy(Settings{}, Settings{}).Passkeys; got != [4]PasskeyUse{sign, second, sign, second} {
		t.Errorf("built-ins %v", got)
	}
	if got := EffectivePolicy(def, own).Passkeys; got != [4]PasskeyUse{second, second, second, none} {
		t.Errorf("hr %v", got)
	}
	if got := EffectivePolicy(def, Settings{}).Passkeys; got != [4]PasskeyUse{second, second, sign, none} {
		t.Errorf("wiki %v", got)
	}
	// Decision 4: with verification never less than without.
	p := SignInPolicy{Passkeys: [4]PasskeyUse{second, sign, none, second}}
	if p.Use(KindKeyUV) != sign || p.Use(KindKey) != sign || p.Use(KindSyncedUV) != second || p.Use(KindSynced) != second {
		t.Errorf("Use: %v %v %v %v", p.Use(KindKeyUV), p.Use(KindKey), p.Use(KindSyncedUV), p.Use(KindSynced))
	}
	if k := KindOf(true, false); k != KindSynced || k.String() != "synced" || KindOf(false, true).String() != "key-uv" {
		t.Errorf("KindOf %v", k)
	}
	if got := FormatKinds(ParseKinds("synced-uv bogus key-uv synced-uv")...); got != "key-uv synced-uv" {
		t.Errorf("kinds %q", got)
	}

	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		hr, _, err := s.CreateClient(ctx, carol, RootID, ClientInput{Slug: "hr", Name: "HR", GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{"https://hr.example.org/cb"}})
		if err != nil {
			t.Fatal(err)
		}
		pol := func(id uuid.UUID) SignInPolicy { t.Helper(); return must[SignInPolicy](t)(s.PolicyFor(ctx, id)) }
		var pp PolicyPatch
		pp.Passkeys[KindSynced] = change(sp("none"))
		pp.Overridable = &[]string{"passkey_synced_uv"}
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, pp))
		var hp PolicyPatch
		hp.Passkeys[KindSyncedUV] = change(sp("second-factor"))
		_, own := must2(t)(s.UpdatePolicy(ctx, carol, hr.ID, hp))
		if v := own.Policy.PasskeySyncedUV; v == nil || *v != "second-factor" {
			t.Errorf("hr stored: %+v", own.Policy)
		}
		if got := pol(hr.ID).Passkeys; got != [4]PasskeyUse{sign, second, second, none} {
			t.Errorf("hr: %v", got)
		}
		if got := pol(DefaultSettingsID).Passkeys; got != [4]PasskeyUse{sign, second, sign, none} {
			t.Errorf("default: %v", got)
		}
		// The round trip of the stored values.
		if st := must[Settings](t)(s.Settings(ctx, DefaultSettingsID)); st.Policy.PasskeySynced == nil || *st.Policy.PasskeySynced != "none" ||
			st.Policy.PasskeyKey != nil {
			t.Errorf("default stored: %+v", st.Policy)
		}
		// Locked: a client may not set passkey_key.
		var lp PolicyPatch
		lp.Passkeys[KindKey] = change(sp("sign-in"))
		_, _, err = s.UpdatePolicy(ctx, carol, hr.ID, lp)
		var le *LockedError
		if !errors.As(err, &le) || le.Field != "passkey_key" {
			t.Errorf("locked: %v", err)
		}
		// An unknown use, on the default and on a client.
		var bad PolicyPatch
		bad.Passkeys[KindKey] = change(sp("always"))
		_, _, err = s.UpdatePolicy(ctx, carol, DefaultSettingsID, bad)
		wantInvalid(t, err, "passkey_key")
		// Audit: each change with old and new.
		evs := events(t, gdb, "policy.update")
		if d := evs[len(evs)-1].Detail; d != `{"changes":{"passkey_synced_uv":[null,"second-factor"]},"client_id":"hr"}` {
			t.Errorf("client detail %s", d)
		}
		if d := evs[0].Detail; d != `{"changes":{"overridable":[[],["passkey_synced_uv"]],"passkey_synced":[null,"none"]},"policy":"default"}` {
			t.Errorf("default detail %s", d)
		}
		// Unset again.
		hp.Passkeys[KindSyncedUV] = change[string](nil)
		must2(t)(s.UpdatePolicy(ctx, carol, hr.ID, hp))
		if settingsRows(t, gdb, hr.ID) != 0 {
			t.Error("empty row kept")
		}
	})
}

// TestMigratePasskeyLevel is passkey-matrix design.md Decision 10.
func TestMigratePasskeyLevel(t *testing.T) {
	sign, second, none := UseSignIn, UseSecondFactor, UseNone
	for level, want := range map[string][4]PasskeyUse{
		"none":          {second, none, second, none},
		"second-factor": {sign, second, sign, second},
		"sign-in":       {sign, sign, sign, sign},
	} {
		t.Run(level, func(t *testing.T) {
			each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
				if ok, err := s.MigratePasskeyLevel(ctx, level); err != nil || !ok {
					t.Fatal(ok, err)
				}
				if got := must[SignInPolicy](t)(s.PolicyFor(ctx, DefaultSettingsID)).Passkeys; got != want {
					t.Errorf("uses %v", got)
				}
				evs := events(t, gdb, "policy.update")
				if len(evs) != 1 || evs[0].ActorName != System.Name {
					t.Errorf("events %+v", evs)
				}
				// The second start writes nothing.
				if ok, err := s.MigratePasskeyLevel(ctx, level); err != nil || ok || len(events(t, gdb, "policy.update")) != 1 {
					t.Errorf("second run: %v %v", ok, err)
				}
			})
		})
	}
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		// Not over a stored use.
		var p PolicyPatch
		p.Passkeys[KindSynced] = change(sp("none"))
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, p))
		if ok, err := s.MigratePasskeyLevel(ctx, "sign-in"); err != nil || ok {
			t.Errorf("over a stored use: %v %v", ok, err)
		}
		if got := must[SignInPolicy](t)(s.PolicyFor(ctx, DefaultSettingsID)).Passkeys; got != [4]PasskeyUse{sign, second, sign, none} {
			t.Errorf("uses %v", got)
		}
	})
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		// Not over a configured use.
		if err := s.Configure(ctx, &Configured{Default: ConfiguredScope{Settings: Settings{Policy: Policy{PasskeyKey: sp("none")}},
			Source: map[string]string{"passkey_key": "IDP_SETTING_PASSKEY_KEY"}}}); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.MigratePasskeyLevel(ctx, "sign-in"); err != nil || ok || len(events(t, gdb, "policy.update")) != 0 {
			t.Errorf("over a configured use: %v %v", ok, err)
		}
		// The configured use is laid over and fixed (Decision 11).
		if got := must[SignInPolicy](t)(s.PolicyFor(ctx, DefaultSettingsID)).Passkeys; got[KindKey] != UseNone {
			t.Errorf("configured: %v", got)
		}
		var p PolicyPatch
		p.Passkeys[KindKey] = change(sp("sign-in"))
		_, _, err := s.UpdatePolicy(ctx, carol, DefaultSettingsID, p)
		var ce *ConfiguredError
		if !errors.As(err, &ce) || ce.Field != "passkey_key" {
			t.Errorf("configured write: %v", err)
		}
		p.Passkeys[KindKey] = change(sp("none"))
		must2(t)(s.UpdatePolicy(ctx, carol, DefaultSettingsID, p))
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
			_, _, err := s.UpdatePolicy(ctx, carol, c.ID, PolicyPatch{RequireMFA: change(bp(true))})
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
