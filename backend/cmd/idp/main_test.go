package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// syncBuffer is the log output, read by the test while run writes it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

const testPepper = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=" // 32 bytes

func TestStartServeStop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idp.db") // does not exist yet
	settings := filepath.Join(t.TempDir(), "settings.yaml")
	if err := os.WriteFile(settings, []byte("default:\n  wordmark: ACME\nclients:\n  billing:\n    accent: \"#c2410c\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := &syncBuffer{}
	ctx, stop := context.WithCancel(context.Background())
	status := make(chan int, 1)
	go func() {
		status <- run(ctx, []string{
			"IDP_BASE_URL=http://localhost:8380",
			"IDP_DATABASE_URL=sqlite:" + path,
			"IDP_LISTEN_ADDR=127.0.0.1:0",
			"IDP_METRICS_ADDR=127.0.0.1:0",
			"IDP_LOG_FORMAT=text",
			"IDP_LISTEN_ADRR=:9000",
			"IDP_PASSWORD_PEPPER=" + testPepper,
			"IDP_KEY_ENCRYPTION_KEY=" + testPepper,
			"IDP_SMTP_URL=smtp://127.0.0.1:1?tls=none",
			"IDP_SETTINGS_FILE=" + settings,
			"IDP_PASSKEY_LEVEL=none",
		}, out)
	}()

	addr := regexp.MustCompile(`msg=listening addr=(\S+)`)
	var m []string
	for deadline := time.Now().Add(10 * time.Second); m == nil; {
		if time.Now().After(deadline) {
			t.Fatalf("not listening:\n%s", out)
		}
		time.Sleep(20 * time.Millisecond)
		m = addr.FindStringSubmatch(out.String())
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("database file not created: %v", err)
	}
	resp, err := http.Get("http://" + m[1] + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "ok\n" {
		t.Errorf("readyz: %d %q", resp.StatusCode, body)
	}
	// A failed sign-in: counted in memory, stored by the final flush at shutdown at the latest.
	resp, err = http.PostForm("http://"+m[1]+"/login", url.Values{"login": {"ghost"}, "password": {"wrong"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("failed sign-in: %d", resp.StatusCode)
	}

	// The metrics listener: the failed sign-in counted, /metrics not on the main listener, the
	// scrape not logged.
	metricsAddr := regexp.MustCompile(`msg="metrics listening" addr=(\S+)`).FindStringSubmatch(out.String())
	if metricsAddr == nil {
		t.Fatalf("metrics not listening:\n%s", out)
	}
	// The request is counted when its handler returns, which can be after the client has read the
	// answer: poll the scrape until the counted series shows up.
	wants := []string{
		`picoidp_http_requests_total{route="POST /login",code="401"} 1`,
		`picoidp_signin_events_total{step="password",outcome="failure"} 1`,
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		resp, err = http.Get("http://" + metricsAddr[1] + "/metrics")
		if err != nil {
			t.Fatal(err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		missing := ""
		for _, want := range wants {
			if !strings.Contains(string(body), "\n"+want+"\n") {
				missing = want
				break
			}
		}
		if resp.StatusCode != 200 || missing == "" {
			if missing != "" {
				t.Errorf("scrape %d lacks %q", resp.StatusCode, missing)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("scrape %d lacks %q", resp.StatusCode, missing)
			break
		}
	}
	resp, err = http.Get("http://" + m[1] + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("/metrics on the main listener: %d", resp.StatusCode)
	}

	stop()
	if s := <-status; s != 0 {
		t.Errorf("exit status %d after a clean shutdown\n%s", s, out)
	}
	log := out.String()
	for _, want := range []string{
		`level=WARN msg="unknown setting, ignored" name=IDP_LISTEN_ADRR`,
		"audit_client_address=full",
		"path=/login status=401",
		"client=127.0.0.1",
		"dialect=sqlite",
		`msg="database schema up to date"`,
		`level=WARN msg="settings: client not found" key=clients.billing`,
		`level=INFO msg="settings configured" file=` + settings + ` default=wordmark`,
		`level=WARN msg="unknown setting, ignored" name=IDP_PASSKEY_LEVEL`,
		"msg=stopped",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if strings.Contains(log, "path=/metrics status=200") {
		t.Errorf("the scrape was logged:\n%s", log)
	}
	if strings.Contains(log, ":9000") {
		t.Errorf("log contains the value of the unknown setting:\n%s", log)
	}
	// The settings were configured before the listener opened.
	if strings.Index(log, "settings configured") > strings.Index(log, "msg=listening") {
		t.Errorf("listening before configuring:\n%s", log)
	}
	// Migrations ran before the listener opened.
	if strings.Index(log, "schema up to date") > strings.Index(log, "msg=listening") {
		t.Errorf("listening before migrating:\n%s", log)
	}
	// The count and the event of the failed sign-in are in the database after the exit.
	target, _ := db.Parse("sqlite:" + path)
	gdb, err := db.Open(target, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := gdb.DB(); err == nil {
		defer sqlDB.Close()
	}
	var count int64
	if err := gdb.Raw(`SELECT count FROM event_counts WHERE metric = 'password' AND action = 'failure'`).Scan(&count).Error; err != nil || count != 1 {
		t.Errorf("password/failure count %d, %v; want 1", count, err)
	}
	var addrs []string
	if err := gdb.Raw(`SELECT client_addr FROM audit_events WHERE action = 'signin.failure' AND target_id IS NULL`).Scan(&addrs).Error; err != nil ||
		len(addrs) != 1 || addrs[0] != "127.0.0.1" {
		t.Errorf("signin.failure addresses %v, %v", addrs, err)
	}
}

func TestRefusesToStart(t *testing.T) {
	tests := []struct {
		name string
		env  []string
		want string
	}{
		{"missing database", []string{"IDP_BASE_URL=https://idp.example.com"}, "IDP_DATABASE_URL"},
		{"oracle", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=oracle://idp:s3cret@db/idp"}, "IDP_DATABASE_URL"},
		{"sqlite pragma", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)"}, "IDP_DATABASE_URL"},
		{"sqlserver", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=sqlserver://db/idp"}, "IDP_DATABASE_URL"},
		{"http public host", []string{"IDP_BASE_URL=http://idp.example.com", "IDP_DATABASE_URL=sqlite:x.db"}, "IDP_BASE_URL"},
		{"public url path", []string{"IDP_BASE_URL=https://example.com/idp", "IDP_DATABASE_URL=sqlite:x.db"}, "IDP_BASE_URL"},
		{"removed sign-in setting", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=sqlite:x.db", "IDP_SETTING_REQUIRE_MFA=true"}, "IDP_SETTING_REQUIRE_MFA: unknown setting"},
		{"unknown method", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=sqlite:x.db", "IDP_SETTING_SECOND_FACTOR_METHODS=[sms]"}, "IDP_SETTING_SECOND_FACTOR_METHODS: must name totp or passkey, each once"},
		{"metrics address", []string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=sqlite:x.db", "IDP_METRICS_ADDR=9090"}, "IDP_METRICS_ADDR: must be host:port"},
		{"admin url on the base host", []string{"IDP_BASE_URL=http://localhost:8380", "IDP_ADMIN_URL=http://localhost:8381", "IDP_DATABASE_URL=sqlite:x.db"}, "IDP_ADMIN_URL: must be on another host"},
		{
			// Unreachable: the start-up line names the database, without the password.
			"unreachable database",
			[]string{"IDP_BASE_URL=https://idp.example.com", "IDP_DATABASE_URL=postgres://idp:s3cret@127.0.0.1:1/idp?sslmode=disable", "IDP_LOG_FORMAT=text",
				"IDP_PASSWORD_PEPPER=" + testPepper, "IDP_KEY_ENCRYPTION_KEY=" + testPepper, "IDP_SMTP_URL=smtp://127.0.0.1:1?tls=none"},
			"msg=database dialect=postgres name=idp host=127.0.0.1:1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			if s := run(context.Background(), tt.env, &out); s == 0 {
				t.Fatal("started")
			}
			if !strings.Contains(out.String(), tt.want) {
				t.Errorf("output lacks %q:\n%s", tt.want, out.String())
			}
			if strings.Contains(out.String(), "s3cret") {
				t.Errorf("output contains the password:\n%s", out.String())
			}
		})
	}
}

// A metrics address that cannot be bound stops the start before anything serves.
func TestMetricsAddressInUse(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	var out bytes.Buffer
	s := run(context.Background(), []string{
		"IDP_BASE_URL=http://localhost:8380", "IDP_DATABASE_URL=sqlite:" + filepath.Join(t.TempDir(), "idp.db"),
		"IDP_LISTEN_ADDR=127.0.0.1:0", "IDP_METRICS_ADDR=" + taken.Addr().String(), "IDP_LOG_FORMAT=text",
		"IDP_PASSWORD_PEPPER=" + testPepper, "IDP_KEY_ENCRYPTION_KEY=" + testPepper, "IDP_SMTP_URL=smtp://127.0.0.1:1?tls=none",
	}, &out)
	if s == 0 {
		t.Fatal("started")
	}
	if !strings.Contains(out.String(), `msg="cannot listen" addr=`+taken.Addr().String()) || strings.Contains(out.String(), "msg=listening") {
		t.Errorf("output:\n%s", out.String())
	}
}

// A bad settings file stops the start with status 2, before the database is opened.
func TestBadSettingsFile(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.yaml")
	if err := os.WriteFile(settings, []byte("default:\n  requre_mfa: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "idp.db")
	var out bytes.Buffer
	s := run(context.Background(), []string{
		"IDP_BASE_URL=http://localhost:8380", "IDP_DATABASE_URL=sqlite:" + path,
		"IDP_PASSWORD_PEPPER=" + testPepper, "IDP_KEY_ENCRYPTION_KEY=" + testPepper,
		"IDP_SMTP_URL=smtp://127.0.0.1:1?tls=none", "IDP_SETTINGS_FILE=" + settings,
	}, &out)
	if s != 2 {
		t.Errorf("exit status %d:\n%s", s, out.String())
	}
	if !strings.Contains(out.String(), "IDP_SETTINGS_FILE: line 2: default.requre_mfa: unknown setting") {
		t.Errorf("output:\n%s", out.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("database opened: %v", err)
	}
}
