## 1. Migration

- [x] 1.1 `00018_theme_cut` keeps `topbar` in sqlite, postgres and mysql (lock rewrite, drop list, row rule)

## 2. Code

- [x] 2.1 directory, config and web: the `topbar` field, its values, patch, lock, settings key and API
- [x] 2.2 sign-in header class, `idp.css` and the shared UI copy of the bar
- [x] 2.3 admin Theme editor and preview, shared UI top bar and brand, i18n keys

## 3. Verify

- [x] 3.1 Golden pages regenerated for the header class
- [x] 3.2 Targeted Go tests and admin typecheck
