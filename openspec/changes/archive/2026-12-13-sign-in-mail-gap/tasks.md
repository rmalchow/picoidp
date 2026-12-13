## 1. A minute between "Send sign-in" mails

- [x] 1.1 `mailGap` (from `approvalMails`), `signInMails` with `signInMailGap = time.Minute`
- [x] 1.2 `SendSignIn` refuses with `ErrSignInMailTooSoon` before recording; the API answers 429 `too_soon`, `Retry-After: 60`
- [x] 1.3 `api.too_soon` in 7 languages
- [x] 1.4 Test in `admin_test.go`; spec delta `admin-api`
