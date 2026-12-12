## 1. Server

- [x] 1.1 `adminGate` names the language (`appLang` with the admin session user's language)
- [x] 1.2 `PATCH /api/session` `{locale}`: stored as the user's and as this host's pick; 204, 422 for others
- [x] 1.3 `admin_test.go`: start language, store, cookie, refusal on the admin host

## 2. Admin app

- [x] 2.1 `i18n.ts` and `messages/*.ts` (common, rules, shell, objects, access, settings)
- [x] 2.2 `rules.ts`: tables as getters, sentences per language
- [x] 2.3 Shell, Overview, search, lists, object pane, notices
- [x] 2.4 Attribute forms, client editor, creating, object actions
- [x] 2.5 Access, members, approvals, audit log
- [x] 2.6 Settings, theme editor and preview, sign-in policy, statistics (chart dates through Intl)
- [x] 2.7 Top bar: `languageSave="/api/session"`; specs pass in English; a German spec

## 3. Docs

- [x] 3.1 `docs/users/signing-in.md`, `docs/users/admin-app.md`, `CHANGELOG.md`, roadmap `changes.html`
