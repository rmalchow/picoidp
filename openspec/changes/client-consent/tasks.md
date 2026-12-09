## 1. Migration

- [ ] 1.1 `backend/migrations/sqlite/00008_consent.sql` (goose, `-- +goose Up` only, header comment naming the change and design.md Decision 4): `ALTER TABLE clients ADD COLUMN implicit_consent INTEGER NOT NULL DEFAULT 0;` then `UPDATE clients SET implicit_consent = 1;`; `CREATE TABLE consents (user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE, scope TEXT NOT NULL, granted_at DATETIME NOT NULL, PRIMARY KEY (user_id, client_id))` and `CREATE INDEX consents_client ON consents (client_id)`
- [ ] 1.2 `backend/migrations/postgres/00008_consent.sql`: `ADD COLUMN IF NOT EXISTS implicit_consent BOOLEAN NOT NULL DEFAULT TRUE`, then `ALTER COLUMN implicit_consent SET DEFAULT FALSE`; the table with `UUID` columns, `TIMESTAMPTZ`, the same keys, foreign keys and index
- [ ] 1.3 `backend/migrations/mysql/00008_consent.sql`: the same two `ALTER`s (`IF NOT EXISTS`), then `CREATE TABLE IF NOT EXISTS consents` with `CHAR(36)`, `VARCHAR(255)` scope, `DATETIME(6)`, `KEY consents_client (client_id)` inline, named `CONSTRAINT consents_user_id_fk` / `consents_client_id_fk … ON DELETE CASCADE`, `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`; header comment on re-run safety (no `UPDATE`: the default is flipped instead, `backend/migrations/README.md`)
- [ ] 1.4 Migration test on all three dialects (`backend/internal/db/consent_migration_test.go`, beside `ask_every_time_migration_test.go`): a client existing before 00008 reads `implicit_consent` true, one inserted after without the column reads false; deleting a user and a client cascades to `consents`; MariaDB: running 00008 again after each of its statements ends in the same schema and the same column values; `go test ./migrations/` (file-name parity)

## 2. Directory

- [ ] 2.1 `backend/internal/directory/clients.go` and `objects.go`: `Client.ImplicitConsent bool` (column `implicit_consent`, no GORM `default` tag, always written), `ClientInput.ImplicitConsent *bool` (nil = false), the patch likewise; in the selected columns, the row mapping and the `client.update` audit map; the built-in admin client carries none
- [ ] 2.2 `backend/internal/directory/consents.go`: `Consent{UserID, ClientID, Scope []string, GrantedAt}`; `ConsentOf(tx, user, client)`; `StoreConsent(tx, actor, user, client, scopes)`: `SELECT … FOR UPDATE`, union in Go (sorted, space-separated), update only when it grew, `consent.grant` (detail: `scope` after, `added`), insert when absent with one retry of the transaction on a primary-key conflict (design.md Decision 15); `WithdrawConsent(tx, actor, user, client)` → `consent.revoke` (detail: `scope`), `ErrNotFound` when absent; `ListConsents(user)` joined with clients for name, slug, logo and `implicit_consent`. Events: actor and target the user, related object the client
- [ ] 2.3 Store tests on all three dialects: union, unchanged store records nothing and keeps `granted_at`, concurrent first stores keep the union, withdraw event findable from the client in the audit listing, cascades record no event, `client.update` records `implicit_consent`

## 3. Authorization endpoint

- [ ] 3.1 `backend/internal/oidc`: `EffectiveScopes(c, scope)`: granted scopes minus `groups` while `!c.SendGroups`; `asksConsent(c)`: `!c.ImplicitConsent && c.ID != directory.AdminClientID`; `covers(stored, effective)`
- [ ] 3.2 `backend/internal/oidc/authorize.go`: `prompt` `consent` read into `authRequest.promptConsent`; new step 6 after the admin proof (design.md Decision 3): for a client that asks, not covered or `promptConsent` → `prompt=none`: `consent_required`; otherwise a new outcome `Consent` carrying the effective scopes, the user and the sealed form value (3.3); the code becomes step 7
- [ ] 3.3 `backend/internal/kek/kek.go`: purpose `ConsentForm = "idp/consent-form"`; the sealed value (`Keyring.Seal`, one hour): canonical request as received with `idp_chosen`, session id, user id, effective scopes shown
- [ ] 3.4 `oidc.Service.Answer(ctx, sealed, sessionFor, allow bool)`: opens the seal (`ErrConsentForm` when it does not open or has expired), refuses a sealed session id other than the browser's valid session for the client (`ErrConsentForm`), then runs `Authorize` on the sealed request with the consent question answered: Allow and stored ∪ shown covers the effective scopes → `StoreConsent` and `issueCode` in one transaction; Allow and not covered → the `Consent` outcome again with the new scopes; Deny → `access_denied` on the redirect URI; any other outcome unchanged (design.md Decision 8)
- [ ] 3.5 The choice mark: the sealed request keeps `idp_chosen`; the answer judges it as `Authorize` does; the code redirect never carries it
- [ ] 3.6 `backend/internal/oidc/endpoints.go`: `prompt_values_supported` `none`, `login`, `select_account`, `consent`
- [ ] 3.7 Existing test fixtures that create clients (`internal/oidc` and `internal/web` test support) create them with `ImplicitConsent: true`, so existing tests keep their meaning; consent tests create asking clients explicitly
- [ ] 3.8 Tests (oidc): every scenario of the oidc delta; the `prompt` table of design.md Decision 6; `prompt=none` error precedence (Decision 3); a forged, truncated, expired and other-session seal; the seal cannot be replayed for another client or user

