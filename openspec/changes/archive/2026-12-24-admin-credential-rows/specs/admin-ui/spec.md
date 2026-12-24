## MODIFIED Requirements

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. Another user's email SHALL be editable only when the user's permissions
contain `credentials`; without it the email SHALL be shown read-only, saying that changing it needs
`credentials`. Deleting a password SHALL be offered only for a user who has one and who is not the
caller, and it SHALL be named "Disable password". A user's credentials SHALL be shown as one row each: the password,
the authenticator app, and each passkey by its name and enrolment date; a credential the user lacks SHALL be shown as
"unset" in italics. A Remove action SHALL be offered on each registered authenticator app and each passkey, only with
`credentials` on the user. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing an authenticator app or a passkey, disabling a password, removing an avatar or a theme image, and rotating a secret SHALL require a confirmation.
Deleting an object SHALL be confirmed inline in the object's actions menu, which SHALL state the
consequence of deleting an object of its kind; the menu's other actions SHALL be confirmed in a dialog.
Such a dialog, and the inline delete confirmation, SHALL take the keyboard focus when it opens, on its first
field or else its confirming action; Escape, Cancel or the confirmed action SHALL close it and return the
focus to the control that opened it, or to the actions menu's button when that control is gone.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a sign-in, removing her authenticator app or a passkey and disabling her password, and offers neither editing, deleting nor moving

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
