## Context

Three findings of the conformance dry run of 2026-12-12 (see proposal.md). This design explains the
vocabulary as it goes; the terms that matter most:

- **Grant**: a row of the table `grants`, one sign-in of one user to one application. It is created at
  the authorization request (holding the hash of the code), is *redeemed* by the code exchange (the
  code marked used, the hash of the first refresh token stored, `expires_at` moved on), and every
  refresh rotates its refresh token hash. Deleting the row is how PicoIDP ends a sign-in to an
  application: the refresh token stops working because its hash has nowhere to be found.
- **Access token**: a JWT (`typ: at+jwt`, RFC 9068) signed by the idp, valid for the client's
  `access_token_ttl`, 300 seconds unless set, 3600 at most. An application's API may verify it
  offline (signature, `exp`); userinfo and introspection verify it *and* re-check the database.
- **`sid`**: the id of the browser session the grant was made in, carried by ID and access tokens.

## Goals / Non-Goals

**Goals:** the access token in a userinfo POST body; userinfo and introspection refuse a user's access
token whose grant is gone; `locale` and `updated_at` for `profile`.

**Non-Goals:** revoking access tokens towards APIs that verify them offline (impossible with
self-contained JWTs short of a revocation list, which nobody asked for); `email` out of the ID token;
the `claims` request parameter; userinfo checking that an online grant's *session* is still valid
(unchanged: at refresh, not at userinfo); inventing profile claims without data (`gender`,
`birthdate`, `zoneinfo`, …).

## Decisions

### 1. The access token in the form body (RFC 6750 §2.2)

What a client may now send:

```sh
curl -s https://www.idp.acmealias.org/oauth2/userinfo \
  -H 'Content-Type: application/x-www-form-urlencoded' \
  --data-urlencode "access_token=$AT"
# 200 {"sub":"0193…","name":"Alice","preferred_username":"alice","updated_at":1765540000, …}

curl -s https://www.idp.acmealias.org/oauth2/userinfo \
  -H "Authorization: Bearer $AT" --data-urlencode "access_token=$AT"
# 400 {"error":"invalid_request","error_description":"the access token is given more than one way"}

curl -s "https://www.idp.acmealias.org/oauth2/userinfo?access_token=$AT"
# 401, WWW-Authenticate: Bearer error="invalid_token"   (the query string is never read)
```

The handler (`handleUserInfo` in `backend/internal/oidc/endpoints.go`):

| Request | Token taken from | Answer |
|---|---|---|
| `GET`, `Authorization: Bearer T` | header | as before |
| `POST`, `Authorization: Bearer T`, no form body or a form without `access_token` | header | as before |
| `POST`, form body `access_token=T`, no `Authorization` header | body | as with the header |
| `POST`, form body with `access_token` **and** any `Authorization` header | – | 400 `invalid_request` |
| form body over 64 KiB, or a parameter given twice | – | 400 `invalid_request` |
| `?access_token=T` in the URL, any method | – (ignored) | 401 without another token |
| `POST`, `Content-Type: text/plain` body `access_token=T` | – (not a form) | 401 |

The body is read only when the request is a `POST` with `Content-Type:
application/x-www-form-urlencoded` (parameters such as `charset` allowed), as §2.2 requires, through the
same `form()` the token endpoint uses: `http.MaxBytesReader` at 64 KiB (`maxForm`) and a parameter
given twice refused. "Both at once" is judged on the presence of an `Authorization` header of any
scheme, because §2 says a client MUST NOT use more than one method, and a header with another scheme
next to a body token is a confused client better told so.

**Cross-site requests.** The 2026-12-03 oidc design (Decision 13) left the body out partly because "a
form body would need the CORS exemption reasoning twice". The reasoning is short: the machine
endpoints (`oidc.Mount`) sit outside `http.CrossOriginProtection` and answer
`Access-Control-Allow-Origin: *`, because they read no cookie. A form POST is a CORS *simple request*
(no preflight), so any page may send one, but it achieves nothing the page could not do with the token
in the header: the only authority in the request is the token the page itself supplies. The web test
sends the body form with `Sec-Fetch-Site: cross-site` and gets 200.

*Rejected:* the query string (§2.3). URLs land in proxy and access logs, browser history and
`Referer` headers; RFC 6750 itself says it SHOULD NOT be used, and the suite does not ask for it.
*Rejected:* accepting the body on `GET`. RFC 6750 §2.2 requires a method with defined body
semantics; a `GET` body is read by nothing else in the binary.

