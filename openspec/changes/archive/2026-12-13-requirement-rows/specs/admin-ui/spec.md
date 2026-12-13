## MODIFIED Requirements

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol and Sign-in requirement in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips in a paged list, newest first, filterable by kind and by text, the list
ending with a row adding a principal that offers no principal already listed; a principal the caller
cannot read SHALL be shown by its kind alone, as not readable, and SHALL be removable like any other. A client without principals SHALL be shown as
admitting nobody. Protocol SHALL hold five rows, the grant types,
the groups claim, the account choice, the consent and PKCE, each with its label beside its controls and the
labels in one column. The account choice SHALL be one toggle, "Ask every time", the consent one
toggle, "Implicit consent", and PKCE one toggle, "Require PKCE", with a hint saying what switching it off
loses, each in the same place whether viewed or edited; for a public client "Require PKCE" SHALL be shown
on and disabled, its reason both shown on pointing and part of its accessible name. The create page SHALL hold
no Protocol rows, so a client just created SHALL show the first two toggles off and "Require PKCE" on. The grant types
SHALL be shown as one row of toggles, one per grant type, in the same places whether viewed or edited; a grant type the client
cannot be given SHALL be shown, in both modes, as a disabled toggle whose reason is both shown on pointing
and part of its accessible name.
Sign-in requirement SHALL open with a toggle "Use the server's", on while the client stores none of its
settings; while it is on, the settings below it SHALL show the server's setting, faded and not operable,
switching it on SHALL clear the client's settings, and switching it off SHALL start them from the server's
setting, except a setting the server enforces or does not offer, which stays as stored. Below it SHALL be
toggles for requiring a second factor, the second-factor methods
(Authenticator app, Passkey), passkeys only with a PIN or biometric,
refusing a passkey alone and refusing the mail code, each in a row with its label beside its controls and
the labels in the same column as Protocol's, in the same places whether viewed or edited. A
toggle whose effect the server already enforces, by the client's `server_requirement`, SHALL be shown
on and disabled with that reason, and a method or refusal the server does not offer SHALL be shown off
and disabled with that reason, each reason both shown on pointing and part of its accessible name. A
stored method the server no longer allows SHALL be shown with a warning that it no longer counts.
The grant types SHALL be `authorization_code`, `refresh_token`, `client_credentials` and the device grant,
named "Device flow". Whether the client sends the groups claim SHALL be a
toggle sharing one field with the groups format, the format disabled while the toggle is off. A client secret returned on creation or rotation SHALL be
shown once with a warning that it cannot be shown again, and SHALL be kept only in the view that shows it:
never in the URL, in browser storage, in navigation history state or in logs. A secret returned on creation
SHALL be shown on the create page until the administrator continues to the client's page.
The editor SHALL show the client's logo, or the generic application icon, and what it is, and SHALL offer
a caller holding `write` on the client to change it as its own operation, applied at once: a grid of
"None" and the logos of the application logo catalogue by title, filtered by a search over their titles
and names, and an upload of a PNG, JPEG or WebP image. Picking a catalogue logo SHALL upload it as an
image; the card SHALL then name the logo an uploaded image.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types, in one field the groups claim toggle and format, the "Ask every time" toggle, the "Implicit consent" toggle and the "Require PKCE" toggle, each row labelled beside its controls; Sign-in requirement "Use the server's" and its five settings, each row labelled beside its controls

#### Scenario: Grant types in one row
- **WHEN** an administrator holding `write` on the confidential client `wiki` chooses to edit it
- **THEN** `authorization_code`, `refresh_token`, `client_credentials` and Device flow stand side by side in one row beside the label "Grant types", each in the place it had while viewed, all four now operable

#### Scenario: Device flow switched on
- **WHEN** an administrator edits the public client `kubectl`, allowed `authorization_code` and `refresh_token`, switches `authorization_code` off and Device flow on, and saves
- **THEN** the update sends `grant_types` holding exactly `refresh_token` and `urn:ietf:params:oauth:grant-type:device_code`, and `kubectl` is saved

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
- **THEN** `ha` has an uploaded logo drawn from the catalogue's `homeassistant` without the rest of the form being saved

#### Scenario: Logo read-only
- **WHEN** carol, holding `read` but not `write` on `wiki`, opens `wiki`
- **THEN** she sees its logo and is offered no way to change it

#### Scenario: Principals filtered
- **WHEN** an administrator on page 2 of the principals of `intranet` chooses the kind group and types `eng`
- **THEN** the first page of the readable groups among its principals whose names contain `eng` is shown

#### Scenario: Unreadable principal shown and removed
- **WHEN** carol, holding `write` on `wiki` and `read` on `staff/engineering` but not on `wiki-editors`, opens `wiki`, which lists both, and removes the principal she cannot read
- **THEN** "Who may sign in" showed `staff/engineering` and a group she cannot read, without its name, and afterwards lists only `staff/engineering`

#### Scenario: Ask every time edited
- **WHEN** an administrator holding `write` on Harbor edits it, switches on "Ask every time" and saves
- **THEN** the update sends `{"ask_every_time": true}`, and the toggle is shown on in the same place when Harbor is viewed

#### Scenario: Implicit consent edited
- **WHEN** an administrator holding `write` on `gitlab` edits it, switches off "Implicit consent" and saves
- **THEN** the update sends `{"implicit_consent": false}`, and the toggle is shown off in the same place when `gitlab` is viewed

#### Scenario: PKCE switched off
- **WHEN** an administrator holding `write` on the confidential client `legacy` edits it, switches off "Require PKCE" and saves
- **THEN** the update sends `{"require_pkce": false}`, and the toggle is shown off in the same place when `legacy` is viewed

#### Scenario: PKCE for a public client
- **WHEN** an administrator edits the public client `spa`
- **THEN** "Require PKCE" is shown on and disabled, named as always required for a public client

#### Scenario: Client using the server's requirement
- **WHEN** the client `wiki`, storing no sign-in requirement of its own, is opened on a server offering the authenticator app and passkeys
- **THEN** "Use the server's" is on, and the five settings below it show the server's setting faded, Authenticator app and Passkey on

#### Scenario: Own requirement started from the server's
- **WHEN** an administrator editing `wiki` switches "Use the server's" off, switches Authenticator app off and saves
- **THEN** the update sends `second_factor_methods` holding exactly `passkey`, and "Use the server's" is not sent

#### Scenario: Back to the server's requirement
- **WHEN** an administrator editing a client that requires a second factor and refuses the code by mail switches "Use the server's" on and saves
- **THEN** the update sends `require_second_factor` and `refuse_mail_fallback` false and `second_factor_methods` empty
