## Why

The first production deployment outside rand0m.me (auth.acmealias.com, v0.5.0) put the "Check your email"
page in front of every migrated customer: none of them has a password, so their next sign-in starts with a
mailed code. The owner looked at it and said it looks unfinished (`findings/acmealias-signin-code-page.md`).
Two things stood out:

- **Alignment.** The code field was deliberately narrow (`input.code { max-width: 12rem }`, six digits wide)
  and left-aligned, with the full-width Continue button right under it. It reads as a layout bug, not as a
  compact field.
- **The envelope disc stacked above the heading.** Chip, disc, heading and field were four separate rows
  above one input.

A third issue sits underneath: a mail code and an authenticator (TOTP) code looked the same, both six digits.
A user who has both on their phone can type the wrong one, and nothing on the page tells them so. The owner
decided on a distinct format for mail codes (2026-12-11):

- **TOTP** stays six digits. TOTP is the RFC 6238 standard that authenticator apps implement, so its format
  is not ours to change.
- **Mail codes** become `xxxx-xxxx`: eight lower-case letters and digits, without the characters people read
  as each other (`0`/`o`, `1`/`i`/`l`). The first character is **always a letter**, so an entry starting with
  a digit is known to be a TOTP code typed by mistake. The page drops it as it is typed; the server answers
  it with a pointed hint and does not count it as a wrong attempt.
- The field is **two boxes of four with a dash between them**, and it must still accept a pasted code.

## What Changes

- Mail code format: from six random digits to `kp7m-x2ae` style codes, compared without case, spaces or
  dashes (`KP7M X2AE`, `kp7mx2ae` and `kp7m-x2ae` are the same code).
- An entry starting with a digit is refused before the throttle, never counted or compared, with the error
  "That looks like a code from an authenticator app. The code from the mail starts with a letter."
- `/login/code` shows two fields of four joined by a dash. Both are posted as `code` and the server joins
  them, so the page still works without scripts: typing or pasting the whole code into the first field
  works too. A new small script, `static/code.js`, moves on to the second box after four characters,
  spreads a pasted or autofilled code over both boxes, drops a digit typed first, and makes Backspace in an
  empty second box go back to the first. Because of that script the code page now gets the policy that
  allows the idp's own scripts (`script-src 'self'`, still no inline script).
- Code fields fill the card's width, like the button under them. This also applies to the
  authenticator-code fields on `/login/mfa` and `/login/enrol/totp`: still one field of six spaced digits,
  but no longer half-width.
- The page's mark (the tinted disc with the envelope, or the shield on the enrolment choice) now leads
  the heading's line instead of standing above it. The centred refusal pages (`notice`, `unavailable`) keep
  the mark above the text.
- My profile's "Confirm it's you" with a mailed code uses the same two boxes and the same behaviour.

## Impact

- `backend/internal/auth/codes.go` (`newMailCode`, `normMailCode`, `mailCodeHash`, `checkCode`),
  `backend/internal/auth/pending.go` (comment on input maxima).
- `backend/internal/web/code.go` (joins the two fields, new message), `web.go` (`code.js` route, code page in
  `scripted`), `templates/code.html`, `templates/enrol.html`, `static/idp.css`, new `static/code.js`.
- `frontend/projects/profile/src/app/mfa.ts` and its spec.
- Docs: `docs/admin/configuration.md` names the code format.
- Specs: `authentication` (Page responses, Mail code, Code step, Sign-in page wording), `profile` (Proof in
  My profile).
- No migration. The stored hash is over the normalised code. A six-digit code mailed by the previous version
  in the ten minutes before an upgrade starts with a digit, so it is now refused before comparison; that user
  asks for a new code on the same page. This edge is accepted.

Not part of this change, though the same finding raised them:

- Showing the (masked) address on the page. This was rejected on 2026-12-06: the code pages never name the
  address, because naming it would tell a stranger which accounts exist.
- The plug icon in the card's header band. That band shows the OIDC client's logo, and the AcmeAlias client
  has none configured. This is configuration (set a logo on the client in the admin app), not code.
- A placeholder in the empty field. The existing tests deliberately assert that there is none.
