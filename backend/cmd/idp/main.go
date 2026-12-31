// Command idp is the identity provider: one binary, configured by IDP_* environment variables.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/config"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/kek"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
	"gitlab.rand0m.me/share/idp/backend/internal/oidc"
	"gitlab.rand0m.me/share/idp/backend/internal/server"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
	"gitlab.rand0m.me/share/idp/backend/internal/web"
)

// version is set at build time: -ldflags "-X main.version=…".
var version = "dev"

// buildDate is the UTC day of the build (YYYY-MM-DD): -ldflags "-X main.buildDate=…". The admin footer shows it.
var buildDate = ""

func main() {
	// `idp version` prints the build's version and exits: the image self-test runs it (CI, image job).
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Fprintln(os.Stdout, "picoidp", version)
		return
	}
	// `idp docs export <dir>` writes the embedded documentation to a folder and exits, before any setting is read.
	if len(os.Args) >= 2 && os.Args[1] == "docs" {
		os.Exit(runDocs(os.Args[2:], os.Stderr))
	}
	// The process runs in UTC (platform "Times in UTC"): every time.Now() is UTC, log timestamps
	// and bound query parameters included, whatever TZ says. Here, not in run(), which tests call.
	time.Local = time.UTC
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Environ(), os.Stderr))
}

