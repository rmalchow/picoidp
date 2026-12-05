## MODIFIED Requirements

### Requirement: Paged lists
Every list that grows with the directory SHALL be shown one page at a time. Deviation: a client's
principals and the Access section's entries, which the admin API returns whole, are shown whole. A paged list SHALL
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
- **WHEN** an administrator opens a folder holding 5,000 users
- **THEN** the app requests one page of 25 of its children and shows them as 1–25 of 5,000

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. Results SHALL be shown in the order the API returns.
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
- **WHEN** an administrator opens `staff` in the folder tree while it holds 120 readable folders and 5,000 users
- **THEN** the tree shows all 120 folders under `staff` and no user
