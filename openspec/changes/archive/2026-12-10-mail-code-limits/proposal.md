## Why

The `confirm` and `second-factor` mail codes were capped at one a minute and ten a day per user. Since
My profile mails a `confirm` code as the proof for a user holding no second factor (profile-factors),
that budget is shared with the sign-in's confirm codes: opening and cancelling "Add an authenticator
app" ten times in a day left the user without sign-in confirm codes until the window ended, and a
minute is long to wait for "Send a new code". The owner chose (2026-12-10) one per 30 seconds and
thirty a day.

## What Changes

- `confirm` and `second-factor` codes: one per 30 seconds and thirty a day per user (was one a minute,
  ten a day). `sign-in` codes keep their caps.

Rejected: a separate send budget for the profile proof (a `send:proof:` key). It would keep the two
uses apart but adds a key and a rule to explain; raising the shared cap removes the practical problem.

## Impact

- `backend/internal/auth/codes.go` (`sendCaps`), the admin and user docs that name the caps.
- Spec: `authentication` (Mail code).
