## Context

### What a passkey answer carries, and what the idp stores

A **WebAuthn ceremony** is one round trip with an authenticator: the idp sends a random challenge
plus options, the browser hands them to the authenticator, the authenticator signs, the idp checks
the signature (go-webauthn `v0.18.2` does the checking). The idp runs three ceremonies:

| ceremony | where | code |
|---|---|---|
| registration | My profile → Security → Add a passkey (`POST /api/me/mfa/passkeys/options`, then `POST /api/me/mfa/passkeys`) | `BeginPasskeyRegistration`, `FinishPasskeyRegistration` in `backend/internal/auth/passkeys.go` |
| second factor | `/login/mfa`, after the password | `PendingSignIn` (`pending.go`) builds the options, `checkPasskey` (`passkeys.go`) checks the answer |
| passwordless | "Sign in with a passkey" on `/login`, answer posted to `/login/passkey` | `LoginPasskeyOptions`, `PasskeyLogin` (`passkeys.go`) |

Every answer carries signed **authenticator data** with a flags byte. Three flags matter here:

- **UV** (user verified): the authenticator checked who touches it — PIN, fingerprint, Face ID. Varies
  per answer: the same YubiKey answers with UV when asked `required` and it has a PIN, without when
  asked `discouraged`.
- **BE** (backup eligible): the credential *may* be copied to other devices — a synced passkey. Fixed
  when the credential is created; WebAuthn Level 3 says it never changes, and go-webauthn enforces it:
  `webauthn/login.go` (around line 403 in `v0.18.2`) refuses an assertion whose BE differs from the
  stored credential's with "Backup Eligible flag inconsistency detected during login validation".
- **BS** (backup state): it *is* currently backed up. Varies; not used here.

What the `passkeys` table already holds (`migrations/sqlite/00006_mfa.sql`):

```
passkeys: id, user_id, name, credential_id, credential_key, public_key, sign_count, transports,
          backup_eligible INTEGER NOT NULL, backup_state INTEGER NOT NULL, created_at, last_used_at
```

`backup_eligible` is written by `FinishPasskeyRegistration` from `cred.Flags.BackupEligible` and is
`NOT NULL` since the table exists. So **every stored passkey already has its kind**; nothing needs
backfilling.

### What `IDP_PASSKEY_LEVEL` does today

`auth.PasskeyLevel` (`passkeys.go`): a level 0/1/2 for an answer without UV (`none`/`second-factor`/
`sign-in`), one higher with UV; registration and second factor need 1, passwordless needs 2. It is
read in `config.go` (validated), passed through `cmd/idp/main.go` into `auth.Config.PasskeyLevel`, and
held in `auth.Service.level`. It is global: the same for every client, and not visible in the admin
app.

### What the sign-in policy is today

`directory.Policy` (`backend/internal/directory/policy.go`) is the second group of columns of a
`settings` row (`migrations/*/00015_sign_in_policy.sql`, `00016_self_signup.sql`): `require_mfa`,
`require_passkey`, `allow_signup`, `require_approval` (nullable booleans), `signup_folder_id`, and on
the default's row (id = nil UUID, `directory.DefaultSettingsID`) `overridable`, a space-separated list
of the fields clients may set. `directory.Effective(def, own)` lays a client's row over the default's;
`SignInPolicy` is the result, `MFA()` is "require MFA or require passkey". `auth.Meets(amr, mfa,
passkey)` (`model.go`) decides whether a session's methods satisfy it, and is called in four places:

| caller | when |
|---|---|
| `oidc.Authorize` (`authorize.go`, step 3) | `/oauth2/authorize` with a session |
| `oidc.grantAlive` (`grants.go`) | code exchange, refresh, userinfo, introspection |
| `oidc` admin session check (`admin.go`) | each admin API request on a separate admin host |
| `web.meetsDefault` (`policy.go`) | the admin app on the same host (`adminGateOneHost`) |

The profile app (`/profile/…`, served by the SPA handler) and its API (`/api/me/…`, the wrapper in
`web/me.go`) call none of them: they take any valid session (sign-in-policy design Decision 6,
"profile exempt"). Decision 5 below narrows that by one rule.

When a session does not meet the policy and the user has a factor that would, `Authorize` returns
`SignIn` and `web.authorize` redirects to `/login?return=<request>`: the user signs in **from
scratch**, password included. `completeLogin` (`service.go`) creates a new `sessions` row, deletes the
old one, and the `SessionRotated` hook (installed by `oidc.New`) moves the old session's `grants` to
the new one, so the browser's existing sign-ins to applications survive.

### What the session and the grants record

`sessions.amr` and `grants.amr` (copied at code issue, `issueCode` in `authorize.go`) hold the methods:
`pwd`, `pwd otp mfa`, `pwd hwk mfa`, `hwk mfa` (passkey alone with UV), `hwk` (passkey alone without).
That is all a later check has.

## Goals / Non-Goals

**Goals**

- Per kind of passkey answer (security key / synced × with / without UV), an administrator chooses
  sign-in, second factor or not accepted; default plus per-client override, in the admin app.
- Defaults that equal today's default behaviour; `IDP_PASSKEY_LEVEL` migrated and removed.
- Every ceremony and every later check of a session follows the table that governs it.
- A session that falls short of an application's policy is topped up (step-up), not restarted.
- A cleaner Sign-in panel, in the same change.

**Non-goals**

- Checking attestation (proving the authenticator model). The kind stays the authenticator's claim.
- Telling applications the passkey kind in tokens.
- Per-user or per-group passkey rules.
- Showing the kind of each passkey in My profile or the admin app's user page (possible later; not
  needed to enforce anything).

## Decisions

### Decision 1: Four flat policy fields, values reused from `IDP_PASSKEY_LEVEL`

The table is stored as four nullable text columns on `settings`:
`passkey_key_uv`, `passkey_key`, `passkey_synced_uv`, `passkey_synced`, each `sign-in`,
`second-factor`, `none` or NULL (unset). The API, the settings file and the variables use the same
names (`IDP_SETTING_PASSKEY_SYNCED=none`). They join `directory.PolicyFields` in this canonical order:

