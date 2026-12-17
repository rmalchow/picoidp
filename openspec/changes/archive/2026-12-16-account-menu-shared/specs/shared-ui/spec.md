## ADDED Requirements

### Requirement: The account menu takes its links and sign-out action as inputs
The account menu in `shared-ui/angular/` SHALL take every link, label and action it shows as an input, and SHALL NOT
name a route, a product or a picoidp selector. Its selector SHALL use the `kit-` prefix. The mode switch SHALL be an
output, and the caller SHALL perform the switch.

#### Scenario: Links come from the caller
- **WHEN** an app renders the account menu with a profile link and an admin link
- **THEN** the menu shows an item for each link that is given, and no item for an empty link

#### Scenario: Sign-out by post
- **WHEN** an app gives a sign-out action
- **THEN** the sign-out item is a form that posts to that action

#### Scenario: Sign-out by link
- **WHEN** an app gives no sign-out action but a sign-out link
- **THEN** the sign-out item is a link to that address

#### Scenario: Mode switch left to the caller
- **WHEN** the user chooses the mode item
- **THEN** the menu emits its switch output, closes, and does not change the mode itself

#### Scenario: Missing label
- **WHEN** an app renders the account menu without one of its required labels
- **THEN** the build fails and names the missing input

#### Scenario: Account menu in the shared folder
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes for the account menu and avatar files
