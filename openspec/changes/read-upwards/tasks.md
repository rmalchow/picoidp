Precondition: `flat-groups` is implemented and archived (its admin-ui "Directory browser" and "Object editing" text is this change's base). `admin-ux` comes after this change.

## 1. Access control (design Decisions 2, 3)

- [x] 1.1 `backend/internal/access/check.go` `holds`: for `p == Read` and not `recursiveOnly`, the target condition `(target_path LIKE <path>% OR (inherit AND target_path IN <ancestors>))` (root: `target_path LIKE <path>%` alone); comment: why the prefix test covers "the object itself or anything below" and needs no escaping
- [x] 1.2 `check.go` `Effective`: after the existing chunked query, collect the requested paths still lacking `read`; if any, one `SELECT DISTINCT target_path FROM acl_entries WHERE principal_id IN ?`, build the set of strict prefixes (`prefixes`), add `read` to each collected path in it; no query when nothing lacks `read`
- [x] 1.3 Package comment of `access` and the `Effective`/`Can` doc comments: `read` extends to the folders above a readable object, nothing else does
- [x] 1.4 Store tests in `access/store_test.go` (`dbtest.Each`, all three dialects), fixture `/ › staff › {engineering › qa, sales}` with a user and a group in each, `dora` holding only a non-recursive `members` on the group `eng-admins` in `staff/engineering`:
  - `Can(read)` true on `eng-admins`, `staff/engineering`, `staff`, `/`; false on `staff/sales`, `staff/engineering/qa`, the users of `staff/engineering`, the group beside `eng-admins`
  - `Can` of every other permission on `staff` and `/` false
  - **folder contents stay filtered**: `Effective` over the children of `/`, `staff` and `staff/engineering` gives `read` exactly on `staff`, `engineering` and `eng-admins`
  - consistency: for dora, a recursive delegate, an administrator (`admin` on `/` recursively) and a user without entries, `Effective` over every object of the fixture equals `Can(read)` per object; the fixture also holds an entry whose principal is the root folder (everybody) and one whose target is a client
  - revoking dora's entry removes `read` on `staff` and `/` at once; moving `eng-admins` to `staff/sales` makes `staff/sales` readable and `staff/engineering` not
  - `CanRecursively(read, staff)` false for dora; `Roots(dora)` is `[eng-admins]`; `Entries(staff)` and `EntriesFor(dora, staff)` are empty

## 2. Admin API (Decisions 4, 5, 6)

- [x] 2.1 `backend/internal/web/admin_objects.go` `adminSession`: each root carries `path` (the folders above it, from the root down, named in one `folderNames` call over all roots), the shape `objectAnswer` uses; a root that is the root folder carries `"path": []`, never `null` or absent
- [x] 2.2 `web/admin_acl.go` `effective`: `read_from_below` = `read` in the permissions and no entry listed (every listed entry gives `read`, since every permission's closure contains it; no new export from `access`)
- [x] 2.3 `web/admin.go`: comments that say "readable folders above" say "folders above" where the value is now always complete; no logic change in `target`, `readable`, `objectAnswer`
- [x] 2.4 Handler tests in `web/admin_test.go`: update carol's expectations (the root folder now 200 for her; alice's and `eng`'s `path` complete); a delegate lists `/` and `staff` and gets only the way down, each with `read`; `PATCH` of a folder above → 403; `/api/session` roots carry `path`; `effective?user=` on a folder above → `["read"]`, no entries, `read_from_below: true`, and `false` where an entry gives `read`; a grant on the delegated folder naming the folder above as principal → 201; a client writer holding only `write` on a client adds the root folder to its principals → 200; the audit of a folder above lists its own events and not a sibling's

## 3. Admin app (Decision 7)

- [x] 3.1 `frontend/projects/admin/src/app/admin-api.ts`: `path?: Ref[]` on session roots, `read_from_below: boolean` on `Effective`
- [x] 3.2 `tree-store.ts`: `top` signal, the root folder as a `DirObject` (`roots[0].path[0]` or the root itself when it is the root folder; loaded with `GET /api/objects/{id}`), cleared without roots; on load expand along the path of each root; `reveal` from `path[0]`; `changed` reloads `top` when the root folder itself changed
- [x] 3.3 `app.ts` and `picker.ts`: render `[top]` instead of `roots()`; class comment of `TreeStore` updated; comments saying "the readable folders above" in `admin-api.ts`, `object-pane.ts` and `client-editor.ts` say "the folders above"
- [x] 3.4 `access.ts` "Check a user": after the entries, when `read_from_below`, "read — because <user> holds access to objects inside this folder"
- [x] 3.5 Vitest: `tree-store.spec.ts` (top from the first root's path, from a root that is the root folder, reveal from the root, reveal of the root folder itself: nothing expanded, the top selected); the "Check a user" wording

## 4. Docs

- [ ] 4.1 `deployment/README.md` admin API paragraph: "an object the caller cannot read is answered 404" plus "whoever can read an object can also read the folders above it (their attributes, not their other contents)"
- [ ] 4.2 `deployment/README.md` delegation advice: `acl` on a folder lets the holder grant to the folders above it, and `write` on a client lets the holder admit them (the root folder admits everybody)
- [ ] 4.3 Upgrade note (`deployment/README.md`): no migration; users can now read the folders above what they can read

## 5. Verification

- [ ] 5.1 `development/dev check` passes
- [ ] 5.2 `development/dev test` passes on sqlite, postgres and mysql
- [ ] 5.3 `development/dev ui-check` passes
- [ ] 5.4 `npx openspec validate read-upwards --strict` passes
- [ ] 5.5 Dev stack by hand as bob (`development/dev seed` if `admin-ux` has landed its seed, otherwise the grants of design Context by hand): the tree shows `/ › staff › engineering` and nothing else; `staff` opens with `read` and no actions; its listing shows `engineering` only; "Check a user" on `staff` for bob explains read from below
