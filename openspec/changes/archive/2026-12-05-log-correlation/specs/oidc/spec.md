## ADDED Requirements

### Requirement: Refused token requests
A refused token request SHALL be logged with its error code, its reason, its grant type when that is
one of the three supported, and its client when the request identified an existing client. A sign-in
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
