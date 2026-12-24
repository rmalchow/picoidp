## 1. Catalogues and generation
- [x] 1.1 Point `i18n/config.json` at `frontend/src/i18n/` for the kit and languages modules; remove the idp-shared paths
- [x] 1.2 Add the kit keys the shells need (skip link, language list label) to `i18n/en/kit.json` and the other languages
- [x] 1.3 Add the app keys for each converted component to `i18n/en/app/admin.json` and `profile.json`, with a translation in every language
- [x] 1.4 Run `npx pico-uikit-i18n` and then `--check`; both exit 0

## 2. Runtime
- [x] 2.1 `frontend/src/i18n/`: the current language signal and the plural lookup, shared by both apps
- [x] 2.2 Per app: `i18n/messages.ts` with `t()` for the app's keys, loading the language's module on demand
- [x] 2.3 Shells: read `language` from `GET /api/session` (admin) and `GET /api/me` (profile); the language menu lists the offered languages and saves the choice with `PATCH`

## 3. Components
- [x] 3.1 Admin shell and the 9 `tools/` components: `TEXTS` removed, every text a key
- [x] 3.2 Admin `objects/` components: `TEXT` tables removed, every text a key
- [x] 3.3 Profile shell, `apps.ts`, the groups, profile, security and widget components, `api-error.ts`: every text a key

## 4. Verification
- [x] 4.1 `npx pico-uikit-i18n --check` exits 0; `i18n/allow.txt` lists only brand names and example codes
- [x] 4.2 `cd frontend && npx ng build admin && npx ng build profile` succeed
- [x] 4.3 `cd backend && go test ./internal/web/` passes
- [x] 4.4 Browser: Overview and Settings in English and German; one profile page in English and German
