package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/idp/backend/internal/clientaddr"
	"gitlab.rand0m.me/share/idp/backend/internal/db"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics"
	"gitlab.rand0m.me/share/idp/backend/internal/metrics/metricstest"
)

// testServer returns a server on a fresh SQLite database and the buffer its log goes to.
func testServer(t *testing.T) (*http.Server, *bytes.Buffer, func() error) {
	t.Helper()
	target, err := db.Parse("sqlite:" + filepath.Join(t.TempDir(), "idp.db"))
	if err != nil {
		t.Fatal(err)
	}
	gdb, err := db.Open(target, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	var buf bytes.Buffer
	return New(sqlDB, slog.New(Handler{slog.NewTextHandler(&buf, nil)}), "", nil, nil, nil, clientaddr.Full), &buf, sqlDB.Close
}

func serve(srv *http.Server, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, r)
	return w
}

func TestHealth(t *testing.T) {
	srv, _, closeDB := testServer(t)
	for _, path := range []string{"/livez", "/readyz"} {
		if w := serve(srv, httptest.NewRequest("GET", path, nil)); w.Code != 200 || w.Body.String() != "ok\n" {
			t.Errorf("%s: %d %q", path, w.Code, w.Body)
		}
	}
	if err := closeDB(); err != nil {
		t.Fatal(err)
	}
	if w := serve(srv, httptest.NewRequest("GET", "/readyz", nil)); w.Code != 503 || w.Body.String() != "database unavailable\n" {
		t.Errorf("readyz with the database closed: %d %q", w.Code, w.Body)
	}
	if w := serve(srv, httptest.NewRequest("GET", "/livez", nil)); w.Code != 200 {
		t.Errorf("livez with the database closed: %d", w.Code)
	}
}

func TestAccessLogOmitsQuery(t *testing.T) {
	srv, log, _ := testServer(t)
	serve(srv, httptest.NewRequest("GET", "/callback?code=abc123&state=xyz", nil))
	line := log.String()
	for _, want := range []string{"method=GET", "path=/callback", "status=404", "duration=", "request_id="} {
		if !strings.Contains(line, want) {
			t.Errorf("log lacks %q: %s", want, line)
		}
	}
	if strings.Contains(line, "abc123") || strings.Contains(line, "xyz") {
		t.Errorf("log contains the query: %s", line)
	}
	if n := strings.Count(line, "\n"); n != 1 {
		t.Errorf("%d log lines, want 1", n)
	}
}

// TestAccessLogClient: the access line carries the client address in the recorded form, and
// the request context carries the same for the audit trail.
func TestAccessLogClient(t *testing.T) {
	peer := func(r *http.Request) netip.Addr { return netip.MustParseAddrPort(r.RemoteAddr).Addr() }
	for _, c := range []struct {
		mode clientaddr.Mode
		want string
	}{
		{clientaddr.Full, "client=203.0.113.7"},
		{clientaddr.Truncated, "client=203.0.113.0/24"},
		{clientaddr.None, ""},
	} {
		t.Run(string(c.mode), func(t *testing.T) {
			var buf bytes.Buffer
			var seen string
			mount := func(mux *http.ServeMux) {
				mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
					seen = clientaddr.From(r.Context())
					w.WriteHeader(401)
				})
			}
			srv := New(nil, slog.New(Handler{slog.NewTextHandler(&buf, nil)}), "", []func(*http.ServeMux){mount}, nil, peer, c.mode)
			r := httptest.NewRequest("POST", "/login", nil)
			r.RemoteAddr = "203.0.113.7:51234"
			serve(srv, r)
			line := buf.String()
			if c.want == "" {
				if strings.Contains(line, "client=") || strings.Contains(line, "203.0.113") || seen != "" {
					t.Errorf("address recorded: %s (context %q)", line, seen)
				}
				return
			}
			if !strings.Contains(line, c.want) || "client="+seen != c.want {
				t.Errorf("log %s, context %q, want %s", line, seen, c.want)
			}
			if c.mode == clientaddr.Truncated && strings.Contains(line, "203.0.113.7") {
				t.Errorf("full address in the log: %s", line)
			}
		})
	}
}

