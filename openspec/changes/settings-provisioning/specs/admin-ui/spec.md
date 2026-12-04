## MODIFIED Requirements

### Requirement: Theme editing
The default theme's Theming section and a client's Theming section SHALL show and edit the theme's
wordmark, heading, message, accent, logo and background, in the same layout whether viewed or edited, as
an object's attributes are shown. The texts and the accent SHALL be changed through an edit that is saved
or cancelled as a whole, a save sending only the fields that differ from the theme as loaded; the message
SHALL be edited on several lines; the accent SHALL be edited both as a colour and as its hexadecimal text.
A field that inherits SHALL show the value that applies instead, marked as the default's or the built-in
one. On a client, each text and the accent SHALL carry a toggle choosing between the client's own value and
inheriting; switching it on SHALL start from the client's own value as loaded, else from the value that
applied; inheriting, and an own value left empty, SHALL be saved as an empty string. Uploading or
removing a logo or background SHALL take effect at once, without the edit and without discarding its
unsaved changes, and each stored image SHALL be shown as a thumbnail. A configured field SHALL show its
value with a lock, marked as set by configuration and naming the variable or the settings file, SHALL
offer neither its toggle, nor a change, nor an upload or removal, and SHALL never be sent; a section
whose fields are all configured SHALL offer no edit. A refusal SHALL be shown at the field
it names, an image's at that image, with the refusal's message; the section SHALL be read-only for a
caller without `write` on the theme's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page changes the default wordmark from empty to `ACME` and saves
- **THEN** `PATCH /api/theme` is sent with `{"wordmark": "ACME"}`

#### Scenario: Built-in value shown
- **WHEN** the default theme sets no heading and the Settings page is opened
- **THEN** the heading shows `Sign in`, marked as built-in

#### Scenario: Default value shown
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and crm's Theming section is opened
- **THEN** the wordmark shows `ACME` marked as the default's, with its toggle off

#### Scenario: Own value started from the default
- **WHEN** crm's theme sets no accent, the default accent is `#0b5cad`, and an administrator holding `write` on `crm` edits its Theming section and switches on the own accent
- **THEN** the accent field holds `#0b5cad`, ready to be changed

#### Scenario: Back to the default
- **WHEN** an administrator switches off crm's own heading `Sign in to Sales CRM` and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"heading": ""}`, and the heading shows the default's

#### Scenario: Accent refused with its ratio
- **WHEN** an administrator saves the accent `#f59e0b`
- **THEN** the message `white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed` is shown at the accent, the edit stays open, and the theme is unchanged

#### Scenario: Upload saves at once
- **WHEN** an administrator holding `write` on `crm`, not editing, uploads a PNG as crm's logo
- **THEN** `PUT /api/clients/{crm}/theme/logo` is sent with the file as body and `Content-Type: image/png`, and the new logo's thumbnail is shown

#### Scenario: Upload during an edit
- **WHEN** an administrator has typed a new heading without saving and uploads a background
- **THEN** the background is stored and shown, and the typed heading is still being edited

#### Scenario: Image refused
- **WHEN** an administrator uploads a 3 MiB JPEG as the default background
- **THEN** the refusal is shown at the background, and the previous background stays shown

#### Scenario: Another client
- **WHEN** an administrator editing crm's heading follows a link to `wiki`'s Theming section
- **THEN** wiki's theme is shown, not being edited, and nothing typed for crm is shown or sent

#### Scenario: Read-only theme
- **WHEN** carol, holding `read` but not `write` on `crm`, opens its Theming section
- **THEN** its values and toggles are shown, and neither editing, uploading nor removing is offered

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT=#0b5cad` is set and an administrator holding `write` on the root folder edits the default's Theming section, changes the wordmark and saves
- **THEN** the accent shows `#0b5cad` with a lock, marked as set by `IDP_SETTING_ACCENT`, offers no change, and `PATCH /api/theme` is sent with the wordmark alone

#### Scenario: Lock kept after a save
- **WHEN** the save of the case above is answered
- **THEN** the accent still shows `#0b5cad` with the lock, marked as set by `IDP_SETTING_ACCENT`

#### Scenario: Configured client heading
- **WHEN** the settings file sets `clients.crm.heading` and an administrator holding `write` on `crm` edits its Theming section
- **THEN** the heading shows the configured value marked as set by the settings file, with no toggle

#### Scenario: Configured logo
- **WHEN** the default's logo is configured and the default's Theming section is opened by an administrator holding `write` on the root folder
- **THEN** the logo's thumbnail is shown, marked as set by configuration, and neither upload nor removal is offered

