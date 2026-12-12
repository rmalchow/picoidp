## Context

Three timestamps are asked for: a user's last activity, a passkey's last use, a TOTP's last use. What exists:

| What | Stored today | Shown today |
|------|--------------|-------------|
| Session activity | `sessions.last_seen_at`, touched at most once a minute | My profile, per session; gone once the session ends (8 h idle by default) |
| Passkey use | `passkeys.last_used_at`, written by every accepted passkey answer (`auth/passkeys.go`, `used`) | My profile: "used 2026-12-10" or "added …" |
| TOTP use | `totp_secrets.last_step`: the last accepted 30-second step, the replay guard | nowhere |
| User sign-in | nothing outside the audit log (`signin.success`, `remember.resume`) | nowhere |

## Goals / Non-Goals

**Goals:** an administrator sees, for each user, when it last signed in and when its second factors were last
used, both in the list and on the user. The user sees the same for the authenticator app in My profile.

**Non-Goals:** "last activity" in the wider sense (any request on a session, any refresh-token use). The
owner chose last sign-in only. No per-passkey list in the admin app (Decision 3). No sorting or filtering by
these dates.

## Decisions

### 1. "Last activity" is the last completed sign-in, stored on `users`

The owner chose *last sign-in* from three options:

- **Any use** (sign-in, every request on a session, every refresh by an application). Rejected: it means a
  write on hot paths. Sessions already throttle `last_seen_at` to once a minute, but the token endpoint and
  resource-side activity would each need the same treatment, and the result means "something touched this
  account". That is harder to reason about than "this person signed in".
- **Both, separately.** Rejected as two numbers where one answers the question.
- **Last sign-in.** Chosen. One write per sign-in, which is already a transaction.

It cannot be derived from `sessions`, because sessions are deleted when they end. It cannot be derived from
the audit log either: reading it per listed user is a scan, and audit events are pruned. So it gets a
column: `users.last_sign_in_at`, nullable, NULL meaning "never since the column exists".

**What writes it:** `completeLogin` in `auth/service.go`, in its transaction, when `!m.StepUp`. Every
completed sign-in goes through it: password (+ second factor), mail code, passkey sign-in, enrolment that
ends a sign-in, and the resume of a remembered sign-in. A resume counts because, for the person, it is
signing in: they opened an application and came in. A step-up does not count, because the session already
had a sign-in; it only proves more. Worked example: alice signs in to `wiki` at 09:00 (written: 09:00), at
11:00 GitLab asks her for her passkey on top (step-up: unchanged, 09:00). Tomorrow her remembered laptop
resumes at 08:30 (written: 08:30).

The column lives in the `users` row, which the auth package already reads and writes through its
`credential` model (`password_hash`). Like a password change it leaves `updated_at` alone, so a sign-in does
not show up as "the user was changed".

### 2. TOTP's last use is derived from `last_step`, not stored

The owner chose derivation over a new column. `last_step` is the step number `unix_time / 30` of the last
code accepted. Its start, `last_step × 30 s`, is when the code was used, to within the ±1 step the code
check allows.

The catch: confirming the app at enrolment also writes `last_step`, so a fresh secret would read as
"used just now". The rule: **the secret counts as used once `last_step > step(created_at) + 1`**. Enrolment
accepts a code of the step before, the current one or the one after (`matchStep`), so its step is at most
`step(created_at) + 1`. Any later accepted code must be later still, because codes are accepted only for
steps after the stored one. Worked example: bob adds his app at 10:00:05, in step S (10:00:00–10:00:29),
with the code his app shows, the one for S. At 10:01:10 he signs in with the code for S+2: `last_step` becomes S+2,
which is more than S+1, so it reads "used 10:01:00".

What is lost: a use in the first minute after enrolment (say bob signs in at 10:00:40 with the code for S+1)
reads as "not used yet" until the next use. Nobody needs that minute. Rejected: a `last_used_at` column on
`totp_secrets` (exact, but a migration and a second write for something the existing column already
tells).

### 3. The admin app sees the passkeys' latest use, not one line per passkey

Admin-api Browsing promises that a user is returned "never [with] a factor's secret, identifier, name or
key". A per-passkey list of dates would be meaningless without names. So the admin API's `factors` object
gains two times: `totp_used_at` (Decision 2; null while unused) and `passkeys_used_at` (`MAX(last_used_at)`
over the user's passkeys, null while none was used). Example for walter:

```json
"factors": {"totp": true, "passkeys": 2, "totp_used_at": "2026-12-10T08:14:30Z", "passkeys_used_at": "2026-12-11T17:02:11Z"}
```

The user sees per-passkey dates in My profile, as today. Rejected: lifting the "no name" rule for the admin
app (it exists so that an administrator learns no more than needed about a user's devices).

### 4. Read per page, beside the second factors

The admin list reads `directory_objects` alone (search Decision 9: one statement, no join). Like the avatar
digests and second factors, the new values are fetched per page in `rowsOf` (`admin.go`): `SecondFactors`
grows two aggregates in its two existing queries, and one new query `LastSignIns(ids)` reads
`id, last_sign_in_at FROM users WHERE id IN …`. That is one query more per page of at most 200 users.

### 5. Display

- Users list: a fourth column, "Last sign-in", for users only, the day (`2026-12-10`, browser time zone, as
  every date in the app), or a faint "never".
- User page, Sign-in section: a row "Last sign-in" with date and time, or "never". It comes first, because
  it describes the whole account. The Second factors row's words gain uses: "Authenticator app (TOTP), used
  2026-12-10, and 2 passkeys, last used 2026-12-11." An unused factor says nothing about use.
- My profile, Security: the authenticator line reads "used <date>" once used, else "added <date>", as the
  passkey lines do. `GET /api/me/mfa`'s `totp` object gains `last_used_at`, named as
  on its passkeys.

## Risks / Trade-offs

- [The date reads "never" for everyone right after the upgrade] → Inherent: the column starts NULL. The
  audit log has the history for whoever needs it; backfilling from it is rejected (pruned, and a
  one-off read of an unbounded table in a migration).
- [The TOTP time can be up to 30 s off] → Shown as a day in the list and in words on the user; harmless.
