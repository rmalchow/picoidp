## MODIFIED Requirements

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, the list of fields the caller may change, the server's version, `brand`: the default
theme's wordmark (empty when unset) and the URL of its logo (none without one), and `language`, the app's
language for the requesting browser (platform, App languages); that list SHALL NOT contain the email. It SHALL also return
`admin_url`, the absolute URL of the admin app, when the caller holds at least one ACL entry through any of
their principals, and SHALL omit it otherwise. `PATCH /api/me` SHALL apply the
fields it carries under the self-service rule of access-control: an update containing any field the caller
may not change SHALL be refused with 403 as a whole. An update that would change the caller's email
SHALL be refused that way whatever the caller holds, naming the field. Values SHALL be validated by the directory's rules, a
refused value named by field, a uniqueness conflict answered with 409. A successful update SHALL be
recorded with the caller as actor and SHALL return the updated profile. `PATCH /api/me` SHALL also accept `locale`,
the caller's language, which needs no permission: an offered language SHALL be stored as the user's
language (authentication, Language of a user) and kept as the browser's pick as a pick on a page is
(authentication, Language picker), and the response's `language` SHALL be it; any other value SHALL be
refused with 422 naming `locale`.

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

#### Scenario: Brand
- **WHEN** the default theme has the wordmark `ACME` and a logo, and alice requests `GET /api/me`
- **THEN** the response carries `brand` with `wordmark` `ACME` and a `logo_url` under `/theme/default/logo` with a version parameter

#### Scenario: Own language
- **WHEN** alice, holding no entry, patches `{"locale":"de"}` from a browser sending `Accept-Language: en`
- **THEN** the response is her profile with `language` `de`, her language is `de`, her update time is unchanged, no event is recorded, and the response sets `__Host-idp_lang=de`

#### Scenario: Browser's own language chosen
- **WHEN** alice patches `{"locale":"en"}` from a browser sending `Accept-Language: en` and holding `__Host-idp_lang=de`
- **THEN** her language is `en` and the response deletes `__Host-idp_lang`

#### Scenario: Language of the browser, not the account
- **WHEN** alice, whose language is `de`, requests `GET /api/me` from a browser without a pick sending `Accept-Language: en`
- **THEN** the response carries `language` `en`

#### Scenario: Unoffered language
- **WHEN** alice patches `{"locale":"fr"}`
- **THEN** the request is refused with 422 naming `locale`, and her language is unchanged
