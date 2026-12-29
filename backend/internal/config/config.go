// Package config reads the IDP_* environment variables, the binary's only configuration.
package config

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"net"
	netmail "net/mail"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/i18n"
	"gitlab.rand0m.me/share/idp/backend/internal/mail"
)

// Config is the validated configuration.
// deviceTokenLimit is the largest value of IDP_DEVICE_TOKEN_IDLE and IDP_DEVICE_TOKEN_MAX: five years.
const deviceTokenLimit = 43800 * time.Hour

type Config struct {
	BaseURL     string    // IDP_BASE_URL: the issuer, scheme and host only; every absolute URL is built from it
	AdminURL    string    // IDP_ADMIN_URL: the separate admin host, scheme and host only; "" when unset
	Database    db.Target // IDP_DATABASE_URL
	ListenAddr  string    // IDP_LISTEN_ADDR
	MetricsAddr string    // IDP_METRICS_ADDR: the metrics listener; "" when unset (no listener)
	LogFormat   string    // IDP_LOG_FORMAT: "json" or "text"
	// DefaultLanguage is IDP_DEFAULT_LANGUAGE: the language of a page or mail nothing else decides,
	// one of the offered languages (i18n-sign-in design.md Decision 4).
	DefaultLanguage string
	LogLevel        slog.Level
	ShutdownGrace   time.Duration

	// IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL: the first administrator,
	// created when the directory has no users. Both or neither.
	BootstrapUsername string
	BootstrapEmail    string

	PasswordPepper         []byte          // IDP_PASSWORD_PEPPER, decoded; never logged
	PasswordPepperPrevious []byte          // IDP_PASSWORD_PEPPER_PREVIOUS, nil when unset
	KeyEncryptionKey       []byte          // IDP_KEY_ENCRYPTION_KEY, decoded, exactly 32 bytes; never logged
	SessionIdleTimeout     time.Duration   // IDP_SESSION_IDLE_TIMEOUT
	SessionMaxAge          time.Duration   // IDP_SESSION_MAX_AGE
	DeviceTokenIdle        time.Duration   // IDP_DEVICE_TOKEN_IDLE: a device sign-in with offline_access, unused
	DeviceTokenMax         time.Duration   // IDP_DEVICE_TOKEN_MAX: the same, from its first exchange at the latest
	TrustedProxies         []netip.Prefix  // IDP_TRUSTED_PROXIES
	AuditClientAddress     clientaddr.Mode // IDP_AUDIT_CLIENT_ADDRESS: how the client address is recorded in the log and audit trail
	SMTP                   mail.Server     // IDP_SMTP_URL
	MailFrom               *netmail.Address

	// Settings are the settings fixed by IDP_SETTINGS_FILE and the IDP_SETTING_* variables
	// (settings.go); nil when nothing is configured.
	Settings *directory.Configured
}

// BaseHost is the host name of BaseURL without port, an IPv6 address in brackets: the
// domain of the default sender and of Message-IDs.
func (c *Config) BaseHost() string {
	u, _ := url.Parse(c.BaseURL)
	if h := u.Hostname(); strings.Contains(h, ":") {
		return "[" + h + "]"
	}
	return u.Hostname()
}

// AdminHost is the host name of AdminURL without port, lower-cased, as the server compares it
// with a request's Host; "" in the one-host layout.
func (c *Config) AdminHost() string {
	if c.AdminURL == "" {
		return ""
	}
	u, _ := url.Parse(c.AdminURL)
	return strings.ToLower(u.Hostname())
}

// known lists every setting with its default ("" = none: required or optional, checked below).
var known = map[string]string{
	"IDP_BASE_URL":         "",
	"IDP_ADMIN_URL":        "",
	"IDP_DATABASE_URL":     "",
	"IDP_LISTEN_ADDR":      ":8080",
	"IDP_METRICS_ADDR":     "",
	"IDP_LOG_FORMAT":       "json",
	"IDP_DEFAULT_LANGUAGE": "en",
	"IDP_LOG_LEVEL":        "info",
	"IDP_SHUTDOWN_GRACE":   "10s",

	"IDP_BOOTSTRAP_ADMIN_USERNAME": "",
	"IDP_BOOTSTRAP_ADMIN_EMAIL":    "",

	"IDP_PASSWORD_PEPPER":          "",
	"IDP_PASSWORD_PEPPER_PREVIOUS": "",
	"IDP_KEY_ENCRYPTION_KEY":       "",
	"IDP_SESSION_IDLE_TIMEOUT":     "8h",
	"IDP_SESSION_MAX_AGE":          "168h",
	"IDP_DEVICE_TOKEN_IDLE":        "2160h",
	"IDP_DEVICE_TOKEN_MAX":         "8760h",
	"IDP_TRUSTED_PROXIES":          "",
	"IDP_AUDIT_CLIENT_ADDRESS":     "full",
	"IDP_SMTP_URL":                 "",
	"IDP_MAIL_FROM":                "",
	"IDP_SETTINGS_FILE":            "",
}

