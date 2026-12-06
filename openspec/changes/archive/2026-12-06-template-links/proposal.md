## Why

Simplification review `findings/simplification.html`, F5: the sign-in pages spell the link back to
`/login` by hand, nine times, in two forms. Most write `/login?return={{.Return}}`, which renders
`/login?return=` (an empty parameter) when there is no return target; `password-new.html` wrote the
careful form `/login{{with .Return}}?return={{.}}{{end}}`. The "Cancel" link of the locked password
page repeated the "return target, else `/profile/`" rule inline. And `auth.PasswordRules`, a
description of the password rules nothing called any more, was still exported.

## What Changes

- `layout.html` defines two templates: `login-href` (`/login`, with `?return=…` only when there is a
  target) and `cancel-href` (the return target, else `/profile/`). `login-password.html`,
  `mfa.html` ("Sign in again"), `signup.html` (twice) and `password-new.html` use them.
  Example: on `/signup` opened without a target, "Back to sign in" now points at `/login`, not
  `/login?return=`.
- `auth.PasswordRules` is removed.

Left as it is: the same links in `code.html`, `login.html` and `enrol.html`. Those pages are being
rewritten by the change `enrol-in-sign-in-only`, which can use `login-href` when it lands.

The empty `?return=` was harmless (an empty target already falls back to `/profile/`), so the delta
only records the rule the links now follow.

## Capabilities

### Modified Capabilities

- `authentication`: "Return target" says a link back to the sign-in page carries `return` only
  when there is a target.

## Impact

- `backend/internal/web/templates/{layout,login-password,mfa,signup,password-new}.html`,
  `backend/internal/auth/password.go`. No Go handler, API or data change.
