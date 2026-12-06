## 1. Storage

- [x] 1.1 Migration 00023 in postgres, sqlite and mysql: drop `require_mfa`, `require_passkey`, the four passkey uses and `overridable`; add `sign_in` and `passkey_sign_in`; clear the sign-up columns of client rows and delete client rows left empty; end all sessions and grants; replace `passkeys` by `level` NOT NULL on sessions and grants
- [x] 1.2 `directory`: `Policy`, `Level`, `SignInPolicy`, `EffectivePolicy`, `UpdatePolicy` with the `allow` callback, the switch-off hooks `EndPasswordlessSessions` / `EndPasswordlessGrants`, `EndPasswordlessIfOff`, `SignUpSettings`; `SignUpUser` without a scope

## 2. Sign-in

- [x] 2.1 `auth`: sessions store the level; `ACR(level)`; `HasFactor(need)`; the second-factor step, passkey sign-in, email verification and step-up compute the level; passkey uses removed; user verification fixed per ceremony
- [x] 2.2 `auth`: passkey sign-in only while `passkey_sign_in` is on, only with user verification; a pending passwordless verification is void while it is off
- [x] 2.3 `oidc`: grants store the level; authorization, exchange, refresh, introspection and the admin session judge it against the bar; `acr` from the level
- [x] 2.4 `web`: `need()` replaces the per-client policy lookups; the passkey button only while on; one passkey hint text; the "falls short" notice removed; the one-host admin gate by level

## 3. Administration

- [x] 3.1 `/api/policy` with `sign_in` and `passkey_sign_in`, the 403 self-check; `/api/clients/{id}/policy` removed
- [x] 3.2 Admin app: the Settings › Sign-in editor (bar, checkbox, accept line, way-back line, sign-up); the client Sign-in tab removed
- [x] 3.3 My profile: `passkeys_off` handling removed

## 4. Configuration

- [x] 4.1 `IDP_SETTING_SIGN_IN`, `IDP_SETTING_PASSKEY_SIGN_IN`; removed keys are unknown settings; sign-in and sign-up keys under `clients` refused as server-wide; `IDP_PASSKEY_LEVEL` and its migration removed
- [x] 4.2 Start: `EndPasswordlessIfOff` after the configured settings are applied
- [x] 4.3 Seed: one server-wide sign-up policy

## 5. Docs and tests

- [x] 5.1 Docs: sign-in policy, caveats and FAQ (passkeys), relying-party acr note, configuration, preconfigured settings, operations (migration 00023), examples
- [x] 5.2 Backend and frontend tests adjusted and added (not run: fast mode)
- [x] 5.3 `gofmt`, `go vet`, `go build`, `ng build admin`, `ng build profile`, `openspec validate --strict`