var levels = map[string]slog.Level{
	"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn, "error": slog.LevelError,
}

// Error lists every invalid setting, one "NAME: problem" per entry.
type Error []string

func (e Error) Error() string {
	return "invalid configuration:\n  " + strings.Join(e, "\n  ")
}

// Load reads the configuration from environ (os.Environ() form) and the settings file it names.
// It also returns the names of IDP_* variables it does not know, for the caller to warn about
// once it can log; an unknown IDP_SETTING_* variable with a value is an error instead. Messages
// never quote IDP_DATABASE_URL, which may carry a password, nor the settings file's content.
func Load(environ []string) (*Config, []string, error) {
	env, settingVars := map[string]string{}, map[string]string{}
	var unknown []string
	for _, kv := range environ {
		k, v, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(k, "IDP_") {
			continue
		}
		if strings.HasPrefix(k, settingVarPrefix) {
			settingVars[k] = v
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

	if v := get("IDP_BASE_URL"); v == "" {
		bad("IDP_BASE_URL", "required")
	} else {
		for _, p := range urlProblems(v) {
			bad("IDP_BASE_URL", "%s", p)
		}
		c.BaseURL = v
	}
	if v := get("IDP_ADMIN_URL"); v != "" {
		problems := urlProblems(v)
		for _, p := range problems {
			bad("IDP_ADMIN_URL", "%s", p)
		}
		c.AdminURL = v
		// Cookies are not isolated by port: the same host name would see the base host's cookie.
		if base, err := url.Parse(c.BaseURL); len(problems) == 0 && c.BaseURL != "" && err == nil &&
			strings.EqualFold(base.Hostname(), c.AdminHost()) {
			bad("IDP_ADMIN_URL", "must be on another host than IDP_BASE_URL")
		}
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
	if c.MetricsAddr = get("IDP_METRICS_ADDR"); c.MetricsAddr != "" {
		if _, _, err := net.SplitHostPort(c.MetricsAddr); err != nil {
			bad("IDP_METRICS_ADDR", "must be host:port or :port (got %q)", c.MetricsAddr)
		}
	}

	if c.DefaultLanguage = get("IDP_DEFAULT_LANGUAGE"); !i18n.IsOffered(c.DefaultLanguage) {
		bad("IDP_DEFAULT_LANGUAGE", "must be one of %s (got %q)", strings.Join(i18n.Offered, ", "), c.DefaultLanguage)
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

	if v := get("IDP_PASSWORD_PEPPER"); v == "" {
		bad("IDP_PASSWORD_PEPPER", "required (generate one with: openssl rand -base64 32)")
	} else if c.PasswordPepper = pepper(v); c.PasswordPepper == nil {
		bad("IDP_PASSWORD_PEPPER", "must be base64 of at least 32 bytes")
	}
	if v := get("IDP_PASSWORD_PEPPER_PREVIOUS"); v != "" {
		if c.PasswordPepperPrevious = pepper(v); c.PasswordPepperPrevious == nil {
			bad("IDP_PASSWORD_PEPPER_PREVIOUS", "must be base64 of at least 32 bytes")
		} else if string(c.PasswordPepperPrevious) == string(c.PasswordPepper) {
			bad("IDP_PASSWORD_PEPPER_PREVIOUS", "must differ from IDP_PASSWORD_PEPPER")
		}
	}

	if v := get("IDP_KEY_ENCRYPTION_KEY"); v == "" {
		bad("IDP_KEY_ENCRYPTION_KEY", "required (generate one with: openssl rand -base64 32)")
	} else if c.KeyEncryptionKey = decodeBase64(v); len(c.KeyEncryptionKey) != 32 {
		c.KeyEncryptionKey = nil
		bad("IDP_KEY_ENCRYPTION_KEY", "must be base64 of exactly 32 bytes")
	}

	if d, err := time.ParseDuration(get("IDP_SESSION_MAX_AGE")); err != nil || d <= 0 {
		bad("IDP_SESSION_MAX_AGE", "must be a positive duration such as 168h (got %q)", get("IDP_SESSION_MAX_AGE"))
	} else {
		c.SessionMaxAge = d
	}
	if d, err := time.ParseDuration(get("IDP_SESSION_IDLE_TIMEOUT")); err != nil || d <= 0 {
		bad("IDP_SESSION_IDLE_TIMEOUT", "must be a positive duration such as 8h (got %q)", get("IDP_SESSION_IDLE_TIMEOUT"))
	} else if c.SessionIdleTimeout = d; c.SessionMaxAge > 0 && d > c.SessionMaxAge {
		bad("IDP_SESSION_IDLE_TIMEOUT", "must not be longer than IDP_SESSION_MAX_AGE")
	}

	// The device sign-in limits (device-grants-outlive-sessions design.md Decision 4): each from one hour to five years,
	// and the idle limit not longer than the maximum.
	if d, err := time.ParseDuration(get("IDP_DEVICE_TOKEN_IDLE")); err != nil || d < time.Hour || d > deviceTokenLimit {
		bad("IDP_DEVICE_TOKEN_IDLE", "must be a duration from 1h to 43800h such as 2160h (got %q)", get("IDP_DEVICE_TOKEN_IDLE"))
	} else {
		c.DeviceTokenIdle = d
	}
	if d, err := time.ParseDuration(get("IDP_DEVICE_TOKEN_MAX")); err != nil || d < time.Hour || d > deviceTokenLimit {
		bad("IDP_DEVICE_TOKEN_MAX", "must be a duration from 1h to 43800h such as 8760h (got %q)", get("IDP_DEVICE_TOKEN_MAX"))
	} else {
		c.DeviceTokenMax = d
	}
	if c.DeviceTokenIdle > 0 && c.DeviceTokenMax > 0 && c.DeviceTokenIdle > c.DeviceTokenMax {
		bad("IDP_DEVICE_TOKEN_IDLE", "must not be longer than IDP_DEVICE_TOKEN_MAX")
	}

	for _, p := range strings.Split(get("IDP_TRUSTED_PROXIES"), ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		pf, err := netip.ParsePrefix(p)
		if err != nil {
			a, aerr := netip.ParseAddr(p)
			if aerr != nil {
				bad("IDP_TRUSTED_PROXIES", "%q is neither an address nor a CIDR prefix", p)
				continue
			}
			a = a.Unmap().WithZone("")
			pf = netip.PrefixFrom(a, a.BitLen())
		}
		if pf.Addr().Is4In6() {
			pf = netip.PrefixFrom(pf.Addr().Unmap(), max(pf.Bits()-96, 0))
		}
		c.TrustedProxies = append(c.TrustedProxies, pf.Masked())
	}

	if m, err := clientaddr.ParseMode(get("IDP_AUDIT_CLIENT_ADDRESS")); err != nil {
		bad("IDP_AUDIT_CLIENT_ADDRESS", "%v", err)
	} else {
		c.AuditClientAddress = m
	}

	if v := get("IDP_SMTP_URL"); v == "" {
		bad("IDP_SMTP_URL", "required")
	} else if s, err := mail.ParseURL(v); err != nil {
		bad("IDP_SMTP_URL", "%v", err)
	} else {
		c.SMTP = s
	}

	from := get("IDP_MAIL_FROM")
	if from == "" && c.BaseURL != "" {
		from = "noreply@" + c.BaseHost()
	}
	if from != "" {
		if a, err := netmail.ParseAddress(from); err != nil {
			bad("IDP_MAIL_FROM", "must be an email address such as idp <noreply@example.org> (got %q)", from)
		} else {
			c.MailFrom = a
		}
	}

	settings, serrs := loadSettings(get(settingsFileVar), settingVars)
	errs = append(errs, serrs...)
	c.Settings = settings

	if errs != nil {
		return nil, unknown, errs
	}
	return c, unknown, nil
}

// pepper decodes a pepper given in standard or URL-safe base64, padded or not; nil when it is
// not base64 or shorter than 32 bytes.
func pepper(v string) []byte {
	if b := decodeBase64(v); len(b) >= 32 {
		return b
	}
	return nil
}

// decodeBase64 decodes standard or URL-safe base64, padded or not; nil when v is none of them.
func decodeBase64(v string) []byte {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(v); err == nil {
			return b
		}
	}
	return nil
}

// urlProblems checks the base or admin URL: absolute, scheme and host (optional port) only, https
// unless the host is localhost or a loopback address.
func urlProblems(v string) []string {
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
