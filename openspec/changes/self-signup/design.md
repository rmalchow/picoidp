## Context

### Where things stand after `sign-in-policy` (B1)

- **The settings row.** Table `settings` (`backend/migrations/<dialect>/00014_settings.sql`), one row for
  the **default** under the nil UUID (`directory.DefaultSettingsID`) and at most one per **client**,
  keyed by the client's object id. A *scope* is "the default" or "one client". The row has two groups
  of columns: the login theme (`wordmark`, `heading`, …) and, since `00015_sign_in_policy.sql`, the
  **sign-in policy**: `require_mfa`, `require_passkey` (nullable booleans; `NULL` inherits) and, on the
  default only, `overridable`, a space-separated list of the fields clients may set
  (`'require_mfa require_passkey'`).
- **The override rule** (`directory.Effective`, `backend/internal/directory/policy.go`), per field `f`:
  if `f` is not in the default's `overridable`, the default's value applies and the client's own value is
  kept but ignored; else the client's own value when set; else the default's; an unset default is the
  built-in value. `directory.Locked(def)` lists the fields a client may not set. A `PATCH` setting a
  locked field to a new non-null value is `409 locked`; `null` is accepted (B1 design Decision 10).
- **One read path.** `readSettings(ctx, clientID, slug)` (`settings.go`) is the only query of the table;
  `Settings`, `SettingsPair`, `PageSettings`, `PolicyFor`, `PolicyBySlug` wrap it, so that B3 can lay
  configured values over the stored ones in one place.
- **B1 prepared for this change** (its Decision 16): "B2 appends `allow_signup`, `require_approval`,
  `signup_folder_id` to `PolicyFields`, their columns to `Policy` and `settingsCols` (its own
  migration), their rows to `Effective`, to the API objects and to the editor. `overridable` and the lock
  rule need no change." In code: `directory.PolicyFields`, `Policy`, `settingsCols`, `Effective` /
  `SignInPolicy`, `PolicyPatch`, `UpdatePolicy`; in the web layer `policyAnswer` and `patchPolicy`
  (`web/admin_policy.go`); in the admin app `PolicyField`, `POLICY_FIELDS` (`admin-api.ts`) and
  `policy-editor.ts`.

### How "active" is decided today

`directory.User.Active(now)` (`directory/model.go`) is `Enabled && (ExpiresAt == nil || ExpiresAt > now)`.
It is *the* rule: every place that lets a user in calls it, and three SQL statements repeat it.

| Where | What it decides |
|---|---|
| `auth.Login` (`auth/service.go`) | a password sign-in succeeds |
| `auth.Session`, `SessionValid`, `UseSession` | a session cookie is still good (else deleted) |
| `auth.openPending` (`pending.go`) | a pending second-factor sign-in can be completed |
| `auth` passkey sign-in (`passkeys.go`) | a passkey alone signs in |
| `auth.RequestReset`, `validReset` (`resets.go`) | a forgot-password mail is sent, a reset link works |
| `web.passwordReset` (`admin_creds.go`) | an administrator may send a reset (else `409 inactive`) |
| `oidc.Admitted` (`oidc/gate.go`) | the client gate: authorization, code exchange, refresh, userinfo, introspection |
| `oidc.Applications` | "My applications" |
| `directory.Avatar` (`avatar.go`) | an avatar is served (rebuilds a `User` from two columns) |
| SQL in `auth.PurgeExpired` (`purge.go`) | sessions of inactive users are purged |
| SQL in `directory.filtered` (`search.go`) | the Users list hides inactive users unless `inactive=1` |
| `web/admin.go` `listJSON`, `refsJSON` | the `active` flag in API answers |

### What a user can reach: the folder line

A user's **principals** (the identities an ACL entry or a client's "Who may sign in" can name) are not
just the user: `access.expand` (`backend/internal/access/principals.go`) returns the user, the groups
they are an unexpired member of, and **every folder on the path of the user and of each group, up to
the root**. Call that list of folders the **folder line**: for a user in `/people/signups` it is the
root, `/people` and `/people/signups`. `directory.FolderLine(tx, folderID)` (`clients.go`) reads it
from the folder's materialized path.

Concretely, in a directory where the client `wiki` lists the folder `/people` under "Who may sign in"
and the folder `/` holds a recursive `read` entry on the folder `/handbook`:

| New user created in | wiki admits them? | they can read `/handbook`? |
|---|---|---|
| `/people/signups` | yes: `/people` is on their folder line | yes: `/` is on it |
| `/signups` | no | yes |

So **a new account is never "granted nothing"**: it holds at once whatever its folder line holds.
This change writes no entry and no membership for the new user, but it must say so, and the admin app
must show where sign-up leads (Decision 20).

### Mail and sealing today

- `internal/mail` renders plain-text templates (`templates/reset.txt`, `set-password.txt`), each with a
  `subject` and a `body` block over `Data map[string]string`. `IDP_SMTP_URL` is required, so mail always
  works. `auth` sends through `Mailer.Go` (background) and logs `template` and `user_id`, never links.
- `kek.Keyring.Seal(purpose, v, ttl)` / `Open` produce and read an encrypted, authenticated token bound
  to a *purpose* string. The pending second-factor cookie uses purpose `mfa-pending` and five minutes.
- The throttle (`auth/throttle.go`) counts attempts in memory per account key and per address key
  (`AddrKey`: an IPv4 address, or an IPv6 /64), five free, then one second doubling up to one minute per
  account and fifteen minutes per address.

## Goals / Non-Goals

**Goals:**

- `allow_signup`, `require_approval`, `signup_folder_id` on the default and per client, under B1's
  override rule and lock (proposal § 1–2, § 4 last bullets).
- `/signup` with a sealed 24-hour verification link; the user created only at verification, in the
  effective sign-up folder; throttling; mails (§ 4).
- Approval: awaiting users cannot sign in; approvers are mailed; `POST /api/users/{id}/approve`; the
  approved user is mailed; Users list filter and pill (§ 5).
- Admin app rows and warnings (§ 6, sign-up rows).
- Every read of the new fields through `readSettings` (ready for B3).

**Non-Goals:**

- Configuration by file or environment (B3). This change notes where B3's folder-path lookup goes
  (Decision 19).
- Granting access on sign-up beyond what the sign-up folder's line already holds (no ACL entry and no
  group membership is written for the new user; the proposal rejects it), invitations.
- A CAPTCHA (rejected by the proposal).
- A rejection mail (Decision 13).
- Self-service deletion of an unapproved account.

## Decisions

### 1. Migration `00016_self_signup.sql`: four columns, existing users backfilled

```sql
-- postgres/00016_self_signup.sql
-- Self sign-up (openspec/specs/signup). Three more fields of the sign-in policy group of the settings
-- row; NULL inherits (on a client the default's value, on the default the built-in: off, no folder).
-- signup_folder_id has no foreign key on purpose: a deleted folder leaves sign-up closed for the
-- scopes using it (design.md Decision 3).
-- users.approved_at: when the user was approved; NULL = awaiting approval. Existing users were
-- created by an administrator or the bootstrap and count as approved when they were created.

-- +goose Up
ALTER TABLE settings ADD COLUMN allow_signup     BOOLEAN;
ALTER TABLE settings ADD COLUMN require_approval BOOLEAN;
ALTER TABLE settings ADD COLUMN signup_folder_id UUID;
ALTER TABLE users    ADD COLUMN approved_at      TIMESTAMPTZ;
UPDATE users SET approved_at = created_at WHERE approved_at IS NULL;

-- mysql/00016_self_signup.sql  (same header, plus the rerun note of 00013/00015)
-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS allow_signup     BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_approval BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS signup_folder_id CHAR(36) NULL;
ALTER TABLE users    ADD COLUMN IF NOT EXISTS approved_at      DATETIME(6) NULL;
UPDATE users SET approved_at = created_at WHERE approved_at IS NULL;

-- sqlite/00016_self_signup.sql
-- +goose Up
ALTER TABLE settings ADD COLUMN allow_signup     INTEGER;
ALTER TABLE settings ADD COLUMN require_approval INTEGER;
ALTER TABLE settings ADD COLUMN signup_folder_id TEXT;
ALTER TABLE users    ADD COLUMN approved_at      DATETIME;
UPDATE users SET approved_at = created_at WHERE approved_at IS NULL;
```

