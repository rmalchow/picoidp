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
Access section requires; Theming for a client; and Audit, only when the object's permissions include `admin`, in that order. The Attributes section of a group SHALL list its members, that of a user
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
- **WHEN** an administrator holding `admin` on the client `crm` opens it
- **THEN** its sections are Attributes, Access, Theming and Audit, in that order

#### Scenario: No Audit without admin
- **WHEN** carol, holding `write` and `acl` but not `admin` on the group `wiki-editors`, opens `/admin/objects/{wiki-editors}/audit`
- **THEN** its Attributes section is shown, and its sections are Attributes and Access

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

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section, offered as the Directory browser
requirement says, and the whole directory's under
`/admin/audit`, newest first, in pages by the admin API's cursor, each as one row of a detail control,
time, actor, action and target, in that order, the target omitted in an object's section. These views SHALL
offer a time range as a From and a To day, always shown, and a choice of any time, the last 24 hours, week
or month, or a custom range: a preset SHALL fill the days and disable them, a custom range SHALL enable them,
and any time SHALL clear them; a preset SHALL reach back from the present moment, a custom range SHALL span
whole local days. A row SHALL open on request the event's detail below it, without moving the row's
columns, as one line per field, naming referenced objects as entity chips, a pair of old and new value as a
change from one to the other, omitting empty values and abbreviating ids; the client address, where the
API returns it, SHALL be one of these lines. A target that no longer exists SHALL be marked deleted under
the name the event recorded; an event without a target SHALL show none, and an anonymous actor SHALL be
named as such. The link to the whole directory's log SHALL be offered only when a root of the caller is
the root folder with `admin` among its permissions; `/admin/audit` SHALL lead any other caller to the
Overview. An action SHALL be named in words and marked as adding, removing or changing. A sign-in's
factor kinds and methods, and the kind of its passkey answer, SHALL be shown in words, older events'
methods included.

#### Scenario: Whole log refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/audit`
- **THEN** the Overview is shown

#### Scenario: Next page
- **WHEN** alice's Audit section shows a page and a next page exists, and the administrator moves to it
- **THEN** the next older events are shown

#### Scenario: Preset range
- **WHEN** an administrator chooses "Last week" on 2026-12-04
- **THEN** From shows 2026-11-27, both days are disabled, and only events of the last 7 × 24 hours are listed

#### Scenario: Custom range
- **WHEN** an administrator chooses a custom range from 2026-12-01 to 2026-12-03
- **THEN** the events from the start of 2026-12-01 up to the end of 2026-12-03, local time, are listed

#### Scenario: Change shown as a transition
- **WHEN** the detail of a `user.update` event of alice is opened, its detail holding `{"changes": {"enabled": [true, false]}}`
- **THEN** it reads `enabled` `true → false`

#### Scenario: Deleted target
- **WHEN** the whole log lists the `user.delete` event of `dave`, who no longer exists
- **THEN** the target reads `dave`, marked deleted, and is not a link

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no link to the whole directory's audit log is offered

#### Scenario: Failed sign-in shown
- **WHEN** the whole log lists a `signin.failure` event for a name that matched no user, recorded from `203.0.113.7`
- **THEN** its row names an anonymous actor, the action as a failed sign-in, and no target, and its detail shows `203.0.113.7`

#### Scenario: Sign-in in words
- **WHEN** the detail of a `signin.success` event with `{"amr": "pwd otp mfa", "factors": "password totp"}` is opened
- **THEN** both lines read "Password + Authenticator code"

#### Scenario: Older passkey sign-in
- **WHEN** the detail of an older `signin.success` event with `{"amr": "hwk mfa", "passkeys": "key-uv"}` is opened
- **THEN** its methods read "Passkey with PIN"
