## Why

Every client carries four optional token lifetimes (`access_token_ttl`, `online_ttl`,
`offline_idle_ttl`, `offline_max_ttl`), each with bounds, a relation check (offline maximum not below
offline idle), an audit entry, an admin API field and a form field. No deployed client sets any of them
(the owner checked, 2026-12-13): every client uses the provider's defaults. Four knobs per client that
nobody turns are code to keep correct for nothing.

## What Changes

- The four lifetimes become fixed for every client: access and ID tokens 5 minutes; a sign-in without
  `offline_access` 8 hours at most; one with `offline_access` 30 days after the last use, 90 days at most.
  These were already the defaults, so no client's tokens change.
- **BREAKING** (admin API): client objects lose the four fields; a write naming one is refused as an
  unknown field.
- Migration 00016 drops the four columns in all three dialects.
- The admin app's client editor loses its Lifetimes group.

## Capabilities

### Modified Capabilities

- `oidc`: "Client settings" (no lifetimes), "Token format" (5 minutes, always).
- `admin-api`: the "Search" scenario no longer names token lifetimes.
- `admin-ui`: "Client editor" loses the Lifetimes group (on top of logo-catalogue-frontend's text).

## Impact

`backend/internal/directory/{clients,objects}.go`, `backend/internal/oidc/{oidc,grants,token}.go`,
`backend/internal/web/{admin,admin_objects}.go`, `backend/migrations/*/00016_client_lifetimes.sql`; the
admin app's `fields.ts`, `attr-form.ts` (its `seconds` field type, used only here), `admin-api.ts`;
texts in seven languages; `docs/users/applications.md` and three more docs.