**Existing users: backfilled, not defaulted.** The task asked to decide. Three ways to make every
existing user count as approved:

| Way | Effect on existing rows | Effect on a future code path that forgets the column |
|---|---|---|
| **Backfill** `UPDATE … SET approved_at = created_at` (chosen) | approved at the time they were created | the user is created **awaiting**: fails closed, and the first test notices |
| `DEFAULT CURRENT_TIMESTAMP` | approved at migration time | the user is silently approved: fails open |
| an inverted flag `awaiting_approval BOOLEAN NOT NULL DEFAULT false` | not awaiting | silently approved: fails open; and no time is kept |

The backfill also follows the migration conventions (`backend/migrations/README.md`: timestamps "set by
Go, never by `DEFAULT now()`; no SQL date functions"). `created_at` is a truthful value: an
administrator-created user is approved by the act of creating it. The `UPDATE` is re-runnable (`WHERE
approved_at IS NULL`), which the MariaDB rerun rule needs.

In Go, every creation outside sign-up sets `ApprovedAt = CreatedAt`: `directory.CreateUser` (admin app
and API), `directory.Bootstrap`. A store test asserts it for both, so the fail-closed default never
bites a legitimate path unnoticed.

- **No index on `approved_at`.** The only query filtering on it is the "Awaiting approval" list
  (Decision 15), which is already narrowed by the caller's scope; awaiting users are few.
- **`VARCHAR(255)` for `overridable`** (B1) holds all five names (`require_mfa require_passkey
  allow_signup require_approval signup_folder_id`, 76 characters): no change to that column.

### 2. The policy group in Go

```go
// directory/policy.go
type Policy struct {
	RequireMFA      *bool      `gorm:"column:require_mfa"`
	RequirePasskey  *bool      `gorm:"column:require_passkey"`
	AllowSignup     *bool      `gorm:"column:allow_signup"`
	RequireApproval *bool      `gorm:"column:require_approval"`
	SignupFolderID  *uuid.UUID `gorm:"column:signup_folder_id"`
	Overridable     string     `gorm:"column:overridable"`
}
var PolicyFields = []string{"require_mfa", "require_passkey", "allow_signup", "require_approval", "signup_folder_id"}

type SignInPolicy struct {
	RequireMFA, RequirePasskey, AllowSignup, RequireApproval bool
	SignupFolderID *uuid.UUID // nil: no folder
}
```

`Policy.IsZero` covers the three new fields; `settingsCols` gains the three columns. `Effective` gets
the same per-field rule for the folder (it is a pointer to a UUID rather than to a bool; the private
accessor `field(name) **bool` gets a sibling for the one UUID field, or `Effective` handles the folder
in one extra line; implementation's choice). `PolicyPatch` gains `AllowSignup, RequireApproval **bool`
and `SignupFolderID **uuid.UUID` (nil: unchanged; pointer to nil: unset). `UpdatePolicy` loops over the
two new booleans exactly as over the old two, and handles the folder after them; the `LockedError` and
the `policy.update` event are unchanged. `canonicalOverridable` validates against the longer
`PolicyFields`, so `overridable: ["allow_signup"]` becomes legal with no other change.

Worked table of the new fields. "–" is `NULL`, `ovr` the default's overridable list (only the new names
shown), `S` the folder `/signups`, `C` the folder `/crm-signups`:

| # | default allow / approval / folder | default `ovr` | crm allow / approval / folder | effective crm: allow / approval / folder | sign-up for crm |
|---|---|---|---|---|---|
| 1 | – / – / – | `''` | – / – / – | off / off / none | closed |
| 2 | on / on / S | `''` | – / – / – | on / on / S | open, into S, approval |
| 3 | – / – / – | `allow_signup signup_folder_id` | on / – / C | on / off / C | open, into C, no approval |
| 4 | on / – / S | `allow_signup` | off / – / – | off / off / S | closed: crm opted out |
| 5 | – / on / S | `allow_signup` | on / off / C | on / **on** / **S** | open into S with approval: crm's off and C kept, ignored, locked |
| 6 | on / – / S (deleted) | `signup_folder_id` | – / – / C | on / off / C | open into C |
| 7 | on / – / S (deleted) | `''` | – / – / – | on / off / S | **closed**: the folder is gone (Decision 3) |
| 8 | on / – / – | `''` | – / – / – | on / off / none | **closed**: no folder |
| idp-admin | on / on / S | anything | (no row ever) | on / on / S | the default's, as B1 |

### 3. When sign-up is open, and the deleted folder

**Sign-up is open for a scope** exactly when its effective `allow_signup` is on **and** its effective
sign-up folder exists. The **scope of a page** is the client named by the page's accepted return target
when that target is an authorization request (`/oauth2/authorize?client_id=X…`) and X is a directory
client; otherwise the default. This is the theming rule (`web.authorizeClient`) and differs from B1's
`PolicyBySlug("")`, which demands *nothing* for no client: for sign-up "no client" means the profile's
own sign-in page, which the default governs.

```go
// directory/policy.go
// SignUp is the sign-up of one scope: open, into Folder, needing approval.
type SignUp struct {
	Open     bool
	Folder   Folder // when Open
	Approval bool
	ClientID string // the scope's client_id, "" for the default (for the audit detail)
}
// SignUpFor returns the sign-up of the client whose client_id is slug, the default's for "" and for
// one that names no directory client (idp-admin included). Settings through readSettings; one more
// query for the folder.
func (s *Service) SignUpFor(ctx context.Context, slug string) (SignUp, error)
```

**A client without a settings row versus an unknown client.** `readSettings(ctx, DefaultSettingsID,
slug)` reports `found = false` in both cases, and the effective values are the same in both (an empty
own row inherits everything). Only `ClientID` differs: `crm` without a row is still the scope `crm`
(the audit detail says `"client_id": "crm"`), `nope` is the default (`""`). So when `slug != ""` and
`!found`, `SignUpFor` looks the client up with `ClientBySlug(ctx, slug)` (which already excludes
`idp-admin`): `ErrNotFound` → the default's scope, else the client's. One query more, only for a
client that has never had a theme or policy saved.

**The deleted folder: a dangling id, no foreign key.** The proposal says "if it is deleted, sign-up for
that scope is off until someone picks another". Three ways to store the reference:

| `signup_folder_id` | folder deleted | result |
|---|---|---|
| **no foreign key** (chosen) | the id stays, names nothing | `SignUpFor` finds no folder: closed. The admin app shows "Folder deleted". Matches the proposal. |
| FK `ON DELETE SET NULL` | becomes `NULL` | a client's `NULL` **inherits the default's folder**: sign-up silently moves to another folder. Wrong. |
| FK `ON DELETE RESTRICT` | deletion refused | contradicts the proposal; an administrator emptying a folder would meet a refusal naming a setting they may not see. |

Rows 6 and 7 of Decision 2 are the two cases. Generated ids are UUIDv7, so a dangling id can never come
to name a new folder. A *moved* or *renamed* folder keeps its id and stays the sign-up folder.

### 4. Approval is part of "active"

`User` gains `ApprovedAt *time.Time` and `Active` becomes:

```go
func (u User) Active(now time.Time) bool {
	return u.Enabled && u.ApprovedAt != nil && (u.ExpiresAt == nil || u.ExpiresAt.After(now))
}
func (u User) Awaiting() bool { return u.ApprovedAt == nil }
```

**Why fold it into `Active`.** The task asked to check every place that decides whether a user is
active. Every row of the table in *Context* calls `Active` or repeats it in SQL; making approval part of
the one rule makes all of them right at once, and a later caller cannot forget it. The alternative, an
extra `&& !u.Awaiting()` at each place, is twelve edits now and a bug the first time someone adds a
thirteenth.

The consequences, place by place:

| Where | An awaiting user… | Change needed |
|---|---|---|
| OIDC authorize / code / refresh / userinfo / introspection (`Admitted`) | is never admitted | none |
| Sessions | cannot have one (never signed in; Decision 12); one would be deleted on use | none |
| `/api/me/…`, `/profile` | unreachable without a session | none |
| Pending second factor, passkey sign-in | cannot have a factor; would be refused | none |
| Forgot password (`RequestReset`) | gets no mail; the page answers as always | none (decision below) |
| Admin "Send password reset" | `409 inactive` | message becomes "the user is disabled, expired or awaiting approval" |
| Avatar | none served | `avatar.go` selects `approved_at` too |
| `PurgeExpired` SQL | sessions purged | `… OR approved_at IS NULL` |
| Users list SQL (`search.go`) | hidden unless `inactive=1` or `awaiting=1` | `AND approved_at IS NOT NULL` in the active filter |
| `UpdateUser`'s "end sessions when inactive before or after" | ends nothing (has none) | none |
| Admin API `active` flag | `false` | none; plus `approved_at` (Decision 15) |

**Password reset while awaiting: not offered** (decided). The awaiting user chose the password minutes or
hours ago; a reset would not let them in anyway; and resets are the one mail a stranger can trigger for
any address, so not sending one for an account nobody has approved yet is the cautious side. After
approval the reset works as for anyone. The forgot-password page answers identically either way, so the
state is not revealed.

**Sign-in is the one place that must tell awaiting apart** (Decision 12).

### 5. The sign-up form: `GET`/`POST /signup`

Fields (binding "Decided" list): **username, email, display name, password**, plus a second password
field (as `/password/reset` has; a typo would otherwise leave an awaiting user unable to sign in and,
per Decision 4, unable to reset). Display name is optional and defaults to the username, as on the
admin's create page (`CreateUser`).

- `GET /signup?return=R`: when sign-up is closed for R's scope, `303 /login?return=R` (nothing to offer;
  the link is not shown there either). Else the form, with `return` hidden.
