package web

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/access"
	"gitlab.rand0m.me/share/idp/backend/internal/auth"
	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/idp/backend/internal/directory"
	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

// failLogin posts a wrong password for name to /login from 203.0.113.7.
func (f *adminFixture) failLogin(name string) {
	f.t.Helper()
	r := httptest.NewRequest("POST", "https://"+baseHost+"/login", strings.NewReader(url.Values{"login": {name}, "password": {"wrong"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.RemoteAddr = "203.0.113.7:40000"
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != 401 {
		f.t.Fatalf("failed sign-in of %s: %d", name, w.Code)
	}
}

func TestStatisticsAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		ctx := context.Background()
		f := newAdminFixture(t, gdb, "")
		f.a.Stats = stats.New(gdb, slog.New(slog.DiscardHandler))
		walter, err := f.dir.CreateUser(ctx, f.root, directory.RootID, directory.UserInput{Username: "walter", Email: "walter@example.org", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		hash, _ := auth.NewHasher(bytes.Repeat([]byte("p"), 32), nil).Hash(ctx, testPassword)
		if err := ready(gdb, hash, "id = ?", walter.ID); err != nil {
			t.Fatal(err)
		}
		f.grant(directory.RootID, walter.ID, access.Read, true)
		f.grant(f.eng.ID, f.carol.ID, access.Credentials, true)
		admin, carol, wal := f.login("admin"), f.login("carol"), f.login("walter")
		h := baseHost
		f.failLogin("alice")
		f.failLogin("hunter2")
		if err := f.a.Stats.Flush(ctx); err != nil {
			t.Fatal(err)
		}

		for _, c := range []string{carol, wal} {
			if resp := f.req("GET", h, "/api/statistics", nil, c); resp.StatusCode != 403 {
				t.Errorf("statistics for a delegate: %d", resp.StatusCode)
			}
		}

		// The defaults: the last 24 hours, the current hour included.
		p := jsonOf(t, f.req("GET", h, "/api/statistics", nil, admin))
		counts := map[string][]any{}
		for _, s := range p["series"].([]any) {
			s := s.(map[string]any)
			counts[s["metric"].(string)+"/"+s["action"].(string)] = s["values"].([]any)
		}
		if p["bucket"] != "hour" || len(counts) != len(stats.All) {
			t.Errorf("bucket %v, %d series", p["bucket"], len(counts))
		}
		sum := func(v []any) (n float64) {
			for _, x := range v {
				n += x.(float64)
			}
			return n
		}
		if v := counts["password/failure"]; len(v) != 25 || sum(v) != 2 {
			t.Errorf("password/failure = %v", v)
		}
		// Three users, each signed in for My profile and for the administration (per-app-sign-ins).
		if v := counts["signin/success"]; len(v) != 25 || sum(v) != 6 {
			t.Errorf("signin/success = %v", v)
		}

		p = jsonOf(t, f.req("GET", h, "/api/statistics?from=2026-12-04T16:20:00Z&to=2026-12-05T16:20:00Z", nil, admin))
		if p["from"] != "2026-12-04T16:00:00Z" || p["to"] != "2026-12-05T17:00:00Z" || len(p["series"].([]any)[0].(map[string]any)["values"].([]any)) != 25 {
			t.Errorf("24 hours at 16:20: %v – %v", p["from"], p["to"])
		}
		p = jsonOf(t, f.req("GET", h, "/api/statistics?bucket=day&from=2026-11-05T00:00:00Z&to=2026-12-04T23:59:59Z", nil, admin))
		if p["bucket"] != "day" || len(p["series"].([]any)[0].(map[string]any)["values"].([]any)) != 30 {
			t.Errorf("daily: %v", p)
		}
		for target, field := range map[string]string{
			"/api/statistics?bucket=hour&from=2026-11-05T00:00:00Z&to=2026-12-05T00:00:00Z": "from",
			"/api/statistics?bucket=day&from=2025-10-01T00:00:00Z&to=2026-12-05T00:00:00Z":  "from",
			"/api/statistics?from=2026-12-05T00:00:00Z&to=2026-12-04T00:00:00Z":             "from",
			"/api/statistics?bucket=week":   "bucket",
			"/api/statistics?to=yesterday":  "to",
			"/api/statistics?from=tomorrow": "from",
		} {
			resp := f.req("GET", h, target, nil, admin)
			if e := jsonOf(t, resp); resp.StatusCode != 400 || e["field"] != field {
				t.Errorf("%s: %d %v", target, resp.StatusCode, e)
			}
		}

		// The audit listing: a failure without target, the anonymous actor, the address for the
		// root administrator only.
		var unknown, onAlice map[string]any
		for _, e := range jsonOf(t, f.req("GET", h, "/api/audit?limit=200", nil, admin))["items"].([]any) {
			e := e.(map[string]any)
			if e["action"] != "signin.failure" {
				continue
			}
			if e["target"] == nil {
				unknown = e
			} else {
				onAlice = e
			}
		}
		if unknown == nil || onAlice == nil {
			t.Fatal("signin.failure events missing")
		}
		if a := unknown["actor"].(map[string]any); a["id"] != nil || a["name"] != "anonymous" || unknown["client_addr"] != "203.0.113.7" {
			t.Errorf("unknown name's event: %v", unknown)
		}
		if b, _ := json.Marshal(unknown); strings.Contains(string(b), "hunter2") {
			t.Errorf("unknown name recorded: %v", unknown)
		}
		f.grant(f.alice.ID, f.carol.ID, access.Admin, false) // admin on alice, not on the root
		for who, c := range map[string]string{"admin": admin, "carol": carol} {
			var found map[string]any
			for _, e := range jsonOf(t, f.req("GET", h, "/api/audit?object="+f.alice.ID.String(), nil, c))["items"].([]any) {
				if e := e.(map[string]any); e["action"] == "signin.failure" {
					found = e
				}
			}
			if found == nil {
				t.Fatalf("%s: alice's signin.failure not listed", who)
			}
			if _, has := found["client_addr"]; has != (who == "admin") {
				t.Errorf("%s sees client_addr: %v", who, found["client_addr"])
			}
		}
	})
}

// TestClientAddressModes: truncated and none govern the access log and the audit trail, never
// the address a session records (platform "Recorded client address").
func TestClientAddressModes(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, gdb *gorm.DB) {
		f := newAdminFixture(t, gdb, "")
		for _, tc := range []struct {
			mode clientaddr.Mode
			want string // the recorded form; "" for none
		}{{clientaddr.Truncated, "203.0.113.0/24"}, {clientaddr.None, ""}} {
			var buf bytes.Buffer
			h := f.serve(slog.New(slog.NewTextHandler(&buf, nil)), tc.mode)
			if err := gdb.Where("1 = 1").Delete(&directory.AuditEvent{}).Error; err != nil {
				t.Fatal(err)
			}
			post := func(password string) *httptest.ResponseRecorder {
				r := httptest.NewRequest("POST", "https://"+baseHost+"/login", strings.NewReader(url.Values{"login": {"alice"}, "password": {password}}.Encode()))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.RemoteAddr = "203.0.113.7:40000"
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			if w := post("wrong"); w.Code != 401 {
				t.Fatalf("%s: wrong password: %d", tc.mode, w.Code)
			}
			if c := sessionCookie(post(testPassword).Result()); c == "" {
				t.Fatalf("%s: alice not signed in", tc.mode)
			}
			var evs []directory.AuditEvent
			if err := gdb.Where("action IN ?", []string{"signin.failure", "signin.success"}).Find(&evs).Error; err != nil || len(evs) != 2 {
				t.Fatalf("%s: %d events, %v", tc.mode, len(evs), err)
			}
			for _, e := range evs {
				if got := ""; e.ClientAddr != nil {
					got = *e.ClientAddr
					if got != tc.want {
						t.Errorf("%s: %s recorded %q", tc.mode, e.Action, got)
					}
				} else if tc.want != "" {
					t.Errorf("%s: %s recorded no address", tc.mode, e.Action)
				}
			}
			log := buf.String()
			if strings.Contains(log, "203.0.113.7") || (tc.want == "") == strings.Contains(log, "client=") ||
				(tc.want != "" && !strings.Contains(log, "client="+tc.want)) {
				t.Errorf("%s: access log:\n%s", tc.mode, log)
			}
			var ips []string
			if err := gdb.Table("sessions").Where("user_id = ?", f.alice.ID).Pluck("ip", &ips).Error; err != nil || len(ips) == 0 {
				t.Fatalf("%s: sessions %v, %v", tc.mode, ips, err)
			}
			for _, ip := range ips {
				if ip != "203.0.113.7" {
					t.Errorf("%s: session address %q", tc.mode, ip)
				}
			}
		}
	})
}
