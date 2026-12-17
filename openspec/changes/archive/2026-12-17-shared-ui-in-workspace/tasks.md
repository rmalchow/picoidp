## 1. Move

- [x] 1.1 `git mv` the tracked `shared-ui/` files to `frontend/shared-ui/`, plain `mv` for the untracked ones; no `shared-ui/` left at the root
- [x] 1.2 `frontend/tsconfig.json` aliases, `frontend/angular.json` styles, `frontend/package.json` i18n script
- [x] 1.3 `frontend/scripts/` (check.sh, check-css, check-shared-ui, sync-shared-css, the generator's root `../../..`), `backend/scripts/check.sh`
- [x] 1.4 `deploy/Dockerfile` (separate copy removed), `deploy/Dockerfile.dockerignore`, `development/reference-shots/shots.py`
- [x] 1.5 Docs and comments that name the repository path: AGENTS.md, i18n/README.md, docs/development.md, docs/brand, docs/proposals/shared-ui

## 2. Test runner

- [x] 2.1 Check the unit-test configuration: `frontend/vitest-base.config.mts` and the spec tsconfigs inherit the root paths
- [x] 2.2 Unit tests of both apps pass: profile 55 of 55, admin 262 of 262 (`development/dev ui-check`)

## 3. Verify

- [x] 3.1 `frontend/scripts/sync-shared-css.mjs --check` and the i18n, CSS and boundary checks pass
- [x] 3.2 `development/dev ui-check` passes
- [x] 3.3 `https://www.test.acmealias.org/profile/` answers 200 with `curl -sk`
- [x] 3.4 `npx openspec validate --all --strict` passes
