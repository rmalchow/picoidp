## 1. Folder

- [x] 1.1 `git mv docs/users docs/public`
- [x] 1.2 `docs/site/astro.config.mjs`: the build's folder and the dev server's `fs.allow` entry, and the comments that name the folder
- [x] 1.3 `docs/site/check.mjs`: the comments that name the folder
- [x] 1.4 `README.md` and `docs/development.md`: every reference to `docs/users`

## 2. Cache and memory

- [x] 2.1 `backend/internal/docs/docs.go`: every non-hashed response carries `public, max-age=900`; the hashed branch is unchanged
- [x] 2.2 `backend/internal/docs/docs_test.go`: the expected headers for the overview, pages, the not-found page and the hashed asset

## 3. Verification

- [x] 3.1 `npx openspec validate docs-public-cache --strict`
- [x] 3.2 `go test ./internal/docs/...` in `backend/`
- [x] 3.3 `astro build` in `docs/site` (the site builds and its check passes with the folder at `docs/public`)

## 4. Land

- [x] 4.1 Sync the delta into `openspec/specs/platform/spec.md` and archive the change
