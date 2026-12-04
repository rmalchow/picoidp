## Context

**How a sign-up works today** (`backend/internal/auth/signup.go`, spec `openspec/specs/signup`):

1. `POST /signup` (`RequestSignUp`) checks the following: the throttle, sign-up open for the scope, the
   directory's rules, the password rules, and that the username is not taken. It then hashes the password
   with the instance's Argon2id + pepper (`s.hasher.Hash`) and builds a `signupState`:

   ```go
   signupState{ID: uuid.NewV7(), Username: "nina", Email: "nina@example.org",
               DisplayName: "Nina", Hash: "$argon2id$v=19$…", Return: "/oauth2/authorize?client_id=wiki&…"}
   ```

   `sealSignUp` encrypts that with `cfg.Keys.Seal("signup", st, 24h)` and the result is the token. A
   background job (`s.mailer.Go`) takes a slot of the instance-wide cap (30 mails a minute,
   `signupMails.take`) and mails `/signup/verify?token=<sealed>`.
2. `GET /signup/verify` (`OpenSignUp`) opens the seal and runs `signUpCheck`. `POST /signup/verify`
   (`CompleteSignUp`) does the same, verifies the typed password against `st.Hash` (throttled on
   `signup-verify:<st.ID>`), and creates the user with id `st.ID`.
3. **Replay** is caught without any table. `UserCreated(st.ID)` asks whether a `user.create` audit event
   targets that id, and the event outlives the user. A second confirmation of the same link, even after
   the account was deleted, answers "the account exists".

The token is everything at once, so the link measured 894 characters in the dev stack.

**The precedent for the replacement** is `password_resets` (`backend/internal/auth/resets.go`,
`model.go`). `newToken()` returns 32 random bytes as base64url (43 characters) and the hex SHA-256
under which it is stored (`tokenHash`). Lookup is `WHERE token_hash = ? AND expires_at > ?`.
`PurgeExpired` deletes expired rows.

## Goals / Non-Goals

**Goals:**

- A sign-up link of fixed, short length: `https://www.idp.acmealias.org/signup/verify?token=` (50
  characters) plus 43, so 93 in all.
- Unchanged behaviour after the lookup: the same pages, checks, throttles, audit events and approval
  flow. The return target is now always kept.
- Unauthenticated `POST /signup` cannot grow the table faster than it can already make the idp send mail.

**Non-Goals:**

- No admin view or API for pending sign-ups. They are short-lived, and the audit trail starts at
  creation, as today.
- No resend and no "one pending sign-up per address" rule. Each post that gets its mail out is its own
  pending sign-up, as each was its own link before.
- No grace period for links sealed before the upgrade.

## Decisions

### 1. Table `pending_signups`

```sql
CREATE TABLE pending_signups (
  id            TEXT PRIMARY KEY,           -- the id the user will be created with (UUIDv7)
  token_hash    TEXT     NOT NULL UNIQUE,   -- hex SHA-256 of the emailed token
  username      TEXT     NOT NULL,
  email         TEXT     NOT NULL,
  display_name  TEXT     NOT NULL,
  password_hash TEXT     NOT NULL,          -- as it will be stored on the user
  return_target TEXT     NOT NULL,          -- "" when none
  created_at    DATETIME NOT NULL,
  expires_at    DATETIME NOT NULL
);
```

The SQLite version is shown. Postgres follows `postgres/00003_login.sql`'s `password_resets` (`UUID`,
`TEXT`, `TIMESTAMPTZ`). MariaDB follows `mysql/00003_login.sql`: `CHAR(36)` ids, `CHAR(64)` for the token
hash, `DATETIME(6)`, and the `ENGINE=InnoDB … utf8mb4_nopad_bin` line. Its lengths come from `users`
(`VARCHAR(64)` username, `VARCHAR(254)` email, `VARCHAR(128)` display name, `VARCHAR(255)` password
hash) and `VARCHAR(2048)` for `return_target` (`maxReturn` in `web/returnto.go`). That is about 11 KB a
row, under MariaDB's 65 535-byte limit, and the unique `CHAR(64)` index is 256 bytes. The migrations are
Up only, as `backend/migrations/README.md` requires. Its columns are exactly `signupState`'s fields plus
the token hash and the two timestamps. Every timestamp written or compared comes from `s.ts()` / `utc()`,
because SQLite compares timestamps as text, as `resets.go` does.

- **No uniqueness on username or email.** Two people may have pending sign-ups for `nina`, and whoever
  confirms first gets it (`signUpCheck` → "taken" for the other), as with two sealed links today. A
  unique constraint would let anyone block a username for 24 hours with one post, which the stateless
  design's "Nothing stored" scenario exists to prevent.
- **No foreign keys.** Nothing refers to a pending sign-up, and it refers to nothing (the folder is
  decided at confirmation).
- **The row is kept after the user is created** until it expires. Replay then works exactly as now:
  the token still finds the row, and `UserCreated(row.ID)` answers "the account exists". This keeps the
  scenarios "Link used twice" and "Rejected user replays the link".

  Rejected: deleting the row in the creation transaction. That is tidier, but a second click would then
  say "invalid or has expired" instead of "account exists, sign in". A hard-deleted row also says
  nothing about a user deleted since, and that is what the audit check covers.