- `POST /signup`, in this order:
  1. **Throttle** (Decision 6). Throttled: 429 page, as for sign-in.
  2. **Open?** Closed for the scope: 403 page "Creating an account is not offered here." Nothing sent.
  3. **Validate**: a new exported `directory.ValidateUserInput(in UserInput) error`, which is exactly
     the attribute check `CreateUser` already runs (username, email, display name; today those call the
     unexported `validateText` and friends, which `auth` cannot reach). `CreateUser` and `SignUpUser`
     call it too, so the form and the creation cannot drift apart. Then `auth.CheckNew` for the password
     ("Password rules as in the profile": 6 to 1024 characters), the two passwords equal. A refusal
     re-shows the form, 400, values kept except the passwords, the message at its field.
  4. **Username taken?** One query by `username_key`. Taken: form, 400, "This username is taken."
  5. **Seal and mail** (Decision 7) in the background, and answer 200 with the notice "Check your
     email. We sent a link to nina@example.org; it works for 24 hours." The mail job first takes a
     slot of the instance-wide mail cap (Decision 6); without one it sends nothing, and the answer is
     the same.

**The username is checked at once, the email is not.** A taken username is the one refusal the user can
fix on the spot, and usernames are not secret (they appear in audit trails, admin lists and often in
applications); learning that `alice` exists costs an attacker a throttled request. Email addresses are
personal data: answering "this address has an account" would let anyone test addresses. So the form
does not look the address up at all; the link goes to the address in any case; and only whoever opens
the mail learns, at verification, that the address already has an account (Decision 8), which they are
entitled to know. No lookup also means equal timing for free.

Rejected: **checking neither at submit** (the user learns about a taken username only after a mail
round trip); **a separate "you already have an account" mail** for a known address (a third template
and a lookup whose timing must be hidden, to say what verification says anyway).

### 6. Throttling sign-up

`POST /signup` calls `throttle.Attempt("signup:"+db.Key(email), "signup:"+AddrKey(ip), now)`: one
count per email address as entered and one per client address. The address key is **its own**, not
the sign-in's `AddrKey(ip)`: the throttle keeps one counter per key string, so the prefix gives
sign-ups a separate budget. Without it, ten colleagues behind one office NAT signing up on a Monday
morning would push the *sign-in* delay for that address to minutes, and a sign-in brute force from
an address would block sign-ups from it, neither of which has anything to do with the other. Every
admitted request is counted and **never taken back**: unlike a sign-in, there is no "success" that
proves anything, and each request sends a mail. So:

- one email address: five mails at once, then one second, two, four … at most one per minute;
- one client address: the same, up to one per fifteen minutes.

That bounds mail sent to a victim's address and Argon2id work per client, which is all a CAPTCHA would
have bought (proposal: rejected).

**An instance-wide mail cap** (decided 2026-12-04 while the owner was away, revisit if wrong). The two
keys above do not stop someone who rotates both: a fresh IPv6 /64 per request is cheap, and every
request can name a different victim. The idp would then be a **mail relay**: a machine that sends
mail to addresses of someone else's choosing, under the idp's own (trusted) domain. Two measures:

