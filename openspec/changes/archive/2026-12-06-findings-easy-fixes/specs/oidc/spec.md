## MODIFIED Requirements

### Requirement: Authorization request
`GET /oauth2/authorize` SHALL first identify the client by `client_id` and the `redirect_uri`, compared as
exact strings with the client's registered redirect URIs. An unknown client, or a missing or unregistered
redirect URI, SHALL be answered with an error page and never with a redirect. Every other problem SHALL be
answered by redirecting to the redirect URI with `error`, the request's `state` and `iss`: a response type
other than `code`, a scope without `openid`, a missing code challenge or a method other than `S256`, a
client not allowed `authorization_code`, a request object, a parameter given more than once, a
`response_mode` other than `query`, and a request too long to survive the sign-in.
Unknown scopes SHALL be ignored; `offline_access` SHALL be dropped unless the client is allowed
`refresh_token`. There SHALL be no consent step.

#### Scenario: Unregistered redirect URI
- **WHEN** the client `wiki` is requested with `redirect_uri=https://evil.example/cb`
- **THEN** the response is an error page and no response redirects to `evil.example`

#### Scenario: Missing PKCE
- **WHEN** the client `wiki` is requested without `code_challenge` and with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Unknown scope
- **WHEN** the client `wiki` requests `openid email calendar`
- **THEN** the authorization proceeds with the scopes `openid email`

#### Scenario: Repeated parameter
- **WHEN** the client `wiki` is requested with `scope` given twice and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Unsupported response mode
- **WHEN** the client `wiki` is requested with `response_mode=form_post`
- **THEN** the response redirects to the redirect URI with `error=invalid_request`
