## MODIFIED Requirements

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. Another user's email SHALL be editable only when the user's permissions
contain `credentials`; without it the email SHALL be shown read-only, saying that changing it needs
`credentials`. Deleting a password SHALL be offered only for a user who has one and who is not the
caller. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing second factors, deleting a password, removing an avatar or a theme image, and rotating a secret SHALL require a confirmation.
Deleting an object SHALL be confirmed inline in the object's actions menu, which SHALL state the
consequence of deleting an object of its kind; the menu's other actions SHALL be confirmed in a dialog.
Such a dialog, and the inline delete confirmation, SHALL take the keyboard focus when it opens, on its first
field or else its confirming action; Escape, Cancel or the confirmed action SHALL close it and return the
focus to the control that opened it, or to the actions menu's button when that control is gone.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a sign-in, removing second factors and deleting her password, and offers neither editing, deleting nor moving

#### Scenario: acl without admin
- **WHEN** erin, holding `acl` but not `admin` on `apps`, opens the Incoming view of `apps`
- **THEN** the grant form does not offer `admin`, and entries granting `admin` on `apps` offer no revocation

#### Scenario: Revoke decided on the target
- **WHEN** erin, holding `read` on the group `eng-admins` and `acl` on `apps` but nothing on `tools`, opens the Outgoing view of `eng-admins`, which holds `read` on both folders
- **THEN** only the entry on `apps` is listed, and it offers revocation

#### Scenario: Refused move
- **WHEN** frank, holding `admin` on alice, moves her to a folder on which he lacks `create`
- **THEN** the admin API's refusal is shown and alice stays where she was

#### Scenario: Field error
- **WHEN** an administrator saves a user with an email another user has
- **THEN** the conflict is shown at the email field

#### Scenario: Theme image removal confirmed
- **WHEN** an administrator holding `write` on `crm` chooses to remove crm's logo
- **THEN** the logo is deleted only after the administrator confirms

#### Scenario: Delete confirmed in the menu
- **WHEN** an administrator holding `delete` on the group `old-team` chooses Delete among its actions
- **THEN** the menu itself states that its members and access entries go with it and offers "Confirm delete" and "Cancel", and `old-team` is deleted only on "Confirm delete"

#### Scenario: Keyboard in the actions' dialogs
- **WHEN** an administrator holding `write` on nina, who is disabled, presses Enter on "Enable…" beside her state, then Escape
- **THEN** the dialog's "Enable" takes the focus, and Escape closes the dialog and returns the focus to "Enable…"

#### Scenario: Email without credentials
- **WHEN** dora, holding `write` but not `credentials` on dave, edits dave's attributes
- **THEN** his display name can be changed and his email is shown read-only, saying it needs credentials on the user

#### Scenario: Own password not offered
- **WHEN** an administrator holding `credentials` on herself opens her own user
- **THEN** her Sign-in section shows that a password is set and offers no deletion

### Requirement: Attribute display
An object's attributes SHALL be shown in the same layout whether viewed or edited: every field SHALL keep
its place, its label and a box of the same height, a value that is not being edited shown in a faintly
outlined box. Fields SHALL be grouped under headings. A boolean the form can edit SHALL be shown as a
toggle, shown disabled while not editing with its value still told apart; a state the form never edits SHALL be shown as a status pill in
both modes, giving its reason as a tooltip where one is known. A disabled control, anywhere in the app,
SHALL be shown faded in text and outline, apart both from an enabled control and from a value shown
read-only. A list of values SHALL be shown one value per row beside its label; editing SHALL offer
removing each row and SHALL end the list with a row adding a value. A user's attributes SHALL be grouped
under Identity and Account. Whether a user has a second factor SHALL be shown as a mark beside the user's
name and in the user's Sign-in section, each also showing whether the user has TOTP and how many
passkeys. The Sign-in section SHALL show one row each for the email (whether it is verified and, while
the code window is open, until when), the password (set or none), the second factors, and sending a
sign-in, each row carrying its action. A user whose email is not verified SHALL carry an "Unverified" mark beside
its name and beside its email; the app SHALL offer no way to mark an email verified.

#### Scenario: Nothing moves on edit
- **WHEN** an administrator holding `write` on alice chooses to edit her attributes
- **THEN** the headings Identity and Account, the labels and their order and places are those shown before

#### Scenario: Editable boolean as toggle
- **WHEN** an administrator opens the disabled user alice without editing
- **THEN** Enabled is shown as a switched-off toggle that cannot be operated until editing starts

#### Scenario: Disabled control
- **WHEN** an administrator chooses "Last week" in the audit log
- **THEN** the From and To days are shown faded as disabled, unlike the enabled range select beside them and unlike the outlined values of an object's attributes

#### Scenario: State as pill
- **WHEN** an administrator opens or edits the disabled user alice
- **THEN** Active is shown as an "Inactive" pill whose tooltip says disabled, never as a toggle

#### Scenario: Second factor shown
- **WHEN** an administrator opens nina, who has enrolled an authenticator app
- **THEN** nina's name carries a 2FA mark and her Sign-in section states that a second factor is enrolled

#### Scenario: Factors told apart
- **WHEN** an administrator opens walter, who has an authenticator app and two passkeys
- **THEN** his name carries the marks 2FA, TOTP and Passkey ×2, and his Sign-in section names an authenticator app and 2 passkeys

#### Scenario: Unverified email
- **WHEN** an administrator holding `write` on dave, whose email is not verified, opens and edits dave
- **THEN** dave's name and his email carry an "Unverified" mark, and nothing offers to mark the email verified

#### Scenario: Verified email
- **WHEN** an administrator opens alice, whose email is verified
- **THEN** no "Unverified" mark is shown

#### Scenario: Value list row by row
- **WHEN** an administrator edits the client `wiki` with two redirect URIs
- **THEN** each URI is its own row with its own removal, followed by a row adding a URI
