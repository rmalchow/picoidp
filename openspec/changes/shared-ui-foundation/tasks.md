## 1. Files and wiring

- [x] 1.1 `git mv` the six kit stylesheets to `shared-ui/styles/`
- [x] 1.2 `shared-ui/angular/index.ts` with `SHARED_UI_VERSION`; `@shared-ui` aliases in `frontend/tsconfig.json`
- [x] 1.3 `frontend/projects/kit/src/index.ts` re-exports the constant
- [x] 1.4 `frontend/angular.json`: both apps' build configurations list the moved stylesheets
- [x] 1.5 `frontend/scripts/check-css.mjs` reads `shared-ui/styles/tokens.css`
- [x] 1.6 `shared-ui/reference/index.html` skeleton

## 2. Image

- [x] 2.1 `deploy/Dockerfile.dockerignore` admits `shared-ui/`
- [x] 2.2 `deploy/Dockerfile` copies `shared-ui/` into `/src/shared-ui` before `COPY frontend/ ./` in `uibuild`

## 3. Boundary check

- [x] 3.1 `frontend/scripts/check-shared-ui.mjs`: relative-import escape and picoidp names
- [x] 3.2 `frontend/scripts/check-shared-ui.test.mjs`: passes on the folder, fails on a bad fixture
- [x] 3.3 `frontend/scripts/check.sh` runs the check and its test

## 4. Verify

- [x] 4.1 `ng build profile` and `ng build admin` pass
- [x] 4.2 `ng test profile` and `ng test admin` pass
- [x] 4.3 `frontend/scripts/check.sh` passes up to the docs site; the docs step fails on root-owned `docs/site/node_modules` (environment, not this change, not run here)
- [x] 4.4 The `uibuild` stage builds in Docker from the checkout
- [x] 4.5 `npx openspec validate --strict` passes
