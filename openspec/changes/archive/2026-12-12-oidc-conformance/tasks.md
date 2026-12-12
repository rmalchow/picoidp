## 1. Store and directory

- [x] 1.1 Migration `00014_require_pkce.sql` in `backend/migrations/{sqlite,postgres,mysql}`: `clients.require_pkce` boolean, not null, default true (MariaDB `ADD COLUMN IF NOT EXISTS`); migration test in `backend/internal/db` (existing client true after 00014, false round-trips, MariaDB/PostgreSQL rerun idempotent)
- [x] 1.2 `directory`: `Client.RequirePKCE`, `ClientInput.RequirePKCE` (nil: true), `ClientPatch.RequirePKCE`; loaders and row; `validateClient` refuses false on a public client naming `require_pkce`; create/update audit attributes; directory tests

## 2. Provider

- [x] 2.1 `oidc/authorize.go`: a missing `code_challenge` refused only when the client requires PKCE; a given challenge or method checked as today; the built-in admin client requires PKCE
- [x] 2.2 `oidc/token.go`: a code without a challenge exchanged only without `code_verifier` and while the client does not require PKCE
- [x] 2.3 `directory.Requirement.Preferred` and `PreferMFA()` (in place of `WithMFA()` for requests); `oidc.authorize` and `web.requirementOf` use it; `signInStep` lets a session go on under a preferred-only second factor when its user holds no factor of its methods
- [x] 2.4 `auth.plan`: under a preferred-only second factor, a user holding no factor of its methods is planned as if none were required
- [x] 2.5 Tests: PKCE off/on, challenge still checked, exchange table (design.md Decision 2), `acr_values` table (design.md Decision 4)

## 3. Pages and admin API

- [x] 3.1 `POST /oauth2/authorize` outside `CrossOriginProtection`: 303 to the GET with the body's parameters; test with `Sec-Fetch-Site: cross-site` and a session
- [x] 3.2 RP-initiated logout naming nothing: the confirmation "Sign out of {wordmark}?" with the line about every application, ending every session of the browser; target `/login?noresume=1&signedout=1`; the sign-in page's notice for `signedout=1`; tests
- [x] 3.3 Admin API: `require_pkce` in client answers, create and patch; test
- [x] 3.4 i18n: `msg.sign_out_all`, `msg.signed_out` (sign-in), `field.pkce`, `field.require_pkce`, `field.pkce_hint`, `field.pkce_public` (admin), English and German; `npm run i18n`

## 4. Admin app

- [x] 4.1 `fields.ts`: the "Require PKCE" row in Protocol, forced on for a public client; `admin-api.ts` type; client editor spec

## 5. Docs and conformance

- [x] 5.1 `docs/users/applications.md` (the toggle), `docs/admin/security.md` (what switching it off loses), `CHANGELOG.md` Unreleased
- [x] 5.2 `compliance/provision.py`: conformance clients with `require_pkce: false`; `compliance/README.md` known gaps updated after the run
- [x] 5.3 Conformance run (Basic, Config, RP-initiated logout): no FAILED module caused by PicoIDP
- [x] 5.4 `development/dev test`, `check`, `ui-check`
