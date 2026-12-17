## ADDED Requirements

### Requirement: The shell components are generic and take their text as inputs
The shell components in `shared-ui/angular/` SHALL take every name, link and label they show as an input or a content projection.
They are the top bar, the brand, the app logo, the footer and the application tiles. They SHALL NOT contain a route of an
app, the product name, or a selector with the `idp-` prefix, and their selectors SHALL use the `kit-` prefix.

#### Scenario: Top bar shows the caller's brand and subtitle
- **WHEN** an app renders the top bar with a brand, a subtitle and a link
- **THEN** the bar shows those values, and no text the component holds of its own apart from the fallback mark

#### Scenario: Menus are supplied by the caller
- **WHEN** an app needs a language menu or a user menu in the top bar
- **THEN** the app projects them into the bar's `[end]` slot, and the component does not import them

#### Scenario: Footer without a link
- **WHEN** the footer is given no attributions link
- **THEN** it shows no attributions link

#### Scenario: Shell component in the shared folder
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes for the shell component files without a baseline entry for them
