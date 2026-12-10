## 1. Backend

- [x] 1.1 `auth`: `Prove`, `ProofPasskeyOptions`, `SendProofCode`; set-up and add for TOTP and passkeys bound to the session
- [x] 1.2 `web`: `/api/me/proof`, `/api/me/proof/passkey`, `/api/me/proof/mail`, `/api/me/mfa/totp/setup`, `/api/me/mfa/totp`, `/api/me/mfa/passkeys/setup`, `/api/me/mfa/passkeys`; error codes
- [x] 1.3 Tests: `TestMeProveAndAdd`

## 2. My profile

- [x] 2.1 Bands with icon actions, inline forms, the factor not concerned first, codes in their band, brief success line
- [x] 2.2 Passkey hand-over panel; WebAuthn JSON helpers
- [x] 2.3 Specs updated

## 3. Sign-in pages

- [x] 3.1 Passkey hand-over panel in `passkey.js`, its CSS; code fields six digits wide
- [x] 3.2 `remember.test.mjs` fakes the dialog

## 4. Docs

- [x] 4.1 `docs/users`, changelog
