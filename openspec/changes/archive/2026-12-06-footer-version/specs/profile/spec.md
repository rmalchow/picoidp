## MODIFIED Requirements

### Requirement: Attributions link
Every section of the profile app SHALL end with a footer holding in this order "PicoIDP" followed by the
server's version, a link "Documentation" to
`/docs/`, a link "GitHub" with the GitHub mark to the project's public repository opening in a new
browsing context without opener or referrer, and a link "Attributions" to `/attributions`.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer in My apps
- **WHEN** alice opens `/profile/apps` on a server whose version is `v0.2.1`
- **THEN** the section ends with "PicoIDP v0.2.1", "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions`

#### Scenario: Short section
- **WHEN** alice opens a section whose content is shorter than the window
- **THEN** the footer sits at the bottom of the window, not directly under the content

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, the list of fields the caller may change, and the server's version; that list SHALL NOT contain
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

#### Scenario: Version
- **WHEN** the server was built as `v0.2.1` and alice requests `GET /api/me`
- **THEN** the response carries `version` `v0.2.1`
