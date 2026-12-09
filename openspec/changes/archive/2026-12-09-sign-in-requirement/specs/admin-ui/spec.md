## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
admin session of the admin API's caller, and SHALL otherwise start the admin entry, `/admin/login` on
the same host with that path and its query as the return target, in both layouts; a session that falls short of the
admin app's effective requirement is stepped up, or sent to the enrolment, by the authorization of that entry. Every
response of the app SHALL carry the headers the profile app's responses carry. One build of the app
SHALL serve both layouts: every URL the app requests or links to on its own host SHALL be
host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without an admin session
- **THEN** the response redirects to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid admin session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: Second factor to be entered
- **WHEN** the server requires no second factor, and alice, who has a TOTP secret, enters the admin app with an idp session of `password`
- **THEN** the entry's authorization sends her to the step-up, and after her code the admin app is served

#### Scenario: No second factor yet
- **WHEN** `second_factor_methods` is `[totp, passkey]`, and bob, who has none, enters the admin app with a valid idp session
- **THEN** the response is the page saying that the administration needs a second factor, linking to the enrolment link adding one with the entry's authorization as return target

#### Scenario: After a passwordless profile sign-in
- **WHEN** `passkey_first_factor` is on, `admin_refuse_passkey_alone` is off, and alice, an administrator, signed in to My profile with her security key and its PIN a minute ago
- **THEN** `/admin/` serves the admin app after the entry's redirects, without a form, whatever second-factor methods are on

