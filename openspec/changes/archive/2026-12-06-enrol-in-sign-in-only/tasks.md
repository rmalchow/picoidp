## 1. Authenticator set-up keeps its QR code

- [x] 1.1 `auth`: `RetryEnrolTOTP(flow, state)` rebuilds the set-up of a still valid state for the flow, returning the state unchanged; `EnrolTOTP` and it share the state check
- [x] 1.2 `web/enrol.go`: on a wrong code, the same set-up with the new message; on an expired state (posted or meanwhile), a new set-up saying the QR code is new
- [x] 1.3 Tests: wrong then right code for the same state succeeds, no secret stored before; an expired state gives a new key; the state is dead after success

## 2. Code page

- [x] 2.1 `auth`: `FlowPage.Reset` from the flow's Forgot mark, set by `CodePage`
- [x] 2.2 `templates/code.html`: the reason line by purpose; `code.go`: the new resend notice
- [x] 2.3 Golden pages for the code page (sign-in, reset with the resend notice, confirm, second factor); a web test that Forgot shows the reset line for a known and an unknown name

## 3. Recovery codes page

- [x] 3.1 `templates/recovery.html`: Copy button (hidden, inline `copy` icon), checkbox gate; `static/idp.css` for the gate
- [x] 3.2 `static/recovery.js`, served at `/static/recovery.js`; `recovery` in the scripted pages; attributions name the `copy` icon
- [x] 3.3 Golden page for the recovery page; the CSP test of the recovery page

## 4. My profile

- [x] 4.1 `mfa.ts`: no "Add an authenticator app", "Replace" or "Add a passkey"; `EnrolWish` only `password` and `proof`; the footnote; the checkbox before "I have saved them"
- [x] 4.2 `mfa.spec.ts`: the links, no add links rendered, the checkbox gate

## 5. Plain words

- [x] 5.1 `login.html`: an enrolment wish's heading and line, no theme greeting or sign-up link; golden `login-enrol`
- [x] 5.2 `enrol.html` title = heading, plain lines, "Skip, sign me in" / "Stop signing in"; `recovery.html` and `mfa.ts` without "factor"
- [x] 5.3 `enrol-totp.html`: what an authenticator app is; the key in groups of four
- [x] 5.4 `password-new.html`: the username

## 6. Docs and checks

- [x] 6.1 `docs/users/signing-in.md`, `self-sign-up.md`, `caveats-and-faq.md`, `example-setups.md`, `docs/admin/keys-and-secrets.md`, `configuration.md`, `docs/development.md`: adding happens in the sign-in; the QR code after a wrong code; the code page's line; Copy and the checkbox
- [x] 6.2 `openspec validate enrol-in-sign-in-only --strict`; `development/dev test`, `check`, `ui-check`
