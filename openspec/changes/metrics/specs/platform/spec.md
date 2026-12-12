## ADDED Requirements

### Requirement: Metrics endpoint
`IDP_METRICS_ADDR`, when set, SHALL be `host:port` or `:port`; any other value SHALL be refused at start.
When it is set the binary SHALL serve, on a second listener at that address, `GET /metrics` in the
Prometheus text exposition format version 0.0.4, with `Content-Type: text/plain; version=0.0.4; charset=utf-8`
and `Cache-Control: no-store`; every other path on that listener SHALL answer 404. When it is unset the binary SHALL
open no listener but `IDP_LISTEN_ADDR`. `/metrics` SHALL NOT be served on `IDP_LISTEN_ADDR`, on any host. The
metrics listener SHALL require no authentication. When the metrics address cannot be bound the binary SHALL
log `cannot listen` with the address and exit non-zero before either listener serves.

#### Scenario: Off by default
- **WHEN** the binary runs without `IDP_METRICS_ADDR`
- **THEN** it listens on `IDP_LISTEN_ADDR` only

#### Scenario: Scrape
- **WHEN** `IDP_METRICS_ADDR` is `:9090` and `GET /metrics` arrives on port 9090
- **THEN** the response is 200 in the Prometheus text format

#### Scenario: Not on the public or admin host
- **WHEN** `IDP_METRICS_ADDR` is `:9090` and `GET /metrics` arrives on `IDP_LISTEN_ADDR`, on the base host or the admin host
- **THEN** the response is 404

#### Scenario: Other path on the metrics listener
- **WHEN** `GET /readyz` arrives on the metrics listener
- **THEN** the response is 404

#### Scenario: Invalid address
- **WHEN** the binary starts with `IDP_METRICS_ADDR=9090`
- **THEN** it exits non-zero and the message names `IDP_METRICS_ADDR`

#### Scenario: Address in use
- **WHEN** the binary starts with `IDP_METRICS_ADDR` naming a port another process holds
- **THEN** it logs `cannot listen` with that address and exits non-zero without serving on `IDP_LISTEN_ADDR`

### Requirement: Exported metrics
The metrics endpoint SHALL expose:
- `picoidp_build_info{version}` and `go_info{version}`, each 1;
- `picoidp_http_requests_total{route,code}` and the histogram `picoidp_http_request_duration_seconds{route}`
  with the bounds 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5 and 10 seconds, for every request on
  `IDP_LISTEN_ADDR`, with the status and duration its access log line records;
- `picoidp_signin_events_total{step,outcome}`, one series per series of the sign-in statistics;
- `picoidp_tokens_issued_total{grant}`, one per successful token response, by grant type;
- `picoidp_refresh_reuse_total`, one per refresh token refused because it was already used;
- `picoidp_db_connections{state}`, the process's database connections `in_use` and `idle`;
- `picoidp_mails_total{outcome}`, one per mail the binary tried to send, `sent` or `failed`;
- `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes` and `go_gc_cycles_total`;
- `process_start_time_seconds`, the process's start as Unix time.

`route` SHALL be the routing pattern that matched the request, or `unmatched` when none did. No label value
SHALL be taken from the request, and none SHALL identify a user, a client or an address. Series whose label
values are fixed in the binary SHALL be exposed from start, at zero. Counters SHALL count from the
process's start, per process. Requests to the metrics listener SHALL NOT be counted.

#### Scenario: Route pattern, not path
- **WHEN** an administrator reads `GET /api/objects/5f0c3a1e-8d1b-4c3e-9a7f-2b6e1d0c4a91`
- **THEN** `picoidp_http_requests_total{route="GET /api/objects/{id}",code="200"}` rises by one and no label contains `5f0c3a1e`

#### Scenario: Unknown paths and methods
- **WHEN** 1,000 requests arrive for distinct paths no routing pattern matches (such as `/wp-login.php`), some with invented methods such as `FOO1`
- **THEN** they are counted under `route="unmatched"` alone and none of their paths or methods appears in the output

