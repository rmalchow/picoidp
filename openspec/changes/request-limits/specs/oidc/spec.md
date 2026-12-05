## MODIFIED Requirements

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme, before
the hint is checked or a client is looked up, and nothing SHALL end; an `id_token_hint` SHALL be bounded
by the request's own limits alone. A post-logout redirect URI SHALL be honoured only when it is registered for the client named by
the hint or by `client_id`, which SHALL agree when both are given; otherwise the response SHALL be an error
page and nothing SHALL end. An ID token hint SHALL be accepted only when signed by a published key of the
idp, expired or not; a hint that is not accepted SHALL be answered with an error page, and nothing SHALL
end. When the hint names the current session, the session SHALL end without asking;
otherwise a signed-in user SHALL be asked to confirm with a form protected like every sign-out form.
Ending SHALL delete the session, revoke every sign-in made in it, clear the session cookie and redirect to
the post-logout redirect URI with `state`, or to `/login` without one.

#### Scenario: Logout with a hint
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her current session, its registered post-logout URI and `state=abc`
- **THEN** her session ends, `wiki`'s refresh token from that session is refused, and the response redirects to that URI with `state=abc`

#### Scenario: Unregistered post-logout URI
- **WHEN** a logout request names `post_logout_redirect_uri=https://evil.example/`
- **THEN** the response is an error page and the session remains

#### Scenario: Forged hint
- **WHEN** a logout request carries an `id_token_hint` not signed by a published key of the idp
- **THEN** the response is an error page and the session remains

#### Scenario: No hint
- **WHEN** a signed-in user opens `/oauth2/logout` without `id_token_hint`
- **THEN** the response is a page asking to confirm the sign-out, and the session remains until confirmed

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

### Requirement: Protocol responses
The token, userinfo, revocation and introspection endpoints SHALL answer JSON with
`Cache-Control: no-store`, errors as an `error` code with an optional `error_description`. The discovery,
JWKS, token, userinfo, revocation and introspection endpoints SHALL NOT use the session cookie, SHALL allow
requests from any origin without credentials, and SHALL answer CORS preflight requests. The token,
revocation and introspection endpoints SHALL read a body of at most 64 KiB and SHALL answer a larger one
with 400 and `invalid_request`. The authorization
and logout endpoints SHALL answer with the headers of the server-rendered pages.

#### Scenario: Browser app preflight
- **WHEN** an `OPTIONS /oauth2/token` request arrives with `Origin: https://spa.example.org`
- **THEN** the response allows the origin `*` and the method `POST`, and does not allow credentials

#### Scenario: Token response not cached
- **WHEN** a code is exchanged
- **THEN** the response carries `Cache-Control: no-store`

#### Scenario: Oversized token request
- **WHEN** a token request with a body of 100 KiB arrives
- **THEN** it is refused with 400 and `invalid_request`, and no client is looked up
