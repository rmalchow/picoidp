## Why

Follow-up to `client-editor-layout` (owner, 2026-12-05). A client's Attributes tab showed two bands,
**Grant types** (the grant-type toggles in a row under the heading, no label) and **Protocol** (Groups
claim, label left, controls right). The owner wants one band, laid out one way:

```
PROTOCOL
Grant types     (● ) authorization_code  (● ) refresh_token  ( ●) client_credentials  ( ) Device flow
Groups claim    (● ) Send  [ Name                                                                  ▾]
```

## What Changes

- `frontend/projects/admin/src/app/fields.ts`: the Protocol group opens at `grant_types`, which loses its
  own group and `headed`; it renders as a split row (label column, as Groups claim) like every multi field.
- `frontend/projects/admin/src/app/attr-form.ts`: the `headed` field option had no other user and is
  removed with its template branches. The toggle row is inset by one box's padding so its first switch
  lines up with the Send switch below it; it still wraps only on narrow screens, the same in both modes.
- `docs/users/applications.md`: grant types and groups claim under one "Protocol" section.
- `attr-form.spec.ts`: the existing grouping test follows the new headings (no new tests).

UI only: no backend, API or data change. Other attr-form users are untouched (`grant_types` is the only
multi field; the label column is the existing `.split` grid).

## Capabilities

### Modified Capabilities

- `admin-ui`: **Client editor** groups the settings under Identity, URLs, Protocol and Lifetimes; Protocol
  holds the grant types and groups claim rows, each labelled beside its controls.
