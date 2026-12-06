## 1. Backend

- [x] 1.1 `auth/password.go`: `CheckNew(pw, username, email)`, minimum 8, name/email/local part after `db.Key`; `password_test.go`
- [x] 1.2 Callers: `ChangePassword`, `ResetPassword` (token read first), `RequestSignUp`; `signup_test.go` case, `web/me_test.go` cases
- [x] 1.3 Templates `reset.html`, `signup.html` (rule line, `minlength="8"`), `idp.css` `.field-hint`, golden `reset.html`

## 2. Profile app

- [x] 2.1 `security.ts`: rule line under New password, `minlength="8"`

## 3. Docs

- [x] 3.1 `docs/users/signing-in.md`, `docs/users/self-sign-up.md`, `docs/admin/configuration.md`
