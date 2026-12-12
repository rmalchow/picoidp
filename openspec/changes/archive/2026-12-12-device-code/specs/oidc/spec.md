## ADDED Requirements

### Requirement: Device authorization request
`POST /oauth2/device_authorization` SHALL start a device sign-in (RFC 8628) for a client allowed the grant
type `urn:ietf:params:oauth:grant-type:device_code` (the device grant). It SHALL authenticate the client as
the token endpoint does and SHALL answer as the token endpoint does under the protocol responses. A client
not allowed the device grant, and the built-in admin client `idp-admin` whatever its grant types, SHALL be
refused with `unauthorized_client`. Its scopes SHALL be filtered as an
authorization request's: unknown scopes ignored, `offline_access` dropped unless the client is allowed
`refresh_token`; a scope without `openid` SHALL be refused with `invalid_scope`. Every other parameter SHALL be
ignored. An accepted request SHALL store a pending device authorization and answer with its device code, its
user code, `verification_uri` (`/device` on the issuer), `verification_uri_complete` (the same with
`user_code`), `expires_in` 600 and `interval` 5. The device code SHALL be 256 random bits; the user code eight
random letters from `BCDFGHJKLMNPQRSTVWXZ`, written as two groups of four joined by a dash. Each SHALL be
stored only as a hash, unique among stored authorizations, and SHALL be valid for 10 minutes. At most 30
requests a minute SHALL be admitted per client address, on a count of their own; a further one SHALL be
answered with 429, `slow_down` and `Retry-After`, and SHALL store nothing.

#### Scenario: Started
- **WHEN** the public client `kubectl`, allowed the device grant and `refresh_token`, posts `client_id=kubectl&scope=openid offline_access calendar`
- **THEN** the response is 200 with a `device_code`, a `user_code` such as `KDRT-WQPL`, `verification_uri` `https://www.idp.acmealias.org/device`, `verification_uri_complete` `https://www.idp.acmealias.org/device?user_code=KDRT-WQPL`, `expires_in` 600 and `interval` 5, and the authorization's scope is `openid offline_access`

#### Scenario: Client without the grant
- **WHEN** the client `wiki`, allowed `authorization_code` only, posts a device authorization request
- **THEN** it is refused with 400 and `unauthorized_client`, and nothing is stored

#### Scenario: Admin client
- **WHEN** a device authorization request names `client_id=idp-admin`
- **THEN** it is refused with 400 and `unauthorized_client`, and nothing is stored

#### Scenario: No openid
- **WHEN** `kubectl` posts a device authorization request with `scope=profile`
- **THEN** it is refused with 400 and `invalid_scope`

#### Scenario: offline_access without refresh_token
- **WHEN** the client `tv`, allowed the device grant but not `refresh_token`, requests `openid offline_access`
- **THEN** the authorization's scope is `openid`

#### Scenario: Wrong secret
- **WHEN** the confidential client `deploy-cli`, allowed the device grant, posts a device authorization request with a wrong secret
- **THEN** it is refused with 401 and `invalid_client`

#### Scenario: Codes stored hashed
- **WHEN** the table holding device authorizations is read
- **THEN** no column holds a device code or a user code in plain text

#### Scenario: Too many from one address
- **WHEN** a 31st device authorization request arrives from one client address within a minute of the first
- **THEN** it is refused with 429, `slow_down` and a `Retry-After` header, and nothing is stored

