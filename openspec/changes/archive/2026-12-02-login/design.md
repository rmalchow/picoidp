## Context

`foundation` left one binary (`backend/cmd/idp`) that reads `IDP_*` environment variables
(`internal/config`), opens SQLite, PostgreSQL or MariaDB through GORM, applies the embedded goose
migrations and serves `/livez` and `/readyz` on a plain `http.ServeMux` (`internal/server`), with a
request-id and an access-log middleware that never logs query strings. `directory` added the tables
`folders`, `users`, `user_groups`, `memberships` and `audit_events` (`00002_directory.sql`), the service
`internal/directory` through which every directory write goes together with its audit event, and the
bootstrap: on first start against an empty database, `IDP_BOOTSTRAP_ADMIN_USERNAME=admin` and
`IDP_BOOTSTRAP_ADMIN_EMAIL=admin@idp.acmealias.org` create the user `admin` and the group `admins`.

What does not exist yet is any way to *be* one of those users. `directory`'s design states it plainly: the
bootstrap administrator "exists but can neither sign in nor do anything". This change adds the sign-in
half (the `access-control` change adds the "do anything" half).

Some vocabulary used throughout, each with the example it stands for:

- A **session** is a row in the new `sessions` table saying "browser X belongs to alice, who proved her
  password at 09:12 and was last seen at 10:40". The browser holds a random value in a cookie; the server
  finds the row through the SHA-256 hash of that value. *Rotation* means: at sign-in the browser always gets
  a brand-new value and row, never keeps an old one.
- A **pepper** is a server-side secret mixed into every password hash, kept in configuration
  (`IDP_PASSWORD_PEPPER`), not in the database. Someone holding a database dump but not the environment
  cannot even begin to guess passwords.
- **CSRF**, cross-site request forgery: a page on `evil.example` contains a form that posts to
  `https://www.idp.acmealias.org/account/password`; the victim's browser would attach their idp cookie. The
  defence is to refuse posts that did not originate from idp's own pages.
- An **open redirect** is a page that redirects wherever a parameter says: `/login?return=https://evil.example`
  would make idp's trusted login page hand the user to a phishing site after sign-in.
- **amr** ("authentication methods references", an OIDC claim) lists how the user proved their identity:
  `pwd` for a password. `mfa` will add `otp` (TOTP) and `hwk` (passkey).

## Goals / Non-Goals

**Goals:**

- A user with a password can sign in on `/login`, see and manage their sessions and password on `/account`,
  sign out, and reset a forgotten password by email.
- The bootstrap administrator receives a set-password email on first start and can sign in with it.
- Passwords are stored so that a leaked database is useless without the pepper, and old hashes upgrade
  themselves.
- Sessions are server-side and can be listed and ended, carry what `oidc` needs (`auth_time`, `amr`), and
  end on idle, on age, and when the user is disabled or deleted.
- Guessing, forged posts and open redirects are defended against without lockouts and without JavaScript.

**Non-Goals:**

- **TOTP, recovery codes, passkeys, `/login/mfa`**: `mfa`. This change leaves the seam: the password step
  calls one function, `completeLogin`, that creates the session; `mfa` inserts its step before it.
- **OIDC** (`/oauth2/*`, `prompt`, `max_age`): `oidc`. It reads the session this change creates and sends
  unauthenticated users to `/login?return=…`.
- **Admin-triggered resets over HTTP** (`POST /api/users/{id}/password-reset`): `admin-api`. This change
  provides the function it will call (`auth.Service.SendReset`).
- **Permissions** (who may reset whose password): `access-control` and `admin-api`. A user managing their
  *own* password and sessions is not an ACL matter (shaping proposal § 4, *Self*).
- **The URL settings rename** (`IDP_PUBLIC_URL` → `IDP_BASE_URL`, optional `IDP_ADMIN_URL`): `admin-api`
  carries it (owner decision 2026-12-02). This change builds every absolute URL (only the reset link) from
  `cfg.PublicURL` through one helper, so the rename touches one line. It sets only host-only cookies, as the
  owner decision requires, so a separate admin host later gets its own session through idp's OIDC flow and
  never shares this cookie.
- **Self-service profile edits** (display name, email): never implicit (proposal § 4); `/account` shows
  them read-only.
- **Email verification** and the `email_verified` claim: `oidc`.

## Decisions

### 1. Schema: one column, two tables

`00003_login.sql` in each of `backend/migrations/{sqlite,postgres,mysql}/`. PostgreSQL as the reference:

```sql
-- +goose Up
ALTER TABLE users ADD COLUMN password_hash TEXT;     -- PHC string (Decision 2); NULL: no password set

CREATE TABLE sessions (
  id            UUID PRIMARY KEY,                    -- shown on /account, posted to end a session
  token_hash    TEXT        NOT NULL UNIQUE,         -- hex SHA-256 of the cookie value
  user_id       UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  auth_time     TIMESTAMPTZ NOT NULL,                -- when the user authenticated
  amr           TEXT        NOT NULL,                -- space-separated, "pwd"
  last_seen_at  TIMESTAMPTZ NOT NULL,                -- idle timeout counts from here
  expires_at    TIMESTAMPTZ NOT NULL,                -- auth_time + IDP_SESSION_MAX_AGE
  ip            TEXT        NOT NULL,                -- client address at sign-in (Decision 8), no zone
  user_agent    TEXT        NOT NULL                 -- valid UTF-8, at most 255 characters
);
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE password_resets (
  id          UUID PRIMARY KEY,
  user_id     UUID        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
  token_hash  TEXT        NOT NULL UNIQUE,           -- hex SHA-256 of the emailed token
  created_at  TIMESTAMPTZ NOT NULL,                  -- for "one email per minute"
  expires_at  TIMESTAMPTZ NOT NULL                   -- created_at + 30 min
);
```

