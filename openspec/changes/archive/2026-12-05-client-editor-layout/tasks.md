Paths are under `frontend/projects/admin/src/app/` unless written out. UI only: no backend, API or
schema change.

## 1. Attribute form (design Decisions 1, 2, 3)

- [x] 1.1 `attr-form.ts` `Field`: add `headed?: boolean` (named by the heading of the group it opens: no `.adm-label`, not split); a multi option's `hide` becomes `off?: (form) => string | null` (the reason it cannot be chosen)
- [x] 1.2 `attr-form.ts` template: a `headed` field draws no label and its cell is not `split`; the multi in both modes draws every option, an option whose `off` gives a reason as a `[disabled]="true"` toggle with the reason as the box's `title` and in the toggle's `[label]` (`o.label + ': ' + reason`, its accessible name), others as today (`readonly` while reading, enabled while editing)
- [x] 1.3 `attr-form.ts` styles: `.adm-checks` a wrapping row (`flex-direction: row; flex-wrap: wrap; gap: var(--space-2) var(--space-5)`); update the comment

## 2. Client fields (Decisions 1, 3)

- [x] 2.1 `fields.ts` `GRANTS`: `client_credentials` with `off` "Confidential clients only" on a public client; add Device flow (`urn:ietf:params:oauth:grant-type:device_code`) with `off` "Not supported by this idp"
- [x] 2.2 `fields.ts` `CLIENT_PROTOCOL`: `grant_types` with `group: 'Grant types'`, `wide: true`, `headed: true`; `send_groups` with `group: 'Protocol'`

## 3. Tests (test policy of 2026-12-05; no new tests)

- [x] 3.1 `attr-form.spec.ts`, the client-grouping test: heading list Identity, URLs, Grant types, Protocol, Lifetimes; the first-label list skips the headed group (no `.adm-label` there) and reads Client id, Launch URL, Groups claim, Access token (s); the Groups claim `cell()` finder reads `.adm-label` with `?.` (it passes the label-less grant-types cell first)

## 4. Docs

- [x] 4.1 `docs/users/applications.md`: the grouping sentence names Identity, URLs, Grant types, Protocol, Lifetimes; the grant types table moves from "### Protocol" into a new "### Grant types" section before it; under the grant types table one sentence that Device flow is shown always disabled, the device authorization grant not being supported; a public client shows `client_credentials` disabled

## 5. Checks

- [x] 5.1 `npx openspec validate client-editor-layout --strict` passes
- [x] 5.2 `development/dev ui-check`: not run in this change (owner's no-test mode of 2026-12-05); covered by the combined run at the end of the series
- [ ] 5.3 Owner hand check on the dev stack: a confidential and a public client's Attributes, reading and editing (one row, nothing moves, Device flow disabled with its tooltip) — deferred: archived before this check (2026-12-05)
