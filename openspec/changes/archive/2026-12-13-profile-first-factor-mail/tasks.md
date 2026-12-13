## 1. Backend

- [x] 1.1 `Prove` returns a mail proof for a mailed code (`profile-mail-proof`, session and user, 5 minutes)
- [x] 1.2 `profileAdd` requires it for a user holding no second factor; the set-ups take `{"mail_proof"}`
- [x] 1.3 Test in `me_mfa_test.go`: a password sign-in alone, a forged and another session's proof refused

## 2. Profile app

- [x] 2.1 `me-api.ts`: `prove` returns the mail proof; the set-ups send it
- [x] 2.2 `mfa.ts`: a first factor asks a mailed code even when proved; the line `mfa.first_by_mail` in 7 languages
- [x] 2.3 `mfa.spec.ts`

## 3. Docs

- [x] 3.1 `docs/users/signing-in.md`, CHANGELOG, spec delta `profile`
