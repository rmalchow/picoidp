## MODIFIED Requirements

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, and the list of fields the caller may change; that list SHALL NOT contain
the email. It SHALL also return
`admin_url`, the absolute URL of the admin app, when the caller holds at least one ACL entry through any of
their principals, and SHALL omit it otherwise. `PATCH /api/me` SHALL apply the
fields it carries under the self-service rule of access-control: an update containing any field the caller
may not change SHALL be refused with 403 as a whole. An update that would change the caller's email
SHALL be refused that way whatever the caller holds, naming the field. Values SHALL be validated by the directory's rules, a
refused value named by field, a uniqueness conflict answered with 409. A successful update SHALL be
recorded with the caller as actor and SHALL return the updated profile.

#### Scenario: Own names
- **WHEN** `alice`, holding no entry, patches her display name to `Alice Smith`
- **THEN** the response is her profile with display name `Alice Smith`, and a `user.update` event names `alice` as actor

#### Scenario: Email without write
- **WHEN** `alice`, holding no entry, patches her display name and email in one request
- **THEN** the request is refused with 403 and neither field changes

#### Scenario: Verification state
- **WHEN** `dave`, whose email is not verified, requests `GET /api/me`
- **THEN** the response gives his email as not verified, and a `PATCH /api/me` naming the verification state is refused and changes nothing

#### Scenario: Email with write
- **WHEN** `alice` holds `write` on herself and patches her email
- **THEN** the request is refused with 403 naming `email`, the email is unchanged, and `GET /api/me` lists `username` but not `email` among her changeable fields

#### Scenario: Unchanged email sent back
- **WHEN** `alice`, holding no entry, patches her display name together with her current username and email
- **THEN** the display name changes

#### Scenario: Administrator
- **WHEN** `IDP_ADMIN_URL` is unset, `IDP_BASE_URL` is `https://www.idp.acmealias.org`, and carol's group holds `read` on a folder
- **THEN** carol's `GET /api/me` carries `admin_url` `https://www.idp.acmealias.org/admin/`

#### Scenario: No entries
- **WHEN** `alice`'s principals hold no ACL entry
- **THEN** her `GET /api/me` carries no `admin_url`

### Requirement: Email in the profile app
The profile app SHALL show the user's email as text, never as an input, with a hint that only an
administrator changes it, and SHALL show whether it is verified, read-only.

#### Scenario: Editing names
- **WHEN** `alice`, holding `write` on herself, opens the Profile section and starts editing
- **THEN** her username is an input, and her email is text with the hint "Only an administrator can change this."

#### Scenario: Viewing
- **WHEN** `alice`, holding no entry, opens the Profile section without editing
- **THEN** her email is text with the hint "Only an administrator can change this."

#### Scenario: Unverified shown
- **WHEN** `dave`, whose email is not verified, opens the Profile section
- **THEN** his email carries a "Not verified" mark and nothing offers to verify it

#### Scenario: Verified shown
- **WHEN** `alice`, whose email is verified, opens the Profile section
- **THEN** her email carries a "Verified" mark
