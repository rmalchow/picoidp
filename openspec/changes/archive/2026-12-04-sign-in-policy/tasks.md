Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Storage (design Decisions 1, 2, 3, 11)

- [x] 1.1 `migrations/{postgres,mysql,sqlite}/00015_sign_in_policy.sql`: `require_mfa`, `require_passkey` nullable booleans (`INTEGER` on SQLite), `overridable` text `NOT NULL DEFAULT ''` (`VARCHAR(255)` on MariaDB, `ADD COLUMN IF NOT EXISTS` with the rerun note of `00013`); header comment as in the design
- [x] 1.2 `internal/directory/policy.go`: `Policy` (embedded in `Settings`), `Policy.IsZero`, `PolicyFields`, `SignInPolicy` with `MFA()`, `Effective(def, own)`, `Locked(def)`; `settings.go`: `Settings.IsZero` over both groups, `settingsCols` with the three columns
- [x] 1.3 `PolicyFor(ctx, id)` and `PolicyBySlug(ctx, clientID)`, both through `readSettings` (no other query of `settings`); `AdminClientID`, `DefaultSettingsID` and an unknown `client_id` give the default's, `""` demands nothing
- [x] 1.4 `UpdatePolicy(ctx, actor, id, PolicyPatch)`: `lockScope` (audit naming a parameter: `{"policy": "default"}` / `{"client_id": …}`), `takeSettings`, only changed columns, `overridable` validated against `PolicyFields` and stored de-duplicated in canonical order, refused on a client id; setting a locked client field to another non-null value → `*LockedError{Field}` (default row read unlocked, design Decision 10), a no-op and `null` pass; one `policy.update` event with `changes` (old and new; `overridable` as lists); no event for a no-op; row deleted when every group is empty
- [x] 1.5 Tests (`internal/directory`, all three databases): migration leaves existing theme rows with `NULL`, `NULL`, `''`; `Effective` table-driven over the ten rows of design Decision 2 (pure, no database); `PolicyFor` for a client, for `AdminClientID` with a default that lets clients override and an admin row inserted by hand (ignored), for no rows at all; `UpdatePolicy`: unset → true → null round trip deletes a policy-only row and keeps a row that still has a theme; locked change refused and nothing written; locked no-op and locked `null` pass; unknown overridable name refused naming `overridable`; overridable on a client refused; audit detail for client and default; no-op records nothing; `DeleteClient` removes a row holding only policy; concurrent `UpdatePolicy` and `DeleteClient` leave no orphan (as the theme's race test)

## 2. Authentication (Decisions 4, 6)

- [x] 2.1 `internal/auth/model.go`: `HasPasskey(tx, userID)`, `Meets(amr, mfa, passkey)`
- [x] 2.2 `pending.go`: `pendingState.Passkey`; `Login(…, passkeyOnly func(ctx) (bool, error))`, called only after a successful password check, seals `passkeyOnly() && HasPasskey`; `Pending.PasskeyOnly`, and `TOTP`/`Recovery` false when set; `SecondFactor` refuses `totp`/`recovery` as `ErrWrongCode` before checking the code when set (no recovery code consumed), throttled like a wrong code
- [x] 2.3 Tests: `Meets` over the table of Decision 4; `passkeyOnly` not called for a wrong password; a passkey-only pending sign-in offers only the passkey, refuses a correct TOTP code with `ErrWrongCode` and keeps an unused recovery code; `passkeyOnly` for a user without a passkey seals an ordinary pending sign-in; an old pending cookie without the field opens as not passkey-only

## 3. Authorization and grants (Decisions 5, 8, 9)

- [x] 3.1 `internal/oidc/authorize.go`: step 3 as in Decision 5 (policy read only when a session exists and no sign-in is forced; `HasPasskey` where a passkey is demanded); `Result.Passkey`
- [x] 3.2 `grants.go`: `grantAlive` checks `Meets(g.AMR, …)` against `PolicyFor(c.ID)`; refresh and code exchange answer `invalid_grant` when it fails **without revoking** (separate from the admission failure, which still revokes); refresh-token introspection answers inactive
- [x] 3.3 `admin.go`: `AdminSession` returns `(session, meets, err)`, `meets` from the admin grant's `amr` against the default's policy; nothing revoked; `caller` refuses when `meets` is false, `adminLogout` ignores it
- [x] 3.4 Tests (`internal/oidc`, all three databases): policy MFA with a `pwd` session and a TOTP user → `SignIn`; same user without factor → `SecondFactorNeeded`; passkey policy with `pwd otp mfa` and a passkey → `SignIn`; without passkey → `SecondFactorNeeded` with `Passkey`; `hwk mfa` and `pwd hwk mfa` → code; `hwk` → `SignIn`; `prompt=none` in each failing case → `login_required`; `max_age=0` forces sign-in before the policy is read (no settings query, counted with the GORM query callback of `login-theming`); locked client value ignored; `idp-admin` uses the default whatever the overrides; `acr_values=mfa` unchanged on a client without policy; refresh refused (grant kept) after the policy tightens and accepted again after it is relaxed, accepted for a grant with `pwd hwk mfa`; code exchange refused when the policy tightened between code and exchange; `require_passkey` on with `require_mfa` off demands a second factor; admin session reported as not meeting after the default tightens, and still found

## 4. Web (Decisions 5, 6, 7, 8)

- [x] 4.1 `internal/web`: the policy of a return target, `(policy, governed bool)` (authorize `client_id` → `PolicyBySlug`; `/admin`, `/admin/…` in the one-host layout → the default's; else not governed, no query); `login` passes it to `auth.Login` as a func
- [x] 4.2 `oidc.go`: the `Passkey` variant of the "needs a second factor" page ("CRM requires a passkey. Add a passkey in your profile.", link "Add a passkey" → `/profile/security`)
- [x] 4.3 `mfa.go`, `templates/mfa.html`: "This application requires a passkey." (or "The administration requires a passkey." for an `/admin…` return target) when passkey-only; nothing else offered; the link "Lost your passkey? Sign in to My profile with another factor" → `GET /login/mfa/cancel`, which clears the pending cookie and redirects to `/login?return=/profile/security`
- [x] 4.4 One host: `caller` answers no caller for a session that does not meet the default's policy (session kept); the `/admin/…` gate redirects to `/login?return=…` when the user has a factor that would meet it, else answers 403 with "The administration requires two-step sign-in" / "…a passkey" linking to `/profile/security`; `/profile/…` keeps `h.gate` unchanged
- [x] 4.5 `admin_policy.go`: `GET`/`PATCH /api/policy`, `GET`/`PATCH /api/clients/{id}/policy` (Decision 10); `themeTarget` renamed `settingsTarget` and shared; `optional[bool]` fields, `overridable` as `optional[[]string]` with `null` → 400; unknown fields 400; `*LockedError` → 409 `locked` with field in `adminFail`; answers with `locked` and `effective` for a client, from one `SettingsPair` read
- [x] 4.6 Tests: `web/admin_policy_test.go` (permissions: carol reads the default and is refused the patch; 404 for a user's id and for an unreadable client; 409 for a locked field; 422 for an unknown overridable name; 400 for `overridable` on a client and for `"require_mfa": "yes"`; answers of the worked rows; audit event); `web/oidc_test.go` (passkey page text and link; the trace of design Decision 5 end to end with a soft passkey, as `softkey_test.go` does); `web/mfa_test.go` (passkey-only page offers no code field; a posted code is 401; the way out clears the cookie and redirects; the default requires a passkey, alice signs in with `return=/profile/` and `/login/mfa` offers TOTP); `web/admin_test.go` admin host: sign-out after the default tightened ends the idp session and its sign-ins; `web/admin_test.go` one-host cases (401 from the API with the session kept for `/api/me`; `/admin/` redirect vs 403 page; overrides ignored); golden pages unchanged (`TestGoldenPages`)

## 5. Seed and docs (Decision 14)

- [x] 5.1 `scripts/seed/plan.go`: default `overridable = "require_mfa require_passkey"`, crm `require_passkey = true`; left alone when a policy is already stored
- [x] 5.2 `deployment/README.md`: a "Sign-in policy" bullet (what it does; set on Settings and a client's Sign-in tab or `/api/policy`; default needs `write` on the root folder; takes effect at the next sign-in and token refresh; the profile is never affected; the three ways back in of design Risks; what a passkey requirement proves and trust on first use)
- [x] 5.3 `docs/development.md`: the seeded policy (crm requires a passkey), where to see and change it

## 6. Admin app (Decision 13)

- [x] 6.1 `admin-api.ts`: `PolicyField`, `DefaultPolicy`, `ClientPolicy`, `policy(id | null)`, `patchPolicy(id | null, body)`
- [x] 6.2 `rules.ts`: `Tab` gains `'sign-in'`, `tabsOf` offers it for clients after `theming`; `object-pane.ts`: label "Sign-in", `@case ('sign-in')` inside `@if (o.kind === 'client')`
- [x] 6.3 `styles.scss`: the row grid as `.adm-rowgrid` (rows, cells, 40rem stacking) moved out of `theme-editor.ts`, which uses it unchanged in look
- [x] 6.4 `policy-editor.ts`: default scope (value toggle, "Built-in" tag for unset, "Clients may override" toggle per field, the two intro lines); client scope ("Own" toggle, value toggle, "Default" tag with the effective value, "Implied by passkey" on Require MFA, locked rows with lock icon, "Locked by the default", the kept-value line and its Clear); the confirmation before saving a requirement newly switched on for the default; the "Clients may override" text visible below 40rem; Edit/Save/Cancel, `patchOf` only changed fields, `null` for back to default, the full `overridable` list when changed; errors at the named field (409 `locked` included) or under the head; loading keyed on the client id, late answers dropped; read-only without `write`; notices "Saved the default sign-in policy." / "Saved the sign-in policy of crm."
- [x] 6.5 `settings-page.ts`: the Sign-in section above Theming
- [x] 6.7 `audit-list.ts`: `NOUN` entries `policy` ("Sign-in policy") and `theme` ("Theme"); a list of plain values in a change (`overridable`) shown as names, an empty list as "none"; tests in `audit-list.spec.ts`
- [x] 6.6 Tests: `policy-editor.spec.ts` (AdminApi stubbed: same layout in view and edit; only the changed field sent; overridable sent as the full list; built-in tag; default followed shows the effective value tagged "Default"; own on starts from the effective value; back to default sends `null`; locked row has no toggle, shows the kept value, and Clear sends `null`; the confirmation holds back the default's PATCH until confirmed; "Implied by passkey"; 409 shown at the field; read-only without `write`; changing the client id resets the edit); `rules.spec.ts` (`tabsOf` for a client: … Theming · Sign-in · Audit; a user has no Sign-in); `theme-editor.spec.ts` still passes after the grid move

## 7. Checks

- [x] 7.1 `development/dev check` passes
- [x] 7.2 `development/dev test` passes (store tests on all three databases)
- [x] 7.3 `development/dev ui-check` passes (both apps built, all `*.spec.ts`)
- [x] 7.4 `npx openspec validate sign-in-policy --strict` passes
- [ ] 7.5 Owner hand check in the browser — deferred: archived while the owner was away (2026-12-04); checked after the fact.
