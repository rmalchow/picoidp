## MODIFIED Requirements

### Requirement: Sign-in policy editing
The Sign-in tab of the Settings page SHALL show the sign-in setting in two sections, "Sign-in" and
"Sign-up", each edited through an edit that is saved or cancelled as a whole, one section at a time, a
save sending only that section's fields that differ from the setting as loaded. The same controls SHALL
be shown in the same places outside and during editing, disabled outside editing. Sign-in SHALL hold
two rows of toggles: "First factor", with Password always on and not editable and "Passkey alone"
(`passkey_sign_in`); and "Second factor", with Authenticator app, Passkey and Code by mail
(`second_factors`). Each control SHALL show the value
that applies, the built-in one where nothing is stored. Below the rows, a table SHALL say, for each
way of signing in (password; password and authenticator or recovery code; password and passkey;
password and code by mail; passkey alone), whether it gets in, following the values being edited.
While Sign-in is edited, the section SHALL say how many enabled users would need to add another factor
under the edited switches compared with those loaded, from `enrolment`, when any would, and a line SHALL
say that only a setting the caller's own sign-in meets can be saved, naming
`IDP_SETTING_SECOND_FACTORS` as the way back. The sign-up booleans SHALL be toggles. A configured field
SHALL show its value with a lock pill, marked as set by configuration and naming the variable or the
settings file, in a disabled control, and SHALL never be sent; a section whose fields are all
configured SHALL offer no edit. The sign-up folder SHALL be shown as the folder, as none, or as
deleted, SHALL be picked among the folders on which the caller holds `create`, and SHALL be clearable.
The Sign-up section SHALL warn when sign-up is effectively on without an existing sign-up folder, and
SHALL name, while sign-up is effectively on, the clients that admit users of the effective sign-up
folder. A refusal SHALL be shown at the field it names; both sections SHALL be read-only for a caller
without `write` on the root folder.

#### Scenario: Built-in values shown
- **WHEN** nothing is stored or configured and the Settings page is opened
- **THEN** Authenticator app and Passkey are on, Code by mail and Passkey alone are off, and the table says that a password alone does not get in but adds a second factor, and that a password with an authenticator code or a passkey gets in

#### Scenario: Table follows the edit
- **WHEN** an administrator edits Sign-in and switches off Authenticator app and Passkey
- **THEN** the table says that a password alone gets in, before anything is saved

#### Scenario: Users who would need another factor
- **WHEN** `enrolment` gives `totp_only` 12, and an administrator edits Sign-in and switches off Authenticator app
- **THEN** the section says "12 users would need to add another factor."

#### Scenario: Only the changed field
- **WHEN** an administrator edits Sign-in, switches on Code by mail and saves
- **THEN** `PATCH /api/policy` is sent with `{"second_factors": ["totp", "passkey", "mail"]}`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in
- **THEN** the same toggles are shown in the same places before and after, disabled before

#### Scenario: Setting the caller would not meet
- **WHEN** an administrator whose session's factors are `password totp` switches off Authenticator app and saves
- **THEN** the refusal is shown at the second factors, and Sign-in stays being edited

#### Scenario: Read-only setting
- **WHEN** walter, holding `read` but not `write` on the root folder, sees the sign-in setting
- **THEN** its values are shown in disabled controls and no editing is offered

#### Scenario: Sign-up folder picked
- **WHEN** an administrator edits Sign-up, picks the folder `signups` and saves
- **THEN** `PATCH /api/policy` is sent with `{"signup_folder_id": "<signups>"}`

#### Scenario: Clients named
- **WHEN** sign-up is on, its folder is `/people/signups`, and wiki's principals list `/people`
- **THEN** the Sign-up section says that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the Sign-up section warns that nobody can sign up

#### Scenario: Configured second factors
- **WHEN** `IDP_SETTING_SECOND_FACTORS=passkey` is set and an administrator holding `write` on the root folder opens the Sign-in tab
- **THEN** only Passkey is on among the second factors, disabled, with a lock pill marked as set by `IDP_SETTING_SECOND_FACTORS`
