## Why

An empty code field showed only a caret, so nothing said what goes in it (finding on auth.acmealias.com). With two
code formats since v0.5.1, six digits from an authenticator app and `xxxx-xxxx` from the mail, a hint in the field
itself also tells the user which of the two the page wants.

## What Changes

- Every code field shows a faint example of its format as placeholder: `123456` for an authenticator code
  (`/login/mfa`, `/login/enrol/totp`, My profile), `ab2c` and `d3ef` for the mail code's two boxes (`/login/code`,
  My profile's mailed proof). The examples show the mail code's shape: a letter first, digits allowed after it.
- The placeholder is the muted text colour at 45% opacity, so it cannot be mistaken for a typed value.

Rejected: dots or underscores (`••••••`, `____`). They show the length but not that one code is digits only and the
other starts with a letter, which is the point after v0.5.1.

## Impact

`backend/internal/web/templates/{code,mfa,enrol-totp}.html`, `static/idp.css`, `frontend/projects/profile/src/app/mfa.ts`;
specs `authentication` (Sign-in page wording), `profile` (Proof in My profile).
