## 1. Setting

- [x] 1.1 `internal/config`: `IDP_PASSKEY_LEVEL` (`none`, `second-factor`, `sign-in`; default `second-factor`) in the `known` map and validated into `Config.PasskeyLevel`, with a test of the default and of an invalid value (exit message names the setting)
- [x] 1.2 `auth.Config.PasskeyLevel` (`auth.PasskeyLevel`, zero value = `second-factor`, any other unknown value panics in `auth.New`), passed on in `cmd/idp/main.go`

## 2. Level decision

- [x] 2.1 `PasskeyLevel.verification(ceremony)` and `PasskeyLevel.accepts(ceremony, uv)` (design.md Decisions 1 and 2), with a table unit test of all nine setting × UV cells per ceremony
- [x] 2.2 `newWebAuthn`: keep `UserVerification: required` as fail-closed default, rewrite its doc comment; `credentialOf` sets `UserVerified: false` (design.md Decision 3)
- [x] 2.3 Registration: `WithAuthenticatorSelection` with a copy of the configured selection, only `UserVerification` changed (design.md Decision 2); refuse an answer below level 1 through `passkeyRefused`; test that the options still require a resident key
- [x] 2.4 Second-factor step: `WithUserVerification` from the level in `PendingSignIn`; in `checkPasskey`, `accepts` on the answer's own UV flag with the current level, before `used()`; refusal is `ok=false`
- [x] 2.5 Passwordless: `LoginPasskeyOptions` returns `ErrPasskeyOff` at `none`; `PasskeyLogin` runs `accepts` on the answer's own UV flag with the current level after `ValidatePasskeyLogin` and before `used()`, the throttle reset and the session, refusal `ErrWrongCode`; `amr` `hwk mfa` with UV, `hwk` without
- [x] 2.6 `auth/model.go`: the `amr` comment lists `hwk`
- [x] 2.7 `web/pages.go` `renderLogin`: `ErrPasskeyOff` means no button and no log (design.md Decision 6)

## 3. Tests through real WebAuthn answers

- [x] 3.1 Test-only software authenticator in `backend/internal/auth`, standard library only: P-256 key, `clientDataJSON`, authenticator data with RP ID hash, UP/UV/AT flags and counter, hand-encoded `none` attestation object and COSE key, assertion signature over `authData || SHA-256(clientDataJSON)` (design.md Decision 8)
- [x] 3.2 Every level × UV cell end to end through `FinishPasskeyRegistration`, `SecondFactor(MethodPasskey)` and `PasskeyLogin`, asserting acceptance or refusal and, for each session, its `amr`
- [x] 3.3 A challenge issued at a higher level and answered without UV after the level was lowered (`sign-in` → `second-factor` at `/login`, `second-factor` → `none` at `/login/mfa`) is refused, with the passkey's counter and last use unchanged and the throttle not reset
- [x] 3.4 Web tests at `none`: `/login` has no `action="/login/passkey"` and no `passkey.js` script tag and logs no error; `POST /login/passkey` answers exactly like a garbage credential (status and body)

## 4. Profile app and docs

- [ ] 4.1 `frontend/projects/profile/src/app/mfa.ts`: failure text "No passkey was created. Some security keys need a PIN set first."; one muted line under "Passkeys" (design.md Decision 7); no API change
- [ ] 4.2 `docs/development.md`, `deployment/docker-compose.example.yml`, and `deployment/README.md`: a row for `IDP_PASSKEY_LEVEL` with the level table, the `none` lockout of PIN-less second factors and its way out, and the `sign-in` risks (stolen PIN-less key signs in alone and may manage second factors and the admin app within 15 minutes; `acr_values=mfa` loops a touch-only user back to `/login`)

## 5. Checks

- [ ] 5.1 Hand check with a real browser and a PIN-less security key, in Firefox and Chromium: registration at the default; `/login/mfa` with a touch and no PIN prompt; `/login` passkey refused by the browser at the default; `/login` passkey at `sign-in`; registration refused at `none`. Record the outcome in design.md (Risks, Open Questions), including any `credProtect` or forced-PIN behaviour
- [ ] 5.2 `development/dev check`, `development/dev test` and `development/dev ui-check` pass
