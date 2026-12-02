package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

var valid = []string{
	"IDP_PUBLIC_URL=https://www.idp.acmealias.org",
	"IDP_DATABASE_URL=sqlite:/var/lib/idp/idp.db",
}

func with(extra ...string) []string { return append(slices.Clone(valid), extra...) }

func TestDefaults(t *testing.T) {
	c, unknown, err := Load(append(with("PATH=/bin", "HOME=/root"), "IDP_LISTEN_ADRR=:9000"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || c.LogFormat != "json" || c.LogLevel != slog.LevelInfo || c.ShutdownGrace != 10*time.Second {
		t.Errorf("defaults: %+v", c)
	}
	if c.PublicURL != "https://www.idp.acmealias.org" || c.Database.Dialect != "sqlite" {
		t.Errorf("got %+v", c)
	}
	if !slices.Equal(unknown, []string{"IDP_LISTEN_ADRR"}) {
		t.Errorf("unknown = %v", unknown)
	}
}

func TestSettings(t *testing.T) {
	c, _, err := Load(with("IDP_LISTEN_ADDR=127.0.0.1:9000", "IDP_LOG_FORMAT=text", "IDP_LOG_LEVEL=debug", "IDP_SHUTDOWN_GRACE=3s"))
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != "127.0.0.1:9000" || c.LogFormat != "text" || c.LogLevel != slog.LevelDebug || c.ShutdownGrace != 3*time.Second {
		t.Errorf("got %+v", c)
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
		{"nothing set", nil, []string{"IDP_PUBLIC_URL: required", "IDP_DATABASE_URL: required"}},
		{"database missing", []string{"IDP_PUBLIC_URL=https://idp.example.com"}, []string{"IDP_DATABASE_URL: required"}},
		{"oracle", with("IDP_DATABASE_URL=oracle://idp:s3cret@db/idp"), []string{"IDP_DATABASE_URL:"}},
		{"sqlserver", with("IDP_DATABASE_URL=sqlserver://db/idp"), []string{"IDP_DATABASE_URL:"}},
		{"sqlite pragma", with("IDP_DATABASE_URL=sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)"), []string{"IDP_DATABASE_URL:"}},
		{"sqlite memory", with("IDP_DATABASE_URL=sqlite::memory:"), []string{"IDP_DATABASE_URL:"}},
		{"http public host", with("IDP_PUBLIC_URL=http://idp.example.com"), []string{"IDP_PUBLIC_URL: plain http"}},
		{"path", with("IDP_PUBLIC_URL=https://example.com/idp"), []string{"IDP_PUBLIC_URL: must not have a path"}},
		{"trailing slash and http", with("IDP_PUBLIC_URL=http://idp.example.com/"), []string{"IDP_PUBLIC_URL: plain http", `IDP_PUBLIC_URL: must not end with "/"`}},
		{"query", with("IDP_PUBLIC_URL=https://example.com?x=1"), []string{"IDP_PUBLIC_URL: must not have a query"}},
		{"empty query", with("IDP_PUBLIC_URL=https://example.com?"), []string{"IDP_PUBLIC_URL: must not have a query"}},
		{"fragment", with("IDP_PUBLIC_URL=https://example.com#x"), []string{"IDP_PUBLIC_URL: must not have a fragment"}},
		{"relative", with("IDP_PUBLIC_URL=idp.example.com"), []string{"IDP_PUBLIC_URL: must be an absolute URL"}},
		{"scheme", with("IDP_PUBLIC_URL=ftp://idp.example.com"), []string{"IDP_PUBLIC_URL: scheme must be https"}},
		{"userinfo", with("IDP_PUBLIC_URL=https://a@idp.example.com"), []string{"IDP_PUBLIC_URL: must not contain user information"}},
		{"listen", with("IDP_LISTEN_ADDR=8080"), []string{"IDP_LISTEN_ADDR:"}},
		{"format", with("IDP_LOG_FORMAT=yaml"), []string{"IDP_LOG_FORMAT:"}},
		{"level", with("IDP_LOG_LEVEL=info+2"), []string{"IDP_LOG_LEVEL:"}},
		{"grace", with("IDP_SHUTDOWN_GRACE=10"), []string{"IDP_SHUTDOWN_GRACE:"}},
		{"bootstrap username only", with("IDP_BOOTSTRAP_ADMIN_USERNAME=admin"), []string{"IDP_BOOTSTRAP_ADMIN_EMAIL: required"}},
		{"bootstrap username with @", with("IDP_BOOTSTRAP_ADMIN_USERNAME=admin@example.org", "IDP_BOOTSTRAP_ADMIN_EMAIL=admin@example.org"), []string{"IDP_BOOTSTRAP_ADMIN_USERNAME: username:"}},
		{"negative grace", with("IDP_SHUTDOWN_GRACE=-1s"), []string{"IDP_SHUTDOWN_GRACE:"}},
		{"several at once", []string{"IDP_LOG_FORMAT=yaml", "IDP_SHUTDOWN_GRACE=x"}, []string{"IDP_PUBLIC_URL: required", "IDP_DATABASE_URL: required", "IDP_LOG_FORMAT:", "IDP_SHUTDOWN_GRACE:"}},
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
			if strings.Contains(msg, "s3cret") {
				t.Errorf("message echoes the database password:\n%s", msg)
			}
		})
	}
}

func TestPublicURLAccepted(t *testing.T) {
	for _, u := range []string{
		"https://www.idp.acmealias.org",
		"https://idp.example.com:8443",
		"http://localhost:8380",
		"http://127.0.0.1:8380",
		"http://[::1]:8380",
	} {
		if _, _, err := Load(with("IDP_PUBLIC_URL=" + u)); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}
