## 1. Implementation

- [x] 1.1 `/oauth2/logout` always asks; "Stay signed in" for a named client revokes that client's sign-ins in the session only (`oidc.EndClientGrants`)
- [x] 1.2 `logout.html`: "Also sign out of …?" with both buttons for a named client; the plain page otherwise
- [x] 1.3 `LogoutHint` returns the audience only
- [x] 1.4 Test: hint → the page; stay → session kept, that client's refresh refused; sign out → as before
- [x] 1.5 `docs/users/applications.md`

## 2. Checks

- [x] 2.1 `development/dev test`, `check`, `ui-check` (once, at the end of the round)
