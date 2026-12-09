## 1. Migration

- [ ] 1.1 `backend/migrations/sqlite/00003_sign_in_requirement.sql` (goose, `-- +goose Up` only): add to `settings` `passkey_first_factor INTEGER`, `second_factor_required INTEGER`, `second_factor_methods TEXT`, `mail_fallback INTEGER`, `admin_second_factor_methods TEXT`, `admin_require_user_verification INTEGER`, `admin_refuse_passkey_alone INTEGER`, `admin_refuse_mail_fallback INTEGER` (all nullable); fill the first four from `second_factors` / `passkey_sign_in` per design.md Decision 2 (one `CASE` over the nine canonical values); drop `second_factors` and `passkey_sign_in`
- [ ] 1.2 Same file: add to `clients` `require_second_factor`, `require_user_verification`, `refuse_passkey_alone`, `refuse_mail_fallback` (`INTEGER NOT NULL DEFAULT 0`) and `second_factor_methods TEXT NOT NULL DEFAULT ''`
- [ ] 1.3 `backend/migrations/postgres/00003_sign_in_requirement.sql` and `backend/migrations/mysql/00003_sign_in_requirement.sql`: the same, booleans as `BOOLEAN` (`NOT NULL DEFAULT FALSE` on `clients`), text as `TEXT` (PostgreSQL) / `VARCHAR(32)` (MariaDB, as `second_factors` was)
- [ ] 1.4 Store test (all three dialects, `development/dev test`): each of the nine stored `second_factors` values and both `passkey_sign_in` values migrate to the table in design.md Decision 2; `NULL` stays `NULL`; client rows get the defaults

## 2. Directory: setting, requirement, clients

