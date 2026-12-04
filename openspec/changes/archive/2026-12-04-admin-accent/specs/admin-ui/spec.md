## ADDED Requirements

### Requirement: Admin app accent
The admin app SHALL take its primary colour, from which buttons, links, selection and the top bar's logo
are drawn, from the default theme's effective accent, through the theme stylesheet the idp serves, and
SHALL derive its other shades of it in the browser, none stored. Without an effective default accent,
every colour of the app SHALL be the built-in one. In both colour schemes, text drawn in or on a shade of
the accent SHALL have a contrast of at least 4.5:1, and a graphic at least 3:1, against what it is drawn
on. A changed accent SHALL apply at the app's next load.

#### Scenario: Accent set
- **WHEN** the default theme's accent is `#c64600` and the admin app is opened in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600` and the top bar's logo is drawn in `#c64600`

#### Scenario: Dark scheme
- **WHEN** the default theme's accent is `#c64600` and the admin app is opened in the dark colour scheme
- **THEN** its primary colour is a lighter shade of `#c64600` with at least 3:1 against the page, and the text on its primary buttons has at least 4.5:1 against them

#### Scenario: No accent
- **WHEN** neither the default theme nor the configuration sets an accent
- **THEN** the admin app's colours are the built-in ones, unchanged

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT=#0f766e` is set and the admin app is opened
- **THEN** its primary colour is `#0f766e` in the light scheme

#### Scenario: Profile app unaffected
- **WHEN** the default theme's accent is `#c64600` and the profile app is opened
- **THEN** the profile app's colours are the built-in ones