### Requirement: Device confirmation
`GET /device/confirm?id=…`, the target of a right user code, SHALL be answered only for the browser that last
entered that authorization's user code, as the device code page binds it; any other browser SHALL be redirected
to `/device` without anything else being looked at. For that browser it SHALL be judged on the browser's session for the
device authorization's client, under that client's effective requirement and gate, as an authorization
request without `prompt`, `max_age` or account choice is judged: an authorization that is unknown, expired or
no longer pending, or whose client no longer allows the device grant, SHALL be answered with a page saying
that the code has expired or was already used; an unmeetable requirement with a page saying that no second
factor is enabled for the application; the outcomes that send the browser to `/login`, to the step-up or to
an enrolment page, and the client gate's 403 page, SHALL be those of an authorization request, with the
confirmation as return target; none of these SHALL change the authorization. The authorization's scope SHALL be
filtered again against the client as it stands, as at the device authorization request, and the page and the
approval SHALL use the filtered scope. Otherwise the response SHALL be
the device confirmation page, whatever the client's consent setting and the user's stored consent. Allow on
that page SHALL judge the confirmation again, answering with any outcome other than the page, and otherwise
SHALL, in one transaction: mark the authorization approved while it is pending and unexpired, else change
nothing and answer with the expired page; for a client that asks for consent, store the union of the stored
scopes and the scopes the page showed when that union covers the effective scopes, else change nothing and
show the page again; create a sign-in of the session for the client with the authorization's scope, the
session's authentication time, methods and factor kinds, valid until the authorization expires; and record a
`device.approve` event with the user as actor and target, the client as related object and the scope as
detail. Deny SHALL mark a pending, unexpired authorization denied and change nothing else; a Deny of an authorization
no longer pending or expired SHALL change nothing and SHALL be answered with the expired page. The account choice SHALL NOT
apply.

#### Scenario: Not signed in
- **WHEN** alice's browser holds no session for `kubectl` and opens the confirmation of a pending authorization of `kubectl`
- **THEN** the response redirects to `/login` with `/device/confirm?id=…` as return target, and the authorization stays pending

#### Scenario: Client requirement
- **WHEN** `kubectl` has `require_second_factor` on and alice, who has a TOTP secret, holds a session for `kubectl` of `password`
- **THEN** the confirmation redirects to the step-up with the confirmation as return target

#### Scenario: Not admitted
- **WHEN** `kubectl` lists the group `ops` and bob, who is not a member, opens the confirmation holding a session for `kubectl`
- **THEN** the response is the 403 page offering to sign out, and the authorization stays pending

#### Scenario: Implicit client still asks
- **WHEN** `kubectl` has `implicit_consent` on and alice opens the confirmation holding a valid session for `kubectl`
- **THEN** the response is the device confirmation page, and no code or token is issued until she chooses Allow

#### Scenario: Allowed
- **WHEN** alice chooses Allow on the confirmation page for `kubectl`'s authorization for `openid offline_access`
- **THEN** the authorization is approved, a sign-in of her session for `kubectl` exists with scope `openid offline_access`, and a `device.approve` event names her as actor and target and `kubectl` as related object

#### Scenario: Consent stored
- **WHEN** `notes-cli` asks for consent, alice has never allowed it, and she chooses Allow on its confirmation page showing Email
- **THEN** her stored consent for `notes-cli` is `email openid`

#### Scenario: Denied
- **WHEN** alice chooses Deny on the confirmation page
- **THEN** the authorization is denied, and no sign-in, consent or audit event is stored

#### Scenario: Forwarded confirmation link
- **WHEN** mallory enters her own pending authorization's user code at `/device` and sends the `/device/confirm?id=…` she is redirected to to alice, who opens it in her browser
- **THEN** alice's browser is redirected to `/device`, and the authorization stays pending and bound to mallory's browser

#### Scenario: refresh_token taken away meanwhile
- **WHEN** `kubectl`'s authorization for `openid offline_access` is pending, `refresh_token` is removed from `kubectl`, and alice chooses Allow
- **THEN** the page showed no Stay signed in row, and the sign-in made has scope `openid`

#### Scenario: Deny after another browser allowed
- **WHEN** alice's confirmation page is open in two tabs, she chooses Allow in one and then Deny in the other
- **THEN** the authorization stays approved and the second answer is the expired page

#### Scenario: Allowed twice
- **WHEN** two browsers choose Allow on the confirmation of one authorization at the same time
- **THEN** one approves it, the other is answered with the expired page, and one sign-in exists

#### Scenario: Expired while the page was open
- **WHEN** alice chooses Allow eleven minutes after the authorization was started
- **THEN** the response is the expired page and nothing is stored

