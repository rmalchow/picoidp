## 1. Server

- [x] 1.1 `spa.Handler`: the gate names the language; the entry page's root element carries it and its direction
- [x] 1.2 `web/lang.go` `appLang`; `gate` returns it; `adminGate` adapted (no language yet)
- [x] 1.3 `directory.SetLocale`; `PATCH /api/me` accepts `locale`, stores it, sets the pick cookie
- [x] 1.4 Tests: `spa_test.go`, `me_test.go` (start language, store, cookie, refusal)

## 2. Kit

- [x] 2.1 `i18n.ts`: languages, signal, `translator`, plurals, `formatNumber`, `formatDate`, `When`
- [x] 2.2 `messages.ts`: the kit's catalog, `kt`, `KitT`, `apiText`; `http.ts` translates API errors
- [x] 2.3 `lang-menu.ts`, `menu-keys.ts`; `top-bar.ts` shows the menu (`languageSave`); `languages` icon
- [x] 2.4 User menu, pager, footer, tiles, app filter, code boxes through the kit catalog; logical properties

## 3. My profile

- [x] 3.1 `i18n.ts`: English and German catalogs, `t`, `T`
- [x] 3.2 Every component and the route titles through `t`; dates through `when`
- [x] 3.3 `i18n.spec.ts`; specs adjusted to errors translated by code

## 4. Docs

- [x] 4.1 `docs/users/signing-in.md`, `CHANGELOG.md`