The other two dialects follow `backend/migrations/README.md`'s mapping: on MariaDB `UUID` → `CHAR(36)`,
`TIMESTAMPTZ` → `DATETIME(6)`, `password_hash VARCHAR(255)`, `token_hash CHAR(64)`, `amr VARCHAR(64)`,
`ip VARCHAR(45)`, `user_agent VARCHAR(255)`, and the `utf8mb4_nopad_bin` table options on both new tables
(the `ALTER` inherits the `users` table's collation); on SQLite `TEXT`/`DATETIME`. All three accept
`ALTER TABLE … ADD COLUMN` of a nullable column without a default, so existing rows get NULL.

How the rows look after alice signs in on two browsers and requests a reset:

| table | id | user_id | token_hash | other columns |
|---|---|---|---|---|
| sessions | `0193…a1` | alice | `9f2c…` | auth_time 09:12, amr `pwd`, last_seen 10:40, expires +7d, ip `198.51.100.9`, user_agent `Mozilla/5.0 (X11; Linux…` |
| sessions | `0193…b7` | alice | `41d0…` | auth_time yesterday 17:03, amr `pwd`, … |
| password_resets | `0193…c2` | alice | `e8a3…` | created 10:41, expires 11:11 |

Why these shapes:

- **`password_hash` on `users`, nullable.** The shaping proposal lists the hash as a user attribute, and a
  user has at most one password. NULL rather than `''` says "no password" in the type: every user that
  `directory` created before this migration, and the bootstrap admin until they use their link, has NULL,
  and verification of NULL never succeeds (Decision 2 makes it cost the same time as a real check).
- **`ON DELETE CASCADE`** on both new tables: deleting a user (`directory.DeleteUser`) ends their sessions
  and invalidates their reset link without `directory` knowing these tables exist.
- **`UNIQUE (user_id)` on `password_resets`** is "at most one valid token per user" as a constraint: a new
  request deletes the old row and inserts the new one in one transaction.
- **No `created_at` on sessions.** A session is created exactly when its user authenticates (rotation,
  Decision 3), so `auth_time` is the creation time. `mfa` and `oidc`'s `max_age` re-authenticate by
  creating a new session, never by updating `auth_time` in place.
- **Client address and user agent** are stored only so that `/account` can tell the user which session is
  which ("Firefox on Linux, 198.51.100.9"); without them a session list is a column of identical dates.
- **How they are cleaned before storing.** `User-Agent` is whatever the client sends, and `net/http` lets
  raw bytes 0x80–0xFF through. Cutting it at 255 *bytes* could also split a multi-byte character. Either way
  the string is invalid UTF-8, which SQLite stores happily but PostgreSQL (`TEXT`) and MariaDB (`utf8mb4`,
  strict mode) reject. The insert would fail, and that browser could never sign in (500) on two dialects
  out of three. So the value is `strings.ToValidUTF8(ua, "")`, then cut to at most 255 *characters* (runes,
  which is also what MariaDB's `VARCHAR(255)` counts). The address is stored as
  `addr.Unmap().WithZone("").String()`: an IPv6 address with a zone (`fe80::1%eth0`) could otherwise
  exceed `VARCHAR(45)`, and a zone means nothing to the user.

*Rejected:* a separate `passwords` table (one row per user, 1:1 with `users`). It adds a join to every
sign-in for no gain; a user has one password, which is what a column says. *Rejected:* stateless signed
cookies instead of a `sessions` table. They cannot be listed or ended before they expire, which `/account`
requires, and a stolen cookie stays valid after sign-out.

### 2. Passwords: peppered Argon2id in PHC format

```
stored = "$argon2id$v=19$m=19456,t=2,p=1,pid=" + pepperID + "$" + b64(salt) + "$" + b64(key)
key    = Argon2id(password = HMAC-SHA256(pepper, password), salt = 16 random bytes,
                  time = 2, memory = 19456 KiB, threads = 1, length = 32)
pepperID = first 8 hex characters of HMAC-SHA256(pepper, "idp pepper id")
```

(`b64` is unpadded standard base64, as PHC prescribes.) A real example:
`$argon2id$v=19$m=19456,t=2,p=1,pid=3f9a0c12$c2FsdHNhbHRzYWx0c2E$8Yq…`.

- **Argon2id with m=19456, t=2, p=1** are OWASP's current minimum recommendation and the shaping
  proposal's numbers. Each check costs about 19 MiB and some tens of milliseconds.
- **HMAC with the pepper first, then Argon2id.** Without the pepper, the Argon2id input is unknown, so a
  dump of `users` cannot be attacked offline at all. Feeding the HMAC output (32 bytes) to Argon2id also
  makes every input the same length, so a 1024-character password costs the same as a short one.
- **The pepper id in the PHC parameters** (`pid=…`) says which pepper a hash was made with. It is derived
  from the pepper, not configured, so an operator cannot mislabel one. Eight hex characters of an HMAC
  reveal nothing usable about a ≥ 256-bit secret.
- **Rotation.** `IDP_PASSWORD_PEPPER_PREVIOUS` holds the old pepper during a rotation. Verification picks
  the pepper whose id the hash names; a hash naming neither fails and is logged at error level as
  `msg="password hash names an unknown pepper" user_id=…` (never the hash). That failure still runs one
  Argon2id check against the dummy hash (next bullet) before it returns: a failure that came back without
  any hashing would be measurably faster than every other failure, and would tell a guesser "this account
  exists and has a stale hash". After a successful sign-in, `needsRehash` is true when the hash's pepper id
  or parameters differ from the current ones, and the hash is replaced (audited as `via: rehash`,
  Decision 4). Once every active user has signed in, or after a chosen period, the operator removes the
  previous pepper; users not yet rehashed then use the reset flow.
- **The rehash write is conditional**: `UPDATE users SET password_hash = <new> WHERE id = ? AND
  password_hash = <the hash just verified>`. Worked example of what it prevents: alice's sign-in verifies
  her old password against hash H₁ (made under the previous pepper); in the same few milliseconds, her
  reset link sets a new password, hash H₂, and deletes all her sessions. An unconditional rehash would now
  write H₁′, a fresh hash of the *old* password, over H₂, silently undoing a reset that may have been done
  precisely because the old password leaked. With the condition, the UPDATE matches no row, nothing is
  written and nothing is audited. The same reasoning guards session creation (Decision 3, *Creation*).
- **Equal timing.** When the name is unknown or the user has no password, the check runs against a dummy
  hash computed at start with the current pepper, and is then refused. An inactive user's password is
  actually checked, then refused. Every failure costs one Argon2id run, so response time does not reveal
  which accounts exist.
- **A concurrency limit.** At most `runtime.NumCPU()` Argon2id computations run at once (a buffered channel
  as semaphore); further sign-ins wait. Without it, a burst of 200 sign-ins from 200 addresses (which the
  per-address throttle does not stop) allocates 200 × 19 MiB. The wait is a `select` on the semaphore and
  on the request's `ctx.Done()`: a client that gives up (closes the connection, or hits the server's
  timeout) leaves the queue instead of having its hash computed for nobody, so a flood of abandoned
  requests does not keep legitimate sign-ins, `/account/password` and `/password/reset` waiting behind it.
  A request that leaves the queue this way gets no answer (its client is gone) and counts as neither
  success nor failure beyond the attempt the throttle already reserved (Decision 7).
  *Rejected:* a fixed queue deadline answering 503 after a few seconds. Under real overload it turns slow
  sign-ins into failed ones, and the request context already bounds the wait by the server's timeouts.
- **Rules for new passwords**: 12 to 1024 characters (counted as Unicode code points), nothing else. No
  "one digit, one symbol": they push users to `Password1!` and are out of NIST SP 800-63B. The upper bound
  only caps form size.

*Rejected:*

- *bcrypt*: truncates at 72 bytes and is not memory-hard; Argon2id is the proposal's (and sso's) choice.
- *No pepper*: a dump plus a GPU then attacks every weak password. The pepper costs one setting.
- *Encrypting the hash with the pepper* instead of HMAC-ing the input: equivalent protection, but an
  extra cipher mode to get right; HMAC is one call.
