package main

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func TestCustomersConfig(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if c, err := customersConfigOf(env(nil)); err != nil || c.customers != 100 || c.users != 20000 {
		t.Errorf("defaults: %+v %v", c, err)
	}
	for _, bad := range []map[string]string{{"SEED_USERS": "x"}, {"SEED_CUSTOMERS": "0"}, {"SEED_CUSTOMERS": "10", "SEED_USERS": "49"}} {
		if _, err := customersConfigOf(env(bad)); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}

func TestCustomers(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		dir := directory.New(gdb, slog.New(slog.DiscardHandler))
		acc := access.New(gdb, dir)
		pepper := base64.StdEncoding.EncodeToString(make([]byte, 32))
		pw, err := newPassword("demo-password-1", nil, pepper)
		if err != nil {
			t.Fatal(err)
		}
		cfg := customersConfig{customers: 4, users: 60}

		// A name the batch would take: the whole write is refused, nothing is left behind.
		clash, err := dir.CreateUser(ctx, directory.System, directory.RootID, directory.UserInput{Username: "admin.acme-0001", Email: "x@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		var conflict *directory.ConflictError
		if _, err := seedCustomers(ctx, gdb, dir, cfg, "example.org", pw, io.Discard); !errors.As(err, &conflict) {
			t.Fatalf("clash: %v", err)
		}
		if _, err := directory.SubFolder(gdb, directory.RootID, "Customers"); !errors.Is(err, directory.ErrNotFound) {
			t.Fatalf("Customers after a refused write: %v", err)
		}
		if err := dir.DeleteUser(ctx, directory.System, clash.ID); err != nil {
			t.Fatal(err)
		}

		var before int64
		gdb.Model(&directory.AuditEvent{}).Count(&before)
		n, err := seedCustomers(ctx, gdb, dir, cfg, "example.org", pw, io.Discard)
		if err != nil || n == 0 {
			t.Fatalf("seed: %d %v", n, err)
		}
		count := func(q string, args ...any) (n int64) {
			t.Helper()
			if err := gdb.Raw(q, args...).Scan(&n).Error; err != nil {
				t.Fatal(err)
			}
			return n
		}
		// 64 users: 60 people and 4 delegates; 1 + 4×4 folders; 12 groups (60/5 over the four).
		if u := count("SELECT COUNT(*) FROM directory_objects WHERE kind = 1"); u != 64 {
			t.Errorf("%d users", u)
		}
		if f := count("SELECT COUNT(*) FROM directory_objects WHERE kind = 0 AND path LIKE ?", "%/"); f != 1+1+16 {
			t.Errorf("%d folders (root included)", f)
		}
		if g := count("SELECT COUNT(*) FROM directory_objects WHERE kind = 2"); g < 4 || g > 12 {
			t.Errorf("%d groups", g)
		}
		if c := count("SELECT COUNT(*) FROM directory_objects WHERE kind = 3 AND id <> ?", directory.AdminClientID); c < 4 || c > 8 {
			t.Errorf("%d clients", c)
		}
		if a := count("SELECT COUNT(*) FROM client_principals"); a < 4 {
			t.Errorf("%d admissions", a)
		}
		// The access invariant: inherit only on folder targets.
		if bad := count("SELECT COUNT(*) FROM acl_entries e JOIN directory_objects t ON t.id = e.target_id WHERE e.inherit = ? AND t.kind <> 0", true); bad != 0 {
			t.Errorf("%d recursive entries on leaves", bad)
		}
		// Every user has the one hash, and a verified email.
		if v := count("SELECT COUNT(*) FROM users k JOIN directory_objects o ON o.id = k.id WHERE k.password_hash IS NOT NULL AND o.email_verified = ?", true); v != 64 {
			t.Errorf("%d users with a password and a verified email", v)
		}
		var after int64
		gdb.Model(&directory.AuditEvent{}).Count(&after)
		if after-before != 1 {
			t.Errorf("%d events, want one summary", after-before)
		}

		// The delegate administers its customer only.
		admin, err := dir.UserByLogin(ctx, "admin.acme-0001")
		if err != nil {
			t.Fatal(err)
		}
		if h, _ := auth.PasswordHash(gdb, admin.ID); h == nil {
			t.Fatal("delegate without a password")
		} else if ok, _, err := pw.hasher.Verify(ctx, "demo-password-1", *h); !ok || err != nil {
			t.Errorf("delegate's password: %v %v", ok, err)
		}
		top, _ := directory.SubFolder(gdb, directory.RootID, "Customers")
		own, _ := directory.SubFolder(gdb, top.ID, "acme-0001")
		other, _ := directory.SubFolder(gdb, top.ID, "globex-0002")
		for _, c := range []struct {
			p      access.Permission
			folder directory.Folder
			want   bool
		}{{access.Write, own, true}, {access.Members, own, true}, {access.Credentials, own, true}, {access.Delete, own, false}, {access.Read, other, false}} {
			if ok, err := acc.CanRecursively(ctx, admin.ID, c.p, c.folder.ID); err != nil || ok != c.want {
				t.Errorf("%s on %s: %v %v", c.p, c.folder.Name, ok, err)
			}
		}

		// Once only.
		if n, err := seedCustomers(ctx, gdb, dir, cfg, "example.org", pw, io.Discard); n != 0 || err != nil {
			t.Errorf("rerun: %d %v", n, err)
		}
	})
}
