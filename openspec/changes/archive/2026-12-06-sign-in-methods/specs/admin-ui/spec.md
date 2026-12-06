## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session whose stored factor
kinds do not meet the sign-in setting SHALL be sent to the step-up, `/login/mfa` with that path as
return target, when its user holds a factor that would count, and SHALL otherwise be answered with the
page saying that the administration needs a second factor, or a passkey where the passkey is the only
second factor on, linking to the enrolment link adding it with that path as return target. Every
response of the app SHALL carry the headers the profile app's responses carry. One build of the app
SHALL serve both layouts: every URL the app requests or links to on its own host SHALL be
host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns it.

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
- **WHEN** `IDP_ADMIN_URL` is unset, `second_factors` is `[totp, passkey]`, and alice, who has a TOTP secret, opens `/admin/` with a session of `password`
- **THEN** the response redirects to the step-up `/login/mfa?return=/admin/`, and after her code the admin app is served

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, `second_factors` is `[totp, passkey]`, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/login?enrol=second-factor&return=/admin/`

#### Scenario: One host, after a passwordless profile sign-in
- **WHEN** `IDP_ADMIN_URL` is unset, `passkey_sign_in` is on, and alice, an administrator, signed in to My profile with her security key and its PIN
- **THEN** `/admin/` serves the admin app without a further sign-in, whatever second factors are on

### Requirement: Sign-in policy editing
The Sign-in tab of the Settings page SHALL show the sign-in setting in two sections, "Sign-in" and
"Sign-up", each edited through an edit that is saved or cancelled as a whole, one section at a time, a
save sending only that section's fields that differ from the setting as loaded. The same controls SHALL
be shown in the same places outside and during editing, disabled outside editing. Sign-in SHALL hold
two rows of toggles: "First factor", with Password always on and not editable and "Passkey alone"
(`passkey_sign_in`); and "Second factor", with Authenticator app, Passkey and Code by mail
(`second_factors`), saying that any of them switched on is required for everyone, and a muted line
saying that whoever reads the mailbox can also reset the password. Each control SHALL show the value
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
