## ADDED Requirements

### Requirement: Email change notice
When a user's email is changed, the idp SHALL mail the old address that the account's email was changed,
without naming the new address. A refused change SHALL send nothing.

#### Scenario: Old address told
- **WHEN** carol changes dave's email from `dave@example.org` to `dave@acmealias.org`
- **THEN** `dave@example.org` receives a mail saying the address of dave's account was changed, which does not contain `dave@acmealias.org`

#### Scenario: Refused change
- **WHEN** dora's change of dave's email is refused
- **THEN** no mail is sent
