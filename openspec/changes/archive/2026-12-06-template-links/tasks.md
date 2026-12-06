## 1. Templates

- [x] 1.1 `login-href` and `cancel-href` in `layout.html`
- [x] 1.2 `login-password.html`, `mfa.html`, `signup.html`, `password-new.html` use them
- [ ] 1.3 `code.html`, `login.html`, `enrol.html` use `login-href` (after `enrol-in-sign-in-only` lands; those files are being rewritten there)

## 2. Dead code

- [x] 2.1 Remove `auth.PasswordRules`

## 3. Checks

- [x] 3.1 `development/dev test`, `development/dev check`
- [x] 3.2 `npx openspec validate template-links --strict`
