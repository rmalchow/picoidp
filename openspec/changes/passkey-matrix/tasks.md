Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Schema and policy fields (design Decisions 1, 2, 7)

- [ ] 1.1 `migrations/{sqlite,postgres,mysql}/00020_passkey_matrix.sql`: `settings.passkey_key_uv`, `passkey_key`, `passkey_synced_uv`, `passkey_synced` (nullable text; MariaDB `VARCHAR(16) NULL` with `IF NOT EXISTS`); `sessions.passkeys` and `grants.passkeys` (`TEXT NOT NULL DEFAULT ''`; MariaDB `VARCHAR(64)`); header comment naming this change; the parity check of `scripts/check.sh` passes
- [ ] 1.2 `internal/directory/policy.go`: `PasskeyKind` (`key-uv`, `key`, `synced-uv`, `synced`) and ordered `PasskeyUse` (`none` < `second-factor` < `sign-in`) with parse/format; the four `*string` columns on `Policy`; `PolicyFields` in the canonical order of Decision 1; `IsZero`, `PolicyPatch`, `UpdatePolicy` (validation → `InvalidError` naming the field, audit old → new) and `Locked` cover them; `SignInPolicy.Passkeys [4]PasskeyUse`; `Effective` with the built-ins of Decision 2; `SignInPolicy.Use(kind, uv)` applying Decision 4 (`max` of the two cells when `uv`)
- [ ] 1.3 `internal/directory/configured.go`: the four names in its field list, `apply`, `policyConfigured`
- [ ] 1.4 Tests (`internal/directory`): built-ins when nothing is set; override and lock per passkey field; invalid use refused; audit records each change; Decision 4's `max` rule; store test that the columns round-trip on all three dialects

## 2. Settings provisioning and the former setting (Decisions 10, 11)

