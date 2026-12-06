## MODIFIED Requirements

### Requirement: Return target
The page a sign-in returns to SHALL be taken from the `return` parameter only when it is a path on the
idp's own origin: starting with a single `/`, without scheme or host, and containing no backslash, no dot
segment and no control character, whether raw or percent-decoded. Any other value SHALL be replaced by
`/profile/`. The redirect SHALL carry the accepted value unchanged. A link from a sign-in page back
to `/login` SHALL carry `return` only when the page has a target.

#### Scenario: Foreign target
- **WHEN** `/login?return=//evil.example/` is signed in through
- **THEN** the response redirects to `/profile/`

#### Scenario: Backslash behind a dot segment
- **WHEN** `/login?return=/./%5Cevil.example` is signed in through
- **THEN** the response redirects to `/profile/`

#### Scenario: Own path with a query
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki` is signed in through
- **THEN** the response redirects to `/oauth2/authorize?client_id=wiki`

#### Scenario: No target, no parameter
- **WHEN** `/signup` is opened without `return`
- **THEN** its "Back to sign in" link points at `/login`
