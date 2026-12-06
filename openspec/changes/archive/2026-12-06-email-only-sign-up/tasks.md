## 1. Storage

- [x] 1.1 Migration 00027 in sqlite, postgres and mysql: drop `pending_signups.password_hash`

## 2. Backend

- [x] 2.1 `auth/signup.go`: form and pending sign-up without password; `CompleteSignUp(ctx, token)` creates the user without a password and seals a flow at the new-password step (`C`, `viaSignup`); no confirmation throttle, no pepper case
- [x] 2.2 `auth/signin.go`: `user.password.set` names `signup` for `viaSignup`; `auth/events.go`, `stats`: drop `signup_confirm`
- [x] 2.3 `web/signup.go`: no password fields; the verify post continues the flow
- [x] 2.4 Templates `signup.html`, `signup-confirm.html`; mails `signup-verify.txt`, `signup-approved.txt`

## 3. Docs and tests

- [x] 3.1 Docs: users self sign-up (text and SVG), signing in; admin example deployments, security, operations (00027)
- [x] 3.2 Tests: `auth/signup_test.go`, `auth/limits_test.go`, `web/signup_test.go` (written, not run)
- [x] 3.3 `gofmt`, `go vet`, `go build`, `ng build admin`, `openspec validate --strict`
