// Package config reads the IDP_* environment variables, the binary's only configuration.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
)

// Config is the validated configuration.
type Config struct {
	PublicURL     string    // IDP_PUBLIC_URL: the issuer, scheme and host only; every absolute URL is built from it
	Database      db.Target // IDP_DATABASE_URL
	ListenAddr    string    // IDP_LISTEN_ADDR
	LogFormat     string    // IDP_LOG_FORMAT: "json" or "text"
	LogLevel      slog.Level
	ShutdownGrace time.Duration

	// IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL: the first administrator,
	// created when the directory has no users. Both or neither.
	BootstrapUsername string
	BootstrapEmail    string
}

// known lists every setting with its default ("" = none: required or optional, checked below).
var known = map[string]string{
	"IDP_PUBLIC_URL":     "",
	"IDP_DATABASE_URL":   "",
	"IDP_LISTEN_ADDR":    ":8080",
	"IDP_LOG_FORMAT":     "json",
	"IDP_LOG_LEVEL":      "info",
	"IDP_SHUTDOWN_GRACE": "10s",

	"IDP_BOOTSTRAP_ADMIN_USERNAME": "",
	"IDP_BOOTSTRAP_ADMIN_EMAIL":    "",
}

var levels = map[string]slog.Level{
	"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError,
}

// Error lists every invalid setting, one "NAME: problem" per entry.
type Error []string

func (e Error) Error() string {
	return "invalid configuration:\n  " + strings.Join(e, "\n  ")
}

// Load reads the configuration from environ (os.Environ() form). It also returns the names of
// IDP_* variables it does not know, for the caller to warn about once it can log. Messages
// never quote IDP_DATABASE_URL, which may carry a password.
func Load(environ []string) (*Config, []string, error) {
	env := map[string]string{}
	var unknown []string
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, "IDP_") {
			continue
		}
		if _, ok := known[k]; !ok {
			unknown = append(unknown, k)
			continue
		}
		env[k] = v
	}
	slices.Sort(unknown)
	get := func(k string) string {
		if v := env[k]; v != "" {
			return v
		}
		return known[k]
	}

	var errs Error
	bad := func(k, format string, args ...any) { errs = append(errs, k+": "+fmt.Sprintf(format, args...)) }
	c := &Config{ListenAddr: get("IDP_LISTEN_ADDR")}

	if v := get("IDP_PUBLIC_URL"); v == "" {
		bad("IDP_PUBLIC_URL", "required")
	} else {
		for _, p := range publicURLProblems(v) {
			bad("IDP_PUBLIC_URL", "%s", p)
		}
		c.PublicURL = v
	}

	if v := get("IDP_DATABASE_URL"); v == "" {
		bad("IDP_DATABASE_URL", "required")
	} else if t, err := db.Parse(v); err != nil {
		bad("IDP_DATABASE_URL", "%v", err)
	} else {
		c.Database = t
	}

	if _, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		bad("IDP_LISTEN_ADDR", "must be host:port or :port (got %q)", c.ListenAddr)
	}

	switch c.LogFormat = get("IDP_LOG_FORMAT"); c.LogFormat {
	case "json", "text":
	default:
		bad("IDP_LOG_FORMAT", "must be json or text (got %q)", c.LogFormat)
	}

	if lvl, ok := levels[get("IDP_LOG_LEVEL")]; ok {
		c.LogLevel = lvl
	} else {
		bad("IDP_LOG_LEVEL", "must be debug, info, warn or error (got %q)", get("IDP_LOG_LEVEL"))
	}

	if d, err := time.ParseDuration(get("IDP_SHUTDOWN_GRACE")); err != nil || d <= 0 {
		bad("IDP_SHUTDOWN_GRACE", "must be a positive duration such as 10s (got %q)", get("IDP_SHUTDOWN_GRACE"))
	} else {
		c.ShutdownGrace = d
	}

	c.BootstrapUsername, c.BootstrapEmail = get("IDP_BOOTSTRAP_ADMIN_USERNAME"), get("IDP_BOOTSTRAP_ADMIN_EMAIL")
	switch {
	case c.BootstrapUsername == "" && c.BootstrapEmail != "":
		bad("IDP_BOOTSTRAP_ADMIN_USERNAME", "required when IDP_BOOTSTRAP_ADMIN_EMAIL is set")
	case c.BootstrapUsername != "" && c.BootstrapEmail == "":
		bad("IDP_BOOTSTRAP_ADMIN_EMAIL", "required when IDP_BOOTSTRAP_ADMIN_USERNAME is set")
	case c.BootstrapUsername != "":
		// The validators' messages quote no value.
		if err := directory.ValidateUsername(c.BootstrapUsername); err != nil {
			bad("IDP_BOOTSTRAP_ADMIN_USERNAME", "%v", err)
		}
		if err := directory.ValidateEmail(c.BootstrapEmail); err != nil {
			bad("IDP_BOOTSTRAP_ADMIN_EMAIL", "%v", err)
		}
	}

	if errs != nil {
		return nil, unknown, errs
	}
	return c, unknown, nil
}

// publicURLProblems checks the issuer: absolute, scheme and host (optional port) only, https
// unless the host is localhost or a loopback address.
func publicURLProblems(v string) []string {
	u, err := url.Parse(v)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return []string{fmt.Sprintf("must be an absolute URL such as https://idp.example.com (got %q)", v)}
	}
	var p []string
	switch u.Scheme {
	case "https":
	case "http":
		h := u.Hostname()
		if ip := net.ParseIP(h); h != "localhost" && (ip == nil || !ip.IsLoopback()) {
			p = append(p, fmt.Sprintf("plain http is only allowed for localhost (got %q)", v))
		}
	default:
		p = append(p, fmt.Sprintf("scheme must be https (got %q)", v))
	}
	if u.User != nil {
		p = append(p, "must not contain user information")
	}
	switch {
	case u.Path == "/":
		p = append(p, `must not end with "/"`)
	case u.Path != "" || u.RawPath != "":
		p = append(p, "must not have a path; serve idp on its own host instead")
	}
	if u.RawQuery != "" || u.ForceQuery {
		p = append(p, "must not have a query")
	}
	if u.Fragment != "" || strings.HasSuffix(v, "#") {
		p = append(p, "must not have a fragment")
	}
	return p
}
