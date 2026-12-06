// Command seed fills a development database with a sample directory (admin-ux design.md
// Decision 16): folders, 25 people, groups with memberships, ACL entries and two clients. It is
// rerunnable: whatever exists is used where it is and left unchanged. Every write is audited as
// the system; nobody gets a password (for 7 days, sign in by the code mailed to mailpit; after that
// an administrator's Send sign-in first).
// Development only: `development/dev seed` runs it; the release image never contains it.
//
// The database must have been migrated and bootstrapped by the idp. IDP_DATABASE_URL names it;
// SEED_DOMAIN is the email domain (the dev stack's BASE_DOMAIN).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if err := run(log); err != nil {
		fmt.Fprintln(os.Stderr, "seed:", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	domain := os.Getenv("SEED_DOMAIN")
	if domain == "" {
		domain = "idp.acmealias.org"
	}
	target, err := db.Parse(os.Getenv("IDP_DATABASE_URL"))
	if err != nil {
		return err
	}
	gdb, err := db.Open(target, log)
	if err != nil {
		return err
	}
	dir := directory.New(gdb, log)
	acc := access.New(gdb, dir)
	created, existing, err := apply(context.Background(), gdb, dir, acc, domain, os.Stdout)
	if err != nil {
		return err
	}
	fmt.Printf("created %d, existing %d\n", created, existing)
	return nil
}
