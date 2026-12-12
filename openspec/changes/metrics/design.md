## Context

### What an operator has today

One process, one listener (`IDP_LISTEN_ADDR`, `:8080` in the image). Two health endpoints on it,
`/livez` and `/readyz` (`backend/internal/server/server.go`, `health()`). Everything else that happens is
visible in two places only:

- **The access log.** `accessLog()` in `server.go` wraps every request in a `statusWriter` (a
  `http.ResponseWriter` that remembers the status the handler wrote) and logs one line per request:
  `method`, `path` (never the query), `status` (499 when the client left before any answer), `duration`,
  `client`.
- **The sign-in statistics.** `backend/internal/stats/stats.go`: a `Counter` whose `Add(metric, action)` adds
  one to an in-memory map keyed by UTC hour, step and outcome; every minute `Flush` adds the map to the table
  `event_counts`, and the admin app's statistics page reads it. All sign-in code reaches `Add` through one
  one-line method, `auth.Service.count(step, outcome)` in `backend/internal/auth/events.go`. The fixed list of
  series is `stats.All` (20 pairs: `signin`/`success`, `password`/`failure`, …, `resume`/`mismatch`).

Neither can be watched by Prometheus. **Prometheus** is the monitoring server most self-hosters and nearly
every Kubernetes cluster already run. It *pulls*: every scrape interval (typically 15 s) it sends
`GET /metrics` to each *target* (one process), parses the plain-text answer, and appends each number to a
*time series*. A time series is identified by a metric name plus its *labels*, `key="value"` pairs, so
`picoidp_http_requests_total{route="POST /login",code="401"}` and the same name with `code="200"` are two
series. Grafana draws them; Alertmanager alerts on rules such as "more than 5 % of token requests answered
5xx for 5 minutes".

### Three kinds of metric, in Prometheus' words

- A **counter** only goes up (it resets to 0 when the process restarts; Prometheus' `rate()` detects the
  drop and carries on). "Requests served", "tokens issued". Names end in `_total`.
- A **gauge** is a value that goes up and down, read at scrape time. "Connections in use", "goroutines".
- A **histogram** counts observations into fixed *buckets* by upper bound. For request durations with the
  bounds 0.005 s, 0.01 s, … 10 s, a request taking 42 ms adds one to every bucket whose bound is ≥ 0.042
  (`le="0.05"`, `le="0.1"`, …, `le="+Inf"`; buckets are cumulative), plus one to `_count` and 0.042 to
  `_sum`. Prometheus estimates percentiles from the buckets (`histogram_quantile(0.95, …)`), and,
  unlike a precomputed percentile, buckets from several replicas can be added up.

### The shaping

`docs/proposals/roadmap/index.html`, "A · Metrics", settled on 2026-12-12: a separate listener
`IDP_METRICS_ADDR`, off when unset, never on the public or admin host; the text format written by hand, no
`prometheus/client_golang`; runtime figures from `runtime/metrics`; the metric list (build info, HTTP by
route pattern, sign-in events from the stats hook, tokens by grant, refresh reuse, DB connections, mail, Go
runtime); no user, client or IP labels; counters per replica. This design keeps every one of those
decisions and refines three names (Decisions 7, 11, 12), each with its reason.

## Goals / Non-Goals

**Goals:** a Prometheus server on the operator's internal network can scrape each PicoIDP process and see
request rates, errors and latency per endpoint, sign-in outcomes as they happen, token issuance, refresh
token reuse, database pool use, mail failures and the Go runtime's health; with no new dependency, no
secret to manage, and no way for request input to create new series.

**Non-goals:** dashboards or alert rules shipped in the repo (a few example queries go into the docs);
tracing (OpenTelemetry); push to a gateway; metrics per user or per client; persisting counters across
restarts; health endpoints on the metrics port; OpenMetrics or protobuf formats.

## Decisions

### 1. A second listener, off unless `IDP_METRICS_ADDR` is set