func TestRequestID(t *testing.T) {
	srv, log, _ := testServer(t)

	r := httptest.NewRequest("GET", "/livez", nil)
	r.Header.Set("X-Request-Id", "traefik-0123.abc_DEF")
	if got := serve(srv, r).Header().Get("X-Request-Id"); got != "traefik-0123.abc_DEF" {
		t.Errorf("valid id not adopted: %q", got)
	}
	if !strings.Contains(log.String(), "request_id=traefik-0123.abc_DEF") {
		t.Errorf("log lacks the adopted id: %s", log)
	}

	for _, bad := range []string{"evil\nlevel=ERROR", "", strings.Repeat("a", 65), "a b", "ä"} {
		log.Reset()
		r := httptest.NewRequest("GET", "/livez", nil)
		r.Header["X-Request-Id"] = []string{bad}
		got := serve(srv, r).Header().Get("X-Request-Id")
		if got == bad || !validID.MatchString(got) {
			t.Errorf("incoming %q: response id %q", bad, got)
		}
		if bad != "" && strings.Contains(log.String(), bad) {
			t.Errorf("log contains the incoming id %q: %s", bad, log)
		}
		if !strings.Contains(log.String(), "request_id="+got) {
			t.Errorf("log lacks the generated id %q: %s", got, log)
		}
	}
}

func TestForeignHost(t *testing.T) {
	srv, _, _ := testServer(t)
	for _, path := range []string{"/livez", "/readyz", "/nope", "/./livez", "/livez/"} {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "evil.example"
		r.Header.Set("X-Forwarded-Host", "evil.example")
		w := serve(srv, r)
		var all strings.Builder
		_ = w.Header().Write(&all)
		all.WriteString(w.Body.String())
		if strings.Contains(all.String(), "evil.example") {
			t.Errorf("%s: response refers to the Host header:\n%s", path, all.String())
		}
	}
}

// slowServer answers after the handler is released; started is closed when a request is in.
func slowServer(release <-chan struct{}) (*http.Server, chan struct{}) {
	started := make(chan struct{})
	return &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "done")
	})}, started
}

func TestShutdownLetsRequestFinish(t *testing.T) {
	release := make(chan struct{})
	srv, started := slowServer(release)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan error, 1)
	go func() { ran <- Run(ctx, srv, ln, 5*time.Second) }()

	body := make(chan string, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err != nil {
			body <- "error: " + err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		body <- string(b)
	}()
	<-started
	stop() // the signal
	time.Sleep(100 * time.Millisecond)
	if _, err := net.Dial("tcp", ln.Addr().String()); err == nil {
		t.Error("still accepting connections after the signal")
	}
	close(release)
	if got := <-body; got != "done" {
		t.Errorf("in-flight request: %q", got)
	}
	if err := <-ran; err != nil {
		t.Errorf("Run: %v", err)
	}
}

func TestShutdownGraceExceeded(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv, started := slowServer(release)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan error, 1)
	go func() { ran <- Run(ctx, srv, ln, 100*time.Millisecond) }()

	failed := make(chan error, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/")
		if err == nil {
			resp.Body.Close()
		}
		failed <- err
	}()
	<-started
	stop()
	if err := <-ran; err == nil || !strings.Contains(err.Error(), "grace period") {
		t.Errorf("Run: %v, want a grace period error", err)
	}
	select {
	case err := <-failed:
		if err == nil {
			t.Error("the cut-off request got a response")
		}
	case <-time.After(5 * time.Second):
		t.Error("the connection of the cut-off request was not closed")
	}
}

func TestHostDispatch(t *testing.T) {
	mount := func(name string) []func(*http.ServeMux) {
		return []func(*http.ServeMux){func(mux *http.ServeMux) {
			mux.HandleFunc("GET /who", func(w http.ResponseWriter, _ *http.Request) { text(w, 200, name) })
		}}
	}
	srv := New(nil, slog.New(slog.DiscardHandler), "admin.idp.acmealias.org", mount("base"), mount("admin"), nil, clientaddr.Full)
	for host, want := range map[string]string{
		"admin.idp.acmealias.org": "admin\n", "ADMIN.idp.acmealias.org:443": "admin\n",
		"www.idp.acmealias.org": "base\n", "127.0.0.1:8380": "base\n",
	} {
		r := httptest.NewRequest("GET", "/who", nil)
		r.Host = host
		if w := serve(srv, r); w.Body.String() != want {
			t.Errorf("%s: %q", host, w.Body)
		}
	}
	r := httptest.NewRequest("GET", "/livez", nil)
	r.Host = "admin.idp.acmealias.org"
	if w := serve(srv, r); w.Code != 200 {
		t.Errorf("livez on the admin host: %d", w.Code)
	}
}

