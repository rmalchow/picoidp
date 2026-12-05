## MODIFIED Requirements

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. On every view the key "/" SHALL focus that search
without being typed, unless the focus is in a text field, select or editable element, a modifier other
than Shift is held or a dialog is open. Results SHALL be shown in the order the API returns.
Where an operation needs a second object, the app SHALL let the administrator pick it by search, filtered to
the kinds the operation accepts, and, where folders are accepted, from the folder tree on request; an object
on which the caller lacks the permission the operation needs on it SHALL not be pickable: search SHALL not
offer it, and the tree SHALL show it as not pickable. The folder tree SHALL show every readable folder of an
opened folder, however many objects of other kinds that folder holds. A picker SHALL offer results as soon as its field
takes the focus, before any typing. Results SHALL float over the page without moving it, and SHALL close on
Escape, when the focus leaves the field and on a click outside them. A folder tree opened on request SHALL
float and close in the same way; a picker that opens with its tree shown SHALL show it in place. Objects
picked for one operation SHALL be shown above the picker's field.

#### Scenario: Search by email
- **WHEN** an administrator searches for `alice@acme`
- **THEN** alice is listed and links to `/admin/objects/{alice}/attributes`

#### Scenario: Matches while typing
- **WHEN** an administrator types `ali` into the search field and pauses, while `admin` has the email `admin@acmealias.org`
- **THEN** alice is offered and `admin` is not, and choosing her opens `/admin/objects/{alice}/attributes`

#### Scenario: Results on focus
- **WHEN** an administrator puts the focus into the field adding members to `eng-admins`
- **THEN** users are offered before anything is typed, over the members listed below, which do not move

#### Scenario: Closed by a click outside
- **WHEN** a picker's results are open and the administrator clicks elsewhere on the page
- **THEN** the results close

#### Scenario: Browse moves nothing
- **WHEN** an administrator on `/admin/users/new` chooses "Browse" in the folder picker
- **THEN** the folder tree is shown over the fields below, which do not move, and closes on a click outside

#### Scenario: Tree shown in place
- **WHEN** an administrator chooses Move among an object's actions
- **THEN** the dialog shows the folder tree in place, below the picker's field

#### Scenario: Root folder as destination
- **WHEN** an administrator moves a folder and picks the root folder from the tree
- **THEN** the move request names the root folder

#### Scenario: Target without acl
- **WHEN** carol picks a grant target in alice's Outgoing view and searches `wiki`, while she holds `read` but not `acl` on the group `wiki-editors`
- **THEN** `wiki-editors` is not offered

#### Scenario: Many sub-folders in the tree
- **WHEN** an administrator opens `staff` in the folder tree while it holds 60 readable folders and 100 users
- **THEN** the tree shows all 60 folders under `staff` and no user

#### Scenario: Slash focuses the search
- **WHEN** an administrator on `/admin/groups` presses "/" with the focus outside any field
- **THEN** the top-bar search takes the focus and stays empty

#### Scenario: Slash typed into a field
- **WHEN** an administrator presses "/" while typing in a user's Description field
- **THEN** "/" is typed there and the top-bar search does not take the focus

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of users, groups,
clients and folders as their sections list them by default (active users only; no folder above the caller's
roots), each linking to its section, and, for a caller offered the whole directory's audit log, its latest
events and the sign-in statistics card. A caller who holds no more than `read` on any root SHALL be told
that they may look but not change anything. For every caller, roots or none, the Overview SHALL show a
section "My applications" listing the caller's applications as the admin API returns them, each with its
logo or a generic application icon and its name, as a link to its launch URL opening a new tab, and SHALL
leave the section out when the list is empty or cannot be read. With more than 6 applications the section
SHALL offer a filter field narrowing the loaded list in the browser to the applications whose name or
launch URL contains the typed text, ignoring case, SHALL show a one-line "No applications match" in the
tiles' place when none does, and SHALL clear the field on Escape.

#### Scenario: Delegated scope stated
- **WHEN** bob, holding `write` and `credentials` recursively on `staff/engineering`, opens the admin app
- **THEN** the Overview shows `engineering` with `read`, `write` and `credentials`, and says that he cannot create, delete or move objects or grant access there

#### Scenario: Counts as the lists
- **WHEN** bob, whose root `staff/engineering` holds 8 users of whom alice is disabled and no subfolder, opens the Overview
- **THEN** it shows 7 users, as the Users list shows them, and 1 folder, his root

#### Scenario: Read-only caller
- **WHEN** walter, holding only `read` on the root folder, opens the Overview
- **THEN** it says that he may look at the whole directory without changing anything, and shows no sign-in statistics

#### Scenario: My applications
- **WHEN** carol, whom `grafana` and `wiki` admit, both with a launch URL, opens the Overview
- **THEN** a section "My applications" lists `grafana` and `wiki`, each linking to its launch URL

#### Scenario: No applications
- **WHEN** walter, whom no client with a launch URL admits, opens the Overview
- **THEN** it shows no "My applications" section

#### Scenario: Applications filtered
- **WHEN** carol, whom 8 clients with a launch URL admit, types `jelly` into the "My applications" filter, while only `jellyfin` has a name or launch URL containing it
- **THEN** the section shows only `jellyfin`

#### Scenario: No application matches
- **WHEN** carol, whom 8 clients with a launch URL admit, types `zzz` into the "My applications" filter
- **THEN** the section shows "No applications match" and no application
