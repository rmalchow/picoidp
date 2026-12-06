## 1. Backend

- [x] 1.1 `auth/throttle.go`: `Rate` (fixed window per key, apart from the back-off counters); `throttle_test.go` `TestRate`
- [x] 1.2 `auth/signin.go`: `StartSignIn` (page 1's count, padded sealed name), `SignInName`; `signin_test.go`
- [x] 1.3 `web/pages.go`: `POST /login` name alone → cookie and redirect; with a password → `checkPassword`; `GET`/`POST /login/password`
- [x] 1.4 `web/web.go`: routes, `__Host-idp_signin`, template set with `passkey-signin.html`; `theme.go`: page 2's client
- [x] 1.5 Templates `login.html`, `login-password.html`, `passkey-signin.html`; goldens updated, `login-password` added
- [x] 1.6 Tests: `web/signin_test.go`; `limits_test.go` (over-cap and multipart posts get page 1's answer), `band_test.go`, `theme_test.go`

## 2. Docs

- [x] 2.1 `docs/users/signing-in.md`