Rejected: the "consume once" pattern (a `used_at` column set by a conditional UPDATE). Replay is already
answered by the audit check, so a column would only duplicate it. This overturns the archived design's
reason for having no table, "nothing exists before verification". What stays true is that nothing is
*reserved*: a pending row holds no username or address against anyone (above), and it is gone 24 hours
later.

Rejected names: `signups`, too easily read as "users who signed up"; `signup_tokens`, which undersells
that the row holds the whole sign-up.

### 2. The row is written by the mail job, after the cap

`RequestSignUp` keeps its checks and the password hash in the request. Then the background job does
this:

```
take cap slot ──no──▶ (warn once a minute) return        ← nothing stored, nothing sent
     │yes
insert pending_signups row (newToken: token, hash) ──err──▶ log "signup not stored" (no error text), return
     │
send mail with /signup/verify?token=<token> ──err──▶ log, return (the row expires unused)
```

So **rows ≤ cap slots taken ≤ 30 a minute per process**. The cap is counted in memory, so it applies
per replica, and a send that fails after the insert still leaves its row. That is at most 43 200 rows a
day per process, each expiring 24 hours out, so in practice a handful.

A failed insert is logged as the fixed message `signup not stored`, without the error text. MariaDB error
strings can quote the values (`Incorrect string value … for column 'display_name'`), and the GORM
logger filters bound parameters but not the driver's message. The insert runs under a 10-second
`context.WithTimeout`, so a hung database cannot hold `mailer.Wait()` at shutdown. Doing database work
in the mail job has a precedent: `resets.go`'s `send`. `mailer.Wait()` runs before the database is closed
(`cmd/idp/main.go`, deferred calls run in reverse order). The answer to the form does not change: it is the same page whether the job stores
and sends, hits the cap, or fails, so the cap stays invisible, as the spec requires.

Rejected: inserting in the request before the mail job. Rows would then be bounded only by the
per-address and per-email throttle, and a botnet could fill the table with rows whose mail was never
sent. Rejected: a separate row cap. The mail cap already is one.

### 3. Lookup replaces opening the seal

`openSignUp(ctx, token)` becomes a query, returning `(signupState, bool, error)`:
`SELECT … FROM pending_signups WHERE token_hash = tokenHash(token) AND expires_at > now`. Only `gorm.ErrRecordNotFound`
means `SignUpInvalid`, exactly as an altered or expired seal did. Any other error goes up to
`OpenSignUp`/`CompleteSignUp`, so the page is a 500, not "invalid link". The pepper check
(`s.hasher.knows(row.Hash)`) stays. The throttle key `signup-verify:<id>` stays, now the row's id.
`signupState` keeps its shape and is filled from the row, so `signUpCheck` and `CompleteSignUp` are
untouched past the first lines.

A token whose length is not 43 is answered invalid without a query. The character set is not checked:
the lookup is by hash, so a junk token simply finds nothing. No constant-time comparison is needed
either: the comparison is on an indexed SHA-256, whose timing reveals nothing usable.

### 4. The return target is always kept

`maxSignupToken` (1 800) and the second `Seal` without the return target are removed. The return target
was accepted by the return-target rules at `/signup`, so it is at most 2 048 characters
(`maxReturn`), and the column holds that. At confirmation it is accepted again under the rules at that
time (`safeReturn` in `web/signup.go`, unchanged).

### 5. Purge

`PurgeExpired` gains one more statement, the same as for resets:
`DELETE FROM pending_signups WHERE expires_at < now`. It runs on the existing schedule, so the
row count in its log line includes these.

### 6. What the key encryption key no longer covers, and the docs

Purpose `signup` is no longer used. `docs/admin/keys-and-secrets.md` drops sign-up links from the
KEK row ("sealed tokens") and from the table of what a rotation invalidates. It adds that pending
sign-ups hold names, addresses and password hashes for at most 24 hours, in the database, like any user
row. Nothing new is secret: the token is stored only as a hash, as reset tokens are.

The admin docs that describe the old behaviour change with it: `security.md` ("stores nothing until
the link is confirmed"), `operations.md` (the purge row, "never confirmed leave nothing behind", the log
table with `signup not stored`, and an upgrade row for 00017), `configuration.md` (the KEK's sealed tokens),
`mail.md` ("outside the encrypted token"), and `keys-and-secrets.md`. They must also state that pending rows
hold addresses typed by anyone, not only their owners, and that database backups keep them past the 24
hours.

## Risks / Trade-offs

- [Personal data of people who never confirm is now stored, up to 24 hours] → the purge deletes it at
  expiry; it holds what the mail's recipient would have had in the link anyway; documented in the admin
  docs.
- [Links in flight at upgrade break] → 24-hour window, the page says "invalid or expired", signing up
  again works; personal project, no announced compatibility.
- [A database leak exposes pending tokens] → only hashes are stored; a 256-bit token cannot be
  recovered from its SHA-256.
- [`GET /signup/verify` now costs one indexed query, where opening a seal was CPU only] → as
  `/password/reset`; acceptable unthrottled.
- [The mail job now writes to the database] → a failed insert is logged and sends nothing; the user sees
  the usual "check your email" page and can retry. This matches the case where SMTP is down, which also
  fails silently.

## Migration Plan

`00017_pending_signups.sql` in `sqlite`, `postgres` and `mysql`, Up only: one `CREATE TABLE`.
No data migration: sealed links in flight are not converted.