// run is the whole lifecycle: config → logger → database → migrations → services → bootstrap →
// listener, until ctx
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
	log := slog.New(server.Handler{Handler: h})
	log.Info("starting", "version", version, "base_url", cfg.BaseURL, "admin_url", cfg.AdminURL,
		"audit_client_address", string(cfg.AuditClientAddress))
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
	if err := db.Migrate(ctx, gdb); err != nil {
		log.Error("cannot migrate the database", "error", err)
		return 1
	}
	log.Info("database schema up to date")

	dir := directory.New(gdb, log)
	// The access service installs the directory's ACL hooks; it must exist before the bootstrap.
	acl := access.New(gdb, dir)
	mailer := mail.New(cfg.SMTP, cfg.MailFrom, cfg.BaseHost())
	// Mail jobs in flight finish before the pool closes (defers run last-in, first-out).
	defer mailer.Wait()
	log.Info("mail", "server", cfg.SMTP.String())
	keys := kek.New(cfg.KeyEncryptionKey)
	authn := auth.New(gdb, dir, auth.NewHasher(cfg.PasswordPepper, cfg.PasswordPepperPrevious), mailer, auth.Config{
		BaseURL: cfg.BaseURL, AdminURL: cfg.AdminURL, IdleTimeout: cfg.SessionIdleTimeout, MaxAge: cfg.SessionMaxAge,
		Keys: keys, BootstrapEmail: cfg.BootstrapEmail, DefaultLanguage: cfg.DefaultLanguage,
	}, log)
	// Sign-in statistics, gathered in memory and flushed every minute (sign-in-statistics
	// design.md Decision 5).
	counter := stats.New(gdb, log)
	authn.Stats = counter
	// Who approves a sign-up: the active holders of write on the new user (auth does not import
	// access).
	authn.Approvers = func(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
		return acl.Holders(ctx, access.Write, userID)
	}
	// Who decides a membership request: the active holders of members on the group who read the
	// requester (membership-requests design.md Decision 4).
	authn.RequestDeciders = acl.RequestDeciders
	provider := oidc.New(gdb, dir, authn, keys, cfg.BaseURL, cfg.AdminURL, log)
	provider.SetDeviceLifetimes(cfg.DeviceTokenIdle, cfg.DeviceTokenMax)
	// An idp that cannot sign is useless: a signing key that cannot be made or decrypted refuses
	// the start, as a failed migration does.
	if err := provider.Maintain(ctx); err != nil {
		log.Error("cannot prepare the signing keys", "error", err)
		return 1
	}
	groupID, err := dir.Bootstrap(ctx, cfg.BootstrapUsername, cfg.BootstrapEmail)
	if err != nil {
		log.Error("cannot start", "error", err)
		return 1
	}
	if cfg.BootstrapUsername != "" {
		// The bootstrap exemption belongs to this user only (review L8); a user just created
		// (groupID set) is welcomed.
		u, err := dir.UserByLogin(ctx, cfg.BootstrapUsername)
		if err == nil {
			authn.BootstrapUser = u.ID
		}
		if groupID != uuid.Nil {
			if err != nil {
				log.Error("welcome email not sent", "error", err)
			} else {
				authn.SendWelcome(u)
				log.Info("welcome email queued", "username", u.Username)
			}
		}
	}
	// The configured settings, before anything else reads the settings: the purges and the
	// listener start after it (settings-provisioning design.md Decision 1).
	if err := dir.Configure(ctx, cfg.Settings); err != nil {
		log.Error("cannot configure the settings", "error", err)
		return 1
	}
	// A configured sign-in setting nobody could meet refuses the start rather than locking
	// everybody out (sign-in-requirement design.md Decision 1).
	if err := dir.CheckMeetable(ctx); err != nil {
		log.Error("cannot start", "error", err)
		return 1
	}
	// Passkeys may not sign in on their own (the built-in, or configured so): no session or grant
	// made without a password survives the start (one-sign-in-setting design.md Decision 5).
	if err := dir.EndPasswordlessIfOff(ctx); err != nil {
		log.Error("cannot end password-less sign-ins", "error", err)
		return 1
	}
	// The purges stop with their context; waiting for them keeps the pool open until they have.
	purgeCtx, stopPurge := context.WithCancel(ctx)
	var purges sync.WaitGroup
	purges.Go(func() { dir.RunPurge(purgeCtx, 24*time.Hour) })
	purges.Go(func() { authn.RunPurge(purgeCtx, time.Hour) })
	purges.Go(func() { provider.RunMaintain(purgeCtx, time.Hour) })
	purges.Go(func() { counter.Run(purgeCtx, time.Minute) })
	// After server.Run has returned (the requests in flight have been answered and counted): the
	// purges and the minute's flush stop, then the last counts are stored, before the pool closes.
	// The last flush follows the periodic one, so that a periodic flush cancelled by the shutdown
	// has put its counts back before it; a fresh context, since ctx is done by then.
	defer func() {
		stopPurge()
		purges.Wait()
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = counter.Flush(flushCtx)
	}()

	// Both listeners are bound before either serves: a metrics address that cannot be bound
	// refuses the start like the main one (metrics design.md Decision 14).
	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		log.Error("cannot listen", "addr", cfg.ListenAddr, "error", err)
		return 1
	}
	var mln net.Listener
	if cfg.MetricsAddr != "" {
		if mln, err = net.Listen("tcp", cfg.MetricsAddr); err != nil {
			ln.Close()
			log.Error("cannot listen", "addr", cfg.MetricsAddr, "error", err)
			return 1
		}
	}
	log.Info("listening", "addr", ln.Addr().String())
	if mln != nil {
		log.Info("metrics listening", "addr", mln.Addr().String())
	}
	pages := web.Mount(web.Deps{
		Auth: authn, Dir: dir, Access: acl, OIDC: provider, TrustedProxies: cfg.TrustedProxies, Log: log,
		BaseURL: cfg.BaseURL, AdminURL: cfg.AdminURL, Keys: keys, Version: version, BuildDate: buildDate, DefaultLanguage: cfg.DefaultLanguage,
	})
	provider.ClientAddr = pages.ClientAddr // the device authorization endpoint's limit per address
	srv := server.New(sqlDB, log, cfg.AdminHost(),
		[]func(*http.ServeMux){provider.Mount, pages.Base}, []func(*http.ServeMux){pages.Admin},
		pages.ClientAddr, cfg.AuditClientAddress)
	// The servers stop together: at the signal, or when either stops by itself (then exit 1).
	serveCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2)
	serve := func(s *http.Server, l net.Listener) {
		go func() {
			err := server.Run(serveCtx, s, l, cfg.ShutdownGrace)
			cancel()
			errs <- err
		}()
	}
	serve(srv, ln)
	running := 1
	if mln != nil {
		serve(server.Metrics(metrics.Handler(metrics.Sources{Version: version, DB: sqlDB, SignIns: counter}), log), mln)
		running++
	}
	var failed error
	for range running {
		if err := <-errs; err != nil && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		log.Error("stopped", "error", failed)
		return 1
	}
	log.Info("stopped")
	return 0
}