```
require_mfa require_passkey passkey_key_uv passkey_key passkey_synced_uv passkey_synced
allow_signup require_approval signup_folder_id
```

so `overridable` can name each one separately, `Locked` lists them, `UpdatePolicy` audits each as
`policy.update` with old → new, and `configured.go` locks them — all by adding the names, no new
mechanism. In Go: `directory.PasskeyKind` (`KindKeyUV`, `KindKey`, `KindSyncedUV`, `KindSynced`;
session tokens `key-uv`, `key`, `synced-uv`, `synced`) and `directory.PasskeyUse` (`UseNone` <
`UseSecondFactor` < `UseSignIn`, an ordered type so "at least second factor" is a comparison);
`SignInPolicy.Passkeys [4]PasskeyUse`.

The MariaDB `overridable` column is `VARCHAR(255)`; the longest possible list above is 134
characters (all nine names and eight spaces).

Rejected:

- **One JSON column `passkey_matrix`.** One overridable switch for all four rows, which the owner's
  per-row "Default" column contradicts, and JSON in three dialects for four values.
- **Sixteen booleans or a bitmask.** Unreadable in the audit trail (`policy.update` would record
  `passkey_mask 13 → 9`).
- **New words for the uses** (`passwordless`, `2fa`, `off`). `sign-in`/`second-factor`/`none` are
  the words operators already know from `IDP_PASSKEY_LEVEL` and its docs.

### Decision 2: Built-in values, and the default's effective values in the API

An unset field of the default counts as its built-in value — today `false` for every boolean.
For the four new fields the built-ins are `IDP_PASSKEY_LEVEL=second-factor`, cell by cell:

| level today (default `second-factor`) | answer without UV | answer with UV |
|---|---|---|
| level of the answer | 1: second factor | 2: sign-in |
| new field | `passkey_key`, `passkey_synced` = `second-factor` | `passkey_key_uv`, `passkey_synced_uv` = `sign-in` |

`Effective` gets one more rule: an unset default passkey use counts as its built-in. Since the admin
app should no longer mark "Built-in" values (the owner's screenshots), it needs the value an unset
default stands for — for booleans that is "off", for passkey uses it is not guessable. So
`GET /api/policy` gains `effective` (the same object a client's answer already has, `effectivePolicyJSON`
in `admin_policy.go`), and the UI shows `effective` everywhere instead of re-deriving built-ins.

Rejected: **hard-coding the built-ins in the admin app** (two copies of one rule that must agree);
**storing the built-ins in the default's row by migration** (then "unset" never happens on the
default, but `IDP_PASSKEY_LEVEL`'s migration in Decision 10 needs "unset" to know whether it may
write).

### Decision 3: The kind is the stored backup-eligible flag, and it is a claim

`kindOf(p Passkey, uv bool)` gives `key`/`synced` from `p.BackupEligible` and `-uv` from the answer's
UV flag (`parsed.Response.AuthenticatorData.Flags.HasUserVerified()`, as today). The stored flag and
the answer's flag are the same by go-webauthn's check (Context); the stored one is used because the
policy decision for the second-factor step's *offer* (Decision 6) has to be made before any answer
exists.

**Attestation stays unchecked** (`AttestationPreference: protocol.PreferNoAttestation` in
`newWebAuthn`). The BE flag is therefore what the authenticator says about itself: a modified
software authenticator can claim BE 0 and pass as a "security key". The admin UI's help under the
table and `docs/admin/security.md` say so in those words: "Security key means the authenticator says
its passkey cannot be copied; the idp does not verify the device." A table that trusts security keys
more than synced passkeys protects against *cloud account takeover*, not against a user who wants to
cheat.

Rejected:

- **Attestation with the FIDO Metadata Service** (verify the model by its AAGUID and certificate
  chain). A metadata download and refresh job, a trust store, and most synced passkeys send no
  attestation at all. Far beyond "compact".
- **Transports** (`usb`, `nfc` → security key; `internal`, `hybrid` → other). Reported by the
  browser, not signed, and a phone over `hybrid` can hold either kind.

### Decision 4: An answer with UV never counts less than one without

The table can say `passkey_key: sign-in` and `passkey_key_uv: second-factor`. Read literally, a
YubiKey would be worth *less* when its owner types the PIN. Rather than refuse such tables (which
needs a cross-scope check: the default's row plus each client's override must stay consistent after
every write to either), the effective use of an answer with UV is the *higher* of its two cells:
`use(kind, uv=true) = max(cell(kind-uv), cell(kind))`. The UI shows the cell as entered; the docs
state the rule; a scenario pins it.

Rejected: **validation on write** (refusing a client's override because the default later changed
leaves stored rows invalid; refusing the default's change because of some client's row is
surprising); **literal reading** (perverse: the browser asks `preferred`, the key verifies, and the
answer is then worth less).

### Decision 5: Which table governs which ceremony

The governing policy of a return target already exists (`web.returnPolicy`, sign-in-policy design
Decision 6): an authorization request's client's effective policy (the default's for an unknown
client or `idp-admin`); the default's for the admin app on the same host; **none** for anything else
(the profile app is exempt from Require MFA / Require passkey). For passkey uses "none" is not an
option — some table must say whether a PIN-less key may sign in to My profile — so:

| ceremony | table |
|---|---|
| passwordless on `/login?return=X` | X's governing policy, **the default's where none governs** |
| second factor on `/login/mfa` (pending sign-in for X) | same |
| step-up for X (Decision 8) | X's governing policy (a step-up exists only where one governs) |
| registration in My profile | the default's |

The decision is made with the table in force **when the answer arrives** and with the return target
the answer is posted with, as passkey-levels Decision 3 made it with the level. A visitor who posts
a passwordless answer with `return=/profile/` to profit from the default's looser table gains nothing
for `hr`: the session records the kind (Decision 7) and `/oauth2/authorize?client_id=hr` re-judges it
with `hr`'s table (Decision 9).