## 4. Check at use

- [ ] 4.1 `backend/internal/oidc/token.go` and `grants.go`: after the gate and the requirement, for a client that asks, the stored consent must cover the grant's effective scopes at that time: code exchange and refresh → `invalid_grant` (logged as "no consent covers the sign-in" under Refused token requests), userinfo → 401 `invalid_token`, introspection of an access or refresh token → `{"active": false}`
- [ ] 4.2 Tests: every scenario of Consent at use; implicit clients and `idp-admin` never look up `consents`

## 5. Consent page and its post

- [ ] 5.1 `backend/internal/web/templates/consent.html`: the band, the arrow (`aria-hidden`), the user's card (the 403 page's card markup), the rows in the order `profile`, `email`, `groups`, `offline_access` with icons from the existing icon set (`aria-hidden`) and visible words Name, Email, Groups, Stay signed in, accessible names "Name, username and picture", "Email", "Groups", "Stay signed in while you are away"; a visually hidden `<h1>` "Allow {client}?"; one form with `csrf`, `request`, and two buttons `name=answer value=deny|allow`, Allow the primary; no theme message
- [ ] 5.2 `backend/internal/web/static/idp.css`: the arrow, the rows, the two buttons side by side at full card width; both colour schemes and the themed accent; no inline style (CSP unchanged)
- [ ] 5.3 `backend/internal/web/oidc.go`: render the `Consent` outcome with status 200 under the client's theme and the page headers; `POST /oauth2/consent` (route in `web.go`): cross-origin check, the browser-token form token (as `/logout`), then `oidc.Answer`; `ErrConsentForm` and a token mismatch → the 403 expired-form notice; otherwise the outcome rendered exactly as `authorize` renders it (one shared function), the band and theme taken from the sealed request
- [ ] 5.4 Client band and theme for pages answering the post: the request the form carries counts as the page's authorization request (`authentication` › Client band)
- [ ] 5.5 Tests (web): every scenario of the authentication delta end to end from `/oauth2/authorize`; the two-tab case; a post with `answer` missing or unknown treated as Deny; golden pages for the consent page with all four rows, with `openid` alone, and in the dark scheme; the Content-Security-Policy equals the 403 page's

## 6. My profile

- [ ] 6.1 `backend/internal/web/me.go`: `GET /api/me/consents` (rows of asking clients only, ordered by name: `id`, `client_id`, `name`, `logo_url` when set, `scopes`, `granted_at`); `DELETE /api/me/consents/{id}`: `WithdrawConsent` and the revocation of every grant of the caller at that client in one transaction; 404 when absent or the client is implicit; sessions untouched
- [ ] 6.2 Tests: list, implicit not listed, revoke (refresh refused, session valid, next authorization asks), another user's 404, cross-site 403, unknown id 404
- [ ] 6.3 `frontend/projects/profile/src/app/me-api.ts` and `security.ts`: "Allowed apps" after "Sign-ins": logo or generic icon, name, one icon per scope except `openid` with the consent page's accessible names, the date in the browser's time zone, "Revoke" with a confirmation dialog ("Revoke {name}?", Revoke / Cancel); the empty line; the list reloaded after a revoke
- [ ] 6.4 `security.spec.ts`: rendering, empty state, confirmation cancelled changes nothing, revoke removes the entry

## 7. Admin API and app

- [ ] 7.1 `backend/internal/web/admin_objects.go` and `admin.go`: `implicit_consent` in every client answer and the object row's client fields, accepted on create (default false) and patch
- [ ] 7.2 Tests: create without the field → false; patch → true answered and recorded in `client.update`; unchanged value records nothing
- [ ] 7.3 `frontend/projects/admin/src/app/admin-api.ts`, `fields.ts` and the client editor: the fourth Protocol row "Implicit consent", one toggle, off on the create page, same place viewed and edited
- [ ] 7.4 `client-editor.spec.ts` and `attr-form.spec.ts`: the row's place and label, saving sends `{"implicit_consent": …}`

## 8. Development

- [ ] 8.1 `backend/cmd/rp/main.go` `register`: create `dev-rp` with `ImplicitConsent: true`; an existing `dev-rp` keeps its value
- [ ] 8.2 `backend/scripts/seed`: the seed's clients keep the default (they ask); `seed_test.go` asserts `wiki` asks; any end-to-end run driving a seed client through an authorization answers the consent page or uses `dev-rp`

## 9. Docs, CHANGELOG, checks

- [ ] 9.1 `docs/users/applications.md` (the switch, the default for new and existing clients, what switching an existing client to asking does to existing sign-ins), `docs/users/signing-in.md` (the consent page), `docs/users/audit-log.md` (`consent.grant`, `consent.revoke`), `docs/admin/operations.md` (migration `00008_consent`), `deployment/README.md` where it lists client fields
- [ ] 9.2 `CHANGELOG.md` under Unreleased: Added (consent page, `implicit_consent`, `prompt=consent`, `consent_required`, "Allowed apps" with Revoke, `/api/me/consents`, audit events); Upgrade notes: migration `00008_consent` sets every existing client implicit, so nothing changes on upgrade; new clients ask; switching an existing client off implicit asks its users at their next sign-in and refuses their existing refresh tokens until they allow it
- [ ] 9.3 `development/dev test` (all three dialects), `development/dev check`, `development/dev ui-check`; `npx openspec validate --all --strict`
- [ ] 9.4 Manual run in the dev stack: the seed's `wiki` asks once, `dev-rp` never; Allow, Deny, `prompt=consent`, a silent renewal, Revoke in My profile, the "Implicit consent" toggle; on a phone-width window and in the dark scheme
