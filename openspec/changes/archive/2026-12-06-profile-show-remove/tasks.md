## 1. Storage

- [x] 1.1 Migration 00026 in sqlite, postgres and mysql: `passkeys.user_verified`

## 2. Backend

- [x] 2.1 `auth`: remove `BeginTOTP`, `ConfirmTOTP`, `BeginPasskeyRegistration`, `FinishPasskeyRegistration`, `ChangePassword`, `firstFactor`, the session binding of set-up states, the `password_change` step
- [x] 2.2 `auth`: `Proved`, `ProofWindow`, `ErrProofRequired`; `RemoveTOTP`, `RemovePasskey`, `IssueRecoveryCodes` take the session, check the proof, end the rest and mail
- [x] 2.3 `auth`: `passkeys.user_verified` at registration and on verified answers
- [x] 2.4 `auth`: enrolment wish `proof`; the confirm code after a recovery code refreshes the proof time
- [x] 2.5 `web`: `/api/me` routes without enrolment and password change; `GET /api/me/mfa` with password, chips, bar and `proved_until`; `proof_required`
- [x] 2.6 `stats`: drop `password_change/throttled`
- [x] 2.7 `auth/testsupport.go` for other packages' tests

## 3. Profile app

- [x] 3.1 `me-api.ts` without enrolment; `mfa.ts` lists with chips, links into the flow, proof link, bar line; `security.ts` without the password form; `webauthn.ts` deleted
- [x] 3.2 Admin statistics labels without `password_change`

## 4. Docs and tests

- [x] 4.1 Docs: signing-in, sign-in policy, caveats and FAQ, admin app, audit log; admin security, configuration, operations (00026)
- [x] 4.2 Tests: `auth/mfa_test.go` (`TestProfileRemoval`, proof in `TestTOTP`), `auth/levels_test.go`, `web/me_mfa_test.go`, `web/me_test.go`, `oidc/store_test.go`; `mfa.spec.ts` (written, not run)
- [x] 4.3 `gofmt`, `go vet`, `go build`, `ng build profile`, `ng build admin`, `openspec validate --strict`
