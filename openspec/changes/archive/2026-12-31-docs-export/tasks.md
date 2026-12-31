## 1. Export

- [x] 1.1 `backend/internal/docs/export.go`: `Export(dst string, site fs.FS) error`
- [x] 1.2 `backend/cmd/idp/main.go`: the `docs` branch next to `version`, before the configuration is loaded

## 2. Tests

- [x] 2.1 `backend/internal/docs/export_test.go`: files and bytes, created folder, refusal, missing build
- [x] 2.2 `backend/cmd/idp/main_test.go`: usage errors exit 2; export runs with an empty environment

## 3. Verification

- [x] 3.1 `npx openspec validate docs-export --strict`
- [x] 3.2 `go test ./...` in `backend/`
- [x] 3.3 the binary built with the site: export into a new folder, `cmp` the files with `/docs/` from a running server

## 4. Land

- [x] 4.1 Sync the delta into `openspec/specs/platform/spec.md` and archive the change
