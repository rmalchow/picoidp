## MODIFIED Requirements

### Requirement: One combobox, with the keyboard behaviour of the reference
The combobox SHALL be one component, `kit-combobox`, in `shared-ui/angular/`, with its rules in `shared-ui/styles/`. Its
keyboard SHALL be the reference's: ArrowDown and ArrowUp open the list and move the active option, with wrap-around;
Home and End move to the first and last option while the list is open; Enter picks the active option; Escape closes the
list and keeps the text, and a second Escape clears the text; Tab closes the list and picks nothing. Focus SHALL stay in
the field, and the active option SHALL be named by `aria-activedescendant`. Taking the focus SHALL open the list and run the
search for the field's text when the text is at least the field's minimum length, so that the matches show at once;
below the minimum the list stays closed, as on a click. An app SHALL NOT keep its own keyboard handling
for a combobox. The component SHALL take its labels and texts as inputs and SHALL NOT name a route, a product or an
`idp-` selector.

The field SHALL show a chevron at its right edge while it is empty. While it holds a text and the caller gives a clear label, a
clear control SHALL take that place, the same size and position, named by the caller's label. A click on the clear control
SHALL empty the field, forget its matches and return the focus to the field.

#### Scenario: Arrow keys open and move
- **WHEN** the field is closed and ArrowDown is pressed
- **THEN** the list opens with its first option active
- **WHEN** the list is open with its last option active and ArrowDown is pressed
- **THEN** the first option becomes active

#### Scenario: Home and End
- **WHEN** the list is open and End is pressed
- **THEN** the last option becomes active; WHEN the list is closed, Home and End move the caret in the text

#### Scenario: Enter without an active option
- **WHEN** Enter is pressed and no option is active
- **THEN** no option is picked and no form is submitted; the component emits `submitted` with the trimmed text, and an app that does not bind it does nothing more

#### Scenario: Escape closes, then clears
- **WHEN** Escape is pressed with the list open
- **THEN** the list closes and the text stays
- **WHEN** Escape is pressed again with the list closed
- **THEN** the text is cleared

#### Scenario: Tab picks nothing
- **WHEN** Tab leaves a field whose text matches an option, and no option was picked
- **THEN** the list closes and no value is picked from the text

#### Scenario: Typing searches after a pause
- **WHEN** the reader types and stops for 250 ms
- **THEN** the search runs once for the current text, the first option becomes active, and an answer for an older text is dropped

#### Scenario: Focus opens the list
- **WHEN** the field gets focus by Tab or by a click
- **THEN** the list opens and the search runs for the field's text at once, the first option becomes active, and Tab out of the field closes the list

#### Scenario: Clear control in place of the chevron
- **WHEN** a field with a clear label holds a text, and the clear control is clicked
- **THEN** the chevron is replaced by the clear control while the text is set, the field is empty afterwards with the chevron back, and the focus is in the field

#### Scenario: The top search uses the shared combobox
- **WHEN** the admin app's top search is used
- **THEN** it renders `kit-combobox`, and its keys follow the requirement above, with the app's own additions (the "All results" row and the search page on Enter)
