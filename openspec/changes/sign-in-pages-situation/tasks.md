## 1. Auth: the name for the chip

- [x] 1.1 `auth/signin.go` `CodePage`: fill `FlowPage.Name` with the flow's typed name (`st.name()`), falling back to the user's username when the flow has a user and no typed name
- [x] 1.2 `auth/pending.go`: `Pending.Name`, filled the same way by `PendingSignIn`

## 2. Templates and stylesheet

- [x] 2.1 `web.go`: the page templates get a `FuncMap` with `initial` (first rune, upper-cased)
- [x] 2.2 `layout.html`: the `chip` piece (chevron, initial disc, name), the icons `chevron-left`, `mail`, `smartphone`, `key-round`, `rotate-cw`, `shield-check`, `ban` (Lucide 1.70.0, verbatim, `aria-hidden`)
- [x] 2.3 `login.html`: enrolment link without "First confirm it's you."; locked name as the chip ("Cancel, alice"); "Create account"
- [x] 2.4 `login-password.html`: the chip in place of "alice · Not you?" / "Cancel"
- [x] 2.5 `code.html`: chip (or "Cancel" without a name), envelope mark, no lede, code field without placeholder and with ", 6 digits" visually hidden, "Send a new code" as a quiet link-button with `rotate-cw`
- [x] 2.6 `mfa.html`: chip in place of "Cancel" (not on the step-up), "Code from your app" with phone icon, key icon on "Use a passkey", "Use your authenticator app" / "Use a passkey" without "instead"
- [x] 2.7 `enrol.html`: shield mark, no ledes, icons on the choices; `enrol-totp.html`: no lede, "Code from your app"; `recovery.html`: no lede
- [x] 2.8 `password-new.html`: chip, rule as the new password field's hint (`aria-describedby`)
- [x] 2.9 `signup.html`: no lede; `signup-confirm.html`: the account as a card
- [x] 2.10 `notice.html`: `Denied` view: no-entry mark and the user's card; `unavailable.html`: no-entry mark
- [x] 2.11 `passkey-signin.html`: key icon on "Sign in with a passkey"
- [x] 2.12 `idp.css`: `.chip`, `.mark` (and its deny tone), `.who` card, `input.code`, `.field-hint` under an input (not bold), icons in buttons and labels; both colour schemes and the accent theme
- [x] 2.13 `attributions.html`: the "UI icons" paragraph names the new icons

## 3. Messages

- [x] 3.1 `code.go`: `msgCodeWrong` "That code was not accepted. A code is valid for 10 minutes."; `msgCodeResent` "If we can reach your address, a new code is on its way. Use the newest one."
- [x] 3.2 `oidc.go`: second-factor page "X requires two-step sign-in." / "X requires a passkey."; `secondFactorWays` and its test go; gate page `Denied` with "No access to X"
- [x] 3.3 `signup.go`: "Check your email: <address>"; the approval notices shortened

## 4. Tests

- [x] 4.1 Golden files rewritten (`-update`) and read through; new golden views: the code page without a name, the denied notice, the enrolment choice, the authenticator set-up, sign-up confirmation
- [x] 4.2 Web tests quoting old sentences updated; tests for the spec scenarios: the chip and its accessible name on the password, code, second-factor and new-password pages and the locked enrolment link; the three code pages alike but for the name; the wrong-code error; ", 6 digits"; the 403 card
- [x] 4.3 `auth` tests: `CodePage` and `PendingSignIn` names
- [x] 4.4 `development/dev test`, `development/dev check`, `development/dev ui-check` pass

## 5. Docs and changelog

- [x] 5.1 `docs/users/signing-in.md`, `docs/users/self-sign-up.md`, `docs/development.md`, `docs/admin/preconfigured-settings.md`: quoted page text
- [x] 5.2 `CHANGELOG.md` Unreleased, Changed
- [x] 5.3 Headless screenshots of the key pages before and after, checked against the rule
