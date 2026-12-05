## Why

The backend review of 2026-12-05 (`findings/performance-visibility.html`, finding **V1**) found that
PicoIDP leaves almost no trace of what happens at its sign-in pages. A wrong password, a refusal by
the throttle, a wrong second-factor code: each becomes a page for the browser and nothing else. The
**throttle** is the in-memory counter that, after five failures of one key (an account name as typed,
a client address, a user's second-factor count, …), answers further attempts on that key with
**429 Too Many Requests** until a growing delay has passed (authentication spec, "Sign-in throttle").
It keeps no record either.

What the review saw, as a worked example. Credential stuffing at 3 a.m. leaves this in the log, a few
thousand times:

```json
{"msg":"request","method":"POST","path":"/login","status":401,"duration":181200000,"request_id":"…"}
{"msg":"request","method":"POST","path":"/login","status":429,"duration":310000,"request_id":"…"}
```

Nobody can tell from that whether it is one address or ten thousand, one account or all of them, or
whether any attempt succeeded (a success is a `303`, like every other redirect). A user who phones in
"I am locked out" cannot be helped: no line says which key hit its cap. The **audit trail** — the
`audit_events` table, one row per recorded action with time, actor, action, target and a JSON detail,
shown in the admin app under `/admin/audit` — records directory writes and credential changes
(`user.password.set`, `user.mfa.*`), not sign-ins.

The verifier of V1 noted that "sign-ins are not audited" was a decision recorded earlier
(`openspec/changes/archive/2026-12-03-oidc/design.md`, "Auditing sign-ins and token issues";
`…/2026-12-03-mfa/design.md`, "Auditing sign-ins"). On 2026-12-05 the owner **reversed** it and
decided what replaces it:

- failed sign-ins, throttle refusals, second-factor failures, email-verification code failures and
  password-reset requests become audit events, attributed to the user when the entered name resolves
  to one, never recording the entered text of an unknown name, nor any code, password, token or link;
- audit events and the access-log line carry the **client address** (the browser's IP address as the
  idp resolves it behind trusted proxies), governed by a new setting `IDP_AUDIT_CLIENT_ADDRESS`;
- hourly counters per event kind and outcome, in one small table, summed across instances, kept 13
  months — the **statistics**;
- instance administrators see a card with the last 24 hours on the admin app's Overview, opening a
  larger view; nobody else sees any of it.

The owner's brief said "alongside the successes already audited". Checking the code: no success is
audited today (a successful sign-in leaves only its `sessions` row, which disappears when the session
ends). This change therefore also records the completed sign-in, so that the trail shows a failure
next to the success that ended it (design Decision 2).

## What Changes

- **Sign-in events in the audit trail** (new actions, design Decision 2):
  - `signin.success` — a sign-in completed and a session was created, any method (password,
    password plus second factor, passkey, after the email verification step, after sign-up).
  - `signin.failure` — a password, passkey, second-factor or email-code check failed. The detail
    names the step and, for the password step, the reason (`unknown`, `password`, `inactive`,
    `awaiting_approval`).
  - `signin.throttled` — a request refused with 429. Only the **first** refusal of a throttle key
    since that key's last admitted attempt is recorded, so a flood of 429s cannot flood the table
    (Decision 4); the detail says whether the account (`"by": "account"`) or only the client address
    was cooling down. Every refusal is counted in the statistics.
  - Only attempts the throttle admitted are recorded or counted: input refused before the throttle
    is asked (an empty email code, an expired pending sign-in) records nothing, so it cannot be used
    to fill the table either (Decision 2).
  - `user.password.reset.request` — already recorded when an administrator sends a reset; now also
    for every self-service request at `/password/forgot`, with `{"via": "forgot"}`.
  - Target: the user when the entered name, the pending sign-in or the passkey resolves to one; **no
    target** otherwise. Actor: the user for a completed sign-in and for a signed-in user's own
    request; otherwise a new **anonymous** actor, distinguishable from `system` and from any user.
- **Client address on records**: a new column `audit_events.client_addr`, and a `client` attribute
  on the `request` access-log line. New setting **`IDP_AUDIT_CLIENT_ADDRESS`** = `full` (default) |
  `truncated` (IPv4 to its /24, IPv6 to its /48, e.g. `203.0.113.0/24`) | `none`. Every audit event
  recorded during a request carries it, not only sign-in events: an administrator's change is
  recorded with the address it came from, too. The throttle and the user's own session overview
  keep using the full address in memory and in `sessions.ip`, as today.
- **Statistics**: a new table `event_counts (hour, metric, action, count)`. `metric` is the step
  (`signin`, `password`, `passkey`, `second_factor`, `email_code`, `password_reset`, `signup`,
  `signup_confirm`, `password_change`), `action` the outcome (`success`, `failure`, `throttled`,
  `requested`). Counts are gathered in memory and added to the hour's row once a minute and at
  shutdown with an atomic upsert (`count = count + n`), so several instances add up and a restart
  keeps them (Decision 5). Rows older than 13 months are deleted by the existing hourly purge. A
  failing write is logged and retried; it never fails a sign-in.
- **Admin API**: `GET /api/statistics?bucket=hour|day&from=…&to=…` returns one zero-filled series per
  metric and action, in hourly buckets for at most 8 days or daily (UTC) buckets for at most 400 days.
  Only a caller holding `admin` recursively on the root folder may read it — the same rule that today
  admits the whole directory's audit trail (`GET /api/audit` without an object); everyone else gets
  403. `GET /api/audit` lists events without a target, and returns `client_addr` only to that same
  kind of caller.
- **Admin app**: the Overview shows instance administrators a "Sign-ins" card: the last 24 hours'
  successful sign-ins, failed sign-ins, second-factor failures and throttle refusals as figures, and a
  small hourly line chart. Its corner link opens a new page `/admin/statistics` with a period choice
  (24 hours, 7 days, 30 days, 13 months), a larger chart and the totals of every counted series. The
  chart is a few lines of inline SVG; no charting library. The audit log names the new actions in
  words, shows "—" for an event without a target, and shows the client address in an event's
  detail.
- **Docs**: configuration (the new setting; the trusted-proxies text no longer says the address is
  used only for throttling), operations (access-log line, statistics, purge), security (client
  addresses are personal data; what each mode stores), audit log and admin app pages.

**BREAKING** (small): the access-log line gains a `client` attribute by default; log pipelines that
parse the line strictly need to accept it. Operators who must not keep client addresses set
`IDP_AUDIT_CLIENT_ADDRESS=none` (or `truncated`) before upgrading.

## Capabilities

### New Capabilities

- `statistics`: counting sign-in events per hour, step and outcome in the database, adding up across
  instances, surviving restarts, kept 13 months.

### Modified Capabilities

- `platform`: "Request logging" (the client address on the access line); new "Recorded client
  address" (the setting and its three forms).
- `directory`: "Audit trail" — the client address on every event, the anonymous actor and events
  without a target.
- `authentication`: new "Sign-in events audited".
- `admin-api`: "Operation permissions" (reading the statistics), "Audit listing" (events without a
  target, the client address for instance administrators only); new "Sign-in statistics over the
  API".
- `admin-ui`: "Overview" (the card), "Audit log in the app" (the new events, no target, the client
  address), "Dates in the browser's time zone" (daily statistics are UTC days, labelled so); new
  "Sign-in statistics".

## Impact

- Migration `backend/migrations/{sqlite,postgres,mysql}/00019_sign_in_statistics.sql`: table
  `event_counts`; `audit_events.client_addr` (nullable); `audit_events.target_id` and `target_kind`
  nullable (SQLite rebuilds the table, as `00011_flat_memberships.sql` does for `memberships`).
- New leaf package `backend/internal/clientaddr` (the mode, its forms, the request-context value).
- New package `backend/internal/stats` (in-memory gathering, flush, purge, bucketed read).
- `backend/internal/config/config.go` (`IDP_AUDIT_CLIENT_ADDRESS`), `cmd/idp/main.go` (wiring, the
  flush loop), `internal/server/server.go` (resolve the address once, put it in the context, log it),
  `internal/directory/` (`record` writes the address, `Anonymous` actor, nullable target in
  `AuditEvent`), `internal/auth/` (`throttle.go` first-refusal flag; `service.go`, `pending.go`,
  `passkeys.go`, `verify.go`, `resets.go`, `signup.go` record and count; `purge.go` deletes old
  counts), `internal/web/` (`admin.go` route, new `admin_stats.go`, `admin_objects.go` audit listing,
  `web.go` exposes the address resolver, `pages.go` passes the request context to `RequestReset`).
- `frontend/projects/admin/src/app/`: `admin-api.ts`, `overview.ts`, new `stats-card.ts`,
  `stats-page.ts`, `line-chart.ts`, `app.routes.ts`, `audit-list.ts`, specs.
- Docs: `docs/admin/configuration.md`, `operations.md`, `security.md`, `troubleshooting.md`;
  `docs/users/audit-log.md`, `admin-app.md`.
- One new table, two changed columns and one new column, one new endpoint, one new setting, one new
  admin-app page. No new dependency (no Prometheus, no chart library).
- Personal data: client addresses are now stored in `audit_events` and written to the log, unless the
  setting says otherwise. The audit trail now grows with sign-in traffic (one row per completed or
  failed sign-in); it is still never pruned (Risks in design.md).
