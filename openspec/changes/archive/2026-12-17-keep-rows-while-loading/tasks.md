## 1. Paging

- [x] 1.1 `Paging.load()` keeps the rows, total and cursor until the answer; `go()` clears them only on a failed load
- [x] 1.2 `paging.spec.ts`: rows kept during a load and replaced after it; a failed load clears them and reports the error

## 2. Busy card

- [x] 2.1 the paged cards in the admin app: `aria-busy` on the card while `paging.loading()` (audit list, object list, folder children, client principals, relations, both approvals queues)
- [x] 2.2 the scrim (`.kit-scrim`, its CSS and its markup) is dropped: the owner decided the replaced rows are feedback enough

## 3. Verify and archive

- [x] 3.1 `ng test admin` passes (262 of 262), `ng build admin` passes, `openspec validate --all --strict` passes
- [x] 3.2 spec delta synced into `openspec/specs/admin-ui/spec.md`; change archived