#### Scenario: Deep link keeps its query
- **WHEN** `GET /admin/audit?from=2026-12-01` arrives without an admin session
- **THEN** the response redirects to `/admin/login` with the return target `/admin/audit?from=2026-12-01`

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol, Sign-in requirement and Lifetimes in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips in a paged list, newest first, filterable by kind and by text, the list
ending with a row adding a principal that offers no principal already listed; a principal the caller
cannot read SHALL be shown by its kind alone, as not readable, and SHALL be removable like any other. A client without principals SHALL be shown as
admitting nobody. Protocol SHALL hold two rows, the grant types and
the groups claim, each with its label beside its controls and both labels in one column. The grant types
SHALL be shown as one row of toggles, one per grant type, in the same places whether viewed or edited; a grant type the client
cannot be given SHALL be shown, in both modes, as a disabled toggle whose reason is both shown on pointing
and part of its accessible name.
Sign-in requirement SHALL hold toggles for requiring a second factor, the second-factor methods
(Authenticator app, Passkey; none on meaning the server's), passkeys only with a PIN or biometric,
refusing a passkey alone and refusing the mail code, in the same places whether viewed or edited. A
toggle whose effect the server already enforces, by the client's `server_requirement`, SHALL be shown
on and disabled with that reason, and a method or refusal the server does not offer SHALL be shown off
and disabled with that reason, each reason both shown on pointing and part of its accessible name. A
stored method the server no longer allows SHALL be shown with a warning that it no longer counts.
The device authorization grant SHALL be shown among them as not supported. Whether the client sends the groups claim SHALL be a
toggle sharing one field with the groups format, the format disabled while the toggle is off. A client secret returned on creation or rotation SHALL be
shown once with a warning that it cannot be shown again, and SHALL be kept only in the view that shows it:
never in the URL, in browser storage, in navigation history state or in logs. A secret returned on creation
SHALL be shown on the create page until the administrator continues to the client's page.
The editor SHALL show the client's logo, or the generic application icon, and what it is, and SHALL offer
a caller holding `write` on the client to change it as its own operation, applied at once: a grid of
"None" and the built-in logos by title, filtered by a search over their titles and names, and an upload
of a PNG, JPEG or WebP image.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types and, in one field, the groups claim toggle and format, each row labelled beside its controls; Sign-in requirement its five settings; Lifetimes the four lifetimes

#### Scenario: Grant types in one row
- **WHEN** an administrator holding `write` on the confidential client `wiki` chooses to edit it
- **THEN** `authorization_code`, `refresh_token`, `client_credentials` and Device flow stand side by side in one row beside the label "Grant types", each in the place it had while viewed, the first three now operable

#### Scenario: Device flow not supported
- **WHEN** an administrator edits the client `wiki`
- **THEN** Device flow is a disabled toggle named as not supported, and it cannot be switched on

#### Scenario: Grant type the client cannot have
- **WHEN** an administrator edits the public client `spa`
- **THEN** `client_credentials` is shown as a disabled toggle named as needing a confidential client

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on the confidential client `wiki` confirms a secret rotation
- **THEN** the new secret is shown once, and reopening `wiki` does not show it

#### Scenario: Secret on creation
- **WHEN** an administrator creates the confidential client `wiki`
- **THEN** the secret stays shown on the create page until "Continue" opens the page of `wiki`, and Back or a reload after leaving does not show it

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` adds the group `wiki-editors` to its principals
- **THEN** `wiki` admits `wiki-editors` without the rest of the form being saved

#### Scenario: Folder picked from the tree
- **WHEN** an administrator holding `write` on `wiki` picks the folder `staff/engineering` from the tree as a principal
- **THEN** `wiki` lists `engineering` under "Who may sign in", shown with the root folder and `staff` above it

#### Scenario: Nobody admitted
- **WHEN** the client `crm` without principals is opened
- **THEN** the editor states that nobody may sign in to `crm`

#### Scenario: Launch URL
- **WHEN** the client `wiki` with the launch URL `https://wiki.idp.acmealias.org/` is opened
- **THEN** the launch URL is a link to it that opens in a new tab

#### Scenario: Groups not sent
- **WHEN** an administrator edits the client `wiki` and switches off "Send groups claim"
- **THEN** the groups format beside it is disabled, and saving sends `{"send_groups": false}`

#### Scenario: Requirement edited
- **WHEN** an administrator edits GitLab, switches on "Require a second factor" and the Passkey method, and saves
- **THEN** the update sends `{"require_second_factor": true, "second_factor_methods": ["passkey"]}`

#### Scenario: Already required by the server
- **WHEN** the server requires a second factor and an administrator edits Harbor
- **THEN** "Require a second factor" is shown on and disabled, named as required by the server

#### Scenario: Method the server does not offer
- **WHEN** the server's `second_factor_methods` is `[totp]` and an administrator edits Harbor
- **THEN** the Passkey method is shown off and disabled, named as not offered by the server, and refusing the mail code is disabled while the server offers no mail fallback

#### Scenario: Logo searched and picked
- **WHEN** an administrator holding `write` on `ha` opens its logo choice, types `home` and picks Home Assistant
- **THEN** `ha` has the built-in logo `homeassistant` without the rest of the form being saved

#### Scenario: Logo read-only
- **WHEN** carol, holding `read` but not `write` on `wiki`, opens `wiki`
- **THEN** she sees its logo and is offered no way to change it

#### Scenario: Principals filtered
- **WHEN** an administrator on page 2 of the principals of `intranet` chooses the kind group and types `eng`
- **THEN** the first page of the readable groups among its principals whose names contain `eng` is shown

#### Scenario: Unreadable principal shown and removed
- **WHEN** carol, holding `write` on `wiki` and `read` on `staff/engineering` but not on `wiki-editors`, opens `wiki`, which lists both, and removes the principal she cannot read
- **THEN** "Who may sign in" showed `staff/engineering` and a group she cannot read, without its name, and afterwards lists only `staff/engineering`

### Requirement: Sign-in policy editing
The Sign-in tab of the Settings page SHALL show the sign-in setting in three sections, "Sign-in", "Admin
app" and "Sign-up", each edited through an edit that is saved or cancelled as a whole, one section at a time, a
save sending only that section's fields that differ from the setting as loaded. The same controls SHALL
be shown in the same places outside and during editing, disabled outside editing. Sign-in SHALL hold
two rows of toggles: "First factor", with Password always on and not editable and "Passkey alone"
(`passkey_first_factor`); and "Second factor", with Required (`second_factor_required`), Authenticator
app and Passkey (`second_factor_methods`), "Passkeys only with PIN or biometric"
(`second_factor_user_verification`) and "Email a code to users without one" (`mail_fallback`).
Each control SHALL show the value that applies, the built-in one where nothing is stored. Below the
rows, a table SHALL say, for each way of signing in (password; password and authenticator or recovery
code; password and passkey; password and code by mail, for a user holding no factor that counts; passkey
alone), whether it gets in where an application adds nothing, following the values being edited.
Admin app SHALL show "Second factor" as required, on and never editable, or, where configuration set
`admin_require_second_factor` false, off with a lock pill naming its source, and toggles for its methods
(`admin_second_factor_methods`, none on meaning the server's), passkeys only with a PIN or biometric
(`admin_require_user_verification`), refusing a passkey alone (`admin_refuse_passkey_alone`) and
refusing the mail code (`admin_refuse_mail_fallback`), each shown disabled with the reason where the
server does not offer or already enforces it.
While Sign-in is edited, the section SHALL say how many enabled users would need to add another factor
under the edited switches compared with those loaded, from `enrolment`, when any would, and a line SHALL
say that only a setting the caller's own sign-in meets can be saved, naming
`IDP_SETTING_SECOND_FACTOR_METHODS` and `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` as the way back; the
same line SHALL stand in Admin app while it is edited. The sign-up booleans SHALL be toggles. A configured field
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
- **THEN** Required, Authenticator app and Passkey are on, the mail code and Passkey alone are off, and the table says that a password alone does not get in but adds a second factor, and that a password with an authenticator code or a passkey gets in

#### Scenario: Table follows the edit
- **WHEN** an administrator edits Sign-in and switches off Required
- **THEN** the table says that a password alone gets in, before anything is saved

#### Scenario: Users who would need another factor
- **WHEN** `enrolment` gives `totp_only` 12, and an administrator edits Sign-in and switches off Authenticator app
- **THEN** the section says "12 users would need to add another factor."

#### Scenario: Only the changed field
- **WHEN** an administrator edits Sign-in, switches on "Email a code to users without one" and saves
- **THEN** `PATCH /api/policy` is sent with `{"mail_fallback": true}`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in
- **THEN** the same toggles are shown in the same places before and after, disabled before

#### Scenario: Setting the caller would not meet
- **WHEN** an administrator whose session's factors are `password totp` switches off Authenticator app and saves
- **THEN** the refusal is shown at the second factors, and Sign-in stays being edited

#### Scenario: Admin app made stricter
- **WHEN** an administrator edits Admin app, switches on only Passkey among its methods and saves
- **THEN** `PATCH /api/policy` is sent with `{"admin_second_factor_methods": ["passkey"]}`, and Required stays on and not editable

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
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=passkey` is set and an administrator holding `write` on the root folder opens the Sign-in tab
- **THEN** only Passkey is on among the second-factor methods, disabled, with a lock pill marked as set by `IDP_SETTING_SECOND_FACTOR_METHODS`
