package oidc

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
)

// The token endpoint's request limits (request-limits design Decisions 5 and 8).
func TestTokenRequestLimits(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		mux := http.NewServeMux()
		f.s.Mount(mux)
		var clients atomic.Int64
		name := "test:clients_" + uuid.NewString()
		if err := gdb.Callback().Query().After("gorm:query").Register(name, func(db *gorm.DB) {
			if db.Statement.Table == "clients" {
				clients.Add(1)
			}
		}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = gdb.Callback().Query().Remove(name) })

		post := func(body, basic string) (int, string) {
			r := httptest.NewRequest("POST", "/oauth2/token", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if basic != "" {
				r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(basic)))
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			var e struct {
				Error string `json:"error"`
			}
			_ = json.NewDecoder(w.Body).Decode(&e)
			return w.Code, e.Error
		}

		// 100 KiB: 400 invalid_request, no client authenticated or looked up.
		big := "grant_type=client_credentials&client_id=wiki&pad=" + strings.Repeat("a", 100<<10)
		if code, e := post(big, "wiki:"+f.secret); code != 400 || e != "invalid_request" {
			t.Errorf("100 KiB token request: %d %s", code, e)
		}
		// A client_id of 10 000 characters in the Basic header: invalid_client without a query.
		if code, e := post("grant_type=client_credentials", strings.Repeat("c", 10_000)+":x"); code != 401 || e != "invalid_client" {
			t.Errorf("over-long client_id: %d %s", code, e)
		}
		if n := clients.Load(); n != 0 {
			t.Errorf("%d client queries", n)
		}
	})
}

// A refused token request is logged without the submitted secret or code, and without a client
// id that matched no client (log-correlation design Decision 6).
func TestTokenRefusedLog(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := setup(t, gdb)
		var buf bytes.Buffer
		f.s.log = slog.New(slog.NewTextHandler(&buf, nil))
		mux := http.NewServeMux()
		f.s.Mount(mux)
		post := func(body string) string {
			buf.Reset()
			r := httptest.NewRequest("POST", "/oauth2/token", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			mux.ServeHTTP(httptest.NewRecorder(), r)
			return buf.String()
		}
		line := post("grant_type=authorization_code&client_id=wiki&client_secret=wrong-s3cret&code=c0de-xyz")
		for _, want := range []string{`msg="token request refused"`, "level=WARN", "error=invalid_client", "client_id=wiki", "grant_type=authorization_code"} {
			if !strings.Contains(line, want) {
				t.Errorf("log lacks %q: %s", want, line)
			}
		}
		if strings.Contains(line, "wrong-s3cret") || strings.Contains(line, "c0de-xyz") {
			t.Errorf("log carries a request value: %s", line)
		}
		line = post("grant_type=authorization_code&client_id=n0-such-client&code=c0de-xyz")
		if !strings.Contains(line, "token request refused") || strings.Contains(line, "n0-such-client") || strings.Contains(line, "c0de-xyz") {
			t.Errorf("unknown client: %s", line)
		}
	})
}
