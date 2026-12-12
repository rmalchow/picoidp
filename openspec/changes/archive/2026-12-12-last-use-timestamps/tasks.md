## 1. Store

- [x] 1.1 Migration `00009_last_sign_in.sql` (sqlite, postgres, mysql): nullable `users.last_sign_in_at`
- [x] 1.2 `completeLogin` writes it in its transaction unless the sign-in is a step-up; `updated_at` untouched
- [x] 1.3 `auth.LastSignIns(ids)`; `SecondFactors` also returns `totp_used_at` (from `last_step`, Decision 2) and `passkeys_used_at`
- [x] 1.4 Tests: sign-in, resume and step-up; TOTP enrolment versus later use; the aggregates

## 2. API

- [x] 2.1 `rowsOf` (`admin.go`): `last_sign_in_at` on user rows, the factors' uses in `factors`
- [x] 2.2 `GET /api/me/mfa`: `totp.last_used_at`

## 3. Apps

- [x] 3.1 Admin Users list: "Last sign-in" column (day, or "never")
- [x] 3.2 Admin Sign-in section: "Last sign-in" row; Second factors words with their uses
- [x] 3.3 My profile Security: the authenticator line reads "used <date>" once used, else "added <date>"
- [x] 3.4 Specs (`*.spec.ts`) for the above

## 4. Finish

- [x] 4.1 Changelog; `development/dev test`, `check`, `ui-check` once at the end
