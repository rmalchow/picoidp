## MODIFIED Requirements

### Requirement: Admin app session handling
When the admin API answers 401, the app SHALL send the browser to `/login` on its own host with the current
path as the return target. The top bar SHALL show the caller's avatar and display name as one button that
opens a menu offering, in this order, "My profile" linking to the profile app, a switch to the other colour
theme labelled by the theme it switches to, and, set apart and last, "Sign out" as a link to `/logout` on
its own host. Until the user picks a theme the app SHALL follow the system's. The menu SHALL be operable by
keyboard and SHALL close on Escape and on a click outside it.

#### Scenario: Session ended elsewhere
- **WHEN** alice signs out on the base host while the admin app is open on `/admin/objects/{id}/access`, and then reloads or acts on that view
- **THEN** the browser is sent to `/login?return=/admin/objects/{id}/access`

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** the menu's "My profile" links to `https://www.idp.acmealias.org/profile/`

#### Scenario: Theme switch named by its target
- **WHEN** an administrator who has not picked a theme, on a system in light mode, opens the menu and chooses "Dark mode"
- **THEN** the app turns dark, keeps dark on the next visit, and the menu then offers "Light mode"

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients, Folders and, under the rule of the audit
log, Audit log, marking the section of the current view. Folder pages SHALL show, for a caller with
roots, a tree of the readable folders that starts at the root folder, opened on load along the path to each of
the caller's roots; selecting a folder by its name SHALL
open it and toggle whether it is expanded, and its expand control SHALL only toggle. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; and Audit. The Attributes section of a group SHALL list its members, and that of a
user its memberships. Opening a folder by its URL SHALL expand the tree along its
ancestors. A section path that the object does not offer SHALL lead to its Attributes. The location of a
readable object SHALL be shown as the folders above it, from the root folder; an object the caller cannot
read SHALL be shown without a location. An object the API answers with
404 SHALL be shown as not existing or not visible, without distinguishing the two. A folder whose listing
is empty SHALL be stated to be empty. A caller without roots
SHALL be told that there is nothing the account may administer, with a link to the profile app.

#### Scenario: Delegated administrator's tree
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, opens a folder page
- **THEN** the tree shows the root folder with `staff` below it and `engineering` below that, expanded, and no other object under the root folder or `staff`

#### Scenario: Selecting a folder toggles it
- **WHEN** an administrator selects the expanded folder `staff` in the tree by its name
- **THEN** the page of `staff` is shown and `staff` is collapsed

#### Scenario: Expand control only toggles
- **WHEN** an administrator on the page of `staff` uses the expand control of `staff/engineering`
- **THEN** `engineering` is expanded and the page of `staff` stays shown

#### Scenario: Old section path
- **WHEN** an administrator opens `/admin/objects/{alice}/memberships`
- **THEN** alice's Attributes section is shown, listing her memberships

#### Scenario: No Memberships for a group
- **WHEN** an administrator opens `/admin/objects/{wiki-editors}/memberships`
- **THEN** the Attributes section of `wiki-editors` is shown, listing its members and no memberships

#### Scenario: Location below the delegation
- **WHEN** bob, holding entries only on `staff/engineering`, opens alice in `staff/engineering`
- **THEN** her location reads `Directory › staff › engineering`

#### Scenario: Nothing to administer
- **WHEN** dave, who holds no ACL entry, opens the admin app
- **THEN** the app says there is nothing this account may administer and links to the profile app

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing second factors or an avatar, and rotating a secret SHALL require a confirmation.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a password reset and removing second factors, and offers neither editing, deleting nor moving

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

