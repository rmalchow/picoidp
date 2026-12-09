## 1. Implementation

- [ ] 1.1 `flowState.M`: acceptance time of the flow's mail code; set in `EnterCode` for `sign-in` and `confirm` codes, never by sign-up
- [ ] 1.2 Before planning the enrolment (`finish` / `plan`): while `mail` is on, `M` is within 5 minutes, `E` is empty, `Y` is false and the factors do not meet the need, add kind and method `mail`, proof time `M`, and complete
- [ ] 1.3 Tests: every scenario of the delta, plus `/login?enrol=second-factor` and a recovery code still offering the choice

## 2. Docs and checks

- [ ] 2.1 `docs/users/signing-in.md`, CHANGELOG
- [ ] 2.2 `development/dev test`, `check`
