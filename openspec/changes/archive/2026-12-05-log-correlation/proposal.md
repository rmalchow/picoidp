## Why

The backend review of 2026-12-05 (`findings/performance-visibility.html`) left two medium findings
about what an operator can learn from the idp's logs. Both are about **correlation**: being able to
take one thing an operator knows (a user's "it said something went wrong", a relying party's "my
token request keeps failing") and find the log lines that explain it.

Some vocabulary first:

- The **request id** is a short token that names one HTTP request. The middleware `requestID`
  (`backend/internal/server/server.go:120`) adopts the proxy's `X-Request-Id` header when it looks
  safe (1 to 64 characters from `A-Z a-z 0-9 . _ -`, so Traefik's ids pass) and otherwise generates
  one, sends it back to the browser in `X-Request-Id`, and puts it into the request's
  `context.Context` (Go's per-request bag of values and cancellation), where `server.RequestID(ctx)`
  reads it.
- The **access line** is the one log line per request that `accessLog` (`server.go:150`) writes
  when the handler returns: `msg="request" method=POST path=/login status=303 duration=…
  request_id=… client=203.0.113.7`.
- An **slog handler** is the back end of Go's structured logger (`log/slog`): every
  `log.ErrorContext(ctx, "request failed", "error", err)` becomes a *record* that the handler
  formats as JSON or text. The `…Context` variants hand the request's context to the handler, which
  may read values from it; the plain JSON and text handlers ignore it.

**V2 (medium): error lines carry no request id.** Only the access line has a `request_id`, and only
because `accessLog` adds it by hand. The handler `cmd/idp/main.go:54-57` installs is a plain
`slog.NewJSONHandler`, which ignores the context, so the 24 `…Context` log calls in the backend
(`request failed` in `internal/web/web.go:388`, `internal/web/me.go:150` and
`internal/oidc/endpoints.go:104`, the slow-SQL warning of `internal/db/db.go`, …) are written
without one. `docs/admin/operations.md:192` already tells operators "look for `request failed` with
the same `request_id`"; the code does not deliver that. A worked example of the gap, from the
development stack:

```text
level=ERROR msg="request failed" path=/login/mfa error="totp secret of user 4c1e…: encrypted under key …"
level=INFO  msg=request method=POST path=/login/mfa status=500 duration=3.1ms request_id=3KQ4N7ZB2X6PL5TMWQ8RVD2HAY client=203.0.113.7
```

With two users failing at once, nothing says which error belongs to which 500. The user's browser
received `X-Request-Id: 3KQ4…` but the page they saw does not show it, so they cannot quote it
either.

The same finding notes a smaller lie on the access line: a browser that gives up (closes the tab
while `POST /login` waits on Argon2id) is logged as status **200**, because the web handlers write
nothing to a client that is gone (`web.go:385`, `me.go:147`) and `accessLog` starts from 200. nginx
calls this status **499** ("client closed request"); log tools know the number.

**V3 (medium): the token endpoint refuses and revokes in silence.** `POST /oauth2/token` answers a
refusal through `answer` (`endpoints.go:90`), which writes the OAuth error JSON to the relying party
and logs nothing. Worse, `revoke` (`internal/oidc/token.go:152`) *deletes a user's sign-in* on four
token paths (a code presented twice, late, by the wrong client or with the wrong PKCE verifier; a
code whose user lost access; a code consumed in a race; a refresh whose sign-in has ended) and on
three admin sign-in paths (`internal/oidc/admin.go:44, 51, 66`), and logs on none of them. Only
`reused` (`token.go:215`, a replayed refresh token) writes a line. The code comment on the first
path says "someone else may have it": exactly the event an operator wants to see. And a relying
party deployed with a stale client secret produces a stream of 401s whose only trace is
`status=401` on the access line.

## What Changes

- **New `server.Handler`** (`backend/internal/server/log.go`): an slog handler that wraps another
  and adds `request_id` from the record's context to every record that has one. `cmd/idp/main.go`
  installs it once around the JSON or text handler. The SQL logger, which already passes the context,
  gains the id for free. Three call sites that run during a request but log without the context
  (`passkey registration refused` in `internal/auth/passkeys.go`, the `X-Forwarded-For` warning in
  `internal/web/clientip.go`, the malformed-accent line in `internal/web/theme.go`) switch to the
  `…Context` variant; the wrapper can only add what the call hands it.
- **`accessLog` drops its own `request_id`** (the wrapper adds it; otherwise it would appear twice)
  and keeps the `client` attribute that sign-in-statistics added.
- **`method` on the three `request failed` lines** (`web.go:388`, `me.go:150`, `endpoints.go:104`),
  next to the `path` they already carry.
- **The 500 notice page names the request**: "Something went wrong. Please try again later.
  Reference: 3KQ4N7ZB2X6PL5TMWQ8RVD2HAY" (no full stop after the id, so it copies cleanly). `fail` reads the id from the response header
  `X-Request-Id`, which `requestID` set, so `internal/web` does not import `internal/server`.
- **Status 499 for an abandoned request** (more exactly: a request whose connection closed before
  anything was written; the end of the shutdown grace period closes connections too), owner decision of 2026-12-05: only together with a fix of
  `statusWriter`. Today `statusWriter` (`server.go:171-185`) sees `WriteHeader` but not `Write`, so
  it cannot tell "answered 200 implicitly by writing a body" from "wrote nothing". Step 1:
  `statusWriter` gains a `Write` that marks the header as written. Step 2: when the handler returns
  having written nothing and the request's context is cancelled, the access line says 499. Log only;
  nothing is sent.
- **`token request refused`**: `handleToken` logs every protocol refusal with `error` (the OAuth error
  code), `reason` (the fixed `error_description`), `grant_type` only when it is one of the three
  supported, and `client_id` only when the request named an existing client. Warn level for
  `invalid_client`, info for the rest.
- **`sign-in revoked`**: `revoke` takes the presenting client and the grant, and logs a warning with
  `reason`, `presented_by` (the client that presented the code or token) and `user_id`. All seven
  callers change. `reused` folds into `revoke`: the message `refresh token reused, sign-in revoked`
  becomes `sign-in revoked` with `reason="refresh token already used"`.
- **Docs**: `docs/admin/operations.md` "Logs" says every line of a request carries its
  `request_id`, the alert table replaces the `refresh token reused…` row and gains `token request
  refused`, `sign-in revoked` and the 499 status; "Upgrade notes" gets a row for the renamed message.
  `docs/admin/security.md` "Logging" mentions the refusal lines and what they leave out.

No new setting, endpoint, table, migration or dependency. No JSON field, route or status sent to a
client changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: "Request logging" (MODIFIED, from the text sign-in-statistics left): every line logged
  while serving a request carries its request id; the page shown for an internal error shows it; a
  request whose connection closed before any response is logged with status 499.
- `oidc`: new requirement "Refused token requests": refusals and the revocations they cause are
  logged, and those lines carry nothing from the request except the client it identified (only when
  that is an existing client) and a grant type that is one of the three supported.

## Impact

- `backend/internal/server/log.go` (new, `Handler`), `server.go` (`accessLog`, `statusWriter.Write`,
  499), `server_test.go` (test loggers wrapped in `Handler`, two new tests).
- `backend/cmd/idp/main.go`: one line, `slog.New(server.Handler{Handler: h})`.
- `backend/internal/web/web.go` (`fail`: `method`, reference on the page), `me.go` (`method`),
  `clientip.go` and `theme.go` (`…Context` logging; `merge` gains a `ctx`), `theme_test.go` (one call).
- `backend/internal/auth/passkeys.go`: `passkeyRefused` gains a `ctx` and logs with it.
- `backend/internal/oidc/endpoints.go` (`handleToken` logs refusals, `answer` adds `method`),
  `token.go` (`revoke`, `reason`, `reused` removed, four callers), `admin.go` (three callers), one
  new test.
- Docs: `docs/admin/operations.md`, `docs/admin/security.md` (built into the embedded documentation
  site; `development/dev ui-check` builds it).
- Frontend: no change. The Angular apps show their own error text for a JSON 500 and do not show
  request ids (rejected in design.md).
- Operators: an alert on the message `refresh token reused, sign-in revoked` must be changed to
  `sign-in revoked` (an upgrade note says so). Log volume grows by at most one line per refused token
  request plus one per revocation.
- Depends on nothing in flight. sign-in-statistics, which rewrote "Request logging" and added
  `internal/clientaddr`, is archived; this change starts from its text.
