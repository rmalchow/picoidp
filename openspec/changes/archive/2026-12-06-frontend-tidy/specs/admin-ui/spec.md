## MODIFIED Requirements

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. On every view the key "/" SHALL focus that search
without being typed, unless the focus is in a text field, select or editable element, a modifier other
than Shift is held or a dialog or pop-up menu is open. On a wide window the search SHALL be centred on
the top bar where the brand and the user menu leave room for that; otherwise, and on a narrow window, it
SHALL take the space between them. It SHALL never overlap either. Results SHALL be shown in the order the API returns.
Where an operation needs a second object, the app SHALL let the administrator pick it by search, filtered to
the kinds the operation accepts, and, where folders are accepted, from the folder tree on request; an object
on which the caller lacks the permission the operation needs on it SHALL not be pickable: search SHALL not
offer it, and the tree SHALL show it as not pickable. The folder tree SHALL show every readable folder of an
opened folder, however many objects of other kinds that folder holds. A picker SHALL offer results as soon as its field
takes the focus, before any typing. Results SHALL float over the page without moving it, and SHALL close on
Escape, when the focus leaves the field and on a click outside them. A folder tree opened on request SHALL
float and close in the same way; a picker that opens with its tree shown SHALL show it in place. A folder
of the tree whose sub-folders cannot be loaded SHALL close again, the error shown in the tree. Objects
picked for one operation SHALL be shown above the picker's field. A search or filter field the API answers
SHALL take at most 100 characters, the API's limit for `q`.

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

#### Scenario: Slash with a menu open
- **WHEN** an administrator has opened an object's actions menu and presses "/"
- **THEN** the top-bar search does not take the focus

#### Scenario: Folder that cannot be opened
- **WHEN** an administrator opens `staff` in the folder tree and loading its sub-folders fails
- **THEN** `staff` is shown closed again and the tree shows the error

#### Scenario: Search text at the limit
- **WHEN** an administrator types a 101st character into the top-bar search
- **THEN** the field keeps the first 100 characters
