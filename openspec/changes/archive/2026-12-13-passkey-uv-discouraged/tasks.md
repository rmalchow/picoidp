## 1. Implementation

- [x] 1.1 `internal/auth/passkeys.go`: `uvSecondFactor` is `discouraged`; `uvSecondFactorAsked` (`preferred`) for a target that asks user verification
- [x] 1.2 `internal/auth/pending.go`: the held-factor step uses `uvSecondFactorAsked` where the requirement asks user verification
- [x] 1.3 Tests: the second factor requests `discouraged` (`factors_test.go`), `preferred` where the target asks it (`requirement_test.go`)
- [x] 1.4 `CHANGELOG.md`

## 2. Verification

- [x] 2.1 Run `development/dev test` and `check`
