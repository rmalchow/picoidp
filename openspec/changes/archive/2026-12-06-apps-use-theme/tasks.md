## 1. Backend

- [x] 1.1 backend: brand on /api/me and /api/session (theme.go, me.go, admin_objects.go)

## 2. Apps

- [x] 2.1 Kit `Brand` (`<idp-brand>`, `ThemeBrand`) in `kit/src/brand-mark.ts`: the logo, else `BrandMark`, and the wordmark beside it when set (one-top-bar's rule); `TopBar` takes `[brand]` and names its link after the wordmark, else `PicoIDP`
- [x] 2.2 Profile and admin `app.ts` pass the profile's and the session's `brand`; the admin sidebar's drawer head shows it too; `Profile.brand` and `Session.brand` typed
- [x] 2.3 `profile/src/index.html` links `../theme/default.css`
- [x] 2.4 `top-bar.spec.ts`: logo and wordmark, wordmark only, logo only, neither; `sidebar.spec.ts` fake carries `session`
- [x] 2.5 Docs: `docs/users/theming.md` (the apps follow the default theme), `docs/brand/README.md`

## 3. Checks

- [x] 3.1 `development/dev ui-check` passes; `npx openspec validate apps-use-theme --strict` passes