- *Explicit pepper ids in configuration* (`IDP_PASSWORD_PEPPER=2026:base64…`): one more format to parse
  and a label the operator can get wrong.
- *Forcing a reset of every user on pepper change*: rotation would then be a user-visible outage.

The hasher lives in `internal/auth/password.go`: `NewHasher(current, previous []byte)`,
`Hash(ctx, pw) (string, error)`, `Verify(ctx, pw, stored string) (ok, needsRehash bool, err error)`,
`CheckNew(pw) error`. Dependency: `golang.org/x/crypto/argon2`, the reference implementation, from the Go
team; the standard library has no Argon2.

### 3. Sessions

**Cookie.** `__Host-idp_session=<43 characters of base64url of 32 random bytes>; Path=/; Secure; HttpOnly;
SameSite=Lax`, with no `Domain` and no `Max-Age` (a browser-session cookie; the server-side row decides
lifetime). The shaping proposal named it `idp_session`; the `__Host-` prefix makes the browser itself
enforce what the owner decision requires (host-only, Secure, `Path=/`): a cookie set by a sibling host for
`.idp.acmealias.org` cannot shadow it, which closes *cookie tossing* (a sibling planting a known session
value). Browsers treat `http://localhost` as secure, so the prefix also works for the plain-http
`IDP_PUBLIC_URL` that `platform` allows there.

