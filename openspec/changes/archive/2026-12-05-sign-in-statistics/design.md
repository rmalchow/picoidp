## Context

### What a sign-in leaves behind today

A sign-in at PicoIDP is a short chain of **steps**, each a separate HTTP request answered by a
server-rendered page:

| Step | Route | Code | Fails with |
|---|---|---|---|
| password | `POST /login` | `auth.Service.Login` (`backend/internal/auth/service.go`) | `ErrBadCredentials` → 401, or `ErrAwaitingApproval` → 403 |
| passkey alone ("passwordless") | `POST /login/passkey` | `PasskeyLogin` (`passkeys.go`) | `ErrWrongCode` → 401 |
| second factor | `POST /login/mfa` | `SecondFactor` (`pending.go`) | `ErrWrongCode` → 401 |
| email verification code | `POST /login/email` | `VerifyCode` (`verify.go`) | `ErrWrongCode` → 401 |
| self-service reset request | `POST /password/forgot` | `RequestReset` (`resets.go`) | never fails visibly |

Every step first asks the **throttle** (`backend/internal/auth/throttle.go`, `Throttle.Attempt`). The
throttle is a map in memory from a **key** to a counter. Keys look like `login:alice` (an account name
as typed, folded to lower case), `203.0.113.7` (a client address; an IPv6 address by its /64),
`mfa:<user id>` (a user's second-factor count), `mfa:email:<user id>`, `forgot:203.0.113.7`,
`signup:…`, `signup-verify:<token id>`, `user:<user id>` (a password change). After five failures on
a key, the next attempt is refused with **429** until a delay has passed: one second, doubling, up to a
cap. The refusal is `*auth.ThrottledError`; `web` renders it (`h.throttled`).

None of these outcomes is logged or stored. The finding's verifier counted 72 log call sites and 35
audit actions; no sign-in outcome is among them. The only trace is the **access-log line**
(`accessLog` in `backend/internal/server/server.go`):

```json
{"time":"2026-12-05T03:12:03.512Z","level":"INFO","msg":"request","method":"POST","path":"/login","status":401,"duration":182400000,"request_id":"3KQ4N7ZB2X6PL5TMWQ8RVD2HAY"}
```

— no client address, no account. A success leaves a row in `sessions` (with `ip`, `user_agent`,
`amr`) until that session ends; that is the only success record.

### The audit trail today

`audit_events` (`backend/migrations/*/00002_directory.sql`):

| column | today |
|---|---|
| `id`, `occurred_at` | UUIDv7, UTC time |
| `actor_id`, `actor_name` | the acting user; `actor_id` NULL and name `system` for the system (`directory.System`) |
| `action` | e.g. `user.password.set`, `acl.grant`, `membership.expire` |
| `target_id`, `target_kind` | **NOT NULL**: every event has a target object |
| `related_id` | a second object, e.g. the member of a membership |
| `detail` | JSON, never secrets |

Events are written by `directory.Service.record` (and its exported wrapper `Record`, which `auth` and
`access` call inside their own transactions). Three places build an `Actor`: `actorOf(u)` in
`internal/auth/service.go`, `me.actor()` in `internal/web/me.go`, `adm.actor()` in
`internal/web/admin.go`. The admin API lists events at `GET /api/audit` (`h.audit` in
`internal/web/admin_objects.go`); without `object=` it lists the whole directory's trail and requires
`access.CanRecursively(caller, admin, root folder)`.

### Who is an "instance administrator"

The owner asked that the statistics be readable "only by instance administrators", defined through the
existing ACL model. The ACL model (access-control spec) has no special role; it has entries granting a
**permission** (`read` … `admin`) on an object, optionally **recursively** for a folder and everything
below it. Exactly one rule in the specs already means "administers the whole installation":

> List the audit trail of the whole directory — `admin` held recursively on the root folder
> (admin-api spec, "Operation permissions").

The bootstrap creates exactly that (`admins` holds `admin` recursively on `/`), and the admin app
already mirrors it as `holdsWholeDirectory` (`frontend/projects/admin/src/app/rules.ts`) to offer the
whole audit log. This change uses the same rule for everything "instance administrator" means here
(Decision 9). A worked example with the seed users:

| caller | entries | whole audit log | statistics |
|---|---|---|---|
| `admin` (member of `admins`) | `admin` recursive on `/` | yes | yes |
| `walter` | `read` recursive on `/` | no | no |
| `carol` | `credentials` recursive on `staff/engineering` | no | no |

### The reference this is modelled on

The owner pointed at the archived `statistics` change of the work project's sso service (read-only;
nothing copied). What carries over, as ideas: one table keyed by hour, metric and action; an atomic
"add to this hour's row" so several instances add up; a 13-month retention; a read endpoint returning
zero-filled arrays in hourly (≤ 8 days) or daily (≤ 400 days) buckets; a card with a few figures and a
sparkline that opens a larger view. What does not carry over: sso also had Prometheus counters to keep
in step (PicoIDP has none and gets none), "snapshot" rows for current values (nothing here needs them),
and a modal lightbox component (the admin app has no such component; Decision 11).

## Goals / Non-Goals

**Goals**

- Every failed sign-in step, every self-service reset request and the start of every throttling
  episode is in the audit trail, attributed to the user where the input resolves to one.