- [ ] 2.1 `directory/policy.go`: `Policy` columns per 1.1 (drop `SecondFactors`, `PasskeySignIn`); `PolicyFields` and `policyBools` with the new names; methods `totp`, `passkey` only (`MethodMail` and `BuiltinSecondFactors` with mail gone); parse/format for the two method lists (`admin_…` empty = the server's)
- [ ] 2.2 `SignInPolicy`: `PasskeyFirstFactor`, `SecondFactorRequired`, `SecondFactorMethods`, `MailFallback`, `AdminRequirement ClientRequirement`; `EffectivePolicy` with the built-ins of the oidc spec
- [ ] 2.3 New `Requirement` and `ClientRequirement` (design.md Decision 4): `Floor`, `For`, `Admin`, `WithMFA`, `Counts`, `Meets`, `Unmeetable`, `ACR`; remove `Need`, `NeedNone/NeedSetting/NeedMFA`, `SignInPolicy.On/Required/Counts/Meets/Unmeetable/ACR`
- [ ] 2.4 Factor kind `FactorPasskeyUV = "passkey_uv"` in `factorOrder` after `passkey`
- [ ] 2.5 `UpdatePolicy` / `PolicyPatch` / audit for the eight sign-in fields; `endPasswordless` keyed on `PasskeyFirstFactor`; `EndPasswordlessIfOff` likewise
- [ ] 2.6 `settings.go` `settingsCols`; `configured.go` `ConfiguredFields`, `apply`, `policyConfigured` for the new fields
- [ ] 2.7 `clients.go`: `Client`, `ClientInput`, `ClientPatch`, `clientAttrs`, loaders gain the five requirement fields; `validateClient` refuses an unknown or repeated method and one outside the server's effective methods (policy read in the write's transaction), field `second_factor_methods`
- [ ] 2.8 Unit tests: `Requirement` truth table (every row of the proposal's effective-requirement table, `passkey_uv`, mail fallback, unmeetable), `For` never looser than `Floor`, `Admin` always requiring a second factor

## 3. Configuration

- [ ] 3.1 `config/settings.go`: kinds for `passkey_first_factor`, `second_factor_required`, `mail_fallback`, `admin_require_user_verification`, `admin_refuse_passkey_alone`, `admin_refuse_mail_fallback` (bool) and `second_factor_methods` (list, `none` for empty), `admin_second_factor_methods` (list); `second_factors` and `passkey_sign_in` refused in the file and as `IDP_SETTING_*`, the message naming their replacements
- [ ] 3.2 Tests: every new variable and file key; the two former names refuse the start with the message; `mail` refused as a method

## 4. Sign-in flow

- [ ] 4.1 `auth.Service.Need` → `Requirement func(ctx, ret) (directory.Requirement, error)`; `web/policy.go` `needOf` → `requirementOf`: authorization targets look up the client by `client_id` (admin client → `pol.Admin()`), `mfa` from `acr_values`; everything else `pol.Floor()`
- [ ] 4.2 `auth/pending.go` offer: held factors of `req.Methods`, else every held factor; recovery codes as today; user verification `required` where `req.SecondFactor && req.UV`; page text "only a passkey is accepted there"
- [ ] 4.3 Passkey answers after the password record `passkey` and, with the UV flag, `passkey_uv` (second-factor step, step-up, enrolment)
- [ ] 4.4 `auth/passkeys.go`: passkey sign-in offered and accepted only while `PasskeyFirstFactor` and the return target's requirement accepts a passkey alone; registration requests `required` and refuses an answer without UV where the target's requirement asks UV
- [ ] 4.5 `auth/signin.go`: "account without a first factor" also when the user's passkey may not sign in alone for the return target; `second-factor` code refused and flow ended while the target's requirement does not accept the mail fallback; set `mail` kind as today
- [ ] 4.6 `auth/enrol.go`: plan from the requirement (methods, UV, mail fallback only for users holding no TOTP and no passkey of any method); enrolment links add a method only while it is among the server's methods; password first where the target refuses a passkey alone; recent mail code (≤5 min) counts where the fallback would be offered
- [ ] 4.7 `auth/stepup.go` and `web/mfa.go`: requirement from `requirementOf`; offer only counting factors, UV as in 4.2; non-authorization targets judged by the floor
- [ ] 4.8 Templates `mfa.html`, `enrol.html`: texts per the deltas (no "server accepts only"); no new strings beyond those

## 5. OIDC judgements

- [ ] 5.1 `oidc/authorize.go`: `req := pol.For(c)` / `pol.Admin()`, `WithMFA()`; `Unmeetable` → `access_denied` "no second factor is enabled for this application"; a `passkey_alone` session where `!req.PasskeyAlone` → `SignIn` outcome (`prompt=none`: `login_required`); `HasFactor(ctx, user, req)` against `req.Methods`; "needs a passkey" when `req.Methods == [passkey]`
- [ ] 5.2 `oidc/grants.go` `grantAlive`: `pol.For(c).Meets(g.Factors)`; `oidc/admin.go` and the one-host admin gate: `pol.Admin()`
- [ ] 5.3 `acr`: `pol.For(c).ACR(g.Factors)` at every token issue; admin tokens `pol.Admin()`
- [ ] 5.4 Tests: every scenario of the oidc delta, especially refresh refused after a client is tightened, `acr` per client, passkey alone refused by Harbor, unmeetable client

## 6. My profile

- [ ] 6.1 `/api/me/…`: 401 (session kept) when the session does not meet `pol.Floor()`; `GET /api/me/mfa` returns `second_factor_required`, `second_factor_methods`, `mail_fallback`, `passkey_first_factor` instead of `second_factors`, `passkey_sign_in`
- [ ] 6.2 Profile app `me-api.ts`, `mfa.ts`: new field names; PIN advice keyed on `passkey_first_factor`; "Your next sign-in to an application asks you to add one." keyed on required + server methods; specs adjusted

## 7. Admin API

- [ ] 7.1 `web/admin_policy.go`: `policyOut`/`effectivePolicyOut`/patch input with the eight sign-in fields (stored, effective, configured); 422 for bad method lists; `second_factors`/`passkey_sign_in` in a body → 400 as unknown fields
- [ ] 7.2 Self-lockout check (design.md Decision 9): judge the caller's admin session against `after.Admin()`; field named per the admin-api delta
- [ ] 7.3 `web/admin_objects.go`: client create/patch/answer with the five requirement fields and a read-only `server_requirement`; 422 naming `second_factor_methods`
- [ ] 7.4 Tests: every scenario of the admin-api delta

## 8. Admin app (Angular)

- [ ] 8.1 `admin-api.ts`: policy and client types
- [ ] 8.2 `policy-editor.ts`: "Second factor" row Required · Authenticator app · Passkey · "Email a code to users without one"; "Passkey alone" bound to `passkey_first_factor`; the ways-of-signing-in table from the edited values; "N users would need to add another factor" from `enrolment` under required + methods; way-back line naming `IDP_SETTING_SECOND_FACTOR_METHODS` and `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS`; lock pills for configured fields
- [ ] 8.3 `policy-editor.ts`: new section "Admin app" (Required on and locked, methods, PIN or biometric, refuse passkey alone, refuse mail code), its own edit/save/cancel, sending only changed fields
- [ ] 8.4 `client-editor.ts`: group "Sign-in requirement" between Protocol and Lifetimes; toggles disabled with reasons from `server_requirement`; warning for a stored method the server no longer offers
- [ ] 8.5 vitest specs for 8.2–8.4 (`policy-editor.spec.ts`, `client-editor.spec.ts`)

## 9. Docs and changelog

- [ ] 9.1 `docs/users/sign-in-policy.md` rewritten around the floor, per-application tightening, the admin app, My profile, mail fallback; `docs/users/applications.md` (client "Sign-in requirement"); `docs/users/signing-in.md` (held factor, mail fallback only for users holding nothing); `docs/users/admin-app.md` (Settings › Admin app, client editor group); `docs/users/caveats-and-faq.md`
- [ ] 9.2 `docs/admin/configuration.md`, `docs/admin/preconfigured-settings.md`, `docs/admin/troubleshooting.md` (way back: `IDP_SETTING_SECOND_FACTOR_METHODS`, `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS`); `deployment/README.md` (variables table, removed variables), `deployment/settings.example.yaml`, `deployment/docker-compose.example.yml`
- [ ] 9.3 `CHANGELOG.md` Unreleased: Changed (setting split, admin app always requires a second factor, My profile follows the server setting, mail code only as fallback), Added (per-client requirement, admin app fields), upgrade note (old variables refuse the start; set `require_second_factor` on clients)

## 10. Checks

- [ ] 10.1 `rg 'second_factors|passkey_sign_in|PASSKEY_SIGN_IN|SECOND_FACTORS\b|NeedSetting|NeedMFA|NeedNone|MethodMail'` finds nothing outside migrations 00001/00002, CHANGELOG history and archived changes
- [ ] 10.2 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [ ] 10.3 Integration note handed to the owner: id.rand0m.me replaces old `IDP_SETTING_*` names before upgrading, then sets `require_second_factor` on the clients that need it
