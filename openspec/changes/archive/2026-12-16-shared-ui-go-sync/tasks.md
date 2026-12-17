## 1. Copy and script

- [x] 1.1 `frontend/scripts/sync-shared-css.mjs`: copy `shared-ui/styles/` into `backend/internal/web/static/shared/`; `--check` exits 1 on a missing, extra or changed file
- [x] 1.2 Run the script once to create the copy (six files, same names)

## 2. Wiring

- [x] 2.1 `frontend/scripts/check.sh` runs `node scripts/sync-shared-css.mjs --check` after the fonts check
- [x] 2.2 `backend/internal/web/web.go`: `//go:embed static/shared` into `sharedStyles`

## 3. Verify

- [x] 3.1 `node scripts/sync-shared-css.mjs --check` exits 0 once (no other test run)
- [x] 3.2 `npx openspec validate --all --strict` passes

## 4. Archive

- [x] 4.1 Delta synced into `openspec/specs/shared-ui/spec.md`
- [x] 4.2 Change moved to `openspec/changes/archive/2026-12-16-shared-ui-go-sync/`
