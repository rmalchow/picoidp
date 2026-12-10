## Why

Until now My profile could only *remove* a second factor. Adding one meant following an enrolment
link into the sign-in flow (`/login?enrol=totp`), and so did "Confirm it's you" before a removal
(`/login?enrol=proof`): the browser left the app, went through the sign-in pages and came back. For
someone who just wants to add a passkey from their profile page that is a detour through pages built
for something else, and it loses their place.

The owner decided (2026-12-10) that My profile adds and removes second factors itself, with the proof
asked **in place**:

- removing or adding a factor, or issuing new recovery codes, needs a recent proof, as before;
- the proof is asked in a small form under the row it concerns, not on a sign-in page;
- someone holding two kinds (an authenticator app and a passkey) is asked first for the one the
  action is *not* about: removing the authenticator app is confirmed with the passkey;
- someone holding no second factor proves a code mailed to them;
- a sign-in within the last 5 minutes still counts as the proof (the owner wants that: "this removes a
  lot of hurdles").

Alongside, the owner found the hand-over to the browser's passkey prompt jarring: pressing "Sign in
with a passkey" seemed to do nothing while a browser dialog appeared somewhere else. Every page that
asks the browser for a passkey now shows a panel over the page until the browser answers.

## What Changes

- **New self-service endpoints**:
  - `POST /api/me/proof` (a TOTP code, a passkey answer, or a mailed code) with
    `POST /api/me/proof/passkey` (request options) and `POST /api/me/proof/mail` (send the code);
  - `POST /api/me/mfa/totp/setup` + `POST /api/me/mfa/totp`;
  - `POST /api/me/mfa/passkeys/setup` + `POST /api/me/mfa/passkeys`.
- **My profile's "How you sign in"** becomes fixed bands (Password, Authenticator app, Passkeys,
  Recovery codes) with icon actions (`+`, trash can, recycle); each action opens a form under its
  band or item: "Confirm it's you" when needed, then the action. Renaming passkeys is gone from the
  app (the name is given when the passkey is added; the API keeps `PATCH`).
- **Passkey hand-over panel** on the sign-in pages (`passkey.js`) and in My profile.
- Code fields (sign-in pages and My profile) are only as wide as six digits.
- The "Confirm it's you" link into the sign-in flow is no longer used by My profile; the enrolment link
  `proof` itself stays for other callers.

## Impact

- `backend/internal/auth/profile_factors.go` (new), small changes in `passkeys.go`, `totp.go`,
  `model.go`; `backend/internal/web/me.go`, `me_mfa.go`; `static/passkey.js`, `static/idp.css`.
- `frontend/projects/profile`: `mfa.ts` rewritten, `me-api.ts`, new `webauthn.ts`; the kit gains the
  `recycle` icon.
- Specs: `profile` (Self-service API, Second factors overview, Removal after a recent proof, two new
  requirements), `authentication` (Passkey hand-over).
- No migration, no new setting.
