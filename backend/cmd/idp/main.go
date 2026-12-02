// Command idp is the identity provider: one binary, configured by IDP_* environment variables.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/config"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/server"
	"gitlab.rand0m.me/share/idp/backend/migrations"
)

// version is set at build time: -ldflags "-X main.version=…".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Environ(), os.Stderr))
}

// run is the whole lifecycle: config → logger → database → migrations → bootstrap → listener, until ctx
// is done (the signal). It returns the exit status: 0 after a clean shutdown, 1 otherwise.
func run(ctx context.Context, environ []string, out io.Writer) int {
	cfg, unknown, err := config.Load(environ)
	if err != nil {
		fmt.Fprintf(out, "idp: %v\n", err)
		return 2
	}
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	var h slog.Handler = slog.NewJSONHandler(out, opts)
	if cfg.LogFormat == "text" {
		h = slog.NewTextHandler(out, opts)
	}
	log := slog.New(h)
	log.Info("starting", "version", version, "public_url", cfg.PublicURL)
	for _, name := range unknown {
		// The name only: the value might be a secret pasted into the wrong variable.
		log.Warn("unknown setting, ignored", "name", name)
	}

	gdb, err := db.Open(cfg.Database, log)
	if err != nil {
		log.Error("cannot open the database", "error", err)
		return 1
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		log.Error("cannot open the database", "error", err)
		return 1
	}
	defer sqlDB.Close()
	fsys, err := migrations.FS(cfg.Database.Dialect)
	if err == nil {
		err = db.Migrate(ctx, gdb, fsys)
	}
	if err != nil {
		log.Error("cannot migrate the database", "error", err)
		return 1
	}
	log.Info("database schema up to date")

	dir := directory.New(gdb, log)
	if _, err := dir.Bootstrap(ctx, cfg.BootstrapUsername, cfg.BootstrapEmail); err != nil {
		log.Error("cannot start", "error", err)
		return 1
	}
	// The purge stops with its context; waiting for it keeps the pool open until it has
	// (defers run last-in, first-out, so this runs before sqlDB.Close).
	purgeCtx, stopPurge := context.WithCancel(ctx)
	purged := make(chan struct{})
	go func() { defer close(purged); dir.RunPurge(purgeCtx, 24*time.Hour) }()
	defer func() { stopPurge(); <-purged }()

	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		log.Error("cannot listen", "error", err)
		return 1
	}
	log.Info("listening", "addr", ln.Addr().String())
	if err := server.Run(ctx, server.New(sqlDB, log), ln, cfg.ShutdownGrace); err != nil {
		log.Error("stopped", "error", err)
		return 1
	}
	log.Info("stopped")
	return 0
}
