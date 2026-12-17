## ADDED Requirements

### Requirement: The overlays and helpers are generic and carry no app text
The overlays and helpers SHALL live in `shared-ui/angular/`: the menu keys, the confirm, the notice, the dialog helper, the
icon and its icon set, the debounce, dismiss, search key, digits, toggle and theme. Each SHALL take the words it shows as
inputs and SHALL NOT name a route, a product, an `idp-` selector or a translation key of an app. The theme SHALL take its
storage key from the app that provides `THEME_KEY`. The kit SHALL re-export them through `@shared-ui`, and an app SHALL
import them from `@idp/kit`. A dialog opened by the helper SHALL return the focus to its opener when it closes (UI-7).

#### Scenario: Confirm takes its words as inputs
- **WHEN** a confirm is shown
- **THEN** its trigger, question, confirm label and cancel label come from the caller's inputs, and the component reads no translation key

#### Scenario: Notice names its dismiss button from the caller
- **WHEN** a notice is dismissible
- **THEN** the dismiss button's name is the `dismissLabel` input

#### Scenario: Digits are named by the caller
- **WHEN** the code boxes are shown
- **THEN** the group's name is the `label` input and each box's name comes from the `boxLabel` function input

#### Scenario: Theme key from the app
- **WHEN** an app provides `THEME_KEY`
- **THEN** the stored choice of light or dark is kept under that key; WHEN no key is provided, the default key is used

#### Scenario: Focus returns to the opener
- **WHEN** a dialog opened by `showDialog` closes, by a button in it, by Escape or by the code that opened it
- **THEN** the focus returns to the element that had it when the dialog opened, if that element is still on the page

#### Scenario: Shared overlay files without picoidp names
- **WHEN** the boundary check runs
- **THEN** it passes, and no overlay or helper file under `shared-ui/angular/` contains an `idp-` selector or a picoidp word