**Lookup** (every page request, in `web`'s middleware, through `auth.Service.Session(ctx, cookie, now)`):

1. SHA-256 of the cookie value → `SELECT … FROM sessions JOIN users … WHERE token_hash = ?`.
2. Ended when `now ≥ expires_at`, or `now ≥ last_seen_at + IDP_SESSION_IDLE_TIMEOUT`, or the user is not
   `Active(now)`. An ended session found here is deleted at once and the request is treated as signed out
   (the cookie is cleared).
3. Otherwise, if `last_seen_at` is older than one minute, it is updated. Writing at most once a minute
   keeps a page full of requests from becoming a page full of writes (SQLite serialises writers); the idle
   timeout is then accurate to a minute, which is irrelevant against 8 hours.

**Creation** (`completeLogin`): a new row with `auth_time = last_seen_at = now`, `expires_at = now +
IDP_SESSION_MAX_AGE`, `amr = "pwd"`; the session the request carried, if any, is deleted in the same
transaction (*rotation*: an attacker who planted or saw a pre-login cookie value gains nothing). The same
transaction first re-reads the user's `password_hash` and refuses (as an ordinary failed sign-in) when it
is no longer the hash that was just verified. Without that, a sign-in with the old password that raced a
reset could create its session *after* the reset deleted all sessions, and the person the reset was meant
to lock out would stay signed in. The new cookie is set and the response redirects (303) to the return
target (Decision 6).

**Ending sessions when the user becomes inactive.** The lookup above already treats a session of a
disabled or expired user as ended, and deletes it. That alone leaves a gap: an administrator disables a
compromised account to throw the attacker out and re-enables it twenty minutes later, after a password
reset by phone; if neither a request from the attacker nor the hourly purge happened in between, the
attacker's session row still exists and is valid again. So `directory` gets one hook, set by `auth.New`:

```go
// In directory.Service; nil by default. Called inside UpdateUser's transaction.
EndSessions func(tx *gorm.DB, userID uuid.UUID) error
```

`UpdateUser` calls it whenever the user is not `Active(now)` before **or** after the update. "After"
covers disabling and setting a past expiry; "before" covers the re-enable of a user who was disabled, or
whose expiry had passed by the clock without any update, so that their old sessions can never come back.
`auth` sets it to `DELETE FROM sessions WHERE user_id = ?`. `DeleteUser` needs no hook (the foreign key
cascades).

*Rejected:* comparing `auth_time` with `users.updated_at` (any rename would sign the user out).
*Rejected:* a `disabled_at` column on `users`: a column in `directory`'s table for `auth`'s bookkeeping, and
the expiry-by-clock case still needs the "before" rule. *Rejected:* leaving it to `admin-api` to end
sessions when it disables a user: the rule belongs to every path that writes `enabled` or `expires_at`,
and `directory` is the one place all of them go through.

**Purge.** `auth.RunPurge(ctx, time.Hour)`, the same shape as `directory.RunPurge`: once at start, then
hourly until shutdown, logging failures without stopping. It deletes sessions with `expires_at < now` or
`last_seen_at < now − idle` (the bound computed in Go, per the conventions: no SQL date functions),
sessions whose user is disabled or expired (`user_id IN (SELECT id FROM users WHERE enabled = ? OR
(expires_at IS NOT NULL AND expires_at <= ?))`), and `password_resets` with `expires_at < now`.

**Settings**: `IDP_SESSION_IDLE_TIMEOUT=8h` and `IDP_SESSION_MAX_AGE=168h` (Go durations, so `7d` is not
accepted; the default is written out). Both must be positive, and the idle timeout not longer than the
maximum age.

*Rejected:* refreshing the cookie's lifetime on every request (sliding `Max-Age`): the server-side row
already decides, and a browser-session cookie disappears when the browser is closed, which is the safer
default for a shared machine. *Rejected:* storing the session id itself as the cookie value. Then the
database holds working cookies; with the hash, a read-only leak of `sessions` cannot be replayed.

### 4. Who writes `password_hash`, and its audit

`directory.User` does **not** get a `PasswordHash` field. It is the struct `admin-api` will turn into
JSON, and a field that is absent cannot be serialised by mistake. `auth` maps its own narrow model onto the
same table:

```go
type credential struct {
	ID           uuid.UUID `gorm:"column:id;primaryKey"`
	PasswordHash *string   `gorm:"column:password_hash"`
}
func (credential) TableName() string { return "users" }
```

`directory.UpdateUser` writes with a map of named columns, so it never touches `password_hash`.

`directory`'s spec requires every write to the directory to leave an audit event in the same transaction.
A password write is a write to `users`, so it is audited, through one new exported helper in
`internal/directory/service.go`:

```go
// Record writes an audit event inside tx, for writes made outside this package.
func (s *Service) Record(tx *gorm.DB, actor Actor, action string, target uuid.UUID, kind string, detail map[string]any) error
```

It wraps the existing `record` and checks the actor like `write` does. Each password write is one
transaction in `auth`:

| Trigger | Same transaction | Actor | Event |
|---|---|---|---|
| `/account` change | update hash, delete the user's other sessions and their pending reset token | alice | `user.password.set` `{"via":"change"}` |
| reset link | consume the token, update hash, delete all the user's sessions | alice | `user.password.set` `{"via":"reset"}` |
| sign-in rehash | update hash only if it is still the verified one (Decision 2) | alice | `user.password.set` `{"via":"rehash"}` |

Deleting the pending reset token on a change follows OWASP's advice to invalidate reset tokens on any
password change: alice requests a reset, remembers her password, changes it on `/account`; the emailed
link, possibly still sitting in a mailbox someone else can read, must not set yet another password for
the next half hour.

The actor is the user in all three cases: they proved knowledge of the password or control of the mailbox.
The detail never holds the hash.

*Rejected:* `directory.SetPassword(…)`. It would pull password semantics into `directory` and still need a
hook to consume the reset token and end sessions in the same transaction. *Rejected:* not auditing password
writes, arguing they are "auth data". The column is on `users`, and "when did alice's password last
change, and how" is exactly what an administrator asks the audit trail.

### 5. Pages, templates and headers

| Route | What |
|---|---|
| `GET /{$}` | root: 303 to `/account` with a valid session, else to `/login` (`{$}` matches only `/` itself) |
| `GET /login` | form: `login` (username or email), `password`, hidden `return`. Always shown, even when signed in: `oidc`'s `prompt=login` needs it, and signing in again simply rotates |
| `POST /login` | Decision 7 throttle → verify → `completeLogin` → 303 to the return target. Failure: 401 and the form again with "Wrong username or password." Throttled: 429 with `Retry-After` |
| `GET /logout` | without a session: 303 to `/login`; with one: a "Sign out?" button |
| `POST /logout` | delete the session, clear the cookie, 303 to `/login` |
| `GET`, `POST /password/forgot` | form; on post always the same "If the account exists, an email is on its way." (Decision 9), without touching the database; throttled per address like a sign-in (429, Decision 7) |
| `GET /password/reset?token=…` | a valid token: form (new password twice, hidden token); otherwise "This link is invalid or has expired." with a link to `/password/forgot` |
| `POST /password/reset` | consume and set (Decision 9), then 303 to `/login` with a notice |
| `GET /account` | without a session: 303 to `/login?return=/account`. Name, username and email (read-only); password change form; sessions table |
| `POST /account/password` | `current`, `new`, `repeat`, `csrf` (Decision 4 transaction) |
| `POST /account/sessions/end` | `session` (an id), `csrf`: `DELETE … WHERE id = ? AND user_id = ?`, so another user's id deletes nothing; ending the current session is a sign-out |
| `GET /static/idp.css` | the stylesheet, `Cache-Control: no-cache` |

Templates are `html/template` files embedded from `internal/web/templates/`: `layout.html` (head, the
stylesheet link, a header with the signed-in user and a sign-out link, a main slot) and one file per page
(`login.html`, `logout.html`, `forgot.html`, `reset.html`, `account.html`, `notice.html` for one-line
outcomes). All parsed once at start; a template error is a start-up failure, not a 500 on first use.
`html/template` escapes every value, so a display name like `<script>` is shown, not run.

**Every page response** carries:

```
Cache-Control: no-store
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'
```

- `no-referrer`: the reset page's URL holds the token; with the default policy, a click on any link would
  send it to the next site in `Referer`.
- `no-store`: the account page and the reset form must not sit in a shared machine's cache.
- `frame-ancestors 'none'`: no clickjacking (another site framing the login page under a fake overlay).
- No `script-src`: there is no JavaScript (`mfa` adds the one passkey script and widens this then).
- No `form-action`: Chrome applies `form-action` to the redirects *after* a form post, and the sign-in post
  will, once `oidc` exists, redirect through `/oauth2/authorize` to a client's `redirect_uri` on another
  host. `form-action 'self'` would break that; the forms post only to relative URLs anyway.

Pages are deliberately plain: one column, system font stack, a stylesheet of well under 200 lines, legible
without it. *Rejected:* a CSS framework or icon font (a dependency and an asset pipeline for five forms).

### 6. The return target

`/login?return=…` is carried as a hidden field through the form and used after success. It is accepted
only when all of these hold, otherwise the target is `/account`:

- after `url.Parse`, it has no scheme, no host and no user info;
- the raw value starts with `/` but not with `//`;
- it contains no `\` and no control characters, checked on the raw value **and** on the percent-decoded
  path (so `%5C` counts as a backslash);
- its path has no `.` or `..` segment (raw or decoded).

The redirect is then written as `w.Header().Set("Location", target)` and `w.WriteHeader(303)`, **not**
through `http.Redirect`. `http.Redirect` runs `path.Clean` on a relative target, which can turn an
accepted-looking value into a dangerous one: `/./\evil.example` starts with a single `/` and has no
scheme or host, yet after cleaning the response carries `Location: /\evil.example`, which browsers read
as `//evil.example`, another host. Refusing backslashes and dot segments closes that input; writing the
header directly means no later step rewrites what was checked. Either alone would do; both together cost
two lines.

| `return` | Target | Why |
|---|---|---|
| (absent) | `/account` | default |
| `/account` | `/account` | own path |
| `/oauth2/authorize?client_id=wiki&state=x` | itself, query kept | how `oidc` will come back |
| `https://evil.example/` | `/account` | has a scheme and host |
| `//evil.example/` | `/account` | scheme-relative: a browser reads it as a host |
| `/\evil.example` | `/account` | browsers normalise `\` to `/`, making it `//evil.example` |
| `/./\evil.example` | `/account` | backslash (and a dot segment); `path.Clean` would make it `/\evil.example` |
| `/%5Cevil.example` | `/account` | a backslash once decoded |
| `javascript:alert(1)` | `/account` | has a scheme |

The redirect is written as a path, never prefixed with a host taken from the request (`platform`'s
*Absolute URLs from configuration*).

### 7. The sign-in throttle

In memory, in `internal/auth/throttle.go`. Two maps of counters, one keyed by **account**, one by
**client address**:

- The account key is the name **as typed**, normalised: `login:` + `db.Key(input)`. So `alice` and
  `Alice` count together, but `alice` and `alice@example.org` count separately, and the key is the same
  whether or not the name exists. For the current-password check on `/account/password` the key is
  `user:` + the signed-in user's id.
- The address key is the client address (Decision 8), for IPv6 its `/64`: one IPv6 host typically
  controls a whole `/64` and could otherwise rotate through 2⁶⁴ addresses. The address is unmapped first
  (`netip.Addr.Unmap()`): an IPv4 client seen as `::ffff:198.51.100.9` (a dual-stack listener, or a proxy
  writing that form into `X-Forwarded-For`) is an IPv4 address, counted alone, not lumped into the `/64`
  `::ffff:0:0/64` together with every other IPv4 client.

Each counter holds `failures` (n) and `last` (time of the last counted attempt). The delay before the
next attempt is

```
delay(n) = 0                              for n < 5
delay(n) = min(2^(n−5) seconds, cap)      for n ≥ 5
```

| failures so far | 0–4 | 5 | 6 | 7 | … | account cap | address cap |
|---|---|---|---|---|---|---|---|
| wait before the next attempt | 0 | 1 s | 2 s | 4 s | doubling | 60 s | 15 min |

Five attempts are free; the sixth must come at least one second after the fifth failure, the seventh two
seconds after the sixth, and so on. An attempt is refused (429, `Retry-After` in seconds, page "Too many
attempts. Try again in N seconds.") **without checking the password** while `now < last + delay(n)` for
either key.

**Admission is atomic.** The obvious shape, "`Allow` reads the counters, the password is checked, `Fail`
increments them", has a hole: when a delay runs out, an attacker sends 50 parallel `POST /login` for
alice. All 50 read the counters before the first Argon2id check finishes and records its failure, so all
50 passwords get checked; the semaphore (Decision 2) only queues them. So the API is:

```go
// Attempt admits an attempt or returns how long to wait. An admitted attempt is counted at once,
// as if it failed: under the mutex, n++ and last = now on both counters.
func (t *Throttle) Attempt(account, addr string, now time.Time) (retryAfter time.Duration)
// Succeeded takes an admitted attempt back: deletes the account counter and undoes the
// address counter's increment.
func (t *Throttle) Succeeded(account, addr string)
```

With 50 parallel requests and alice's counter at 5, the first is admitted (n becomes 6, last = now), and
the other 49 see `now < last + 2 s` and are refused without any hashing. A failed attempt needs no second
call: it was already counted.

- A success deletes the **account** counter and leaves the **address** counter as it was before the
  attempt: otherwise an attacker owning one account could reset their address's counter between guesses
  at others.
- A counter is forgotten 15 minutes after its delay has run out (`now > last + delay(n) + 15 min`); a
  sweep every minute removes such entries, which bounds memory by the attempts of the last half hour.
  Counting the 15 minutes from the *end* of the delay matters for the address cap: with "15 minutes after
  the last failure", an address that had climbed to the 15-minute cap would find its counter gone exactly
  when the delay ended and get five free attempts again, so the cap would act as a reset, not a ceiling.
- The account cap is short on purpose. Anyone can make alice's counter climb; with a 60-second cap the
  worst they achieve is that alice waits a minute, while a guesser is held to at most one guess per minute
  per typed name (about 1 440 per day; twice that for alice, whose username and email are two names),
  against which a 12-character minimum holds.
- `POST /password/forgot` goes through the same call with only the address key (account key empty, never
  "succeeded"). One client can thus request five reset emails freely and then only at a doubling pace,
  which stops a single address from mailing every user once a minute (mail bombing, and the damage it does
  to the SMTP sender's reputation). The per-user minute rule (Decision 9) still holds on top.
  *Implementation note:* the address counter of `/password/forgot` is kept under its own key
  (`forgot:` + the address key), apart from the sign-in address counter. Otherwise five reset requests
  would make the same browser wait before its next sign-in, and five failed sign-ins would delay its
  reset request, coupling two limits that protect different things.

*Considered and rejected:* keying the account counter by the **resolved user id**, so that `alice` and
`alice@example.org` count together. It halves a guesser's budget, but turns the throttle into an
existence and linkage oracle: fail five times as `alice` from one address, then try
`alice@corp.example` once from another; a 429 says "this email is alice's", a 401 says it is not. That
contradicts the point of answering every failure the same way. The typed name leaks nothing, and the
doubled budget (two names per user) is covered by the 12-character minimum.

*Rejected:* refusing while another attempt for the same key is in flight (instead of counting up front).
It needs an in-flight set next to the counters and still lets one attempt per key run at a time with no
delay; counting at admission reuses the counters that exist.

*Rejected:* account lockout. It hands every attacker a way to lock out every user, and the shaping proposal
excludes it. *Rejected:* counters in the database, so replicas share them: a write per failed attempt and
a new table for a single-instance target; the proposal accepts per-replica limits. *Rejected:* sleeping
before answering instead of refusing: it ties up a goroutine and a connection per attempt, and an attacker
simply opens more connections.

### 8. The client address

`IDP_TRUSTED_PROXIES` is a comma-separated list of addresses and CIDR prefixes (`netip.Prefix`; a bare
address becomes a /32 or /128), default empty. For each request:

1. `peer` = the address of `r.RemoteAddr`.
2. If `peer` is not in a trusted prefix: the client is `peer`. `X-Forwarded-For` is ignored, because
   anyone can send it.
3. Otherwise walk the `X-Forwarded-For` entries from right to left, skipping trusted addresses; the first
   untrusted one is the client. The walk stops at the first entry it cannot parse. If it stops there, or
   runs out of entries without meeting an untrusted one, the client is the **rightmost** entry (the
   address our trusted peer itself saw), or `peer` when the header is missing or its rightmost entry
   cannot be parsed.

Every address is unmapped (`::ffff:198.51.100.9` → `198.51.100.9`) before it is compared or used.

Right to left because each proxy *appends* the address it saw; only the rightmost untrusted entry was
written by a proxy we trust, everything left of it may be invented by the client. The fallback is the
rightmost entry for the same reason. An earlier draft fell back to the *leftmost* parsable entry; in the
dev stack, where the private ranges are trusted, a browser on the LAN at `192.168.1.50` could then send
`X-Forwarded-For: 10.9.9.9`, Traefik would forward `10.9.9.9, 192.168.1.50`, both are trusted, and the
client would be the invented `10.9.9.9`, a new one per request to escape the per-address throttle. With
the rightmost fallback it is `192.168.1.50`, which Traefik wrote.

| peer | `X-Forwarded-For` | `IDP_TRUSTED_PROXIES` | client |
|---|---|---|---|
| `203.0.113.7` | `10.0.0.1` | (empty) | `203.0.113.7` |
| `172.18.0.2` | `198.51.100.9` | `172.16.0.0/12` | `198.51.100.9` |
| `172.18.0.2` | `6.6.6.6, 198.51.100.9` | `172.16.0.0/12` | `198.51.100.9` (`6.6.6.6` was sent by the client) |
| `172.18.0.2` | `10.9.9.9, 192.168.1.50` | the three private ranges | `192.168.1.50` (all trusted: the rightmost) |
| `172.18.0.2` | `198.51.100.9, junk, 10.0.0.5` | the three private ranges | `10.0.0.5` (stops at `junk`, never reads left of it) |

The address is used for the throttle and shown on `/account`; it is never used to build a URL or for any
permission. The dev stack sets `IDP_TRUSTED_PROXIES: 172.16.0.0/12,192.168.0.0/16,10.0.0.0/8`, the private
ranges docker assigns to compose networks, so the throttle sees the browser's address behind Traefik.

**Behind a proxy the setting is required in practice.** The only supported deployment puts idp behind a
reverse proxy that terminates TLS (`deployment/README.md`). With `IDP_TRUSTED_PROXIES` left empty there,
every request's client address is the proxy's, and the per-address throttle counts the whole world as one
client: anyone failing five sign-ins on any name makes *everyone* wait, up to 15 minutes, and one more
failure each time the delay runs out keeps it that way. So:

- `deployment/docker-compose.example.yml` sets `IDP_TRUSTED_PROXIES: 172.16.0.0/12` with a comment (with
  the published port bound to loopback, the proxy's connection arrives from docker's bridge gateway in that
  range), and `deployment/README.md` marks the setting as required behind a proxy;
- when `IDP_TRUSTED_PROXIES` is empty and a request arrives carrying `X-Forwarded-For`, the binary logs
  once per process, at warning level, `msg="request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is
  empty; client addresses are the proxy's" peer=172.18.0.2`. Once, because a client can send the header
  on every request and must not be able to flood the log; only when the setting is empty, because with a
  list configured a stray header from an untrusted peer is an ordinary forgery attempt, not a
  misconfiguration.

*Rejected:* a non-empty default (for example the private ranges, as in the dev stack). On a host where idp
is reached directly, or where untrusted machines share a private network with it, that would let them
forge their address; trusting a hop must be the operator's statement.
*Rejected:* trusting `X-Forwarded-For` unconditionally (anyone could evade the per-address throttle by
sending a new value per request) and the `Forwarded` header (Traefik sends `X-Forwarded-For`; supporting
both is two parsers for one fact).

### 9. Password reset, and the bootstrap administrator's link

**Request** (`auth.Service.RequestReset(login)`, from `/password/forgot`). The handler parses the form,
passes the address throttle (Decision 7), calls `RequestReset` and renders "If the account exists, an
email is on its way." `RequestReset` itself only hands a job to the mailer's tracked background goroutine
(`mailer.Go`, Decision 10) and returns; the handler never touches the database. The job:

1. Looks the name up with `directory.UserByLogin`. Unknown or inactive: nothing more.
2. Runs the shared **send** step for the user (below).

Why the whole request goes to the background, not just the email: the work depends on the account. For
an unknown name it is one `SELECT`; for an active user it is a transaction (delete, insert, commit with an
fsync; on SQLite also the writer lock). That difference is measurable from outside and would tell a
guesser which names exist, exactly what the dummy hash at sign-in (Decision 2) prevents. Moved to the
background, the answer is equally fast whatever the name, and any error (including a database error that
only an existing user can trigger) is logged, never shown.

**Send** (shared by `RequestReset`, `SendReset` and `SendSetPassword`), for one user:

1. In one transaction: if the user's `password_resets` row was created less than a minute ago, stop
   (*one email per user per minute*). Otherwise delete it, and insert a new one with
   `token_hash = hex(SHA-256(token))`, `expires_at = now + 30 min`, where `token` is 32 random bytes in
   base64url.
2. A unique-key violation on that insert (`gorm.ErrDuplicatedKey`, which GORM's `TranslateError` yields on all three dialects) means a concurrent request
   for the same user inserted first: treated exactly like "created less than a minute ago", silently.
   Two forgot posts for alice in the same instant thus send one email, not one email and one error.
3. After commit, the email (Decision 10) is sent, still inside the same background job.

The per-minute rule sits in the shared step on purpose, so it binds every caller: `auth.Service.SendReset(
userID)`, which `admin-api` will call for an administrator holding `credentials` on the user, and
`SendSetPassword` too (for a fresh bootstrap user there is no row, so it never bites there). The
administrator sees neither token nor password. `SendReset` returning before the email is sent is fine for
`admin-api`: it can answer "requested", as delivery is never confirmed anyway.

*Rejected:* applying the minute rule only to `/password/forgot` (an earlier draft): the spec states it
for the user, not for one page, and an administrator clicking "send reset" five times should not send five
emails.

**Use** (`POST /password/reset`, fields `token`, `new`, `repeat`):

1. `CheckNew` the password (12–1024 characters, both fields equal); on failure, the form again.
2. One transaction: find the row by `token_hash` with `expires_at > now`, joined to its user, who must be
   `Active(now)`; `DELETE FROM password_resets WHERE id = ?` and require `RowsAffected == 1` (the README's
   *consume once* convention, with a delete in place of setting `used_at`: of two concurrent submissions
   exactly one deletes the row); update `password_hash`; delete all of the user's sessions; record
   `user.password.set {"via":"reset"}`. A disabled or expired user's link answers like an invalid one: an
   administrator who disables alice should not find that an older link still lets someone set her
   password (it could not sign in, but would be waiting the moment she is re-enabled).
3. 303 to `/login` with "Your password has been set. Sign in with it."

A used, replaced or expired token finds no row and gets "This link is invalid or has expired." Deleting on
use rather than marking `used_at` keeps the table at one row per user with nothing to purge but expired
rows. Ending *all* sessions on reset is the point of a reset: if someone else had a session, they lose it.

**Bootstrap.** `directory.Bootstrap` returns the `admins` group's id when it created the administrator,
`uuid.Nil` otherwise. When it is not nil, `cmd/idp` looks the user up by `IDP_BOOTSTRAP_ADMIN_USERNAME` and
calls `auth.Service.SendSetPassword(user)`: the same send step as a reset, a different template
("An account has been created for you on https://www.idp.acmealias.org …"). It logs
`msg="set-password email queued" username=admin`, never the link. If sending fails, the background job
logs the error and the binary keeps running; the administrator can use `/password/forgot` once mail works. The
token is valid for 30 minutes like any reset link; an operator who misses that window uses
`/password/forgot` the same way.

*Rejected:* printing the link to the log, as the shaping proposal sketched (and as `directory`'s design
anticipated). The link is a credential for an account that is about to become root administrator, and
`AGENTS.md` and `platform`'s *No secrets in logs* both forbid logging tokens. Logs are shipped, retained
and read far more widely than one mailbox. Since SMTP is required anyway, email costs nothing extra.
*Rejected:* a longer validity for the bootstrap link: one rule for every link, and the fallback exists.
*Rejected:* a separate table or token kind for set-password links: it is a reset of a user with no
password.

### 10. Email

**`IDP_SMTP_URL`**, required, one URL like `IDP_DATABASE_URL`:

| Value | Meaning |
|---|---|
| `smtps://idp:secret@mail.example.org` | implicit TLS, port 465 by default, AUTH PLAIN |
| `smtp://idp:secret@mail.example.org:587` | STARTTLS, required: a server not offering it is an error (port 587 by default) |
| `smtp://mailpit:1025?tls=none` | plain text, no credentials allowed (the dev stack) |
| `smtp://idp:secret@relay:25?tls=none` | refused at start: credentials in clear text |

User and password are URL-decoded from the user info; no path is allowed and `tls=none` is the only query
parameter. Validation messages and the start-up log line (`msg="mail" server=mail.example.org:587
tls=starttls`) never contain the password. TLS verifies the server certificate against the system roots
(the image ships `ca-certificates`).

**`IDP_MAIL_FROM`**, default `noreply@` + the host name of `IDP_PUBLIC_URL` **without the port**
(`url.URL.Hostname()`): `noreply@www.idp.acmealias.org` in dev, and `noreply@localhost` for the
`http://localhost:8380` that `platform` allows, not `noreply@localhost:8380`, which `net/mail` refuses
(the default would then fail its own validation and the binary would not start). Parsed with
`net/mail.ParseAddress`, so `idp <noreply@example.org>` works too.

**Mailer** (`internal/mail`): `net/smtp` from the standard library (dial with a 10-second timeout, a
30-second deadline on the whole conversation, `StartTLS`, `PlainAuth`). Three methods: `Send(ctx, msg)
error` delivers one message synchronously; `Go(fn func(ctx context.Context))` runs a job in a goroutine
tracked by a `sync.WaitGroup` and returns at once (the reset jobs of Decision 9 call `Send` from inside
it); `Wait()` is called by `cmd/idp` after the server has shut down, so a job in flight is finished
before exit. A failure is logged as `msg="mail not sent" template=reset user_id=… error=…`, never with the
link or the token. Tests replace the mailer with a recording one behind a two-method interface (`Go`,
`Send`) that `auth` declares.

**Messages**: plain-text `text/template` files embedded from `internal/mail/templates/` (`reset.txt`,
`set-password.txt`), each defining a `subject` and a `body` block. Headers: `From`, `To` (the user's
validated email, which by `directory`'s rules holds no line breaks), `Subject` (`mime.QEncoding`), `Date`,
`Message-ID` (`<random@` + the host name of `IDP_PUBLIC_URL`, no port, `>`), `MIME-Version: 1.0`, `Content-Type: text/plain;
charset=utf-8`, `Content-Transfer-Encoding: quoted-printable`. The link is built from `IDP_PUBLIC_URL`:
`https://www.idp.acmealias.org/password/reset?token=…`. The access log never logs query strings
(`platform`), so the token does not appear there when the link is opened.

*Rejected:* making SMTP optional. Without it, password reset and the bootstrap link do not work, and the
pages would need a second, mail-less behaviour to specify and test. *Rejected:* a mail library
(`go-mail`, `gomail`): `net/smtp` is frozen but complete for submit-one-message, and the headers above are
a dozen lines. *Rejected:* HTML email: more templates, more escaping rules, and no benefit for a link.

### 11. CSRF

Two layers:

1. **`http.CrossOriginProtection`** (Go 1.25+) wraps every page handler. It refuses a non-safe request when
   `Sec-Fetch-Site` is present and not `same-origin` or `none`, or, for browsers without that header, when
   `Origin` is present and its host differs from the request's `Host`. Requests with neither header are
   allowed (non-browser clients cannot be forged by a third-party page). A refusal is 403. Traefik passes
   `Host` unchanged, so behind it the comparison still holds.
2. **A session-bound form token** on the forms that act on the session: `/logout`, `/account/password`,
   `/account/sessions/end`. These exist only for a signed-in user, so the token is always there: `csrf = base64url(HMAC-SHA256(key = raw cookie value, "csrf"))`. Nothing is
   stored: the server recomputes it from the cookie of the request and compares in constant time. Another
   origin cannot read the cookie, so it cannot compute the token. Missing or wrong: 403, nothing changes.
   Rotation at sign-in changes it automatically.

The other forms (`/login`, `/password/forgot`, `/password/reset`) rely on layer 1 only, **whether or not
the request carries a session**. They do not act on a session but on a password or a token, and they are
posted with a session in ordinary use: signing in again while signed in (rotation, and `oidc`'s
`prompt=login` later), or a signed-in user following a reset link. A rule "every post that carries a
session needs the token" would refuse those, and a token rendered only when the page happened to see a
session would break when a session starts in another tab after the form was rendered. So the line is
drawn by *which form*, not by *whether a cookie came along*. A forged post to `/password/reset` would need the reset token, which only the mailbox has; a forged
`/password/forgot` sends the user a mail they did not ask for, at most once a minute; a forged `/login`
("login CSRF", signing the victim into the attacker's account) needs a browser that sends neither
`Sec-Fetch-Site` nor `Origin` on a cross-site POST, which no current browser is.

A form on `/account` rendered before the session rotated in another tab carries a token for the old
cookie; it is refused with 403 and a page saying the form has expired and to reload. Rare, harmless, and
the alternative (accepting stale tokens) defeats the binding.

*Rejected:* a double-submit cookie (`idp_csrf`) to give pre-session forms a token too: a second cookie and
its own lifecycle for a case layer 1 already covers. *Rejected:* a random token stored per session: one
more column, and the HMAC gives the same unpredictability.

### 12. Configuration, in one place

| Variable | Default | Rule |
|---|---|---|
| `IDP_PASSWORD_PEPPER` | required | standard or URL-safe base64, ≥ 32 bytes decoded; never echoed |
| `IDP_PASSWORD_PEPPER_PREVIOUS` | none | same rule; must differ from the current pepper |
| `IDP_SESSION_IDLE_TIMEOUT` | `8h` | positive Go duration, ≤ max age |
| `IDP_SESSION_MAX_AGE` | `168h` | positive Go duration |
| `IDP_TRUSTED_PROXIES` | empty | comma-separated addresses or CIDR prefixes; required in practice behind a reverse proxy (Decision 8) |
| `IDP_SMTP_URL` | required | Decision 10; never echoed (it can carry a password) |
| `IDP_MAIL_FROM` | `noreply@<host name of IDP_PUBLIC_URL, no port>` | an address `net/mail` parses |

All go through `internal/config` and its one error message (`platform`'s *Configuration from the
environment*). Generate a pepper with `openssl rand -base64 32`.

### 13. Packages and wiring

```
backend/internal/auth/
  password.go    Hasher: Hash, Verify (with needsRehash), CheckNew; the dummy hash; the semaphore
  throttle.go    Throttle: Attempt(accountKey, addr, now) (retryAfter), Succeeded; the sweep
  service.go     Service{db, dir, hasher, throttle, mailer, cfg, now}; Login, completeLogin, Session,
                 Logout, Sessions(userID), EndSession, ChangePassword
  resets.go      RequestReset, SendReset, SendSetPassword, ValidResetToken, ResetPassword
  purge.go       PurgeExpired, RunPurge
  model.go       credential, Session (table sessions), passwordReset, errors
backend/internal/mail/
  mail.go        ParseURL (used by config), Mailer: Send, Wait; message building
  templates/     reset.txt, set-password.txt
backend/internal/web/
  web.go         Mount(mux, deps): routes; middleware (headers, session, CrossOriginProtection)
  pages.go       handlers of Decision 5
  csrf.go  clientip.go  returnto.go
  templates/     layout.html, login.html, logout.html, forgot.html, reset.html, account.html, notice.html
  static/        idp.css
```

`internal/server.New(sqlDB, log, mount ...func(*http.ServeMux))` calls each `mount` on its mux, so the
health endpoints and middlewares stay where they are and `web.Mount` adds the pages; `oidc` and
`admin-api` will mount the same way.

`cmd/idp/main.go`, in order: config → logger → database → migrations → `directory.New` → mailer →
hasher → `auth.New` → `Bootstrap`, and when it created the administrator `SendSetPassword` → both purge
goroutines → listener → `server.Run(…, server.New(sqlDB, log, web.Mount(…)))` → after it returns,
`mailer.Wait()` → (deferred) wait for the purges, close the database.

`auth` imports `directory` (lookup by login, `Active`, `Record`, and sets its `EndSessions` hook) and `mail`; `web` imports `auth`;
nothing imports `web` but `cmd/idp`.

### 14. Dev stack and deployment

- `development/docker-compose.yml`: service `mailpit` (`axllent/mailpit`, pinned to the current v1 release at implementation time, from Docker Hub like the
  other upstream images until mirrored), ports `127.0.0.1:8390:8025` (web inbox) and
  `127.0.0.1:8392:1025` (SMTP), Traefik route `mail.${BASE_DOMAIN}` → 8025. The `idp` service gets
  `IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?run through development/dev}`,
  `IDP_SMTP_URL: smtp://mailpit:1025?tls=none`, `IDP_TRUSTED_PROXIES` (Decision 8), and `depends_on`
  mailpit.
- `development/.env.example` gains `IDP_PASSWORD_PEPPER=` (empty, with a comment). `development/dev`'s
  `prepare` fills an empty value once with `head -c 32 /dev/urandom | base64` into the untracked
  `development/.env`, so no pepper is ever committed and nobody is asked for one. Changing it later makes
  every dev password stop working (use `/password/forgot`).
- `dev status` prints `mail https://mail.$BASE_DOMAIN (also http://127.0.0.1:8390)`.
- `docs/development.md`: mailpit in the services and hosts tables; how to sign in as the bootstrap admin
  on a fresh database (open mailpit, follow the link).
- `deployment/README.md` and `deployment/docker-compose.example.yml`: the seven settings;
  `IDP_TRUSTED_PROXIES: 172.16.0.0/12` set in the example and marked required behind a proxy (Decision 8).

## Risks / Trade-offs

- [Throttle counters live in memory: a restart clears them, and several replicas each count separately] →
  the shaping proposal accepts this for a single-instance target; the 12-character minimum is the real
  defence against guessing, the throttle only slows it.
- [Anyone can delay alice's sign-in by up to a minute by failing on her name] → the price of having no
  lockout; capped deliberately low (Decision 7).
- [Losing the pepper makes every password unverifiable] → the deployment README says to back it up with
  the database; users can still recover through the reset flow, which needs no old password.
- [`net/smtp` is frozen upstream] → it is still maintained for security fixes and does what is needed; the
  mailer is one file to swap if that ever changes.
- [Mail in flight at shutdown] → `mailer.Wait()` lets it finish (bounded by the 30-second deadline); an
  orchestrator that kills sooner loses that one email, and the user requests another.
- [`http.CrossOriginProtection` lets requests without `Sec-Fetch-Site` and `Origin` through] → only
  non-browser clients send neither; they cannot be driven by a third-party page, and every form that acts
  on the session also needs the session-bound token.
- [An operator behind a proxy leaves `IDP_TRUSTED_PROXIES` empty, so the address throttle counts everyone
  as one client] → the deployment example sets it, the README marks it required behind a proxy, and the
  binary warns once when it sees `X-Forwarded-For` with the setting empty (Decision 8).

## Migration Plan

`00003_login.sql` runs at the next start; existing users get `password_hash = NULL` and can set one through
`/password/forgot`. There are no installations outside the dev stack yet. The binary now refuses to start
without `IDP_PASSWORD_PEPPER` and `IDP_SMTP_URL`: the dev stack provides both (`dev up` generates the
pepper), the deployment example and README list them. On an existing dev database the bootstrap does not
run again (users exist), so the dev `admin` sets their password through `/password/forgot` and mailpit, or
`dev reset` starts fresh and the set-password email arrives by itself. No down migration (foundation's
rule).

## Open Questions

None.
