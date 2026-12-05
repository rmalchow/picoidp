## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session that holds the
password and does not meet the default's sign-in policy SHALL be sent to the step-up, `/login/mfa` with
that path as return target, when its user has a factor that would meet it, and SHALL otherwise be
answered with the page saying that the administration needs a second factor, or a passkey where the
default requires one, linking to `/profile/security`. Every response of the app SHALL carry the headers the profile app's responses
carry. One build of the app SHALL serve both layouts: every URL the app requests or links to on its own host
SHALL be host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns
it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without a session
- **THEN** the response redirects to `/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: One host, second factor to be entered
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and alice, who has a TOTP secret, opens `/admin/` with a session whose methods are `pwd`
- **THEN** the response redirects to the step-up `/login/mfa?return=/admin/`, and after her code the admin app is served

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/profile/security`

#### Scenario: One host, passkey sign-in not counted
- **WHEN** `IDP_ADMIN_URL` is unset, the default's `passkey_synced` is `second-factor`, and alice opens `/admin/` with a session whose methods are `hwk` from her synced passkey, made before that use was lowered
- **THEN** the response redirects to `/login?return=/admin/`

### Requirement: Sign-in policy editing
The default's sign-in policy and a client's SHALL each be shown in two sections, "Sign-in strength",
holding Require MFA, Require passkey and the passkey table, and "Sign-up", holding Allow sign-up,
Require approval and the sign-up folder, each edited through an edit that is saved or cancelled as a
whole, a save sending only that section's fields that differ from the policy as loaded. Each section
SHALL say in one line what it governs, and each row SHALL carry its help as muted text under its label.
Outside editing, every value SHALL be shown as text and no control SHALL be shown: on the default, the
effective value and whether clients may override the field; on a client, the effective value, marked
"from default" where the client follows the default and "fixed by default" where the default does not
let clients override the field. The default's sections SHALL be laid out as a grid with a value column
and a column headed "Clients may override", with no mark for a built-in value; while editing, a boolean
and each "Clients may override" SHALL be a toggle. While editing a client, a boolean SHALL be one control
with the three choices "Default" naming the default's effective value, "On" and "Off", the first saved as
`null` and the others starting from the client's own value as loaded. A field the client may not override
SHALL be shown locked as "fixed by default" with no control, SHALL show a kept own value as having no
effect and, to a caller with `write`, SHALL offer to clear that value unless it is configured. The
passkey table SHALL have one row per kind of passkey answer and the columns Sign-in, Second factor and
Not accepted, on a client preceded by a column Default naming the default's effective use; outside
editing the cell of each row's effective use SHALL be marked, and while editing each row SHALL be one
choice among its cells, a row the client may not override offering none. Wherever Require passkey is on,
as loaded or as being edited, Require MFA SHALL be shown on, locked, with a one-line hint that the
passkey implies it. Saving the default with Require MFA or Require passkey newly on, or with a passkey use
lowered, SHALL first ask for confirmation that it applies to the administration at once and may require
signing in again. A configured field SHALL show its value with a lock, marked as set by configuration
and naming the variable or the settings file, SHALL offer no control and SHALL never be sent; a
configured `overridable` SHALL fix the whole "Clients may override" column the same way; a section whose
fields are all configured SHALL offer no edit. The sign-up folder SHALL be shown as the folder, as none,
or as deleted, and SHALL be picked among the folders on which the caller holds `create`; on the default
it SHALL be clearable. The Sign-up section SHALL warn when sign-up is effectively on without an existing
sign-up folder, SHALL on a client warn when its principals do not admit users of its effective sign-up
folder, and SHALL name, while sign-up is effectively on, the clients that admit users of the effective
sign-up folder. A refusal SHALL be shown at the field it names; both sections SHALL be read-only for a
caller without `write` on the policy's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page edits Sign-in strength, switches on "Clients may override" for Require passkey and saves
- **THEN** `PATCH /api/policy` is sent with the overridable fields alone

#### Scenario: Built-in value shown
- **WHEN** the default sets no `require_mfa` and no `passkey_key`, and the Settings page is opened
- **THEN** Require MFA shows "Off" and the security key row without verification marks Second factor, neither marked as built-in, and no toggle is shown