- [ ] 2.1 `internal/config/settings.go`: kind `kPasskeyUse` (YAML string, one of three; else refused naming the key), four `settingFields`, four `overridableNames`; `IDP_SETTING_PASSKEY_*` follow from the table
- [ ] 2.2 `internal/config/config.go`: `PasskeyLevel` kept only for the migration (still validated, naming `IDP_PASSKEY_LEVEL`); exempt from the unknown-variable warning
- [ ] 2.3 `internal/directory`: `MigratePasskeyLevel(ctx, level) (migrated bool, err error)`: writes the four uses of Decision 10's table through `UpdatePolicy(ctx, System, DefaultSettingsID, …)` when none is stored or configured
- [ ] 2.4 `cmd/idp/main.go`: call it after `Configure`, log the warning of Decision 10 whenever the variable is set; drop `auth.Config.PasskeyLevel`
- [ ] 2.5 Tests: config (file and variable accepted, `default.passkey_key: always` refused naming the key, `IDP_PASSKEY_LEVEL=pin` refused, no unknown-variable warning for it); migration (each level's four values, one `policy.update` by the system, nothing written over a stored or configured use, second run writes nothing)

## 3. Passkey ceremonies in `internal/auth` (Decisions 3, 5, 6, 14)

- [ ] 3.1 `passkeys.go`: remove `PasskeyLevel`, `rank`, `level`, `accepts`; `kindOf(p Passkey, uv bool)`; `verification(cands, need, ceremony)` implementing Decision 6's table; `newWebAuthn` comment updated
- [ ] 3.2 Registration: `BeginPasskeyRegistration` takes the default's policy (UV request; `ErrPasskeysOff` when every use is `none`); `FinishPasskeyRegistration` refuses an answer whose cell is `none` (`passkeyRefused("policy", …)`)
- [ ] 3.3 Passwordless: `LoginPasskeyOptions(pol)` (`ErrPasskeyOff` when no use is `sign-in`); `PasskeyLogin(…, pol func(ctx) (SignInPolicy, error))` decides from the stored `BackupEligible` and the answer's UV with the policy read when the answer arrives, before `used`; the session's `passkeys` is the kind
- [ ] 3.4 Second-factor step: `PendingSignIn` and `checkPasskey` take the governing policy; only qualifying passkeys in `allowCredentials` (`webauthn.WithAllowedCredentials`); an answer from a non-qualifying passkey or below `second-factor` is wrong; `passkeyOnly` (in `web.login`) asks "has a qualifying passkey"; the session's `passkeys` is the kind
- [ ] 3.5 `model.go`: `Session.Passkeys`; `Meets(amr, passkeys, pol, wantMFA)` per Decision 9 (legacy rule included); `HasFactor(ctx, userID, pol, passkey)` counting TOTP and qualifying passkeys; `completeLogin` stores `passkeys` and the audit detail names it
- [ ] 3.6 Test-only software authenticator (`passkeylevel_test.go`, renamed `passkeyuse_test.go`): sets BE as asked; every kind × UV × ceremony cell under the built-ins and under a strict and a loose table; use lowered between challenge and answer; BE changed between registration and assertion refused; legacy session judged by `amr`

## 4. Step-up (Decision 8)

- [ ] 4.1 `internal/auth`: `StepUp(ctx, cur *Current, demand, f Factor, client)`: throttle `mfa:<id>` + address, factor check (TOTP, recovery, qualifying passkey), `completeLogin` with the old `AuthTime`, methods union in the order `pwd otp hwk mfa`, `passkeys` union, prev cookie = the session's; `signin.success` detail `step_up: true`; options for the page (`StepUpFactors`)
- [ ] 4.2 `internal/oidc/authorize.go`: outcome `StepUp`; step 3 distinguishes the three cases of Decision 8 with `Meets`/`HasFactor`; `issueCode` copies `passkeys`; `grants.go` `grantAlive` and `admin.go` pass `g.Passkeys` to `Meets`; `grant.Passkeys`
- [ ] 4.3 `internal/web/oidc.go`: `StepUp` redirects to `/login/mfa?return=<request>`; `web/policy.go` `adminGateOneHost` uses the same cases with the default's policy; `returnPolicy` gains a variant giving the default's policy where none governs (passkey uses, Decision 5) and the demand including `acr_values=mfa`
- [ ] 4.4 `internal/web/mfa.go`: `GET`/`POST /login/mfa` order of Decision 8 (pending → step-up → `/login`); template `mfa.html` step-up variant ("Sign in again" link, "Lost your passkey?" → `/profile/security`); `pages.go` `renderLogin` passes the governing policy to `LoginPasskeyOptions`; `passkeyLogin` passes it to `PasskeyLogin`
- [ ] 4.5 Tests (`internal/web`, `internal/oidc`): every scenario of "Step-up", "Sign-in for authorization", "Sign-in policy" and "Admin app" in this change's deltas; golden pages for the step-up variant; grants moved to the new session; `auth_time` kept; `prompt=none` still `login_required`; CSRF refusal on the step-up POST

## 5. Admin API and profile API (Decisions 12, 14)

- [ ] 5.1 `internal/web/admin_policy.go`: the four fields in `defaultPolicyJSON`, `clientPolicyJSON`, `effectivePolicyJSON` and the patch decoder; `effective` on the default's answer; `policyFields` for `configured`
- [ ] 5.2 `internal/web/me_mfa.go`: `ErrPasskeysOff` → 409 `passkeys_off`; registration refusal stays `passkey_failed`
- [ ] 5.3 Tests (`admin_policy_test.go`, `me_mfa_test.go`): the admin-api and profile scenarios of this change

## 6. Admin app: the Sign-in panel (Decision 13)

- [ ] 6.1 `admin/src/app/admin-api.ts`: `PasskeyUse`, the four fields in `PolicyField`, `POLICY_FIELDS`, `PolicyValues`, `effective` on `DefaultPolicy`
- [ ] 6.2 New `admin/src/app/choice.ts` (`<idp-choice>`: radio group as segmented control, label per option, arrow-key navigation from native radios) with `choice.spec.ts`
- [ ] 6.3 Rewrite `admin/src/app/policy-editor.ts` with `part: 'strength' | 'signup'`, one shared load per page; read mode as text (`On`, `Off · from default`, `On · fixed by default`, `Yes`/`No` under "Clients may override"); default page grid with a headed column; client rows as `<idp-choice>` `Default (…)` / `On` / `Off`; the passkey table (marked cell outside editing, radios while editing, Default column on clients, locked rows); implied MFA locked with hint, also while editing; confirmation when a requirement is switched on or a passkey use lowered; info box and warnings in Sign-up; one line per section, muted help per row (texts in Decision 13); configured locks as today
- [ ] 6.4 `settings-page.ts`, `object-pane.ts`: two `kit-section`s each
- [ ] 6.5 `policy-editor.spec.ts`: every "Sign-in policy editing" scenario of this change; no disabled toggle rendered outside editing
- [ ] 6.6 `profile/src/app/mfa.ts` (+ spec): `passkeys_off` message, passkeys still listed and removable

## 7. Docs and configuration files

- [ ] 7.1 Remove `IDP_PASSKEY_LEVEL` from `development/.env.example`, `development/docker-compose.yml`, `deployment/docker-compose.example.yml`; `deployment/README.md`: settings table row replaced by the passkey table, upgrade note (one-time migration, warning, remove the variable)
- [ ] 7.2 `docs/admin/configuration.md`: the passkey-levels section becomes "Which passkeys count" (table, built-ins, the kind is a claim, Decision 4's rule, Decision 15's lockout warning, `amr`/`acr` unchanged); `docs/admin/preconfigured-settings.md`: the four fields in the field table and an example; `docs/admin/security.md`: replace the `IDP_PASSKEY_LEVEL` paragraphs and checklist item; `docs/admin/troubleshooting.md`: replace the `IDP_PASSKEY_LEVEL` rows with the warning and `passkeys_off`
- [ ] 7.3 `docs/users/sign-in-policy.md` (table, step-up, which proofs count, refresh refusals), `docs/users/signing-in.md` (step-up page), `docs/users/admin-app.md` (the two sections); `docs/admin/overview.md` route table note that `/login/mfa` also serves the step-up; `docs/development.md` passkey section
- [ ] 7.4 Rebuild the embedded documentation as `docs/development.md` describes; refresh `docs/screenshots/admin-client.webp` if it shows the Sign-in section

## 8. Checks

- [ ] 8.1 `development/dev test`, `development/dev check`, `development/dev ui-check` pass
- [ ] 8.2 By hand on the local stack: default table unchanged after upgrade with `IDP_PASSKEY_LEVEL` unset; set it to `none`, restart, see the migration event and the warning; a client overriding a synced use; step-up from a password session with TOTP and with a passkey; the reworked panel in read and edit mode on the Settings page and a client page
