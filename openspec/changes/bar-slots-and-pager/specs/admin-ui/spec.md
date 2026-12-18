## MODIFIED Requirements

### Requirement: Paged lists
Every list that grows with the directory SHALL be shown one page at a time. Deviation: the Access
section's entries, which the admin API returns whole, are shown whole. A paged list SHALL
request from the admin API only the page it shows. A paged list SHALL be navigated with one pager in the end slot of its title bar or toolbar row (the shared bar rules), after the list's
filters: the page size, previous, the previous page's number, the current page's number, the next page's
number, and next, in this order. The page sizes SHALL be 10, 25, 50 and 100, 25 by default, and SHALL be
offered as numbers alone. A control without a page to go to SHALL be disabled, and an absent page number
SHALL keep its place empty, so that no control moves while paging. Changing the page size, the search text
or a filter SHALL return to the first page. The rows shown SHALL stay until the answer to the request arrives, then SHALL be replaced by it, and the list's card SHALL be marked busy while the request is in progress. A failed load (a new filter, a new page size) SHALL show its error and no rows. Every control of the pager SHALL carry an accessible name.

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

#### Scenario: Filter changed while rows are shown
- **WHEN** an administrator types a search text into Users showing 25 users
- **THEN** the 25 rows stay visible until the answer arrives, and are then replaced by its rows

#### Scenario: Large folder
- **WHEN** an administrator opens a folder holding 60 users
- **THEN** the app requests one page of 25 of its children and shows them as 1–25 of 60

#### Scenario: Many principals
- **WHEN** an administrator opens a client that lists 60 principals
- **THEN** the app requests one page of 25 of them and shows them as 1–25 of 60
