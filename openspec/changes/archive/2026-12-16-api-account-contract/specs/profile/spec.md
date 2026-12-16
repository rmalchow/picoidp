## MODIFIED Requirements

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, the list of fields the caller may change, the server's version, `brand`: the default
theme's wordmark (empty when unset), the URL of its logo (none without one), its accent (`#rrggbb`, lower case,
empty when unset) and the URL of its background image (none without one, and none when the theme has a background
preset), and `language`, the app's language for the requesting browser (platform, App languages); that list SHALL NOT
contain the email. It SHALL also return
`admin_url`, the absolute URL of the admin app, when the caller holds at least one ACL entry through any of
their principals, and SHALL omit it otherwise. `PATCH /api/me` SHALL apply the
fields it carries under the self-service rule of access-control: an update containing any field the caller
may not change SHALL be refused with 403 as a whole. An update that would change the caller's email
SHALL be refused that way whatever the caller holds, naming the field. Values SHALL be validated by the directory's rules, a
refused value named by field, a uniqueness conflict answered with 409. A successful update SHALL be
recorded with the caller as actor and SHALL return the updated profile. `PATCH /api/me` SHALL also accept `language`,
the caller's language, which needs no permission: an offered language SHALL be stored as the user's
language (authentication, Language of a user) and kept as the browser's pick as a pick on a page is
(authentication, Language picker), and the response's `language` SHALL be it; any other value SHALL be
refused with 422 naming `language` (Language field of the account API).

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

#### Scenario: Brand accent and background
- **WHEN** the default theme has the accent `#0b5cad` and a background image, and alice requests `GET /api/me`
- **THEN** `brand` carries `accent` `#0b5cad` and a `background_url` under `/theme/default/background` with a version parameter

#### Scenario: Brand without a background image
- **WHEN** the default theme has a background preset and no background image, and alice requests `GET /api/me`
- **THEN** `brand` carries `background_url` `null`

#### Scenario: Own language
- **WHEN** alice, holding no entry, patches `{"language":"de"}` from a browser sending `Accept-Language: en`
- **THEN** the response is her profile with `language` `de`, her language is `de`, her update time is unchanged, no event is recorded, and the response sets `__Host-idp_lang=de`

#### Scenario: Browser's own language chosen
- **WHEN** alice patches `{"language":"en"}` from a browser sending `Accept-Language: en` and holding `__Host-idp_lang=de`
- **THEN** her language is `en` and the response deletes `__Host-idp_lang`

#### Scenario: Language of the browser, not the account
- **WHEN** alice, whose language is `de`, requests `GET /api/me` from a browser without a pick sending `Accept-Language: en`
- **THEN** the response carries `language` `en`

#### Scenario: Unoffered language
- **WHEN** alice patches `{"language":"xx"}`
- **THEN** the request is refused with 422 naming `language`, and her language is unchanged

### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the browser holds a valid session for My profile, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly four sections, each under its own path, in this order: My
apps (`/profile/apps`, the default, listing the user's applications), Groups (`/profile/groups`), Profile
(`/profile/profile`) and Security (`/profile/security`), each starting with one page headline naming it, in
the same style in every section, above the section's cards. It SHALL contain no administration functions. Its primary colour SHALL
follow the default theme's accent as the admin app's does. The top bar SHALL show the default theme's brand
as the sign-in pages' top bar shows a theme's: always a logo, the theme's, its text alternative the wordmark
or else `PicoIDP`, or else the built-in logo; beside it the wordmark as text only when the theme sets one,
hidden on a narrow window; in the dark colour scheme a theme's logo on a light plate. The top bar SHALL show the
user's avatar and display name as one button that opens a menu offering, in this order, "Administration"
linking to the profile's `admin_url` and carrying the picked theme, only when the profile carries one, a
switch to the other colour theme labelled by the theme it switches to, and, set apart and last, "Sign
out", which ends the session for My profile and lands on the sign-in page; the top bar SHALL hold no other link to the admin app. Before
that button the top bar SHALL show the language menu (platform, App languages), storing a choice through
`PATCH /api/me`. When the
self-service API answers 401, the app SHALL send the browser to `/login` with the current path as the
return target.
`GET /account` SHALL redirect to `/profile/`.

#### Scenario: Deep link while signed out
- **WHEN** `GET /profile/security` arrives without a session cookie
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Entry page by file name
- **WHEN** `GET /profile/index.html` arrives without a session cookie
- **THEN** the response redirects to `/login`

#### Scenario: Stale asset
- **WHEN** `GET /profile/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Deep link while signed in
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for My profile
- **THEN** the response is the app's entry page

#### Scenario: Signed in to another application only
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for wiki and none for My profile
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Old account bookmark
- **WHEN** `GET /account` arrives
- **THEN** the response redirects to `/profile/`

#### Scenario: No applications
- **WHEN** a signed-in user whom no client with a launch URL admits opens `/profile/apps`
- **THEN** the section shows that no applications are available

#### Scenario: Administration in the user menu
- **WHEN** carol, whose `GET /api/me` carries `admin_url` `https://admin.idp.acmealias.org/admin/`, opens the profile app and its user menu
- **THEN** the menu's first item "Administration" links to `https://admin.idp.acmealias.org/admin/`, and the top bar outside the menu links nowhere but to `/profile/`

#### Scenario: No administration item
- **WHEN** alice, whose `GET /api/me` carries no `admin_url`, opens the profile app's user menu
- **THEN** the menu offers the theme switch and "Sign out" and no link to the admin app

#### Scenario: Theme logo in the top bar
- **WHEN** the default theme has the wordmark `ACME` and a logo, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `ACME` and the text `ACME` beside it, and not the built-in logo

#### Scenario: Wordmark without a logo
- **WHEN** the default theme has the wordmark `ACME` and no logo, and alice opens the profile app
- **THEN** the top bar shows the built-in logo and the text `ACME` beside it

#### Scenario: Logo without a wordmark
- **WHEN** the default theme has a logo and no wordmark, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `PicoIDP` and no text beside it

#### Scenario: Nothing set
- **WHEN** the default theme sets neither a wordmark nor a logo, and alice opens the profile app
- **THEN** the top bar shows the built-in logo, named `PicoIDP`, and no text beside it

#### Scenario: Accent in the profile app
- **WHEN** the default theme's accent is `#c64600` and alice opens the profile app in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600`

#### Scenario: Four sections
- **WHEN** alice opens the profile app
- **THEN** its tabs are My apps, Groups, Profile and Security, in that order

#### Scenario: One headline per section
- **WHEN** alice opens each of the four sections in turn
- **THEN** each starts with its name as the page headline, in the same size, weight and position

#### Scenario: Language chosen in My profile
- **WHEN** alice, reading My profile in English, chooses "Deutsch" in the top bar's language menu
- **THEN** the sections, menus and buttons turn German without a reload, and `PATCH /api/me` carries `{"language":"de"}`

## ADDED Requirements

### Requirement: Language field of the account API
`PATCH /api/me` SHALL accept `language` as the name of the caller's language. It SHALL also accept `locale` as an
alias: the same validation and the same effect, to be removed in a later change. When a request carries both,
`language` SHALL be used. A refused value SHALL be named by the field the request sent.

#### Scenario: Alias
- **WHEN** alice, holding no entry, patches `{"locale":"de"}`
- **THEN** her language is `de` and the response is her profile with `language` `de`

#### Scenario: Both names
- **WHEN** alice patches `{"language":"fr","locale":"de"}`
- **THEN** her language is `fr`

#### Scenario: Refused under the alias
- **WHEN** alice patches `{"locale":"xx"}`
- **THEN** the request is refused with 422 naming `locale`, and her language is unchanged
