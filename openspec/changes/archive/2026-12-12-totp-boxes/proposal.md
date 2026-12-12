## Why

Since v0.5.1 the two codes look different: an authenticator app's six digits, and the mail's `xxxx-xxxx`, a letter
first. The mail code is typed into two boxes of four with a dash between them; the authenticator code was one wide
field of spaced digits, which reads as "a field", not as "six digits", until something is typed or its faint
`123456` placeholder is noticed. Six boxes of one digit make the authenticator code's shape visible at a glance,
the counterpart of the mail code's two boxes, and match the owner's other sign-in pages, which take a TOTP code the
same way.

## What Changes

- `/login/mfa` and `/login/enrol/totp`: the authenticator code is taken in six boxes of one digit, each showing its
  faint placeholder digit (`1` … `6`). The new `static/digits.js` turns the existing field (`data-digits`) into a
  hidden field that keeps its name `code`, preceded by the boxes, so the posted form and the server do not change.
  Without script the one field stays.
- The authenticator page's policy (`cspQR`) also allows the idp's own scripts (`script-src 'self'`), as the other
  scripted pages' `cspScripts` does; `mfa` already had it.
- My profile: the new kit control `idp-digits` takes the code the same way in "Confirm it's you" and when adding an
  authenticator app.

## Impact

`backend/internal/web/{web.go,enrol.go,static/digits.js,static/idp.css,templates/{mfa,enrol-totp}.html}`, golden pages,
`frontend/projects/kit/src/digits.ts`, `frontend/projects/profile/src/app/mfa.ts`; specs `authentication` (Sign-in
page wording), `profile` (Proof in My profile).
