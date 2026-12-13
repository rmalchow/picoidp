## 1. Migrations

- [x] 1.1 `backend/migrations/sqlite/00003_sign_in_requirement.sql` (goose, `-- +goose Up` only): add to `settings` `passkey_first_factor INTEGER`, `second_factor_required INTEGER`, `second_factor_methods TEXT`, `second_factor_user_verification INTEGER`, `mail_fallback INTEGER`, `admin_second_factor_methods TEXT`, `admin_require_user_verification INTEGER`, `admin_refuse_passkey_alone INTEGER`, `admin_refuse_mail_fallback INTEGER` (all nullable); fill `second_factor_required`, `second_factor_methods`, `mail_fallback` from `second_factors` per design.md Decision 2 (`CASE` over `NULL` and the eight canonical texts, `ELSE NULL`; booleans written as `0`/`1`) and `passkey_first_factor` from `passkey_sign_in`; add to `clients` `require_second_factor`, `require_user_verification`, `refuse_passkey_alone`, `refuse_mail_fallback` (`INTEGER NOT NULL DEFAULT 0`) and `second_factor_methods TEXT NOT NULL DEFAULT ''`. Do not drop anything here
- [x] 1.2 `backend/migrations/postgres/00003_sign_in_requirement.sql` and `backend/migrations/mysql/00003_sign_in_requirement.sql`: the same with `ADD COLUMN IF NOT EXISTS`, booleans `BOOLEAN` (`NOT NULL DEFAULT FALSE` on `clients`), text `TEXT` (PostgreSQL) / `VARCHAR(32)` (MariaDB, as `second_factors` was); the `UPDATE`s read only the old columns so a re-run gives the same result
- [x] 1.3 `00004_drop_second_factors.sql` in all three dialect directories: drop `settings.second_factors` and `settings.passkey_sign_in` (`DROP COLUMN IF EXISTS` in PostgreSQL and MariaDB)
- [x] 1.4 Store test (all three dialects, `development/dev test`): `NULL` and each of the eight stored `second_factors` texts, and both `passkey_sign_in` values, migrate to the table in design.md Decision 2; an unexpected text becomes `NULL`; client rows get the defaults
- [x] 1.5 MariaDB re-run test: apply 00003, apply 00003 again (as after a failure half way), then 00004; the result equals a single clean run

## 2. Directory: setting, requirement, clients