### Requirement: Device access token request
The token endpoint SHALL accept the device grant with a `device_code`, answering in this order: a device code
naming no stored authorization of the calling client with `invalid_grant`; an expired authorization with
`expired_token`; a poll less than 5 seconds after the authorization's last admitted poll with `slow_down`,
decided so that concurrent polls admit at most one; a pending authorization with `authorization_pending`; a
denied one with `access_denied`; an approved one with the exchange of the sign-in made at its approval, under
the rules of an authorization code exchange without redirect URI and code verifier: the first SHALL answer as
a code exchange does, the ID token without `nonce`; every later one SHALL be refused with `invalid_grant` and
SHALL revoke the sign-in; a sign-in that has ended SHALL be refused with `invalid_grant`. The sign-in SHALL
then be one of the confirming browser's session for the client under every rule for sign-ins, its first
exchange standing for the code exchange. Device authorizations SHALL be deleted by a periodic purge once their
expiry is more than one hour past.

#### Scenario: Waiting
- **WHEN** `kubectl` polls with the device code of a pending authorization, 5 seconds after its previous poll
- **THEN** the response is 400 with `authorization_pending`

#### Scenario: Polling too fast
- **WHEN** `kubectl` polls 2 seconds after its previous poll
- **THEN** the response is 400 with `slow_down`

#### Scenario: Two pollers
- **WHEN** two polls with one device code arrive at once at two replicas
- **THEN** at most one is answered other than `slow_down`

#### Scenario: Tokens after Allow
- **WHEN** alice allowed `kubectl`'s authorization from her session for `kubectl` made with her password and authenticator code, and `kubectl` polls
- **THEN** the response carries an access token, an ID token whose `sid` is that session's id, `amr` `["pwd","otp","mfa"]` and no `nonce`, and a refresh token

#### Scenario: Polled again after the tokens
- **WHEN** `kubectl` polls again with the device code that gave it tokens
- **THEN** it is refused with `invalid_grant`, and the refresh token it was given no longer works

#### Scenario: Denied
- **WHEN** alice chose Deny and `kubectl` polls
- **THEN** the response is 400 with `access_denied`

#### Scenario: Expired
- **WHEN** `kubectl` polls 30 seconds after its authorization expired
- **THEN** the response is 400 with `expired_token`

#### Scenario: Another client's device code
- **WHEN** the client `tv` polls with a device code issued to `kubectl`
- **THEN** it is refused with `invalid_grant`

#### Scenario: Session ended before the poll
- **WHEN** alice allowed `kubectl` for `openid`, and ends her session for `kubectl` in My profile before `kubectl` polls
- **THEN** the poll is refused with `invalid_grant`

#### Scenario: Ended from My profile
- **WHEN** `kubectl` holds a refresh token of alice's device sign-in for `openid offline_access`, and she ends her session for `kubectl` in My profile
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Replayed after expiry
- **WHEN** `kubectl` polls again with the device code that gave it tokens, 30 seconds after the authorization expired
- **THEN** the response is 400 with `expired_token`

#### Scenario: Purged
- **WHEN** the purge runs two hours after an authorization expired
- **THEN** that authorization is deleted

## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, the device authorization endpoint included, and exactly the
features the provider supports: response type `code`, response mode `query`, the grant types
`authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`,
the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `select_account`, `consent`), the offered languages as
`ui_locales_supported`, the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`

#### Scenario: Device authorization endpoint
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org` and the discovery document is requested
- **THEN** `device_authorization_endpoint` is `https://www.idp.acmealias.org/oauth2/device_authorization`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

#### Scenario: Prompt values
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login`, `select_account` and `consent`

#### Scenario: Supported languages
- **WHEN** the discovery document is requested
- **THEN** `ui_locales_supported` is exactly `en` and `de`

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, whether its users' consent is implicit, and optional token lifetimes. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token`, `client_credentials` and the device grant
`urn:ietf:params:oauth:grant-type:device_code`; `refresh_token` SHALL require `authorization_code` or the
device grant, and `client_credentials` SHALL require a confidential client. A client SHALL be
accepted without redirect URIs whatever its grant types; it cannot complete an authorization, since no
`redirect_uri` matches. A lifetime outside its bounds SHALL be refused. Invalid settings SHALL be refused
naming the field.

#### Scenario: Plain http redirect
- **WHEN** a client is saved with the redirect URI `http://wiki.example.org/callback`
- **THEN** it is refused naming the redirect URIs

