Paths are under `frontend/projects/admin/src/app/` unless written out. UI only.

## 1. Implementation

- [x] 1.1 `fields.ts` `CLIENT_PROTOCOL`: `grant_types` opens `group: 'Protocol'` (no `wide`, no `headed`); `send_groups` loses its `group`
- [x] 1.2 `attr-form.ts`: remove `Field.headed` and its template branches (no other user); `.adm-checks` inset by `--space-3` so the first grant-type switch lines up with the Groups claim switch
- [x] 1.3 `attr-form.spec.ts`, the existing client-grouping test: headings Identity, URLs, Protocol, Lifetimes; first labels Client id, Launch URL, Grant types, Access token (s) (no new tests)
- [x] 1.4 `docs/users/applications.md`: grouping sentence and one Protocol section holding grant types and groups claim

## 2. Checks

- [x] 2.1 `npx openspec validate client-protocol-band --strict` passes
- [x] 2.2 `development/dev ui-check`: not run (owner's no-test mode of 2026-12-05)
- [ ] 2.3 Owner hand check on the dev stack: a client's Attributes, reading and editing (one Protocol band, both labels in one column, toggles in one row, nothing moves) — deferred: archived before this check (2026-12-05)