### Requirement: Object editing
The app SHALL create folders, users, groups and clients in a folder, and change, move and delete objects,
through the admin API. A create form SHALL mark its required fields and offer to cancel. A change SHALL send
only the fields that differ from the object as loaded, a cleared optional value as `null`. After creating a
user, the app SHALL request the set-password email when the administrator asked for it and the created
user's permissions contain `credentials`, and SHALL say so when they do not. After creating an object, the
app SHALL open it when its permissions contain `read`, and otherwise SHALL stay in the folder and say that
the object was created but cannot be shown. Members, which are users, SHALL be picked among users only
and added with an optional expiry and note, renewed and removed. A user's state SHALL be shown as active, disabled, or expired with its expiry date,
and an active user's expiry date SHALL be shown.

#### Scenario: Only changed fields
- **WHEN** an administrator renames the group `engineering-leads` to `eng-leads` and saves
- **THEN** the request body is `{"name": "eng-leads"}`

#### Scenario: Clearing an expiry
- **WHEN** an administrator empties the expiry of alice and saves
- **THEN** the request body is `{"expires_at": null}` and alice no longer expires

#### Scenario: New user with set-password email
- **WHEN** an administrator holding `admin` recursively on `staff` creates the user `dave` there with the set-password email requested
- **THEN** `dave` exists and receives a set-password email

#### Scenario: Created object not readable
- **WHEN** frank, holding a non-recursive `create` and `read` on `contractors`, creates the user `eve` there
- **THEN** the app stays on `contractors` and says that `eve` was created but cannot be shown

#### Scenario: Expired user
- **WHEN** the enabled user `yusuf` expired on 2027-03-31 and his page is opened on 2027-04-02
- **THEN** his state reads expired on 2027-03-31

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, keep the client id and
confidentiality read-only after creation, show the launch URL as a link opening in a new browsing context,
and change the client's principals as their own operation, offering users, groups and folders. The
principals SHALL be listed under "Who may sign in" as entity chips. A client without principals SHALL be
shown as admitting nobody. A client secret returned on creation or rotation SHALL be shown once with a
warning that it cannot be shown again, and SHALL be kept only in the view that shows it: never in the URL,
in browser storage, in navigation history state or in logs. A secret returned on creation SHALL stay shown
until the administrator dismisses it.

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on the confidential client `wiki` confirms a secret rotation
- **THEN** the new secret is shown once, and reopening `wiki` does not show it

#### Scenario: Secret on creation
- **WHEN** an administrator creates the confidential client `wiki`
- **THEN** the secret stays shown in the create view until dismissed, and Back or a reload after leaving does not show it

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

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. Results SHALL be shown in the order the API returns.
Where an operation needs a second object, the app SHALL let the administrator pick it by search, filtered to
the kinds the operation accepts, and, where folders are accepted, from the folder tree on request; an object
on which the caller lacks the permission the operation needs on it SHALL not be pickable: search SHALL not
offer it, and the tree SHALL show it as not pickable.

#### Scenario: Search by email
- **WHEN** an administrator searches for `alice@acme`
- **THEN** alice is listed and links to `/admin/objects/{alice}/attributes`

#### Scenario: Matches while typing
- **WHEN** an administrator types `ali` into the search field and pauses, while `admin` has the email `admin@acmealias.org`
- **THEN** alice is offered above `admin`, and choosing her opens `/admin/objects/{alice}/attributes`

#### Scenario: Root folder as destination
- **WHEN** an administrator moves a folder and picks the root folder from the tree
- **THEN** the move request names the root folder

#### Scenario: Target without acl
- **WHEN** carol picks a grant target in alice's Outgoing view and searches `wiki`, while she holds `read` but not `acl` on the group `wiki-editors`
- **THEN** `wiki-editors` is not offered

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section and the whole directory's under
`/admin/audit`, newest first, each as one row of time, actor, action and target, the target omitted in an
object's section, loading further pages on request by the admin API's cursor until it returns none. A row
SHALL open on request the event's detail as one line per field, naming referenced objects as entity chips,
a pair of old and new value as a change from one to the other, omitting empty values and abbreviating ids.
A target that no longer exists SHALL be marked deleted under the name the event recorded. The link to the
whole directory's log SHALL be offered only when a root of the caller is the root folder with `admin` among
its permissions.

