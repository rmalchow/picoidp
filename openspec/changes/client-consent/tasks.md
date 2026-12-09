## 1. Data

- [ ] 1.1 Migration `00003_consent` (sqlite, postgres, mysql): `clients.implicit_consent` NOT NULL DEFAULT 0, existing rows set to 1; table `consents` (user_id, client_id, scope, granted_at; PK user+client; FKs cascade); down migration
- [ ] 1.2 Store tests on all three dialects: cascade on user and client delete, upsert keeps the scope union

## 2. Backend

- [ ] 2.1 Client model and admin API: `implicit_consent` read, create (default false), update; validation unchanged otherwise
- [ ] 2.2 Authorize: the consent check after the gate and the proof, skipped for `idp-admin` and implicit clients; `prompt=consent`; `prompt=none` → `consent_required`
- [ ] 2.3 `consent.html`: band, "Signed in as … / Not you?", scope lines (design.md Decision 2), Allow and Deny; CSRF; no framing
- [ ] 2.4 `POST /oauth2/consent`: re-run the whole authorize check, then Allow (store, then `consent.grant` and the code in one transaction) or Deny (`access_denied`)
- [ ] 2.5 Discovery: `prompt_values_supported` adds `consent`
- [ ] 2.6 `GET /api/me/consents`, `DELETE /api/me/consents/{client}` (revokes the user's grants of that client in the same transaction, `consent.revoke`)
- [ ] 2.7 Tests: every scenario of the deltas, including more scopes asking again, Deny storing nothing, and withdrawal revoking refresh

## 3. Frontend

- [ ] 3.1 Admin client editor: the "Implicit consent" row in Protocol
- [ ] 3.2 Profile Security: "Applications you allowed" with "Remove access" and its confirmation; the empty state

## 4. Docs and checks

- [ ] 4.1 `docs/users/applications.md`, the admin docs on clients, CHANGELOG
- [ ] 4.2 `development/dev test`, `check`, `ui-check`
