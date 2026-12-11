## 1. Backend

- [x] 1.1 `newMailCode`: eight symbols of the 31-symbol alphabet, a letter first, as `xxxx-xxxx`
- [x] 1.2 `normMailCode` inside `mailCodeHash`; `checkCode` refuses a digit-first entry before the throttle
- [x] 1.3 `/login/code`: join both `code` fields; the authenticator-code message
- [x] 1.4 `code.js`, its route, the code page under `cspScripts`
- [x] 1.5 Tests: mailed-code length, `wrongCode`, the code page's CSP and field, the digit message

## 2. Pages

- [x] 2.1 `code.html`: two boxes and a dash; `.headline` on `code.html` and `enrol.html`
- [x] 2.2 `idp.css`: code fields full width, `.code-pair`, `.headline`

## 3. My profile

- [x] 3.1 `mfa.ts`: the two boxes for a mailed proof; spec test

## 4. Docs and checks

- [x] 4.1 `docs/admin/configuration.md`: the code format; changelog
- [x] 4.2 `development/dev test`, `check`, `ui-check`; golden pages regenerated
