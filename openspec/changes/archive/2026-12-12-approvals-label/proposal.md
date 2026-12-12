## Why

The sidebar entry "Pending approvals" wrapped onto two lines beside its number (owner's screenshot). The number
already says that something is pending.

## What Changes

- The sidebar entry reads "Approvals"; the page keeps its title "Pending approvals".

## Capabilities

### Modified Capabilities

- `admin-ui`: Directory browser, Pending approvals (the entry's label).

## Impact

`admin/src/app/sidebar.ts` and its spec; docs/users/admin-app.md.