### 2. A reference to the grant in the access token: `grant_ref`, a keyed hash

To refuse an access token whose grant is gone, userinfo has to know *which* grant issued it. Today's
access token says the user (`sub`), the client (`aud`, `client_id`), the session (`sid`) and a random
`jti`: no grant. Example of why `sid` and `aud` together are not enough:

| grant | session (`sid`) | client | how it came about |
|---|---|---|---|
| `G1` | `S` | `wiki` | alice opened the wiki in one tab |
| `G2` | `S` | `wiki` | … and in another tab, a second authorization in the same session |

Someone replays `G1`'s code: `G1` is deleted. Looking up "a grant of session `S` and client `wiki`"
still finds `G2`, and `G1`'s access token would keep working: the exact case this change is about. So
the token needs its own grant.

**The grant id itself must not be the claim.** The oidc design (Decision 8, "The grant id is never
exposed") makes it an invariant that a grant id appears in no token. The reason, as a worked example:
the refresh token is `base64url(grant id ‖ 32 random bytes)`; a refresh whose token decodes to `G`'s
id but whose hash differs is treated as *reuse* and deletes `G`. The SPA `notes` is a public client,
authenticated by its `client_id` alone. If `G`'s id were in `notes`' access tokens, then every API
those tokens are sent to (and anyone who catches one in a log) could build
`base64url(G ‖ anything)`, post it as `notes`, and sign alice out of `notes` at will.

So the claim is a keyed hash of the id:

```
grant_ref = base64url( HMAC-SHA256( HKDF(key encryption key, "idp/grant-ref"), grant id )[:16] )
```

e.g. `"grant_ref": "q3Rk0x2W7nU1c8Zp9aLm4Q"` next to `"sid"`, `"jti"`, `"scope"`. The key is a subkey
of `IDP_KEY_ENCRYPTION_KEY` (`kek.Keyring.HMAC`, new purpose `kek.GrantRef`), the way the account-choice
mark already uses one. 128 bits are plenty for a value that is compared, never searched by.

**The lookup.** `grantExists` (in `grants.go`), for a user's access token that verified:

```sql
SELECT id FROM grants WHERE session_id = :sid AND client_id = :client   -- index grants_session
```

then computes `grant_ref` of each id (normally one, rarely a handful) and compares in constant time.
One indexed query, no migration, no new column. It runs in `Service.UserInfo` and in the user-token
branch of `Service.Introspect`, after the token's client is found (`tokenClient`) and before admission
and consent.

*Rejected:* an unkeyed `SHA-256(grant id)`. Grant ids are UUIDv7: 48 bits of millisecond timestamp,
which the token's `iat` all but gives away, and 74 random bits. 2^74 hashes is out of reach for most,
but not out of reach in principle, and the keyed hash costs nothing more. *Rejected:* a new random
column (`grants.access_ref`) put in the token. It works, but needs a migration in three dialects and an
index, for what a keyed hash of an existing value gives. *Rejected:* the `jti` stored per grant. Every
refresh mints a new `jti`; the grant would have to keep all of them, or only the last, which would end
the previous access token at every refresh. *Rejected:* checking the grant through `sid` + `aud` only
(the two-tab table above).

**Key change.** Changing `IDP_KEY_ENCRYPTION_KEY` changes every `grant_ref`; it also makes the stored
signing keys unreadable, so the binary refuses to start until the old key is back (oidc Decision 12).
No new failure mode.

### 3. Access tokens issued before the upgrade

A token without `grant_ref` is judged exactly as before: signature, client, admission, consent; no grant
lookup. Such tokens exist only for one access-token lifetime after the upgrade: **300 seconds** by
default, at most **3600 seconds** for a client whose `access_token_ttl` is raised to the maximum. A
refresh after the upgrade returns a token with `grant_ref`. The claim is signed, so nobody can strip it
from a new token to get the old treatment.

*Rejected:* refusing tokens without `grant_ref`. It would answer 401 to every application calling
userinfo in the minutes after an upgrade, for a gap that closes by itself within the hour.

### 4. What now ends an access token at userinfo and introspection

Every way a grant row is deleted, each existing before this change:

| Event | Code | Before | After |
|---|---|---|---|
| code presented a second time, too late or with a wrong binding | `exchangeCode` → `revoke` | access token works until `exp` | 401 / `active: false` |
| refresh token revoked (`/oauth2/revoke`) | `Service.Revoke` | until `exp` | at once |
| refresh token reused (an old one presented) | `refresh` → `reused` | until `exp` | at once |
| sign-out of the browser, RP-initiated logout | `EndSession` | until `exp` | at once |
| consent withdrawn in My profile | `consent.go` | already 401 (consent re-checked) | 401 |
| password or factor change (offline grants) | `CredentialChanged` | until `exp` | at once |
| user disabled, expired, deleted | `UserInactive` | already 401 (admission) | 401 |
| passkey sign-in switched off | `PasswordlessOff` | until `exp` | at once |
| grant past `expires_at`, deleted by the periodic purge | `Maintain` | until `exp` | at once, once purged |

The code-reuse timeline of `oidcc-codereuse-30seconds`, before and after:

```
t=0s   suite: POST /oauth2/token code=C            → 200, access token AT (grant G redeemed)
t=0s   suite: GET /oauth2/userinfo  Bearer AT       → 200
t=30s  suite: POST /oauth2/token code=C (again)     → 400 invalid_grant, G deleted (RFC 6749 §4.1.2)
t=30s  suite: GET /oauth2/userinfo  Bearer AT
         before:  200 {"sub": …}                    → WARNING EnsureHttpStatusCodeIs4xx
         after:   401 WWW-Authenticate: Bearer error="invalid_token"
```

**The last row: a grant's end can come before its last access token's.** A client without
`refresh_token` gets a grant whose `expires_at` is the access token's expiry, so the two end together.
An *online* grant (no `offline_access`) ends at `created_at + online_ttl` (8 hours); an access token
from a refresh a minute before that end still carries its full lifetime. Once the purge deletes the
grant, userinfo refuses that token, up to one access-token lifetime early. Accepted: the sign-in has
ended, and an application calling userinfo is told so; refusing a refresh after the end already
happens today.

**Unchanged:** an online grant whose *session* expired or was deleted without `EndSession` (`DELETE
FROM sessions;`) keeps its row until its next refresh or the purge; userinfo does not ask the session
(a non-goal). Machine tokens (client credentials, no `sid`) have no grant: introspection judges them by
their client as before, userinfo refuses them as before.

### 5. `locale` and `updated_at` in the `profile` scope

| Claim | Source | Example | When |
|---|---|---|---|
| `locale` | `users.locale`: an offered language tag, set by sign-up or a sign-in after a language pick | `"de"`, `"zh-Hans"` | only when set; BCP 47 tags as OIDC Core §5.1 asks |
| `updated_at` | `directory_objects.updated_at` of the user, in seconds since 1970 (a JSON number, OIDC Core §5.1) | `1765540000` | always |

Both come through `scopeClaims` (`claims.go`), so the ID token and userinfo carry them as they carry
`name` today, and `claims_supported` in Discovery lists them.

`updated_at` moves when the user's attributes change (username, names, email, enabled, expiry) and when
the avatar is set or removed: exactly the data the `profile` and `email` claims show, which is what
an application caches against it. It does **not** move when the language changes: `SetLocale` leaves
the update time alone on purpose (the i18n-profile design, Decision 3: a language pick is like a
sign-in, not an edit). An application relying on `updated_at` to refresh a cached `locale` will see
the new language at the next sign-in anyway. *Rejected:* bumping `updated_at` on a language pick:
it would undo that earlier decision for one claim's sake, and a pick happens at sign-in, when the
application receives a fresh ID token with the new `locale` anyway. *Rejected:* `zoneinfo`, `website`, `gender`, `birthdate`, `middle_name`, `nickname`,
`profile`: PicoIDP stores none of them; `oidcc-scope-profile` stays a warning.

## Risks / Trade-offs

- [One more query per userinfo and per introspection of a user's token] → indexed by session, a handful
  of rows at most; the calls already read the client, the user, the groups and consent.
- [Tokens issued in the hour before the upgrade keep the old behaviour] → bounded by
  `access_token_ttl` (Decision 3).
- [APIs that verify access tokens offline still accept them until `exp`] → unchanged, documented in
  `docs/admin/security.md`; such an API wanting immediate revocation calls introspection.
