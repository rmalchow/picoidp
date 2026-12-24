package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// TestClubPlan: the duckwalking dataset applies once, reruns create nothing, and its people sign in
// with the names of the plan (no ACME account comes with it).
func TestClubPlan(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		log := slog.New(slog.DiscardHandler)
		dir := directory.New(gdb, log)
		acc := access.New(gdb, dir)
		if _, err := dir.Bootstrap(ctx, "admin", "admin@example.org"); err != nil {
			t.Fatal(err)
		}
		created, _, err := applyPlan(ctx, gdb, dir, acc, "example.org", nil, clubPlan, io.Discard)
		if err != nil || created == 0 {
			t.Fatalf("first run: created %d, %v", created, err)
		}
		again, _, err := applyPlan(ctx, gdb, dir, acc, "example.org", nil, clubPlan, io.Discard)
		if err != nil || again != 0 {
			t.Errorf("second run: created %d, %v", again, err)
		}
		for _, name := range []string{"lena", "jonas", "finn", "dennis", "rike"} {
			if _, err := dir.UserByLogin(ctx, name); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		if _, err := dir.UserByLogin(ctx, "e2e-admin"); err == nil {
			t.Error("the club plan seeded the ACME test account")
		}
		if _, err := planNamed("nope"); err == nil {
			t.Error("an unknown SEED_PLAN was accepted")
		}
	})
}
