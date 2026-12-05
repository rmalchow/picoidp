## MODIFIED Requirements

### Requirement: Sign-in policy editing
The default's sign-in policy and a client's SHALL each be shown in two sections, "Sign-in strength",
holding Required sign-in and the passkey table, and "Sign-up", holding Allow sign-up, Require approval
and the sign-up folder, each edited through an edit that is saved or cancelled as a whole, a save
sending only that section's fields that differ from the policy as loaded. Each section SHALL be shown
as bands: Sign-in strength as one band for Required sign-in and one, headed "Which passkeys count",
for the passkey table, and Sign-up as one band. Each band SHALL carry its explanation, saying what its
rows govern and what their steps mean, in its left third, and its rows, each a label and its
controls, in its right two thirds; where the panel is too narrow for both, the explanation SHALL be
shown above the rows. The rows of every band of a page SHALL share one set of columns, so that each
column lines up across all bands and both sections. The same controls SHALL be shown in the same
places outside and during editing, disabled outside editing, so that switching modes moves nothing: a
boolean as a toggle; Required sign-in, which shows Require MFA and Require passkey as one row, as a
bar of the steps Password, TOTP and Passkey; and each of the four kinds of passkey answer as a bar of
the steps Not accepted, Second factor and Sign-in; a bar filled from its first step up to the chosen
one and choosing the step clicked, its steps named above its column. Choosing Password SHALL set
neither requirement, TOTP `require_mfa` alone, and Passkey both; the explanation of Required sign-in
SHALL say that a passkey used as second factor also satisfies TOTP. The default's rows SHALL have a
value column and a column of toggles headed "Clients may override", the one of Required sign-in naming
both of its fields, with no mark for a built-in value. A client's rows SHALL have a column "Default",
always disabled, showing the default's effective values, and a column "This client" whose controls
also have a state following the default, shown as an empty outline and saved as `null` (for Required
sign-in, both fields `null`): a toggle cycling through following the default, off and on, and a bar
with a separate control to follow the default; a row the default does not let clients override,
Required sign-in where it does not let them override either of its fields, SHALL be shown as the
empty outline with a lock and SHALL NOT be changeable, SHALL show a kept own value as having no
effect and, to a caller with `write`, SHALL offer to clear that value unless it is configured. Every
such control SHALL have an accessible name and announce its state, a bar being a radio group. The
panel SHALL NOT scroll inside. Saving the default with Required sign-in raised or a passkey use
lowered SHALL first ask for confirmation that it applies to the administration at once and may
require signing in again. A configured field SHALL show its value with a lock, marked as set by
configuration and naming the variable or the settings file, in a disabled control, and SHALL never be
sent; a configured `overridable` SHALL fix the whole "Clients may override" column the same way; a
section whose fields are all configured SHALL offer no edit. The sign-up folder SHALL be shown as the
folder, as none, or as deleted, and SHALL be picked among the folders on which the caller holds
`create`; on the default it SHALL be clearable, and on a client clearing it SHALL follow the default.
The Sign-up section SHALL warn when sign-up is effectively on without an existing sign-up folder,
SHALL on a client warn when its principals do not admit users of its effective sign-up folder, and
SHALL name, while sign-up is effectively on, the clients that admit users of the effective sign-up
folder; these warnings and that note SHALL stand above the band's rows, in its right two thirds. A refusal SHALL be shown at the field it
names; both sections SHALL be read-only for a caller without `write` on the policy's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page edits Sign-in strength, switches on "Clients may override" for Required sign-in and saves
- **THEN** `PATCH /api/policy` is sent with the overridable fields alone, naming `require_mfa` and `require_passkey`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in strength
- **THEN** the same toggles and bars are shown in the same places before and after, disabled before

#### Scenario: Explanation beside the controls
- **WHEN** the Settings page is opened in a window wide enough for both
- **THEN** each band's explanation is shown in its left third, beside the band's rows

#### Scenario: Override column lined up
- **WHEN** the Settings page is opened
- **THEN** the "Clients may override" toggles of Required sign-in, of the passkey rows and of the Sign-up rows stand in one column

#### Scenario: Narrow panel
- **WHEN** a client's Sign-in tab is opened in a pane too narrow for the thirds
- **THEN** each band's explanation is shown above its rows, and nothing scrolls inside the panel

#### Scenario: Required sign-in steps named
- **WHEN** the Settings page is opened
- **THEN** the Required sign-in bar's steps are named Password, TOTP and Passkey above it, and its explanation says that a passkey used as second factor also satisfies TOTP

#### Scenario: Built-in value shown
- **WHEN** the default sets no `require_mfa` and no `passkey_key`, and the Settings page is opened
- **THEN** Required sign-in is filled up to Password and the security key row without verification up to Second factor, neither marked as built-in

#### Scenario: Default followed
- **WHEN** the default requires a second factor and lets clients override Required sign-in, crm sets nothing, and crm's Sign-in strength section is opened
- **THEN** the Default column's bar is filled up to TOTP and crm's own bar is an empty outline announced as following the default

#### Scenario: Own value saved
- **WHEN** an administrator holding `write` on crm edits Sign-in strength, chooses Passkey in crm's own Required sign-in and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": true, "require_passkey": true}`

#### Scenario: Back to the default
- **WHEN** crm's own Allow sign-up is on, and an administrator clicks it once and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"allow_signup": null}`

#### Scenario: Passkey use chosen
- **WHEN** the default lets clients override `passkey_synced_uv`, and an administrator holding `write` on hr chooses Second factor in the synced passkey row with verification and saves
- **THEN** `PATCH /api/clients/{hr}/policy` is sent with `{"passkey_synced_uv": "second-factor"}`

#### Scenario: Locked field
- **WHEN** the default requires a second factor without letting clients override it, crm's own `require_mfa` is off, and an administrator holding `write` on crm edits crm's Sign-in strength section
- **THEN** crm's own Required sign-in is an outline with a lock that cannot be changed, and crm's own value is shown as having no effect

#### Scenario: Confirmation on the default
- **WHEN** an administrator raises the default's Required sign-in to Passkey and saves
- **THEN** nothing is sent until the administrator confirms that it applies to the administration at once

#### Scenario: Confirmation for a lowered use
- **WHEN** an administrator changes the default's synced passkey row with verification from Sign-in to Second factor and saves
- **THEN** nothing is sent until the administrator confirms

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own `require_mfa` off while Required sign-in is locked, and an administrator holding `write` on crm chooses "Clear" on that row
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`, and the row no longer shows a kept value

#### Scenario: Read-only policy
- **WHEN** carol, holding `read` but not `write` on crm, opens its Sign-in strength and Sign-up sections
- **THEN** its values are shown in disabled controls and no editing is offered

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
- **THEN** the default's Sign-up section says, above its rows, that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** the default's Allow sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the Sign-up section warns that nobody can sign up

#### Scenario: Configured requirement
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set and an administrator holding `write` on the root folder edits the default's Sign-in strength section
- **THEN** Required sign-in shows its value disabled with a lock, marked as set by `IDP_SETTING_REQUIRE_MFA`

#### Scenario: Configured overridable
- **WHEN** the settings file sets `default.overridable` and the default's sections are edited
- **THEN** no "Clients may override" toggle can be changed, and the column is marked as set by the settings file

#### Scenario: Configured client value under a lock
- **WHEN** the settings file sets `clients.crm.allow_signup: true` while the stored default does not let clients override `allow_signup`, and an administrator holding `write` on crm opens its Sign-up section
- **THEN** crm's own Allow sign-up is an outline with a lock, crm's value on is shown as having no effect and as set by the settings file, and no "Clear" is offered
