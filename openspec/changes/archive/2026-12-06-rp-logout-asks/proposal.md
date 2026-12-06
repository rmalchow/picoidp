## Why

Signing out of an application that uses RP-initiated logout (the demo RP, the wiki) also ended the idp session at once, because the request carried an ID token of the current session. The owner: "let the provider ask — a standard case is 'I am done in the wiki, now I want to continue in the CRM app'".

## What Changes

- `/oauth2/logout` always asks a signed-in user, hint or no hint. With a named client (verified by the hint, or `client_id`) the page reads "Also sign out of ACME?" with "Sign out" and "Stay signed in"; without one it is the plain "Sign out?" page as before.
- **Stay signed in** revokes only that client's sign-ins made in the session (its refresh token stops working: the application asked to be signed out), keeps the idp session, and redirects to My profile (`/profile/`), where My apps continues to the next application (the owner's choice: the application has signed the user out already, so going back to it shows only its signed-out page).
- `oidc.LogoutHint` returns the audience only; the session id it returned decided "end without asking", which is gone.

OpenID Connect RP-Initiated Logout 1.0 leaves it to the provider whether to ask the user (§2, "the OP SHOULD ask the End-User whether to log out of the OP as well"), so this stays within the standard.

Rejected: changing only the demo applications to sign out locally (every real application that uses the endpoint would still end the idp session); asking only without a hint (the old behaviour, which the owner found surprising).

## Capabilities

### Modified Capabilities

- `oidc`: RP-initiated logout.

## Impact

`backend/internal/web/oidc.go`, `backend/internal/web/templates/logout.html`, `backend/internal/oidc/{grants.go,token.go}`, `web/oidc_test.go`, the `logout` golden page if any, `docs/users/applications.md`.