#### Scenario: Next page
- **WHEN** alice's Audit section shows a page whose cursor is not empty and "Load more" is chosen
- **THEN** the next older events are appended below

#### Scenario: Change shown as a transition
- **WHEN** the detail of a `user.update` event of alice is opened, its detail holding `{"changes": {"enabled": [true, false]}}`
- **THEN** it reads `enabled` `true → false`

#### Scenario: Deleted target
- **WHEN** the whole log lists the `user.delete` event of `dave`, who no longer exists
- **THEN** the target reads `dave`, marked deleted, and is not a link

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no link to the whole directory's audit log is offered

## ADDED Requirements

### Requirement: Entity chip
Wherever the app names a directory object, it SHALL show it as an entity chip: the user's avatar, or else
the kind's icon; the name, with a user's email; the readable folders above it, each a link, under the
location rule of the directory browser; in lists and search results, a third line with the user's display
name, the group's description or the client's display name, or a statement that there is none; and its
state marks: disabled, expired or expiring with the date, deleted. The name SHALL link to the object when
the object's permissions as returned contain `read`, and SHALL be plain text otherwise.

#### Scenario: Member outside the delegation
- **WHEN** bob, holding `members` on `wiki-editors` and nothing on `staff/hr`, views its member `uma` in `staff/hr`
- **THEN** `uma` is named as plain text, without email or location

#### Scenario: Expiring user
- **WHEN** the Users list shows `zoe`, active and expiring on 2027-06-30
- **THEN** her chip carries an expiry mark with 2027-06-30

### Requirement: Object lists
The Users, Groups and Clients sections SHALL list the readable objects of their kind as entity chips, paged
by the admin API's cursor with further pages on request, with the number of matching objects, a search field
querying while the administrator types, and a filter to a folder and everything below it; the Users section
SHALL hide inactive users unless asked to include them. The search text and filters SHALL be part of the
URL. Each section SHALL offer creating an object of its kind after picking a folder, folders on which the
caller lacks `create` not being pickable.

#### Scenario: Delegated list
- **WHEN** bob, whose only entries are on `staff/engineering`, opens Users
- **THEN** the 8 users of `staff/engineering` are listed and the count reads 8

#### Scenario: Inactive hidden
- **WHEN** an administrator opens Users while `yusuf` has expired
- **THEN** `yusuf` is not listed until inactive users are included

#### Scenario: Filter in the URL
- **WHEN** an administrator searches `ali` in Users with inactive users included and reloads
- **THEN** `/admin/users?q=ali&inactive=1` shows the same list

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of readable users,
groups, clients and folders linking to their sections, and, for a caller offered the whole directory's audit
log, its latest events.

#### Scenario: Delegated scope stated
- **WHEN** bob, holding `write` and `credentials` recursively on `staff/engineering`, opens the admin app
- **THEN** the Overview shows `engineering` with `read`, `write` and `credentials`, and says that he cannot create, delete or move objects or grant access there

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each paged by the admin API's cursor, searchable, filterable to entries with an expiry, and
showing each entry's expiry and note. Adding a member SHALL offer users only. The memberships list SHALL
offer adding the user to a group, with an optional expiry and note, when the caller holds `members` on a
group, offering only such groups the user is not already a member of. Adding, renewing and removing a member SHALL be confirmed by a notice.

#### Scenario: Add to group
- **WHEN** ivan, holding `read` on frank and `members` on the groups `engineering` and `eng-admins` and on no other group, adds frank to a group from frank's memberships list
- **THEN** only `engineering` and `eng-admins` are offered, and after choosing `eng-admins` frank is its member

#### Scenario: Current groups not offered
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, opens "Add to group" on bob, a member of both
- **THEN** no group is offered

#### Scenario: Expiring members
- **WHEN** an administrator filters the members of `wiki-editors`, whose members are alice, carol, uma and zoe, zoe until 2027-02-28, to entries with an expiry
- **THEN** only zoe is listed, with her expiry

