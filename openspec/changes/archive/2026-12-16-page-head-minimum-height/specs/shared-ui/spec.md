## MODIFIED Requirements

### Requirement: The page head and the pager are shared
The page head and the pager SHALL live in `shared-ui/angular/`, with the selectors `kit-page-head` and `kit-pager`, and their
rules in `shared-ui/styles/page.css`. They SHALL take every label, title and text they show as an input or a content
projection, and SHALL NOT name a route, a product or an `idp-` selector. The paging state SHALL be shared with them: a
list's total is the one the API returned, and the pager shows no total of its own. The paging modes SHALL be the ones of
D16: a total when the API returns one, and one extra row, fetched beyond the page size, when it returns none.

#### Scenario: Page head takes its parts as projections
- **WHEN** an app renders the page head with a breadcrumb, a title with actions, a subtitle and a tab row
- **THEN** each part is shown in its own row, the actions on the right of the title, and an empty row keeps its minimum height, growing only when its content needs the room

#### Scenario: Notice row left to the app
- **WHEN** an app renders the page head without a notice
- **THEN** the notice row is empty and hidden, and the shared component holds no notice logic

#### Scenario: Pager takes its labels as inputs
- **WHEN** an app renders the pager without one of its labels
- **THEN** the build fails and names the missing input

#### Scenario: Pager with a total from the API
- **WHEN** the API returns a total with a page
- **THEN** the list shows the total, and the pager's previous and next controls follow the cursors alone

#### Scenario: Pager with no total from the API
- **WHEN** the API returns no total
- **THEN** the list shows no total, the page is requested with one row more than the page size, and the next control is enabled only when that extra row exists

#### Scenario: Shared folder without picoidp names
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes for the page head, the pager and their styles