**The other direction: a client's looser table must not open My profile.** Take `kiosk` with
`passkey_key: sign-in` (a PIN-less key signs in alone there) while the default keeps the built-in
`second-factor`. Someone holding alice's stolen PIN-less YubiKey opens
`/login?return=/oauth2/authorize?client_id=kiosk…`, chooses "Sign in with a passkey", touches the key:
the answer is judged by `kiosk`'s table and accepted, a session `hwk` / `key` is created. Every other
client re-judges that session (Decision 9) and refuses it. But My profile accepts *any* valid session
today, and the session is fresh, so "Recent authentication" (15 minutes) is satisfied too: the thief
could register a passkey of their own, remove alice's TOTP secret, and from then on sign in everywhere.
Before this change that was impossible, because the one global level judged every ceremony alike.

So the profile app and `/api/me/…` accept a session only when its **first factor counts under the
default's passkey uses** (Decision 9's first rule, with the default's table): a session holding `pwd`
always passes; a passkey-alone session passes when its kind's use under the default is `sign-in`; a
legacy session (Decision 7) passes as before. Any other session is treated as no session there:
`/profile/…` redirects to `/login?return=…` and `/api/me/…` answers 401 (the app then goes to `/login`).
The session itself is not ended; it keeps working for `kiosk`. Require MFA / Require passkey still do not
apply to My profile — the exemption exists so that users can enrol their first factor, and that stays.

Rejected: **keeping the profile fully exempt** (the escalation above); **refusing client overrides that
loosen the default** (the owner's example, "the HR application accepts security keys alone", is
exactly such an override); **ending the session** (it is valid for `kiosk`, which allowed it).

Registration is judged by the default only. Rejected: **"accept if any client accepts it"**: a
PIN-less key could then be registered because some obscure client accepts it, and then count as "a
second factor" (`HasSecondFactor`) everywhere — sending its owner to a second-factor page that does
not offer it. The cost of the chosen rule: a client that overrides `passkey_key: second-factor`
while the default says `none` only benefits keys that were registered *with* a PIN (and answer
without one later). Documented under the table.

### Decision 6: The user-verification request and the offer, per ceremony

The options' `userVerification` (`required` | `preferred` | `discouraged`) asks the browser how hard
to try for UV. Before the answer the idp knows the *candidate kinds*: for the second-factor step and
the step-up, the user's passkeys (BE known), and only those whose kind *with* UV reaches "second
factor" are listed (`allowCredentials`, go-webauthn `webauthn.WithAllowedCredentials`); for
passwordless, all four kinds (no user known yet); for registration, both kinds (the key does not
exist yet).

