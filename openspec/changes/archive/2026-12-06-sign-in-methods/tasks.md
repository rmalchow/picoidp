## 1. Setting and storage

- [x] 1.1 Migration 00028 (sqlite, postgres, mysql): drop `settings.sign_in`, add `settings.second_factors`; end sessions and grants; replace `level` by `factors` NOT NULL with CHECK
- [x] 1.2 `directory`: `second_factors` field, parse/format, `Factors`, `Need`, `SignInPolicy.On/Required/Counts/Meets/Unmeetable/ACR`; level types removed; audit as lists
- [x] 1.3 `config`: `second_factors` in the settings file (list) and `IDP_SETTING_SECOND_FACTORS` (comma list or `none`); `sign_in` unknown

## 2. Sign-in flow

- [x] 2.1 Sessions, grants, admin sessions store factor kinds; a sign-in without a first factor is refused
- [x] 2.2 Held-factor step offers held factors of methods switched on (all held when none is); step-up only counting ones; `/login/mfa/cancel` removed
- [x] 2.3 Mail second factor: purpose `second-factor`, caps, "Email me a code instead" on a posted chooser, deferred confirm code
- [x] 2.4 Enrolment offers only methods switched on; enrolment links follow
- [x] 2.5 `acr`/`amr` from kinds; `access_denied` for unmeetable `mfa`

## 3. Judgements

- [x] 3.1 Authorization, code exchange, refresh, introspection, admin caller and one-host admin gate use `Meets`
- [x] 3.2 `GET /api/policy` enrolment counts; `PATCH` refusals for `second_factors` and `passkey_sign_in`
- [x] 3.3 `GET /api/me/mfa` gives `second_factors`

## 4. Frontend

- [x] 4.1 Admin Settings › Sign-in per mockup C3 (rows of toggles, mail line, table, would-need count, lock pills, way back)
- [x] 4.2 Profile Security: Add/Replace only for methods on; "Your next sign-in asks you to add one." from the switches

## 5. Tests and docs

- [x] 5.1 Go tests and vitest specs adjusted and added (not run in this pass)
- [x] 5.2 Docs: sign-in policy, configuration, relying-party `acr` note, deployment examples
- [x] 5.3 No remnant of the bar in backend, frontend, specs and docs
