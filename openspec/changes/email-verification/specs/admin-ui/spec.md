## MODIFIED Requirements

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
name and in a Second factor section of its own, each also showing whether the user has TOTP and how many
passkeys. A user whose email is not verified SHALL carry an "Unverified" mark beside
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
- **THEN** nina's name carries a 2FA mark and her Second factor section states that a second factor is enrolled

#### Scenario: Factors told apart
- **WHEN** an administrator opens walter, who has an authenticator app and two passkeys
- **THEN** his name carries the marks 2FA, TOTP and Passkey ×2, and his Second factor section names an authenticator app and 2 passkeys

#### Scenario: Unverified email
- **WHEN** an administrator holding `write` on dave, whose email is not verified, opens and edits dave
- **THEN** dave's name and his email carry an "Unverified" mark, and nothing offers to mark the email verified

#### Scenario: Verified email
- **WHEN** an administrator opens alice, whose email is verified
- **THEN** no "Unverified" mark is shown

#### Scenario: Value list row by row
- **WHEN** an administrator edits the client `wiki` with two redirect URIs
- **THEN** each URI is its own row with its own removal, followed by a row adding a URI

### Requirement: Object lists
The Users, Groups, Clients and Folders sections SHALL list the readable objects of their kind as entity
chips, in pages by the admin API's cursor, with the number of matching objects and a search field querying
while the administrator types; the Users section SHALL hide inactive users unless asked to include them, and SHALL offer a filter
listing only the users awaiting approval. Each listed user SHALL show whether it has TOTP and how many passkeys, and an "Unverified" mark when its email is
not verified.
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

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each in pages by the admin API's cursor, searchable, filterable to entries with an expiry, and
showing each entry's expiry and note, and a member's TOTP, number of passkeys and, when its email is not verified, an "Unverified" mark. The list SHALL end with a row adding entries. Adding a member SHALL
offer users only. Adding a user to groups SHALL be offered, with one optional expiry date and note for all
of them, when the caller holds `members` on a group, offering only such groups the user is not already a
member of. Several members or groups SHALL be addable at once, each refusal reported. Adding, renewing and
removing a member SHALL be confirmed by a notice.

#### Scenario: Add to group
- **WHEN** ivan, holding `read` on frank and `members` on the groups `engineering` and `eng-admins` and on no other group, adds frank to a group from frank's memberships list
- **THEN** only `engineering` and `eng-admins` are offered, and after choosing `eng-admins` frank is its member

#### Scenario: Several groups at once
- **WHEN** an administrator picks `oncall` and `engineering` in the row adding nina to groups, sets the expiry 2027-01-31 and adds
- **THEN** both are shown above the field while picked, two requests add nina to both groups until the end of 2027-01-31, and one notice names both

#### Scenario: Current groups not offered
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, opens the row adding bob to groups, bob being a member of both
- **THEN** no group is offered

#### Scenario: Expiring members
- **WHEN** an administrator filters the members of `wiki-editors`, whose members are alice, carol, uma and zoe, zoe until 2027-02-28, to entries with an expiry
- **THEN** only zoe is listed, with her expiry

#### Scenario: Members picker offers users only
- **WHEN** an administrator adds a member to `eng-admins` and types `eng`
- **THEN** the picker offers users matching `eng` and no group

#### Scenario: Cancel resets
- **WHEN** an administrator has picked users in the row adding members to `eng-admins` and cancels
- **THEN** the row is empty and nothing was added

#### Scenario: Factors of members
- **WHEN** an administrator opens the group `finance`, whose members are walter, with an authenticator app and two passkeys, and xena, with an authenticator app only
- **THEN** walter's row shows TOTP and Passkey ×2, and xena's row shows TOTP

#### Scenario: Unverified member
- **WHEN** an administrator opens the group `finance`, whose member xena's email is not verified
- **THEN** xena's row shows Unverified