- Completed sign-ins are in the audit trail too (the owner's brief assumed they already were).
- The client address is on the access-log line and on audit events, in the form the operator chose.
- Hourly counts per step and outcome, in the database, readable by instance administrators through the
  API and as a card plus a larger view in the admin app.
- Nothing of it can fail or slow down a sign-in noticeably, and nothing of it reveals to a visitor
  whether an account exists.

**Non-goals**

- **Metrics endpoints.** No `/metrics`, no Prometheus, OpenTelemetry or chart library (owner; the
  compactness rule; finding V8 agrees).
- **Extra log lines per sign-in decision.** Finding V1 suggested `slog` lines ("sign-in failed",
  "sign-in throttled"). With the client address on the access line, `POST /login 401 client=…` already
  serves log-based tools (fail2ban, a SIEM); the attribution to an account is in the audit trail.
  Rejected as a second record of the same fact.
- **Retention of the audit trail.** It is still never pruned (V8). It now grows with sign-ins; see
  Risks.
- **Token endpoint refusals** (finding V3) and error-line request ids (V2): other findings, other
  changes.
- **Changing the address the throttle keys on or the session overview shows.** `IDP_AUDIT_CLIENT_ADDRESS`
  governs what is *recorded* (log and audit); the throttle needs the real address in memory, and
  `sessions.ip` is shown only to the user it belongs to (profile spec, "Own sessions").
- **Per-folder statistics for delegated administrators.** Counts carry no user, so they cannot be split
  by folder; delegates see their users' events in each user's Audit section instead.

## Decisions

### 1. The client address: resolved once, put in the request context, formatted once

Today `web` resolves the client address (`clientIP.of` in `internal/web/clientip.go`, honouring
`IDP_TRUSTED_PROXIES`) where it needs it: `h.client(r)` builds `auth.Client{Addr, UserAgent}`. The
access log sits *outside* `web`, in `server`, so it cannot see that value: context values flow inward,
not back out.

The chosen shape:

```
requestID → clientAddr → accessLog → byHost → mux (web, oidc)
              │
              └─ addr := resolve(r)                       // web's clientIP.of, handed to server.New
                 rec  := mode.Format(addr)                 // "" | "203.0.113.7" | "203.0.113.0/24"
                 ctx  := clientaddr.With(r.Context(), rec)
```

- A new leaf package **`internal/clientaddr`** (no imports from the project) holds:
  `type Mode` (`full`, `truncated`, `none`), `ParseMode(string) (Mode, error)`,
  `(Mode) Format(netip.Addr) string`, and `With(ctx, string)` / `From(ctx) string`. Being a leaf, both
  `server` (access log) and `directory` (audit rows) can import it without either importing the other.
- `server.New` gains two arguments: `clientAddr func(*http.Request) netip.Addr` (main passes
  `pages.ClientAddr`, a method value of `web`'s resolver) and the `clientaddr.Mode` from config. Its new
  middleware stores the **recorded form** — already truncated or empty — in the context. Nothing
  downstream needs to know the mode.
- `accessLog` adds `"client", clientaddr.From(ctx)` when non-empty; with `none` the attribute is absent.
- `directory.record` sets `AuditEvent.ClientAddr` from `clientaddr.From(tx.Statement.Context)`. Every
  transaction that records an event is opened with `s.db.WithContext(ctx)` from the request's context,
  so the value is there without passing it through every call. Events of the system (bootstrap, purges)
  run on contexts without it and record NULL.
- Work a request starts in the background (`RequestReset`'s job in `s.mailer.Go`) gets a new context:
  `Mailer.Go` hands every job `context.Background()` (`backend/internal/mail/mail.go`). `auth` reads the
  recorded form while still in the request and puts it into the job's context inside the closure:
  `rec := clientaddr.From(ctx)` before `s.mailer.Go(func(jobCtx context.Context) { jobCtx =
  clientaddr.With(jobCtx, rec); … })`. Today `RequestReset(login, client)` takes **no context at all**,
  so it gains one: `RequestReset(ctx, login, client)`, and `web/pages.go` passes `r.Context()`. (Found
  in review; without it the self-service request would be the one sign-in event without an address.)
- `web` keeps calling `h.ip.of(r)` for `auth.Client.Addr` (the full address the throttle and
  `sessions.ip` use). Resolving twice is a few string operations per request.

**The three forms**, worked for two addresses:

| `IDP_AUDIT_CLIENT_ADDRESS` | from `203.0.113.7` | from `2001:db8:1:2::7` | from `::ffff:203.0.113.7` |
|---|---|---|---|
| `full` (default) | `203.0.113.7` | `2001:db8:1:2::7` | `203.0.113.7` (unmapped) |
| `truncated` | `203.0.113.0/24` | `2001:db8:1::/48` | `203.0.113.0/24` |
| `none` | — | — | — |

`truncated` uses /24 and /48 (owner's decision) — deliberately coarser than the throttle's IPv6 /64, so
a recorded value cannot be mapped back to a single home connection.

Rejected:

- **An `Addr` field on `directory.Actor`**, filled where actors are built. Explicit, but `actorOf(u)` is
  called inside a dozen `auth` functions that have no `Client` (TOTP and passkey changes, recovery codes,
  password writes, email verification); each would need a new parameter. The context already carries
  the request id for logging in the same way (`server.RequestID`).
- **Moving `clientIP` itself into `clientaddr`** and having `web` read the full address from the
  context: saves the second resolution, but `web`'s handler tests call handlers without `server`'s
  middleware and would all need the context set up. Not worth it.
- **Recording the full address and truncating when reading.** Then `truncated` and `none` would protect
  nothing in a backup or a database dump; the setting must decide what is stored.
- **Applying the setting to `sessions.ip` too.** Out of the owner's scope ("audit events and the access
  log line"); the session overview is the user's own data, shown only to them, and deleted with the
  session.
- **A hash of the address** as a fourth mode: an IPv4 hash is reversible by trying all 2³² addresses.

### 2. Which events, with which target, actor and detail

| action | when | target | actor | detail |
|---|---|---|---|---|
| `signin.success` | a session was created by `completeLogin` (any method, also after the email step and after sign-up) | the user | the user | `{"amr": "pwd otp mfa"}` |
| `signin.failure` | password step failed (`Login`) | the user if the name resolved, else none | anonymous | `{"step": "password", "reason": "unknown" \| "password" \| "inactive" \| "awaiting_approval"}` |
| `signin.failure` | passkey sign-in failed (`PasskeyLogin`) | the user if the answer named an active user, else none | anonymous | `{"step": "passkey"}` |
| `signin.failure` | wrong second factor (`SecondFactor`) | the pending user | anonymous | `{"step": "second_factor", "factor": "totp" \| "recovery" \| "passkey"}` |
| `signin.failure` | wrong email code (`VerifyCode`) | the pending user | anonymous | `{"step": "email_code"}` |
| `signin.throttled` | first refusal of a key (Decision 4) | see Decision 4 | anonymous, or the user for `password_change` | `{"step": …, "by": "account" \| "address", "retry_after": 8}` (seconds) |
| `user.password.reset.request` | `/password/forgot` admitted | the user if the name resolved, else none | anonymous | `{"via": "forgot"}` |

Worked example: an attacker tries `alice` with three passwords, then `hunter2` (a password typed into
the name field), from `203.0.113.7`; then alice herself signs in with password and TOTP:

| time | actor | action | target | detail | client_addr |
|---|---|---|---|---|---|
| 03:12:01 | anonymous | `signin.failure` | alice | `{"step":"password","reason":"password"}` | 203.0.113.7 |
| 03:12:02 | anonymous | `signin.failure` | alice | `{"step":"password","reason":"password"}` | 203.0.113.7 |
| 03:12:04 | anonymous | `signin.failure` | alice | `{"step":"password","reason":"password"}` | 203.0.113.7 |
| 03:12:05 | anonymous | `signin.failure` | — | `{"step":"password","reason":"unknown"}` | 203.0.113.7 |
| 08:40:10 | alice | `signin.success` | alice | `{"amr":"pwd otp mfa"}` | 198.51.100.20 |

`hunter2` appears nowhere: for an unknown name, nothing of the input is stored (owner). The same holds
for an over-long or empty name (`Login` blanks it before the lookup).

Details:

- **Reasons are recorded, though the page hides them.** The sign-in spec requires every failure to
  *look* the same to the visitor; the audit trail is read by administrators, for whom "inactive"
  (right password, disabled account) or "awaiting_approval" is exactly the helpdesk answer. The reason
  order follows `Login`: no user → `unknown`; password wrong or none set → `password`; disabled or
  expired → `inactive`; awaiting approval with the right password → `awaiting_approval`.
- **The anonymous actor.** A failed attempt "on alice" is not alice acting; naming her as actor would
  read as "alice typed a wrong password". `directory.Anonymous = Actor{Name: "anonymous", …}` is
  stored with `actor_id` NULL like `system`, and told apart by name: a user called `anonymous` or
  `system` always has an `actor_id`, so there is no confusion. The admin API returns it as
  `{"id": null, "name": "anonymous"}`, as it returns the system today.
- **The success is in the session's transaction.** `completeLogin` already creates the session in one
  transaction; the `signin.success` row joins it, as `user.password.set` joins the password write. A
  session never exists without its event, nor the reverse.
- **Failures are best-effort.** A failure event is written in its own short transaction after the
  check; if it cannot be written, the error is logged (`audit event not recorded`, with step, never
  input) and the 401 or 429 is answered as before. Turning a 401 into a 500 because the audit insert
  failed would tell the visitor nothing useful and the operator nothing new.
- **`user.password.reset.request` is reused** for the self-service request: the admin app already says
  "Password reset requested" for it. The administrator's request keeps its detail (`username`) and gets
  no `via`; the self-service one has `{"via": "forgot"}`. It is recorded inside the background job,
  after the lookup that is already there, so the page's answer and its timing do not depend on whether
  the name exists (authentication spec, "Password reset").
- **Throttle refusals of sign-up, sign-up confirmation and password change** are recorded and counted by
  the same rule as the sign-in steps. The owner named "throttle refusals (429)" without restricting
  them, and one wrapper around `Throttle.Attempt` (Decision 4) treats them all alike. Sign-up keys hold
  an email address typed for a new account; it is never resolved or recorded, so those events have no
  target.

- **Only attempts the throttle admitted are recorded or counted.** A few rejections happen *before*
  `Throttle.Attempt` is asked, and cost the visitor nothing: `VerifyCode` answers an empty code with
  `ErrWrongCode` before the throttle; `SecondFactor` and `VerifyCode` first open the sealed pending
  sign-in (`openPending`, `openVerify`) and answer an expired or forged one with `ErrPendingInvalid`;
  `CompleteSignUp` answers an unusable link before its throttle. If any of these wrote an audit row, a
  script posting `code=` to `/login/email` in a loop would insert rows at request rate, unthrottled —
  the very flood Decision 4 guards against for 429s. So the rule is: no `Attempt`, no event and no
  count. A code that is too long (`maxCode`) is refused *after* the throttle and is therefore an
  ordinary, recorded failure. (Found in review.)
- **A failure's target is a claim, not proof.** Anyone can type `alice` into the name field, and a
  passkey answer carries a user handle (the user's id, which relying parties see as `sub`) before its
  signature is checked. A `signin.failure` targeting alice therefore means "an attempt naming alice
  failed", never "alice's credential was used". This is no new power: typing her name already does it.
  `docs/users/audit-log.md` says so, so that a helpdesk does not read a burst of failures as proof
  that alice herself is confused.
- **Which outcome a correct password of an unusual account counts as.** `Login` clears the throttle
  for a correct password of a user awaiting approval (sign-in spec) but answers 403. For the trail and
  the counts it is a **failure** (`reason: awaiting_approval`, `password/failure`), like a correct
  password of a disabled user (`reason: inactive`): `password/success` means "the password step let
  the visitor continue", so the card's "Failed" figure includes everyone who did not get in.

Not covered, on purpose:

- **A wrong password at sign-up confirmation** (`CompleteSignUp`, `SignUpWrongPassword`). No account
  exists yet, so there is nobody to attribute it to and it is not a sign-in; the confirmation is
  throttled per link and address, and its 429s are counted and recorded (`signup_confirm`). Recording
  the wrong password too would add a `signup_confirm/failure` series nobody asked for.
- **A wrong current password in a password change** (`ChangePassword`, `/api/me/password`). The
  caller is already signed in; the owner's list is about getting in. Its 429s are counted and
  recorded (`password_change/throttled`, actor the user), which is what shows a stolen session being
  used to guess the password. Adding the failure is a one-line follow-up if the owner wants it.
- **A reset or verification link that does not work** (`ResetPassword`, `VerifyLink`): a link is a
  256-bit token, not something guessed; an unusable one already gets its own page.

Rejected:

- **Not auditing successes** (taking the brief's "already audited" literally). A trail of failures
  without the success that followed cannot answer "was the account taken over?". One row per sign-in is
  the cheapest piece of this change.
- **Naming the target user as actor** for failures: misleading, see above.
- **Recording a hash of the unknown name**, to group attempts: a hash of `hunter2` is a password hash
  without salt or cost; the owner said the text is not recorded, and a hash of it is the text.
- **One action per step** (`signin.password.failure`, `signin.mfa.failure`, …): more vocabulary in the
  admin app for the same information; the step is in the detail.

### 3. Events without a target: `target_id` becomes nullable

An unknown name has no object to point at. The column `audit_events.target_id` is `NOT NULL`.

Chosen: `target_id` and `target_kind` become nullable (migration 00019). In `AuditEvent`,
`TargetID` becomes `*uuid.UUID` and `TargetKind` `*string`. `Record` keeps its `target uuid.UUID`
parameter and stores NULL for both when it is `uuid.Nil`, so the existing call sites do not change. The admin API returns `"target": null`; the object-scoped listing
(`?object=`) never matches such an event because its query is `target_id = ? OR related_id = ?`.

On SQLite a `NOT NULL` cannot be dropped in place: the table is rebuilt (create `audit_events_new`,
copy, drop, rename, re-create the three indexes), as `00011_flat_memberships.sql` rebuilt
`memberships`. PostgreSQL: `ALTER TABLE audit_events ALTER COLUMN target_id DROP NOT NULL`. MariaDB:
`ALTER TABLE audit_events MODIFY target_id CHAR(36) NULL` (re-runnable).

Rejected:

- **The nil UUID `00000000-…-000000000000` as "no target"**, with no schema change to the column: a
  value that looks like an id and names nothing; every reader of the table, every future query joining
  on `target_id`, would have to know the convention. The migration is needed anyway for `client_addr`.
- **Targeting the root folder** (as `theme.update` does for the default theme): every unknown-name
  failure would land in the root folder's Audit section, visible to everyone holding `read` on `/`
  (walter), and drown the settings changes there.
- **No event for an unknown name**, only a count: the owner decided they are recorded; and recording
  for known names only would make known-name failures do one more write than unknown-name ones, a
  timing difference the sign-in spec forbids. Now both write one row.

### 4. Throttle refusals: every one counted, the first of each episode recorded

A flood of 429s is exactly the situation the trail must survive. A refusal is cheap by design (no
Argon2, no database read); writing an audit row per refusal would make it as expensive as a real
attempt and let an attacker fill the table at request rate.

Chosen: the throttle's `counter` gets one more field, `reported bool`. `Attempt` returns
`(retryAfter time.Duration, first bool)`: `first` is true when the refusal hits a key whose `reported`
is false, and sets it; admitting an attempt on the key clears it. Since an attempt is admitted at most
once per delay, there is **at most one recorded refusal per admitted attempt per key**. Worked
example, key `login:alice`:

| time | request | throttle | recorded |
|---|---|---|---|
| 03:12:00–04 | five wrong passwords | admitted, `n` 1…5 | 5 × `signin.failure` |
| 03:12:04.3 | sixth | refused, wait 1 s, `first` | `signin.throttled` `{"step":"password","by":"account","retry_after":1}` |
| 03:12:04.5–05 | 40 more | refused | — (counted 40 ×) |
| 03:12:05.1 | next | admitted (`n` 6), `reported` cleared | `signin.failure` |
| 03:12:05.2 | next | refused, wait 2 s, `first` | `signin.throttled` |

**Two keys refuse together.** Most steps ask the throttle about two keys at once — `Login` about
`login:alice` *and* `203.0.113.7` — and `Attempt` refuses when either key is still waiting. The rule
for `first`, worked on that pair:

| situation | refusing keys | reported before | `first` | event detail `by` |
|---|---|---|---|---|
| alice's name hit five failures, the address did not | `login:alice` | no | yes | `account` |
| next refusal, same delay | `login:alice` | yes | no | — |
| a script from `203.0.113.7` cycles through names | `203.0.113.7` | no | yes | `address` |
| …then types `bob` | `203.0.113.7` | yes | no | — |
| both waiting, only the address reported | both | address yes, account no | yes | `account` |

`first` is true when **any** refusing key was not yet reported; every refusing key is then marked
reported. The detail gains `"by": "account"` when the account key (the name, the user's second-factor
or email-code count, the password change's user, the sign-up's email or link) is among the refusing
keys, else `"by": "address"`. That one word is the helpdesk's answer: "your account name is cooling
down" versus "your office's address is". The target is still the user the input names, also when only
the address refused: the refused request was an attempt naming that user. (Found in review: the first
draft spoke of "a key's" flag, but a refusal has up to two keys.)

A new method `s.admit(ctx, step, acct, addr string, client Client, subject func() *directory.User)`
wraps every `s.throttle.Attempt` call in `auth` (eight call sites today: `Login`, `ChangePassword`, `PasskeyLogin`, `SecondFactor`, `VerifyCode`, `RequestReset`, `RequestSignUp`, `CompleteSignUp`). On refusal it adds one to the
counts (`step`/`throttled`) and, when `first`, records the event; `subject` is asked only then:

- for `password` and `password_reset`: `UserByLogin(login)` — the one extra read, made only for the
  first refusal of an episode, and the same for known and unknown names (one lookup either way);
- for `second_factor`, `email_code`: the pending user, already known;
- for `password_change`: the signed-in user (also the actor);
- for `passkey`, `signup`, `signup_confirm`: none.

(`password_reset` first had none. The authentication delta says an event targets the user "when the
entered name … resolves to one", and a refused `/password/forgot` naming `alice` is an attempt on
alice's account even though the throttle refused it by address; changed in verification.)

Rejected:

- **Recording every refusal**: the flood problem above.
- **One recorded refusal per key per time window** (e.g. per minute): needs a clock per key and still
  scales with the number of keys an attacker can invent per minute; tying it to admitted attempts
  bounds it by work the server does anyway.
- **Recording only when a key first reaches five failures** ("throttle engaged"): loses the later,
  longer delays, which are what a "locked out" user is stuck in.

### 5. Counting: gathered in memory, flushed every minute with an atomic add

The table:

```sql
CREATE TABLE event_counts (
  hour    TIMESTAMPTZ NOT NULL,  -- start of the UTC hour (DATETIME on SQLite, DATETIME(6) on MariaDB)
  metric  VARCHAR(32) NOT NULL,  -- the step
  action  VARCHAR(16) NOT NULL,  -- the outcome
  count   BIGINT      NOT NULL,
  PRIMARY KEY (hour, metric, action)
);
```

Rows, for one hour of the 3 a.m. example:

| hour | metric | action | count |
|---|---|---|---|
| 2026-12-05 03:00 | `password` | `failure` | 412 |
| 2026-12-05 03:00 | `password` | `throttled` | 2 961 |
| 2026-12-05 03:00 | `password` | `success` | 3 |
| 2026-12-05 03:00 | `signin` | `success` | 3 |

The metrics and actions (a fixed list in `internal/stats`, so the API can zero-fill every series):

| metric (step) | actions | counted in |
|---|---|---|
| `signin` | `success` | `completeLogin` (a session created) |
| `password` | `success`, `failure`, `throttled` | `Login` |
| `passkey` | `success`, `failure`, `throttled` | `PasskeyLogin` |
| `second_factor` | `success`, `failure`, `throttled` | `SecondFactor` |
| `email_code` | `success`, `failure`, `throttled` | `VerifyCode` (`success` also for a verification by link that completes a sign-in) |
| `password_reset` | `requested`, `throttled` | `RequestReset` |
| `signup` | `throttled` | `RequestSignUp` |
| `signup_confirm` | `throttled` | `CompleteSignUp` |
| `password_change` | `throttled` | `ChangePassword` |

`password/success` counts correct passwords (which then may continue to the second factor);
`signin/success` counts sessions. Only the latter is "a successful sign-in" on the card.

**Gathering.** A new package **`internal/stats`**: `Counter.Add(metric, action string)` increments
`pending[{hour, metric, action}]` under a mutex, the hour being `now().UTC().Truncate(time.Hour)` *at
the event*, so an event at 14:59:59 belongs to 14:00 even when flushed at 15:00:30.
`Counter.Run(ctx, time.Minute)` flushes every minute; `main` runs it next to the purges on
`purgeCtx`.

**The final flush happens after the server has stopped, not when the signal arrives.** `purgeCtx` is
derived from the signal context (`cmd/idp/main.go`), so it is cancelled the moment SIGTERM arrives —
while `server.Run` still lets requests in flight finish for up to `IDP_SHUTDOWN_GRACE`. A final flush
triggered by `purgeCtx` would run before those requests are counted, and their counts would be lost
on every clean shutdown. So `main`'s deferred shutdown step, which runs after `server.Run` has
returned (when nothing can count any more) and before the pool is closed, stops the purges and the
minute's flush loop, waits for them, and only then calls `counter.Flush(<fresh 5-second context>)`.
(Found in review.)

Why after the wait, worked through: SIGTERM arrives at 12:00:59.990 while the minute's flush, on
`purgeCtx`, has just taken the pending map (say 7 `password/failure`). Its transaction is cancelled
with `purgeCtx`; a failed flush puts its counts back. Had the final flush run *before* waiting for
the loop (the first implementation: a separate defer registered after the purges' one, so it ran
first), it could find the map empty in the instant between "taken" and "put back", the process
exit, and the 7 counts be lost. Waiting for the loop first makes "put back, then final flush" the
only order. (Found in verification.)

**The hour is always UTC.** On SQLite `hour` is stored as text, and the primary key compares that
text: `2026-12-05 03:00:00+00:00` and `2026-12-05 04:00:00+01:00` are the same instant but two
different keys, so an upsert would not find the existing row and the range scan would sort them
wrongly. `Counter.Add` and `Read` therefore always use `t.UTC().Truncate(time.Hour)`, like every other
stored time (`platform` spec, "Times in UTC"), and a store test runs with `TZ=Europe/Berlin`.

**Flushing** is one upsert per pending key, **sorted by (hour, metric, action)**, in one transaction, through GORM's
`clause.OnConflict{Columns: hour, metric, action; DoUpdates: count = event_counts.count + n}`, which
GORM renders as `ON CONFLICT … DO UPDATE` on SQLite and PostgreSQL and `ON DUPLICATE KEY UPDATE` on
MariaDB. Adding (never setting) is what makes several instances sum. A failed flush logs
`statistics not stored` once per failure, keeps the pending counts and merges new ones into them; the
next minute retries. The map is bounded by hours × 18 keys, so a database outage of a day keeps about
430 small entries.

Why sorted: two instances flushing at the same moment each lock the rows they upsert, in the order
they write them. Instance A writing `password/failure` then `signin/success` while instance B writes
them the other way round is a textbook deadlock on PostgreSQL and MariaDB; the database kills one
transaction. Writing in one fixed order removes that case. MariaDB's `ON DUPLICATE KEY UPDATE` can
still deadlock on gap locks when two instances insert the *same new* hour's row at once; that flush
fails, keeps its counts and succeeds a minute later — the retry above is the answer, no special code.
One inexactness is accepted: if a commit succeeds but its acknowledgement is lost (the connection drops
at that instant), the retry adds the same counts again. Statistics may over-count in that rare case;
the audit trail stays exact.

Rejected:

- **One upsert per event, at the event** (the reference's choice). Simple, but a 429 is answered
  without touching the database by design; under a flood every refusal would become a write to the
  *same* row, and on SQLite every write takes the single database write lock that session creation
  also needs. Gathering in memory turns 3 000 refusals into one write per minute. The cost: up to a
  minute of counts is lost when the process is killed without SIGTERM (crash, `kill -9`, OOM), and the
  card can be up to a minute behind. Both are acceptable for statistics; the audit trail, which is
  exact, records the facts that matter one by one.
- **Counting from the audit trail** (`SELECT COUNT(*) … GROUP BY`): throttle refusals are deliberately
  not all in the trail (Decision 4), `password/success` is not an event, and a 13-month query over a
  growing trail is not cheap. The owner asked for a separate small table.
- **Daily rows, or hourly rows rolled up into daily after a month**: the owner chose hourly; at about
  18 series × 24 × 396 days ≈ 171 000 rows at most (far fewer in practice: an hour without an event
  has no row), a roll-up job is not worth its code.
- **A Prometheus endpoint**: excluded by the owner and the compactness rule.

### 6. Retention: the hourly auth purge deletes rows older than 13 months

`auth.PurgeExpired` (run at start and hourly by `auth.RunPurge`) gains one more delete:
`DELETE FROM event_counts WHERE hour < now − 13 months` (`now.AddDate(0, -13, 0)`, truncated to the
hour), through `stats.Counter.Purge`. The count is added to its return value, so the existing
`ended sessions, expired reset links and sign-ups purged` line covers it. 13 months lets a month be
compared with the same month a year earlier; 400 daily buckets (Decision 7) cover it with a margin.

Rejected: a separate job (a fourth goroutine for one statement); the daily membership purge (it is the
directory's, and runs with the `system` actor for audited deletions).

### 7. The read endpoint

`GET /api/statistics?bucket=hour|day&from=<RFC 3339>&to=<RFC 3339>`, in a new
`internal/web/admin_stats.go`, registered in `admin.go` next to `GET /api/audit`.

- Defaults: `bucket=hour`, `to` = now, `from` = `to` − 24 h.
- The period runs from the start of the bucket holding `from` to the end of the bucket holding `to`,
  so the current, unfinished hour is included. Limits are checked on `to − from` as given: more than
  8 × 24 h hourly, or 400 × 24 h daily, or `from` after `to` → 400 naming `from`. A malformed value →
  400 naming that parameter (admin-api conventions).
- A `day` is a UTC day (platform spec, "Times in UTC": the server knows no other zone). The admin app
  labels daily views as UTC days.
- `stats.Read(ctx, from, to, bucket)` selects the hourly rows of the period
  (`WHERE hour >= ? AND hour < ?`, a range scan on the primary key) and sums them into buckets in Go.
  Summing in SQL would need a different date-truncation function per dialect.
- Permission: `CanRecursively(caller, admin, root folder)`, else 403 — the "Read the sign-in
  statistics" row added to the Operation permissions table.

Response, for the card's call at 2026-12-05T16:20Z:

```json
{
  "bucket": "hour",
  "from": "2026-12-04T16:00:00Z",
  "to": "2026-12-05T17:00:00Z",
  "series": [
    { "metric": "signin",        "action": "success",   "values": [2, 0, 0, …, 5] },
    { "metric": "password",      "action": "failure",   "values": [0, 0, 1, …, 0] },
    { "metric": "password",      "action": "throttled", "values": [0, 0, 0, …, 0] }
  ]
}
```

25 values per series; every series of the fixed list (Decision 5) is present. Arrays rather than rows:
18 series × 400 days is 7 200 numbers, about 25 KB.

Rejected: `prefix=` or `metric=` filters (the payload is small; the card simply ignores what it does not
show); `OPTIONS` permission discovery (the admin app learns from `GET /api/session`'s roots whether to
ask, and treats 403 as "not for you").

### 8. The audit listing: no target, anonymous actor, client address for instance administrators

`h.audit` changes in three places:

- an event with `TargetID == nil` gets `"target": null` instead of a lookup (today a missing target is
  rendered "deleted");
- `actor` for `ActorID == nil` stays `{"id": null, "name": <actor_name>}` — `system` or `anonymous`;
- `"client_addr"` is included when the event has one **and** the caller holds `admin` recursively on
  the root folder. The whole-trail branch already knows this (it is its permission check); the object
  branch makes the same `CanRecursively` call once per request.

Why restrict the address: an object's Audit section is readable by anyone holding `read` on the object.
A helpdesk delegate holding `read` on the users of `staff` should see that alice's sign-in failed three
times and was throttled — that answers "I am locked out" — but not from which home address alice, or
the instance administrator who changed alice yesterday, connected. Addresses are personal data; the
fewer readers, the better.

Rejected: returning the address to every reader of the event (simplest, one condition less; but it
hands delegates the addresses of other administrators); a separate permission for addresses (a new
ACL permission is far larger than the problem).

### 9. "Instance administrator" is `admin` held recursively on the root folder

Reused, not invented: it is the existing condition for the whole audit trail in the API
(`CanRecursively(…, access.Admin, directory.RootID)`) and in the app (`holdsWholeDirectory`, which
guards `/admin/audit`). The statistics use the same check in the API and the same guard function
(`wholeLog` in `app.routes.ts`) for `/admin/statistics`.

One known gap carries over unchanged: `holdsWholeDirectory` checks `admin` on the root without checking
that it is recursive. A caller holding a *non-recursive* `admin` on `/` is offered the link and gets 403
from the API. For the card that is harmless: a 403 hides it (Decision 10).

Rejected: a new role or setting ("instance admins = group X"): a second authorization model next to
the ACLs.

### 10. The card on the Overview

`overview.ts` already shows a "Recent activity" section when `full()` (the caller is offered the whole
audit log). A new component `stats-card.ts` goes into that branch, above "Recent activity":

```
┌ Sign-ins · last 24 hours ──────────────────── Details → ┐
│   31            4              1               12       │
│   Successful    Failed         Second factor   Refused  │
│                                failed          (429)    │
│   ╱╲__╱‾╲___╱╲_                                        │
│   16:00            22:00          04:00          10:00   │
└─────────────────────────────────────────────────────────┘
```

- One call, `GET /api/statistics` with the defaults. Figures summed in the browser:
  Successful = `signin/success`; Failed = `password/failure` + `passkey/failure`; Second factor failed =
  `second_factor/failure`; Refused = the sum of every `…/throttled`.
- The chart: the same four series per hour, as an inline SVG polyline each (`line-chart.ts`, about 80
  lines: scale to the maximum, a baseline, four or five `HH:mm` ticks in the browser's time zone,
  colours from the four figures' tokens). No points, no legend: the figures carry the colours.
- On 403, or any error, the card renders nothing (the admin app's `AdminApi` throws; the component
  catches and stays empty).
- "Details →" links to `/admin/statistics`.

### 11. The larger view is a page, `/admin/statistics`

```
 Sign-in statistics
 [24 hours] [7 days] [30 days] [13 months]                (kit tabs)
 ┌──────────────────────────────────────────────────────────────┐
 │  larger chart: successful, failed, second factor, refused   │
 └──────────────────────────────────────────────────────────────┘
 Totals for the period
 Step                 Success   Failure   Refused   Requested
 Sign-in (session)       812         –         –           –
 Password                845        96       2 961         –
 Passkey                  40         2          0          –
 Second factor           301        11         14          –
 Email code               12         3          0          –
 Password reset            –         –          1         19
 …
```

- 24 hours and 7 days: hourly buckets, ticks in local time. 30 days and 13 months: `bucket=day`, ticks
  as dates, with the note "Days are UTC days." (Decision 7).
- That note is an exception to the admin-ui requirement "Dates in the browser's time zone", which says
  the app shows *every* date in the browser's zone. Left as it was, the two requirements would
  contradict each other, so this change modifies that requirement: daily statistics are UTC days and
  are labelled so. (Found in review.) Rejected: a `tz=` parameter making the API bucket by the
  browser's zone. Daily rows summed per local day need the zone's offset for every hour (summer time
  moves it twice a year), and every instance would need the time zone database; an administrator in
  Berlin reading "5 December (UTC)" loses one hour at each end of a day, which does not matter for a
  30-day trend.
- The table lists every series of the response, so the larger view needs no knowledge beyond the
  fixed list's labels.
- Route `statistics` in `app.routes.ts`, `canActivate: [wholeLog]`, lazy like every view. No sidebar
  entry: the Overview card is the way in, as the owner described ("a card … opening a larger view").

Rejected:

- **A lightbox/modal** (the reference's choice): the admin app has no modal component but the
  confirmation dialog (`confirm.ts`), which is built for confirming an action; a new kit modal (focus
  trap, Escape, backdrop) is more code than a routed page, and a page has a URL that can be bookmarked
  and opened in a new tab.
- **A sidebar entry**: another item for a page reached from the landing page anyway; can be added later
  if the owner wants it.
- **A chart library** (Chart.js, …): a new dependency for four polylines.

### 12. The audit log in the app names the new events

`audit-list.ts` maps actions to words through `NOUN` and `VERB`. Added: `NOUN.signin = 'Sign-in'`,
`VERB.success = 'succeeded'`, `VERB.failure = 'failed'`, `VERB.throttled = 'refused (too many
attempts)'`; tone: none of them is marked adding or removing. `user.password.reset.request` already
reads "Password reset requested". A null target shows "—"; the actor `anonymous` shows as a plain
"anonymous" without a chip, like `system`. The detail's lines gain "Client address" when
`client_addr` is present, and render `step`, `reason`, `factor` as words ("Second factor", "Wrong
password", …) through a small label map; unknown values pass through as they are.

### 13. Configuration

`IDP_AUDIT_CLIENT_ADDRESS` joins the known variables in `internal/config/config.go` with default
`full`, parsed by `clientaddr.ParseMode`; any other value is a configuration error naming the variable
(platform spec, "Configuration from the environment"). The startup line `starting` gains
`audit_client_address` so the effective mode is visible in the log. The name says "audit" because it
governs what is recorded; it also covers the access log, which is a record of the same requests.

Rejected: two settings (one for the log, one for the audit trail) — the owner decided one; separate
control was not asked for, and two settings that disagree would keep in one place what the other
hides.

### 14. Details settled during implementation

The decisions above left a few small points open. Each was settled on the most compact option; the
alternatives are recorded so that a reviewer can see what was weighed.

- **How `auth` gets the counter.** `auth.Service` gains an exported field `Stats *stats.Counter`,
  set by `main` right after `auth.New`, exactly like the existing `Approvers` hook. A nil counter
  counts nothing (every `Counter` method is nil-safe), so the many tests that build an
  `auth.Service` need no change. The admin API reads through the same field
  (`h.auth.Stats.Read`), so `web.Deps` gains nothing. Rejected: a new `auth.Config` member (Config
  holds settings, not collaborators) and a new constructor argument (every caller of `auth.New`,
  tests included, would change for a value most of them do not need).
- **`Read` is a method of the counter** (`counter.Read(ctx, from, to, bucket)`), not a package
  function, because it needs the counter's database handle. `stats.Period` computes the bucket-aligned
  period, and the limits are the constants `stats.MaxHourly` (8 × 24 h) and `stats.MaxDaily`
  (400 × 24 h), which `web/admin_stats.go` checks.
- **The permission is checked before the parameters** in `GET /api/statistics`. A caller who may not
  read the statistics gets 403 whatever they send, so walter cannot probe the parameter rules.
  `GET /api/audit` checks parameters first; the order there was left alone.
- **A reset request with an empty or over-long name** used to start no background job at all ("names
  no user: no job, the same answer"). Since the authentication delta records *every* admitted
  self-service request, the job now always runs: it skips the lookup for such a name
  (`UserByLogin` answers `ErrNotFound` without touching the database) and records the event without
  target. Rejected: recording nothing for them, which would make "every admitted request is in the
  trail" false for a case anyone can produce, and would need its own exception in the spec.
- **A second-factor method that is none of `totp`, `recovery`, `passkey`** is recorded as
  `"factor": "other"`. `Factor.Method` comes from the form, so writing it through would put
  visitor input into the trail, which the spec forbids.
- **An email step completed without a code** (the user was verified by the link in another tab
  meanwhile) counts no `email_code/success`: no check happened. Only a matching code, or a link that
  itself completes a pending sign-in (`VerifyLink`), counts.
- **`retry_after` is whole seconds, rounded up**, as the 429 page states the delay.
- **The anonymous actor is plain muted text** in the audit list, without the cog chip the system
  gets: there is nothing to link to and nothing to configure, and a chip would suggest an object.
- **The statistics page's period is the query parameter `?period=24h|7d|30d|13m`**, rendered with
  the kit's router-link tabs (`.kit-tabs`, as the Settings page uses them). The view can be
  bookmarked per period; an unknown value falls back to 24 hours. "30 days" asks for
  `from = now − 29 × 24 h` in daily buckets, which yields exactly 30 UTC days with today's;
  "13 months" subtracts 13 calendar months (≈ 396 days, within the 400-day limit). Rejected: tabs as
  buttons holding local state (lost on reload), and a `<select>` (one more click for four choices).
- **The page's icon is the existing `shield`**, not a new chart icon: adding a Lucide icon to the kit
  for one heading is not worth the bytes.
- **The final flush logs nothing extra.** A failed final flush logs `statistics not stored` like any
  other; the process then exits and those counts are lost, which the Risks already accept for a
  crash.
- **An over-long password with a known name** (found in verification). `Login` used to blank the
  name as well as the password when the password exceeded 1 024 characters, so nothing was looked
  up; the failure then had no target and the reason `unknown`, although the throttle counted it on
  the name (authentication spec, "Over-long password": it "counts against `alice` like a wrong
  password"). Now only the password is blanked: the name is looked up as for any wrong password, the
  stored hash is not read, the dummy Argon2id run keeps the shape, and the event targets alice with
  the reason `password`. The cost is one indexed lookup, the same for known and unknown names.
  Rejected: keeping the blanking and recording such attempts without target (the trail would show a
  lockout of alice with no failure on her), and looking the name up only for the event after the
  check (two code paths for one rule).
- **A late answer on `/admin/statistics` is dropped** (found in verification). Switching from
  "7 days" to "13 months" before the first answer arrives used to let the slower, earlier answer
  overwrite the later one, showing hourly data under the "13 months" tab. The page numbers its
  requests and keeps only the latest one's answer. Rejected: cancelling the request (`AdminApi`
  returns promises, not observables; a cancellation path for one page is more code than a counter).
- **The migration test** (`TestMigration00019`) migrates a database at schema 18 holding one event,
  checks that the event keeps its target and gets no address, then inserts a target-less event; it
  runs on all three dialects.
- **`backend/migrations/README.md`** lists "no upserts" among the query conventions. The statistics'
  `clause.OnConflict` is the one exception and is now named there, so the next reader does not take
  it for an oversight.

## Risks / Trade-offs

- **The audit trail now grows with sign-in traffic** and is never pruned. One row per completed or
  failed sign-in: 1 000 sign-ins a day are about 365 000 rows a year, a few hundred bytes each. An
  attacker can add rows only at the rate of attempts the throttle admits (each costing an Argon2 run
  on the server anyway) plus one per throttling episode (Decision 4). → `docs/admin/operations.md`
  names the table and its growth; a retention for sign-in events is a separate decision for the owner,
  recorded here as the open follow-up.
- **Client addresses are personal data** (GDPR and similar). With the default `full`, the log and the
  trail keep them for as long as the operator keeps logs and backups. → The default is the owner's
  decision; `docs/admin/security.md` explains the three forms, and the API shows addresses only to
  instance administrators (Decision 8).
- **The Overview's "Recent activity" fills with sign-ins.** It lists the whole trail's latest events
  (`overview.ts`, `GET /api/audit?limit=…`); from now on most of them will be `signin.success` and
  `signin.failure`, pushing directory changes out of view. Accepted for now: the sign-in card sits
  directly above it and the full audit log is one click away. Rejected: an `exclude=`/`action=` filter
  on `GET /api/audit` — a new API parameter and its tests, for a cosmetic problem the owner has not yet
  seen; it is a small follow-up if the hand check (task 9.5) finds the section useless. (Found in
  review.)
- **MariaDB may copy `audit_events`** when `MODIFY` relaxes `target_id` to NULL (whether MariaDB does
  this in place depends on the version). Like the SQLite rebuild, a one-time cost at the first start;
  named in the upgrade note.
- **Counts lost on a crash**: up to one minute (Decision 5). → Graceful shutdown flushes; the audit
  trail is exact.
- **Events recorded before a mode change keep their form.** Switching from `full` to `truncated` does
  not rewrite old rows. → Stated in the configuration docs; an operator who needs old rows reduced can
  `UPDATE` them (the docs give no recipe; it is the operator's data).
- **A failure event that cannot be written is lost** (best-effort, Decision 2). → Logged as
  `audit event not recorded`; the count still reaches `event_counts` (it is gathered in memory).
- **One more read on the first throttle refusal** of a name (Decision 4). → Once per episode, the same
  for known and unknown names.
- **SQLite migration rebuilds `audit_events`.** On a large trail this takes a moment at the first start
  of the new version, inside the migration's transaction. → Mentioned in the upgrade note.

## Migration Plan

`00019_sign_in_statistics.sql` in `sqlite`, `postgres`, `mysql`:

1. `audit_events`: `target_id`, `target_kind` nullable; new `client_addr` (TEXT, `VARCHAR(50)` on
   MariaDB — `ffff:ffff:…/128` is 43 characters), NULL for existing rows. SQLite rebuilds the table and
   its three indexes; PostgreSQL and MariaDB alter in place (MariaDB with `IF NOT EXISTS` on the new
   column, as 00018 does).
2. `CREATE TABLE event_counts` (Decision 5), MariaDB `ENGINE=InnoDB` with the project's charset and
   collation.

No data migration. The statistics start empty at the upgrade; there is nothing to backfill from
(nothing was counted). Rollback: restore the backup and run the previous image; the previous image
refuses schema 19 (platform spec, "Schema migrations"). Upgrade note in `docs/admin/operations.md`: the
access line gains `client`; set `IDP_AUDIT_CLIENT_ADDRESS` before upgrading if addresses must not be
kept.

## Open Questions

- Retention for sign-in events in the audit trail (Risks). Not decided by the owner; this change does
  not prune.