- [x] 2.1 `directory/policy.go`: `Policy` columns per 1.1 (drop `SecondFactors`, `PasskeySignIn`); `PolicyFields` and `policyBools` with the new names; methods `totp`, `passkey` only (`MethodMail` gone); parse/format for the two method lists (`admin_…` empty = the server's)
- [x] 2.2 `SignInPolicy`: `PasskeyFirstFactor`, `SecondFactorRequired`, `SecondFactorMethods`, `SecondFactorUserVerification`, `MailFallback`, `AdminRequireSecondFactor` (configuration only, built-in true, never stored), `AdminRequirement ClientRequirement`; `EffectivePolicy` with the built-ins of the oidc spec
- [x] 2.3 New `Requirement` and `ClientRequirement` (design.md Decision 4): `Floor`, `For`, `Admin`, `WithMFA`, `Counts`, `Meets`, `Unmeetable` (both cases, including a non-empty application method list disjoint from the server's), `ACR`; UV is server OR application in `Floor`/`For`/`Admin`; remove `Need`, `NeedNone/NeedSetting/NeedMFA`, `SignInPolicy.On/Required/Counts/Meets/Unmeetable/ACR`
- [x] 2.4 Factor kind `FactorPasskeyUV = "passkey_uv"` in `factorOrder` after `passkey`
- [x] 2.5 `UpdatePolicy` / `PolicyPatch` / audit for the stored sign-in fields; `admin_require_second_factor` is not a patch field; `endPasswordless` keyed on `PasskeyFirstFactor`; `EndPasswordlessIfOff` likewise
- [x] 2.6 `settings.go` `settingsCols`; `configured.go` `ConfiguredFields`, `apply`, `policyConfigured` for the new fields, `admin_require_second_factor` carried by the configured scope only
- [x] 2.7 `clients.go`: `Client`, `ClientInput`, `ClientPatch`, `clientAttrs`, loaders gain the five requirement fields; `validateClient` refuses an unknown or repeated method and one outside the server's effective methods (policy read in the write's transaction), field `second_factor_methods`
- [x] 2.8 Unit tests: `Requirement` truth table (every row of the proposal's effective-requirement table, server and client UV, `passkey_uv`, mail fallback, both unmeetable cases), `For` never looser than `Floor`, `Admin` requiring a second factor unless `AdminRequireSecondFactor` is false

## 3. Configuration and start

- [x] 3.1 `config/settings.go`: kinds for `passkey_first_factor`, `second_factor_required`, `second_factor_user_verification`, `mail_fallback`, `admin_require_second_factor`, `admin_require_user_verification`, `admin_refuse_passkey_alone`, `admin_refuse_mail_fallback` (bool), `second_factor_methods` (list, `none` for empty), `admin_second_factor_methods` (list)
- [x] 3.2 `second_factors` and `passkey_sign_in`, in the file and as `IDP_SETTING_*`, refuse the start with a message spelling out the replacement of the given value (design.md Decision 1 table: `none` → `IDP_SETTING_SECOND_FACTOR_REQUIRED=false`; `totp,mail` → `…_REQUIRED=true`, `…_METHODS=totp`, `IDP_SETTING_MAIL_FALLBACK=true`; `passkey_sign_in` → `passkey_first_factor`; file keys likewise)
- [x] 3.3 At start, after `Configure`: refuse to start, naming the configured sign-in fields, when `pol.Floor()` or `pol.Admin()` is unmeetable
- [x] 3.4 Tests: every new variable and file key; each former name and value gives its replacement message; `mail` refused as a method; both unmeetable refusals; `admin_require_second_factor=false` relaxes only the admin app

## 4. Sign-in flow

- [x] 4.1 `auth.Service.Need` → `Requirement func(ctx, ret) (directory.Requirement, error)`; `web/policy.go` `needOf` → `requirementOf`: authorization targets look up the client by `client_id` (admin client → `pol.Admin()`), `mfa` from `acr_values`; everything else `pol.Floor()`
- [x] 4.2 `auth/pending.go` offer: held factors of `req.Methods`, else every held factor; recovery codes as today; passkeys requested with user verification `preferred`; page text "only a passkey is accepted there"
- [x] 4.3 Passkey answers after the password record `passkey` and, with the UV flag, `passkey_uv` (second-factor step, step-up, enrolment); an answer without UV where UV is required continues to the enrolment step
- [x] 4.4 `auth/passkeys.go`: passkey sign-in offered and accepted only while `PasskeyFirstFactor` and the return target's requirement accepts a passkey alone; step-up and registration request `required` (and registration refuses an answer without UV) where the target's requirement asks UV
- [x] 4.5 `auth/signin.go`: "account without a first factor" also when the user's passkey may not sign in alone for the return target; `second-factor` code refused and flow ended while the target's requirement does not accept the mail fallback
- [x] 4.6 `auth/signin.go` `finish()`: today it falls through to creating a session when the enrolment plan is empty; where the flow does not meet the requirement and nothing can be offered, render the short "this account cannot sign in to <application>" page (new template, a way back to `/login`) and create no session
- [x] 4.7 `auth/enrol.go`: plan from the requirement (methods, UV, mail fallback for users holding no factor that counts for it, offered beside the enrolment choices); enrolment links add a method only while it is among the server's methods; password first where the target refuses a passkey alone; a recent mail code (accepted ≤5 min ago) counts where the fallback would be offered and spares the `confirm` code only within the same 5 minutes
- [x] 4.8 `auth/stepup.go` and `web/mfa.go`: requirement from `requirementOf`; offer only counting factors, UV `required` where asked; non-authorization targets judged by the floor
- [x] 4.9 Flow tests: every scenario of the authentication delta; in particular a stored `mail` setting (methods empty, fallback on) where bob, holding only a TOTP secret, is asked his code, offered the mail code and gets in, for wiki and for the admin app; bob with only TOTP where crm counts only passkeys gets "Add a passkey" and "Email me a code instead"; the "nothing to offer" page creates no session
- [x] 4.10 Templates `mfa.html`, `enrol.html` and the new page: texts per the deltas, few words (no "server accepts only")

## 5. OIDC judgements

- [x] 5.1 `oidc`: one helper `requirementFor(pol, c)` returning `pol.Admin()` for `directory.AdminClientID` and `pol.For(c.Req)` otherwise
- [x] 5.2 `oidc/authorize.go`: `requirementFor(...)`, then `WithMFA()`; `Unmeetable` → `access_denied` "no second factor is enabled for this application"; a `passkey_alone` session where `!req.PasskeyAlone` → `SignIn` outcome (`prompt=none`: `login_required`); `HasFactor(ctx, user, req)` against `req.Methods`; "needs a passkey" when `req.Methods == [passkey]`
- [x] 5.3 `oidc/grants.go` `grantAlive` (code exchange, refresh, introspection, `AdminSignIn`): `requirementFor(...).Meets(g.Factors)`; `oidc/admin.go` `AdminSession` and the one-host admin gate: `pol.Admin()`
- [x] 5.4 `acr` in `userTokens` (every issue, refreshes included) and in `Introspect`: `requirementFor(...).ACR(g.Factors)`
- [x] 5.5 Tests: `requirementFor` for the admin client id, a directory client and an unknown id; every scenario of the oidc delta, especially refresh refused after a client is tightened, refreshed `acr` per client, passkey alone refused by Harbor, a client whose method list is disjoint from the server's (unmeetable whatever the fallback)

## 6. My profile

- [x] 6.1 `/api/me/…`: 401 (session kept) when the session does not meet `pol.Floor()`; `GET /api/me/mfa` returns `second_factor_required`, `second_factor_methods`, `mail_fallback`, `passkey_first_factor` instead of `second_factors`, `passkey_sign_in`
- [x] 6.2 Profile app `me-api.ts`, `mfa.ts`: new field names; PIN advice keyed on `passkey_first_factor`; "Your next sign-in to an application asks you to add one." keyed on required + server methods; specs adjusted

## 7. Admin API

- [x] 7.1 `web/admin_policy.go`: `policyOut`/`effectivePolicyOut`/patch input with the stored sign-in fields (stored, effective, configured) and `admin_require_second_factor` (effective and source only); 422 for bad method lists; 409 for any write of `admin_require_second_factor`; `second_factors`/`passkey_sign_in` in a body → 400 as unknown fields
- [x] 7.2 Self-lockout check (design.md Decision 9): judge the caller's admin session against `after.Admin()`; field named per the admin-api delta
- [x] 7.3 `web/admin_objects.go`: client create/patch/answer with the five requirement fields and a read-only `server_requirement` (five server fields); 422 naming `second_factor_methods`
- [x] 7.4 Tests: every scenario of the admin-api delta

## 8. Admin app (Angular)

- [x] 8.1 `admin-api.ts`: policy and client types
- [x] 8.2 `policy-editor.ts`: "Second factor" row Required · Authenticator app · Passkey · "Passkeys only with PIN or biometric" · "Email a code to users without one"; "Passkey alone" bound to `passkey_first_factor`; the ways-of-signing-in table from the edited values; "N users would need to add another factor" from `enrolment` under required + methods; way-back line naming `IDP_SETTING_SECOND_FACTOR_METHODS` and `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS`; lock pills for configured fields
- [x] 8.3 `policy-editor.ts`: new section "Admin app" (Required on and never editable, or off with a lock pill when configuration set `admin_require_second_factor` false; methods, PIN or biometric, refuse passkey alone, refuse mail code), its own edit/save/cancel, sending only changed fields
- [x] 8.4 `client-editor.ts`: group "Sign-in requirement" between Protocol and Lifetimes; toggles disabled with reasons from `server_requirement`; warning for a stored method the server no longer offers
- [x] 8.5 vitest specs for 8.2–8.4 (`policy-editor.spec.ts`, `client-editor.spec.ts`)

## 9. Docs and changelog

- [x] 9.1 `docs/users/sign-in-policy.md` rewritten around the floor, per-application tightening, the admin app, My profile, mail fallback ("only if nothing that counts is held"); `docs/users/applications.md` (client "Sign-in requirement"); `docs/users/signing-in.md` (held factor, mail fallback, the "cannot sign in here" page); `docs/users/admin-app.md` (Settings › Admin app, client editor group); `docs/users/caveats-and-faq.md`
- [x] 9.2 `docs/admin/configuration.md`, `docs/admin/preconfigured-settings.md`, `docs/admin/troubleshooting.md`: the way back in is `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (plus `IDP_SETTING_SECOND_FACTOR_METHODS` / `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` where the methods are the problem), restart, repair, remove, restart
- [x] 9.3 `deployment/README.md`: variables table (new names, the removed ones with their replacements); rewrite the "Way back in" bullet (≈ line 211, today `IDP_SETTING_SECOND_FACTORS`) around `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`; rewrite "Configured second factors apply to the administration at once" (≈ line 270, today `IDP_SETTING_SECOND_FACTORS=passkey`) around `IDP_SETTING_SECOND_FACTOR_METHODS` / `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` and the start refusal for an unmeetable configuration; the `acr` note (≈ line 205) for per-client `acr` and the mail fallback; `deployment/settings.example.yaml`, `deployment/docker-compose.example.yml`
- [x] 9.4 `CHANGELOG.md` Unreleased: Changed (setting split, admin app requires a second factor, My profile follows the server setting, mail code only where nothing that counts is held, passkeys asked with user verification `preferred`), Added (per-client requirement, server and admin user verification, admin app fields, break-glass variable, "cannot sign in here" page), upgrade note (old variables refuse the start with their replacement; set `require_second_factor` on clients)

## 10. Checks

- [x] 10.1 `rg 'second_factors|passkey_sign_in|PASSKEY_SIGN_IN|SECOND_FACTORS\b|NeedSetting|NeedMFA|NeedNone|MethodMail'` finds nothing outside migrations 00001–00004, CHANGELOG history and archived changes
- [x] 10.2 `development/dev test`, `development/dev check`, `development/dev ui-check`
- [x] 10.3 Integration on id.rand0m.me (its setting is stored; no environment renames needed): back up `data/`; read `settings.second_factors` from the backup copy (not the live database) to know what the migration will translate; make sure the owner holds a factor that counts for the admin app; upgrade; then set `require_second_factor` on the clients that should have it — done during the v0.5.0 deploy of id.rand0m.me on 2026-12-10 (backups data/idp.db.pre-v0.5.0, docker-compose.yml.bak-v0.4.1), which has since run v0.6.0; not a browser check
