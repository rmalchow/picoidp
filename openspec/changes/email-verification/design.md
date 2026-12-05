## Context

### Where an address comes from today, and who reads it

A user's address lives in `users.email` (with `users.email_key`, the case-folded copy that carries the
uniqueness index). It is set in exactly four places:

| how | code | who chose the address | proof that mail reaches it today |
|---|---|---|---|
| administrator creates a user | `directory.CreateUser` via `POST /api/folders/{id}/users` | the administrator | none |
| bootstrap creates the first administrator | `directory.Bootstrap` (`IDP_BOOTSTRAP_ADMIN_EMAIL`) | whoever wrote the settings | none — but a set-password mail is sent at once |
| sign-up creates a user | `directory.SignUpUser`, called by `auth.CompleteSignUp` | the person signing up | **yes**: the sign-up link was mailed there and had to be opened |
| administrator changes an address | `directory.UpdateUser` via `PATCH /api/objects/{id}` (since `email-admin-only` the only path) | the administrator | none |

And it is read in three places that matter here:

- **The self-service reset** (`auth.RequestReset`, `backend/internal/auth/resets.go`): `/password/forgot`
  takes a username or address, and in a background job (so the answer is the same and equally fast
  either way) looks the user up and, if active, mails a `/password/reset?token=…` link to `u.Email`.
- **The administrator's reset** (`auth.SendReset`, called by `passwordReset` in
  `backend/internal/web/admin_creds.go`) — same link, on behalf of an administrator, audited as
  `user.password.reset.request`. The bootstrap uses `auth.SendSetPassword`, same link, other wording.
- **OIDC claims** (`scopeClaims` in `backend/internal/oidc/claims.go`): with scope `email`, the ID
  token and userinfo carry `email` and `email_verified: true` — a constant.

### The takeover (finding S1) as a worked example

dora holds `write` on the folder `staff` (recursive), meant for fixing names; she does **not** hold
`credentials` there, which is the permission for sending resets and removing second factors.

1. dora: `PATCH /api/objects/{alice}` `{"email":"dora@evil.example"}` → 200 (`write` suffices).
   `UpdateUser` records `user.update` and calls the `EmailChanged` hook, which deletes alice's pending
   reset token if any (so an old link cannot be used).
2. dora, signed out, on the public page: `/password/forgot` with `alice` → "If the account exists, an
   email is on its way." The link goes to `dora@evil.example`.
