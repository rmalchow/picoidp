## ADDED Requirements

### Requirement: Allowed applications
`GET /api/me/consents` SHALL list the caller's stored consents to clients that ask for consent, each
with the client's object id, client id, name and, when it has a logo, logo URL, the consented scopes
and when they last grew, ordered by name. `DELETE /api/me/consents/{id}`, `{id}` being the client's
object id as listed, SHALL withdraw the caller's consent to that client and, in the same transaction,
revoke every sign-in of the caller to that client, leaving the caller's sessions unchanged; it SHALL be
answered with 404 when the caller holds no listed consent to that client, and SHALL leave every other
user's consent unchanged. The Security section SHALL list the consents under "Allowed apps", each with
its logo or the generic application icon, its name, one icon per consented scope except `openid`,
named to assistive technology as the consent page's rows, the date, and "Revoke", which asks for
confirmation; it SHALL say when there is none.

#### Scenario: Listed
- **WHEN** alice allowed `notes` `openid profile email offline_access` and opens Security
- **THEN** "Allowed apps" lists `Notes` with the icons for Name, Email and Stay signed in, the date, and "Revoke"

#### Scenario: Revoked
- **WHEN** alice holds a consent to `notes`, a refresh token of `notes` and a session for `notes`, and confirms "Revoke" for `notes`
- **THEN** her consent is gone, `notes`'s next refresh is refused with `invalid_grant`, her session for `notes` is valid, and her next authorization for `notes` shows the consent page

#### Scenario: Implicit client not listed
- **WHEN** alice holds a consent to `notes` and `notes` is switched to implicit
- **THEN** `GET /api/me/consents` does not list `notes`, and `DELETE /api/me/consents/{notes}` is answered with 404

#### Scenario: Another user's consent
- **WHEN** alice deletes `/api/me/consents/{notes}` while only bob holds a consent to `notes`
- **THEN** the response is 404 and bob's consent is unchanged

#### Scenario: None
- **WHEN** bob, who has allowed no application, opens Security
- **THEN** "Allowed apps" says that there is none
