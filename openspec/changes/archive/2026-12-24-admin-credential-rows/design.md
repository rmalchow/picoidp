## Context

The admin API builds each user's `factors` in `backend/internal/web/admin.go`: the auth service's `SecondFactors`
returns, per user, a `Factors` value (`backend/internal/auth/passkeys.go`) with the TOTP flag, the passkey count and the
two last-use times. Its comment says it carries never a secret, id or name, and the admin spec repeats that for every
user. That rule now changes for one audience, so the decisions below are about who gets what.

## Goals / Non-Goals

- Goal: an administrator with `credentials` on a user can see and remove each factor on its own.
- Goal: the password is disabled with the existing route, and the user is told by mail.
- Non-goal: showing any secret, public key, credential identifier, transport or sign counter. An administrator needs a
  name and a date to recognise a factor, not its key material.
- Non-goal: a password reset that mails a link. Disabling the password is what the owner asked for.

## Decisions

### 1. Who sees the details: holders of `credentials` on the user

The detail fields appear only when the caller holds `credentials` on the user. Shown in the example from the proposal:
Tess holds `credentials` on Alice, so she gets `passkey_list` with the names; Carol, who holds only `read` on Alice, gets
the counts as before.

Rejected: a new "admin" role on the server. The API already decides every credential action by `credentials` on the
user, and a second rule would need its own configuration and its own test matrix. "Prefer simple over configurable" in
the project's memory applies.

### 2. What the detail carries

```
"factors": {
  "totp": true, "passkeys": 2, "totp_used_at": "...", "passkeys_used_at": "...",
  "totp_enrolled_at": "2026-03-03T09:12:00Z",
  "passkey_list": [
    {"id": "…", "name": "YubiKey 5", "created_at": "2026-06-11T14:02:00Z"},
    {"id": "…", "name": "Laptop", "created_at": "2026-11-02T08:40:00Z"}
  ]
}
```

- `totp_enrolled_at` is the TOTP secret row's `created_at`. The secret itself is never selected.
- `id` is the passkey's own identifier (a UUID the server made), needed to remove it. It is not the WebAuthn credential
  identifier, which the server keeps to itself.
- Both keys are omitted for a reader without `credentials`, so their shape is unchanged.

Rejected: returning `last_used_at` per passkey. It is useful, but the owner asked for names and enrolment dates only,
and "when was it last used" is a second question the rows do not need answered.

### 3. Single-factor removal routes

- `DELETE /api/users/{id}/totp`: 204 on removal; 404 `not_found` when the user has no TOTP secret.
- `DELETE /api/users/{id}/passkeys/{passkey}`: 204 on removal; 404 `not_found` when no passkey of that user has that id.

Both need `credentials` on the user, like `/password` and `/mfa`. Both run in one transaction under the user's row lock,
as `RemoveSecondFactors` does, record the audit event the existing removal records (`user.mfa.totp.remove`,
`user.mfa.passkey.remove` with the passkey's id and name), end the user's sessions and the other sign-ins listed in the
spec, and mail the user through `SettingsChanged`.

Rejected: a single route taking a list of passkey ids. The app removes one row at a time, and one route per factor keeps
each confirmation's effect obvious in the audit log.

Rejected: 409 for "no TOTP secret". A row without a secret is not shown with a Remove action, so a request for it can
only come from a stale page, and "not found" says what happened.

### 4. Password

The row's action calls `DELETE /api/users/{id}/password`, unchanged. It already calls `SettingsChanged` after the
transaction (`backend/internal/auth/admin.go`), so the user is mailed. The only change is the label, "Disable password".

Rejected: a password reset link. That is a new mail, a new token and a new page on the sign-in flow, for an action the
owner did not ask for.

### 5. The app

The credentials section renders one row per credential, using the kit's form layout: label and explanation at the left,
the state or the details at the right, the action at the far right. "Unset" states are in the kit's italic note style.
The combined "Remove second factors" row is removed from the app; its route stays.

## Risks / Trade-offs

- A passkey's name is user-chosen text. It is shown as text, never as HTML.
- Removing a passkey shifts the passkey count. The app refreshes the object after each removal, as the existing actions do.
- A holder of `credentials` who is also the target user cannot remove their own password (the existing rule), but may
  remove their own TOTP or passkeys. That matches the existing `/mfa` route, which has no self check.

## Migration Plan

None. No schema change; the server and the app change together in one release.