3. dora sets a new password and signs in as alice (alice's second factor, if any, still stops step 3
   — but alice's TOTP does not exist for most users).

After this change, step 1 also sets `alice.email_verified = false`; step 2 sends nothing (still the
same answer); dora is stuck. dora cannot fix that herself: she cannot send an administrator reset
(`credentials` needed, Decision 9), there is no button to mark an address verified (Decision 10), and
the verification code goes only to a browser that completed alice's sign-in (Decision 3). The one
remaining thread is the link — see Risks.

### What exists to model the new step on

The **second-factor step** (`backend/internal/auth/pending.go`, `backend/internal/web/mfa.go`): after a
correct password of a user who has TOTP or a passkey, `auth.Login` returns no session but a **pending
sign-in** — a small JSON struct (`pendingState`: user id, SHA-256 fingerprint of the password hash
that was checked, return target, passkey-only flag) **sealed** with `kek.Keyring.Seal` (encrypted and
authenticated under a key derived from `IDP_KEY_ENCRYPTION_KEY`, with an expiry inside) and set as the
cookie `__Host-idp_mfa` for 5 minutes. `/login/mfa` opens it, re-checks the user is active and the
password hash unchanged (`openPending`), checks the factor and then calls `completeLogin`, which creates
the `sessions` row. No server-side state exists for the pending sign-in; a stolen cookie is useless
after 5 minutes and is worthless without the factor.

The **reset token** (`password_resets`: one row per user, `token_hash` SHA-256 of a 256-bit token,
30 minutes, one mail per user per minute — the `send` function deletes and recreates the row unless the
current one is under a minute old).

**Recovery codes** (`recovery.go`, `codeHash`): short codes stored as an HMAC under a key derived from
the key encryption key (`Keyring.HMAC`), because a plain SHA-256 of a code from a small space can be
reversed by trying every value.

## Goals / Non-Goals

**Goals**

- A per-user verified flag, set only by proof of mail receipt, cleared by every address change.
- Nobody reaches a session with an unverified address.
- The public reset only mails verified addresses, without revealing which are.
- Honest `email_verified` claim.
- Administrators see the flag; nobody can set it by hand.

**Non-goals**

- A user-initiated "change my address" flow (enter new address, confirm by mail). My profile does not
  change the address (`email-admin-only`).
- A "verify now" button in My profile for a user who is signed in but unverified (Decision 12).
- Gating existing sessions or authorization requests on the flag (Decision 6).
- Notifying the old address of a change.
- Revoking refresh tokens on email change (finding S2 is a separate matter).

## Decisions

### 1. One boolean column; one table for the pending code-and-link

```sql
-- postgres
ALTER TABLE users ADD COLUMN email_verified BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE email_verifications (
  id          UUID PRIMARY KEY,
  user_id     UUID        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
  code_hash   TEXT        NOT NULL,          -- hex HMAC-SHA256(kek subkey "email-code", user id || code)
  token_hash  TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the emailed link token
  created_at  TIMESTAMPTZ NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL
);
```

SQLite: `INTEGER NOT NULL DEFAULT 0`, `TEXT`/`DATETIME` as in `00003_login.sql`. MariaDB:
`BOOLEAN NOT NULL DEFAULT FALSE`, `CHAR(36)`/`CHAR(64)`/`DATETIME(6)`, `ENGINE=InnoDB … utf8mb4_nopad_bin`,
`IF NOT EXISTS` on each statement as in `00016_self_signup.sql` (MariaDB commits each DDL at once, so a
rerun after a half-done migration must pass the finished steps). The number is `00018`, after
`00017_pending_signups.sql`; `internal/db/migrations/parity_test.go` checks the three directories stay
in step. Existing rows get `false` by the default (owner's decision).

`directory.User` gains `EmailVerified bool \`gorm:"column:email_verified"\``. The flag is a directory
attribute — it describes the address, and `UpdateUser` must clear it in the same row update that
changes the address — while the pending code-and-link is an `auth` table next to `password_resets`.

Rejected:

- **A timestamp `email_verified_at`** instead of a boolean. More informative, but the owner asked for a
  boolean and the audit trail (`user.email.verified`, Decision 8) already records when.
- **Reusing `password_resets` with a `kind` column.** A user can have a pending reset and a pending
  verification at once (an administrator sends a reset while the user waits for a code); the
  `UNIQUE (user_id)` index there would make them evict each other, and the reset table would grow a
  code column it never uses.
- **No table: code inside the pending cookie** (the cookie holds the code's HMAC; the server checks the
  posted code against it). It would work for the code but not for the link, which must be usable from
  another device and consumable once, and a cookie cannot be voided by an email change. Since the link
  needs a row anyway, the code shares it.

### 2. When the flag changes

| event | code | flag | audit |
|---|---|---|---|
| administrator creates a user | `CreateUser` | false | `user.create` (as today) |
| bootstrap | `Bootstrap` → user row | false | `directory.bootstrap` (as today) |
| sign-up link confirmed | `SignUpUser` (inside `CompleteSignUp`'s transaction) | **true** | `user.email.verified` `{"via":"signup"}` |
| password set through `/password/reset` (forgot, administrator's reset, bootstrap's set-password) | `ResetPassword` | **true** | `user.email.verified` `{"via":"reset"}` (only if it was false) |
| correct code at `/login/email` | new `auth.VerifyCode` | **true** | `{"via":"code"}` |
| link confirmed at `/login/email/verify` | new `auth.VerifyLink` | **true** | `{"via":"link"}` |
| address changed by an administrator | `UpdateUser` | **false** | `user.update`, its `changes` gaining `"email_verified": [true, false]` |
| password changed in My profile | `ChangePassword` | unchanged | — |

Every transition to true also deletes the user's `email_verifications` row (the pair is used up, or
no longer needed). The address-change transition extends the existing `EmailChanged` hook
(`auth.New`), which already deletes `password_resets`, to delete `email_verifications` too; setting the
flag itself happens in `UpdateUser`'s row update, so it cannot be forgotten by another caller.

Why a reset verifies: the reset token is mailed to the address stored at the time, and the
`EmailChanged` hook voids it if the address changes before it is used. Using it therefore proves the
current address received mail — the same proof as a verification code. This is how users created by an
administrator (who receive a set-password mail, `mail.SetPassword`) are verified without ever seeing
`/login/email`.

Why the sign-up verifies even when approval is required: the user is created at `CompleteSignUp`, after
the link was opened; approval is about whether the person is let in, not whether the address works.

"Changes" is byte-inequality, as `UpdateUser`'s `setStr` decides today: `Alice@Example.org` →
`alice@example.org` is a change and clears the flag. Rejected: **keeping the flag when only the case
changed** — mail systems may treat local parts case-sensitively, and an administrator re-spelling an
address is rare enough that one more verification costs nothing.

### 3. The gate: one place where every sign-in ends

Today three functions end in `completeLogin`: `Login` (no second factor), `SecondFactor` (correct
factor), `PasskeyLogin` (passwordless). `CompleteSignUp` also calls it, but its user is always verified
(Decision 2). The change puts one function in front of the first three:

```go
// finish completes a sign-in: a session for a verified address, otherwise the email
// verification step (a sealed pending verification, and a code-and-link mail).
func (s *Service) finish(ctx context.Context, u directory.User, fp *[32]byte, amr, ret string,
	client Client, prevCookie string) (Outcome, error)
```

`Outcome` gains a third field, `Verify string` (the sealed pending verification), beside `Cookie` and
`Pending`. `SecondFactor` and `PasskeyLogin` return an `Outcome` instead of a bare cookie, and
`PasskeyLogin` takes the return target (today `web.passkeyLogin` keeps it to itself, because the
session needs nothing of it; the pending verification does). The web handlers (`login`, `mfa`,
`passkeyLogin` in `backend/internal/web/pages.go` and `mfa.go`) gain one case each:
`out.Verify != ""` → set `__Host-idp_verify`, clear `__Host-idp_mfa` where set, redirect to
`/login/email`.

The **pending verification** is modelled on the pending sign-in:

```go
type verifyState struct {
	User   uuid.UUID `json:"user"`
	FP     []byte    `json:"fp,omitempty"` // SHA-256 of the verified password hash; empty after a passkey alone
	AMR    string    `json:"amr"`          // "pwd", "pwd otp mfa", "pwd hwk mfa", "hwk mfa" or "hwk"
	Return string    `json:"return"`
}
```

sealed under purpose `"email-pending"` for `VerifyTTL = 30 * time.Minute`. Opening it re-checks: user
exists and is active; if `FP` is set, the stored password hash still has that fingerprint (so a
password reset by the real owner kills an attacker's pending verification, as it does for `/login/mfa`).
Completing calls `completeLogin(ctx, u, fp, st.AMR, …)`, so the session records the methods actually
used: a user who signed in with password and TOTP gets a session with `pwd otp mfa` and level `mfa`,
not a downgraded `pwd`. The address verification adds no method — it is not an authentication factor.

The code is checked **only** together with a valid pending verification: there is no form that takes a
code without one. That is what makes the code safe against dora: she would need alice's password (and
second factor) to get the cookie that lets her type the code.

Worked example (bob: no second factor, unverified, wants the wiki):

| step | request | answer |
|---|---|---|
| 1 | `GET /oauth2/authorize?client_id=wiki…` | 302 `/login?return=/oauth2/authorize?client_id=wiki…` |
| 2 | `POST /login` bob + password | `finish`: unverified → row in `email_verifications` (code `482913`, token), mail queued; `Set-Cookie: __Host-idp_verify=…; Max-Age=1800`; 302 `/login/email` |
| 3 | `GET /login/email` | page: "We sent a message to b\*\*\*@example.org. Enter the code from it, or follow its link." Code field + "Continue"; "Send a new message" |
| 4a | `POST /login/email` `code=482913` | flag true, row deleted, `user.email.verified {"via":"code"}`; session (`pwd`); pending cookie cleared; 302 to step 1's URL |
| 4b | bob opens the mail on his phone, `GET /login/email/verify?token=…`, presses "Confirm address" | flag true; phone has no pending cookie → "Your address is verified. Sign in to continue." (link to `/login`) |
| 5b | back on the laptop: "Continue" with empty code on `/login/email` | flag already true → session, 302 to step 1's URL |

Rejected:

- **Gating in `completeLogin` itself.** It is also the sign-up's session maker, and it has no return
  target or methods to seal; the gate would have to reach back into each caller's state.
- **Reusing `__Host-idp_mfa`** with a "stage" field. One cookie name less, but `/login/mfa` and
  `/login/email` would each have to tell the other's state apart, and the lifetimes differ (5 vs 30
  minutes, Decision 4). Two purposes, two cookies, no cross-talk.
- **A server-side pending row** (or a session row with a "restricted" flag). Every place that reads
  `sessions` would have to learn about restricted sessions; the sealed cookie keeps the rule "no
  session row without passing every gate".
- **Gating before the second factor** (send the mail right after the password). It would mail on a
  password alone — a password guesser could trigger mails — and the second factor would then come after
  the code, two interruptions instead of one.

### 4. Lifetimes and limits

| what | value | why |
|---|---|---|
| pending verification cookie | 30 minutes from the sign-in, not extended | as long as the code; long enough for slow mail. Rejected: extending on resend (a pending state that never ends needs a reason; signing in again is cheap and sends a fresh code if the last is over a minute old) |
| code and link | 30 minutes, one pair per user, used up together | the owner's "e.g. 30 minutes"; same as reset links |
| code | 6 decimal digits, `crypto/rand` | short enough to type from a phone. 10⁶ values against at most 5 fast guesses then delays doubling to 15 minutes, per user (below): far below 1 % per code lifetime |
| resend | one mail per user per minute, whoever causes it (a sign-in or "Send a new message") | the reset's rule, and the same mechanism: `send`'s "current row under a minute old → keep it, send nothing" |
| code guesses | throttle key `mfa:email:<user id>` and the client address | see below |

**Throttle key.** `Throttle` (`throttle.go`) gives keys starting with `mfa:` the second-factor
treatment: cap 15 minutes, forgotten only on success or after 24 hours. The new key reuses that by
its prefix — no throttle code changes — but is its own count. Rejected: **sharing the user's
second-factor key `mfa:<user id>`**: a correct TOTP clears that key, so someone holding alice's
password and authenticator could reset the code counter every 30 seconds and get five fresh guesses
each time.

The client-address count is the shared one of sign-in (an address guessing codes is as suspicious as one
guessing passwords).

### 5. The code's and token's stored form

Token: SHA-256 hex, exactly as `password_resets.token_hash` (`newToken`, `tokenHash` in `service.go`):
256 random bits cannot be guessed back from a hash.

Code: `hex(Keyring.HMAC("email-code", userID || code))`. A plain SHA-256 of a six-digit code is reversed
by computing a million hashes; the HMAC needs the key encryption key, which a database dump does not
contain (the same reasoning as recovery codes, `codeHash`). Binding the user id makes a code useless for
another user's row. A rotation of the key encryption key voids pending codes; they live 30 minutes, and
the link (SHA-256) still works.

Rejected: **Argon2id for the code** — a deliberately slow hash per guess for a value that lives 30
minutes and is already rate-limited; the HMAC gives the same protection against a dump.

### 6. Only new sign-ins are gated

The gate sits at the end of a sign-in. It does **not** touch:

- **Existing sessions.** After the upgrade, sessions of users now unverified keep working until they
  end; after an administrator changes alice's address, her running session continues. The next sign-in
  asks.
- **Authorization requests with an existing session.** `/oauth2/authorize` does not check the flag; the
  ID token then says `email_verified: false`, which is the honest answer to the application.

Rejected: **ending a user's sessions on email change** — not asked; it would log a user out because an
administrator fixed a typo, and the claim already tells applications the truth. **Refusing
authorizations of unverified users** — the same: the gate is about the sign-in, and applications that
care read the claim.

### 7. The link: show a form on GET, act on POST

`GET /login/email/verify?token=…` shows "Confirm your address" with one button; only
`POST /login/email/verify` (the token in a hidden field) verifies. This is the sign-up link's pattern
(signup spec, "Link opened by a mail scanner"): mail gateways that pre-open links for malware scanning
would otherwise use up the single-use link before the person clicks it, and the person would find
"invalid or expired". The owner's "click the link in the email" stays true, with one button press more.

After the POST:

- the browser holds `__Host-idp_verify` for the **same** user, valid → complete it like a correct code
  (session, clear cookie, redirect to its return target);
- otherwise → notice page "Your address is verified. Sign in to continue." with a link to `/login`,
  carrying `?return=` from that cookie when it opens for the same user but cannot be completed (e.g. its
  password fingerprint no longer matches). The return target is "known" only from the cookie; the
  `email_verifications` row stores none.

A cookie for a **different** user (two people sharing a browser) is ignored: the link verifies its own
user's address and never completes someone else's sign-in.

Rejected:

- **GET verifies at once.** One click less, but scanners would consume links.
- **Storing the return target in `email_verifications`** so the other device could continue to the
  application. A column for a convenience on the less common path; the other device is not signed in
  anyway, so it would still have to sign in.

### 8. Audit

`user.email.verified`, target the user, actor the user (`actorOf(u)`, as `user.password.set` via
reset), detail `{"username": …, "via": "signup"|"reset"|"code"|"link"}`, in the transaction that flips
the flag. Recorded only on the transition false → true: a reset by an already-verified user records the
usual `user.password.set` only. The detail never holds the code, the token or the link (directory spec,
"Audit trail": no secrets). The address is not in the detail either; the preceding `user.update` or
`user.create` names it.

The clearing is not a separate event: it is part of the `user.update` that changed the address,
listed in its `changes` (`"email_verified": [true, false]`), so the audit view shows both in one row.

### 9. The administrator's reset already requires `credentials`

The owner asked to check. `passwordReset` in `backend/internal/web/admin_creds.go`:

```go
obj, set, ok := h.target(w, r, a, "id", directory.KindUser)
if !ok || !need(w, set, access.Credentials) {
```

and the admin-api spec's table says "Send a password reset, remove a user's second factors —
`credentials` on the user". So a `write`-only delegate cannot send a reset; nothing to change in code.
The delta adds the scenario "Reset with write only" → 403 so that this stays pinned by a test
(`admin_test.go`), and states that the administrator's reset is sent whether or not the address is
verified — it must be, since it is how administrator-created users (unverified by Decision 2) get their
first password. The combination `write` + `credentials` stays "acting as the user"
(`docs/admin/security.md` already says so).

### 10. No way to mark an address verified by hand

Neither the admin API nor the admin app can set the flag. `PATCH /api/objects/{id}` with
`email_verified` is refused with 400 like any field it does not know (the admin API decodes with
`DisallowUnknownFields`); the same holds for `PATCH /api/me`. Rejected (owner's decision): **an
administrator toggle** — dora with `write` would change the address and then tick "verified", and S1
is back. **A toggle requiring `credentials`** — someone with `credentials` can already send a reset,
whose use verifies; a toggle would only add a path that skips the proof.

### 11. What the admin app and profile app show

- Admin API: `email_verified` (boolean) on every user object (`objectsJSON`) and on readable user
  references (`refsJSON`, used by a group's members and session roots) — the same audience that sees
  the address itself.
- Admin app: `rules.ts` gets nothing new beyond a check `o.email_verified === false`. The user page
  (`object-pane.ts`) shows a `pill warn` "Unverified" (tooltip: "The address has not been confirmed
  since it was last set") beside the name after the factor pills, and the same pill beside the Email
  field in `user-attrs.ts`, in view and edit mode alike (Attribute display: a state the form never
  edits is a pill). The Users list (`object-list.ts`) and a group's Members list (`relations.ts`) show
  it after the factor pills. A verified address shows nothing: the normal case needs no mark.
- Profile app (`profile.ts`): under the email, beside the existing hint "Only an administrator can
  change this.", a small pill "Verified" or "Not verified". No action.

Rejected: **a "Verified" pill on every verified user in the admin app** — noise on every row for the
common case. **Hiding the flag from delegates without `credentials`** — the flag is not secret, and
whoever may read the address may read whether it works.

### 12. No "verify now" in My profile

A signed-in user with an unverified address (an existing session after upgrade, or after an
administrator's change) is not offered verification in My profile. Their next sign-in does it. Rejected:
**`POST /api/me/email/verify`** — a new self-service endpoint, a second code-entry surface to throttle
and test, for a state that ends at the next sign-in anyway.

### 13. The page and the mail

`/login/email` (template `email.html`) is a normal page: `page()` headers, the `csp` without scripts
(not in `scripted`), the theme of its return target as other sign-in pages. One form posting to
`/login/email` with `code` and a "Continue" button; a second form posting `resend=1`. Answers:

| situation | status | page |
|---|---|---|
| correct code, or address verified meanwhile | 302 | return target |
| wrong or empty code, address unverified | 401 | same page, "That code was not accepted." |
| throttled | 429 | the throttle notice, `Retry-After` |
| resend | 200 | same page, "If a minute has passed since the last message, a new one is on its way." |
| no valid pending verification | 302 | `/login` (cookie cleared) |

Both forms rely on the cross-origin check only (`http.NewCrossOriginProtection`, already wrapping
every page route), like `/login/mfa`: there is no session to bind a token to.

**Masking the address**: first character of the local part, `***`, `@`, full domain:
`bob@example.org` → `b***@example.org`. The domain stays readable on purpose: alice, seeing
`a***@evil.example`, notices that her address was changed. The person on this page has passed the
password and second factor, so the domain reveals little. Rejected: **the full address** (a
shoulder-surfer or a stolen password learns it); **masking the domain too** (alice could not notice a
changed address).

**Mail** `backend/internal/mail/templates/verify-email.txt`, plain text, embedded like the others, as
template constant `mail.VerifyEmail`:

```
{{define "subject"}}Confirm your address for {{.Issuer}}{{end}}
{{define "body"}}Hello {{.Name}},

to finish signing in to {{.Issuer}}, confirm that this address is yours.

Your code: {{.Code}}

Or open this link within 30 minutes:

{{.Link}}

The code and the link work once. If you did not just sign in, ignore this
email and tell your administrator: someone knows your password.
{{end}}
```

`Name` is the display name an administrator or the user themselves set; the sign-up email's rule "no
value entered on the form" is about strangers signing up, and verification mails go only to existing
users. The code is not in the subject, so it does not show on a lock screen notification. Logged as
`mail sent` with the template and user id only (authentication spec, "Email delivery").

### 14. Users without an address

Cannot occur. `users.email` is `NOT NULL` (migration `00002_directory.sql`) and
`directory.ValidateEmail` requires 1 to 254 characters on every create and update. So the gate never
meets a user it cannot mail; no branch for it.

### 15. `/password/forgot` keeps its single answer

`RequestReset` already answers before doing anything and does the lookup in `s.mailer.Go`. The flag
check goes into that background job (`if u.Active(now) && u.EmailVerified { s.send(…) }`), so the
response — content, status and timing — is the same for unknown, unverified and verified users.
`SendReset` (administrator) and `SendSetPassword` (bootstrap) do not check the flag.

## Risks / Trade-offs

- **The link verifies without the signed-in browser.** Owner's decision: following the link verifies
  the address even on another device. Consequence: dora (holding `write` on alice) sets alice's address
  to `dora@evil.example` and waits; when alice next signs in, the verification mail goes to dora; dora
  confirms the link — the flag is now true for dora's address — and `/password/forgot` for `alice` mails
  dora. That needs alice to sign in (correct password and second factor) during the 30 minutes, and
  alice sees `d***@evil.example` on the page and cannot continue (she never gets the code). It is far
  narrower than S1 today, but not closed. The compact fix would be "the link verifies only in a browser
  holding the user's pending verification", i.e. no cross-device link. **Flagged for the review pass**,
  not decided here.
- **Existing users must verify once, and cannot self-reset until they have.** A user who forgot their
  password and never signed in since the upgrade needs an administrator's reset (which verifies). The
  upgrade notes in `deployment/README.md` say so.
- **Mail outage blocks sign-in of unverified users.** Today a broken SMTP server only breaks resets;
  after this change it also stops every unverified user at `/login/email`. Verified users are not
  affected. `docs/admin/mail.md` says so.
- **An administrator's typo locks the user out until fixed.** A wrong address cannot be verified; the
  user sees the masked wrong address and can tell the administrator.
- **Applications see `email_verified: false` for existing users until their next sign-in.**
  Applications that refuse unverified addresses will refuse them for that time.

## Migration Plan

`00018_email_verification.sql` in `sqlite`, `postgres`, `mysql`: the column with default false, the
table. No data migration (everyone starts unverified, owner's decision). Down migrations are not
written (the project's migrations have none). Rollback: deploy the previous binary — it ignores the
column and the table.
