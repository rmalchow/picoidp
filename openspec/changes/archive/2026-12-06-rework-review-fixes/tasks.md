## 1. Sign-in

- [x] 1.1 Recovery code: confirm code always; proof only after it; step-up keeps the old proof (tests)
- [x] 1.2 Mail code: count before compare (tests, parallel)
- [x] 1.3 Mail offered to holders of switched-off factors; notice from the switches; editor count (tests)
- [x] 1.4 Resend rate per address (test)
- [x] 1.5 Return target cap in the flow (tests)
- [x] 1.6 Bootstrap exemption bound to the bootstrap user (test)
- [x] 1.7 Go migration 29: code windows (test)

## 2. Sessions

- [x] 2.1 My profile keeps its own admin session; Security reloads its sessions (test)
- [x] 2.2 New recovery codes end other sessions and mail (test)
- [x] 2.3 Admin re-entry ends the previous admin session (test)
- [x] 2.4 `/admin/…` no longer a governed target (tests adjusted)

## 3. Admin app and small items

- [x] 3.1 Re-entry loop guard (tests)
- [x] 3.2 Admin gate keeps the query (test); `settingError`; Unverified pill; Send sign-in without a password (tests)
- [x] 3.3 Test helpers out of the release build
- [x] 3.4 Docs
