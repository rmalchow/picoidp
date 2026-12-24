## Why

On a user's page, the credentials section shows what the user has only as counts and dates of last use, and offers one
action that removes everything at once. An administrator who wants to help someone with a lost phone cannot see which
authenticator app or which passkey is registered, nor remove just that one. Two words need explaining first:

- A **passkey** is a sign-in key stored on a device or security key; the user names it when registering it. Today the
  admin API reports only how many a user has.
- **TOTP** (time-based one-time password) is the six-digit code an authenticator app shows. The server keeps one secret
  per user; "enrolled" means the user scanned it, and the server keeps the day that happened.

Worked case: Tess, an administrator, opens user Alice. Alice lost her phone. Today Tess sees "Second factor: yes, 2
passkeys" and can only remove both passkeys and her authenticator app in one go. With this change she sees:

| Row | Shown to Tess | Action |
|---|---|---|
| Password | set | Disable password |
| Authenticator app | enrolled 3 Mar 2026 | Remove |
| Passkey "YubiKey 5" | enrolled 11 Jun 2026 | Remove |
| Passkey "Laptop" | enrolled 2 Nov 2026 | Remove |

Tess removes only the lost phone's passkey, and Alice is mailed that her sign-in settings changed.

## What Changes

- The admin API returns the names and enrolment dates of a user's passkeys and the enrolment date of the TOTP secret, to
  callers who hold `credentials` on that user. Everyone else still sees counts and last-use dates only. Secrets, public
  keys and credential identifiers are never returned.
- New routes remove one factor: `DELETE /api/users/{id}/totp` removes the TOTP secret, and
  `DELETE /api/users/{id}/passkeys/{passkey}` removes one passkey. Both need `credentials` on the user, end the user's
  sessions the same way the existing removal does, record the same audit events, and mail the user.
- The admin app's credentials section shows one row per credential: the password (set, or "unset" in italics), the
  authenticator app (enrolled with its date, or "not set up" in italics), and one row per passkey with its name and date,
  or "no passkeys" in italics when there are none. Each present credential has its action, confirmed inline.
- **BREAKING for the admin app only**: the combined "Remove second factors" action is replaced by the per-credential
  rows. The `DELETE /api/users/{id}/mfa` route stays in the API unchanged.
- The password action is renamed "Disable password" in the app. It calls the existing `DELETE /api/users/{id}/password`,
  which already mails the user that the sign-in settings changed; nothing new is needed for the notice.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: the browsing of a user returns passkey names and enrolment dates to callers holding `credentials`, and
  the credential routes gain the two single-factor removals.
- `admin-ui`: the permission-driven actions of a user's credentials, and the rows that show them.

## Impact

- `backend/internal/auth/admin.go` and `passkeys.go`: two administrator removals and a detail read of the factors.
- `backend/internal/web/admin.go` and `admin_creds.go`: the detail fields for callers with `credentials`, and the two routes
  in `admin.go`'s route table.
- `frontend/projects/admin/src/app/objects/object-lifecycle.ts` and `admin-api.ts`: the rows, the two calls, and the new
  fields. New translation keys in all seven languages.
- No database migration: the TOTP secret's creation time and each passkey's name and creation time are already stored.
- Tests: the factor-shape test in `admin_test.go` changes, because a reader without `credentials` still gets the same shape
  and a holder of `credentials` gets the details.
