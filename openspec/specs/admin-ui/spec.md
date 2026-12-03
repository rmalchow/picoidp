# admin-ui Specification

## Purpose
TBD - created by archiving change admin-ui. Update Purpose after archive.
## Requirements
### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise. Every response of the app SHALL carry the headers the profile app's responses
carry. One build of the app SHALL serve both layouts: every URL the app requests or links to on its own host
SHALL be host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns
it.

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

### Requirement: Admin app session handling
When the admin API answers 401, the app SHALL send the browser to `/login` on its own host with the current
path as the return target. The app SHALL show the caller's display name and avatar, link to the profile app
and offer "Sign out" as a link to `/logout` on its own host.

#### Scenario: Session ended elsewhere
- **WHEN** alice signs out on the base host while the admin app is open on `/admin/objects/{id}/members`, and then reloads or acts on that view
- **THEN** the browser is sent to `/login?return=/admin/objects/{id}/members`

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** its profile link is `https://www.idp.acmealias.org/profile/`

### Requirement: Directory browser
The app SHALL show, for a caller with roots, a tree that starts at the root folder, opened on load along
the path to each of the caller's roots, and expands a folder to its readable children, beside the
selected object. Each object SHALL be shown under `/admin/objects/{id}/{section}` with the folders above
it and these sections: Attributes for every kind; Members for a group; Memberships for a user, listing
the groups it is a member of with expiry and note; Access, listing the ACL entries that apply to the
object with the target of each, when the caller holds `acl` on it; and Audit. Opening an object by its
URL SHALL expand the tree along the object's ancestors. A section path that the object does not offer
SHALL lead to its Attributes. An object the API answers with 404 SHALL be shown as not existing or not
visible, without distinguishing the two. A caller without roots SHALL be told that there is nothing the
account may administer, with a link to the profile app.

#### Scenario: Delegated administrator's tree
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, opens the admin app
- **THEN** the tree shows the root folder with `staff` below it and `engineering` below that, expanded, and no other object under the root folder or `staff`

#### Scenario: Deep link expands the tree
- **WHEN** carol opens `/admin/objects/{alice}/attributes` for alice in `staff/engineering`
- **THEN** the tree shows the root folder, `staff` and `engineering` expanded with alice selected

#### Scenario: Access without acl
- **WHEN** carol, holding `credentials` but not `acl` on alice, opens `/admin/objects/{alice}/access`
- **THEN** alice's Attributes section is shown and no Access section is offered

#### Scenario: Nothing to administer
- **WHEN** dave, who holds no ACL entry, opens the admin app
- **THEN** the app says there is nothing this account may administer and links to the profile app

#### Scenario: Memberships of a user
- **WHEN** alice is a member of `eng-admins` and `oncall`, and alice's Memberships section is opened
- **THEN** `eng-admins` and `oncall` are listed with their expiry and note, and nothing else

#### Scenario: No Memberships for a group
- **WHEN** an administrator opens `/admin/objects/{wiki-editors}/memberships`
- **THEN** the Attributes section of `wiki-editors` is shown and no Memberships section is offered

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the object. The app SHALL NOT derive
permissions itself. A refusal by the admin API SHALL be shown beside the action, naming the field
when the answer names one, and SHALL leave the shown object unchanged. Deleting, moving, removing a member,
revoking an entry, removing second factors or an avatar, and rotating a secret SHALL require a confirmation.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a password reset and removing second factors, and offers neither editing, deleting nor moving

#### Scenario: acl without admin
- **WHEN** erin, holding `acl` but not `admin` on `apps`, opens the Access section of `apps`
- **THEN** the grant form does not offer `admin`, and entries granting `admin` on `apps` offer no revocation

#### Scenario: Refused move
- **WHEN** frank, holding `admin` on alice, moves her to a folder on which he lacks `create`
- **THEN** the admin API's refusal is shown and alice stays where she was

#### Scenario: Field error
- **WHEN** an administrator saves a user with an email another user has
- **THEN** the conflict is shown at the email field

### Requirement: Object editing
The app SHALL create folders, users, groups and clients in a folder, and change, move and delete objects,
through the admin API. A change SHALL send only the fields that differ from the object as loaded, a cleared
optional value as `null`. After creating a user, the app SHALL request the set-password email when the
administrator asked for it and the created user's permissions contain `credentials`, and SHALL say so when
they do not. After creating an object, the app SHALL open it when its permissions contain `read`, and
otherwise SHALL stay in the folder and say that the object was created but cannot be shown. Members, which are users, SHALL be picked
among users only and added with an optional expiry and note, renewed and removed; ACL entries SHALL
be granted, recursively only on a folder, and revoked on the object they target; the permissions a chosen
user holds on the object, with the entries granting them and, when `read` is held without an entry
giving it, that it comes from objects below, SHALL be shown on request.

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

#### Scenario: Inherited entry
- **WHEN** the Access section of alice lists the entry of `admins` targeting the root folder
- **THEN** the entry links to the root folder and offers no revocation on alice

#### Scenario: Only users offered as members
- **WHEN** an administrator holding `members` on `wiki-editors` adds a member and searches for `eng`
- **THEN** the picker offers matching users and no group

#### Scenario: Read from below explained
- **WHEN** an administrator checks bob on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** bob is shown holding `read`, through no entry, because he holds access to objects inside `staff`

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes, keep the client id and confidentiality
read-only after creation, and change the client's principals as their own operation, offering users,
groups and folders. A client without principals SHALL be shown as admitting nobody. A client secret
returned on creation or rotation SHALL be shown once with a warning that it cannot be shown again, and
SHALL be kept only in the view that shows it: never in the URL, in browser storage, in navigation history
state or in logs. A secret returned on creation SHALL stay shown until the administrator dismisses it.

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
- **THEN** `wiki` lists `engineering`, shown with the root folder and `staff` above it

#### Scenario: Nobody admitted
- **WHEN** the client `crm` without principals is opened
- **THEN** the editor states that nobody may sign in to `crm`

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query with fewer than 2 characters. Where an operation needs a
second object, the app SHALL let the administrator pick it by search, filtered to the kinds the operation
accepts, and, where folders are accepted, from the tree.

#### Scenario: Search by email
- **WHEN** an administrator searches for `alice@example`
- **THEN** alice is listed and links to `/admin/objects/{alice}/attributes`

#### Scenario: Matches while typing
- **WHEN** an administrator types `ali` into the search field and pauses
- **THEN** alice is offered below the field, and choosing her opens `/admin/objects/{alice}/attributes`

#### Scenario: Root folder as destination
- **WHEN** an administrator moves a folder and picks the root folder from the tree
- **THEN** the move request names the root folder

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section and the whole directory's under
`/admin/audit`, newest first, each with time, actor, action, target and detail, loading further pages on
request by the admin API's cursor until it returns none. The link to the whole directory's log SHALL be
offered only when a root of the caller is the root folder with `admin` among its permissions.

#### Scenario: Next page
- **WHEN** alice's Audit section shows a page whose cursor is not empty and "Load more" is chosen
- **THEN** the next older events are appended below

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no link to the whole directory's audit log is offered

