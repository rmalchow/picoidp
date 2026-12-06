## Why

The user-testing reports of 2026-12-06 (`findings/persona-regular-person.html`, `persona-designer.html`, `persona-security.html`) listed many small problems. The owner asked for the easy ones to be fixed straight away; this change carries those outside the other open changes.

## What Changes

- **Second-factor page (D-26):** "Use a recovery code" no longer opens a second form with a second full-width Verify under the authenticator's; the recovery-code form replaces the others (`/login/mfa?use=recovery`, a link back), and is shown alone after a wrong recovery code or when it is the only factor. No JavaScript: a link, not a disclosure. The TOTP field gets the "6 digits" placeholder the mailed-code field has.
- **Authorization request (security I4):** a parameter given more than once is refused (RFC 6749 §3.1: an error page for `client_id`/`redirect_uri`, `invalid_request` on the redirect otherwise), and a `response_mode` other than `query` (the only one discovery lists) is refused instead of ignored.
- **Wording:** "Try again in 1 second" (not "1 seconds"); "The passwords don't match." (was "The two new passwords differ."); the code mail says "you (or someone else) asked to sign in to your account" (was "someone asked to sign in as you").
- **My profile:** the "Verified" chip no longer breaks mid-word, and the email takes the whole row and never wraps (D-08: "let the email run wide"); a field left empty says "Enter a display name." instead of the API's code "required" (D-22).
- **Attributions on a phone:** names break between words only (D-30).

Not here: HSTS and `form-action` stay with the reverse proxy, as `docs/admin/security.md` records (`form-action 'self'` would also block, in Chrome, the redirect to the application after the sign-in form is posted).

## Capabilities

### Modified Capabilities

- `authentication`: Second-factor step (the recovery-code form replaces the others).
- `oidc`: Authorization request (repeated parameters, `response_mode`).

## Impact

`backend/internal/web/{mfa.go,web.go,pages.go,templates/mfa.html,static/idp.css}`, `backend/internal/oidc/authorize.go`, `backend/internal/mail/templates/code.txt`, `frontend/projects/profile/src/app/profile.ts`; golden pages and tests.
