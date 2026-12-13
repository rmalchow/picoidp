## 1. Templates

- [x] 1.1 `login-href` and `cancel-href` in `layout.html`
- [x] 1.2 `login-password.html`, `mfa.html`, `signup.html`, `password-new.html` use them
- [x] 1.3 `code.html`, `login.html`, `enrol.html` use `login-href` (after `enrol-in-sign-in-only` lands; those files are being rewritten there) — checked 2026-12-12 by reading the code: superseded, the three pages no longer spell a link to `/login` by hand; their links back go through `cancel-href` and the `back` helper (`backend/internal/web/web.go` `backToLogin`, which adds `return` only when there is a target), and no template writes `/login?return=` any more

## 2. Dead code

- [x] 2.1 Remove `auth.PasswordRules`

## 3. Checks

- [x] 3.1 `development/dev test`, `development/dev check`
- [x] 3.2 `npx openspec validate template-links --strict`
