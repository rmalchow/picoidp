## 1. Backend: factor details

- [x] 1.1 `auth.Factors` gains `totp_enrolled_at` and `passkey_list` (id, name, created_at), omitted when empty; `SecondFactors` keeps its shape, and a detail read (`SecondFactorDetails`) fills the new fields for the users given.
- [x] 1.2 `admin.go`: for each user item whose effective permissions contain `credentials`, the factors come from the detail read; all other readers get the counts as before.

## 2. Backend: single-factor removal

- [x] 2.1 `auth/admin.go`: `AdminRemoveTOTP(ctx, actor, userID)` and `AdminRemovePasskey(ctx, actor, userID, passkeyID)`, each in one transaction under the user's row lock, audited as the existing removals, ending the user's sessions, and mailing the user through `SettingsChanged`; a missing secret or passkey returns `ErrNotFound`.
- [x] 2.2 `web/admin_creds.go` and the route table in `web/admin.go`: `DELETE /api/users/{id}/totp` and `DELETE /api/users/{id}/passkeys/{passkey}`, `credentials` on the user, 204, 404 `not_found`.

## 3. Backend tests

- [x] 3.1 `web/admin_test.go`: the reader's factor shape is unchanged; a holder of `credentials` gets `totp_enrolled_at` and `passkey_list`; a read-only holder does not.
- [x] 3.2 `web/admin_test.go`: TOTP removal and passkey removal return 204 for `credentials`, 403 without it, 404 when nothing matches, and one passkey of two is removed.
- [x] 3.3 `auth` tests: the removal records the audit event with the actor, and ends the user's other sessions.

## 4. Frontend

- [x] 4.1 `admin-api.ts`: `Factors` gains the optional `totp_enrolled_at` and `passkey_list`; new calls `removeTotp(id)` and `removePasskey(userId, passkeyId)`.
- [x] 4.2 `object-lifecycle.ts`: the credentials section renders the password row (set, or unset in italics, action "Disable password"), the authenticator app row (enrolled date, or "not set up" in italics, action Remove), and one row per passkey (name and enrolment date, or "no passkeys" in italics, action Remove each); the combined "Remove second factors" row goes. Each Remove is a kit confirm inline.
- [x] 4.3 i18n: the new keys in all seven `i18n/*/app/admin.json`, regenerated; unused keys removed.

## 5. Verify and archive

- [x] 5.1 `openspec validate admin-credential-rows --strict`; `go build ./...`; the touched Go packages' tests on SQLite.
- [x] 5.2 Admin app: type-check and dev log clean; the credentials section checked in Chrome on a user with and without factors.
- [x] 5.3 `development/dev test` (all three databases) and `development/dev check`, once at the end.
- [x] 5.4 Archive with `openspec archive admin-credential-rows -y`.