#### Scenario: Public client with client credentials
- **WHEN** a public client is saved with the grant type `client_credentials`
- **THEN** it is refused naming the grant types

#### Scenario: Client without redirect URIs
- **WHEN** the client `notes`, allowed `authorization_code`, is saved without redirect URIs and then requested at `/oauth2/authorize` with `redirect_uri=https://notes.example.org/cb`
- **THEN** it is saved, and the authorization request is answered with an error page and no redirect

#### Scenario: Device client
- **WHEN** the public client `kubectl` is saved with the grant types `urn:ietf:params:oauth:grant-type:device_code` and `refresh_token` and no redirect URIs
- **THEN** it is saved

#### Scenario: Refresh alone
- **WHEN** a client is saved with the grant type `refresh_token` alone
- **THEN** it is refused naming the grant types

### Requirement: UserInfo
`GET` and `POST /oauth2/userinfo` with an access token in the `Authorization: Bearer` header SHALL return
`sub` and the claims of the token's scopes, read from the directory at the time of the request. A missing,
invalid or expired token, a token issued by client credentials, a token whose client no longer exists, was
created after the token was issued or allows neither `authorization_code` nor the device grant, an inactive user and a user
the client no longer admits SHALL be answered with 401 and `WWW-Authenticate: Bearer error="invalid_token"`.

#### Scenario: Disabled user
- **WHEN** alice's account is disabled and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Device-only client
- **WHEN** `kubectl`, allowed only the device grant and `refresh_token`, calls userinfo with alice's unexpired access token
- **THEN** the response is 200 with her claims

### Requirement: Introspection
`POST /oauth2/introspect` SHALL be available to confidential clients only. It SHALL answer `active: true`
with `sub`, `client_id`, `scope`, `exp`, `iat` and `token_type` for an unexpired access token of the idp and
for a refresh token of the calling client, after checking the user's activity and admission as at a
refresh and that the token's client still exists, was created before the token and still allows the grant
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

### Requirement: Refused token requests
A refused token request or device authorization request SHALL be logged with its error code, its reason,
its grant type when that is one the token endpoint supports, and its client when the request identified an
existing client; `invalid_client` at warning level. A device authorization request refused by its limit per
client address SHALL be logged once per address and limit window, without a client. A sign-in
revoked by a refused token request or a refused admin sign-in SHALL be logged with the reason, the client
that presented the code or token, and the user. These lines SHALL carry nothing else taken from the
request.

#### Scenario: Wrong client secret
- **WHEN** `wiki` exchanges a code at `POST /oauth2/token` with a wrong `client_secret`
- **THEN** the refusal is logged with `invalid_client` and `wiki`, and the log contains neither the submitted secret nor the code

#### Scenario: Unknown client id
- **WHEN** a token request names a `client_id` that matches no client
- **THEN** the refusal is logged without that `client_id`

#### Scenario: Code presented by another client
- **WHEN** `grafana` presents an authorization code issued to `wiki` for alice
- **THEN** the request is refused with `invalid_grant`, and the revoked sign-in is logged with `grafana` as presenter and alice's user id

#### Scenario: Replayed refresh token
- **WHEN** a replaced refresh token of alice's sign-in at `wiki` is presented
- **THEN** the revoked sign-in is logged with the reason that the refresh token was already used

#### Scenario: Device authorization with a wrong secret
- **WHEN** `deploy-cli` posts a device authorization request with a wrong secret
- **THEN** the refusal is logged at warning level with `invalid_client` and `deploy-cli`, and the log does not contain the secret

#### Scenario: Device authorizations over the limit
- **WHEN** 100 device authorization requests arrive from one client address within a minute
- **THEN** one refusal by the limit is logged

#### Scenario: Device poll
- **WHEN** `kubectl` polls with the device code of a pending authorization
- **THEN** the refusal is logged with `authorization_pending`, the device grant and `kubectl`, and the log does not contain the device code

