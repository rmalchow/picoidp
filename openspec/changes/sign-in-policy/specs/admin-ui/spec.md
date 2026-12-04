## ADDED Requirements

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
on SHALL be marked as implied by the passkey. A refusal SHALL be shown at the field it names;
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

## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session that does not meet the
default's sign-in policy and whose user has no factor that would meet it SHALL be answered with the page
saying that the administration needs a second factor, or a passkey where the default requires one, linking
to `/profile/security`. Every response of the app SHALL carry the headers the profile app's responses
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

#### Scenario: One host, second factor to be entered
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and alice, who has a TOTP secret, opens `/admin/` with a session of level `pwd`
- **THEN** the response redirects to `/login?return=/admin/`

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/profile/security`


### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view, a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming and Sign-in for a client; and Audit, in that order. The Attributes section of a group SHALL list its members, that of a user
its memberships, and that of a folder its readable children of every kind in one paged list, ending, when
the caller holds `create` on the folder, with the create page of each kind for that folder. A folder page
SHALL show no folder tree. A section path that the object does not offer SHALL lead to its Attributes. The
location of a readable object SHALL be shown as the folders above it, from the root folder; an object the
caller cannot read SHALL be shown without a location. An object the API answers with 404 SHALL be shown as
not existing or not visible, without distinguishing the two. A folder whose listing is empty SHALL be stated
to be empty. A caller without roots SHALL be told that there is nothing the account may administer, with a
link to the profile app.

#### Scenario: Folder page
- **WHEN** an administrator holding `create` on `staff` opens it
- **THEN** its Attributes show its name and one list of its children `engineering`, `sales` and its users and groups, ending with links to create a folder, user, group or client in `staff`, and no folder tree is shown

#### Scenario: Old section path
- **WHEN** an administrator opens `/admin/objects/{alice}/memberships`
- **THEN** alice's Attributes section is shown, listing her memberships

#### Scenario: No Memberships for a group
- **WHEN** an administrator opens `/admin/objects/{wiki-editors}/memberships`
- **THEN** the Attributes section of `wiki-editors` is shown, listing its members and no memberships

#### Scenario: Location below the delegation
- **WHEN** bob, holding entries only on `staff/engineering`, opens alice in `staff/engineering`
- **THEN** her location reads `Directory › staff › engineering`

#### Scenario: Audit log under Administration
- **WHEN** an administrator holding `admin` on the root folder opens the admin app
- **THEN** the sidebar lists Audit log and Settings, in that order, under the heading "Administration"

#### Scenario: Nothing under Administration
- **WHEN** walter, holding only `read` on the root folder, opens the admin app
- **THEN** the sidebar shows neither the heading "Administration" nor Audit log nor Settings

#### Scenario: Client sections
- **WHEN** an administrator holding `read` but not `acl` on the client `crm` opens it
- **THEN** its sections are Attributes, Theming, Sign-in and Audit, in that order

#### Scenario: No Theming for a user
- **WHEN** an administrator opens `/admin/objects/{alice}/theming`
- **THEN** alice's Attributes section is shown and no Theming section is offered

#### Scenario: Content in the same place
- **WHEN** an administrator goes from Users to alice, whose page shows tabs once she is loaded
- **THEN** the content of both pages starts at the same height, and it does not move when alice's name and tabs arrive

#### Scenario: Nothing to administer
- **WHEN** dave, who holds no ACL entry, opens the admin app
- **THEN** the app says there is nothing this account may administer and links to the profile app


### Requirement: Settings page
The app SHALL offer a Settings page under `/admin/settings`, and its sidebar entry, only when a root of the
caller is the root folder with `write` among its permissions; `/admin/settings` SHALL lead any other caller
to the Overview. The page SHALL open with the page head of every page, without tabs, and SHALL show its
settings as a stack of sections, each with its own editing: a Sign-in section editing the default sign-in
policy, then a Theming section editing the default theme.

#### Scenario: Root-folder writer
- **WHEN** tess, holding only `write` on the root folder, opens the admin app
- **THEN** the sidebar lists Settings under "Administration" and no Audit log, and Settings shows the Sign-in section of the default sign-in policy above the Theming section of the default theme

#### Scenario: Settings refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/settings`
- **THEN** the Overview is shown

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no Settings entry is offered

