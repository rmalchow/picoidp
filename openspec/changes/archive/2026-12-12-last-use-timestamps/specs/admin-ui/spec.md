## MODIFIED Requirements

### Requirement: Object lists
The Users, Groups, Clients and Folders sections SHALL list the readable objects of their kind as entity
chips, in pages by the admin API's cursor, with the number of matching objects and a search field querying
while the administrator types; the Users section SHALL hide inactive users unless asked to include them, and SHALL offer a filter
listing only the users awaiting approval. Each listed user SHALL show whether it has TOTP and how many passkeys, and an "Unverified" mark when its email is
not verified; the Users section SHALL show each user's last sign-in day in a column of its own, "never" for none.
The search text and filters SHALL be part of the URL. Each section SHALL offer, in its headline, the create
page of its kind, and only when the caller holds `create` on some folder.

#### Scenario: Delegated list
- **WHEN** bob, whose only entries are on `staff/engineering`, opens Users
- **THEN** the 8 users of `staff/engineering` are listed and the count reads 8

#### Scenario: Inactive hidden
- **WHEN** an administrator opens Users while `yusuf` has expired
- **THEN** `yusuf` is not listed until inactive users are included

#### Scenario: Filter in the URL
- **WHEN** an administrator searches `ali` in Users with inactive users included and reloads
- **THEN** `/admin/users?q=ali&inactive=1` shows the same list

#### Scenario: Create page offered
- **WHEN** an administrator holding `create` on `staff` opens Groups and chooses "New group"
- **THEN** `/admin/groups/new` is shown

#### Scenario: No create page without create
- **WHEN** bob, holding `write` and `credentials` on `staff/engineering` and `create` nowhere, opens Users
- **THEN** no "New user" is offered

#### Scenario: Awaiting approval filter
- **WHEN** an administrator opens Users and chooses "Awaiting approval" while nina awaits approval
- **THEN** `/admin/users?awaiting=1` lists nina and no user who does not await approval

#### Scenario: Factors in the list
- **WHEN** an administrator opens Users while xena has only an authenticator app and walter also two passkeys
- **THEN** xena's row shows TOTP, and walter's row shows TOTP and Passkey ×2

#### Scenario: Unverified in the list
- **WHEN** an administrator opens Users while dave's email is not verified and alice's is
- **THEN** dave's row shows Unverified and alice's row does not

#### Scenario: Last sign-in in the list
- **WHEN** an administrator opens Users while alice last signed in on 2026-12-11 and nina never did
- **THEN** alice's row reads 2026-12-11 under "Last sign-in" and nina's reads never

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
passkeys. The Sign-in section SHALL show one row each for the last sign-in (date and time, or never), the email (whether it is verified and, while
the code window is open, until when), the password (set or none), the second factors with the last use of the TOTP and the latest use of the
passkeys where there is one, and, for a user
without a password, sending a sign-in, each row carrying its action. A user whose email is not verified SHALL carry an "Unverified" mark beside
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

#### Scenario: Last uses shown
- **WHEN** an administrator opens walter, who last signed in at 2026-12-11 08:15:00, last used his authenticator app on 2026-12-10 and has two passkeys never used
- **THEN** his Sign-in section shows the last sign-in 2026-12-11 08:15:00, and the second factors as an authenticator app used 2026-12-10 and 2 passkeys, without a use for the passkeys

#### Scenario: Unverified email
- **WHEN** an administrator holding `write` on dave, whose email is not verified, opens and edits dave
- **THEN** dave's name and his email carry an "Unverified" mark, and nothing offers to mark the email verified

#### Scenario: Verified email
- **WHEN** an administrator opens alice, whose email is verified
- **THEN** no "Unverified" mark is shown

#### Scenario: Value list row by row
- **WHEN** an administrator edits the client `wiki` with two redirect URIs
- **THEN** each URI is its own row with its own removal, followed by a row adding a URI

