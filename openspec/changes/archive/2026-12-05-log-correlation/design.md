## Context

### How a request's log lines come about today

Every request passes three middlewares, outermost first (`backend/internal/server/server.go:42`):

```go
Handler: requestID(clientAddr(accessLog(handler, log), client, mode)),
```

- `requestID` (`server.go:120`) picks the **request id**: the incoming `X-Request-Id` header when it
  matches `^[A-Za-z0-9._-]{1,64}$` (Traefik's ids do), a fresh `rand.Text()` otherwise. It sets the
  id as the response header `X-Request-Id` and stores it in the request's `context.Context` under a
  private key; `server.RequestID(ctx)` reads it back.
- `clientAddr` stores the client address in its recorded form (`full`, `truncated` or nothing, from
  `IDP_AUDIT_CLIENT_ADDRESS`; added by sign-in-statistics, package `internal/clientaddr`).
- `accessLog` (`server.go:150`) wraps the `http.ResponseWriter` in a `statusWriter` to learn the
  status, runs the handler and then writes the **access line**:

```go
attrs := []any{
    "method", r.Method,
    "path", r.URL.Path,
    "status", sw.status,
    "duration", time.Since(start),
    "request_id", RequestID(r.Context()),   // added by hand, here only
}
if c := clientaddr.From(r.Context()); c != "" {
    attrs = append(attrs, "client", c)
}
log.InfoContext(r.Context(), "request", attrs...)
```

Everything else a request logs goes through the same `*slog.Logger`, built in
`backend/cmd/idp/main.go:53-57`:

```go
opts := &slog.HandlerOptions{Level: cfg.LogLevel}
var h slog.Handler = slog.NewJSONHandler(out, opts)
if cfg.LogFormat == "text" {
    h = slog.NewTextHandler(out, opts)
}
log := slog.New(h)
```

and handed to `db.Open` (the GORM logger `gormLogger`, which forwards the context it is given),
`auth`, `directory`, `oidc`, `web` and `server.New`. There are 24 calls of the form
`log.XxxContext(ctx, …)` outside tests: the call sites already pass the request's context. But
`slog.JSONHandler` and `slog.TextHandler` never look into the context, so nothing in it reaches the
line.

### The three `request failed` lines

| site | answers | logs |
|---|---|---|
| `internal/web/web.go:384` `fail` | 500 notice page "Something went wrong. Please try again later." in the built-in look | `request failed` with `path`, `error` |
| `internal/web/me.go:150` (default branch of the self-service API's error mapping) | JSON `{"error":"internal","message":"something went wrong"}` | the same |
| `internal/oidc/endpoints.go:104` `answer` | JSON `{"error":"server_error"}` | the same, unless the error is `context.Canceled` |

`fail` and `me.go:147` return **without writing anything** when the request's context is cancelled
and the error is `context.Canceled`: the client is gone, there is nobody to answer. `answer` still
writes its 500 into the void.

### `statusWriter`

```go
// server.go:171
type statusWriter struct {
    http.ResponseWriter
    status      int
    wroteHeader bool
}
func (w *statusWriter) WriteHeader(status int) { if !w.wroteHeader { w.status, w.wroteHeader = status, true }; … }
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
```

It has no `Write`. A handler that writes a body without calling `WriteHeader` first (the "implicit
200": `handleDiscovery` at `endpoints.go:127`, the static-file and embedded-app handlers) leaves
`wroteHeader` false. Today that does not matter, because `status` starts at 200. It matters as soon
as "nothing was written" is to mean something.

### The token endpoint

`handleToken` (`endpoints.go:144`) is three steps, each of which may fail into `answer`:

1. `form(w, r)`: parse a form body of at most 64 KiB, refusing duplicates (`invalid_request`).
2. `s.authenticate(ctx, r, f)` (`token.go:51`): resolve the client from Basic credentials or form
   parameters. It returns the `directory.Client` **whenever the client id named an existing client**,
   also when it then refuses (wrong or missing secret: `invalid_client`). For an unknown or empty id,
   or a malformed Basic header, it returns the zero client.
3. `s.token(ctx, c, f)` (`token.go:88`): check `grant_type` against `authorization_code`,
   `refresh_token`, `client_credentials` (`unsupported_grant_type` otherwise) and the client's
   allowed grants, then `exchangeCode`, `refresh` or `clientCredentials`.

Every refusal is a `*protoError{status, code, desc, basic}`; every `desc` is a fixed string. The one
concatenation, `"the client may not use "+gt` (`token.go:94`), appends a grant type already checked
against the three known ones.

`revoke(ctx, id, answer)` (`token.go:152`) deletes a grant (a **sign-in**: one row of `grants`, the
record of one user's authorization of one client, which carries the code hash, then the refresh
hash) and returns `answer`. Its callers:

| caller | why the sign-in is revoked | answer |
|---|---|---|
| `token.go:119` `exchangeCode` | code already used, expired, for another client or redirect URI, or wrong PKCE verifier | `invalid_grant` "the code is invalid, expired or already used" |
| `token.go:126` `exchangeCode` | the user or session is no longer valid, or the client no longer admits the user | `invalid_grant` "no access" |
| `token.go:147` `exchangeCode` | lost the race to consume the code | `invalid_grant` "the code is already used" |
| `token.go:196` `refresh` | the sign-in has ended (user, session or admission gone) | `invalid_grant` "the sign-in has ended" |
| `token.go:217` via `reused` (`:176`, `:209`) | a replaced refresh token presented again | `invalid_grant` "refresh token already used" |
| `admin.go:44`, `:51`, `:66` `AdminSignIn` | the same three code checks for the built-in admin client `idp-admin` | `ErrAdminSignIn` ("the admin sign-in was refused"), not a protocol error |

Only `reused` logs: `refresh token reused, sign-in revoked` with `client_id` and `user_id`.

## Goals / Non-Goals

**Goals:**

- Every line a request logs can be joined to its access line by `request_id`, and a user can quote
  the id from the error page.
- The access line does not claim 200 for a request the client abandoned before any answer.
- An operator can see why the token endpoint refused a relying party, and every sign-in it revoked,
  without the logs ever holding a secret, code or token from the request.

**Non-Goals:**

- Request ids on lines that belong to no request: background jobs (session purge, key maintenance,
  mail sending after the request returned, statistics flush) log as before.
- Audit events for token refusals (rejected in Decision 6).
- The request id in JSON error bodies or in the Angular apps (rejected in Decision 4).
- Logging refusals of the other machine endpoints (`/oauth2/userinfo`, `/oauth2/revoke`,
  `/oauth2/introspect`); see Decision 6.
- Mail jobs started by a request (`mailer.Go` in `internal/auth/signup.go`, `resets.go`,
  `verify.go`): they run after the response, on a fresh context, so "while serving a request" does not
  cover them. Carrying the id into them would mean copying a value from one context to another at
  each `mailer.Go`, as `resets.go:47` already does for the client address; not needed for V2.

## Decisions

### 1. One wrapping slog handler, installed in `main`

```go
// backend/internal/server/log.go

// Handler adds the request id of the record's context, when there is one, to every record.
// Install it once, around the process's handler: every …Context log call made while serving a
// request then carries request_id.
type Handler struct{ slog.Handler }

func (h Handler) Handle(ctx context.Context, r slog.Record) error {
    if id := RequestID(ctx); id != "" {
        r.AddAttrs(slog.String("request_id", id))
    }
    return h.Handler.Handle(ctx, r)
}

func (h Handler) WithAttrs(a []slog.Attr) slog.Handler { return Handler{h.Handler.WithAttrs(a)} }
func (h Handler) WithGroup(n string) slog.Handler      { return Handler{h.Handler.WithGroup(n)} }
```

```go
// backend/cmd/idp/main.go:57
log := slog.New(server.Handler{Handler: h})
```

- `Enabled` is inherited from the embedded handler, so the level filter is unchanged and a debug
  call at `info` costs nothing extra.
- `WithAttrs` and `WithGroup` must be overridden: the embedded methods would return the inner
  handler and silently drop the wrapper for any logger derived with `log.With(…)`.
- `r.AddAttrs` puts `request_id` after the call's own attributes. It would land inside a group opened
  with `WithGroup`, but no logger in the backend opens one (`grep WithGroup` finds nothing outside
  tests). Changing the record is safe: `slog.Logger` builds a fresh `Record` per call and hands it to
  exactly one handler, and `AddAttrs` works on the wrapper's copy. The JSON line
  of the example in proposal.md becomes

  ```json
  {"time":"…","level":"ERROR","msg":"request failed","path":"/login/mfa","method":"POST","error":"totp secret of user 4c1e…: …","request_id":"3KQ4N7ZB2X6PL5TMWQ8RVD2HAY"}
  ```

- `internal/server` imports `internal/clientaddr` (since sign-in-statistics) and the standard
  library only; `cmd/idp` already imports `internal/server`. No import cycle, no new edge into
  `server` from a lower package.
- The `http.Server.ErrorLog` (`server.go:47`) is built from `log.Handler()`, so it gets the wrapper
  too; its records carry no request context and are unchanged.
- The SQL logger (`gormLogger`, `internal/db/db.go:218-240`) already calls `…Context(ctx, …)` with the
  context the store passed to `WithContext(ctx)`; the slow-statement warning `sql` thereby gains
  `request_id` with no change in `internal/db`.
- Tests that build their own logger for `server.New` (`server_test.go:38`, `:103`) wrap it in
  `Handler` as `main` does; otherwise the access line would lose the id there.
- **Three in-request call sites do not pass the context**, and the wrapper can only read what it is
  handed: a plain `log.Warn(…)` is a record with `context.Background()`. A sweep of the plain
  `Info`/`Warn`/`Error` calls in `backend/internal` (review of this change) finds three that run while a
  request is served:

  | site | line | runs in |
  |---|---|---|
  | `internal/auth/passkeys.go:623` `passkeyRefused` | `passkey registration refused` | `FinishPasskeyRegistration(ctx, …)`, i.e. `POST /api/me/passkeys` |
  | `internal/web/clientip.go:40` | `request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is empty…` (once per process) | the first request with that header |
  | `internal/web/theme.go:92` in `merge` | `theme accent not used: not #rrggbb` | every page render and `GET /theme/{key}.css` with a malformed stored accent |

  Each switches to the `…Context` variant: `passkeyRefused` gains a `ctx` parameter (its three callers
  hold one), `clientip` uses `r.Context()`, and `merge` gains a `ctx` parameter (its two callers,
  `pageTheme` and `themeStylesheet`, hold `r`; the one test call passes `context.Background()`).
  Without this the requirement "every line logged while serving a request carries its id" would be
  false on day one. All other plain calls run in background jobs (purges, key maintenance, mail
  sending through `mailer.Go`, which hands the job a fresh context on purpose) and stay as they are
  (Non-Goals). `theme.go` is also touched by the in-flight change accent-any-colour, in `css()` only;
  the two edits do not overlap.

Rejected:

- **Passing `"request_id", server.RequestID(ctx)` at each call site.** Twenty-four sites today; the
  next one forgets it; `internal/web`, `internal/oidc` and `internal/auth` would import
  `internal/server` for one function; and the SQL logger has no request to ask.
- **Wrapping inside `server.New`.** `New` receives the logger only for its own use (the access line,
  `ErrorLog`); the `web`, `oidc`, `auth` and `db` loggers are the one `main` built, and would stay
  unwrapped.
- **`HandlerOptions.ReplaceAttr`.** It sees one attribute at a time and no context.
- **A handler that skips adding `request_id` when the record already has one.** It would have to scan
  every record's attributes; dropping the one hand-added attribute (Decision 2) is simpler.

### 2. `accessLog` drops its own `request_id`

The access line's `log.InfoContext(r.Context(), "request", …)` already passes a context that holds
the id (`requestID` is the outermost middleware), so the wrapper adds it. Keeping the hand-added
attribute would print it twice. The `client` attribute stays exactly as sign-in-statistics left it.
The access line's attribute order changes only in that `request_id` moves after `client`; JSON
consumers do not care, and the text format's `key=value` pairs are matched by key.

### 3. `method` on the three `request failed` lines

`path` alone does not separate `GET /login/mfa` (render the step) from `POST /login/mfa` (check the
code). Each of the three lines gains `"method", r.Method`, right after `path`. The value comes from
the request line, which Go's server has already limited to a valid HTTP token, so it cannot inject
content into a text-format line.

Rejected: **`user_id` on the failure lines.** Which personal data the logs hold was sign-in-statistics'
question and was settled there (the client address, no usernames on failures); the request id now
joins the failure to the access line, and the access line to the audit trail by time and client.

### 4. The 500 page names the request id, read from the response header

```go
// backend/internal/web/web.go, fail
h.log.ErrorContext(r.Context(), "request failed", "path", r.URL.Path, "method", r.Method, "error", err)
msg := "Something went wrong. Please try again later."
if id := w.Header().Get("X-Request-Id"); id != "" {
    msg += " Reference: " + id
}
h.render(w, r, http.StatusInternalServerError, "notice", &view{builtin: true, Notice: msg})
```

- `requestID` sets `X-Request-Id` on the response header map before the handler runs; `statusWriter`
  embeds the same `ResponseWriter`, so `w.Header()` inside `fail` is that same map. `internal/web`
  does not import `internal/server` (which would be the first `web → server` edge, for one getter).
- The id is at most 64 characters from `A-Z a-z 0-9 . _ -`, and the notice template prints `.Notice`
  through `html/template`, which escapes it anyway. No template change: the reference is part of the
  message sentence, so `notice.html` and the golden pages (`golden_test.go`, which do not render the
  500) stay as they are.
- A handler test that calls the mux without the middlewares sees no header and gets the old sentence.
- **No full stop after the id.** An adopted id may itself contain `.` (Traefik's do not end with one,
  but the pattern allows it), and a user who double-clicks or copies to the end of the line would
  otherwise quote `3KQ4….` with the sentence's stop attached. The page reads "Something went wrong.
  Please try again later. Reference: 3KQ4N7ZB2X6PL5TMWQ8RVD2HAY".

Rejected:

- **A new `view.Reference` field and a line in `notice.html`.** A template change, a golden-page
  change and a second paragraph on the page for one short sentence.
- **The request id in the JSON error bodies** of `/api/me/…` (`me.go:151`) and `/oauth2/…`
  (`endpoints.go:106`). It changes two APIs' error format for what the `X-Request-Id` response header
  already carries; the Angular apps would need a change to show it.
- **Reading it with `server.RequestID(r.Context())`.** Same value, but an import edge for nothing.

### 5. `statusWriter.Write`, then 499 for an abandoned request

Owner decision (2026-12-05): 499 only together with the `Write` fix.

```go
// Write marks the header as written: the first Write without WriteHeader is net/http's implicit 200.
func (w *statusWriter) Write(b []byte) (int, error) {
    w.wroteHeader = true
    return w.ResponseWriter.Write(b)
}
```

and in `accessLog`, before the access line is written:

```go
status := sw.status
if !sw.wroteHeader && r.Context().Err() != nil {
    status = 499 // the client left before any answer; nothing is sent
}
```

A walkthrough of the cases, `POST /login` taking 300 ms in Argon2id:

| what happens | handler | `wroteHeader` | ctx cancelled at log time | access line |
|---|---|---|---|---|
| browser waits, page rendered | `render` → `WriteHeader(401)` | true | no | 401 |
| browser closes the tab after 100 ms; the store call returns `context.Canceled`; `fail` returns silently | nothing written | false | yes | **499** (was 200) |
| `GET /.well-known/openid-configuration`, client hangs up just after the body | `Write` only (implicit 200) | true (new) | maybe | 200 |
| client gone, `oidc.answer` writes `server_error` | `WriteHeader(500)` | true | yes | 500 (unchanged: it did answer) |
| handler returns without writing, client still there | nothing written | false | no | 200 (net/http sends the implicit 200 after the handler returns) |

- The request context is cancelled by `net/http` when the client's connection closes, and only after
  `ServeHTTP` returns otherwise. `accessLog` logs from a `defer` inside its own `ServeHTTP`, so a
  normal return is not yet "cancelled". Graceful shutdown (`Run`, `srv.Shutdown`) does not cancel
  request contexts; but when `IDP_SHUTDOWN_GRACE` runs out, `Run` calls `srv.Close()` (`server.go:99`),
  which closes the connections and thereby cancels the contexts of requests still running. One of
  those that returns without writing is logged 499 too. That is why the requirement says "a request
  whose connection closed" rather than "abandoned by the client": the status says the connection went
  away before an answer, not who closed it. The `Grace period exceeded` scenario of the shutdown
  requirement already says the process exits non-zero in that case, so the operator has the other
  half of the story.
- `Write` also corrects a latent mislabel: a handler that wrote a body and then called
  `WriteHeader(500)` (which `net/http` ignores as superfluous) was logged as 500 although 200 went out.
- `http.ResponseController(w).Flush()` before any `Write` would also send an implicit 200 that
  `statusWriter` does not see. No handler flushes; noted, not handled.
- 499 is written only to the log. The response, if `net/http` still writes one to the closed
  connection, is unchanged.

Rejected:

- **499 without the `Write` fix.** Every implicit-200 answer (discovery, JWKS, static files, the
  embedded apps) to a client that left right afterwards would be logged as 499: worse than the 200 it
  replaces.
- **Deciding in each handler** (`fail`, `me.go`) by writing a status for a gone client. It would send
  bytes to nobody, and every future handler would have to remember.
- **A distinct status for `oidc.answer`'s 500-to-nobody.** It did write a 500; the access line says
  what was written. Changing `answer` to stay silent for a gone client is a separate, behaviour-visible
  question.

### 6. `token request refused`, logged in `handleToken`

```go
// backend/internal/oidc/endpoints.go
func (s *Service) handleToken(w http.ResponseWriter, r *http.Request) {
    var c directory.Client
    f, err := form(w, r)
    if err == nil {
        c, err = s.authenticate(r.Context(), r, f)
    }
    var resp tokenResponse
    if err == nil {
        resp, err = s.token(r.Context(), c, f)
    }
    if err != nil {
        s.refused(r.Context(), c, f, err)
        s.answer(w, r, err)
        return
    }
    writeJSON(w, http.StatusOK, resp, "no-store")
}

// refused logs a protocol refusal of the token endpoint. Nothing from the request is logged except
// a client id that resolved to a client and a grant type that is one of the three supported.
func (s *Service) refused(ctx context.Context, c directory.Client, f url.Values, err error) {
    var pe *protoError
    if !errors.As(err, &pe) {
        return // a 500: answer logs it as request failed
    }
    level := slog.LevelInfo
    if pe.code == "invalid_client" {
        level = slog.LevelWarn
    }
    attrs := []any{"error", pe.code, "reason", pe.desc}
    if gt := f.Get("grant_type"); slices.Contains(grantTypes, gt) {
        attrs = append(attrs, "grant_type", gt)
    }
    if c.ID != uuid.Nil {
        attrs = append(attrs, "client_id", c.Slug)
    }
    s.log.Log(ctx, level, "token request refused", attrs...)
}
```

`grantTypes` is the slice literal `token` (`token.go:90`) checks against today, lifted into a
package variable so both read the same list. `f.Get` on the nil form of a failed `form` returns `""`.

Example lines (text format):

```text
level=WARN msg="token request refused" error=invalid_client reason="client authentication failed" grant_type=authorization_code client_id=wiki request_id=…
level=INFO msg="token request refused" error=invalid_grant reason="unknown refresh token" grant_type=refresh_token client_id=wiki request_id=…
level=WARN msg="token request refused" error=invalid_client reason="client authentication failed" grant_type=client_credentials request_id=…
```

The first is what a deploy with a stale secret looks like: `authenticate` returns the client
whenever its id resolved (`token.go:68-82`), also when the secret is wrong. The third had a
`client_id` that matched no client: it is not logged.

- **Warn for `invalid_client`, info for the rest.** A failing client authentication is either a
  misconfigured relying party or someone guessing secrets: both worth an alert. `invalid_grant` is
  routine (an expired refresh token after a holiday), `unsupported_grant_type` and `invalid_request`
  are client bugs best seen at `info`.
- **"Identified", not "named".** A request can name an existing client and still identify none:
  Basic credentials together with a form `client_secret` or a contradicting form `client_id`, or a Basic header that does not
  URL-decode, are refused (`token.go:59-60`) before any lookup, and `authenticate` returns the zero
  client. Those refusals are logged without `client_id`, which is why the requirement says "when the
  request identified an existing client". The spec's last sentence, "these lines SHALL carry nothing
  else taken from the request", is scoped to the two new lines on purpose: the access line of the same
  request still carries method, path and client address under "Request logging".
- A refusal that revokes a sign-in produces two lines: `token request refused` (info) and
  `sign-in revoked` (warn, Decision 7), joined by `request_id`.

Rejected:

- **Logging in `answer`** (the reviewer's suggestion). `answer` also serves `/oauth2/userinfo`,
  `/oauth2/introspect`, `/oauth2/revoke` and `/oauth2/jwks`: every expired access token presented to
  userinfo would log a line, and those endpoints have no grant type or form to speak of.
- **Audit events for refusals.** The token endpoint is reachable without authentication; anyone
  could fill `audit_events`. sign-in-statistics' sign-in events cover the browser sign-in, not the
  token endpoint, and stay so.
- **Logging the submitted `client_id` when no client matches**, or any other request value (`code`,
  `redirect_uri`, `scope`, an unknown `grant_type`). Caller-controlled text, and people paste
  secrets into the wrong field. The slug of a resolved client is the client's own configured id.
- **A counter or rate limit on refusals.** No metrics endpoint exists (`docs/admin/operations.md`);
  the access line's 400/401 stream is what fail2ban-like tools read.

### 7. `revoke` learns what it revokes, and logs it; `reused` folds in

```go
// backend/internal/oidc/token.go
// revoke deletes sign-in g, which client c presented, and returns answer; it logs why.
func (s *Service) revoke(ctx context.Context, c directory.Client, g grant, answer error) error {
    s.log.WarnContext(ctx, "sign-in revoked", "reason", reason(answer), "presented_by", c.Slug, "user_id", g.UserID)
    if err := s.deleteGrant(ctx, g.ID); err != nil {
        return err
    }
    return answer
}

// reason is the logged reason of a refusal: a protocol error's fixed description, else the
// error's text (ErrAdminSignIn's fixed sentence).
func reason(err error) string {
    var pe *protoError
    if errors.As(err, &pe) {
        return pe.desc
    }
    return err.Error()
}
```

- All seven callers change from `s.revoke(ctx, g.ID, …)` to `s.revoke(ctx, c, g, …)`: `token.go:119,
  126, 147, 196` and `admin.go:44, 51, 66`. `c` and `g` are in scope at each (in `AdminSignIn`, `c`
  is the built-in `idp-admin` client).
- **`presented_by`, not `client_id`.** At `token.go:116-119` a sign-in is revoked *because*
  `g.ClientID != c.ID`: the client presenting the code is not the one it was issued to. The presenter
  is the useful fact; `user_id` identifies whose sign-in ended. The grant's own client is one query
  away by user and time, and is the same as the presenter on every other path.
- **The line is written before the delete**, so a revocation whose delete fails still leaves a
  trace (followed by `request failed` for the 500).
- **`reused` is removed**; its two callers (`token.go:176, 209`) call
  `s.revoke(ctx, c, g, invalidGrant("refresh token already used"))`. The message `refresh token
  reused, sign-in revoked` thereby becomes `sign-in revoked reason="refresh token already used"`.
  `docs/admin/operations.md:198` changes in the same change, and the "Upgrade notes" table gets a row,
  because an operator may alert on the old text.
- **Warn for every revocation, also the routine ones.** Two of the seven paths are not suspicious:
  `token.go:126` and `:196` revoke because the user lost access or, for a sign-in without
  `offline_access`, because its idp session ended (an idle timeout, a sign-out elsewhere). A relying
  party that refreshes after the session timed out produces `sign-in revoked reason="the sign-in has
  ended"` at warn. The reasons tell the cases apart, so the docs (operations.md alert table, upgrade
  note) say which reasons point at a leaked code or token (`the code is invalid, expired or already
  used`, `the code is already used`, `refresh token already used`) and that an alert replacing the old
  `refresh token reused, sign-in revoked` one should match `reason="refresh token already used"`.
  Rejected: a level per reason (an extra parameter on all seven calls, or a string comparison on the
  reason inside `revoke`), because the reason field already carries the distinction and the approved
  recommendation fixed warn.
- The admin paths all log `reason="the admin sign-in was refused"`: `ErrAdminSignIn` is one error
  for every refusal by design (its comment, `admin.go:14-16`), and `presented_by=idp-admin` with the `request_id` tells
  enough. Distinct admin reasons would need distinct errors for one log field.

Example, a code replayed by a second client:

```text
level=INFO msg="token request refused" error=invalid_grant reason="the code is invalid, expired or already used" grant_type=authorization_code client_id=grafana request_id=Q2…
level=WARN msg="sign-in revoked" reason="the code is invalid, expired or already used" presented_by=grafana user_id=4c1e… request_id=Q2…
```

Rejected:

- **Keeping the old message for the reuse path** next to the new one. Two messages for one kind of
  event; the docs row is cheaper to change than every alert would be to write twice.
- **Logging in each caller.** Seven sites, and the eighth would forget it.

### 8. Tests: the bare minimum (owner's test policy of 2026-12-05)

- `internal/server`: a handler mounted through `New` logs `ErrorContext(r.Context(), "request
  failed")` with the `Handler`-wrapped logger; the line carries the same `request_id` as the access
  line. Existing tests that look for `request_id=` on the access line keep passing because their
  logger is wrapped (Decision 1).
- `internal/server`: `accessLog` served directly with a request whose context is already cancelled
  and a handler that writes nothing logs `status=499`; the same with a handler that only `Write`s a
  body logs `status=200`.
- `internal/oidc`: `POST /oauth2/token` for client `wiki` with a wrong `client_secret` and a `code`
  logs `token request refused` with `error=invalid_client client_id=wiki`, and the log contains
  neither the submitted secret nor the code; the same request with an unknown `client_id` logs a line
  without that id.

No test for the 500 page's reference sentence (cosmetic), for `method`, or for `sign-in revoked`
(no request value in it).

## Risks / Trade-offs

- **An adopted `X-Request-Id` now appears on every line and on the 500 page.** It is limited to 64
  characters from `A-Z a-z 0-9 . _ -` before it is adopted, so it cannot break a text-format line,
  and `html/template` escapes it on the page. Risk: none new.
- **Log volume.** At most two more lines per refused token request (one per refusal, one per
  revocation). A client hammering with a wrong secret was already one access line per request; it
  becomes two.
- **An alert on `refresh token reused, sign-in revoked` goes quiet** after the upgrade. Mitigated by
  the upgrade note, which gives the equivalent filter (`msg="sign-in revoked"` with
  `reason="refresh token already used"`). An alert on the bare new message would be noisier than the
  old one: it also fires for routine ends (`the sign-in has ended`, `no access`; Decision 7).
- **Unauthenticated callers can produce warn lines.** Anyone may post a wrong secret for an existing
  client id and so write `token request refused error=invalid_client client_id=<that client>` at warn.
  The line holds only the client's own configured slug, which the caller already knew; the cost is one
  more line per request that already wrote an access line, and the token endpoint's 64 KiB form limit
  bounds each request. No new oracle: nothing in the response changes.
- **499 depends on `net/http` noticing the closed connection.** For HTTP/1.1 behind Traefik that is
  when Traefik closes its upstream connection because the browser left; if the proxy keeps the
  upstream request alive, the idp never learns and logs what it wrote. That is the honest answer, not
  a mislabel.

## Migration Plan

None. No schema or setting change, nothing differs between SQLite, PostgreSQL and MariaDB. Deploy as
usual; adjust alerts on the renamed message.

## Open Questions

None. Choices left open by the owner's decisions, taken here as the most compact option: the
reference is appended to the notice sentence (Decision 4, not a template field); `refused` is a small
helper next to `handleToken` (Decision 6), and the supported grant types become one package variable
shared with `token`; `revoke` logs before deleting (Decision 7). Added in review: the three in-request
call sites that logged without the context switch to `…Context` (Decision 1); the reference carries no
full stop after the id (Decision 4); 499 is defined by the closed connection, not by who closed it
(Decision 5); `sign-in revoked` stays at warn for every reason, and the docs name the reasons that
matter for alerting (Decision 7).
