## 1. Sign-in pages

- [x] 1.1 `static/digits.js`: six boxes over a hidden `code` field (`data-digits`), served at `/static/digits.js`
- [x] 1.2 `/login/mfa` and `/login/enrol/totp` carry the script; `cspQR` allows `script-src 'self'`
- [x] 1.3 `idp.css`: `.digits`, six boxes together as wide as the button
- [x] 1.4 Tests and golden pages

## 2. My profile

- [x] 2.1 Kit control `idp-digits`; "Confirm it's you" and "Add an authenticator app" use it
- [x] 2.2 Spec: six boxes, moving on, placeholders, autofill spread

## 3. Release

- [x] 3.1 Changelog and user docs
