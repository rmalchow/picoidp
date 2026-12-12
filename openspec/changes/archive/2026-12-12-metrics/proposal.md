## Why

An operator running PicoIDP today can ask exactly two questions of a running process: "is it alive?"
(`GET /livez`) and "does the database answer?" (`GET /readyz`). Everything else, how many requests fail,
how slow the token endpoint is, whether sign-ins are being throttled right now, whether mail is going
out, has to be dug out of the JSON access log or out of the `event_counts` table. `docs/admin/operations.md`
says so in as many words: "There is **no metrics endpoint**. Derive what you need from the logs".

Most operators already run **Prometheus**: a monitoring server that, every 15 or 30 seconds, sends
`GET /metrics` to each process it watches (a *scrape*), reads back a plain-text list of numbers, stores them
as time series and lets Grafana draw them and Alertmanager page someone when a rule fires. Every larger
identity provider PicoIDP is compared with (`findings/comparison/`) answers that scrape; PicoIDP does not,
so it cannot be watched with the tools people already have. The roadmap proposal
(`docs/proposals/roadmap/index.html`, section "A · Metrics", split as `A1 · metrics` in `changes.html`)
shaped this change; it is the warm-up of wave 1 and depends on nothing.

## What Changes

- **A new, optional second listener.** A new setting `IDP_METRICS_ADDR` (for example `:9090`). Unset, the
  default, nothing changes: the binary listens on `IDP_LISTEN_ADDR` alone. Set, the binary opens a second
  plain-HTTP listener on that address that serves exactly one thing, `GET /metrics`. The public host and the
  admin host (both on `IDP_LISTEN_ADDR`) never serve `/metrics`; there it is an ordinary 404. The listener
  has no authentication: it is meant to be bound to an internal network that only Prometheus reaches, the
  way the compose example already keeps port 8080 on loopback.
- **The answer is the Prometheus text format, written by hand.** The *text exposition format* is the
  line-based format Prometheus scrapes: a `# HELP` and a `# TYPE` line per metric, then one line per
  *series*, a metric name with a set of `label="value"` pairs and a number. No new Go module: a new package
  `backend/internal/metrics` (a few hundred lines) keeps the counters and writes the text; Go runtime
  figures come from the standard library's `runtime/metrics`.
- **What it exports** (a full example scrape is in design.md):
  - `picoidp_build_info{version}` (always 1), so a dashboard can show which release each replica runs;
    `go_info{version}` for the Go toolchain.
  - `picoidp_http_requests_total{route,code}` and the histogram `picoidp_http_request_duration_seconds{route}`
    for every request on `IDP_LISTEN_ADDR`. `route` is the pattern the router matched, e.g.
    `GET /api/objects/{id}`, never the raw path `/api/objects/5f0c…`; requests no pattern matched share
    `route="unmatched"`.
  - `picoidp_signin_events_total{step,outcome}`: the sign-in statistics' series (`password`/`failure`,
    `code`/`throttled`, `resume`/`mismatch`, …), counted at the very same call that counts them for the
    statistics page, so the two cannot disagree.
  - `picoidp_tokens_issued_total{grant}` (`authorization_code`, `refresh_token`, `client_credentials`) and
    `picoidp_refresh_reuse_total` (a refresh token presented a second time: the sign-in is revoked).
  - `picoidp_db_connections{state}` (`in_use`, `idle`) and `picoidp_mails_total{outcome}` (`sent`, `failed`, per mail the binary tried to send).
  - Go runtime basics: `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes`,
    `go_gc_cycles_total`; and `process_start_time_seconds`, for restart alerts.
- **No user, client or address in any label**, and nothing taken from the request itself (no raw path, no
  method string, no host). Counters are per process and start at zero at every start; with several
  replicas Prometheus scrapes each and sums them.
- **Scrapes are neither logged nor counted.** A scrape every 15 seconds would otherwise add 5,760 access-log
  lines a day per scraper.
- **Startup and shutdown.** An `IDP_METRICS_ADDR` that is not `host:port` or `:port` refuses the start like
  any invalid setting; an address that cannot be bound (port taken) refuses the start with `cannot listen`,
  before either listener serves. On SIGTERM both listeners stop together.
- **Docs and deployment:** the variable in `deployment/README.md` and `docs/admin/configuration.md`; a
  "Metrics" section in `docs/admin/operations.md` replacing "There is no metrics endpoint" (what is exported,
  a scrape config, a few useful queries); `docs/admin/overview.md` stops saying there is none; the compose
  example gets the setting, commented out, with "never publish this port"; `CHANGELOG.md` under Unreleased.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `platform`: new requirements "Metrics endpoint" (the setting, the listener, what it serves and refuses,
  start failure) and "Exported metrics" (the metric names, the bounded labels, per-process counting, no
  personal or security-relevant values); "Request logging" (scrapes are not logged); "Graceful shutdown"
  (every listener stops).
- `statistics`: "Sign-in events counted per hour" gains that every counted event is added to the process's
  running totals the metrics endpoint exposes, from the same call.

## Impact

- **Code:** new `backend/internal/metrics/` (counters, histogram, text writer, runtime figures, handler);
  `backend/internal/server/server.go` (the access-log middleware records route, status and duration; a
  constructor for the metrics server); `backend/internal/stats/stats.go` (`Counter` keeps running totals
  next to its pending counts); `backend/internal/oidc/token.go` (tokens issued, refresh reuse);
  `backend/internal/mail/mail.go` (sent or failed); `backend/internal/config/config.go`
  (`IDP_METRICS_ADDR`); `backend/cmd/idp/main.go` (bind, serve, stop the second listener).
- **No** new dependency, table, migration or endpoint on the public or admin host. No API or UI change.
- **Deployment:** a second port, off by default, internal only. `deployment/Dockerfile` keeps `EXPOSE 8080`
  alone (the port is opt-in and its number the operator's choice).
- **Outside this repo:** the marketing site's comparison row for metrics flips once this is released.
