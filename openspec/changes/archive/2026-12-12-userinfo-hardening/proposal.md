## Why

The local run of the OpenID Foundation conformance suite on 2026-12-12 (`compliance/`, result in
`compliance/out/2026-12-12-220734/summary.txt`) ended with no FAILED module but six WARNING modules. A
*module* is one scripted scenario of the suite ("exchange a code, wait 30 seconds, exchange it again,
then call userinfo with the first access token"); WARNING means "allowed for certification, but
probably not what you want". The owner looked at them and decided: fix two, improve one, keep the rest.

1. **`oidcc-userinfo-post-body`**: "The server returned a non-2xx HTTP response, and hence does not
   appear to support access tokens passed in the POST body." RFC 6750 (the OAuth *bearer token*
   specification: how a client presents an access token to an API) defines three ways to send the
   token: the `Authorization: Bearer …` header (§2.1), a form-encoded body parameter `access_token`
   (§2.2) and a query parameter (§2.3). PicoIDP's `/oauth2/userinfo` accepts only the header; the
   oidc design of 2026-12-03 (Decision 13) left the body out on purpose. Some older client libraries
   use the body form, and the owner wants it.
2. **`oidcc-codereuse-30seconds`**: "resource endpoint returned a different http status than
   expected". The scenario: the suite exchanges a code, gets an access token, then presents the same
   code again 30 seconds later. RFC 6749 §4.1.2 says a code used twice SHOULD revoke every token
   issued from it, because the second use means someone else holds the code. PicoIDP already
   refuses the second exchange and deletes the *grant* (its row in `grants`: one sign-in of one user
   to one client, holding the code hash, later the refresh token hash). But userinfo never looks at
   the grant: it verifies the JWT, the client, the user's admission and consent, and answers 200 to the
   first access token until it expires. The same gap affects every other way a grant ends:
   revocation of the refresh token, refresh-token reuse, signing out, withdrawing consent.
4. **`oidcc-scope-profile`**: "'claims' in userinfo doesn't contain all scope items of scope". The
   `profile` scope of OpenID Connect Core §5.4 lists fourteen claims (`name`, `family_name`,
   `given_name`, `middle_name`, `nickname`, `preferred_username`, `profile`, `picture`, `website`,
   `gender`, `birthdate`, `zoneinfo`, `locale`, `updated_at`). PicoIDP sends the five it has. Two more
   are data it already stores: the user's language (`users.locale`, set by sign-up and by a language
   pick, e.g. `de`) and the time the user was last changed (`directory_objects.updated_at`). The
   warning stays (there is no gender, birthdate, website …, and none will be invented), but relying
   parties get the two real ones.

Kept as warnings, by the owner's decision: `email` in the ID token for `scope=email` (two modules) and
`name` requested through the `claims` parameter, which PicoIDP does not support.

## What Changes

- `POST /oauth2/userinfo` with a form-encoded body accepts the access token as the body parameter
  `access_token`, besides the header. Both at once answers 400 `invalid_request` (RFC 6750 §2: a
  client MUST NOT use more than one method). The query string is never read. The body is parsed by the
  token endpoint's form reader: 64 KiB at most, a parameter given twice refused.
- A user's access token carries a new private claim `grant_ref`, a keyed hash of its grant's id.
  Userinfo and introspection refuse a user's access token whose grant no longer exists (401
  `invalid_token`, resp. `{"active": false}`), with one indexed lookup (the grants of the token's
  session and client). A code presented twice, a revoked or reused refresh token, a sign-out, a
  withdrawn consent or a credential change thereby end the access tokens of the grant at once at
  these two endpoints. Access tokens issued before the upgrade have no `grant_ref` and are judged as
  before until they expire (5 minutes by default, 1 hour at most). Machine tokens (client credentials)
  have no grant and keep their behaviour.
- The `profile` scope adds `locale` (when the user has a language) and `updated_at` (always), in the
  ID token and userinfo; Discovery lists both in `claims_supported`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: Authorization code (reuse revokes the access tokens too), Token format (`grant_ref`), Claims
  by scope (`locale`, `updated_at`), UserInfo (body parameter, ended sign-in), Introspection (ended
  sign-in).

## Impact

- `backend/internal/oidc`: `endpoints.go` (userinfo handler, `claims_supported`), `token.go`
  (`grant_ref` minted, checked in `UserInfo` and `Introspect`), `grants.go` (`grantRef`,
  `grantExists`), `jwt.go` (the claim), `claims.go` (two claims); `backend/internal/kek` (one HKDF
  purpose). No migration, no new table, setting or endpoint.
- Docs: `docs/users/applications.md` (claims table, userinfo token placement),
  `docs/admin/security.md` (immediate end of access tokens), `CHANGELOG.md`.
- `compliance/README.md`: the results after this change.
