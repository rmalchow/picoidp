## MODIFIED Requirements

### Requirement: Caller identity
`GET /api/session` SHALL return the caller's id, username, display name and avatar URL, the absolute URL of
the profile app, the server's version, `brand` as `GET /api/me` carries it (the default theme's wordmark and
logo URL), and the caller's roots: every object targeted by an ACL entry of one of the caller's
principals that does not lie below the target of such an entry that is recursive, each with the folders
above it, from the root down. `PATCH /api/session` with `{"locale": …}` SHALL store the caller's language as
`PATCH /api/me` does, setting the browser's pick on the host that serves the request, and SHALL answer 204;
any value other than an offered language SHALL be refused with 422 naming `locale`. It needs no permission.

#### Scenario: Delegated administrator
- **WHEN** carol holds a recursive `credentials` on `staff/engineering`, a recursive `read` on `staff`, and a non-recursive `members` on the group `wiki-editors` in the root folder
- **THEN** her roots are `staff` and `wiki-editors`

#### Scenario: Nothing granted
- **WHEN** a user whose principals hold no entry requests `GET /api/session`
- **THEN** the roots are empty

#### Scenario: Roots located
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests `GET /api/session`
- **THEN** his one root is `engineering`, with the root folder and `staff` above it

#### Scenario: Version
- **WHEN** the server was built as `v0.2.1` and an administrator requests `GET /api/session`
- **THEN** the response carries `version` `v0.2.1`

#### Scenario: Brand without a logo
- **WHEN** the default theme has the wordmark `ACME` and no logo, and an administrator requests `GET /api/session`
- **THEN** the response carries `brand` with `wordmark` `ACME` and no `logo_url`

#### Scenario: Own language from the admin app
- **WHEN** `IDP_ADMIN_URL` is set and carol, holding only `read` on `staff`, sends `PATCH /api/session` `{"locale":"de"}` to the admin host
- **THEN** the response is 204 and sets `__Host-idp_lang=de` for the admin host, carol's language is `de`, her update time is unchanged, and no event is recorded