### Requirement: Sign-in policy editing
The default's Sign-in section and a client's Sign-in section SHALL show and edit the sign-in policy's
fields, one row per field, in the same layout whether viewed or edited, through an edit that is saved or
cancelled as a whole, a save sending only the fields that differ from the policy as loaded. Every boolean
SHALL be a toggle. On the default, each field SHALL carry its value and a toggle "Clients may override", labelled in
visible text wherever the column head is not shown; an unset value SHALL be shown as off, marked as
built-in. Saving the default with Require MFA or Require passkey newly switched on SHALL first ask for
confirmation that it applies to the administration at once and may require signing in again, and the
section SHALL say the same. On a client, each field SHALL carry a toggle choosing
between the client's own value and the default's, and the value; a field following the default SHALL show
the default's effective value, marked as the default's; switching to the client's own value SHALL start
from its own value as loaded, else from the default's; following the default SHALL be saved as `null`. A
field the client may not override SHALL show its effective value marked "Locked by the default", SHALL
offer neither toggle while editing, SHALL show a kept own value as having no effect, and, to a caller
with `write`, SHALL offer to clear that value unless it is configured. A configured field SHALL show its
value with a lock, marked as set by configuration and naming the variable or the settings file, SHALL
offer neither its toggles nor a change, and SHALL never be sent; a configured `overridable` SHALL fix
every "Clients may override" toggle the same way; a section whose fields are all configured SHALL offer
no edit. The section SHALL say that requiring a passkey also
requires a second factor, and a field Require MFA whose effective value is off while Require passkey's is
on SHALL be marked as implied by the passkey. The sign-up folder SHALL be shown as the folder, as
none, or as deleted, and SHALL be picked among the folders on which the caller holds `create`; on the default
it SHALL be clearable. Both sections SHALL warn when sign-up is effectively on without an existing sign-up
folder, a client's section SHALL warn when its principals do not admit users of its effective sign-up
folder, and both sections SHALL name, while sign-up is effectively on, the clients that admit users of
the effective sign-up folder. A refusal SHALL be shown at the field it names;
the section SHALL be read-only for a caller without `write` on the policy's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page switches on "Clients may override" for Require passkey and saves
- **THEN** `PATCH /api/policy` is sent with the overridable fields alone

#### Scenario: Built-in value shown
- **WHEN** the default sets no `require_mfa` and the Settings page is opened
- **THEN** Require MFA shows off, marked as built-in

#### Scenario: Default followed
- **WHEN** the default requires a second factor and lets clients override it, crm sets nothing, and crm's Sign-in section is opened
- **THEN** Require MFA shows on, marked as the default's, with its own-value toggle off

#### Scenario: Own value saved
- **WHEN** an administrator holding `write` on crm switches Require passkey to crm's own value, switches the value on and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_passkey": true}`

#### Scenario: Back to the default
- **WHEN** an administrator switches crm's own Require MFA back to the default and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`

#### Scenario: Locked field
- **WHEN** the default requires a second factor without letting clients override it, crm's own value is off, and an administrator holding `write` on crm edits crm's Sign-in section
- **THEN** Require MFA shows on, marked "Locked by the default", offers no toggle, and shows crm's own value off as having no effect

#### Scenario: Confirmation on the default
- **WHEN** an administrator switches on the default's Require passkey and saves
- **THEN** nothing is sent until the administrator confirms that it applies to the administration at once

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own Require MFA off while it is locked, and an administrator holding `write` on crm chooses "Clear" on that row
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`, and the row no longer shows a kept value

#### Scenario: Implied MFA
- **WHEN** crm's effective Require passkey is on and its effective Require MFA is off
- **THEN** Require MFA is marked as implied by the passkey

#### Scenario: Read-only policy
- **WHEN** carol, holding `read` but not `write` on crm, opens its Sign-in section
- **THEN** its values and toggles are shown and no editing is offered

#### Scenario: Sign-up folder picked
- **WHEN** an administrator edits the default's Sign-in section, picks the folder `signups` and saves
- **THEN** `PATCH /api/policy` is sent with `{"signup_folder_id": "<signups>"}`

#### Scenario: Sign-up on without a confirmation
- **WHEN** an administrator switches on the default's Allow sign-up and saves
- **THEN** `PATCH /api/policy` is sent without a confirmation being asked

#### Scenario: Not admitted
- **WHEN** wiki's effective Allow sign-up is on, its effective sign-up folder is `signups`, and wiki's principals do not admit users of `signups`
- **THEN** wiki's Sign-in section warns that users who sign up cannot sign in to wiki

#### Scenario: Clients named
- **WHEN** the default's Allow sign-up is on, its sign-up folder is `/people/signups`, and wiki's principals list `/people`
- **THEN** the default's Sign-in section says that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** the default's Allow sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the section warns that nobody can sign up

#### Scenario: Configured requirement
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set and an administrator holding `write` on the root folder edits the default's Sign-in section
- **THEN** Require MFA shows on with a lock, marked as set by `IDP_SETTING_REQUIRE_MFA`, and offers no toggle

#### Scenario: Configured overridable
- **WHEN** the settings file sets `default.overridable` and the default's Sign-in section is edited
- **THEN** no "Clients may override" toggle can be changed, and the column is marked as set by the settings file

#### Scenario: Configured client value under a lock
- **WHEN** the settings file sets `clients.crm.allow_signup: true` while the stored default does not let clients override `allow_signup`, and an administrator holding `write` on crm opens its Sign-in section
- **THEN** Allow sign-up shows the default's value marked "Locked by the default", shows crm's value on as having no effect and as set by the settings file, and offers no "Clear"
