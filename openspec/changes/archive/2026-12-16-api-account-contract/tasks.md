## 1. Backend

- [x] 1.1 `web/me.go`: `patchMe` accepts `language` and the alias `locale`; `setLocale` becomes `setLanguage(…, field)`
- [x] 1.2 `web/admin_objects.go`: the admin session call passes `locale` as its field name
- [x] 1.3 `web/theme.go`: `brandOut` gains `accent` and `background_url`, read from the merged default theme

## 2. Tests

- [x] 2.1 `web/account_contract_test.go`: the core set of `GET /api/me`; brand with and without a background image, with a preset; PATCH with `language`, with `locale`, with both; refusals naming the field sent

## 3. Frontend

- [x] 3.1 `kit/src/lang-menu.ts`: `{language}` to `/api/me`, `{locale}` elsewhere
- [x] 3.2 `profile/src/app/i18n.spec.ts`: the expected body is `{language}`

## 4. Verification and archive

- [x] 4.1 `go test ./...` from `backend/` (SQLite; Postgres and MariaDB skipped without their URLs)
- [x] 4.2 `ng test profile` and `ng test admin` from `frontend/`
- [x] 4.3 `openspec validate api-account-contract --strict`
- [x] 4.4 Sync the specs, archive to `openspec/changes/archive/2026-12-16-api-account-contract/`
