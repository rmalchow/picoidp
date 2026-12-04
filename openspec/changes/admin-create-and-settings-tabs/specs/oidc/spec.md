## MODIFIED Requirements

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, a groups-claim mode and optional token lifetimes. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token` and `client_credentials`; `refresh_token` SHALL require
`authorization_code`, and `client_credentials` SHALL require a confidential client. A client SHALL be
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
