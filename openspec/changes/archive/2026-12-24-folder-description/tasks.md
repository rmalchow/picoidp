## 1. Backend directory model

- [x] 1.1 Add `Description` and `DescriptionKey` to `Folder` in `internal/directory/model.go`
- [x] 1.2 Write them in `folderObject` and read them in `objectRow.folder()` (`internal/directory/objects.go`)
- [x] 1.3 Add `FolderPatch{Name, Description *string}`; make `UpdateFolder` take it, as `UpdateGroup` takes `GroupPatch`, recording only the changed fields as `setChange` does
- [x] 1.4 Add `CreateFolderWithDescription`; `CreateFolder` delegates with ""; `newFolder` validates the description with `validateLong` and sets `DescriptionKey = db.Key(description)`
- [x] 1.5 Audit detail: `folder.create` records the description; `folder.update` records changed fields, as `group.update` does

## 2. Admin API

- [x] 2.1 `folderIn` in `internal/web/admin_objects.go` gains `Description *string`; the create path passes it to `CreateFolderWithDescription`, the patch path to `UpdateFolder`
- [x] 2.2 The folder JSON carries `description` (empty when unset): `internal/web/admin.go` `objectsOf` emits it for folders as for groups
- [x] 2.3 Confirm `search.go` lists a folder's description and `q` matches it through `description_key`

## 3. Backend tests

- [x] 3.1 `internal/directory` tests: create with a description, patch it, a 1025-character value refused, the root folder described, the audit detail
- [x] 3.2 `internal/web` tests: folder create and patch with `description`, folder JSON, search by a folder's description

## 4. Admin app

- [x] 4.1 `admin-api.ts`: folder type gets `description`
- [x] 4.2 `object-attributes.ts`: the folder section gets a description textarea, as the group section has
- [x] 4.3 `create-page.ts`: the folder create form gets the description field, after the name
- [x] 4.4 `object-chip.ts`: folder and group chips show the description, or `<em>no description</em>` when empty (translated)
- [x] 4.5 `i18n/*/app/admin.json`: `admin.common.no_description` in all seven languages; regenerate with `npx pico-uikit-i18n --root ..`

## 5. Verification

- [x] 5.1 `npx openspec validate --strict` passes for `folder-description`
- [x] 5.2 `npx tsc --noEmit -p projects/admin/tsconfig.app.json` passes; the dev log is clean
- [x] 5.3 In Chrome: a folder's details show and save a description; the chip shows it; a folder without one shows "no description" in italics
- [x] 5.4 `development/dev test` and `development/dev check` run once at the end

## 6. Close

- [ ] 6.1 Sync the deltas into `openspec/specs/` and archive the change