1. **The verification mail echoes nothing the user typed** (Decision 11): no username, no display
   name; only the fixed text and the link. A relay is worth abusing for its *content* (a display name
   `Win a prize at evil.example` lands in an inbox under the idp's domain); with no typed text there is
   nothing to carry. The address itself is only the recipient.
2. **At most 30 verification mails per minute in total**, counted in memory (a fixed one-minute window,
   one counter; process-local like the throttle). Beyond, `POST /signup` answers exactly as always
   ("Check your email…"), sends nothing, and logs one warning `signup mail cap reached` per window,
   **without the address** (addresses are personal data, and the log must not become a list of
   victims). An honest user caught by the cap uses "Sign up again" later; on a small idp 30 a minute is
   far above real traffic.

Rejected: answering 429 when the cap is reached (it would tell a prober about other people's traffic,
and the honest user gets the same "try later" either way); a configurable cap (a new setting for a
number nobody will tune: "might be useful"); counting in the database (state for a bound that resets
every minute).

`POST /signup/verify` is throttled too, since it now takes a password (Decision 8): account key
`"signup-verify:"+<sealed id>`, address key `"signup:"+AddrKey(ip)`. A wrong password counts on both;
the right one clears the id's count and adds nothing to the address's (the throttle's success rule).

### 7. The sealed link

```go
// auth/signup.go
const signupPurpose = "signup"
const SignupTTL = 24 * time.Hour

type signupState struct {
	ID          uuid.UUID `json:"id"`   // the id the user will get (UUIDv7, made at submit)
	Username    string    `json:"u"`
	Email       string    `json:"e"`
	DisplayName string    `json:"n"`
	Hash        string    `json:"h"`    // the Argon2id hash of the password, as it will be stored
	Return      string    `json:"r"`
}
```

`keys.Seal(signupPurpose, st, SignupTTL)` → `<base>/signup/verify?token=<sealed>`.

- **The password travels only as its stored form.** The hash is computed at submit with
  `Hasher.Hash` (current pepper), exactly what `credential.password_hash` will hold. Encrypted or not,
  a plaintext password never leaves the server, and the mail never contains anything that is the
  password. A pepper rotated during the 24 hours is harmless: the hash names its pepper, and the next
  sign-in rehashes it (authentication "Rehash after pepper rotation").
- **The id is chosen at submit** and is what makes the link usable once without a table (Decision 8).
- **The scope is not sealed**; it is recomputed from `Return` at verification, like every other page.
  If the client was deleted meanwhile, the scope falls back to the default's sign-up, which is then
  open or closed on its own terms.
- **24 hours** (proposal), versus 30 minutes for a reset: a sign-up mail is often opened later; a reset
  is asked for when it is needed. The token being stateless, nothing needs purging.
- **Size: `Return` is dropped beyond 1 800 characters** (decided 2026-12-04 while the owner was away,
  revisit if wrong). Typical values give a token of 600 to 1 200 characters (an authorization request
  as return target is the bulk); the return target alone may be up to 2 048 (`maxReturn`). Some mail
  clients stop linkifying around 2 000 characters, and a link that is not clickable is a sign-up that
  fails. So `RequestSignUp` seals once; when the token is longer than 1 800 characters it seals again
  with `Return` empty, and the user lands on `/profile/` after creation instead of back in the
  application (they reach the application from "My applications", or by starting over there). Worked
  numbers: `nina`, `nina@example.org`, `Nina Ruiz`, a 97-character hash and a 900-character
  authorization request give about 1 550 characters, kept; the same with a 1 500-character request
  give about 2 350, so `Return` goes and the token is about 350. The worst case *without* `Return`
  (64-rune username, 254-rune email, 128-rune display name, all of 4-byte characters) is about 2 700:
  pathological input, accepted, and pinned by a test (tasks 3.4) so that a format change that grows
  the ordinary token is noticed. Plain-text mail carries the link as one line (quoted-printable soft
  breaks are undone by the client).
- **`Return` is checked again when the link is used**: `safeReturn` runs on the sealed value at
  verification, as on any page's `return` parameter. The token is authenticated, so it cannot have been
  altered; the re-check costs nothing and keeps one rule ("a return target is used only after
  `safeReturn`") without an exception to remember.

Rejected: **a `signups` table** with a random token (the reset's design). It would store a row per
unverified sign-up, which is exactly what the binding decision rules out ("no user row exists before the
email is verified"; nothing should be squatted), and would need a purge.

### 8. Verification: a confirmation page, then the POST that creates

The task says `GET /signup/verify` creates the user. **Changed: `GET` shows a confirmation, `POST`
creates.** Reason: company mail gateways (Microsoft Defender "Safe Links", Mimecast, Proofpoint) open
every link in an incoming mail to scan it. With a creating `GET`, the scanner would create the account,
and without approval *the scanner's* request would receive the new account's first session cookie;
the user's own click would then find the link used. The reset link already works this way (`GET
/password/reset` shows a form, `POST` acts), so the pattern is the idp's own. The cost is one click.

**The confirmation asks for the password** (decided 2026-12-04 while the owner was away, revisit if
wrong). Without it, the link alone *is* the account: whoever holds it (a mail gateway's quarantine
view, a forwarded mail, a link in a shared browser history, a URL logged by a proxy) can press "Create
account" and, with approval off, be signed in as the new user. With it, the link proves the address
and the password proves the person, as at every sign-in. The page reads "Create the account **nina**
(nina@example.org)? Enter the password you chose." with one password field and [Create account]. `POST`
checks it with `Hasher.Verify` against the sealed hash (one Argon2id run), throttled (Decision 6:
account key `"signup-verify:"+id`). A wrong password re-shows the confirmation, 400, "Wrong password.";
nothing is created. Rejected: **creating on the bare POST and then redirecting to `/login`** instead of
issuing a session. It protects the session too, but the honest user types the username *and* the
password on a second page for nothing, and the account still gets created by whoever holds the link
(a squatted username, an approval request in the approvers' inboxes).

Both requests open the token and decide on the **current** state, in this order:

| # | Check | `GET` answer | `POST` answer |
|---|---|---|---|
| 1 | token invalid, altered or older than 24 h; also: sealed under a key no longer configured (`kek.Open`'s "encrypted under key …, which is not configured"), or a sealed hash naming a pepper that is neither current nor previous (`ErrUnknownPepper` from `Hasher.Verify`) | notice "This link is invalid or has expired." + "Sign up again" → `/signup?return=R` (R unknown: plain `/signup`) | same |
| 1b | (POST only) throttled, or the password does not match the sealed hash | – | 429 page, or the confirmation again with "Wrong password." |
| 2 | a `user.create` event targets the sealed id (**used**) | notice "Your account has been created already." + "Sign in" → `/login?return=R` | same, nothing written |
| 3 | sign-up closed for R's scope now (switched off, folder deleted, no folder) | notice "Creating an account is no longer offered here. Nothing was created." | same |
| 4 | a user has the sealed username **and** the sealed email | as #2 (the same person's other link, or their old account) | same |
| 5 | username or email taken by another user | the sign-up form, values kept except the passwords, refusal at the field; for the email: "This address already has an account. Sign in or reset your password." with both links | same |
| 6 | otherwise | "Create the account **nina** (nina@example.org)? Enter the password you chose." [Create account] | create (Decision 9) |

**A rotated key or pepper is an expired link, not an error.** Both cases are rare (an operator rotated
`IDP_KEY_ENCRYPTION_KEY` or dropped the previous pepper within the 24 hours) and the user can do
exactly one useful thing about them: sign up again. A 500 page would tell them nothing better and
would page the operator for an expected consequence of their own rotation. Both are logged at `info`
with the reason, without the token.

**Replay without a table (#2).** "Used" is "a user was ever created with the sealed id". The user row
itself is not enough: an administrator who *rejected* (deleted) the account must not see it come back
because its owner clicks the old link again within the 24 hours. The audit trail keeps the
`user.create` event after the user is gone, and `audit_events_target (target_id, occurred_at)` is
indexed, so `SELECT 1 FROM audit_events WHERE target_id = ? AND action = 'user.create' LIMIT 1` is one
indexed lookup. The check needs audit events kept at least as long as `SignupTTL` (24 hours); today
the trail is never purged, and any later retention rule must not go below that.

**What #2 does and does not block.** It blocks *this link*, and only this link: a rejected person can
simply sign up again with a new mail and get a new id, so deleting is not a way to keep someone out.
To block a person, an administrator **disables** the account instead: the row stays, so its username
and email stay taken (#4/#5 answer every later attempt), and it cannot sign in. The README says so.
The main value of #2 is therefore not rejection but the **double submit and the expired race**: the
second POST of a double click, or a POST that arrives after the first committed, lands on "created
already" instead of on a conflict page. Kept for that.

The four cases the task asked to think through:

- **Replaying the link** after success: #2. A double click on "Create account": the second POST
  either sees #2, or both pass the checks and the second insert fails on the primary key (the same
  sealed id), which `mapErr` turns into `ConflictError{}`; the handler then re-runs the checks and lands
  on #2. Never two accounts, never a second session.
- **Username taken meanwhile**: #5 (another person), or #4 (the same person signed up twice and used
  the other link first; they see "created already", which is true). A unique index race at insert is
  handled like the double click: re-check, then #4 or #5.
- **Sign-up folder deleted** between mail and click: #3. Deleted between the check and the insert:
  the insert fails on `users.folder_id`'s foreign key (`ErrNotFound` from `mapErr`), answered as #3.
- **Sign-up switched off** between mail and click: #3. Switched to *require approval* meanwhile: the
  current value applies, so the account awaits approval. Folder changed meanwhile: the current folder.

Rejected: **sealing the decision at submit** (scope, folder, approval). It would let a link mailed under
a policy an administrator has since tightened bypass the tightening for 24 hours.

### 9. Creating the user: one transaction, two packages

`directory` writes users, `auth` writes `password_hash` (package comment of `auth`: "It writes the
users.password_hash column, which directory never touches"). One transaction must hold the user, the
hash and their audit events, so `directory` gets a creation with a hook, as it already has `EndSessions`
and `EmailChanged`:

```go
// directory/users.go
// SignUpUser creates a user who signed up: id from the link, in folder, approved now unless
// awaiting, the user as actor of user.create (detail: the attributes, "via": "signup", "client_id",
// "awaiting"), and then, in the same transaction, the caller's then (the password hash).
func (s *Service) SignUpUser(ctx context.Context, id, folderID uuid.UUID, in UserInput, awaiting bool,
	clientID string, then func(tx *gorm.DB, u User) error) (User, error)
```

`auth.(*Service).CompleteSignUp(ctx, token, password, client, prevCookie)` opens the token, runs the
checks of Decision 8 (the password at 1b), calls `SignUpUser` with a `then` that sets the hash and records `user.password.set`
`{"via": "signup"}`, and returns what happened: created (awaiting or signed in, with the cookie),
used, closed, or the form with a refusal.

- **Actor: the new user.** `directory.Actor{ID: id, Name: username}`; the audit list then reads "nina
  created nina", and the trail shows who acted. Rejected: `System` (it would look like the bootstrap or
  the purge).
- **`enabled` true**; `expires_at` none; given and family name empty.
- `SignUpUser` runs `ValidateUserInput` like `CreateUser` (Decision 5): the sealed values were valid
  at submit, and the rules could only have changed with a new binary, but the store does not trust its
  caller.

### 10. Who approves: holders of `write` on the new user

**A deviation from the proposal's Decided list** (decided 2026-12-04 while the owner was away, revisit
if wrong; the list in `docs/proposals/sign-in-policy/index.html` is updated in the same commit). The
binding decision says "everyone holding `write` on the sign-up folder, inherited included". Taken
literally this includes a **non-recursive** `write` entry on the folder itself, which gives write on the
*folder object* (rename it) and nothing on the users inside (access-control "Non-recursive entry"). Such
an approver would get the mail and then be refused by `POST …/approve` (which needs `write` on the user,
Decision 13). So the approvers are **the active users holding `write` on the newly created user**:
whoever holds `write` recursively on the sign-up folder or a folder above it, through any of their
principals. For every practical setup (an "approvers" group with recursive `write` on `/signups`, the
`admins` group with `admin` on the root) both readings name the same people; where they differ, only
the chosen one is right.

```go
// access/holders.go
// Holders returns the active users holding p on objectID: the reverse of Can.
func (s *Service) Holders(ctx context.Context, p Permission, objectID uuid.UUID) ([]uuid.UUID, error)
```

Algorithm, using what the access package already has:

1. `Entries(ctx, objectID)` (the "Applicable entries": on the object, and recursive ones on folders
   above), kept where `closure(e.Permission).Has(p)`. Upward `read` never applies to a user, so nothing
   else can grant `write` on one.
2. Expand each entry's principal to users, the inverse of `expand` (`principals.go`): a **user** is
   itself; a **group** is its members whose membership has not expired; a **folder** with path `P` is
   every user whose folder's path starts with `P`, plus the members (unexpired) of every group whose
   folder's path starts with `P`. Each is one query (`LIKE P%` on `folders.path` joined, the prefix
   computed in Go as the conventions require).
3. Load the distinct users and keep the active ones (the new user, awaiting, drops out by itself).

Tested against `Can`: for a seeded directory, every user is in `Holders(write, x)` exactly when
`Can(user, write, x)`.

Wiring: `auth.Service` gets a hook `Approvers func(ctx, userID) ([]uuid.UUID, error)`, set in
`server.go` to `acc.Holders(ctx, access.Write, id)` (auth does not import access). It runs inside the
background mail job, not in the request.

- **Nobody to mail is logged.** When `Holders` returns no one (the only holder is disabled, or the
  folder's `write` is held only by a group whose memberships all expired), the job logs a warning
  `signup awaits approval, no approver` with `user_id`. The account then waits until someone looks at
  the "Awaiting approval" filter; the warning is how an operator learns that nobody will.

- **No cap on recipients.** If `/` grants recursive `write` to a folder principal, every user of that
  folder is an administrator of the new user and gets the mail; that is what the ACL says. Recorded as
  a risk.
- Rejected: **mailing only the holders of `admin`** (most installations would mail just the bootstrap
  administrator; delegation to an HR group would not work); **a configured approver group** (a new
  setting; the ACL already says who may change users there).

### 11. Mails

Three templates in `internal/mail/templates/`, `Data` as today (`Name`, `Issuer`, `Link`, plus the
fields named):

`signup-verify.txt` (to the address entered). It contains **nothing the user typed**: no username, no
display name; only fixed text, the issuer and the link (Decision 6: a verification mail that echoes a
display name is a way to deliver someone else's text under the idp's domain). `Data` carries `Issuer`
and `Link` only. The username and address are shown on the confirmation page instead, to whoever opens
the link.

```
Subject: Confirm your address for https://www.idp.acmealias.org

Hello,

someone, hopefully you, asked to create an account on
https://www.idp.acmealias.org with this address.

To confirm your address and create the account, open this link within
24 hours:

https://www.idp.acmealias.org/signup/verify?token=AQ8x…

If you did not ask for this, ignore this email: no account is created.
```

`signup-approval.txt` (to each approver):

```
Subject: A new account awaits your approval

Hello Uma Lindqvist,

Nina Ruiz (username nina, nina@example.org) has created an account on
https://www.idp.acmealias.org, in the folder /signups. It cannot be used
until someone approves it.

To approve or reject it, open:

https://admin.idp.acmealias.org/admin/objects/0193…/attributes

There may be more: see the users awaiting approval at
https://admin.idp.acmealias.org/admin/users?awaiting=1

You get this email because you may change users in that folder.
```

`signup-approved.txt` (to the user, after approval):

```
Subject: Your account on https://www.idp.acmealias.org has been approved

Hello Nina Ruiz,

your account "nina" on https://www.idp.acmealias.org has been approved.
You can sign in now:

https://www.idp.acmealias.org/login
```

- **One approval mail per approver per hour.** A burst of sign-ups (a class of thirty students on the
  same morning) would otherwise send each approver thirty mails. `auth` keeps, in memory, the time of
  the last `signup-approval` mail per approver (like the one-reset-mail-per-user-per-minute rule of
  `auth.send`, but in a map rather than a table, because nothing has to survive a restart); a mail to
  an approver mailed less than an hour ago is swallowed. The first mail is about the first account;
  the "Awaiting approval" filter of the Users list (Decision 15) lists all of them, and the mail says
  "There may be more: see the users awaiting approval." with that list's link. Rejected: a digest mail
  (a scheduler for one template); no cap (the inbox flood above).
- **`signup-approved` only when the user is active after approval.** Approving a user who was
  disabled meanwhile (an administrator blocked them, then approved by mistake or to clear the list)
  must not tell them "you can sign in now". `SendApproved` checks `u.Active(now)` on the row
  `ApproveUser` returns, and sends nothing otherwise; enabling them later sends no mail (as enabling
  never has).
- The approval link is the admin app's user page on the admin host (`IDP_ADMIN_URL`, else the base URL
  with `/admin`). It carries no token, so it may be logged; the job still logs only template and
  `user_id`, as today.
- The approved mail links to `/login` (the profile): the user row does not remember which application
  the sign-up came from (only its audit detail does), and the application's own launch URL is not always
  set. Rejected: storing the return target on the user row for this one link.
- The folder is named by path (`/signups`), from `FolderNames`, so an approver who holds rights deep in
  the tree knows where to look.

### 12. Sign-in while awaiting approval

`auth.Login` today ends with `if !ok || !u.Active(s.now()) { return Outcome{}, ErrBadCredentials }`
(`auth/service.go`). With approval folded into `Active` that one line would answer an awaiting user
generically, so it is split:

```go
now := s.now()
if !ok || !u.Enabled || (u.ExpiresAt != nil && !u.ExpiresAt.After(now)) {
	return Outcome{}, ErrBadCredentials // as today: unknown, wrong password, disabled, expired
}
if u.Awaiting() {
	s.throttle.Succeeded(acct, addr) // the password was right
	return Outcome{}, ErrAwaitingApproval
}
```

The first condition is `Active` minus approval, written out once here; the line after it is the only
place in the idp that asks `Awaiting()` to decide a sign-in.

`web.login` answers `ErrAwaitingApproval` with 403 and the notice page "Your account awaits approval.
You will get an email once it has been approved." (link "Continue" → `/`). It comes **after** the
password check, so only the account's owner sees it; for everyone else the answer is the usual "Wrong
username or password." A disabled *and* awaiting user gets the generic answer: approval would not let
them in either. The throttle treats it as a success (the password was right), so an owner retrying does
not lock themselves into delays.

`ErrAwaitingApproval` never reaches other callers: passkey sign-in and the pending second factor cannot
meet an awaiting user (no factors), and if they did, `Active` refuses generically.

### 13. Approval over the API

```
POST /api/users/{id}/approve      write on the user      200 the user  |  409 not_awaiting
```

- `directory.ApproveUser(ctx, actor, id)`: consume-once, per the conventions:
  `UPDATE users SET approved_at = ?, updated_at = ? WHERE id = ? AND approved_at IS NULL`, then
  `RowsAffected == 1`, else `ErrNotAwaiting` (409, code `not_awaiting`, "the user is not awaiting
  approval"). Two approvers clicking at once: one 200, one 409, one event, one mail.
- Audit `user.approve`, detail `{"username": "nina"}`, actor the approver, in the same transaction.
- After commit, `auth.SendApproved(u)` queues `signup-approved` in the background, when `u` is active
  (Decision 11).
- **Permission `write`** (not `credentials`, not `admin`): approving changes the user's state, as
  enabling does (`PATCH {"enabled": true}` needs `write`). It matches the approvers of Decision 10.
- **Reject is `DELETE /api/objects/{id}`** (needs `delete`), as the proposal says. **No rejection
  mail**: the proposal names none, and a mail "an administrator rejected you" invites an argument the
  idp cannot host. Recorded as rejected-for-now; trivial to add later.
- Rejected: approving through `PATCH /api/objects/{id}` with `{"approved": true}`. It would make
  approval look like an attribute that can be set back to false; "unapprove" is not a state the
  proposal wants (that is "disable").

### 14. The policy API: three more fields

`GET /api/policy`:

```json
{
  "require_mfa": null, "require_passkey": null,
  "allow_signup": null, "require_approval": null, "signup_folder_id": null,
  "overridable": ["require_mfa", "require_passkey", "allow_signup", "require_approval", "signup_folder_id"],
  "signup_clients": [],
  "refs": {}
}
```

`GET /api/clients/{wiki}/policy` (the dev seed):

```json
{
  "require_mfa": null, "require_passkey": null,
  "allow_signup": true, "require_approval": true, "signup_folder_id": "0193…5a",
  "locked": [],
  "effective": {
    "require_mfa": false, "require_passkey": false,
    "allow_signup": true, "require_approval": true, "signup_folder_id": "0193…5a"
  },
  "signup_admitted": false,
  "signup_clients": [],
  "refs": { "0193…5a": { "id": "0193…5a", "kind": "folder", "name": "signups", "permissions": ["read", …], "path": [ … ] } }
}
```

- **`refs`**: the folders named anywhere in the answer (own, effective; on a client also the
  default's), rendered by the existing `refsJSON` (admin-ux Decision 12), so the admin app shows them as
  chips with the caller's permissions. A folder id that is **not** in `refs` names a deleted folder;
  the app shows "Folder deleted".
- **`signup_admitted`** (client answers only): whether the client's "Who may sign in" admits users of
  the effective sign-up folder, i.e. lists that folder or one above it (`FolderLine` ∩ the client's
  principals, as `oidc.Admitted` decides for a user in that folder with no groups); `null` when there is
  no effective folder or it is deleted. Computed on the server, because the principals' folders above
  may be unreadable to the caller and the app could not decide it. One query. Kept beside
  `signup_clients` because it drives the client's own warning; it equals "this client is in
  `signup_clients`".
- **PATCH** accepts `allow_signup`, `require_approval` as `true`/`false`/`null` and `signup_folder_id`
  as a folder id or `null`; locked fields as in B1 (409 `locked`, `null` accepted).
- **The folder must be one the caller could create users in**: the caller holds `create` on it. A
  folder that does not exist, is not a folder, or lacks `create` is refused alike with 422 naming
  `signup_folder_id` ("not a folder you may create users in"), as the access rules treat an object the
  caller may not use like one that does not exist. This is the proposal's "must be one the default's /
  client's writer could create in". Not re-checked later: the setting is the writer's decision at the
  time, like a principal added to a client.
- **`policy.update`** records the folder as `[old id or null, new id or null]`.
- **`signup_clients`** (both answers): the clients that admit users of the effective sign-up folder
  (Decision 20), as references; `[]` without an existing effective folder.
- **Accepted: a locked folder lets a client's writer open sign-up into a folder they cannot create
  in** (decided 2026-12-04 while the owner was away, revisit if wrong). Example: the default sets the
  folder `/signups` and does *not* let clients override it, but lets them override `allow_signup`.
  bob, holding only `write` on `crm`, switches crm's `allow_signup` on; sign-ups for crm now land in
  `/signups`, where bob may not create users. The `create` rule above checks only a folder the request
  *names*, and bob names none. This is the default's writer's choice: by locking the folder and leaving
  `allow_signup` overridable they said "clients decide *whether*, I decide *where*". Refusing it would
  need a second rule ("switching sign-up on requires `create` on the effective folder") that the
  default's writer can already express by locking `allow_signup` too.

### 15. The Users list: "Awaiting approval"

Today the Users section has one filter, the toggle chip "Include inactive" (`?inactive=1`, sent to
`GET /api/search?kind=user&inactive=1`; without it the SQL adds the active condition). An awaiting
user is inactive (Decision 4), so it is hidden by default and shown with "Include inactive", among the
disabled and expired ones. The new filter:

- API: `awaiting=1` (with `kind=user` only; 400 otherwise) restricts to `approved_at IS NULL`, whatever
  `inactive` says. `directory.FindQuery` gains `Awaiting bool`.
- App: a second toggle chip **"Awaiting approval"** in the toolbar (`?awaiting=1`, part of the URL like
  the others). While it is pressed, "Include inactive" is hidden (it changes nothing).
- **The pill**: `marksOf` (`chip.ts`) gives `{text: 'Awaiting approval', tone: 'warn'}` for a user
  whose `approved_at` is `null`, after Deleted and Disabled, before Expired/Expires. Object answers and
  references carry `approved_at` (ISO time or `null`). `warn` does not dim the row: the user is pending,
  not dead.
- `fields.ts`: the Active state's reason reads "Awaiting approval".

Rejected: **a status drop-down** (All / Active / Inactive / Awaiting) replacing the toggle: a redesign of
a working filter for one more state; **an Overview counter** of awaiting users ("might be useful").

### 16. Admin app: the three rows, the warnings, Approve

`PolicyField` and `POLICY_FIELDS` gain the three names; `DefaultPolicy`, `ClientPolicy` gain the fields,
`refs`, `signup_clients`, and (client) `signup_admitted`. The editor's `Values` becomes `{[f in BoolField]: boolean | null} &
{signup_folder_id: string | null}`.

```
Sign-in                                                                [Edit]
                                                    Clients may override
Require MFA        (  ○) Off   Built-in             (●  ) On
Require passkey    (  ○) Off   Built-in             (●  ) On
Allow sign-up      (●  ) On                         (●  ) On
Require approval   (●  ) On                         (●  ) On
Sign-up folder     [📁 signups  root › signups]      (●  ) On
                   (editing: the picker "Select folder…", need create, Browse)
ⓘ Users who sign up can sign in to: [wiki] [crm]                        (when sign-up is on and the list is not empty)
⚠ Sign-up is on, but there is no sign-up folder: nobody can sign up.   (only when that is so)

Client wiki · Sign-in
Allow sign-up      (●  ) Own   (●  ) On
Require approval   (  ○) Own   On        Default
Sign-up folder     (●  ) Own   [📁 signups]
⚠ signups is not admitted under Who may sign in: users who sign up cannot sign in to wiki until it
  or a folder above it is listed.
```

- **The folder row** shows a chip (from `refs`) in view mode, "None" tagged "Built-in" for an unset
  default, "Folder deleted" (muted) for an id absent from `refs`. Editing shows the existing
  `<idp-picker [kinds]="['folder']" need="create">` (as on the create page) with a "Clear" button on the
  default (back to none). A client's "Own" toggle works as for the booleans; switching to Own starts
  from the effective folder.
- **Warnings**, computed from the answer: on both scopes "Sign-up is on, but there is no sign-up
  folder…" when effective `allow_signup` is on and the effective folder is unset or deleted; on a client
  "… is not admitted under Who may sign in…" when `signup_admitted` is `false`. They follow the draft
  only after saving (they come from the server's answer); acceptable, the save is one click.
- **The notice "Users who sign up can sign in to: wiki, crm"** (Decision 20), on both scopes, from
  `signup_clients`, as entity chips. It is a notice (`ⓘ`), not a warning: admitting sign-ups may be
  exactly the intent. The client's "not admitted" warning stays as it is.
- **No confirmation for switching sign-up on for the default** (decided). B1 confirms switching a
  requirement on because it can lock the administrators out at once. Sign-up cannot: it is reversible
  and locks nobody out; what a new account can reach is listed right there by the notice above; and
  without a folder nothing happens at all. A confirmation that guards against nothing teaches people
  to click through confirmations. `needsConfirm` (`policy-editor.ts`) stays limited to `require_mfa`
  and `require_passkey`.
- **Approve**: in the user's header, a `link-btn` "Approve…" exactly like "Enable…" beside "Disabled"
  (`object-pane.ts`: `<button type="button" class="link-btn" (click)="actions()?.open('approve')">`),
  for a caller with `write`. It is shown **whenever `approved_at` is `null`**, whatever pill `marksOf`
  puts first: a user both disabled and awaiting shows "Disabled" first, and must still be approvable.
  The ellipsis means what it means on "Enable…": a short confirmation in `object-actions.ts`, "Approve
  nina (nina@example.org)? They can then sign in to every application that admits their folder."
  (Changed from "no confirmation" in the first draft: approving grants what the folder line holds,
  Decision 20, and the confirmation is where the approver sees whom they approve; it also keeps the one
  header pattern.) Notice "Approved nina. They have been sent an email." (or, when nina is not active
  after approval, "Approved nina." without the mail sentence). On 409 the object is reloaded and the
  notice says "nina is no longer awaiting approval." `object-actions.ts` gains `approve()`,
  `admin-api.ts` gains `approve(id)`.
- **Audit list**: `NOUN`/`VERB` entries so that `user.approve` reads "User approved".

### 17. Theming: the sign-up pages are themed pages

The task asked to decide whether `/signup` is a page of the client named by its `return`. **Yes**, for
the same reason as `/login`: a user coming from crm should see crm's look while creating the account.
`pageClient` (`web/theme.go`) gains `/signup` beside `/login` (`authorizeClient(safeReturn(return))`),
and the verification pages are given the sealed return target's client through the `view.client`
field, as the second-factor page uses its pending sign-in's. The theming spec's "Theme of a page" is
modified accordingly. The sign-up form keeps its own heading ("Create an account"): the theme's heading
and message are the sign-in page's (theming "Themed pages", unchanged).

### 18. Dev seed

`backend/scripts/seed/plan.go`:

- a folder `signups` at the root (empty);
- the default's `overridable` gains the three names (B1's step already sets the list; it becomes all
  five);
- `wiki`: `allow_signup` on, `require_approval` on, `signup_folder_id` = `/signups`;
- a grant: `uma` holds `write` recursively on `signups` (an approver who is not an administrator;
  `admin` and `e2e-admin` approve too, through `admins`).

`wiki`'s "Who may sign in" (folder `staff`, group `wiki-editors`) is left as it is, **on purpose**: the
hand check sees the "not admitted" warning on wiki's Sign-in tab, and that an approved sign-up is still
refused by wiki until `signups` is added. Why `wiki` and not `crm` (the task's example): the seed makes
crm require a passkey, so a fresh sign-up would end at "CRM requires a passkey" and obscure the
sign-up flow itself.

### 19. Ready for `settings-provisioning` (B3)

- Every read of the new fields goes through `readSettings`: `SignUpFor` (pages), `SettingsPair`
  (policy API), `PolicyFor` / `PolicyBySlug` (unchanged callers). Writes read the raw row with
  `takeSettings`, as before.
- B3's YAML names the folder by path (`signup_folder: /people/signups`). The store keeps ids. B3 adds
  `directory.FolderByPath(ctx, path string) (Folder, error)` in `folders.go`: split on `/`, walk from the
  root by `name_key` (`db.Key` of each segment), `ErrNotFound` for a missing segment, `/` is the root.
  B3 resolves the path once at start and lays the id over `readSettings`' result; a path that does not
  resolve is logged and skipped (proposal § 7). Not added now: it would have no caller ("might be
  useful" is not a reason).

### 20. What a new user can reach, and showing it

The first draft said "signing up grants no access". That is false (Context, "the folder line"): a
user created in `/people/signups` is admitted by every client listing `/people` and holds every ACL
entry held by `/`, `/people` or `/people/signups` as principals. **The rule as it really is: a new
user holds exactly what the sign-up folder and the folders above it hold as principals (ACL entries
and client admission), and nothing else.** This change writes no ACL entry and no membership for the
new user; access stays where it always was.

Since this is not visible from the sign-up rows alone, both policy answers carry **`signup_clients`**,
the clients that admit the effective sign-up folder or a folder above it:

```sql
SELECT DISTINCT client_id FROM client_principals
 WHERE principal_id IN (?)          -- FolderLine(effective sign-up folder): root … folder
   AND client_id <> ?               -- idp-admin (never listed, as everywhere)
```

One query, rendered with `refsJSON` like any related object. An unreadable client is named by id,
kind and name without location, as an unreadable principal of a client already is (admin-api
"Unreadable principal unlocated"); client names are shown on every consent and sign-in page anyway.
The admin app shows them in the notice of Decision 16.

ACL entries held by the folder line are **not** listed: they are visible on each folder's ACL tab
(Access in/out), and listing "everything a user of this folder can reach" is a permissions report this
change does not need. The README says that the folder line's entries apply.

Worked example: the default's sign-up folder is `/people/signups`, approval off; `wiki` lists
`/people`; `crm` lists the group `sales`. `GET /api/policy` answers `"signup_clients": ["<wiki>"]`
with wiki in `refs`; Settings → Sign-in shows "Users who sign up can sign in to: [wiki]". nina signs
up from `/login?return=/profile/`, confirms, is signed in, opens wiki from "My applications" and is
admitted; crm refuses her.

Rejected: **a sign-up folder must not be admitted by any client** (it would forbid the obvious setup
"sign-ups may use the wiki"); **a confirmation when the list is non-empty** (the notice says the same
without a click to learn to skip).

## Worked example: a sign-up for crm with approval

Assumptions (not the seed): the default lets clients override all fields; crm sets `allow_signup` on,
`require_approval` on, `signup_folder_id` = `/signups`; crm's "Who may sign in" lists the group `sales`
and the folder `signups`; crm requires nothing else. `uma` holds recursive `write` on `/signups`; the
group `admins` (`admin`) holds recursive `admin` on `/`.

```
1. GET /login?return=/oauth2/authorize?client_id%3Dcrm%26…
   pageClient → crm (theme: "Sign in to Sales CRM", accent #c2410c)
   SignUpFor("crm") → {Open: true, Folder: /signups, Approval: true}
   page shows: … [Sign in] … "No account? Create one" → /signup?return=/oauth2/authorize?client_id%3Dcrm…

2. GET /signup?return=…            crm's theme; form: Username, Email, Display name, Password, Repeat

3. POST /signup  username=nina email=nina@example.org display_name="Nina Ruiz" new=… repeat=… return=…
   throttle: "signup:nina@example.org", "signup:203.0.113.7" → admitted (counted, never taken back)
   SignUpFor("crm") → open
   validate → ok; username_key "nina" free
   hash = Argon2id(password) ; id = 0193f0c2-…  (UUIDv7)
   background: Seal("signup", {id, u: nina, e: nina@example.org, n: Nina Ruiz, h: $argon2id$…, r: /oauth2/authorize?…}, 24h)
               → 1 100 characters, under 1 800: Return kept
               → mail cap: 4th mail this minute, under 30
               → mail "signup-verify" to nina@example.org ("Hello, someone, hopefully you, …": no "nina", no "Nina Ruiz")
   200 "Check your email. We sent a link to nina@example.org; it works for 24 hours."
   database: unchanged

4. (mail gateway GETs the link: sees the confirmation page, creates nothing)

5. GET /signup/verify?token=AQ8x…   (Nina, 40 minutes later)
   Open → ok; no user.create event for 0193f0c2; SignUpFor("crm") open; nina / nina@… free
   crm's theme; "Create the account nina (nina@example.org)? Enter the password you chose." [Password] [Create account]

6. POST /signup/verify token=AQ8x… password=…
   Open → ok; throttle "signup-verify:0193f0c2…", "signup:203.0.113.7" → admitted
   Hasher.Verify(password, sealed hash) → ok (a typo: the confirmation again, "Wrong password.")
   same checks → SignUpUser(id 0193f0c2, folder /signups, awaiting: true, client_id: crm)
     INSERT users (…, enabled true, approved_at NULL)
     audit user.create        actor nina  {"username":"nina",…,"via":"signup","client_id":"crm","awaiting":true}
     UPDATE users SET password_hash = $argon2id$…
     audit user.password.set  actor nina  {"via":"signup"}
   COMMIT
   background: Holders(write, 0193f0c2) → [uma, admin, e2e-admin] (active ones; nina is not active)
               → mail "signup-approval" to each not mailed in the last hour
   200 "Your account has been created and awaits approval. You will get an email once it has been approved."

7. Nina tries anyway: POST /login nina / password, return=crm's request
   password ok, enabled, not expired, approved_at NULL → ErrAwaitingApproval
   403 "Your account awaits approval. …"        (a wrong password would have answered "Wrong username or password.")

8. Uma opens the mail's link → admin app, user nina: pill "Awaiting approval", [Approve]
   POST /api/users/0193f0c2/approve  (uma holds write on nina through /signups)
   UPDATE users SET approved_at = now WHERE id = … AND approved_at IS NULL → 1 row
   audit user.approve actor uma {"username":"nina"}
   200 nina (approved_at set, active true) ; background: nina is active → mail "signup-approved" to nina

9. Admin clicks Approve too, a minute later → 409 not_awaiting; app reloads nina, notice
   "nina is no longer awaiting approval."

10. Nina signs in from crm: password → session amr "pwd" → authorize → gate: crm lists folder
    signups → admitted → code.
```

Had crm **not** listed `signups`, step 10 would end in crm's 403 "no access" page, and crm's Sign-in tab
would have shown the warning all along. Had approval been off, step 6 would have created nina with
`approved_at = now`, created a session (`amr pwd`, the browser's previous session ended), and answered
`303 /oauth2/authorize?client_id=crm…`, which continues as any authorization.

### The replay cases, as answers

| Situation | `GET /signup/verify` | `POST /signup/verify` |
|---|---|---|
| Nina clicks the link again on day 2 (after step 6) | "Your account has been created already." [Sign in] | same; nothing written |
| Someone who found the link (forwarded mail) confirms with a guessed password | the confirmation | "Wrong password.", nothing written; throttled after five |
| The operator rotated the key encryption key, Nina clicks the next morning | "This link is invalid or has expired." [Sign up again] | same |
| Uma rejected (deleted) nina; Nina clicks again within 24 h | "Your account has been created already." | same: the `user.create` event remains |
| Nina submitted the form twice; first link used; second clicked | "created already" (#4: same username and email) | same |
| Someone else took `nina` meanwhile | the form, values kept, "This username is taken." | same |
| `nina@example.org` got an account by an administrator meanwhile | the form, "This address already has an account. Sign in or reset your password." | same |
| crm switched sign-up off meanwhile | "Creating an account is no longer offered here. Nothing was created." | same |
| `/signups` deleted meanwhile | same as switched off | same; also if deleted between check and insert (FK) |
| Link opened on day 2, 25 hours later | "This link is invalid or has expired." [Sign up again] | same |
| Link altered by one character | same as expired | same |

## Risks / Trade-offs

- **Usernames can be probed** through `POST /signup` while sign-up is open (Decision 5), throttled per
  client to one per fifteen minutes after five. Accepted; addresses cannot.
- **Mail to strangers.** Anyone can make the idp send up to 30 verification mails a minute to
  addresses of their choice (Decision 6). The mails carry no text of theirs, so the residue is
  annoyance, not a relay; a flood also starves honest sign-ups for that minute. Accepted.
- **Long links.** A token above 1 800 characters drops its return target (Decision 7); pathological
  field values can still give up to about 2 700 characters, which some mail clients do not linkify.
- **Mail volume to approvers** follows the ACL with no cap on recipients (Decision 10), at most one
  mail per approver per hour (Decision 11). A recursive `write` grant to a large folder principal mails
  that whole folder. Visible in the ACL; documented in the README bullet.
- **Awaiting accounts reserve usernames indefinitely.** An account nobody approves or deletes keeps its
  username and email taken. That is the point of creating at verification (the address was proven),
  and the "Awaiting approval" filter shows them; no automatic expiry.
- **The admin sign-in page may offer "Create one"** when the default's sign-up is open: `idp-admin`
  follows the default (B1). Harmless: the new account reaches the admin app only if its folder line
  holds rights there, which the notice and the ACL make visible.
- **What a new user reaches depends on the folder line** (Decision 20). Moving the sign-up folder under
  an admitted folder, or adding an ACL entry for a folder above it, widens what every future (and
  past) sign-up reaches. The notice lists the clients; entries are on the folders' ACL tabs.
- **Approval mail may fail** (SMTP down): logged, not retried, as every mail. The "Awaiting approval"
  filter is the fallback, and the README says so.
- **An awaiting user cannot reset their password** (Decision 4). If they forget it before approval, an
  administrator approves and they reset afterwards, or the administrator deletes the account and they
  sign up again.
- **A sign-up without approval takes a session from the link's POST.** Only with the password chosen at
  submit (Decision 8): holding the mail alone is not enough.
- **Two more queries per `/login` view** (`SignUpFor`: the settings rows and the folder), beside the
  theme's. Rows by primary key.

## Migration Plan

- `00016_self_signup.sql` adds four columns and backfills `approved_at`; upgraded installations behave
  exactly as before (sign-up off everywhere, every user approved).
- Rollback: restore the backup and run the previous image (a previous binary refuses version 16).
- `deployment/README.md`: a "Sign-up" bullet beside "Sign-in policy": what it does, where it is set;
  that a new user holds exactly what the sign-up folder and the folders above it hold (ACL entries and
  client admission), shown as "Users who sign up can sign in to: …"; who gets approval mails (at most
  one an hour each); the 24-hour link that only "Create account" with the password uses, so a mail
  gateway's scan creates nothing; the 30-mails-a-minute cap; that to block a person you **disable**
  the account (username and email stay reserved), while deleting it only rejects this one sign-up.

## Rejected alternatives (proposal's and this change's)

From the proposal, kept rejected:

- **Creating the user before verification** (disabled until confirmed): junk rows, squatted usernames
  and addresses. Decision 7's sealed link is the binding alternative.
- **CAPTCHA**: a third party or a dependency; verification plus throttling (Decision 6) is the defence.
- **Granting access on sign-up** (an entry or a membership written for the new user): access stays
  where it is, the folder line's (Decision 20); the notice and the warning (Decision 16) make it visible.

From this change:

- `GET /signup/verify` creating the account (the task's wording; Decision 8: link scanners).
- A `signups` table (Decision 7), a replay table (Decision 8: the audit trail answers it).
- `DEFAULT CURRENT_TIMESTAMP` or an inverted flag for approval (Decision 1).
- A foreign key on `signup_folder_id` (Decision 3).
- Approvers as holders of `write` on the folder object (Decision 10), holders of `admin`, a configured
  approver group.
- A per-place `Awaiting()` check instead of folding approval into `Active` (Decision 4).
- Password reset for awaiting users (Decision 4).
- Revealing at submit that an address has an account; a "you already have an account" mail (Decision 5).
- A rejection mail; approval as a patchable attribute (Decision 13).
- A confirmation for switching sign-up on for the default (Decision 16).
- A status drop-down and an Overview counter (Decision 15).
- Sealing the policy decision into the link (Decision 8).
- `FolderByPath` now (Decision 19).
- Echoing the username or display name in the verification mail; answering 429 at the mail cap; a
  configurable cap; counting it in the database (Decision 6).
- Spending the sign-in address budget on sign-ups (Decision 6).
- A confirmation without the password; creating on the bare POST and redirecting to `/login` (Decision 8).
- A 500 page for a rotated key or pepper (Decision 8).
- A digest or uncapped approval mails (Decision 11).
- Forbidding a sign-up folder that a client admits; a confirmation when it is admitted (Decision 20).
- Requiring `create` on the effective folder to switch sign-up on (Decision 14).

## Open Questions

None blocking. Decided while the owner was away (2026-12-04); revisit if wrong:

1. `GET /signup/verify` confirms, `POST` creates (Decision 8), against the task's wording.
2. Approvers are the holders of `write` on the new user, i.e. recursive `write` on the folder or above
   (Decision 10), a precise reading of "write on the sign-up folder, inherited included".
3. Existing users backfilled with `approved_at = created_at` (Decision 1).
4. Awaiting users get no password reset (Decision 4).
5. No confirmation for sign-up on the default (Decision 16).
6. The seed opens sign-up on `wiki`, not `crm` (Decision 18).
7. Display name optional, a repeated password field added (Decision 5).

After the adversarial review (also decided 2026-12-04 while the owner was away, revisit if wrong):

8. The verification mail echoes nothing typed; at most 30 verification mails a minute in total
   (Decision 6).
9. A new user holds what the sign-up folder's line holds; the policy answers list `signup_clients`, and
   the editor shows "Users who sign up can sign in to: …" (Decision 20).
10. Sign-ups have their own address key `"signup:"+AddrKey(ip)` (Decision 6).
11. At most one approval mail per approver per hour; block a person by disabling, not deleting
    (Decisions 8, 11).
12. The confirmation asks for the password (Decision 8).
13. `Return` dropped from tokens above 1 800 characters (Decision 7).
14. The approver rule deviates from the proposal's Decided list (Decision 10).
15. A locked folder with an overridable `allow_signup` lets a client's writer open sign-up into a
    folder they cannot create in (Decision 14).
16. "Approve…" asks for a confirmation, like "Enable…" (Decision 16).
