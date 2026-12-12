## 1. Source

- [x] 1.1 `i18n/{en,de}/{signin,kit,profile,admin}.json` and `mail/*.txt` from the existing catalogs, order kept
- [x] 1.2 `i18n/languages.json`; `i18n/README.md` (files, syntax, German terms, adding a language)

## 2. Generator

- [x] 2.1 `frontend/scripts/i18n.mjs`: checks (languages, keys, plural shape and categories, placeholders, mails) and generation; `--check` for freshness and stale files; `npm run i18n`
- [x] 2.2 Backend: `languages.go` generated, `Offered`/`Endonyms` out of `i18n.go`, the generator's `"//"` note dropped on load; `forms()` always includes `other`
- [x] 2.3 Kit: `LANGUAGES` from `languages.generated.ts`, `messages.ts` from `messages.generated.ts`
- [x] 2.4 Profile and admin `i18n.ts` from their `messages.generated.ts`; `admin/src/app/messages/` removed
- [x] 2.5 `frontend/scripts/check.sh` runs `i18n.mjs --check` first

## 3. Wording and verification

- [x] 3.1 German fixes: scope sentence, approvals' verbs, remembered browser, sign-in methods heading; `i18n.spec.ts`
- [x] 3.2 Before/after comparison of every catalog and mail: only the German fixes differ
- [x] 3.3 `docs/development.md`, `AGENTS.md`, `CHANGELOG.md`
