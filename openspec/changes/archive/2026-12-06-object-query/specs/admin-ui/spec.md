## MODIFIED Requirements

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol and Lifetimes in that order, keep the client id and confidentiality read-only after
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
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types and, in one field, the groups claim toggle and format, each row labelled beside its controls; Lifetimes the four lifetimes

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

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each in pages by the admin API's cursor, newest first, searchable, filterable to entries with an
expiry, and showing each entry's expiry with its note below it, apart from the member; a member or group
the caller cannot read SHALL be shown by its kind alone, as not readable, offering only its removal where
the caller may remove it; on a readable member itself the app SHALL show its TOTP, number of passkeys and, when its email is not verified, an "Unverified" mark. The list SHALL end with a row adding entries. Adding a member SHALL
offer users only. Adding a user to groups SHALL be offered, with one optional expiry date and note for all
of them, when the caller holds `members` on a group, offering only such groups the user is not already a
member of at the time of asking, and a member picker SHALL offer only users not already members, however
many the list holds. Several members or groups SHALL be addable at once, each refusal reported. Adding, renewing and
removing a member SHALL be confirmed by a notice. Renewing an entry SHALL open its expiry and note in an edit
row directly below the entry, at most one at a time, opening another closing the first; the edit row SHALL
take the focus, show the entry's errors, close when the entry leaves the shown page, and close on Cancel or
Escape, the focus returning to the entry's Renew button, or to the list's filter field when the entry is gone.

#### Scenario: Member and entry kept apart
- **WHEN** the member list of `sales-team` shows erin, who has a passkey, with an expiry and the note "Temporary"
- **THEN** "Passkey" is shown on erin, and "until" with the date is shown beside her with "Temporary" on the line below

#### Scenario: Add to group
- **WHEN** ivan, holding `read` on frank and `members` on the groups `engineering` and `eng-admins` and on no other group, adds frank to a group from frank's memberships list
- **THEN** only `engineering` and `eng-admins` are offered, and after choosing `eng-admins` frank is its member

#### Scenario: Several groups at once
- **WHEN** an administrator picks `oncall` and `engineering` in the row adding nina to groups, sets the expiry 2027-01-31 and adds
- **THEN** both are shown above the field while picked, two requests add nina to both groups until the end of 2027-01-31, and one notice names both

#### Scenario: Current groups not offered
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, opens the row adding bob to groups, bob being a member of both
- **THEN** no group is offered

#### Scenario: A group just left is offered again
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, removes frank from `eng-admins` in frank's memberships and then opens the row adding frank to groups, frank still being a member of `engineering`
- **THEN** `eng-admins` is offered and `engineering` is not

#### Scenario: Members on any page not offered
- **WHEN** an administrator opens the row adding members to `all-staff`, whose 250 members are the first 250 of 260 users by name
- **THEN** the picker offers the 10 users who are not members and none of the 250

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

#### Scenario: Renew in place
- **WHEN** an administrator renews zoe, until 2027-02-28, in the members of `wiki-editors`, then renews uma
- **THEN** zoe's expiry and note open in a row directly below zoe, the expiry field focused, and opening uma's closes zoe's

#### Scenario: Escape closes the renew row
- **WHEN** an administrator presses Escape in the row renewing zoe
- **THEN** the row closes, nothing is changed, and zoe's Renew button has the focus

#### Scenario: Unreadable member
- **WHEN** bob, holding `members` on `wiki-editors` but not `read` on uma, opens `wiki-editors`
- **THEN** uma's entry shows a user he cannot read, without her name, with its expiry and note, and a Remove action and no Renew action

### Requirement: Paged lists
Every list that grows with the directory SHALL be shown one page at a time. Deviation: the Access
section's entries, which the admin API returns whole, are shown whole. A paged list SHALL
request from the admin API only the page it shows. A paged list SHALL be navigated with one pager at the end of its toolbar, after the list's
filters: the page size, previous, the previous page's number, the current page's number, the next page's
number, and next, in this order. The page sizes SHALL be 10, 25, 50 and 100, 25 by default, and SHALL be
offered as numbers alone. A control without a page to go to SHALL be disabled, and an absent page number
SHALL keep its place empty, so that no control moves while paging. Changing the page size, the search text
or a filter SHALL return to the first page. Every control of the pager SHALL carry an accessible name.

#### Scenario: First page
- **WHEN** an administrator opens Users while 60 active users are readable
- **THEN** the pager shows the current page 1 and the next page 2, previous is disabled, and the place of the previous page's number is empty

#### Scenario: A page in the middle
- **WHEN** an administrator moves to page 3 of a list of 35 groups shown 10 per page
- **THEN** the pager shows 2, 3 and 4, and both previous and next are enabled

#### Scenario: Exactly full last page
- **WHEN** an administrator moves to page 2 of a list of 50 clients shown 25 per page
- **THEN** next is disabled and the place of the next page's number is empty

#### Scenario: Page size changed
- **WHEN** an administrator on page 3 of Users chooses 50 as page size
- **THEN** page 1 is shown with up to 50 users

#### Scenario: Large folder
- **WHEN** an administrator opens a folder holding 60 users
- **THEN** the app requests one page of 25 of its children and shows them as 1–25 of 60

#### Scenario: Many principals
- **WHEN** an administrator opens a client that lists 60 principals
- **THEN** the app requests one page of 25 of them and shows them as 1–25 of 60