| situation | request |
|---|---|
| no candidate reaches the need even with UV | ceremony **not offered** (no passkey button / no passkey in the list / registration refused with 409 `passkeys_off`) |
| no candidate reaches the need without UV | `required` |
| second factor or step-up, every candidate reaches it without UV | `discouraged` (touch only; today's behaviour for the default) |
| otherwise | `preferred` |

The need: `sign-in` for passwordless; `second-factor` for the second-factor step and the step-up;
"anything but `none`" for registration.

Worked example, the default with `passkey_key: none` (strict keys), everything else built-in; bob has
a PIN-less YubiKey and an iPhone passkey:

- `/login/mfa` lists both (the YubiKey reaches second factor *with* UV: `key-uv` is `sign-in`); not
  every candidate reaches it without UV (`key` is `none`) → `preferred`. The YubiKey answers without
  UV (it has no PIN) → `key`, `none` → refused, 401, last use not recorded. The iPhone answers →
  `synced-uv` → accepted.
- My profile → Add a passkey: `key` is `none`, `synced` is `second-factor`, so not every kind without
  UV is refused → `preferred`. A second PIN-less YubiKey is refused (`passkey_failed`); a key with
  PIN registers.

### Decision 7: The session and the grant record the passkey kinds; tokens do not change

New column `passkeys` (`TEXT NOT NULL DEFAULT ''`; MariaDB `VARCHAR(64)`) on `sessions` and on
`grants`: the kinds of the passkey answers the session was signed in with, space-separated in the
order `key-uv key synced-uv synced`. `issueCode` copies it into the grant beside `amr`. Examples:

| how alice signed in | `amr` | `passkeys` |
|---|---|---|
| password | `pwd` | `` |
| password, then YubiKey touch | `pwd hwk mfa` | `key` |
| iPhone passkey alone, Face ID | `hwk mfa` | `synced-uv` |
| password, then step-up with TOTP | `pwd otp mfa` | `` |
| password + iPhone passkey, then step-up with YubiKey PIN (for a client not accepting synced) | `pwd hwk mfa` | `key-uv synced-uv` |

It is a list because a step-up (Decision 8) can add a passkey to a session that already holds one
whose kind did not count for the client asking.

**The email verification step carries the kinds too.** A passkey sign-in of a user whose email is not
verified creates no session yet: `finish` (`auth/verify.go`) seals a `verifyState` (`__Host-idp_verify`,
30 minutes) holding `amr`, and `completeVerify` later creates the session from it. If only `amr`
travelled, carl's sign-in with his synced passkey would end as a session `hwk mfa` with `passkeys = ''`
— a *legacy* row by the rule below, judged by `amr` alone, bypassing every table for its lifetime. So
`verifyState` gains `Passkeys`, and `completeLogin` refuses (an internal error, caught by a unit test)
any call whose methods contain `hwk` while its kinds are empty: no code path written after this change
can create a legacy row. A passkey verification sealed before the upgrade (at most 30 minutes old)
carries `hwk` without kinds, so the refusal meets it too: `completeVerify` answers it as an expired
verification (`ErrPendingInvalid`, "start again"), and its user signs in once more. See
"Implementation notes" for why this was preferred over letting such a state through.

**What `acr` and `amr` say to a client.** They describe the session, not the client's table. When crm
does not require a second factor, and alice's session is `pwd hwk mfa` / `key` while crm's table says
`passkey_key: none`, crm's code is issued (the password is enough for crm) and its ID token carries
`acr` `mfa`, `amr` `["pwd","hwk","mfa"]`. That is true of the session; it is not a statement that crm's
table accepts the passkey. A client that needs the idp to *enforce* a second factor under its own table
asks for it — Require MFA in its policy, or `acr_values=mfa` in the request — and then the table decides
(Decision 9), with a step-up where needed. `docs/admin/configuration.md` says this beside the table.
Rejected: **computing `acr` per client from its table** (`acr` would differ between clients for one
session, and `amr` would contradict it).

The OIDC claims stay as they are: `amr` is the session's methods, `acr` is `mfa` when they contain
`mfa`, else `pwd`. `amr` is copied verbatim into tokens, so new tokens there would reach every client.

Rejected:

- **`swk` for synced passkeys in `amr`** (RFC 8176 "software-secured key"). Arguably more truthful,
  but it changes `amr` for most users (iCloud/Google passkeys), and any client that checks for `hwk`
  breaks. The kind is a claim anyway (Decision 3).
- **A new token claim with the kind.** No client asked; compactness.
- **One kind column** (the last passkey used). Loses the earlier kind after a step-up; a client that
  accepted the earlier one would then reject the session.

**Sessions and grants from before this change** have `passkeys = ''` while `amr` contains `hwk`.
They are judged by `amr` alone, exactly as before (Decision 9). Since the built-in table equals
the old default, that is the same result until someone edits the table; such sessions end within
`IDP_SESSION_MAX_AGE` (168 h), and their grants with them unless offline. Rejected: **counting them
as "kind unknown, does not count"** — every existing refresh token from a passkey sign-in to a client
requiring MFA would be refused the moment the binary is upgraded.

### Decision 8: Step-up on `/login/mfa`, as a new session that replaces the old

When `/oauth2/authorize` finds a session that does not meet the client's policy (Decision 9), it now
distinguishes three cases (`Authorize` step 3, new outcome `StepUp`):

| the session | the user | answer |
|---|---|---|
| its first factor does not count for this client (a passkey alone whose kind is not `sign-in` here, or a legacy session that fails) | — | `/login?return=<request>`, as today |
| it holds the password (`pwd` in `amr`) | has a qualifying factor | `/login/mfa?return=<request>`: **step-up** |
| it holds the password | has none | the "… requires two-step sign-in / a passkey" page, as today |

A **qualifying factor** is a TOTP secret (unless a passkey is demanded) or a passkey whose kind *with*
UV reaches `second-factor` under the client's table. Recovery codes are offered at the step-up
wherever TOTP would be, but do not by themselves make a user "have" a factor — as today, they exist
only beside one.

The step-up uses the existing page and route. `GET /login/mfa` today: valid pending cookie
(`__Host-idp_mfa`) → second-factor page, else redirect `/login`. New order: (1) a valid pending
sign-in → as today; (2) else a valid session and a `return` parameter → the step-up for that return
target: what the target demands is computed from `returnPolicy(return)` plus, for an authorization
request, its `acr_values`; if the session meets it, or no policy governs the target, redirect to the
target; if the session has no password, redirect to `/login?return=…`; else render `mfa.html` with
the qualifying factors (the same template; "Lost your passkey?" links to `/profile/security`, and a
"Sign in again" link goes to `/login?return=…`); (3) else `/login`. `POST /login/mfa` follows the same
order, with `return` as a form field. The demand is re-computed on every request — no step-up cookie
exists; the session is the state. The `return` value goes through `safeReturn` (the return target
rules) like every other one, so `/login/mfa?return=//evil.example/` cannot become an open redirect.

The one thing that *is* sealed is the passkey challenge, as everywhere: a WebAuthn assertion must be
checked against the challenge the idp issued, and the idp keeps no server-side state for it. The
step-up seals it under its own purpose `passkey-stepup` and binds it to the **session id**, as
registration already binds its state (`registerState.Session`), not merely to the user as the pending
sign-in's `passkey-mfa` state does. Thus a challenge issued to one of alice's browsers, or to her
pending sign-in, does not complete a step-up of another session. Rejected: **reusing `passkey-mfa`
bound to the user** — then a state captured from one flow is good in another for five minutes.

**max_age.** `Authorize` builds the return target for `/login` without `max_age` and `prompt=login`
(`r.canonical`), because a sign-in from scratch satisfies both. A step-up does not: it keeps the old
`auth_time`. Example: `max_age=3600`, alice's password is 50 minutes old, the step-up page sits open for
15 minutes; were `max_age` dropped, crm would get a code whose `auth_time` is 65 minutes old. So the
step-up's return target is the canonical request **plus `max_age`**; after the step-up `Authorize`
checks it again and sends alice to `/login` if the time has run out.

**What the step-up skips.** It never runs the email verification step or the approval check: the
session it starts from passed them, and `completeLogin` is called directly (not through `finish`).

On a correct factor, `auth.StepUp` calls `completeLogin` with: the session's user; **the old
session's `auth_time`**; methods = old ∪ the new factor's ∪ `mfa`, in the order `pwd otp hwk mfa`;
`passkeys` = old ∪ new kind; no password fingerprint (the password was checked when the session was
made, and a password change ends sessions); `prevCookie` = the session's cookie. `completeLogin`
creates the new row, deletes the old one, and `SessionRotated` moves its grants — the same path a
second sign-in takes today. The new cookie replaces the old (an upgrade of privilege gets a fresh
token, against session fixation).

Throttle and failures are the second-factor step's: a TOTP or recovery code counts on the account key
`mfa:<user id>` and the address, a passkey answer on the address only (as `SecondFactor` does today);
`signin.failure` with step `second_factor`, 401 on a wrong factor. A completed step-up records
`signin.success` with `{"amr": …, "passkeys": …, "step_up": true}` in the transaction that creates the
new session, and counts as a completed sign-in in the statistics (step `second_factor`, outcome
`success`, then completed) — it is the moment the client's sign-in completes.

The same-host admin gate (`adminGateOneHost` in `web/policy.go`) uses the same three cases with the
default's policy: it redirects to `/login/mfa?return=/admin/…` where it redirected to `/login`.
On a separate admin host the admin app signs in through `/oauth2/authorize?client_id=idp-admin`, so
it gets the step-up from `Authorize` without further work.

Not covered, on purpose: when the default is tightened *while* the admin app is open, its next API call
answers 401 and the app sends the browser to `/login?return=<path>` ("Admin app session handling"), a
full sign-in rather than a step-up. It happens right after an administrator tightened the default
(after the confirmation dialog warned of it); teaching the app to tell "signed out" from "not enough"
would need a second 401 code and app logic for a rare moment.

Rejected:

- **A separate route `/login/step-up`.** A second template and handler pair for the same form; the
  route table in `docs/admin/overview.md` grows. Reusing `/login/mfa` costs one branch.
- **A sealed step-up cookie** like the pending sign-in. Nothing to remember that the session and the
  return target do not already say.
- **Updating the session row in place** (`amr`, `passkeys`, `token_hash`). Avoids a new id, but
  `completeLogin` already does everything needed (rotation, grants, audit event in one transaction),
  and the session id changing is what every re-sign-in does today.
- **`auth_time` = now.** A TOTP code would then satisfy `max_age` for a session whose password was
  typed hours ago. `max_age` keeps meaning "the password (or passkey sign-in) was this recent".
- **Step-up for passkey-alone sessions** (ask for the password on top, or a TOTP code). The first
  would be a password form on `/login/mfa`; the second yields `hwk otp mfa`, two possession factors.
  `/login` already does password + second factor.

### Decision 9: Which proofs count, and when a session meets a policy

`auth.Meets(amr, passkeys string, pol directory.SignInPolicy, wantMFA bool) bool` replaces
`Meets(amr, mfa, passkey)`; the four callers (Context) pass the session's or grant's `passkeys` too,
and the profile gate (Decision 5) asks only the first-factor part, `auth.FirstFactor(amr, passkeys,
pol)` with the default's policy, which `Meets` uses too; Require MFA / Require passkey play no part
there.
Under a policy's table:

- the password, a TOTP code and a recovery code always count;
- a passkey used after the password (`pwd` in `amr`) counts for each recorded kind whose use is
  `second-factor` or `sign-in`;
- a passkey used alone (no `pwd`) counts when its kind's use is `sign-in`; with UV it is two factors
  (`hwk mfa`), without one (`hwk`).

A session **meets** the policy when what counts includes a first factor, two factors where a second
factor is demanded, and a passkey where a passkey is demanded. Legacy rows (`hwk` in `amr`, empty
`passkeys`) skip the table and are judged by `amr` as before.

| session | `hr`: `passkey_synced_uv: second-factor`, require MFA | `wiki`: built-ins, require passkey |
|---|---|---|
| `pwd` / `` | no second factor → step-up | no passkey → step-up |
| `pwd hwk mfa` / `synced` | `synced` is `second-factor` → meets | meets |
| `hwk mfa` / `synced-uv` | first factor does not count → `/login` | meets |
| `pwd otp mfa` / `` | meets | no passkey → step-up offering passkeys only |
| `hwk mfa` / `` (legacy) | judged by `amr`: meets | meets |

### Decision 10: `IDP_PASSKEY_LEVEL` is migrated once at start, then warned about

A goose migration cannot read the environment, so the migration happens in the binary, after the
schema migrations and after `Configure` (settings provisioning), in a new
`directory.MigratePasskeyLevel(ctx, level)` called from `cmd/idp/main.go`:

1. `config.go` keeps reading `IDP_PASSKEY_LEVEL`, still refusing a value other than `none`,
   `second-factor`, `sign-in` (naming it), and no longer passes it to `auth`. It is exempt from the
   generic "unknown `IDP_` variable" warning, which would otherwise fire as well.
2. When set: if none of the four fields is set in the stored default **and** none is configured, write
   the four values the level stood for, through `UpdatePolicy(ctx, directory.System,
   DefaultSettingsID, …)` — one `policy.update` event by the system, in one transaction under the
   policy lock, so two replicas starting together write once (the second finds them set).
3. When set, always: `slog.Warn("IDP_PASSKEY_LEVEL is no longer used: the passkey table of the default
   sign-in policy decides; remove the variable", "migrated", <bool>)`.

| `IDP_PASSKEY_LEVEL` | `passkey_key_uv` | `passkey_key` | `passkey_synced_uv` | `passkey_synced` |
|---|---|---|---|---|
| `none` | `second-factor` | `none` | `second-factor` | `none` |
| `second-factor` | `sign-in` | `second-factor` | `sign-in` | `second-factor` |
| `sign-in` | `sign-in` | `sign-in` | `sign-in` | `sign-in` |

(`second-factor` writes the built-ins explicitly; harmless, and it makes "migrated" visible in the
audit trail.)

Rejected:

- **Refuse to start while it is set.** Safe, but the owner asked for the value to be carried over;
  refusal makes every operator who used `none` or `sign-in` re-enter it by hand, and a restart loop
  in a container is a worse failure than a warning.
- **Keep it as a fallback for an unset default.** Two sources of truth forever, one invisible in the
  admin app.
- **Write it on every start.** Would overwrite an administrator's later edit in the app.

Known edge, accepted: the "none set" test cannot tell "never migrated" from "an administrator later set
all four back to unset". With `IDP_PASSKEY_LEVEL=none` still in the environment, such a reset is undone
at the next start (with a new `policy.update` event by the system). The warning at every start, the
upgrade note in `deployment/README.md` and that event all point at the variable. Rejected: **remembering
the migration** (a marker row or a search of the audit trail, which is purged) — machinery for a
variable that is meant to disappear.

### Decision 11: Settings provisioning needs only the four names

`config/settings.go`: four entries in `settingFields` with a new kind `kPasskeyUse` (a YAML string, one
of the three values, else refused naming the key), and the four names in `overridableNames`;
`directory/configured.go`: the four names in its field list and in `apply` and `policyConfigured`.
The platform rule ("any theme or sign-in policy field, under its API name"; `IDP_SETTING_` + upper
case) then covers them without a spec change; the new requirement "Passkey use" carries a scenario
for it.

### Decision 12: The admin API

`GET /api/policy` and `GET /api/clients/{id}/policy` carry the four fields like the others (own value
or `null`), and both now carry `effective`. A value other than the three is refused with 422 naming
the field (`directory.InvalidError`, like the folder). Nothing else changes: locking, configuration
and audit come with the field names (Decision 1).

```json
GET /api/clients/{hr}/policy
{ "require_mfa": true, "require_passkey": null,
  "passkey_key_uv": null, "passkey_key": null, "passkey_synced_uv": "second-factor", "passkey_synced": null,
  …,
  "locked": ["passkey_key", "allow_signup", …],
  "effective": { "require_mfa": true, "require_passkey": false,
                 "passkey_key_uv": "sign-in", "passkey_key": "second-factor",
                 "passkey_synced_uv": "second-factor", "passkey_synced": "second-factor", … } }
```

### Decision 13: The Sign-in panel, reworked

Problems in the owner's screenshots and what replaces each:

| today | after |
|---|---|
| client row: "Own" toggle + value toggle | one three-choice control `Default (Off)` \| `On` \| `Off`; the first saves `null` |
| chips "Default", "Built-in", "Implied by passkey" | outside editing, text: `On`, `Off · from default`, `On · fixed by default`; no "Built-in" (the effective value is shown, Decision 2); implied MFA is `On` with a lock and the muted hint "Implied by Require passkey" |
| floating "Clients may override" header | default page: an aligned grid, columns label · value · **Clients may override** (headed, `Yes`/`No` outside editing, a toggle while editing) |
| three lines of prose | one line per section, per-row help muted under the label |
| strength and sign-up mixed | two `kit-section`s: **Sign-in strength** and **Sign-up**, each with its own Edit / Save / Cancel; the info box and the "not admitted" warning move into Sign-up |
| disabled toggles as display | no control outside editing at all |

Section lines (default / client):

- Sign-in strength: "What applications and the administration demand at sign-in. The passkey table
  also applies to My profile." / "What crm demands at sign-in."
- Sign-up: "Whether people can create their own account, and where it is created." (both)

Row help (muted, under the label): Require MFA "A password alone is not enough."; Require passkey
"The second factor must be a passkey."; the passkey table, under its heading: "Security key: the
authenticator says its passkey cannot be copied (not verified by the idp). Synced: kept in a
password manager or cloud account. A PIN or biometrics never makes a passkey count for less.";
Allow sign-up "Shows a sign-up link on the sign-in page."; Require approval "New accounts wait for an
administrator."; Sign-up folder "Where new accounts are created."

The passkey table (client `hr`, editing):

```
                                     Default            Sign-in   Second factor   Not accepted
Security key, PIN or biometrics      (•) Sign-in         ( )        ( )             ( )
Security key, touch only             Second factor · fixed by default                    🔒
Synced passkey, PIN or biometrics    ( ) Sign-in         ( )        (•)             ( )
Synced passkey, no verification      (•) Second factor   ( )        ( )             ( )
```

Outside editing the same table marks the effective cell of each row with a check icon (with an
accessible label, e.g. "Sign-in, from default") and draws no radio buttons. On the default page the
Default column is absent and a "Clients may override" column follows.

The confirmation before saving the default ("This applies to the administration at once. You may
have to sign in again.") also appears when a passkey use is lowered, since that can end the
administrator's own admin session's standing just as switching on Require MFA can.

Components: `policy-editor.ts` is rewritten as **one component that renders both `kit-section`s**,
each with its own Edit / Save / Cancel, from one loaded policy (one `GET` per page, as today); while one
section is being edited the other offers no Edit, so a save never races the other section's form.
`settings-page.ts` and `object-pane.ts` place it once, without the `<section class="kit-section">`
wrapper they put around it today. The three-choice client rows are **native radio inputs in a
`<fieldset class="seg">`**, the segmented-control look that `admin/src/styles.scss` already has for the
Access section's Incoming / Outgoing switch (`access.ts`), extended there with a rule for checked
radios; native radios sharing a `name` bring arrow-key navigation and screen-reader semantics for free.
The passkey table uses native radios in its cells. `Toggle` from `@idp/kit` stays for the default
page's values and the "Clients may override" column.

Rejected: **one Edit for both sections** (a save then mixes a confirmation-worthy strength change with
a harmless sign-up change); **two editor instances (`part: 'strength' | 'signup'`) sharing a signal
store** (after a save in one, the other must see the new effective values, e.g. the implied MFA or the
"not admitted" warning; one component has that for free); **a new `<idp-choice>` component** (one
user, and the look already exists as `.seg`); **a `<select>` per client row** (hides the default's
value until opened); **read mode as disabled radios** (the very pattern the owner objected to).

The panel deliberately departs from "Attribute display", which keeps disabled toggles and an unchanged
layout between viewing and editing for an object's *attributes*. The sign-in policy is not an
attribute form (it has a Default column and locks no attribute has), and the owner asked for text
outside editing; "Attribute display" is left as it is.

#### Owner feedback of 2026-12-05: toggles and bars in both modes (supersedes the three-state control)

After the first implementation the owner looked at the panel again and asked for a different
treatment. This supersedes, above, the three-choice `Default (Off)` | `On` | `Off` rows, the
`<fieldset class="seg">` radios, "read mode as text", the marked-cell passkey table and the "Implied
by Require passkey" hint. Everything else of Decision 13 (two sections, one Edit each, the
confirmation, the Sign-up info box and warnings, the help texts, configured pins) stands.

**Same controls in both modes.** Reading draws exactly the controls editing draws, disabled; Edit
only enables them. Nothing changes width, height or position: the grid's columns have fixed widths
(`--bar-max: 15rem` for a bar), the "kept value" line shows in both modes, and Edit and Save / Cancel
share one box of fixed size in the section head. The earlier rejection of "read mode as disabled
radios" is reversed by the owner: what he objected to was two toggles per row and chips, not disabled
controls as such.

**Required sign-in: one bar for two fields.** The owner's request — "req mfa / mfa matrix can
probably go into one row" — became one row, **Required sign-in**, drawn like a passkey row: a bar of
three steps filled from the left, `Password` → `Second factor` → `Passkey`. Storage and API stay as
they are (`require_mfa`, `require_passkey`, two `*bool` columns); the editor maps:

| bar | `require_mfa` | `require_passkey` |
|---|---|---|
| Password | false | false |
| Second factor | true | false |
| Passkey | true | true |
| (client) use default | null | null |

Read back, the bar shows `passkey` when `require_passkey` is on, else `mfa` when `require_mfa` is on,
else `password` — so a stored `require_mfa: false, require_passkey: true` (possible through the API)
shows as Passkey, which is what it means (a passkey implies a second factor). On the default, a field
unset as loaded and chosen `false` stays unset (it is false then), as for the passkey rows below; so
lowering the default from Second factor to Password sends `{"require_mfa": false}` only. On a client,
choosing a step sets **both** fields, so the client's level does not silently move with the default's
other field: with the default at Passkey and crm choosing Second factor, crm stores `require_mfa:
true, require_passkey: false` (a lone `require_mfa: true` would leave `require_passkey` following the
default's `true`, and crm would still demand a passkey). A client's own bar shows "use default" only
when both its fields are `null`.

"Clients may override" on this row writes both names into the default's `overridable` list. A client's
row is locked when the default lets clients override **either** field not; a list naming only one of
the two cannot be made in the panel, only through `PATCH /api/policy` or the settings file. For that
case the row shows locked, and its "kept value" line is left out when an own value sits on the field
that is still overridable (that value does apply, so "has no effect" would be false). Rejected:
**a fifth API field `level`** (a migration, a settings-file key and an audit name for what two fields
already say); **locking the row only when both are locked** (then choosing Passkey on a client whose
`require_passkey` is locked would silently send only `require_mfa`); **keeping two toggles with the
implied-MFA hint** (the owner's request).

**Booleans: toggles, and a four-state switch for a client's own value.** The default page keeps the
kit's `<idp-toggle>` for values and for "Clients may override". A client page has two columns:
**Default**, a disabled `<idp-toggle>` with the default's effective value, and **This client**, a new
`<idp-policy-switch>` (`admin/src/app/policy-controls.ts`) with four looks — an empty outline (follows
the default, saved as `null`), off, on, and the empty outline with a lock (not overridable, not
clickable). A click cycles follows default → off → on → follows default. It is one `<button>` whose
accessible name carries the state ("Allow sign-up: follows default", "…: off", "…: on", "…: locked to
default"); rejected: `role="switch"` (a switch has two states, and `aria-checked="mixed"` would read
as "partially checked", not "follows the default").

**Passkey rows: bars.** `<idp-step-bar>` (same file) draws one kind as three segments, `Not accepted`
→ `Second factor` → `Sign-in`, filled from the left up to and including the chosen one; a click on a
segment chooses it. It is a radio group of native radios (arrow keys and screen readers for free),
named after the kind. On a client a small outline after the bar is the "use default" radio; locked, the
segments are an outline with a lock and every radio is disabled. The column headers above the bars
name the three steps. The same component draws Required sign-in. Rejected: **a `<table>` with a radio
per cell** (needs a wide fixed layout, which scrolled inside the panel; the owner asked for no inner
scroll area) and **a `<select>`** (hides the order of the uses).

**No inner scrolling.** The grid's columns are `minmax(0, …)` so bars shrink with the section (each
segment at least 1.5rem); below 48rem the label moves above its row and the two control columns stay
side by side, headed as on a wide screen.

**Sign-up folder.** On a client the folder row has the same two columns: the default's folder in a
read-only `<idp-folder-field>` (new `readonly` input: the same box, nothing to click), and crm's own
folder field, reading "Use default" while crm sets none; × on crm's folder returns it to the default
(`null`). Locked, the own field is read-only, reads "Locked to default" and shows a lock beside it.
Rejected: a "use default" switch beside the folder field (a second control in a row where × already
says it).

### Decision 14: Registration when the default accepts no passkey at all

When all four effective uses of the default are `none`, `POST /api/me/mfa/passkeys/options` is
refused with 409 `passkeys_off`, and My profile says "Passkeys are turned off on this server." instead
of starting the browser dialog. Without it the browser would ask for a touch and the idp would then
refuse every answer. Existing passkeys stay listed and removable.

### Decision 15: Users whose passkeys stop counting

"A user has a second factor" stays "has a TOTP secret or a passkey" (Second-factor step), whatever
the table says. So bob, whose only factor is a PIN-less YubiKey, after the default is set to
`passkey_key: none`: password → `/login/mfa` → no passkey offered, only his recovery codes; without
codes, an administrator removes his second factors (admin app, user page). This is today's
`IDP_PASSKEY_LEVEL=none` behaviour; `docs/admin/configuration.md` warns about it next to the table.
Today such a page would render an empty form; now, where the step offers no factor at all, it says
"None of your second factors is accepted here. Ask an administrator." and offers only the existing way
out (`/login/mfa/cancel`, back to `/login`).

Rejected: **treating such a user as having no second factor** — tightening the table would silently
turn a two-factor account into a password-only one.

## Implementation notes

Choices made while implementing, where the decisions above left a detail open or where the code
turned out simpler another way. Each one names what was rejected.

**`SignInPolicy.Use(k)` takes the kind with its UV, not `(kind, uv)`.** Task 1.2 sketched
`Use(kind, uv bool)`. In the code the kind already *is* the pair: `directory.KindOf(synced, uv)` gives
one of `key-uv key synced-uv synced`, and `kindOf(p Passkey, uv bool)` in `auth` builds it from the
stored backup-eligible flag and the answer's UV. So `pol.Use(directory.KindSyncedUV)` applies
Decision 4 (the higher of `synced-uv`'s and `synced`'s cell) and `pol.Use(directory.KindSynced)` reads
the one cell. Example, with hr's table `synced-uv: second-factor`, `synced: sign-in`:
`Use(KindSyncedUV)` = `sign-in`. Rejected: the two-argument form, which every caller would have had to
unpack from a kind it already held.

**Registration reads the default's policy inside `auth`.** Decision 5 says registration in My profile
is judged by the default's table. `BeginPasskeyRegistration` and `FinishPasskeyRegistration` read it
themselves (`directory.DefaultSettingsID`) instead of taking it from `web`, because no caller has any
other table to pass: the profile API has no return target. Rejected: a policy parameter that every
call site fills the same way.

**`PolicyOf`: the table is passed as a function.** `PasskeyLogin`, `PendingSignIn` and `SecondFactor`
take `pol PolicyOf` (`func(ctx, ret string) (directory.SignInPolicy, error)`), which `web` provides as
`h.passkeyPolicy`: the governing policy of the return target, or the default's where none governs.
`auth` learns the return target only when it opens the sealed state, and Decision 5 wants the table
read *when the answer arrives*, so a value computed by the handler beforehand would be the wrong one
for a state carrying another target. Rejected: importing `web`'s return-target rules into `auth`.

**`Login`'s `passkeyOnly` callback returns the policy as well.** It became
`func(ctx) (pol SignInPolicy, required bool, err error)`: "has a qualifying passkey" (task 3.4) needs
the table that also says whether a passkey is required, so one read serves both. Rejected: two
callbacks reading the same settings twice.

**The step-up page with no qualifying factor redirects to the target.** Decision 8's third case (a
password session whose user has no factor that would meet the demand) is decided by `Authorize`,
which shows the "requires" page. If someone opens `/login/mfa?return=…` directly in that state, the
handler redirects to the return target instead of rendering a step-up page with nothing on it;
`Authorize` then shows the "requires a passkey / second factor" page with its link to My profile.
Example: bob has only TOTP, wiki requires a passkey; `/login/mfa?return=/oauth2/authorize?client_id=wiki…`
answers 303 to the authorize URL, which renders "Team wiki requires a passkey." Rejected: a third
variant of `mfa.html` duplicating that page.

**The step-up page names the demander generically.** It says "This application requires two-step
sign-in." for an authorization request and "The administration requires …" for the admin app on the
same host, as the pending sign-in's second step already does (`requirer` in `web/mfa.go`), and "a
passkey" where only a passkey would do. Rejected: looking up the client's display name for the page,
a directory read for one word, and a name the user just saw on the application itself.

**A client's policy answer also carries the default's effective values.** The Sign-in panel's
Default column shows the default's value even where the client holds its own value; `effective` alone cannot say what the default would give then. `GET
/api/clients/{id}/policy` therefore carries `default`, the default's effective values in the shape of
`effective` (e.g. `"default": {"require_mfa": true, …, "passkey_synced_uv": "sign-in", …}`); the
admin-api delta says so. Rejected: a second `GET /api/policy` from the client page (it needs `read` on
the root folder, which a client's editor need not hold), and showing a bare "Default" while the client
holds its own value (the owner's screenshots asked for the value to be visible).

**Choosing the built-in again on the default keeps the field unset.** The default's passkey rows are
radios without a "built-in" choice (Decision 13: no built-in mark). If an administrator switches
`passkey_key` from Second factor to Sign-in and back before saving, nothing is sent, and the field stays
unset (so a later `IDP_PASSKEY_LEVEL` migration could still apply). A field that is already set keeps
an explicit value when its built-in is chosen. Rejected: a fourth "Built-in" radio per row.

**A pre-upgrade passkey verification signs in again** (Decision 7). `completeLogin` refuses `hwk`
without kinds, with no exception for states sealed before the upgrade. Rejected: an exception that
lets such a state through as a legacy row; it would be the only path that can still create one, kept
for at most 30 minutes after an upgrade, to spare a user one sign-in.

## Risks / Trade-offs

- [The kind is self-reported] → stated in the UI help and the security docs (Decision 3); a strict
  table still raises the bar against stolen cloud accounts, which is what it is for.
- [Tightening the table signs people out of applications] → refusals at refresh are not revocations
  (sign-in-policy Decision 9): relaxing again restores them; the default's confirmation dialog covers
  the admin app.
- [Step-up keeps `auth_time`] → an application using `max_age` still forces a fresh password; one
  that does not can now get `mfa` on a session whose password is older. That was already true of
  `acr_values=mfa` today after a re-sign-in within the session's lifetime; documented in
  `docs/users/sign-in-policy.md`.
- [Legacy sessions skip the table] → bounded by `IDP_SESSION_MAX_AGE` and, for offline grants, by
  their own lifetime; an administrator who must cut them off at once tightens and also ends sessions
  (user page → sign out everywhere).
- [A client's looser table could have opened My profile] → closed by judging profile sessions by the
  default's passkey uses (Decision 5); the cost is that such a session must sign in again to reach
  My profile.
- [`acr` `mfa` from a passkey the client's table does not accept] → only where the client demands no
  second factor; documented (Decision 7).
- [Larger template branching on `/login/mfa`] → covered by golden pages for both variants.

## Migration Plan

1. Deploy: goose applies `00020_passkey_matrix.sql` (nullable columns and defaulted columns, no data
   move). Then `MigratePasskeyLevel` writes the default's table once if `IDP_PASSKEY_LEVEL` is set.
2. Operators remove `IDP_PASSKEY_LEVEL` when they see the warning. `deployment/README.md` gets an
   upgrade note.
3. Rollback: restore the backup and run the previous image (the previous image refuses schema 20, as
   every migration README case says).

## Open Questions

None. The owner's decisions of 2026-12-05 settle the table, its defaults, its place, the step-up and
the panel; the remaining choices are recorded above.
