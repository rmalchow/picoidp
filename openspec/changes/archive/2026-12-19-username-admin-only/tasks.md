## 1. Backend

- [x] 1.1 `backend/internal/access/check.go`: `CanUpdateUser` requires `Admin` on the user when `p.Username != nil`, after the email check and before the write check
- [x] 1.2 `backend/internal/web/me.go`: `profileOf` appends `username` to `Editable` only for a caller holding `admin` on themselves (or not at all)
- [x] 1.3 `backend/internal/access` and `backend/internal/web` tests: a `write`-only user cannot change their own username; an admin can; `GET /api/me` lists neither the username nor the email for a `write`-only user

## 2. Admin app

- [x] 2.1 `frontend/projects/admin/src/app/objects/object-attributes.ts`: a user's username is an input in edit mode only with `can(obj, 'admin')`, otherwise text

## 3. Verify

- [x] 3.1 `npx openspec validate username-admin-only --strict`
- [x] 3.2 `cd backend && go test ./internal/access/... ./internal/web/...` once at the end
- [x] 3.3 `npx ng build admin` and `npx ng build profile`

## 4. Sync and archive

- [ ] 4.1 `npx openspec archive username-admin-only` (updates `specs/profile`, `specs/access-control`, `specs/admin-ui`)