`IDP_METRICS_ADDR` takes the same form as `IDP_LISTEN_ADDR` (`host:port` or `:port`, checked with
`net.SplitHostPort` at config time). Unset (the default) the binary behaves exactly as today. Set, `main.go`
binds it next to the main listener and serves an `http.Server` whose mux has one route, `GET /metrics`
(which net/http's mux also answers for `HEAD`). Any other path there is 404, any other method 405.

On `IDP_LISTEN_ADDR`, i.e. on the public host and on the admin host alike, `/metrics` is not registered and
falls through to the mux's 404 like any unknown path.

A worked example, compose on one host:

```
            internet ──▶ Traefik :443 ──▶ idp:8080   (IDP_LISTEN_ADDR, published to the proxy only)
 prometheus (same compose network) ──▶ idp:9090   (IDP_METRICS_ADDR=":9090", no `ports:` entry)
```

Inside a container `:9090` binds all of the container's interfaces, but without a `ports:` mapping only
containers on the same docker network reach it. On a bare host the operator binds it to an internal
address, e.g. `IDP_METRICS_ADDR=10.0.4.12:9090`, or to loopback for a local agent.

Rejected:

- **`/metrics` on the public host behind a bearer token** (the shaping's first rejection): one more secret
  to generate, rotate and keep out of logs, and the endpoint still reachable from the internet, where every
  scanner tries `/metrics`.
- **`/metrics` on the admin host**: the admin host is optional, and without `IDP_ADMIN_URL` it *is* the
  public host.
- **On by default on a fixed port (`:9090`)**: opens a port nobody asked for, on all interfaces of a
  container; anyone who publishes ports with `-P` would publish it. Off-by-default costs one line for those
  who want it.

### 2. No authentication on the metrics listener

The listener answers without any credential. What it reveals (the full list is in Decision 6) is
operational: request and error rates per endpoint, sign-in outcome counts, the release and Go version, pool
and heap sizes. No value identifies a user, a client, an address, a token or a secret. The release version
is the most useful item to an attacker (it narrows which CVEs to try), which is why the docs say to bind it
to an internal network and never publish it, and why the shaping put it on its own port in the first place.

Rejected: **HTTP basic auth or a bearer token on the metrics port** (Prometheus supports both): a new
secret setting (`IDP_METRICS_TOKEN`) with its own validation, rotation story and "never logged" handling,
protecting data that is not sensitive on a port that should not be reachable anyway. If an operator
needs it, a reverse proxy in front of the port adds it without PicoIDP knowing. Rejected: **TLS on the
port**: same reasoning; PicoIDP speaks plain HTTP on its main port too and leaves TLS to the proxy.

### 3. The text format, written by hand

The answer is the Prometheus text exposition format, version 0.0.4, with
`Content-Type: text/plain; version=0.0.4; charset=utf-8` and `Cache-Control: no-store`. The rules the
writer follows:

- Per metric family, in a fixed order: `# HELP <name> <text>`, `# TYPE <name> counter|gauge|histogram`,
  then its series, sorted by label values, so two scrapes of the same state are byte-identical (which is
  what makes the golden test of Decision 17 possible).
- Label values escaped as the format demands: `\` → `\\`, `"` → `\"`, newline → `\n`. No label value can
  contain those today (they all come from fixed sets or registered patterns, Decision 4), but the writer
  does not rely on it.
- HELP texts are constants in the code, written without a backslash or a newline (the format would
  require escaping both); a test asserts that of every HELP text, so the writer does not escape them.
- Numbers: integers for counters, Go's `strconv.FormatFloat(v, 'g', -1, 64)` for floats; `+Inf` for the top
  bucket bound.
- A histogram is written as `<name>_bucket{…,le="…"}` lines, cumulative, ending with `le="+Inf"`, then
  `<name>_sum{…}` and `<name>_count{…}`.

`backend/internal/metrics` holds it: a counter vector (a map from label values to `uint64`), a histogram
vector, the writer, the runtime reader and `Handler(...)`. Estimated at 250 lines plus tests, against the
shaping's "about 200".

Rejected:

- **`github.com/prometheus/client_golang`** (the shaping's rejection): pulls about ten modules
  (`client_model`, `common`, `procfs`, `protobuf`, `xxhash`, …) into a binary whose third-party list is
  short and audited (`/attributions/go-modules.txt`), for what is a map of counters and one formatter. It
  would also bring the "register a collector globally" style that the rest of the code base does not use.
- **`expvar`** (standard library, `/debug/vars`): JSON, not the Prometheus format; Prometheus would need a
  separate exporter, and expvar has no labels or histograms.
- **OpenMetrics** (`application/openmetrics-text`, the newer format with `# EOF` and exemplars): only worth
  it for features we do not use; every Prometheus version scrapes 0.0.4 and falls back to it.

### 4. `route` is the router's pattern, read from `http.Request.Pattern`

Since Go 1.22, `http.ServeMux` matches *patterns* such as `GET /api/objects/{id}`, and since Go 1.23
`ServeMux.ServeHTTP` stores the pattern it matched in the request it was given:

```go
// net/http/server.go (Go 1.26), ServeMux.ServeHTTP
h, r.Pattern, r.pat, r.matches = mux.findHandler(r)
h.ServeHTTP(w, r)
```

It writes into the very `*http.Request` it received. In PicoIDP's chain
`requestID(clientAddr(accessLog(byHost(adminMux, baseMux))))`, `requestID` and `clientAddr` replace the
request with a copy (`r.WithContext`), but they sit *outside* `accessLog`; between `accessLog` and the mux
there is only `byHost`, which passes `r` on unchanged. So the request `accessLog` holds is the one the mux
writes `Pattern` into, and after `next.ServeHTTP(sw, r)` returns, `r.Pattern` is the matched pattern. The
deferred block of `accessLog` that already has the status for the log line computes the duration once,
`d := time.Since(start)`, uses it for the log attribute and calls `metrics.ObserveRequest(r.Pattern, status, d)`.
One `statusWriter`, one measured duration, one place: the log line and the metric cannot disagree on status
or duration.

What the label becomes, for real routes of this binary:

| Request | `r.Pattern` | `route` label |
|---|---|---|
| `POST /login` | `POST /login` | `POST /login` |
| `GET /api/objects/5f0c3a1e-…` (admin API) | `GET /api/objects/{id}` | `GET /api/objects/{id}` |
| `GET /avatars/9b2e…` | `GET /avatars/{id}` | `GET /avatars/{id}` |
| `GET /admin/users/9b2e…/acl` (deep link into the admin app) | `GET /admin/{path...}` | `GET /admin/{path...}` |
| `GET /static/fonts/inter-latin.woff2` | `GET /static/fonts/{file}` | `GET /static/fonts/{file}` |
| `GET /wp-login.php` (a scanner) | `""` (404 by the mux) | `unmatched` |
| `DELETE /login` | `""` (405 by the mux) | `unmatched` |
| `PROPFIND /login` | `""` | `unmatched` |

Consequences:

- **The number of `route` values is bounded by the code**, not by traffic: the binary registers about 145
  patterns (OIDC endpoints with their `OPTIONS` twins, sign-in pages, `/api/me/…`, the admin API, static
  files, `/docs/{path...}`, health), plus `unmatched`. A pattern always starts with a method or `/`, so
  `unmatched` cannot collide with one.
- **Static assets and the two single-page apps do not explode it.** Each is one pattern with a wildcard;
  every Angular deep link counts under `GET /admin/{path...}` or `GET /profile/{path...}`. That includes
  *unknown* deep links: `GET /admin/no-such-page` or `GET /docs/wp-login.php` match the wildcard pattern
  (`backend/internal/web/web.go`, `backend/internal/docs/docs.go`) and count under it, with whatever status the
  handler answers (the SPA's index page, or the docs' 404); only paths no pattern matches at all, such as
  `/wp-login.php`, are `unmatched`.
- **A 404 from a handler keeps its pattern**: `GET /api/objects/{id}` answered 404 for an unknown id is
  `route="GET /api/objects/{id}",code="404"`; only requests no pattern matched are `unmatched`.
- **The mux's own redirects** report the pattern they redirect towards, or `""` → `unmatched`; both bounded.
  Example: `GET //login` is answered by the mux with a redirect to the cleaned path `/login` and counted as
  `route="GET /login",code="307"`. (`GET /docs` is not such a case: it is registered explicitly and its handler
  redirects.)
- **No `host` label.** With `IDP_ADMIN_URL` the admin API patterns exist only on the admin host's mux and the
  pages only on the base mux; the few shared (`GET /livez`) are summed, which is what an operator wants.

The arrangement has one fragility: a future middleware placed *between* `accessLog` and the mux that copies
the request (`r.WithContext`), or a sub-mux mounted under a prefix, would make the outer request's
`Pattern` empty or coarse. The cardinality test (Decision 17) asserts that a known route such as
`GET /api/objects/{id}` appears by name, so such a change fails a test instead of silently turning every
request into `unmatched`.

Rejected:

- **The raw path** (`r.URL.Path`): unbounded. Every object id, avatar id and SPA deep link would be a new
  series, and a scanner sending 10,000 random paths would create 10,000 series in every Prometheus scraping
  us (a *cardinality explosion*: memory in Prometheus grows per series, and it never forgets them for the
  retention period). Paths can also carry values that must never leave the process.
- **The raw path with ids replaced by a regular expression**: fragile (every new id shape needs a rule) and
  still unbounded for unmatched paths.
- **A separate `method` label from `r.Method`**: the method string is chosen by the client; `FOO1`, `FOO2`, …
  would each be a series. The pattern already carries the method for every route the binary registers.
- **A `host` label**: the `Host` header is client input too; bounded only after mapping it to base/admin,
  which adds nothing a route does not already say.

### 5. `code` is the exact status, including 499

`code` is the status the access log records, as a decimal string: `200`, `302`, `401`, `429`, `499`, `500`.
The set is bounded by the statuses handlers write (a few dozen). 499 is the access log's own marker for "the
client closed the connection before any answer" and is useful to see.

Rejected: **status classes** (`2xx`, `4xx`): the distinction between 401 (wrong credentials), 403, 404 and
429 (the throttle refused) is precisely what an operator alerts on.

### 6. The metric list

A complete scrape after a few requests, abridged where marked:

```
# HELP picoidp_build_info The PicoIDP release this process runs; always 1.
# TYPE picoidp_build_info gauge
picoidp_build_info{version="v0.7.0"} 1
# HELP go_info The Go version the binary was built with; always 1.
# TYPE go_info gauge
go_info{version="go1.26.11"} 1
# HELP picoidp_http_requests_total Requests served on IDP_LISTEN_ADDR, by route pattern and status.
# TYPE picoidp_http_requests_total counter
picoidp_http_requests_total{route="GET /login",code="200"} 12
picoidp_http_requests_total{route="POST /login",code="303"} 9
picoidp_http_requests_total{route="POST /login",code="401"} 2
picoidp_http_requests_total{route="POST /oauth2/token",code="200"} 31
picoidp_http_requests_total{route="unmatched",code="404"} 4
# HELP picoidp_http_request_duration_seconds Time to answer a request on IDP_LISTEN_ADDR, by route pattern.
# TYPE picoidp_http_request_duration_seconds histogram
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="0.005"} 0
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="0.01"} 0
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="0.025"} 0
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="0.05"} 8
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="0.1"} 11
…   (0.25, 0.5, 1, 2.5, 5, 10)
picoidp_http_request_duration_seconds_bucket{route="POST /login",le="+Inf"} 11
picoidp_http_request_duration_seconds_sum{route="POST /login"} 0.517
picoidp_http_request_duration_seconds_count{route="POST /login"} 11
…   (one block per route seen)
# HELP picoidp_signin_events_total Sign-in events since start, the series of the sign-in statistics.
# TYPE picoidp_signin_events_total counter
picoidp_signin_events_total{step="code",outcome="failure"} 0
…   (all 20 series of stats.All, zero included)
picoidp_signin_events_total{step="password",outcome="failure"} 2
picoidp_signin_events_total{step="password",outcome="success"} 9
picoidp_signin_events_total{step="signin",outcome="success"} 9
# HELP picoidp_tokens_issued_total Successful token responses, by grant type.
# TYPE picoidp_tokens_issued_total counter
picoidp_tokens_issued_total{grant="authorization_code"} 9
picoidp_tokens_issued_total{grant="client_credentials"} 0
picoidp_tokens_issued_total{grant="refresh_token"} 22
# HELP picoidp_refresh_reuse_total Refresh tokens presented after they were already used; each revoked its sign-in.
# TYPE picoidp_refresh_reuse_total counter
picoidp_refresh_reuse_total 0
# HELP picoidp_db_connections Database connections of this process, by state.
# TYPE picoidp_db_connections gauge
picoidp_db_connections{state="idle"} 3
picoidp_db_connections{state="in_use"} 1
# HELP picoidp_mails_total Mails handed to the mail server, by outcome.
# TYPE picoidp_mails_total counter
picoidp_mails_total{outcome="failed"} 0
picoidp_mails_total{outcome="sent"} 4
# HELP go_goroutines Goroutines that currently exist.
# TYPE go_goroutines gauge
go_goroutines 23
# HELP go_memstats_heap_alloc_bytes Bytes of live and not yet freed heap objects.
# TYPE go_memstats_heap_alloc_bytes gauge
go_memstats_heap_alloc_bytes 1.1534336e+07
# HELP go_memstats_sys_bytes Bytes of memory obtained from the operating system.
# TYPE go_memstats_sys_bytes gauge
go_memstats_sys_bytes 2.6297352e+07
# HELP go_gc_cycles_total Completed garbage collection cycles.
# TYPE go_gc_cycles_total counter
go_gc_cycles_total 14
# HELP process_start_time_seconds Start time of the process since the Unix epoch, in seconds.
# TYPE process_start_time_seconds gauge
process_start_time_seconds 1.7657856e+09
```

**Series with a known, fixed label set are written from the start, at zero**: the 20 sign-in series, the
three grants, the two mail outcomes, the two connection states. A rule like
`increase(picoidp_signin_events_total{outcome="throttled"}[5m]) > 50` then works from the first scrape,
instead of the series being *absent* until the first event (absent series silently make such rules never
fire). HTTP series are written once seen: their label set is only known by the router.

### 7. Sign-in events: the same call, the label is `step`

`stats.Counter` gains a second map, `totals map[Series]uint64`, that `Add` increments under the same lock
as `pending`, and that `Flush` never touches. `Counter.Totals()` returns a copy: every series of
`stats.All` in its order, zero included, followed by any other pair `Add` received, sorted. The statistics
page only shows `stats.All`; the metrics show everything counted, so a step added to `auth` but forgotten in
`stats.All` still appears in the metrics, and a test catches it there (Decision 17). The metrics handler reads it at scrape time. So every place that counts a sign-in event for
the statistics page (`auth.Service.count`, 14 call sites in `auth/`) also counts it for Prometheus,
with no change at those call sites.

The two views then differ only in what they are for:

| | statistics (`event_counts`) | metrics (`picoidp_signin_events_total`) |
|---|---|---|
| unit | per UTC hour | since this process started |
| several replicas | summed in the database | one series per replica, summed by Prometheus |
| lag | up to 1 minute (the flush) | none |
| survives restart | yes | no (Prometheus handles the reset) |

The label is named **`step`**, not `metric` as in the shaping: a label called `metric` on a metric reads as a
mistake in every PromQL query, while the statistics spec and `auth/events.go` already call it the step. The
outcome label is `outcome`, as in the shaping (the code calls it `action`, the spec calls it outcome).

Rejected:

- **Reading `event_counts` at scrape time**: a database query per scrape per replica; one minute behind;
  and the rows already add up all instances, so two replicas would each report the sum and Prometheus would
  count it twice.
- **A `metrics.SignIn(…)` call next to each `s.count(…)`**: 14 places to keep in step; the shaping wanted
  one source so that the two cannot drift.
- **`stats.Counter.Add` calling into `internal/metrics`**: would make `stats` import `metrics` while
  `metrics` needs `stats.All` for the zero series; the read-at-scrape direction has no cycle.

### 8. Where the counters live: package state in `internal/metrics`, plus two handed-in sources

Requests, tokens, refresh reuse and mails are counted by package-level functions:
`metrics.ObserveRequest(route string, code int, d time.Duration)`, `metrics.TokenIssued(grant string)`,
`metrics.RefreshReuse()`, `metrics.Mail(err error)`. Things that already exist as objects are handed to the
handler instead: `metrics.Handler(metrics.Sources{Version: version, DB: sqlDB, SignIns: counter})`, built in
`main.go`.

A process has exactly one set of these counters, like it has one Go runtime; package state says so and
needs no wiring through `oidc.New`, `mail.New`, `server.New` and the tests that build them. Tests that check
a count read the handler's output before and after and compare (deltas). Deltas only isolate a test from
increments made *before* it, not from tests running at the same time: a test that asserts a count therefore
does not call `t.Parallel()`, and no test in the same package that moves the same counter does either.

Rejected: **an injected `*metrics.Registry`** passed to `server`, `oidc.Service`, `mail.Mailer` (and the
`auth.Mailer` fakes): four constructor changes and test fixtures, to support several registries per process,
which nothing needs.

### 9. Tokens by grant; refresh reuse

`oidc.Service.token()` (`backend/internal/oidc/token.go`) dispatches on `grant_type` to `exchangeCode`,
`refresh` or `clientCredentials`. When the chosen branch returns without error, `token()` calls
`metrics.TokenIssued(gt)`. `gt` has already been checked against `grantTypes`, so the label is one of three
values. One count per successful **token response**: an authorization-code response carries an access
token, an ID token and maybe a refresh token, and is one count. Refused requests are visible as
`picoidp_http_requests_total{route="POST /oauth2/token",code="400"}`.

`picoidp_refresh_reuse_total` counts the two places in `refresh()` that answer "refresh token already used"
and revoke the sign-in: the hash comparison failing (an old token of a live grant) and the conditional
update finding the token already rotated (two uses racing). Both mean the same thing for an operator: a
refresh token was used twice, which is either a buggy client or a stolen token (the rotation rule
behind `newRefreshToken` in `backend/internal/oidc/grants.go`; the reason is already logged as
`sign-in revoked`).

Rejected: **counting authorization-code reuse separately**. In `exchangeCode` the reused code shares one
condition with an expired code, a wrong `redirect_uri` and a wrong PKCE verifier; telling them apart means
splitting that condition, a change in a security path for a metric. The `sign-in revoked` log line already
carries the reason. **Per-client token counts**: no client labels (the shaping's rule; see Decision 13).

### 10. Database connections

`picoidp_db_connections{state}` is read from `sql.DB.Stats()` at scrape time: `in_use` (`InUse`) and `idle`
(`Idle`). The pool is capped at 16 (`backend/internal/db/db.go`, platform "Database connections"), so
`in_use` sitting at 16 is the pool-saturated signal.

Rejected: **`WaitCount`/`WaitDuration` as counters**. Useful, but `in_use` at the cap plus rising request
durations already show saturation; one more family can come when someone needs it.

Whether the database *answers* is not a metric: it stays the job of `/readyz` on the main port, probed by
the orchestrator (kubelet), the reverse proxy or a blackbox exporter. A scrape-time ping would put a
database round trip into every scrape and duplicate what `/readyz` already says.

### 11. Mails: `picoidp_mails_total{outcome}`

`mail.Mailer.Send` (`backend/internal/mail/mail.go`) is the one function every mail goes through (sign-in
codes, sign-up verification, welcome, membership requests, …). It records one count per mail the binary
tried to send: `sent` when `Send` returns nil and `failed` otherwise, through a deferred call on its named
error. A template that does not render is a failure too, and so is a send cut short by its context: the
sign-in code mail (`backend/internal/auth/codes.go`) is sent synchronously with the request's context, so a
browser that leaves mid-send counts as `failed` although the mail server may be fine. That is accepted:
`failed` means "not confirmed delivered to the mail server", and a mail server outage still shows as a
sustained rise.

Renamed from the shaping's `picoidp_mail_sent_total{outcome}`: `mail_sent_total{outcome="failed"}` reads as
"failed sends that were sent".

Rejected: **a `template` label** (10 bounded values): it would tell code mails from welcome mails, but a
failing mail server fails them all alike, and the log line of the caller already names what failed.

### 12. Go runtime via `runtime/metrics`

Four figures, read at scrape time with `runtime/metrics.Read`. The first three carry the names
`client_golang`'s default Go collector gives them, so the stock "Go processes" Grafana panels find them;
`go_gc_cycles_total` is *not* a `client_golang` default name (that library exposes GC through the
`go_gc_duration_seconds` summary), it is our plain name for the runtime's cycle counter:

| Exported | `runtime/metrics` name | kind |
|---|---|---|
| `go_goroutines` | `/sched/goroutines:goroutines` | gauge |
| `go_memstats_heap_alloc_bytes` | `/memory/classes/heap/objects:bytes` | gauge |
| `go_memstats_sys_bytes` | `/memory/classes/total:bytes` | gauge |
| `go_gc_cycles_total` | `/gc/cycles/total:gc-cycles` | counter |

plus `go_info{version}` from `runtime.Version()`. The shaping said only `picoidp_build_info{version}`;
`go_info` is the conventional home of the Go version and answers "which replicas still run the toolchain
with that CVE".

One `process_*` metric is in: **`process_start_time_seconds`**, the Unix time the process started, a gauge
set once at start (`time.Now()`, no `/proc`). It is the standard input of restart alerts
(`changes(process_start_time_seconds[1h]) > 3` for a crash loop) and of "uptime" panels, and costs one line.

Rejected: **the other `process_*` metrics** (CPU seconds, resident memory, open files): they come from
`/proc`, are Linux-only, and the container runtime (cAdvisor, kubelet) already reports them per container.
**The GC pause histogram** (`/sched/pauses/total/gc:seconds`): a float histogram to re-bucket, for a
question this process does not have.

### 13. Labels never carry request input, people or secrets

Every label value comes from one of: a fixed list in the code (`stats.All`, `grantTypes`, `sent`/`failed`,
`in_use`/`idle`), a pattern registered in the code, the literal `unmatched`, a status code the code wrote,
or the build (`version`). None comes from the request (path, method, host, headers, form), so no request can
create a series and no token, code, password, cookie or address can reach the output. This is the metrics
form of the project rule "security-relevant values are never logged".

No user, client or address labels (the shaping's rule): per-user or per-client series would grow with the
directory, would put who-uses-what on an unauthenticated port, and are what the audit log is for.

### 14. Not logged, not counted; start and stop

- **The metrics listener has its own `http.Server`**, built by a small `server.Metrics(handler)` with the same
  `ReadHeaderTimeout` and `IdleTimeout` as the main one, and *without* `requestID`, `clientAddr` and
  `accessLog`. Its requests produce no access-log line and do not appear in `picoidp_http_requests_total`.
  At a 15 s interval a single Prometheus would add 5,760 log lines a day per replica, all saying the same.
- **Start.** `config.Load` refuses a value that is not `host:port`/`:port`, naming `IDP_METRICS_ADDR`, like
  every other invalid setting. `main.go` binds the main listener and then the metrics listener, both before
  either serves; if the metrics address cannot be bound (taken, or not an address of the host) the process
  logs `cannot listen` with the address and exits 1, exactly as for `IDP_LISTEN_ADDR`. On success it logs
  `metrics listening` with the bound address.
  Rejected: **warn and run without metrics**: the operator set the variable because they monitor the
  process; a silently missing target only shows up later as an "absent target" alert, while every other
  misconfiguration in this binary stops the start. Rejected: **a config-time check that it differs from
  `IDP_LISTEN_ADDR`**: string comparison misses `:8080` vs `0.0.0.0:8080`; the bind fails on a real clash
  anyway.
- **Stop.** On SIGTERM both servers run `server.Run`'s shutdown with `IDP_SHUTDOWN_GRACE`. A scrape is
  answered in microseconds, so the metrics server stops at once; the main server keeps its grace for requests
  in flight. If either server stops with an error by itself (not by the signal), the other is shut down too and
  the exit status is 1. The final statistics flush, the mail wait and the pool close stay where they are,
  after both have returned.
  Rejected: **keeping `/metrics` up until the main server has drained**: a scrape during the last seconds of
  a replica's life is worth nothing, and Prometheus marks the target down anyway.
- **No `/livez` or `/readyz` on the metrics port.** Probes keep using the main port, which is what they
  must check. "When in doubt, leave it out."

### 15. Histogram buckets

Prometheus' default bounds: 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10 seconds, plus `+Inf`.
They fit this binary: static files and JSON reads answer in single milliseconds; a password check runs one
Argon2id (`backend/internal/auth/password.go`: t=2, 19 MiB) in tens of milliseconds; a request that sends a
mail synchronously can take up to the mailer's 30 s timeout, which lands in `+Inf`. Default bounds are also
what existing dashboards assume.

Cost: 14 series per route seen (12 buckets, `_sum`, `_count`). With about 40 routes in everyday use that is
about 560 series, and the bound of ~145 patterns caps it near 2,000 per replica, small for Prometheus.

Rejected: **summaries** (quantiles computed in the process): cannot be added across replicas.
**Native histograms**: only scrapable in the protobuf format (Decision 3). **Fewer, custom buckets**: saves a
few hundred series at the price of surprising every dashboard.

### 16. Concurrency

Each vector (requests, durations, tokens, mails) has one `sync.Mutex` around its map; the request path
takes it once per request for a map update. At identity-provider traffic (tens to hundreds of requests per
second) this is not measurable. Rejected: lock-free sharded counters, premature.

### 17. Tests

All in the normal suites (`development/dev test`, `development/dev check`), run once at the end:

- **Golden exposition test** (`backend/internal/metrics`): counters, a histogram and a label value holding
  `\`, `"` and a newline, written with fixed values and compared byte-for-byte with
  `testdata/exposition.golden`; proves the format, escaping, ordering and cumulative buckets.
- **Format test**: a real scrape of `Handler` (runtime figures included) where every line is a `# HELP`, a
  `# TYPE` or a series line matching the format's grammar, every family has exactly one HELP and one TYPE
  before its series, and no series appears twice. This stands in for Prometheus' own parser, which we do
  not import.
- **Cardinality test** (`backend/internal/server`), run twice, with `adminHost` empty and set, sending
  requests to both hosts in the second run (`byHost` sits between `accessLog` and the muxes): through
  `server.New` with a mux registering
  `GET /api/objects/{id}`, send 200 requests with distinct ids, 200 with random unknown paths and 50 with
  invented methods (`FOO1` …), then scrape: the route values are exactly `GET /api/objects/{id}` and
  `unmatched`, no id, path or method string appears in the output, and the known route is named (the guard
  of Decision 4).
- **Single source** (`backend/internal/stats`): `Add` raises `Totals()` immediately; `Flush`, a failed flush
  and `Purge` leave it unchanged; a nil `Counter` gives zeros for every series of `All`; a pair outside `All`
  passed to `Add` still appears in `Totals()`. In `backend/internal/auth`, the sign-in event tests' helper
  `counts` (`events_test.go`, used by every `TestSignInEvents…`) also asserts that every pair the `Counter`
  received is in `stats.All`, so the statistics page and the metrics cannot silently differ.
- **Tokens and reuse** (`backend/internal/oidc`): one code exchange, one refresh, one client-credentials
  call and one reused refresh token move the four counters by one each; a refused request moves none.
- **Start** (`backend/cmd/idp/main_test.go`): `TestStartServeStop` with `IDP_METRICS_ADDR=127.0.0.1:0`
  scrapes `/metrics` after its failed sign-in and finds `route="POST /login",code="401"` and
  `step="password",outcome="failure"` at 1; the main listener answers `/metrics` with 404; the log has no
  line for the scrape. `TestRefusesToStart` gains an invalid `IDP_METRICS_ADDR` and one already bound.

## Risks / Trade-offs

- **An operator publishes the metrics port to the internet.** → Docs and the compose example say "never
  publish"; the content is operational, not personal (Decision 13), so the damage is disclosure of the version
  and traffic volumes.
- **A new middleware breaks `r.Pattern` propagation and every request becomes `unmatched`.** → The
  cardinality test names a route explicitly (Decision 4).
- **Counters reset at every restart.** → Expected by Prometheus (`rate`, `increase` handle resets); the
  long-term sign-in numbers stay in `event_counts`.
- **Hand-written format drifts from the spec.** → The format is stable since 2014; the golden and format
  tests pin our output.

## Migration Plan

None: no schema change, nothing on by default. Operators who want metrics set `IDP_METRICS_ADDR`, add a
scrape job, and restart. Rolling back is unsetting it.

## Open Questions

None blocking. Two follow-ups are recorded above as rejected-for-now: pool wait counters (Decision 10) and
authorization-code reuse as its own counter (Decision 9).
