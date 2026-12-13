## MODIFIED Requirements

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the session it was issued in, the browser's
session for its client, is valid, and at most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at
most 90 days after the code exchange. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr` and `sid`, and the `acr` the token format computes under the
client's effective requirement at the time of the refresh. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. A session signed
in again or stepped up by the same user keeps its id, so the sign-ins made in it SHALL stay with it and
their `sid` SHALL stay the same.
When a user becomes inactive, every sign-in of that user SHALL be revoked and SHALL NOT become valid again
when the user is re-enabled. Every new password, every deletion of a password and every factor added, replaced or removed SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
that stays, and every sign-in made in a session the change ends; the user's other sign-ins SHALL keep depending only on their session. Ended sign-ins SHALL be deleted by a periodic purge.

#### Scenario: Rotation
- **WHEN** the client `wiki` refreshes with its refresh token
- **THEN** the response carries a new refresh token, and the one used is refused afterwards

#### Scenario: Replayed refresh token
- **WHEN** an old refresh token of a sign-in is presented after it was rotated
- **THEN** it is refused, and the sign-in's current refresh token is refused as well

#### Scenario: Online sign-in ends with the session
- **WHEN** alice signed in to `wiki` without `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Offline sign-in outlives the session
- **WHEN** alice signed in to `wiki` with `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Signing out of My profile leaves the wiki
- **WHEN** alice signed in to `wiki` without `offline_access` and then signs out of My profile
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Step-up for one app keeps another app's online sign-in
- **WHEN** alice is signed in to `wiki` without `offline_access`, and `grafana` sends her through `/login` and its step-up with `acr_values=mfa`
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Re-enabled user's offline sign-in stays revoked
- **WHEN** alice signed in to `wiki` with `offline_access`, and her account is disabled and then re-enabled
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Factor removal ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, and then removes her authenticator app in My profile
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and so is `grafana`'s, its session having ended with the removal

#### Scenario: Online sign-in of the session that stays
- **WHEN** alice holds an online sign-in of `wiki` made in her session for `wiki`, and signs in again for `wiki` in that browser, adding a passkey at that sign-in's enrolment step
- **THEN** her session for `wiki` keeps its id, and `wiki`'s next refresh succeeds

#### Scenario: Password change ends the other sessions' sign-ins
- **WHEN** alice signed in to `wiki` without `offline_access` on her laptop, and sets a new password on her phone
- **THEN** the sign-in of `wiki` made on the laptop is revoked, and `wiki`'s access token of it is refused at userinfo

### Requirement: UserInfo
`GET` and `POST /oauth2/userinfo` SHALL take an access token in the `Authorization: Bearer` header or, on a
`POST` with a form-encoded body, in its `access_token` parameter, and SHALL return `sub` and the claims of
the token's scopes, read from the directory at the time of the request. A token given both ways SHALL be
answered with 400 and `invalid_request`; the query string SHALL NOT be read. A missing, invalid or
expired token, a token issued by client credentials, a token whose sign-in no longer exists or, made without `offline_access`, whose session has ended, a token whose client
no longer exists, was created after the token was issued or allows neither `authorization_code` nor the
device grant, an inactive user and a user the client no longer admits SHALL be answered with 401 and
`WWW-Authenticate: Bearer error="invalid_token"`.

#### Scenario: Disabled user
- **WHEN** alice's account is disabled and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Device-only client
- **WHEN** `kubectl`, allowed only the device grant and `refresh_token`, calls userinfo with alice's unexpired access token
- **THEN** the response is 200 with her claims

#### Scenario: Token in the body
- **WHEN** `wiki` posts `access_token=<alice's access token>` as `application/x-www-form-urlencoded` to userinfo
- **THEN** the response is 200 with her claims

#### Scenario: Token given twice
- **WHEN** `wiki` posts `access_token` in the body and also sends the `Authorization: Bearer` header
- **THEN** the response is 400 with `invalid_request`

#### Scenario: Token in the query string
- **WHEN** `wiki` calls `GET /oauth2/userinfo?access_token=<alice's access token>` without a header
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Signed out
- **WHEN** alice signs out of the browser in which she signed in to `wiki`, and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Session ended without a sign-out
- **WHEN** alice signed in to `wiki` without `offline_access`, her session for `wiki` ends after 8 idle hours, and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

### Requirement: Introspection
`POST /oauth2/introspect` SHALL be available to confidential clients only. It SHALL answer `active: true`
with `sub`, `client_id`, `scope`, `exp`, `iat` and `token_type` for an unexpired access token of the idp and
for a refresh token of the calling client, after checking the user's activity and admission as at a
refresh, for a user's access token that its sign-in still exists and, made without `offline_access`, that its session is valid, and that the token's client still exists, was created before the token and still allows the grant
type the token came from: `client_credentials` for a machine's access token, `authorization_code` or the
device grant for a user's access token, `refresh_token` for a refresh token; for every other token it SHALL
answer `{"active": false}` and nothing else.

#### Scenario: Valid access token
- **WHEN** the confidential client `wiki-api` introspects a valid access token issued to `wiki`
- **THEN** the response has `active` `true` and `client_id` `wiki`

#### Scenario: Garbage
- **WHEN** a confidential client introspects the string `abc`
- **THEN** the response is exactly `{"active": false}`

#### Scenario: Access token of a device client
- **WHEN** `wiki-api` introspects alice's valid access token issued to `kubectl`, allowed only the device grant and `refresh_token`
- **THEN** the response has `active` `true` and `client_id` `kubectl`

#### Scenario: Sign-in revoked
- **WHEN** `wiki` revokes alice's refresh token and `wiki-api` introspects an access token of the same sign-in
- **THEN** the response is exactly `{"active": false}`

#### Scenario: Session ended
- **WHEN** alice's session for `wiki`, in which she signed in without `offline_access`, has ended, and `wiki-api` introspects her unexpired access token
- **THEN** the response is exactly `{"active": false}`
