## 1. Server

- [x] 1.1 `web/lang.go`: `browserLang`, `keepPick`, `hintLang`; `setPick` keeps a pick only off the default (or over a hint)
- [x] 1.2 `pageLang` and `appLang` without the user's language; `gate`, `adminGate`, `page`, `plain` call `setPick`
- [x] 1.3 `setLocale` (`PATCH /api/me`, `PATCH /api/session`) keeps the pick by the same rule
- [x] 1.4 `language` in `GET /api/me` (and the `PATCH` response) and `GET /api/session`
- [x] 1.5 Tests: the owner's cases on `/login?lang=`, `PATCH /api/me`, `PATCH /api/session`; pick over a hint; the stored language decides no page or app; `language` in both API answers

## 2. Apps

- [x] 2.1 Kit `followLanguage`; `MeApi.load` and `AdminApi.loadSession` follow `language` on the first load
- [x] 2.2 `i18n.spec.ts` in both apps: start in the API's language; a later load keeps a choice

## 3. Docs

- [x] 3.1 `docs/users/signing-in.md`, `admin-app.md`, `applications.md`
