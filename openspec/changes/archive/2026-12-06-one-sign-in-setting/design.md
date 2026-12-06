## Context

The design source is §1 of docs/proposals/rework-sign-in (one setting, levels, `acr_values=mfa`, the
passkey checkbox, the self-lock-out check, no upgrade path). This change is B1 of that proposal's split:
it changes *what is judged*, not *the flow*. The flow (name → password → second factor) stays as A3 left
it; B2 brings mail codes, C1 enrolment in the flow, C2 a My profile that only removes.

## Decisions

### 1. The setting lives in the default's settings row; clients carry none

The settings table already has one row for the default (id = nil UUID) and one per client for theming.
The sign-in group of columns shrinks to `sign_in`, `passkey_sign_in`, `allow_signup`,
`require_approval`, `signup_folder_id`, meaningful on the default's row only. The migration clears the
sign-up columns on client rows and deletes client rows left with nothing (empty theme). The API keeps
the path `/api/policy` and the audit action `policy.update` (with its detail `{"policy":"default",
"changes":{…}}`), so that the audit list and existing links keep working; only the field names change.

*Rejected:* a new `sign_in_settings` table — one more table for five columns that already have a home.
*Rejected:* keeping per-client columns "for later" — dead columns that the spec would have to explain.

### 2. Levels are numbers 1–3, with the setting's names

`directory.Level`: 0 none, 1 password, 2 second-factor, 3 passkey; the setting and the API use the
names. Sessions and grants store the number (`SMALLINT NOT NULL CHECK (level BETWEEN 1 AND 3)`; SQLite
cannot add a NOT NULL column without a default, so there the default is 0, which the CHECK refuses —
in effect no default). Comparison is `>=`. A session with level 0 is never created (`completeLogin`
refuses it), which is how "a touch-only passkey alone has no level" is enforced.

How each path computes it:

| Path | Level |
|---|---|
| password (no second factor held, or `Login` finishing directly) | 1 |
| password, then TOTP or recovery code at `/login/mfa` | 2 |
| password, then any passkey at `/login/mfa` (UV or touch) | 3 |
| passkey alone with UV, while `passkey_sign_in` is on | 3 |
| step-up | max(old level, 2 for TOTP/recovery, 3 for a passkey) |
| sign-up link completed | 1 |
| email verification step | the level sealed with the pending verification |

### 3. `amr` is description; one exception

No access judgement reads `amr`. The one place that does is **switching passkey sign-in off**, which
must find the sessions and grants "made without a password": level 3 alone cannot tell
password + passkey from passkey alone. `amr` always starts with `pwd` exactly when the password was
checked (methods are written in the order `pwd otp hwk mfa`), so the deletion is
`amr NOT LIKE 'pwd%'` — portable across the three dialects, no `CONCAT`. The same test decides whether
the caller's own session would be ended (Decision 5).

*Rejected:* a fourth level "passkey alone" — it would make the order of levels a lie (it is not
stronger than password + passkey) for the sake of one cleanup query. *Rejected:* a boolean column
`passwordless` — a column for one query, when `amr` already says it.

### 4. Where the level is judged

- `oidc.Authorize`: `need = bar`, raised to + Second factor when `acr_values` contains `mfa`. Below it:
  step-up when the user has a factor that would raise the session (a passkey for `passkey`; a TOTP
  secret or a passkey otherwise), else the "needs a second factor/passkey" page. The old branch "session
  without the password → /login" is gone: a session without the password is a passkey-alone session at
  level 3, which meets every need.
- `grantAlive` (code exchange, refresh, introspection, admin sign-in): `grant.level >= bar`. The grant
  does not remember `acr_values`; it was judged with it when the code was issued, and its level does
  not change afterwards, so only a raised bar can make it fall short.
- Admin API caller (both layouts) and the one-host admin gate: `level >= bar`.
- My profile: any session (every session has a level). Until C2 a session below the bar can still enrol
  there, which is how users reach the bar today.

### 5. `PATCH /api/policy` refuses what the caller's own sign-in would not meet

