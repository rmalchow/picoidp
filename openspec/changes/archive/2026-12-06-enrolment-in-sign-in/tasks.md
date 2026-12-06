## 1. Storage

- [x] 1.1 Migration 00025 in sqlite, postgres and mysql: `sessions.proved_at`

## 2. Sign-in

- [x] 2.1 `auth`: flow fields (wish, lock, code used, recovery used, proof time); `finish` with plan and confirm rule; `SetNewPassword` continues
- [x] 2.2 `auth`: `enrol.go`: chooser, TOTP and passkey enrolment, "Not now", recovery codes, PIN hint, ends other sign-ins and mails
- [x] 2.3 `auth`: enrolment links (`StartEnrolment`, lock in `Login`, `PasskeyLogin`, `openFlow`); `proved_at` on sign-in and step-up
- [x] 2.4 `web`: `/login/enrol`, `/login/enrol/totp`, `/login/enrol/passkey`, recovery page; `/login?enrol=`; `passkey.js` registers; `Need` hook
- [x] 2.5 `oidc` and admin gate: the no-factor pages link to an enrolment link

## 3. Docs and tests

- [x] 3.1 Docs: signing-in, sign-in policy, troubleshooting, operations (00025)
- [x] 3.2 Tests: `auth/enrol_test.go`; recovery-code tests in `auth/mfa_test.go` and `web/mfa_test.go`; link tests in `web/oidc_test.go`, `web/admin_test.go` (written, not run)
- [x] 3.3 `gofmt`, `go vet`, `go build`, `openspec validate --strict`
