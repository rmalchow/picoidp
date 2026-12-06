package main

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestSeed(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		log := slog.New(slog.DiscardHandler)
		dir := directory.New(gdb, log)
		acc := access.New(gdb, dir)
		if _, _, err := apply(ctx, gdb, dir, acc, "example.org", nil, io.Discard); err == nil {
			t.Error("applied without the bootstrap")
		}
		if _, err := dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
			t.Fatal(err)
		}
		// A hand-made alice in another folder stays there.
		elsewhere, err := dir.CreateFolder(ctx, directory.System, directory.RootID, "elsewhere")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.CreateUser(ctx, directory.System, elsewhere.ID, directory.UserInput{Username: "alice", Email: "alice@elsewhere.org", Enabled: true}); err != nil {
			t.Fatal(err)
		}

		created, existing, err := apply(ctx, gdb, dir, acc, "example.org", nil, io.Discard)
		if err != nil || created == 0 || existing != 1 { // alice
			t.Fatalf("first run: created %d, existing %d, %v", created, existing, err)
		}
		var events int64
		gdb.Model(&directory.AuditEvent{}).Count(&events)
		again, existing2, err := apply(ctx, gdb, dir, acc, "example.org", nil, io.Discard)
		var after int64
		gdb.Model(&directory.AuditEvent{}).Count(&after)
		if err != nil || again != 0 || existing2 != created+existing || after != events {
			t.Errorf("second run: created %d, existing %d (want %d), %v; events %d → %d", again, existing2, created+existing, err, events, after)
		}

		alice, err := dir.UserByLogin(ctx, "alice")
		if err != nil || alice.FolderID != elsewhere.ID || alice.Email != "alice@elsewhere.org" {
			t.Errorf("alice moved or changed: %+v %v", alice, err)
		}
		groups, err := dir.GroupsOf(ctx, alice.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, g := range groups {
			names = append(names, g.Name)
		}
		if !slices.Equal(names, []string{"eng-admins", "engineering", "oncall", "wiki-editors"}) {
			t.Errorf("alice's groups: %v", names)
		}
		var users, withPassword int64
		gdb.Model(&directory.User{}).Count(&users)
		gdb.Model(&directory.User{}).Where("password_hash IS NOT NULL").Count(&withPassword)
		if users != 26 || withPassword != 0 {
			t.Errorf("%d users, %d with a password", users, withPassword)
		}
		var system int64
		gdb.Model(&directory.AuditEvent{}).Where("actor_id IS NOT NULL").Count(&system)
		if system != 0 {
			t.Errorf("%d events not by the system", system)
		}
		// bob holds write on engineering's folder through eng-admins; walter reads everything.
		bob, _ := dir.UserByLogin(ctx, "bob")
		walter, _ := dir.UserByLogin(ctx, "walter")
		if ok, err := acc.Can(ctx, bob.ID, access.Write, bob.ID); !ok || err != nil {
			t.Errorf("bob's write: %v %v", ok, err)
		}
		if ok, err := acc.Can(ctx, walter.ID, access.Read, alice.ID); !ok || err != nil {
			t.Errorf("walter's read: %v %v", ok, err)
		}
		wiki, err := dir.ClientBySlug(ctx, "wiki")
		if err != nil {
			t.Fatal(err)
		}
		if ps, err := dir.ClientPrincipals(ctx, wiki.ID); err != nil || len(ps) != 2 {
			t.Errorf("wiki's principals: %v %v", ps, err)
		}
		// The worked example's themes.
		crm, err := dir.ClientBySlug(ctx, "crm")
		if err != nil {
			t.Fatal(err)
		}
		if st, err := dir.Settings(ctx, crm.ID); err != nil || st.Theme.Heading != "Sign in to Sales CRM" || st.Theme.Accent != "#c2410c" || st.Theme.LogoDigest == "" {
			t.Errorf("crm's theme: %+v %v", st.Theme, err)
		}
		if st, err := dir.Settings(ctx, directory.DefaultSettingsID); err != nil || st.Theme.Wordmark != "ACME" || st.Theme.LogoType != "image/png" {
			t.Errorf("default theme: %+v %v", st.Theme, err)
		}
		if st, err := dir.Settings(ctx, wiki.ID); err != nil || st.Theme.BackgroundType != "image/jpeg" || st.Theme.Accent != "" {
			t.Errorf("wiki's theme: %+v %v", st.Theme, err)
		}
		// The worked example's sign-in policy: crm requires a passkey.
		if p, err := dir.PolicyFor(ctx, crm.ID); err != nil || !p.RequirePasskey || p.RequireMFA {
			t.Errorf("crm's policy: %+v %v", p, err)
		}
		if p, err := dir.PolicyFor(ctx, wiki.ID); err != nil || p.MFA() {
			t.Errorf("wiki's policy: %+v %v", p, err)
		}
		// The sign-up example: wiki opens sign-up into signups with approval; uma approves.
		su, err := dir.SignUpFor(ctx, "wiki")
		if err != nil || !su.Open || !su.Approval || su.Folder.Name != "signups" || su.Folder.ParentID == nil || *su.Folder.ParentID != directory.RootID {
			t.Errorf("wiki's sign-up: %+v %v", su, err)
		}
		if su, _ := dir.SignUpFor(ctx, ""); su.Open {
			t.Errorf("the default's sign-up is open: %+v", su)
		}
		uma, _ := dir.UserByLogin(ctx, "uma")
		if ok, err := acc.CanRecursively(ctx, uma.ID, access.Write, su.Folder.ID); !ok || err != nil {
			t.Errorf("uma's write on signups: %v %v", ok, err)
		}
		if def, _ := dir.Settings(ctx, directory.DefaultSettingsID); !slices.Equal(def.Policy.OverridableList(), directory.PolicyFields) {
			t.Errorf("overridable: %v", def.Policy.OverridableList())
		}

		// SEED_PASSWORD: refused before any write when it breaks the coming rule for anyone.
		pepper := base64.StdEncoding.EncodeToString(make([]byte, 32))
		if _, err := newPassword("long enough", nil, "short"); err == nil {
			t.Error("accepted a bad pepper")
		}
		gdb.Model(&directory.AuditEvent{}).Count(&events)
		for _, bad := range []string{"seven77", "ALICE@elsewhere.org", "bob@example.org", "admin@example.org", "e2e-admin"} {
			pw, err := newPassword(bad, nil, pepper)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := apply(ctx, gdb, dir, acc, "example.org", pw, io.Discard); err == nil || !strings.Contains(err.Error(), "SEED_PASSWORD") {
				t.Errorf("password %q: %v", bad, err)
			}
		}
		gdb.Model(&directory.AuditEvent{}).Count(&after)
		if after != events {
			t.Errorf("a refused password wrote %d events", after-events)
		}
		// A good one goes to all 26 (25 people, the bootstrap admin), with their emails verified; a rerun changes nothing.
		pw, err := newPassword("demo-password-1", nil, pepper)
		if err != nil {
			t.Fatal(err)
		}
		set, _, err := apply(ctx, gdb, dir, acc, "example.org", pw, io.Discard)
		if err != nil || set != 26 {
			t.Errorf("password run: created %d, %v", set, err)
		}
		gdb.Model(&directory.User{}).Where("password_hash IS NOT NULL AND email_verified = ?", true).Count(&withPassword)
		if withPassword != 26 {
			t.Errorf("%d users with a password and a verified email", withPassword)
		}
		var c credential
		gdb.Where("id = ?", alice.ID).Take(&c)
		if ok, _, err := pw.hasher.Verify(ctx, "demo-password-1", *c.PasswordHash); !ok || err != nil {
			t.Errorf("alice's password: %v %v", ok, err)
		}
		gdb.Model(&directory.AuditEvent{}).Count(&events)
		if again, _, err := apply(ctx, gdb, dir, acc, "example.org", pw, io.Discard); err != nil || again != 0 {
			t.Errorf("password rerun: created %d, %v", again, err)
		}
		gdb.Model(&directory.AuditEvent{}).Count(&after)
		if after != events {
			t.Errorf("password rerun wrote %d events", after-events)
		}

		// SEED_PASSWORD_<USERNAME>: alice gets her own, everyone else keeps SEED_PASSWORD.
		own := overrides([]string{"SEED_PASSWORD_ALICE=alice-own-pw-9", "SEED_PASSWORD_=x", "OTHER=y"})
		if len(own) != 1 || own["alice"] != "alice-own-pw-9" {
			t.Fatalf("overrides: %v", own)
		}
		if _, err := newPassword("", own, pepper); err == nil {
			t.Error("accepted overrides without SEED_PASSWORD")
		}
		for name, bad := range map[string]string{"alice": "Alice", "nobody": "long enough 1"} {
			pw, _ := newPassword("demo-password-1", map[string]string{name: bad}, pepper)
			if _, _, err := apply(ctx, gdb, dir, acc, "example.org", pw, io.Discard); err == nil ||
				!strings.Contains(err.Error(), "SEED_PASSWORD_"+strings.ToUpper(name)) {
				t.Errorf("override %s: %v", name, err)
			}
		}
		pw, _ = newPassword("demo-password-1", own, pepper)
		if set, _, err := apply(ctx, gdb, dir, acc, "example.org", pw, io.Discard); err != nil || set != 1 {
			t.Errorf("override run: created %d, %v", set, err)
		}
		c = credential{}
		gdb.Where("id = ?", alice.ID).Take(&c)
		if ok, _, _ := pw.hasher.Verify(ctx, "alice-own-pw-9", *c.PasswordHash); !ok {
			t.Error("alice's own password not set")
		}
		bob, _ = dir.UserByLogin(ctx, "bob")
		var bc credential
		gdb.Where("id = ?", bob.ID).Take(&bc)
		if ok, _, _ := pw.hasher.Verify(ctx, "demo-password-1", *bc.PasswordHash); !ok {
			t.Error("bob lost the shared password")
		}
	})
}
