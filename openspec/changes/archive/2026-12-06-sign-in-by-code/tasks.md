## 1. Storage

- [x] 1.1 Migration 00024 in sqlite, postgres and mysql: `mail_codes`, `users.code_window_until`; drop `password_resets` and `email_verifications`
- [x] 1.2 `directory`: code window set on create, on email change; `kek.MailCode`

## 2. Sign-in

- [x] 2.1 `auth`: pending flow (`flow.go`), credential stamp, `openFlow`
- [x] 2.2 `auth`: mail codes (`codes.go`): HMAC, purposes, conditional use, five wrong entries, send caps (`Throttle.RateAll`), `signin.code.send`
- [x] 2.3 `auth`: page 2's exception, Forgot, code step, held factor before the write, new password, `writePassword` (ends other sessions, offline grants, codes; settings-changed mail)
- [x] 2.4 `auth`: email verification by `confirm` code; passkey-alone policy checked before the code
- [x] 2.5 `web`: `/login/forgot`, `/login/code`, `/login/password-new`; `/password/*` and `/login/email*` removed; one flow cookie; band and theme on the new pages
- [x] 2.6 Mail templates `code`, `welcome`, `signin-changed`; `reset`, `set-password`, `verify-email` removed; bootstrap sends the welcome

## 3. Administration

- [x] 3.1 `POST /api/users/{id}/sign-in-mail`, `user.signin.mail`; password-reset endpoint removed
- [x] 3.2 Admin app: "Send sign-in" button, create-page mail, audit and statistics labels

## 4. Docs and tests

- [x] 4.1 Docs: signing-in, FAQ, admin app, audit log, mail, configuration, security, troubleshooting, operations (00024), deployment README, AGENTS.md
- [x] 4.2 Backend and frontend tests adjusted and added; golden pages `code` and `password-new` written by hand (not run: fast mode)
- [x] 4.3 `gofmt`, `go vet`, `go build`, `ng build admin`, `openspec validate --strict`
