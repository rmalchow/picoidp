// Package server holds the HTTP listeners: the mux, the request-id and access-log middlewares,
// the health endpoints, the metrics listener, and graceful shutdown.
package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
)

// New returns the server for the given database. Each mount of base adds its routes to the base
// host's mux. With adminHost (the admin URL's host name, lower-cased; "" for one host), the
// mounts of admin build a second mux, which answers every request whose Host names the admin
// host; every other Host gets the base mux. Health is served on both. client resolves a request's
// client address (nil: none); mode is the form in which it is put into the request context
// (clientaddr.With) for the access log and the audit trail.
func New(sqlDB *sql.DB, log *slog.Logger, adminHost string, base, admin []func(*http.ServeMux),
	client func(*http.Request) netip.Addr, mode clientaddr.Mode) *http.Server {
	build := func(mounts []func(*http.ServeMux)) *http.ServeMux {
		mux := http.NewServeMux()
		for _, m := range mounts {
			m(mux)
		}
		health(mux, sqlDB)
		return mux
	}
	var handler http.Handler = build(base)
	if adminHost != "" {
		handler = byHost(adminHost, build(admin), handler)
	}
	return &http.Server{
		Handler:           requestID(clientAddr(accessLog(handler, log), client, mode)),
		ReadHeaderTimeout: 10 * time.Second,
		// The whole request, body included: a body trickled byte by byte would otherwise hold a
		// connection forever (the body caps bound its size, not its time). The largest body, a
		// theme image of a few MiB, takes far less on any working connection.
		ReadTimeout: 60 * time.Second,
		IdleTimeout: 120 * time.Second,
		// No WriteTimeout: it would cut slow but legitimate responses; handlers that do work
		// use their request context.
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// Metrics returns the server of the metrics listener (IDP_METRICS_ADDR): GET /metrics answered by
// h, nothing else. No request id, client address or access log: scrapes are neither logged nor
// counted (metrics design.md Decision 14).
func Metrics(h http.Handler, log *slog.Logger) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", h)
	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		// The whole request, body included: a body trickled byte by byte would otherwise hold a
		// connection forever (the body caps bound its size, not its time). The largest body, a
		// theme image of a few MiB, takes far less on any working connection.
		ReadTimeout: 60 * time.Second,
		IdleTimeout: 120 * time.Second,
		ErrorLog:    slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

func health(mux *http.ServeMux, sqlDB *sql.DB) {
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		text(w, http.StatusOK, "ok")
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := sqlDB.PingContext(ctx); err != nil {
			text(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		text(w, http.StatusOK, "ok")
	})
}

// byHost sends a request whose Host (port stripped, lower-cased) is adminHost to admin, any
// other to base. Host only picks the routes; no URL is ever built from it.
func byHost(adminHost string, admin, base http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if HostName(r.Host) == adminHost {
			admin.ServeHTTP(w, r)
			return
		}
		base.ServeHTTP(w, r)
	})
}

// HostName is a Host header without its port, lower-cased; an IPv6 address loses its brackets.
func HostName(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

// Run serves on ln until ctx is done, then shuts down: requests in flight get grace to finish.
// When the grace period runs out the remaining connections are closed and Run returns an error.
func Run(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("shutdown grace period of %s exceeded, connections closed: %w", grace, err)
	}
	return nil
}

func text(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body + "\n"))
}

type ctxKey struct{}

// validID is what an incoming X-Request-Id must look like to be adopted (Traefik's ids pass);
// anything else could inject content into the log.
var validID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// requestID gives every request an id, adopted from X-Request-Id when valid, returned in
// X-Request-Id and available through RequestID.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !validID.MatchString(id) {
			id = rand.Text()
		}
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

// RequestID returns the id of the request ctx belongs to; log lines of a request carry it.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// clientAddr puts the recorded form of the request's client address into its context.
func clientAddr(next http.Handler, client func(*http.Request) netip.Addr, mode clientaddr.Mode) http.Handler {
	if client == nil || mode == clientaddr.None {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(clientaddr.With(r.Context(), mode.Format(client(r)))))
	})
}

// accessLog writes one line per request, with the client address in its recorded form when
// there is one; request_id is added by Handler, which wraps the process's log handler. The
// query string is never logged: OAuth codes and state, and reset tokens, travel in it.
// The same status and duration are counted in the metrics, under the routing pattern that
// matched: the mux writes r.Pattern into the very request it is given, and nothing between here
// and the mux (only byHost) copies the request, so r.Pattern is readable once next returns
// (metrics design.md Decision 4).
func accessLog(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			status := sw.status
			if !sw.wroteHeader && r.Context().Err() != nil {
				status = 499 // the connection closed before any answer; nothing is sent
			}
			d := time.Since(start)
			metrics.ObserveRequest(r.Pattern, status, d)
			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"duration", d,
			}
			if c := clientaddr.From(r.Context()); c != "" {
				attrs = append(attrs, "client", c)
			}
			log.InfoContext(r.Context(), "request", attrs...)
		}()
		next.ServeHTTP(sw, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.status, w.wroteHeader = status, true
	}
	w.ResponseWriter.WriteHeader(status)
}

// Write marks the header as written: the first Write without WriteHeader is net/http's implicit 200.
func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer (Flush, deadlines).
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
