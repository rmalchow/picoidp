## 1. Reference page

- [x] 1.1 `shared-ui/reference/index.html`: one section per stylesheet (tokens, base, forms, lists, menu, tabs), fixed data, no script
- [x] 1.2 The page shows no top bar and no `idp-*` component; those move with their own changes (design Decision 7)

## 2. Screenshot tool

- [x] 2.1 `development/reference-shots/Dockerfile`: Playwright's Python image at 1.66.0, pinned in one place
- [x] 2.2 `development/reference-shots/shots.py`: six captures (light and dark, 320, 768, 1280 px), byte comparison with `development/reference-shots/baseline/`, `--update-baseline` flag
- [x] 2.3 `.gitignore`: `development/reference-shots/out/`
- [x] 2.4 `development/dev`: `ui-check` builds the image when missing, runs the tool after `check.sh`, accepts `--update-baseline`; usage text updated

## 3. Baseline

- [x] 3.1 Baseline of the reference page generated with `development/dev ui-check --update-baseline`, committed
- [ ] 3.2 OPEN: baseline of the apps (profile, admin) and the sign-in pages. Needs the local stack (`development/dev up`), which could not run in the environment of this change. Add the pages to the tool's list and regenerate when the stack is available.

## 4. Verify

- [x] 4.1 One `development/dev ui-check` run passes (the only test run of this change besides the baseline generation)
- [ ] 4.2 `npx openspec validate --all --strict` passes