#### Scenario: Default followed
- **WHEN** the default requires a second factor and lets clients override it, crm sets nothing, and crm's Sign-in strength section is opened
- **THEN** Require MFA shows "On · from default"

#### Scenario: Own value saved
- **WHEN** an administrator holding `write` on crm edits Sign-in strength, chooses "On" for Require passkey and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_passkey": true}`

#### Scenario: Back to the default
- **WHEN** crm's own Require MFA is on, and an administrator chooses "Default (Off)" for it and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`

#### Scenario: Passkey use chosen
- **WHEN** the default lets clients override `passkey_synced_uv`, and an administrator holding `write` on hr chooses Second factor in the synced passkey row with verification and saves
- **THEN** `PATCH /api/clients/{hr}/policy` is sent with `{"passkey_synced_uv": "second-factor"}`

#### Scenario: Locked field
- **WHEN** the default requires a second factor without letting clients override it, crm's own value is off, and an administrator holding `write` on crm edits crm's Sign-in strength section
- **THEN** Require MFA shows "On · fixed by default" with no control, and shows crm's own value off as having no effect

#### Scenario: Locked passkey row
- **WHEN** the default does not let clients override `passkey_key`, and an administrator edits hr's Sign-in strength section
- **THEN** the security key row without verification offers no choice and is marked "fixed by default"

#### Scenario: Confirmation on the default
- **WHEN** an administrator switches on the default's Require passkey and saves
- **THEN** nothing is sent until the administrator confirms that it applies to the administration at once

#### Scenario: Confirmation for a lowered use
- **WHEN** an administrator changes the default's synced passkey row with verification from Sign-in to Second factor and saves
- **THEN** nothing is sent until the administrator confirms

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own Require MFA off while it is locked, and an administrator holding `write` on crm chooses "Clear" on that row
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`, and the row no longer shows a kept value

#### Scenario: Implied MFA
- **WHEN** crm's effective Require passkey is on and its effective Require MFA is off
- **THEN** Require MFA shows "On" with a lock and the hint that the passkey implies it

#### Scenario: Implied while editing
- **WHEN** an administrator editing crm's Sign-in strength chooses "On" for Require passkey
- **THEN** Require MFA at once shows "On" locked with the hint, with no control

#### Scenario: Read-only policy
- **WHEN** carol, holding `read` but not `write` on crm, opens its Sign-in strength and Sign-up sections
- **THEN** its values are shown as text and no editing is offered

#### Scenario: Sign-up folder picked
- **WHEN** an administrator edits the default's Sign-up section, picks the folder `signups` and saves
- **THEN** `PATCH /api/policy` is sent with `{"signup_folder_id": "<signups>"}`

#### Scenario: Sign-up on without a confirmation
- **WHEN** an administrator switches on the default's Allow sign-up and saves
- **THEN** `PATCH /api/policy` is sent without a confirmation being asked

#### Scenario: Not admitted
- **WHEN** wiki's effective Allow sign-up is on, its effective sign-up folder is `signups`, and wiki's principals do not admit users of `signups`
- **THEN** wiki's Sign-up section warns that users who sign up cannot sign in to wiki

#### Scenario: Clients named
- **WHEN** the default's Allow sign-up is on, its sign-up folder is `/people/signups`, and wiki's principals list `/people`
- **THEN** the default's Sign-up section says that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** the default's Allow sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the Sign-up section warns that nobody can sign up

#### Scenario: Configured requirement
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set and an administrator holding `write` on the root folder edits the default's Sign-in strength section
- **THEN** Require MFA shows "On" with a lock, marked as set by `IDP_SETTING_REQUIRE_MFA`, and offers no toggle

#### Scenario: Configured overridable
- **WHEN** the settings file sets `default.overridable` and the default's sections are edited
- **THEN** no "Clients may override" toggle can be changed, and the column is marked as set by the settings file

#### Scenario: Configured client value under a lock
- **WHEN** the settings file sets `clients.crm.allow_signup: true` while the stored default does not let clients override `allow_signup`, and an administrator holding `write` on crm opens its Sign-up section
- **THEN** Allow sign-up shows the default's value marked "fixed by default", shows crm's value on as having no effect and as set by the settings file, and offers no "Clear"
