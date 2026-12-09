## 1. Data

- [ ] 1.1 Migration `00003_consent` (sqlite INTEGER 0/1, postgres and mysql BOOLEAN false/true, as `send_groups`), up only: `clients.implicit_consent` NOT NULL DEFAULT false, existing rows set true; table `consents` (user_id, client_id, scope, granted_at; PK user+client; FKs ON DELETE CASCADE)
- [ ] 1.2 Store tests on all three dialects: cascade on user and client delete, upsert keeps the scope union

## 2. Backend

- [ ] 2.1 Client model and admin API: `implicit_consent` read, create (default false), update
- [ ] 2.2 Effective scopes: granted scopes minus `groups` while the client does not send groups
- [ ] 2.3 Authorize: the consent check after gate and proof, skipped for `idp-admin` and implicit clients; `prompt=consent`; `prompt=none` → `consent_required`
- [ ] 2.4 `consent.html`: band, "Signed in as … / Not you?" (to `/login` with the request as return target), scope lines, Allow and Deny; the session-bound CSRF token; the request sealed and bound to the session
- [ ] 2.5 `POST /oauth2/consent`: the authorize function with consent taken as answered; on a code, Allow stores consent + `consent.grant` (only when scopes change) in one transaction, then issues the code; Deny → `access_denied`; any other answer unchanged
- [ ] 2.6 Check at use for clients that ask: code exchange, refresh (`invalid_grant`), userinfo (401), introspection (`{"active": false}`)
- [ ] 2.7 Discovery: `prompt_values_supported` adds `consent`
- [ ] 2.8 `GET /api/me/consents`, `DELETE /api/me/consents/{client}` (client object id; revokes the user's grants of that client in the same transaction with `consent.revoke`)
- [ ] 2.9 `backend/cmd/rp` registers `dev-rp` with `implicit_consent` true; the seed's `wiki` keeps asking
- [ ] 2.10 Tests: every scenario of the deltas

## 3. Frontend

- [ ] 3.1 Admin client editor: the "Implicit consent" row in Protocol
- [ ] 3.2 Profile Security: "Applications you allowed" with "Remove access" and its confirmation; the empty state

## 4. Docs and checks

- [ ] 4.1 `docs/users/applications.md`, the admin docs on clients, CHANGELOG
- [ ] 4.2 `development/dev test`, `check`, `ui-check`
