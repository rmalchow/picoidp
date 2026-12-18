## MODIFIED Requirements

### Requirement: The page head and the pager are shared
The page head and the pager SHALL live in `shared-ui/angular/`, with the selectors `kit-page-head` and `kit-pager`, and their
rules in `shared-ui/styles/page.css`. The page head SHALL take every title and text it shows as an input or a content
projection. The pager SHALL take its texts from the app's pager texts, provided once for the whole app through an injection
token, and SHALL NOT take them as inputs. Neither SHALL name a route, a product or an `idp-` selector, and the picoidp
wrapper of the pager (`idp-pager`) SHALL NOT exist. The paging state SHALL be shared with them: a
list's total is the one the API returned, and the pager shows no total of its own. The paging modes SHALL be the ones of
D16: a total when the API returns one, and one extra row, fetched beyond the page size, when it returns none.

#### Scenario: Page head takes its parts as projections
- **WHEN** an app renders the page head with a breadcrumb, a title with actions, a subtitle and a tab row
- **THEN** each part is shown in its own row, the actions on the right of the title, and an empty row keeps its minimum height, growing only when its content needs the room

#### Scenario: Notice row left to the app
- **WHEN** an app renders the page head without a notice
- **THEN** the notice row is empty and hidden, and the shared component holds no notice logic

#### Scenario: Pager takes its texts from the app
- **WHEN** an app renders the pager without providing the pager texts
- **THEN** the pager throws at its first render, with an error that names `KIT_PAGER_TEXTS`

#### Scenario: Pager with a total from the API
- **WHEN** the API returns a total with a page
- **THEN** the list shows the total, and the pager's previous and next controls follow the cursors alone

#### Scenario: Pager with no total from the API
- **WHEN** the API returns no total
- **THEN** the list shows no total, the page is requested with one row more than the page size, and the next control is enabled only when that extra row exists

#### Scenario: Shared folder without picoidp names
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes for the page head, the pager and their styles

## ADDED Requirements

### Requirement: Card bars have a start slot and an end slot
A card's title bar (`kit-card-head`) and its toolbar row (`kit-toolbar`) SHALL each hold at most two slots, the start slot
(`kit-bar-start`) and the end slot (`kit-bar-end`). The start slot SHALL take a headline or the filters, the end slot the
pager or action buttons; an empty slot SHALL be omitted, not left empty. The end slot SHALL take only the width its content
needs, and the start slot SHALL take the rest. When both slots do not fit on one line, the end slot SHALL move to a line of
its own, aligned to the end, and the two slots SHALL be separated by the same gap as the bar's other items. The title bar and
the toolbar row SHALL stack, each with its own divider, and the card SHALL decide which of them it uses by the rules of the
usage document.

#### Scenario: Headline with actions
- **WHEN** a card has a headline and action buttons
- **THEN** the title bar holds the headline in its start slot and the buttons in its end slot, and the toolbar row holds the filters in its start slot and the pager in its end slot, when the card has them

#### Scenario: Headline with pagination
- **WHEN** a card has a headline and a pager and no action buttons
- **THEN** the title bar holds the headline alone, and the toolbar row holds the pager in its end slot, with no start slot

#### Scenario: Filters and pager without a headline
- **WHEN** a card has filters and a pager and neither a headline nor action buttons
- **THEN** the title bar alone holds the filters in its start slot and the pager in its end slot, and no toolbar row is drawn

#### Scenario: Narrow bar
- **WHEN** the start slot's content and the end slot's content do not fit on one line
- **THEN** the end slot moves to the next line, aligned to the end, and the start slot keeps the full width

### Requirement: Usage is documented in shared-ui
The shared UI SHALL carry its usage instructions in `shared-ui/USAGE.md`: the pager, the card head, the toolbar row, the two
slots and the cases of the usage table, with the arrangement each case takes. The instructions SHALL name the classes and
the selector of the pager, and SHALL state that a card's markup follows them and does not compute its own layout.

#### Scenario: Usage document exists and is checked
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes with `USAGE.md` present, and the document names every class of the bars and the pager
