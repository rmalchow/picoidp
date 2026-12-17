## 1. Change

- [x] 1.1 `openspec/changes/i18n-shared-generator/` with proposal, design, this delta and tasks
- [x] 1.2 design.md: the rejected alternatives (copy, kit catalogue moved, boundary scope extended, generated headers rewritten)

## 2. Move

- [x] 2.1 `frontend/scripts/i18n.mjs` moved (plain `mv`) to `shared-ui/i18n/i18n.mjs`; the root stays two folders up (`../..`), the usage comments name the new path
- [x] 2.2 `frontend/scripts/check.sh` runs `node ../shared-ui/i18n/i18n.mjs --check`
- [x] 2.3 `frontend/package.json` script `i18n` runs `node ../shared-ui/i18n/i18n.mjs`
- [x] 2.4 The paths in `i18n/README.md`, `AGENTS.md` and `docs/development.md` name the new place
- [x] 2.5 The generator's comment that named the product-prefixed word `idp-chip` is reworded, so the boundary check finds no violation in the moved file
- [x] 2.6 The generated files are unchanged: `node ../shared-ui/i18n/i18n.mjs --check` exits 0 (run once)

## 3. Verify

- [x] 3.1 `npx openspec validate --all --strict` passes
- [x] 3.2 `node frontend/scripts/check-shared-ui.mjs --baseline frontend/scripts/shared-ui-boundary.baseline.json` passes (run once; the baseline is unchanged)
- [ ] 3.3 Owner: `development/dev ui-check` and `development/dev check` run once at the end (not run here)
