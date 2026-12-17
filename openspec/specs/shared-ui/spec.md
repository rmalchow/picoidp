# shared-ui Specification

## Purpose
The shared user interface parts (styles, Angular parts and reference page) used by the profile and admin apps, kept in one folder free of picoidp names so they can be reused elsewhere.
## Requirements
### Requirement: Shared UI location
The shared user interface parts SHALL live in the `shared-ui/` folder inside the frontend workspace, at
`frontend/shared-ui/`. Its styles SHALL be in `shared-ui/styles/` and its Angular parts in `shared-ui/angular/`. The
reference page is not part of this folder: it is the frontend's `reference` project (see "The reference page is
screenshot-checked"). In every requirement of this capability, a path that begins `shared-ui/` is relative to
`frontend/`. The stylesheets of the apps SHALL be loaded from `shared-ui/styles/`, not from a copy in the apps. The
`@shared-ui` path alias SHALL resolve in the frontend's `tsconfig.json`, and the apps' builds, dev servers and unit
tests SHALL resolve `@angular/core` from the frontend workspace's own `node_modules`, so that one copy of Angular core
is loaded.

#### Scenario: Build reaches the styles
- **WHEN** the profile or admin app is built
- **THEN** the token file and the component stylesheets are read from `shared-ui/styles/` inside `frontend/`

#### Scenario: Unit tests reach the shared UI
- **WHEN** the unit tests of the profile or admin app run
- **THEN** `@shared-ui` resolves to `frontend/shared-ui/angular/index.ts` and `@angular/core` resolves to one copy

#### Scenario: Image build reaches the folder
- **WHEN** the image is built from a clean checkout
- **THEN** the frontend build stage sees `shared-ui/` as part of `frontend/`, with no separate copy beside it

### Requirement: Shared UI boundary
A file under `shared-ui/` SHALL NOT import or reference a file outside `shared-ui/` by a relative path, and SHALL NOT
contain a picoidp name: the `idp-` class or selector prefix, the `@idp/` alias, the `/api/`, `/admin` or `/profile`
paths, or the product name. The boundary check SHALL fail the frontend check when a file breaks this rule, and its own
test SHALL show that it fails on a file that does.

#### Scenario: Import out of the folder
- **WHEN** a file in `shared-ui/angular/` imports from `../../frontend/projects/admin`
- **THEN** the boundary check fails, naming the file

#### Scenario: Picoidp name in a shared file
- **WHEN** a file in `shared-ui/styles/` contains the selector `.idp-card`
- **THEN** the boundary check fails, naming the file and the name

#### Scenario: Clean folder
- **WHEN** no file under `shared-ui/` breaks the rule
- **THEN** the boundary check passes

### Requirement: Shared UI version
The shared UI SHALL carry a version constant, `SHARED_UI_VERSION`, exported from `shared-ui/angular/index.ts` and
re-exported by the kit, so that a build can show which version it contains.

#### Scenario: Constant reachable from the apps
- **WHEN** the kit's index is imported by an app
- **THEN** `SHARED_UI_VERSION` is available with the value in `shared-ui/angular/index.ts`

### Requirement: The reference page is screenshot-checked
The reference page SHALL be the Angular project `reference` in `frontend/projects/reference/`, served in development by
`ng serve reference` on port 4440. It SHALL render the shared components that are plain HTML and CSS in
`shared-ui/styles/` and the Angular components of `shared-ui/angular/`, with fixed sample data in its own code, and SHALL
load the same stylesheets as the admin app. It SHALL NOT be built into the profile or admin bundles, nor into the
server's embedded copy of the apps. It SHALL be checked in the light and the dark theme, at widths of 320, 768 and
1280 px. A screenshot check SHALL capture each combination in a pinned browser image and SHALL compare the result byte
for byte with the accepted baseline of the same name. `development/dev ui-check` SHALL fail on any difference, and SHALL
change the baseline only when asked to regenerate it.

#### Scenario: Unchanged page
- **WHEN** `development/dev ui-check` runs against the running reference page and no picture differs from its baseline
- **THEN** the screenshot check passes

#### Scenario: Changed rule
- **WHEN** a rule in `shared-ui/styles/` or a component of `shared-ui/angular/` changes the rendering of the reference page at one width or theme
- **THEN** the check fails and names the picture that differs

#### Scenario: Missing baseline
- **WHEN** a combination has no accepted baseline picture
- **THEN** the check fails and names the missing picture

#### Scenario: Deliberate change
- **WHEN** a change is meant to alter the look and `development/dev ui-check --update-baseline` is run
- **THEN** the baseline pictures are rewritten and the check passes on the next run

#### Scenario: Browser pinned
- **WHEN** the screenshot check runs
- **THEN** it runs in the image built from `development/reference-shots/Dockerfile`, not in a browser on the host

#### Scenario: Apps do not carry the reference
- **WHEN** the profile or admin app is built for production
- **THEN** the build contains no code or markup of the reference page

### Requirement: The server copy equals the source
The server SHALL embed a copy of `shared-ui/styles/` at `backend/internal/web/static/shared/`, with the same file names and
the same bytes. The copy SHALL be written by `frontend/scripts/sync-shared-css.mjs` and committed. The copy SHALL contain no
file that the source does not have. `frontend/scripts/check.sh` SHALL fail when the copy differs from the source.

#### Scenario: Unchanged source
- **WHEN** `node scripts/sync-shared-css.mjs --check` runs and every file of the copy equals the source file of the same name
- **THEN** the script exits 0

#### Scenario: Changed file
- **WHEN** a byte of a file in `shared-ui/styles/` differs from the file of the same name in the copy
- **THEN** the check exits 1 and names the file as changed

#### Scenario: Missing or extra file
- **WHEN** a file exists in `shared-ui/styles/` and not in the copy, or in the copy and not in the source
- **THEN** the check exits 1 and names the file as missing or extra

#### Scenario: Binary embeds the copy
- **WHEN** the server is built from a checkout
- **THEN** the binary embeds every file of `backend/internal/web/static/shared/`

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

### Requirement: The translation generator belongs to shared-ui
The translation generator SHALL live in `shared-ui/i18n/`. It SHALL read the translations from `i18n/` at the repository root
and the paths of each app from `i18n/config.json`. Where the config omits a path, the generator's fallback is the path the config
would have given (its default for an omitted entry). The `kit` area of the
translations SHALL be checked by the generator like any other area, and its generated module SHALL be the one the kit
exports.

#### Scenario: Generator run from its new place
- **WHEN** `npm run i18n` runs in `frontend/`, or `node ../shared-ui/i18n/i18n.mjs --check` runs there
- **THEN** the generator reads `i18n/` at the repository root and checks or writes the same files as before the move

#### Scenario: Missing kit key
- **WHEN** a language lacks a key of `i18n/en/kit.json`
- **THEN** the generator refuses to write, and names the file and the key

#### Scenario: Generator in the shared folder
- **WHEN** the boundary check runs over `shared-ui/`
- **THEN** it passes for `shared-ui/i18n/i18n.mjs`, which holds no picoidp name and no relative import out of the folder

