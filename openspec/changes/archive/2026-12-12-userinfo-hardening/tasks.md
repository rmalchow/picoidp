## 1. Userinfo

- [x] 1.1 `oidc/endpoints.go` `handleUserInfo`: `access_token` from a form-encoded `POST` body through `form()` (64 KiB, no duplicates); body and an `Authorization` header together 400 `invalid_request`; the query string never read
- [x] 1.2 Tests: `oidc/userinfo_test.go` `TestUserInfoTokenPlacement` (header, body, charset, both, query, not a form, twice, too large); `web/oidc_test.go` body form cross-site through the full handler

## 2. Grant reference

- [x] 2.1 `kek.GrantRef` purpose; `claims.GrantRef` (`grant_ref`); `userTokens` sets it on the access token only
- [x] 2.2 `grants.go` `grantRef`, `grantExists` (grants of the token's session and client, compared by reference; no reference: as before); called from `UserInfo` and the user branch of `Introspect`
- [x] 2.3 Tests: `TestRevokedGrantEndsAccessTokens` (code reuse, another grant of the same session untouched, revocation incl. the refreshed token, a token without reference, sign-out, machine token); web: userinfo 401 after revocation

## 3. Profile claims

- [x] 3.1 `claims.go`: `locale` when set, `updated_at` always, under `profile`; `claims_supported` lists both
- [x] 3.2 Test: `TestProfileLocaleUpdatedAt`

## 4. Docs and verification

- [x] 4.1 `docs/users/applications.md` (claims, token placement), `docs/admin/security.md` (ended sign-ins end access tokens), `CHANGELOG.md`
- [x] 4.2 Conformance run; `compliance/README.md` results