#### Scenario: Members picker offers users only
- **WHEN** an administrator adds a member to `eng-admins` and types `eng`
- **THEN** the picker offers users matching `eng` and no group

### Requirement: Access section
The Access section SHALL offer an Incoming view, listing the entries that apply to the object, when the
caller holds `acl` on it, and, for a user, group or folder, an Outgoing view, listing the entries naming the
object as principal on targets the caller holds `acl` on, and on request also those naming what the object
stands for (for a user its principals under access-control other than itself, for a group or folder the
folders above it), each marked with the group or folder it is held through. The Outgoing view SHALL be
offered when the caller holds `acl` on any object, and the Access section only when one of its views is. The view SHALL be
part of the URL. Each entry SHALL
be one row of principal, permission with whether it is recursive, and target, in that order; an inherited
entry SHALL name the folder it targets and lead to that folder's Access section instead of offering
revocation. Below the entries, aligned to the same columns, a grant form SHALL fix the target to the object
in the Incoming view and the principal to the object in the Outgoing view, let the other be picked, and
grant one or more permissions at once, recursively only on a folder, stating for each what it allows and
implies and reporting each refusal. The Incoming view SHALL show, on request, the permissions a chosen user holds on the object with
the entries granting them, in the same row layout, and, when `read` is held without an entry giving it, that
it comes from objects below. The section SHALL fit a 390 px wide viewport without
horizontal scrolling.

#### Scenario: Read from below explained
- **WHEN** an administrator checks bob on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** bob is shown holding `read`, through no entry, because he holds access to objects inside `staff`

#### Scenario: Inherited entry
- **WHEN** the Incoming view of alice lists the entry of `admins` targeting the root folder
- **THEN** the row names the root folder as target, leads to its Access section, and offers no revocation

#### Scenario: Outgoing within the delegation
- **WHEN** carol, holding `acl` on `staff` but not on the root folder, opens the Outgoing view of `eng-admins`, which holds `read` on `staff` and `admin` on the root folder
- **THEN** the view lists the entry on `staff` and not the one on the root folder

#### Scenario: Held through a group
- **WHEN** an administrator opens bob's Outgoing view with entries held through groups and folders, while bob is a member of `eng-admins`, which holds `write` and `credentials` recursively on `staff/engineering`
- **THEN** both entries are listed for bob, marked via `eng-admins`

#### Scenario: Several permissions at once
- **WHEN** an administrator in the Outgoing view of `eng-admins` picks the folder `staff/engineering`, ticks `write` and `credentials` and "and below", and grants
- **THEN** two requests `POST /api/objects/{engineering}/acl` are sent, with `{"principal_id": "<eng-admins>", "permission": "write", "recursive": true}` and the same for `credentials`, and a notice names both

#### Scenario: Access without acl
- **WHEN** carol, holding `credentials` but not `acl` on alice and `acl` on `staff/sales`, opens `/admin/objects/{alice}/access`
- **THEN** only the Outgoing view is offered

#### Scenario: No acl anywhere
- **WHEN** bob, holding `write` and `credentials` on `staff/engineering` and `acl` on nothing, opens `/admin/objects/{alice}/access`
- **THEN** no Access section is offered and alice's Attributes section is shown

#### Scenario: Client without acl
- **WHEN** carol, holding `read` but not `acl` on the client `wiki`, opens `/admin/objects/{wiki}/access`
- **THEN** the Attributes section of `wiki` is shown and no Access section is offered

#### Scenario: Phone width
- **WHEN** the Incoming view of `staff/engineering` with four entries is shown 390 px wide
- **THEN** the page is not wider than the viewport and every revocation is reachable

### Requirement: Notices
The app SHALL confirm a completed action with a notice, and SHALL clear a notice on the next navigation,
including a change of section, and when the next action starts.

#### Scenario: Stale notice
- **WHEN** an administrator creates the group `eng-admins`, sees "Created eng-admins.", and opens its Access section
- **THEN** the notice is no longer shown
