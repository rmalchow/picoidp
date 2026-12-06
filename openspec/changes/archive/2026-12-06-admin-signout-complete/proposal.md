## Why

The owner signed out of the admin app, opened My profile (still signed in), chose "Enter the administration again" and was asked to sign in again. That was by design: the admin sign-out ended only the admin session and cleared the idp session's proof, so re-entry asked "Confirm it's you" (which, until the `enrol-in-sign-in-only` change, also looked like a fresh sign-in). The owner: "a sign out should be a sign out", a complete one, My profile included.

## What Changes

- `POST /admin/logout` ends the admin session **and the idp session it was made from**. My profile and every other admin session made from that session end with it. On one host both cookies are cleared; on a separate admin host the base host's cookie stays in the browser but names a deleted session.
- The page after it says "You are signed out." and offers "Sign in again" (was "You have left the administration. You are still signed in to your account." / "Enter the administration again").
- `auth.ClearProof` loses its only caller and goes.
- Unchanged: the built-in admin client still needs a factor proved in the last 5 minutes (oidc "Built-in admin client needs a recent proof").

Rejected: dropping the recent-proof rule so re-entry is silent (the owner chose a real sign-out instead); keeping the proof on leave (re-entry would still ask after 5 minutes).

## Capabilities

### Modified Capabilities

- `admin-api`: Admin sign-out.

## Impact

`backend/internal/oidc/admin.go`, `backend/internal/web/adminhost.go`, `backend/internal/auth/recovery.go`, their tests, `docs/admin/security.md`.
