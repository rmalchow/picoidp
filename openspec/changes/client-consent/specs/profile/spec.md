## ADDED Requirements

### Requirement: Own consents
`GET /api/me/consents` SHALL list the caller's stored consents, each with the client's id, display name
and logo URL, the consented scopes and when consent was last given, ordered by name.
`DELETE /api/me/consents/{client}` SHALL withdraw the caller's consent to that client and, in the same
transaction, revoke every sign-in of the caller to that client; it SHALL be answered with 404 when the
caller holds no consent to it, and SHALL leave every other user's consent unchanged. The Security section
SHALL list the consents under "Applications you allowed", each with its logo, name, what the scopes give
in the words of the consent page, and "Remove access" asking for confirmation, and SHALL say when there
is none. A client whose consent is implicit SHALL be listed while a consent to it is stored.

#### Scenario: Listed
- **WHEN** alice allowed `wiki` `openid profile email` and opens Security
- **THEN** "Applications you allowed" lists `Company Wiki` with her name, username and email address

#### Scenario: Withdrawn
- **WHEN** alice holds a consent to `wiki` and a refresh token of `wiki`, and confirms "Remove access" for `wiki`
- **THEN** her consent is gone, `wiki`'s next refresh is refused with `invalid_grant`, and her next sign-in to `wiki` asks for consent

#### Scenario: Another user's consent
- **WHEN** alice deletes `/api/me/consents/{wiki}` while only bob holds a consent to `wiki`
- **THEN** the response is 404 and bob's consent is unchanged
