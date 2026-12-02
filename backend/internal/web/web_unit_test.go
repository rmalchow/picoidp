package web

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestSafeReturn(t *testing.T) {
	for in, want := range map[string]string{
		"":                  "/profile/",
		"/profile/security": "/profile/security",
		"/oauth2/authorize?client_id=wiki&state=x": "/oauth2/authorize?client_id=wiki&state=x",
		"https://evil.example/":                    "/profile/",
		"//evil.example/":                          "/profile/",
		`/\evil.example`:                           "/profile/",
		`/./\evil.example`:                         "/profile/",
		"/./%5Cevil.example":                       "/profile/",
		"/%5Cevil.example":                         "/profile/",
		"javascript:alert(1)":                      "/profile/",
		"/a/../b":                                  "/profile/",
	} {
		if got := safeReturn(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	private := []netip.Prefix{netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		peer, xff string
		trusted   []netip.Prefix
		want      string
	}{
		{"203.0.113.7:1234", "10.0.0.1", nil, "203.0.113.7"},
		{"172.18.0.2:1234", "198.51.100.9", private[:1], "198.51.100.9"},
		{"172.18.0.2:1234", "6.6.6.6, 198.51.100.9", private[:1], "198.51.100.9"},
		{"172.18.0.2:1234", "10.9.9.9, 192.168.1.50", private, "192.168.1.50"},
		{"172.18.0.2:1234", "198.51.100.9, junk, 10.0.0.5", private, "10.0.0.5"},
		{"[::ffff:203.0.113.7]:1234", "", nil, "203.0.113.7"},
	}
	for _, tt := range tests {
		var log bytes.Buffer
		c := &clientIP{trusted: tt.trusted, log: slog.New(slog.NewTextHandler(&log, nil))}
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tt.peer
		if tt.xff != "" {
			r.Header.Set("X-Forwarded-For", tt.xff)
		}
		if got := c.of(r).String(); got != tt.want {
			t.Errorf("%s %q: %s, want %s", tt.peer, tt.xff, got, tt.want)
		}
		c.of(r)
		if tt.trusted == nil && tt.xff != "" && strings.Count(log.String(), "IDP_TRUSTED_PROXIES") != 1 {
			t.Errorf("warning: %q", log.String())
		}
	}
}

func TestCSRF(t *testing.T) {
	r := httptest.NewRequest("POST", "/logout", strings.NewReader(url.Values{"csrf": {csrfToken("other")}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if csrfOK(r, "mine") {
		t.Error("token of another session accepted")
	}
	r = httptest.NewRequest("POST", "/logout", strings.NewReader(url.Values{"csrf": {csrfToken("mine")}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if !csrfOK(r, "mine") {
		t.Error("own token refused")
	}
}
