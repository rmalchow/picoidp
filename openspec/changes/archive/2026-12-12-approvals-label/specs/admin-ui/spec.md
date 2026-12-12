## MODIFIED Requirements

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Approvals (the Pending approvals page) only when offered, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view (a client's own logo, or the
generic application icon when it has none), a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming for a client; and Audit, in that order. The Attributes section of a group SHALL list its members, that of a user
its memberships, and that of a folder its readable children of every kind in one paged list, ending, when
the caller holds `create` on the folder, with a "New" menu listing the kinds, each opening the create page
of its kind with that folder preselected. A folder page
SHALL show no folder tree. A section path that the object does not offer SHALL lead to its Attributes. The
location of a readable object SHALL be shown as the folders above it, from the root folder; an object the
caller cannot read SHALL be shown without a location. An object the API answers with 404 SHALL be shown as
not existing or not visible, without distinguishing the two. A folder whose listing is empty SHALL be stated
to be empty. A caller without roots SHALL be told that there is nothing the account may administer, with a
link to the profile app.

#### Scenario: Folder page
- **WHEN** an administrator holding `create` on `staff` opens it
- **THEN** its Attributes show its name and one list of its children `engineering`, `sales` and its users and groups, ending with a "New" menu offering a folder, user, group or client in `staff`, and no folder tree is shown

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
- **THEN** its sections are Attributes, Theming and Audit, in that order

#### Scenario: No Theming for a user
- **WHEN** an administrator opens `/admin/objects/{alice}/theming`
- **THEN** alice's Attributes section is shown and no Theming section is offered

#### Scenario: Content in the same place
- **WHEN** an administrator goes from Users to alice, whose page shows tabs once she is loaded
- **THEN** the content of both pages starts at the same height, and it does not move when alice's name and tabs arrive

#### Scenario: Nothing to administer
- **WHEN** dave, who holds no ACL entry, opens the admin app
- **THEN** the app says there is nothing this account may administer and links to the profile app

#### Scenario: Client headline
- **WHEN** an administrator opens `jellyfin`, which has the built-in logo `jellyfin`, and then `wiki`, which has no logo
- **THEN** `jellyfin`'s headline shows the Jellyfin logo and `wiki`'s the generic application icon, at the size of the other kinds' icons

### Requirement: Pending approvals
The app SHALL offer a page Pending approvals, and its sidebar entry Approvals with the number waiting when it
is not zero, exactly when the admin API reports the caller as an approver. The page SHALL list, each in pages, the
users awaiting approval the caller holds `write` on, offering Approve, as the user's Approve… does, and,
where the caller holds `delete` on the user, Reject, deleting the user after an inline confirmation; and the
membership requests the caller may decide, each with its user, kind, group, reason as text and time and, for
an extension, the membership's expiry, offering Approve… and Decline, Decline confirmed inline. Approve… SHALL
open the expiry, and for a `join` a note, in an edit row below the request as Renew does, the expiry empty
for a `join` and prefilled with the suggested expiry for an `extend`. Each decision SHALL be confirmed by a
notice and SHALL update the lists and the numbers waiting; a request decided meanwhile SHALL be reported as
already decided and the list reloaded.

#### Scenario: Entry for an approver
- **WHEN** bob, holding `members` on `oncall` and nothing on any user, opens the admin app while nothing waits
- **THEN** the sidebar lists Approvals directly below Overview, on one line, without a number

#### Scenario: No entry
- **WHEN** walter, holding only `read` on the root folder, opens the admin app
- **THEN** the sidebar does not list Approvals

#### Scenario: Extension prefilled
- **WHEN** bob chooses Approve… on carol's request to extend `oncall`, until 2027-01-31, whose suggested expiry is 2027-03-02
- **THEN** a row opens below the request with the expiry 2027-03-02 focused, and Approve sends that day

#### Scenario: Sign-up approved here
- **WHEN** uma approves nina on Pending approvals
- **THEN** nina is approved, the notice says she was sent an email, and the sign-up is no longer listed

#### Scenario: Reject offered with delete only
- **WHEN** uma holds `write` but not `delete` on nina, who awaits approval
- **THEN** nina's row offers Approve and no Reject

#### Scenario: Reason shown as text
- **WHEN** alice's request carries the reason `<b>urgent</b>`
- **THEN** the page shows `<b>urgent</b>` literally