// TestErrorLineRequestID: a line a handler logs with its request context carries the same
// request_id as the access line.
func TestErrorLineRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(Handler{slog.NewTextHandler(&buf, nil)})
	mount := func(mux *http.ServeMux) {
		mux.HandleFunc("POST /login/mfa", func(w http.ResponseWriter, r *http.Request) {
			log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path)
			w.WriteHeader(500)
		})
	}
	srv := New(nil, log, "", []func(*http.ServeMux){mount}, nil, nil, clientaddr.None)
	r := httptest.NewRequest("POST", "/login/mfa", nil)
	r.Header.Set("X-Request-Id", "req-42")
	serve(srv, r)
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("%d lines, want 2: %s", len(lines), buf.String())
	}
	for _, l := range lines {
		if !strings.Contains(l, "request_id=req-42") || strings.Count(l, "request_id=") != 1 {
			t.Errorf("line without exactly one request_id=req-42: %s", l)
		}
	}
}

// TestAccessLogAbandoned: a request whose context is cancelled and which wrote nothing is logged
// as 499; one that wrote a body without WriteHeader is still 200.
func TestAccessLogAbandoned(t *testing.T) {
	for _, c := range []struct {
		name string
		h    http.HandlerFunc
		want string
	}{
		{"nothing written", func(http.ResponseWriter, *http.Request) {}, "status=499"},
		{"implicit 200", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }, "status=200"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var buf bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			r := httptest.NewRequest("GET", "/.well-known/openid-configuration", nil).WithContext(ctx)
			series := `picoidp_http_requests_total{route="unmatched",code="` + strings.TrimPrefix(c.want, "status=") + `"}`
			before := metricstest.Value(metricstest.Scrape(), series)
			accessLog(c.h, slog.New(slog.NewTextHandler(&buf, nil))).ServeHTTP(httptest.NewRecorder(), r)
			if !strings.Contains(buf.String(), c.want) {
				t.Errorf("want %s: %s", c.want, buf.String())
			}
			if d := metricstest.Value(metricstest.Scrape(), series) - before; d != 1 {
				t.Errorf("%s moved by %v", series, d)
			}
		})
	}
}

// TestRouteCardinality: route labels are routing patterns or "unmatched", whatever the path,
// method or host; nothing from the request reaches the metrics. With one host and with a
// separate admin host (byHost sits between accessLog and the muxes).
func TestRouteCardinality(t *testing.T) {
	for _, adminHost := range []string{"", "admin.idp.acmealias.org"} {
		t.Run("admin host "+adminHost, func(t *testing.T) {
			objects := []func(*http.ServeMux){func(mux *http.ServeMux) {
				mux.HandleFunc("GET /api/objects/{id}", func(w http.ResponseWriter, _ *http.Request) { text(w, 200, "ok") })
			}}
			srv := New(nil, slog.New(slog.DiscardHandler), adminHost, objects, objects, nil, clientaddr.Full)
			hosts := []string{"www.idp.acmealias.org"}
			if adminHost != "" {
				hosts = append(hosts, adminHost)
			}
			before := metricstest.Scrape()
			for _, host := range hosts {
				for i := range 200 {
					r := httptest.NewRequest("GET", fmt.Sprintf("/api/objects/obj%04d", i), nil)
					r.Host = host
					serve(srv, r)
					r = httptest.NewRequest("GET", fmt.Sprintf("/scan%04d.php", i), nil)
					r.Host = host
					serve(srv, r)
				}
				for i := range 50 {
					r := httptest.NewRequest(fmt.Sprintf("FOO%d", i), "/api/objects/x", nil)
					r.Host = host
					serve(srv, r)
				}
			}
			after := metricstest.Scrape()
			n := float64(200 * len(hosts))
			if d := metricstest.Value(after, `picoidp_http_requests_total{route="GET /api/objects/{id}",code="200"}`) -
				metricstest.Value(before, `picoidp_http_requests_total{route="GET /api/objects/{id}",code="200"}`); d != n {
				t.Errorf("known route counted %v, want %v", d, n)
			}
			if d := metricstest.Value(after, `picoidp_http_requests_total{route="unmatched",code="404"}`) -
				metricstest.Value(before, `picoidp_http_requests_total{route="unmatched",code="404"}`); d != n {
				t.Errorf("unknown paths counted %v, want %v", d, n)
			}
			for _, leak := range []string{"obj0", "scan0", "FOO", ".php", "acmealias"} {
				if strings.Contains(after, leak) {
					t.Errorf("request input %q in the metrics", leak)
				}
			}
			// Routes counted by this test: the one pattern and unmatched, nothing else.
			old := routes(before)
			for route := range routes(after) {
				if !old[route] && route != "unmatched" && route != "GET /api/objects/{id}" {
					t.Errorf("unexpected route %q", route)
				}
			}
		})
	}
}

