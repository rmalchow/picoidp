## 1. Key encryption key

- [x] 1.1 `internal/config`: required `IDP_KEY_ENCRYPTION_KEY` (base64, standard or URL alphabet, padded or not, exactly 32 bytes; message names the variable, never the value); `Config.KeyEncryptionKey`; config tests for missing and 16-byte keys
- [x] 1.2 `internal/kek`: `New(key)`, HKDF-SHA256 subkeys by purpose (`crypto/hkdf`), `Encrypt(purpose, plaintext, aad)` / `Decrypt` in the `<kid>.<base64url(nonce‖ciphertext)>` format with the kid error of design.md Decision 2, `Seal(purpose, v, ttl)` / `Open(purpose, token, &v)` (JSON plus expiry, purpose as AAD), `HMAC(purpose, data)`
- [x] 1.3 Unit tests: round trip; another AAD, another purpose, an altered token and an expired token fail; a value from another key fails naming its kid
- [x] 1.4 `cmd/idp/main.go` builds the keyring and passes it to `auth.New`; `development/.env.example` gains an empty `IDP_KEY_ENCRYPTION_KEY=`, `development/dev` generates it once like the pepper, `development/docker-compose.yml` passes it; `deployment/docker-compose.example.yml` and `deployment/README.md` (required, back it up with the database, what is lost without it)

## 2. Storage

- [x] 2.1 `backend/migrations/{sqlite,postgres,mysql}/00006_mfa.sql`: `totp_secrets`, `recovery_codes`, `passkeys` as in design.md Decision 14, types per `backend/migrations/README.md`, foreign keys `ON DELETE CASCADE`
- [x] 2.2 `internal/auth/model.go`: GORM models `totpSecret`, `recoveryCode`, `Passkey`; `Session.ACR()`; `HasSecondFactor(tx, userID)`

## 3. Factors in `auth`

- [x] 3.1 `totp.go`: seed generation, HOTP/TOTP code (SHA-1, 6 digits, 30 s), `BeginTOTP` (seed, base32 secret, `otpauth://` URI from the `IDP_PUBLIC_URL` host name without port (`Hostname()`), QR PNG data URL through `rsc.io/qr`, sealed `totp-enrol` state bound to the session id), `ConfirmTOTP` (code against the sealed seed, encrypt with AAD `totp:<user-id>`, `last_step`, recovery codes when first factor, audit; a primary-key violation → `totp_exists`), `RemoveTOTP`, `checkTOTP` (steps T-1..T+1 above `last_step`, conditional `UPDATE`)
- [x] 3.2 `recovery.go`: `issueRecoveryCodes(tx, user)` (ten base32 codes, HMAC under `idp/recovery-code`, replaces the set, `user.mfa.recovery.issue`), `IssueRecoveryCodes` (409 without a factor), `useRecoveryCode` (normalise, conditional `DELETE`), `RecoveryCodesLeft`; removing the last factor deletes the codes (shared helper used by TOTP and passkey removal); every factor-changing transaction locks the user's row first (`clause.Locking`, design.md Decision 14); adding a first factor deletes the user's other sessions (Decision 11)
- [x] 3.3 Add `github.com/go-webauthn/webauthn` and `rsc.io/qr` to `backend/go.mod`
- [x] 3.4 `passkeys.go`: the `webauthn.WebAuthn` instance from `IDP_PUBLIC_URL` (design.md Decision 8 table: RP ID `Hostname()`, origin the URL as is), a `webauthn.User` over a directory user and their passkeys, `BeginPasskeyRegistration` (limit 20, exclude existing, sealed `passkey-register` state bound to the session id), `FinishPasskeyRegistration` (user row locked, limit re-checked, name 1–64, store columns, recovery codes when first factor, audit; a `credential_key` violation → `passkey_failed`), `RenamePasskey`, `RemovePasskey` (caller's only), `Passkeys`, assertion check shared by sign-in and second factor (refuse `CloneWarning`, update counter, `backup_state`, `last_used_at`)
- [x] 3.5 Store tests through `dbtest.Each`: RFC 6238 SHA-1 vector (seed `12345678901234567890`, T=59 → `287082`); a confirmed TOTP code is refused a second time; the stored secret is not the seed and fails to decrypt for another user id; recovery code works once and the count drops; issuing a new set voids the old codes; removing the last factor deletes the codes; deleting the user deletes all three; audit events carry no secret; a 21st passkey registration is refused; rename and remove leave another user's passkey alone (rows inserted directly)

## 4. Sign-in flow

- [x] 4.1 `throttle.go`: `limitsFor(key)` used by `Attempt` and `sweep`: `mfa:` keys capped at 15 minutes and forgotten only on success or 24 h after the last attempt, other keys as before; tests: the 15-minute cap, an `mfa:` count still there after cap + 16 minutes, gone after 24 h
- [x] 4.2 `pending.go` and `service.go`: `Login` returns `Outcome{Cookie, Pending}`; pending token (`mfa-pending`, 5 min: user, SHA-256 of the verified hash, return); `completeLogin` takes an optional fingerprint (nil = no check, passkey alone only; design.md Decision 3) and the amr; the pending token's return re-checked through `safeReturn`, which gains the 2048-byte bound; `SecondFactor(ctx, pending, method, input, client, prevCookie)` for `totp`, `recovery`, `passkey` (throttle `mfa:<user-id>` for codes, address for passkeys; active user; amr per design.md Decision 5); `PasskeyLogin(ctx, state, credential, client, prevCookie)` (discoverable, address throttle, amr `hwk mfa`); options for `/login` and `/login/mfa` with their sealed states
- [x] 4.3 `internal/web/web.go`: CSP chosen by template (`script-src 'self'` for `login.html` and `mfa.html` only, whichever route and method renders them); embedded `static/passkey.js` served as `text/javascript`, `no-cache`, `nosniff`; pending cookie helpers (`__Host-idp_mfa`, `Max-Age=300`)
- [x] 4.4 `internal/web/mfa.go`, `pages.go`, templates: `POST /login` redirects to `/login/mfa` with the pending cookie when needed; every render of `login.html` and `mfa.html` (GET and the 401/429 answers) builds fresh passkey options and state; `/login`'s passkey form carries a hidden `return`; `GET|POST /login/mfa` (only the user's factors, recovery code behind `<details>`, 401 on a wrong factor, redirect to `/login` without valid pending); `POST /login/passkey` (redirect to `safeReturn(return)`); `templates/mfa.html`, `login.html` changes, styles in `idp.css`
- [x] 4.5 `static/passkey.js`: feature check on `PublicKeyCredential.parseRequestOptionsFromJSON`, unhide, `navigator.credentials.get`, `toJSON` into the hidden field, submit; message on cancel
- [x] 4.6 Handler tests through `dbtest.Each`: user without factor signs in as before (amr `pwd`); user with TOTP gets the pending cookie and `/login/mfa`, correct code → session with amr `pwd otp mfa` and the cookie cleared, wrong code → 401 and no session; recovery code → `pwd otp mfa`; `GET /login/mfa` without pending → `/login`; an expired or altered pending cookie creates no session; cross-site `POST /login/mfa` → 403; `/login` CSP contains `script-src 'self'`, also on a 401 answer to `POST /login`, `/password/forgot`'s does not; the passkey form on `/login?return=/profile/security` carries that return; `POST /login/passkey` with garbage → 401 and no session

