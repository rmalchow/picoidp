## 1. Sign-in pages

- [x] 1.1 `layout.html`: the top bar (brand with `WordmarkText`, account menu in `<details>`); `messages`, `invalid` defined for the pages
- [x] 1.2 Every page places `messages` after its heading and lede; inputs marked through `view.Field` (`code.go`, `pages.go`, `mfa.go`, `enrol.go`)
- [x] 1.3 `idp.css`: bar tokens and rules, logo plate, account menu, card placement, `aria-invalid` fields; the backdrop plate removed
- [x] 1.4 `web.go`: the session in the request context for `render`, the avatar; the recovery page drawn for the new session
- [x] 1.5 `check.sh`: the bar's tokens in both files, values compared

## 2. Apps

- [x] 2.1 Kit `Brand`: the logo always, the wordmark beside it when set, the dark plate; `_tokens.scss` tokens
- [x] 2.2 Admin theme preview: opaque bar, wordmark when set (`AppliedTheme.wordmarkText`)
- [x] 2.3 apps-use-theme's deltas and specs (`top-bar.spec.ts`) follow the new rule

## 3. Checks

- [x] 3.1 Golden pages regenerated and reviewed; tests for the menu and the marked field
- [x] 3.2 `development/dev test`, `check`, `ui-check` (once, at the end of the round)
