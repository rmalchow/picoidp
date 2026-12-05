## MODIFIED Requirements

### Requirement: Sign-up form
`/login` SHALL offer a link to `/signup` carrying its return target exactly when sign-up is open for its
scope. `GET /signup` SHALL show, while sign-up is open for its return target's scope, a form taking a
username, an email address, an optional display name defaulting to the username, and the password twice;
otherwise it SHALL redirect to `/login` with the same return target. `POST /signup` SHALL be refused with
403 and send nothing while sign-up is closed for the scope. It SHALL apply the directory's rules for users
and the rules for a new password, refuse two differing passwords and a username another user has, and
answer a refusal with the form, the values kept except the passwords and any value over its maximum
under the form request limits, and the refusal at its field.
Otherwise it SHALL email a sign-up link to the address and answer with a page saying so, identically
whether or not the address belongs to a user. It SHALL create no user.

#### Scenario: Link offered
- **WHEN** sign-up is open for crm and `/login?return=/oauth2/authorize?client_id=crm…` is served
- **THEN** the page links to `/signup?return=` followed by the same return target

#### Scenario: Link not offered
- **WHEN** sign-up is closed for the default and `/login` is served
- **THEN** the page offers no sign-up

#### Scenario: Taken username
- **WHEN** `alice` exists and `alice` is posted to `/signup` with a valid address and password
- **THEN** the form is shown again with the address kept and the username refused as taken, and no email is sent

#### Scenario: Known address not revealed
- **WHEN** `alice@example.org` belongs to alice and `nina` with `alice@example.org` is posted to `/signup`
- **THEN** the answer is the same as for an unknown address, and the link is emailed to `alice@example.org`

#### Scenario: Nothing reserved
- **WHEN** `nina` is posted to `/signup` and the link is never used
- **THEN** no user `nina` exists, and `nina` may still be chosen by anyone

#### Scenario: Closed meanwhile
- **WHEN** the form is posted after sign-up was closed for its scope
- **THEN** the response is 403 and no email is sent

#### Scenario: Over-long username not kept
- **WHEN** a username of 5000 characters is posted to `/signup` with a valid address and password
- **THEN** the form is shown again with the username field empty and refused as too long, the address kept, and no email is sent
