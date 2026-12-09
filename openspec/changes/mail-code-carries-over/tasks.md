## 1. Implementation

- [x] 1.1 `flowState.M`: acceptance time of the flow's mail code; set in `EnterCode` for `sign-in` and `confirm` codes, never by sign-up
- [x] 1.2 In `finish`, before the enrolment step: where the plan would offer `KindMail` because the need is unmet, `mail` is on, `M` is within 5 minutes, `E` is empty or `proof`, and `Y` is false, add kind and method `mail` and complete; leave the proof time `H` as it is
- [x] 1.3 Tests: every scenario of the delta; in particular "Factor chosen before the code" (choose TOTP, enter the confirm code, TOTP setup still offered), `/login?enrol=second-factor`, sign-up without a code, and that `H` is unchanged for a holder of a switched-off TOTP secret

## 2. Docs and checks

- [x] 2.1 `docs/users/signing-in.md` (the passage on mail codes around lines 132-137 and the table row around line 233), CHANGELOG
- [x] 2.2 `development/dev test`, `check`