`UpdatePolicy` takes an `allow(after)` callback, called inside the write transaction with the setting
that would apply after the change (configured values laid over). web's callback refuses with 403
`{"error":"forbidden","message":"sign in at that level first","field":…}` when `after.Bar` exceeds the
caller's level (field `sign_in`), or when `after.PasskeySignIn` is off while the caller's sign-in has no
password (field `passkey_sign_in`). The caller's level is the idp session's (one host) or the admin
session grant's (admin host); `adm` now carries it.

Worked example: carol signed in with password + authenticator (level 2). She sets the bar to `passkey`
→ 403 on `sign_in`. She enrols a passkey in My profile, steps up (level 3), sets it again → 200.

Switching passkeys off ends sessions and grants made without a password **in the same transaction** as
the settings write (hooks `EndPasswordlessSessions`, set by auth, and `EndPasswordlessGrants`, set by
oidc, as `EndSessions`/`EndGrants` already are). A configured `IDP_SETTING_PASSKEY_SIGN_IN=false`
changes nothing in the database, so the binary runs the same deletion at every start while the effective
value is off (`EndPasswordlessIfOff`); cheap, and it also ends sessions made while configuration had it
on.

### 6. User verification is fixed per ceremony

| Ceremony | Request | Why |
|---|---|---|
| passkey sign-in without a password | `required` | it counts as both factors; a touch-only answer is refused anyway |
| second-factor step and step-up | `discouraged` | any passkey counts after the password; asking for a PIN only costs time |
| registration (My profile) | `preferred` | a key with a PIN can later sign in alone |

Every passkey of the user is offered at the second-factor step; the old "offered only if its use
reaches second factor" filter is gone, and with it the "no factor accepted" dead end.

### 7. Page texts

The passkey button's hint, shown also when the browser reports no answer or the answer is refused, is
now one text for every target: "A passkey signs in on its own only with its PIN or biometric. If your
security key has no PIN, set one in your browser's or system's security key settings, or sign in with
your password." The per-target texts ("This application requires two-step sign-in …") and the
"falls short" notice on `/login` are gone: a passkey-alone session is level 3 and never falls short.

### 8. Sign-up without a scope

Sign-up settings are read once, server-wide (`SignUpSettings`). The sign-up's `user.create` event loses
its `client_id`: it named the scope, which no longer exists. *Rejected:* recording the return target's
client anyway — it would need a lookup to avoid recording junk ids, for information nobody asked for.

### 9. No upgrade path

The migration deletes every session and grant before adding the NOT NULL `level` columns, so no row
ever has to be given a level by guesswork. Pending sign-ins and pending verifications sealed before the
upgrade carry no level and are refused (`errNoLevel` → "sign in again").

### 10. Ambiguities settled here

- A touch-only passkey answer on page 1: the proposal's §2 says it "continues to that user's password
  page". That belongs to the flow work of later changes; here it is simply refused like any failed
  passkey answer (no session, the same answer as an unknown passkey).
- The old editor asked for confirmation before a raised bar was saved ("applies to the administration
  at once"). That dialog is dropped: the self-check of Decision 5 already refuses the one save that
  could lock the caller out, and a bar the caller meets cannot sign them out of the admin app.
  *Rejected:* keeping the dialog, which would now guard against nothing the server does not refuse.
- The `directory` "Delete" requirement still said that deleting a client deletes its sign-in policy.
  Clients have none now, so this change carries a delta for it although the split does not name
  `directory`.
- `IDP_SETTING_*` for a removed field with a value refuses the start ("unknown setting"); a sign-in or
  sign-up key under `clients.<id>` in the settings file is refused with "server-wide: set it under
  default".

## Risks / Trade-offs

- An application that relies on the idp to enforce `acr_values=mfa` without checking `acr` can be
  bypassed by editing the URL. Documented for relying parties; the idp cannot fix it.
- Switching the checkbox off signs out every passkey-only user; their next sign-in needs a password
  (B2 brings "Check your email" for accounts without one).