### Requirement: Effective sign-in requirement
Every target of a sign-in SHALL have an effective requirement: the server's sign-in setting tightened
by the application, never loosened. For a directory client it SHALL be: a second factor required
while `second_factor_required` or the client's `require_second_factor` is on; as methods, the server's
`second_factor_methods`, narrowed to the client's `second_factor_methods` when that is not empty;
user verification asked of a passkey while `second_factor_user_verification` or the client's
`require_user_verification` is on; a passkey alone accepted while `passkey_first_factor` is on and the
client's `refuse_passkey_alone` is off; and the mail fallback accepted while `mail_fallback` is on and
the client's `refuse_mail_fallback` is off. The built-in admin client `idp-admin`, and with it the
admin app, SHALL require a second factor unless `admin_require_second_factor`, which only configuration
sets, is false, and SHALL be tightened in the same way by the setting's fields
`admin_second_factor_methods`, `admin_require_user_verification`, `admin_refuse_passkey_alone` and
`admin_refuse_mail_fallback`. A device confirmation (`/device/confirm?id=…`) of a stored, unexpired device
authorization SHALL have the effective requirement of that authorization's client. My profile, its API and
every return target of the sign-in flow that is neither an authorization request nor such a device
confirmation SHALL have the server's setting itself as requirement. An authorization
request with `mfa` in `acr_values` SHALL additionally require a second factor. A requirement SHALL be
unmeetable when it requires a second factor while it has no method, accepts no passkey alone and
accepts no mail fallback, and, whatever else it accepts, when the application's own non-empty method
list shares no method with the server's. A client that narrows the methods without requiring a second
factor SHALL have only its methods offered and counted.

#### Scenario: Application stricter than the server
- **WHEN** `second_factor_required` is off, GitLab has `require_second_factor` on, and bob holds a session of `password`
- **THEN** his authorization for GitLab does not issue a code, and his authorization for wiki does

#### Scenario: Application cannot loosen
- **WHEN** `second_factor_required` is on and Harbor has `require_second_factor` off
- **THEN** Harbor's effective requirement requires a second factor

#### Scenario: Methods narrowed
- **WHEN** a second factor is required, `second_factor_methods` is `[totp, passkey]`, Harbor's is `[passkey]`, and alice holds a session of `password totp`
- **THEN** her session does not meet Harbor's requirement and meets wiki's

#### Scenario: User verification asked
- **WHEN** GitLab has `require_second_factor` and `require_user_verification` on, and alice holds a session of `password passkey` from her security key touched without a PIN
- **THEN** her session does not meet GitLab's requirement, and a session of `password passkey passkey_uv` would

#### Scenario: Passkey alone refused
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and erin holds a session of `passkey_alone`
- **THEN** her session does not meet Harbor's requirement and meets wiki's

#### Scenario: Admin app requires a second factor
- **WHEN** `second_factor_required` is off and alice, who has a TOTP secret, holds a session of `password`
- **THEN** her session meets My profile's requirement and does not meet the admin app's

#### Scenario: Admin app made stricter
- **WHEN** `admin_second_factor_methods` is `[passkey]` and alice holds a session of `password totp`
- **THEN** her session does not meet the admin app's requirement

#### Scenario: My profile takes the server's setting
- **WHEN** `second_factor_required` is on and bob, who holds no second factor, signs in at `/login?return=/profile/security`
- **THEN** the sign-in adds a second factor before it creates his session

#### Scenario: Device confirmation takes the client's
- **WHEN** `second_factor_required` is off, `kubectl` has `require_second_factor` on, and bob, who holds no second factor, signs in at `/login?return=/device/confirm?id=…` for a pending authorization of `kubectl`
- **THEN** the sign-in adds a second factor before it creates his session for `kubectl`

#### Scenario: Unmeetable after the server narrowed
- **WHEN** Harbor's `second_factor_methods` is `[passkey]`, `mail_fallback` is on, and the server's `second_factor_methods` is set to `[totp]`
- **THEN** Harbor's effective requirement is unmeetable

#### Scenario: Server asks user verification
- **WHEN** `second_factor_user_verification` is on, a second factor is required, and alice holds a session of `password passkey`
- **THEN** her session meets neither My profile's nor wiki's requirement, and a session of `password passkey passkey_uv` meets both

#### Scenario: Break-glass for the admin app
- **WHEN** `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` is set, `second_factor_required` is off, and alice holds a session of `password`
- **THEN** her session meets the admin app's requirement
