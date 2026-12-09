## MODIFIED Requirements

### Requirement: Client administration
Creating a confidential client and `POST /api/clients/{id}/secret` SHALL return the client's new secret
in that response only; rotating the secret of a public client SHALL be refused with 409.
A client SHALL carry `send_groups`, whether it sends the groups claim, true unless created with `false`,
`implicit_consent`, whether its users are never asked for consent, false unless created with `true`, and
`ask_every_time`, whether a signed-in user is asked which account to use, false unless created with `true`.
`GET /api/clients/{id}/principals` SHALL list the client's principals as rows, each with the principal's
id and kind and when it was added, newest first, paged by the listing cursor with `after` naming a
principal, as `{items, next, total}`; `kind`, repeatable, SHALL keep principals of those kinds, and `q`
SHALL keep principals the caller can read that match it as search matches them.
`POST /api/clients/{id}/principals` SHALL add the user, group or folder the body names to the client's
principals, changing nothing when it is already listed; a client named as principal SHALL be answered with
422. `DELETE /api/clients/{id}/principals/{principal}` SHALL remove one principal, and SHALL be answered
with 404 when it is not listed. Both SHALL answer with the client.

#### Scenario: New client asks for consent
- **WHEN** an administrator creates the client `notes` without `implicit_consent`
- **THEN** `GET` of `notes` answers `"implicit_consent": false`

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on `wiki` rotates its secret
- **THEN** the response carries the new secret, and a later `GET` of `wiki` does not

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` and `read` on `staff/engineering` posts `{"principal_id": "<staff/engineering>"}` to `/api/clients/{wiki}/principals`
- **THEN** the response is 200, and `GET /api/clients/{wiki}/principals` lists a row naming `staff/engineering` with kind `folder`

#### Scenario: Added twice
- **WHEN** `wiki` lists `wiki-editors` and an administrator holding `write` on `wiki` and `read` on `wiki-editors` adds it again
- **THEN** the response is 200, `wiki` lists `wiki-editors` once, and no event is recorded

#### Scenario: Unreadable principal removed
- **WHEN** `wiki` lists `wiki-editors`, and an administrator holding `write` on `wiki` but not `read` on `wiki-editors` deletes `/api/clients/{wiki}/principals/{wiki-editors}`
- **THEN** the response is 200 and `wiki` no longer lists `wiki-editors`

#### Scenario: Concurrent edits kept
- **WHEN** `wiki` lists `wiki-editors`, one administrator adds `staff/engineering` and another, from an earlier read, removes `wiki-editors`
- **THEN** `wiki` lists exactly `staff/engineering`

#### Scenario: Removing an unlisted principal
- **WHEN** `wiki` does not list carol and an administrator holding `write` on `wiki` deletes `/api/clients/{wiki}/principals/{carol}`
- **THEN** the response is 404

#### Scenario: Client as principal
- **WHEN** an administrator holding `write` on `wiki` and `read` on the client `crm` adds `crm` to the principals of `wiki`
- **THEN** the response is 422 naming `principal_id`, and `wiki` is unchanged

#### Scenario: Principals listed, readable or not
- **WHEN** carol, holding `read` on `wiki` and on `staff/engineering` but not on the group `wiki-editors`, requests `GET /api/clients/{wiki}/principals` while `wiki` lists both, `wiki-editors` added last
- **THEN** the rows are `wiki-editors` with kind `group`, then `staff/engineering` with kind `folder`, the total is 2, and no name is returned

#### Scenario: Principals filtered by text
- **WHEN** carol, as above, requests `GET /api/clients/{wiki}/principals?q=edit`
- **THEN** no row is returned, since the only matching principal is one she cannot read

#### Scenario: Groups sent by default
- **WHEN** an administrator creates the client `crm` without naming `send_groups`
- **THEN** `GET` of `crm` answers `"send_groups": true`
