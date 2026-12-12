## 1. Metrics package

- [x] 1.1 `backend/internal/metrics/metrics.go`: counter vector and histogram vector (map of label values, one `sync.Mutex` each); package state for requests, durations (bounds 0.005 … 10 s), tokens, refresh reuse, mails; `ObserveRequest(route string, code int, d time.Duration)` (empty route → `unmatched`), `TokenIssued(grant string)`, `RefreshReuse()`, `Mail(err error)`; tokens zero-initialised for `authorization_code`, `refresh_token`, `client_credentials`, mails for `sent`, `failed`
- [x] 1.2 `backend/internal/metrics/text.go`: the text format 0.0.4 writer: `# HELP`/`# TYPE` per family in a fixed order (HELP texts constants without `\` or newline), series sorted by label values, label escaping (`\\`, `\"`, `\n`), cumulative `_bucket{le}` with `+Inf`, `_sum`, `_count`
- [x] 1.3 `backend/internal/metrics/runtime.go`: `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes`, `go_gc_cycles_total` from `runtime/metrics.Read`; `go_info{version}` from `runtime.Version()`; `process_start_time_seconds` from the time the package was initialised
- [x] 1.4 `Handler(Sources{Version, DB *sql.DB, SignIns *stats.Counter})`: `picoidp_build_info`, `picoidp_db_connections{state}` from `DB.Stats()` (`in_use`, `idle`), `picoidp_signin_events_total{step,outcome}` from `SignIns.Totals()`, then the package state and the runtime; `Content-Type: text/plain; version=0.0.4; charset=utf-8`, `Cache-Control: no-store`; nil sources are left out

## 2. Hooks

- [x] 2.1 `backend/internal/stats/stats.go`: `Counter.totals` raised in `Add` under the same lock as `pending`, never touched by `Flush` or `Purge`; `Totals()` returns every series of `All` in order (zeros for a nil `Counter`), then any other pair `Add` received, sorted
- [x] 2.2 `backend/internal/server/server.go`: `accessLog`'s deferred block computes `d := time.Since(start)` once, logs it and calls `metrics.ObserveRequest(r.Pattern, status, d)` with the status it logs (499 included); comment why `r.Pattern` is readable there (the mux writes into this request; nothing between `accessLog` and the mux copies it)
- [x] 2.3 `backend/internal/server/server.go`: `Metrics(h http.Handler) *http.Server`, a mux with `GET /metrics` only, same timeouts and `ErrorLog` as `New`, without the request-id, client-address and access-log middlewares
- [x] 2.4 `backend/internal/oidc/token.go`: `token()` calls `metrics.TokenIssued(gt)` when its branch returns without error; `refresh()` calls `metrics.RefreshReuse()` at both "refresh token already used" refusals
- [x] 2.5 `backend/internal/mail/mail.go`: `Send` records `metrics.Mail(err)` through a deferred call on a named error, covering build failures

## 3. Configuration and lifecycle

- [x] 3.1 `backend/internal/config/config.go`: `MetricsAddr` from `IDP_METRICS_ADDR` (in `known`, default empty); when set, `net.SplitHostPort` must accept it, else `bad("IDP_METRICS_ADDR", "must be host:port or :port (got %q)")`
- [x] 3.2 `backend/cmd/idp/main.go`: bind the main listener, then the metrics listener when set (`cannot listen` with `addr` and exit 1 on failure, closing the first); only then log `listening` and `metrics listening` with the bound addresses; build `metrics.Handler(metrics.Sources{Version: version, DB: sqlDB, SignIns: counter})`
- [x] 3.3 `backend/cmd/idp/main.go`: run both servers through `server.Run` with `cfg.ShutdownGrace` under one derived context; when either returns, cancel the other and wait for it; exit 1 if either returned an error; the flush, mail wait and pool close stay after both

## 4. Tests

- [x] 4.1 `backend/internal/metrics/metrics_test.go` (no `t.Parallel()` where counts are asserted): golden exposition (`testdata/exposition.golden`: counters, a histogram with observations on and between bounds, a label value with `\`, `"` and a newline); format check of a live `Handler` scrape (every line HELP, TYPE or a series line by the format's grammar; one HELP and TYPE per family, before its series; no duplicate series; fixed-label series present at zero; every HELP text free of `\` and newline); `backend/internal/metrics/metricstest` (`Scrape`, `Value`) for the tests of the packages that count
- [x] 4.2 `backend/internal/server/server_test.go`: cardinality, run with `adminHost` empty and with it set (requests to both hosts): 200 distinct ids on `GET /api/objects/{id}`, 200 unknown paths, 50 invented methods → route values exactly `GET /api/objects/{id}` and `unmatched`, no id, path or method in the output; status and duration match the access log line (a 499 included); the metrics server answers 404 off `/metrics`, 405 to `POST /metrics`, and writes no log line
- [x] 4.3 `backend/internal/stats/stats_test.go`: `Totals()` rises at `Add`, unchanged by `Flush`, a failed flush and `Purge`; nil `Counter` zeros; a pair outside `All` still appears; `backend/internal/auth/events_test.go`: the `counts` helper asserts every pair the counter received is in `stats.All`
- [x] 4.4 `backend/internal/oidc/store_test.go`: code exchange, refresh, client credentials each raise their grant by one; a reused refresh token raises `picoidp_refresh_reuse_total` and no grant; a refused request raises nothing (compare scrapes before and after)
- [x] 4.5 `backend/internal/config/config_test.go`: `IDP_METRICS_ADDR` unset, `:9090`, `127.0.0.1:9090` accepted; `9090` refused naming the variable
- [x] 4.6 `backend/cmd/idp/main_test.go`: `TestStartServeStop` with `IDP_METRICS_ADDR=127.0.0.1:0` scrapes after its failed sign-in (`route="POST /login",code="401"` and `step="password",outcome="failure"` at 1), gets 404 for `/metrics` on the main listener, and finds no access line for the scrape; `TestRefusesToStart` with an invalid and with an already bound `IDP_METRICS_ADDR`

## 5. Docs and deployment

- [x] 5.1 `deployment/README.md`: `IDP_METRICS_ADDR` row in the variable table; under the operational notes, a short "Metrics" note (internal network only, never published) with a Prometheus `scrape_configs` example and three queries (error rate by route, p95 of `POST /oauth2/token`, throttled sign-ins)
- [x] 5.2 `deployment/docker-compose.example.yml`: `# IDP_METRICS_ADDR: ":9090"` commented, saying Prometheus on the same compose network scrapes `idp:9090` and the port is never added to `ports:`
- [x] 5.3 `docs/admin/configuration.md`: `IDP_METRICS_ADDR` in the Network table; `docs/admin/operations.md`: replace "There is **no metrics endpoint**" with a "Metrics" section (the list of metrics and labels, per replica and reset at restart, relation to the statistics page, scrape config); `docs/admin/overview.md`: the surfaces table gains the metrics listener and "no metrics endpoint" goes; `docs/admin/security.md`: one line on what the port reveals and why it stays internal; `docs/admin/troubleshooting.md`: `cannot listen` also names `IDP_METRICS_ADDR`
- [x] 5.4 `development/docker-compose.yml`: `IDP_METRICS_ADDR: ":9090"` on the idp service, not published or routed, so `docker compose exec`/a sibling container can scrape it during development
- [x] 5.5 `CHANGELOG.md` under Unreleased: Added, the metrics endpoint (off unless `IDP_METRICS_ADDR` is set; the metric names; internal network only)

## 6. Finish

- [ ] 6.1 `development/dev test`, `development/dev check`, `development/dev ui-check` (the docs site build), once, at the end
- [ ] 6.2 Archive the change (`/opsx:archive`); update `docs/proposals/roadmap/changes.html` to mark A1 as carried