// TestMetricsMatchAccessLog: the counted status and duration are the logged ones.
func TestMetricsMatchAccessLog(t *testing.T) {
	var buf bytes.Buffer
	mount := []func(*http.ServeMux){func(mux *http.ServeMux) {
		mux.HandleFunc("GET /timed", func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(3 * time.Millisecond)
			text(w, 418, "teapot")
		})
	}}
	srv := New(nil, slog.New(slog.NewTextHandler(&buf, nil)), "", mount, nil, nil, clientaddr.Full)
	serve(srv, httptest.NewRequest("GET", "/timed", nil))
	m := regexp.MustCompile(`status=418 duration=(\S+)`).FindStringSubmatch(buf.String())
	if m == nil {
		t.Fatalf("no access line: %s", buf.String())
	}
	d, err := time.ParseDuration(m[1])
	if err != nil {
		t.Fatal(err)
	}
	out := metricstest.Scrape()
	if v := metricstest.Value(out, `picoidp_http_requests_total{route="GET /timed",code="418"}`); v != 1 {
		t.Errorf("count %v", v)
	}
	if v := metricstest.Value(out, `picoidp_http_request_duration_seconds_sum{route="GET /timed"}`); v != d.Seconds() {
		t.Errorf("duration %v, logged %v", v, d.Seconds())
	}
}

// TestMetricsServer: only GET /metrics, nothing logged.
func TestMetricsServer(t *testing.T) {
	var buf bytes.Buffer
	srv := Metrics(metrics.Handler(metrics.Sources{}), slog.New(slog.NewTextHandler(&buf, nil)))
	if w := serve(srv, httptest.NewRequest("GET", "/metrics", nil)); w.Code != 200 || w.Header().Get("Content-Type") != metrics.ContentType {
		t.Errorf("GET /metrics: %d %v", w.Code, w.Header())
	}
	if w := serve(srv, httptest.NewRequest("GET", "/readyz", nil)); w.Code != 404 {
		t.Errorf("GET /readyz: %d", w.Code)
	}
	if w := serve(srv, httptest.NewRequest("POST", "/metrics", nil)); w.Code != 405 {
		t.Errorf("POST /metrics: %d", w.Code)
	}
	if buf.Len() != 0 {
		t.Errorf("metrics listener logged: %s", buf.String())
	}
	main, _, _ := testServer(t)
	if w := serve(main, httptest.NewRequest("GET", "/metrics", nil)); w.Code != 404 {
		t.Errorf("/metrics on the main listener: %d", w.Code)
	}
}

// routes returns the route label values of a scrape.
func routes(out string) map[string]bool {
	r := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if _, rest, ok := strings.Cut(line, `route="`); ok {
			route, _, _ := strings.Cut(rest, `"`)
			r[route] = true
		}
	}
	return r
}

// A request, body included, must arrive within a minute; the headers within ten seconds.
func TestReadTimeouts(t *testing.T) {
	srv, _, closeDB := testServer(t)
	defer func() { _ = closeDB() }()
	if srv.ReadHeaderTimeout != 10*time.Second || srv.ReadTimeout != time.Minute || srv.WriteTimeout != 0 {
		t.Errorf("timeouts: header %v, read %v, write %v", srv.ReadHeaderTimeout, srv.ReadTimeout, srv.WriteTimeout)
	}
}
