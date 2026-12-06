Paths are under `frontend/projects/` unless written out. UI only.

## 1. Access section

- [x] 1.1 `admin/src/app/access.ts`: the object itself shown as its chip with a "this <kind>" pill (Outgoing principal, Incoming and Check target); no "via" label
- [x] 1.2 `admin/src/app/grant-row.ts`: object fixed as a chip on its side from the start, picker in the other column, × to pick again
- [x] 1.3 `admin/src/app/grant-row.ts`: `problem()` gates Grant (both sides, principal kind, grantable permissions, recursion only on a folder) with a hint
- [x] 1.4 Unit tests for the grant row's validation; `development/dev ui-check` passes
