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
end. A signed-in user SHALL always be asked, with a form protected like every sign-out form, hint or no hint:
to sign out, and, when the request names a client, to stay signed in. Signing out SHALL delete the
session, revoke every sign-in made in it and clear the session cookie; staying signed in SHALL revoke
only the named client's sign-ins made in the session, keep the session and redirect to My profile
(`/profile/`). Signing out SHALL then redirect to the post-logout redirect URI with `state`, or to
`/login` without one.

#### Scenario: Logout with a hint
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her current session, its registered post-logout URI and `state=abc`, and she chooses "Sign out"
- **THEN** her session ends, `wiki`'s refresh token from that session is refused, and the response redirects to that URI with `state=abc`

#### Scenario: Stay signed in
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her current session and its registered post-logout URI, and she chooses "Stay signed in"
- **THEN** her session remains and `crm` lets her in without a sign-in, `wiki`'s refresh token from that session is refused, and the response redirects to `/profile/`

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