## 5. Self-service API

- [x] 5.1 `internal/web/me_mfa.go`: the endpoints of design.md Decision 11 in `mountAPI`, a recent-authentication guard (session `auth_time` within 15 minutes, else 403 `reauth_required`), the new error codes in `apiFail`
- [x] 5.2 Handler tests through `dbtest.Each`: `GET /api/me/mfa` for a user without factors; TOTP begin → confirm with a code computed from the returned secret stores it and returns ten codes; confirm with a wrong code → 400 `wrong_code`; a state from another session refused; confirming a first factor deletes the caller's other session and keeps the current one; delete with an old `auth_time` → 403 `reauth_required`; rename with an old `auth_time` allowed; passkey options carry `rp.id` = the issuer host, `residentKey` `required` and `userVerification` `required`; a garbage registration → 400 `passkey_failed`; `POST /api/me/mfa/recovery-codes` without a factor → 409

## 6. Profile app

- [x] 6.1 `me-api.ts`: types and calls for `/api/me/mfa/…`; `webauthn.ts`: support check and `createPasskey(options)` over `parseCreationOptionsFromJSON` / `navigator.credentials.create` / `toJSON`
- [x] 6.2 `mfa.ts`, included in `security.ts` between Password and Sessions: authenticator app (set-up panel with QR, grouped secret, code; remove with confirmation), passkeys (list, add with name, rename, remove), recovery codes (count, new set), the one-time codes box with Copy and Download, the `reauth_required` message with the sign-in-again link to `/login?return=/profile/security`
- [x] 6.3 Basic tests: `webauthn.ts` support check without `PublicKeyCredential`; the downloaded codes text lists every code on its own line

## 7. Docs

- [x] 7.1 `docs/development.md`: `IDP_KEY_ENCRYPTION_KEY` generated by `dev`, passkeys only on `https://www.$BASE_DOMAIN` (not the `.localhost` alias); `deployment/README.md`: changing the base host invalidates passkeys, manual removal of a locked-out user's factors until `admin-api`

## 8. Verification

- [ ] 8.1 `development/dev check`, `development/dev test`, `development/dev ui-check` and `npx openspec validate mfa --strict` pass
