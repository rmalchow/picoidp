Paths are relative to the repository root.

## 1. Server (proposal: What Changes)

- [x] 1.1 `backend/internal/web/web.go`: on the admin host's mux (`m.Admin`), `GET /docs` and `GET /docs/{path...}` answered by a redirect; no other `/docs` route there
- [x] 1.2 `backend/internal/web/adminhost.go`: the handler, 302 to `h.baseURL` + the escaped path, the query kept when there is one (`baseURL` is the issuer, scheme and host, without a path)
- [x] 1.3 `backend/internal/web/admin_test.go`: the admin host's `/docs/` expects 302 and the base host's `/docs/` as `Location`; add `/docs` and a query

## 2. Apps (proposal: What Changes)

- [x] 2.1 `frontend/projects/admin/src/app/app.ts` and `frontend/projects/profile/src/app/app.ts`: `<kit-footer>` gets `docsHref="/docs/"` and a `docsLabel`, the label translated as the other footer texts are (the key `footer.docs` of the kit's catalogue)

## 3. Verify

- [x] 3.1 `go test -count=1 ./internal/web/` in `backend/`
- [x] 3.2 The admin and profile apps build (`ng build`); both bundles carry `docsHref` `/docs/`. Not seen in a browser; no unit test covers the footer, so `ng test` was not run
- [x] 3.3 `npx openspec validate docs-admin-redirect --strict`
- [x] 3.4 Archive: sync the deltas into `openspec/specs/platform/spec.md` and `openspec/specs/admin-ui/spec.md`
