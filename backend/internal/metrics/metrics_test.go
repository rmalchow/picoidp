package metrics

import (
	"errors"
	"flag"
	"io"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/stats"
)

var update = flag.Bool("update", false, "rewrite testdata/exposition.golden")

// Tests asserting counts of the package state do not run in parallel (design.md Decision 8).

// TestExpositionGolden pins the format: ordering, escaping, cumulative buckets, +Inf, sums.
func TestExpositionGolden(t *testing.T) {
	r := newRegistry()
	r.observeRequest("POST /login", 401, 42*time.Millisecond)
	r.observeRequest("POST /login", 303, 5*time.Millisecond) // on a bound: counted in le="0.005"
	r.observeRequest("POST /login", 303, 30*time.Second)     // beyond the last bound: +Inf only
	r.observeRequest("", 404, time.Millisecond)
	r.observeRequest("GET /odd\\\"\nroute", 200, 200*time.Millisecond)
	r.tokens.add("refresh_token")
	r.tokens.add("refresh_token")
	r.reuse.add("")
	r.mails.add("sent")
	var w writer
	r.writeHTTP(&w)
	r.writeOIDC(&w)
	r.writeMail(&w)
	got := w.b.String()
	const golden = "testdata/exposition.golden"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("exposition differs from %s (-update rewrites it):\n%s", golden, got)
	}
}

var (
	helpLine   = regexp.MustCompile(`^# HELP ([a-zA-Z_:][a-zA-Z0-9_:]*) [^\\\n]+$`)
	typeLine   = regexp.MustCompile(`^# TYPE ([a-zA-Z_:][a-zA-Z0-9_:]*) (counter|gauge|histogram)$`)
	seriesLine = regexp.MustCompile(`^([a-zA-Z_:][a-zA-Z0-9_:]*)(\{[a-zA-Z_][a-zA-Z0-9_]*="(?:[^"\\\n]|\\["\\n])*"(?:,[a-zA-Z_][a-zA-Z0-9_]*="(?:[^"\\\n]|\\["\\n])*")*\})? (\S+)$`)
	number     = regexp.MustCompile(`^(?:[+-]?Inf|NaN|[+-]?[0-9.]+(?:e[+-]?[0-9]+)?)$`)
)

// scrape returns a live scrape of Handler.
func scrape(t *testing.T, src Sources) string {
	t.Helper()
	w := httptest.NewRecorder()
	Handler(src).ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != ContentType || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("scrape: %d %v", w.Code, w.Header())
	}
	b, _ := io.ReadAll(w.Body)
	return string(b)
}

// TestExpositionFormat checks a live scrape line by line against the format's grammar: one HELP and
// one TYPE per family before its series, no duplicate series, fixed series present at zero.
func TestExpositionFormat(t *testing.T) {
	ObserveRequest("GET /x", 200, time.Millisecond)
	out := scrape(t, Sources{Version: "v1.2.3", SignIns: stats.New(nil, nil)})
	if !strings.HasSuffix(out, "\n") {
		t.Fatal("no final newline")
	}
	help, typ, seen := map[string]bool{}, map[string]string{}, map[string]bool{}
	family := ""
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "# HELP "):
			m := helpLine.FindStringSubmatch(line)
			if m == nil || help[m[1]] {
				t.Errorf("bad or repeated HELP: %q", line)
				continue
			}
			help[m[1]], family = true, m[1]
		case strings.HasPrefix(line, "# TYPE "):
			m := typeLine.FindStringSubmatch(line)
			if m == nil || typ[m[1]] != "" || m[1] != family {
				t.Errorf("bad, repeated or misplaced TYPE: %q", line)
				continue
			}
			typ[m[1]] = m[2]
		default:
			m := seriesLine.FindStringSubmatch(line)
			if m == nil || !number.MatchString(m[3]) {
				t.Errorf("bad series line: %q", line)
				continue
			}
			name := m[1]
			if typ[family] == "histogram" {
				name = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, "_bucket"), "_sum"), "_count")
			}
			if name != family || typ[family] == "" {
				t.Errorf("series outside its family %q: %q", family, line)
			}
			if seen[m[1]+m[2]] {
				t.Errorf("duplicate series: %q", line)
			}
			seen[m[1]+m[2]] = true
		}
	}
	for _, want := range []string{
		`picoidp_build_info{version="v1.2.3"} 1`,
		`picoidp_signin_events_total{step="code",outcome="throttled"} 0`,
		`picoidp_tokens_issued_total{grant="client_credentials"} `,
		`picoidp_tokens_issued_total{grant="urn:ietf:params:oauth:grant-type:device_code"} `,
		`picoidp_refresh_reuse_total `,
		`picoidp_mails_total{outcome="failed"} `,
		`go_goroutines `, `go_memstats_heap_alloc_bytes `, `go_memstats_sys_bytes `, `go_gc_cycles_total `,
		`process_start_time_seconds `, `go_info{version="go`,
		`picoidp_http_request_duration_seconds_bucket{route="GET /x",le="+Inf"} `,
	} {
		if !strings.Contains(out, "\n"+want) {
			t.Errorf("scrape lacks %q", want)
		}
	}
}

// TestCounts: the package functions move their series by one.
func TestCounts(t *testing.T) {
	before := scrape(t, Sources{})
	TokenIssued("authorization_code")
	RefreshReuse()
	Mail(nil)
	Mail(errors.New("refused"))
	after := scrape(t, Sources{})
	for _, s := range []string{
		`picoidp_tokens_issued_total{grant="authorization_code"}`,
		`picoidp_refresh_reuse_total`,
		`picoidp_mails_total{outcome="sent"}`,
		`picoidp_mails_total{outcome="failed"}`,
	} {
		if d := value(after, s) - value(before, s); d != 1 {
			t.Errorf("%s moved by %v", s, d)
		}
	}
}

// value is the value of the series line starting with series ("name{labels}"), 0 when absent.
func value(out, series string) float64 {
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(line, series+" "); ok {
			f, _ := strconv.ParseFloat(v, 64)
			return f
		}
	}
	return 0
}
