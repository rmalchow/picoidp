## 1. Implementation

- [x] 1.1 `/login/mfa`: recovery-code form in place of the others (`?use=recovery`, after a wrong recovery code, or alone); TOTP placeholder; `.recovery` CSS removed
- [x] 1.2 `/oauth2/authorize`: repeated parameters and `response_mode` other than `query` refused
- [x] 1.3 Wording: throttle seconds, password mismatch, code mail
- [x] 1.4 My profile: email row wide and unbroken, "Verified" nowrap, field errors as sentences
- [x] 1.5 Attributions: names break between words only

## 2. Checks

- [x] 2.1 Tests for 1.1 and 1.2; golden pages and mail test updated
- [x] 2.2 `development/dev test`, `check`, `ui-check` (once, at the end of the round)
- [x] 2.3 `npx openspec validate findings-easy-fixes --strict`
