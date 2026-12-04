## MODIFIED Requirements

### Requirement: Object editing
The app SHALL create folders, users, groups and clients on the create page of their kind, under
`/admin/{users,groups,clients,folders}/new`, in a folder picked among those on which the caller holds
`create`, a folder named in the URL being preselected; and SHALL change, move and delete objects, through
the admin API. The create page SHALL take one row per new object with the fields needed to create it, mark
the required fields, keep an empty row last to start another, offer to cancel, and create the filled rows
in turn on one action: a created object SHALL leave the rows and be named as an entity chip; a refused row
SHALL stay with its refusal, naming the field when the answer names one. A change SHALL send only the fields
that differ from the object as loaded, a cleared optional value as `null`. After creating a user, the app
SHALL request the set-password email when the administrator asked for it and the created user's permissions
contain `credentials`, and SHALL say so when they do not. A user SHALL be disabled and enabled from the
object's actions, with a confirmation, when the caller holds `write` on it. Members, which are users, SHALL
be picked among users only and added with an optional expiry and note, renewed and removed. A user's state
SHALL be shown as active, disabled, awaiting approval, or expired with its expiry date, and an active user's
expiry date SHALL be shown. A user awaiting approval SHALL be approved from the object's header, with a
confirmation naming the user, when the caller holds `write` on it, whatever other state the user is in.

#### Scenario: Disable a user
- **WHEN** an administrator holding `write` on nina chooses "Disable…" among nina's actions and confirms
- **THEN** `PATCH /api/objects/{nina}` is sent with `{"enabled": false}` and nina is shown as disabled, with an offer to enable her

#### Scenario: Only changed fields
- **WHEN** an administrator renames the group `engineering-leads` to `eng-leads` and saves
- **THEN** the request body is `{"name": "eng-leads"}`

#### Scenario: Clearing an expiry
- **WHEN** an administrator empties the expiry of alice and saves
- **THEN** the request body is `{"expires_at": null}` and alice no longer expires

#### Scenario: Several at once
- **WHEN** an administrator on `/admin/users/new` picks `staff/engineering`, fills rows for `dave` and `erin`, `erin` with an email another user has, and creates
- **THEN** `dave` is created, leaves the rows and is named as created, and the row of `erin` stays with the conflict at its email

#### Scenario: Folder preselected
- **WHEN** an administrator follows "New user" at the end of the children of `staff`
- **THEN** `/admin/users/new?folder={staff}` opens with `staff` picked

#### Scenario: New user with set-password email
- **WHEN** an administrator holding `admin` recursively on `staff` creates the user `dave` there with the set-password email requested
- **THEN** `dave` exists and receives a set-password email

#### Scenario: Created object not readable
- **WHEN** frank, holding a non-recursive `create` and `read` on `contractors`, creates the user `eve` there
- **THEN** `eve` is named as created, as plain text without a link

#### Scenario: Expired user
- **WHEN** the enabled user `yusuf` expired on 2027-03-31 and his page is opened on 2027-04-02
- **THEN** his state reads expired on 2027-03-31

#### Scenario: Approve a user
- **WHEN** an administrator holding `write` on nina, who awaits approval, opens nina, chooses "Approve…" and confirms
- **THEN** `POST /api/users/{nina}/approve` is sent and nina is shown as active

#### Scenario: Approve a disabled user
- **WHEN** an administrator holding `write` on nina, who is disabled and awaits approval, opens nina
- **THEN** both "Enable…" and "Approve…" are offered

#### Scenario: Approved meanwhile
- **WHEN** an administrator confirms "Approve…" on nina after another approved her
- **THEN** nina is reloaded and shown as active, and the app says she no longer awaits approval

### Requirement: Entity chip
Wherever the app names a directory object, it SHALL show it as an entity chip: the user's avatar, or else
the kind's icon; the name, with a user's email; the readable folders above it, each a link, under the
location rule of the directory browser; in lists and search results, a user named by the display name with
the username and email below it, a group with its description and a client with its display name, or a
statement that there is none; and its
state marks: disabled, awaiting approval, expired or expiring with the date, deleted. The name SHALL link to the object when
the object's permissions as returned contain `read`, and SHALL be plain text otherwise.

#### Scenario: Member outside the delegation
- **WHEN** bob, holding `members` on `wiki-editors` and nothing on `staff/hr`, views its member `uma` in `staff/hr`
- **THEN** `uma` is named as plain text, without email or location

#### Scenario: Expiring user
- **WHEN** the Users list shows `zoe`, active and expiring on 2027-06-30
- **THEN** her chip carries an expiry mark with 2027-06-30

#### Scenario: Awaiting user
- **WHEN** the Users list shows `nina`, who awaits approval
- **THEN** her chip carries the mark "Awaiting approval"

### Requirement: Object lists
The Users, Groups, Clients and Folders sections SHALL list the readable objects of their kind as entity
chips, in pages by the admin API's cursor, with the number of matching objects and a search field querying
while the administrator types; the Users section SHALL hide inactive users unless asked to include them, and SHALL offer a filter
listing only the users awaiting approval.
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
with `write`, SHALL offer to clear that value. The section SHALL say that requiring a passkey also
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