#### Scenario: Unknown deep link under a wildcard
- **WHEN** `GET /admin/no-such-page` arrives
- **THEN** it is counted under `route="GET /admin/{path...}"`

#### Scenario: Failed sign-in
- **WHEN** a wrong password is posted to `/login`
- **THEN** `picoidp_http_requests_total{route="POST /login",code="401"}` and `picoidp_signin_events_total{step="password",outcome="failure"}` each rise by one

#### Scenario: Zero before the first event
- **WHEN** a process has just started
- **THEN** the scrape contains `picoidp_signin_events_total{step="code",outcome="throttled"} 0` and `picoidp_tokens_issued_total{grant="client_credentials"} 0`

#### Scenario: Refresh token reused
- **WHEN** a client presents a refresh token it has already exchanged
- **THEN** `picoidp_refresh_reuse_total` rises by one and `picoidp_tokens_issued_total{grant="refresh_token"}` does not

#### Scenario: Mail server down
- **WHEN** a sign-in code mail cannot be delivered to the mail server
- **THEN** `picoidp_mails_total{outcome="failed"}` rises by one

#### Scenario: Restart
- **WHEN** a process that counted 40 token responses restarts
- **THEN** its `picoidp_tokens_issued_total` series start again from zero

## MODIFIED Requirements

### Requirement: Request logging
The binary SHALL log one line per request on `IDP_LISTEN_ADDR` with method, path, status, duration, a
request id and the client address in its recorded form, and SHALL NOT log query strings. It SHALL return
the request id in `X-Request-Id`, adopting an incoming `X-Request-Id` only when it consists of 1 to 64
characters from `A-Z a-z 0-9 . _ -`, and generating one otherwise. Every line logged while serving a
request SHALL carry that request's id, and the page shown for an internal error SHALL show it. A request
whose connection closed before any response was written SHALL be logged with status 499. Requests to the
metrics listener SHALL NOT be logged.

#### Scenario: Query string with a code
- **WHEN** `GET /callback?code=abc123` is served
- **THEN** the access log line contains `/callback` and does not contain `abc123`

#### Scenario: Malformed incoming request id
- **WHEN** a request carries `X-Request-Id: evil\nlevel=ERROR`
- **THEN** the response carries a newly generated request id and the log does not contain the incoming value

#### Scenario: Client address logged
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is unset and `POST /login` arrives from `203.0.113.7`
- **THEN** its access log line names `203.0.113.7` as the client

#### Scenario: Error line carries the request id
- **WHEN** `POST /login/mfa` fails with an internal error
- **THEN** its `request failed` line carries the same request id as its access line, and the page shown names that id

#### Scenario: Abandoned request
- **WHEN** the browser closes the connection while `POST /login` is being served, and the handler returns without writing a response
- **THEN** the access log line for it has status 499

#### Scenario: Answer before the client leaves
- **WHEN** `GET /.well-known/openid-configuration` is answered with a body and the client closes the connection afterwards
- **THEN** the access log line for it has status 200

#### Scenario: Scrape not logged
- **WHEN** Prometheus scrapes `GET /metrics` on the metrics listener
- **THEN** no access log line is written for it

### Requirement: Graceful shutdown
On SIGINT or SIGTERM the binary SHALL stop accepting connections on every listener, let requests in flight
finish within `IDP_SHUTDOWN_GRACE`, then close the database and exit zero. Requests still running when the
grace period ends SHALL be cut off, and the binary SHALL then exit non-zero. When one listener stops with an
error without a signal, the binary SHALL shut down the other and exit non-zero.

#### Scenario: Request in flight
- **WHEN** SIGTERM arrives while a request is being served
- **THEN** that request completes and the process then exits zero

#### Scenario: Grace period exceeded
- **WHEN** a request is still running when `IDP_SHUTDOWN_GRACE` ends
- **THEN** its connection is closed and the process exits non-zero

#### Scenario: Both listeners stop
- **WHEN** SIGTERM arrives while `IDP_METRICS_ADDR` is set
- **THEN** neither listener accepts new connections and the process exits zero once requests in flight have finished
