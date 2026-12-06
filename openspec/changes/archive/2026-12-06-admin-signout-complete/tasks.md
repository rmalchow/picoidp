## 1. Implementation

- [x] 1.1 `AdminSignOut` ends the idp session (`auth.Logout`), not only its proof; `ClearProof` removed
- [x] 1.2 `/admin/logout` clears the idp cookie on one host; page "You are signed out." / "Sign in again"
- [x] 1.3 Tests: oidc `TestAdminEntry`, web `TestAdminAppOneHost` and the admin-host sign-out expect the idp session gone
- [x] 1.4 `docs/admin/security.md`

## 2. Checks

- [x] 2.1 `development/dev test`, `check`, `ui-check` (once, at the end of the round)
