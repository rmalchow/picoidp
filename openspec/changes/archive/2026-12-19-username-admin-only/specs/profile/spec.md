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
recorded with the caller as actor and SHALL return the updated profile. A username SHALL be changed only by an actor holding `admin` on the user, the user's own
included; any other update that changes it SHALL be refused with 403 as a whole, and `username` SHALL NOT be in the list
of fields a caller without that right may change. `PATCH /api/me` SHALL also accept `language`,
the caller's language, which needs no permission: an offered language SHALL be stored as the user's
language (authentication, Language of a user) and kept as the browser's pick as a pick on a page is
(authentication, Language picker), and the response's `language` SHALL be it; any other value SHALL be
refused with 422 naming `language` (Language field of the account API).

#### Scenario: Own names
- **WHEN** `alice`, holding no entry, patches her display name to `Alice Smith`
- **THEN** the response is her profile with display name `Alice Smith`, and a `user.update` event names `alice` as actor

#### Scenario: Username with write only
- **WHEN** `alice`, holding `write` on herself and no `admin`, patches her username
- **THEN** the request is refused with 403, the username is unchanged, and `GET /api/me` does not list `username` among her changeable fields

#### Scenario: Email without write
- **WHEN** `alice`, holding no entry, patches her display name and email in one request
- **THEN** the request is refused with 403 and neither field changes

#### Scenario: Verification state
- **WHEN** `dave`, whose email is not verified, requests `GET /api/me`
- **THEN** the response gives his email as not verified, and a `PATCH /api/me` naming the verification state is refused and changes nothing

#### Scenario: Email with write
- **WHEN** `alice` holds `write` on herself and patches her email
- **THEN** the request is refused with 403 naming `email`, the email is unchanged, and `GET /api/me` lists neither `username` nor `email` among her changeable fields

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

### Requirement: Email in the profile app
The profile app SHALL show the user's username and email as text, never as inputs, each with a hint that only an
administrator changes it, and SHALL show whether the email is verified, read-only.

#### Scenario: Editing names
- **WHEN** `alice`, holding `write` on herself, opens the Profile section and starts editing
- **THEN** her username and her email are text, each with the hint "Only an administrator can change this."

#### Scenario: Viewing
- **WHEN** `alice`, holding no entry, opens the Profile section without editing
- **THEN** her email is text with the hint "Only an administrator can change this."

#### Scenario: Unverified shown
- **WHEN** `dave`, whose email is not verified, opens the Profile section
- **THEN** his email carries a "Not verified" mark and nothing offers to verify it

#### Scenario: Verified shown
- **WHEN** `alice`, whose email is verified, opens the Profile section
- **THEN** her email carries a "Verified" mark

### Requirement: Profile section
The profile app's Profile section SHALL be one card below the page headline "Profile" that shows the user's picture,
or their initials when there is none, beside the names and the read-only fields, and above them where
the section is too narrow for both. It SHALL have one edit mode, offered to every user, entered by an
Edit action in the card's header and left by Save or Cancel in its place. The picture SHALL be
changeable only in edit mode, through a drop zone that takes a dropped or chosen image and an action
that removes the picture shown. A chosen or removed picture SHALL be shown at once but sent only on
Save, after the changed names; Cancel SHALL send nothing and discard both. When a request of a Save is
refused, the requests after it SHALL NOT be sent, and the section SHALL stay in edit mode with what was
not applied still pending.

#### Scenario: Viewing
- **WHEN** `alice` opens the Profile section without editing
- **THEN** her picture is shown beside her names, with no drop zone and no remove action

#### Scenario: Picture sent on Save
- **WHEN** `alice` clicks Edit, drops a JPEG onto the drop zone and clicks Save
- **THEN** the dropped picture is shown before Save, and `PUT /api/me/avatar` is sent only on Save

#### Scenario: Cancel
- **WHEN** `alice` clicks Edit, removes her picture, changes her display name and clicks Cancel
- **THEN** no request is sent, and her picture and display name are shown unchanged

#### Scenario: Names refused
- **WHEN** `alice`, holding `admin` on herself, changes her username to one `bob` holds and chooses a new picture, and clicks Save
- **THEN** the username is refused with 409, no avatar request is sent, and the section stays in edit mode with the new picture still shown

#### Scenario: Nothing to edit but the picture
- **WHEN** a user whose changeable fields are none opens the Profile section
- **THEN** the Edit action is offered, and in edit mode only the picture can be changed
