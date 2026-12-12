package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
)

var valid = []string{
	"IDP_BASE_URL=https://www.idp.acmealias.org",
	"IDP_DATABASE_URL=sqlite:/var/lib/idp/idp.db",
	"IDP_PASSWORD_PEPPER=" + testPepper,
	"IDP_KEY_ENCRYPTION_KEY=" + testKEK,
	"IDP_SMTP_URL=smtp://mailpit:1025?tls=none",
}

const testPepper = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // 32 bytes

const testKEK = "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U" // 32 bytes, unpadded

func with(extra ...string) []string { return append(slices.Clone(valid), extra...) }

func TestDefaults(t *testing.T) {
	c, unknown, err := Load(append(with("PATH=/bin", "HOME=/root"), "IDP_LISTEN_ADRR=:9000"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || c.LogFormat != "json" || c.LogLevel != slog.LevelInfo || c.ShutdownGrace != 10*time.Second {
		t.Errorf("defaults: %+v", c)
	}
	if c.BaseURL != "https://www.idp.acmealias.org" || c.Database.Dialect != "sqlite" {
		t.Errorf("got %+v", c)
	}
	if c.SessionIdleTimeout != 8*time.Hour || c.SessionMaxAge != 168*time.Hour || c.TrustedProxies != nil ||
		c.MailFrom.Address != "noreply@www.idp.acmealias.org" || len(c.PasswordPepper) != 32 || c.PasswordPepperPrevious != nil ||
		len(c.KeyEncryptionKey) != 32 || c.AuditClientAddress != clientaddr.Full {
		t.Errorf("login defaults: %+v", c)
	}
	if !slices.Equal(unknown, []string{"IDP_LISTEN_ADRR"}) {
		t.Errorf("unknown = %v", unknown)
	}
}

func TestSettings(t *testing.T) {
	// IDP_PASSKEY_LEVEL is a former setting: an unknown variable, reported and otherwise ignored
	// (one-sign-in-setting).
	c, unknown, err := Load(with("IDP_LISTEN_ADDR=127.0.0.1:9000", "IDP_LOG_FORMAT=text", "IDP_LOG_LEVEL=debug", "IDP_SHUTDOWN_GRACE=3s", "IDP_PASSKEY_LEVEL=sign-in"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != "127.0.0.1:9000" || c.LogFormat != "text" || c.LogLevel != slog.LevelDebug || c.ShutdownGrace != 3*time.Second ||
		!slices.Equal(unknown, []string{"IDP_PASSKEY_LEVEL"}) {
		t.Errorf("got %+v, unknown %v", c, unknown)
	}
}

func TestBootstrap(t *testing.T) {
	c, _, err := Load(with("IDP_BOOTSTRAP_ADMIN_USERNAME=admin", "IDP_BOOTSTRAP_ADMIN_EMAIL=admin@example.org"))
	if err != nil {
		t.Fatal(err)
	}
	if c.BootstrapUsername != "admin" || c.BootstrapEmail != "admin@example.org" {
		t.Errorf("got %+v", c)
	}
}

func TestInvalid(t *testing.T) {
	tests := []struct {
		name string
		env  []string
		want []string // every one must appear
	}{
		{"nothing set", nil, []string{"IDP_BASE_URL: required", "IDP_DATABASE_URL: required"}},
		{"database missing", []string{"IDP_BASE_URL=https://idp.example.com"}, []string{"IDP_DATABASE_URL: required"}},
		{"oracle", with("IDP_DATABASE_URL=oracle://idp:s3cret@db/idp"), []string{"IDP_DATABASE_URL:"}},
		{"sqlserver", with("IDP_DATABASE_URL=sqlserver://db/idp"), []string{"IDP_DATABASE_URL:"}},
		{"sqlite pragma", with("IDP_DATABASE_URL=sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)"), []string{"IDP_DATABASE_URL:"}},
		{"sqlite memory", with("IDP_DATABASE_URL=sqlite::memory:"), []string{"IDP_DATABASE_URL:"}},
		{"http public host", with("IDP_BASE_URL=http://idp.example.com"), []string{"IDP_BASE_URL: plain http"}},
		{"path", with("IDP_BASE_URL=https://example.com/idp"), []string{"IDP_BASE_URL: must not have a path"}},
		{"trailing slash and http", with("IDP_BASE_URL=http://idp.example.com/"), []string{"IDP_BASE_URL: plain http", `IDP_BASE_URL: must not end with "/"`}},
		{"query", with("IDP_BASE_URL=https://example.com?x=1"), []string{"IDP_BASE_URL: must not have a query"}},
		{"empty query", with("IDP_BASE_URL=https://example.com?"), []string{"IDP_BASE_URL: must not have a query"}},
		{"fragment", with("IDP_BASE_URL=https://example.com#x"), []string{"IDP_BASE_URL: must not have a fragment"}},
		{"relative", with("IDP_BASE_URL=idp.example.com"), []string{"IDP_BASE_URL: must be an absolute URL"}},
		{"scheme", with("IDP_BASE_URL=ftp://idp.example.com"), []string{"IDP_BASE_URL: scheme must be https"}},
		{"userinfo", with("IDP_BASE_URL=https://a@idp.example.com"), []string{"IDP_BASE_URL: must not contain user information"}},
		{"listen", with("IDP_LISTEN_ADDR=8080"), []string{"IDP_LISTEN_ADDR:"}},
		{"metrics", with("IDP_METRICS_ADDR=9090"), []string{"IDP_METRICS_ADDR:"}},
		{"format", with("IDP_LOG_FORMAT=yaml"), []string{"IDP_LOG_FORMAT:"}},
		{"language", with("IDP_DEFAULT_LANGUAGE=pt"), []string{"IDP_DEFAULT_LANGUAGE: must be one of en, de"}},
		{"language tag", with("IDP_DEFAULT_LANGUAGE=de-AT"), []string{"IDP_DEFAULT_LANGUAGE:"}},
		{"level", with("IDP_LOG_LEVEL=info+2"), []string{"IDP_LOG_LEVEL:"}},
		{"grace", with("IDP_SHUTDOWN_GRACE=10"), []string{"IDP_SHUTDOWN_GRACE:"}},
		{"bootstrap username only", with("IDP_BOOTSTRAP_ADMIN_USERNAME=admin"), []string{"IDP_BOOTSTRAP_ADMIN_EMAIL: required"}},
		{"bootstrap username with @", with("IDP_BOOTSTRAP_ADMIN_USERNAME=admin@example.org", "IDP_BOOTSTRAP_ADMIN_EMAIL=admin@example.org"), []string{"IDP_BOOTSTRAP_ADMIN_USERNAME: username:"}},
		{"pepper missing", []string{"IDP_BASE_URL=https://idp.example.com"}, []string{"IDP_PASSWORD_PEPPER: required", "IDP_SMTP_URL: required"}},
		{"pepper short", with("IDP_PASSWORD_PEPPER=czNjcmV0czNjcmV0czNjcmV0"), []string{"IDP_PASSWORD_PEPPER: must be base64 of at least 32 bytes"}},
		{"kek missing", []string{"IDP_BASE_URL=https://idp.example.com"}, []string{"IDP_KEY_ENCRYPTION_KEY: required"}},
		{"kek short", with("IDP_KEY_ENCRYPTION_KEY=MDEyMzQ1Njc4OWFiY2RlZg=="), []string{"IDP_KEY_ENCRYPTION_KEY: must be base64 of exactly 32 bytes"}},
		{"smtp plain text with credentials", with("IDP_SMTP_URL=smtp://idp:s3cret@mail.example.org:587?tls=none"), []string{"IDP_SMTP_URL:"}},
		{"idle longer than max age", with("IDP_SESSION_IDLE_TIMEOUT=200h"), []string{"IDP_SESSION_IDLE_TIMEOUT:"}},
		{"trusted proxies", with("IDP_TRUSTED_PROXIES=10.0.0.0/8,junk"), []string{"IDP_TRUSTED_PROXIES:"}},
		{"audit client address", with("IDP_AUDIT_CLIENT_ADDRESS=hashed"), []string{"IDP_AUDIT_CLIENT_ADDRESS: must be full, truncated or none"}},
		{"negative grace", with("IDP_SHUTDOWN_GRACE=-1s"), []string{"IDP_SHUTDOWN_GRACE:"}},
		{"several at once", []string{"IDP_LOG_FORMAT=yaml", "IDP_SHUTDOWN_GRACE=x"}, []string{"IDP_BASE_URL: required", "IDP_DATABASE_URL: required", "IDP_LOG_FORMAT:", "IDP_SHUTDOWN_GRACE:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := Load(tt.env)
			if err == nil {
				t.Fatal("accepted")
			}
			msg := err.Error()
			for _, w := range tt.want {
				if !strings.Contains(msg, w) {
					t.Errorf("message lacks %q:\n%s", w, msg)
				}
			}
			if strings.Contains(msg, "s3cret") || strings.Contains(msg, "czNjcmV0") || strings.Contains(msg, "MDEyMzQ1Njc4OWFiY2RlZg") {
				t.Errorf("message echoes the database password:\n%s", msg)
			}
		})
	}
}

func TestBaseURLAccepted(t *testing.T) {
	for _, u := range []string{
		"https://www.idp.acmealias.org",
		"https://idp.example.com:8443",
		"http://localhost:8380",
		"http://127.0.0.1:8380",
		"http://[::1]:8380",
	} {
		if _, _, err := Load(with("IDP_BASE_URL=" + u)); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestMetricsAddr(t *testing.T) {
	for _, v := range []string{"", ":9090", "127.0.0.1:9090"} {
		c, _, err := Load(with("IDP_METRICS_ADDR=" + v))
		if err != nil || c.MetricsAddr != v {
			t.Errorf("%q: %v %q", v, err, c.MetricsAddr)
		}
	}
}

// TestDefaultLanguage: en unless set, any offered language when set.
func TestDefaultLanguage(t *testing.T) {
	for v, want := range map[string]string{"": "en", "en": "en", "de": "de"} {
		env := with()
		if v != "" {
			env = with("IDP_DEFAULT_LANGUAGE=" + v)
		}
		c, _, err := Load(env)
		if err != nil || c.DefaultLanguage != want {
			t.Errorf("%q: %v %q", v, err, c.DefaultLanguage)
		}
	}
}

func TestAuditClientAddress(t *testing.T) {
	c, _, err := Load(with("IDP_AUDIT_CLIENT_ADDRESS=truncated"))
	if err != nil {
		t.Fatal(err)
	}
	if c.AuditClientAddress != clientaddr.Truncated {
		t.Errorf("mode = %q", c.AuditClientAddress)
	}
}

func TestMailFromWithoutPort(t *testing.T) {
	c, _, err := Load(with("IDP_BASE_URL=http://localhost:8380", "IDP_TRUSTED_PROXIES=172.16.0.0/12, 192.168.1.1"))
	if err != nil {
		t.Fatal(err)
	}
	if c.MailFrom.Address != "noreply@localhost" || len(c.TrustedProxies) != 2 || c.TrustedProxies[1].Bits() != 32 {
		t.Errorf("got %+v", c)
	}
}

func TestRenamedPublicURL(t *testing.T) {
	env := slices.Clone(valid)
	env[0] = "IDP_PUBLIC_URL=https://www.idp.acmealias.org"
	_, unknown, err := Load(env)
	if err == nil || !strings.Contains(err.Error(), "IDP_BASE_URL: required (IDP_PUBLIC_URL was renamed to IDP_BASE_URL)") {
		t.Errorf("err = %v", err)
	}
	if !slices.Equal(unknown, []string{"IDP_PUBLIC_URL"}) {
		t.Errorf("unknown = %v", unknown)
	}
}

func TestAdminURL(t *testing.T) {
	c, _, err := Load(with("IDP_ADMIN_URL=https://Admin.idp.acmealias.org"))
	if err != nil {
		t.Fatal(err)
	}
	if c.AdminURL != "https://Admin.idp.acmealias.org" || c.AdminHost() != "admin.idp.acmealias.org" {
		t.Errorf("got %+v, host %q", c, c.AdminHost())
	}
	if c, _, _ := Load(valid); c.AdminURL != "" || c.AdminHost() != "" {
		t.Errorf("unset: %+v", c)
	}
	for env, want := range map[string]string{
		"IDP_ADMIN_URL=https://www.idp.acmealias.org/admin": "IDP_ADMIN_URL: must not have a path",
		"IDP_ADMIN_URL=https://WWW.idp.acmealias.org:8443":  "IDP_ADMIN_URL: must be on another host than IDP_BASE_URL",
	} {
		if _, _, err := Load(with(env)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", env, err)
		}
	}
	_, _, err = Load(append(with("IDP_BASE_URL=http://localhost:8380"), "IDP_ADMIN_URL=http://localhost:8381"))
	if err == nil || !strings.Contains(err.Error(), "IDP_ADMIN_URL: must be on another host than IDP_BASE_URL") {
		t.Errorf("same host, other port: %v", err)
	}
}
