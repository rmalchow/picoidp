## MODIFIED Requirements

### Requirement: My applications
`GET /api/me/applications` SHALL list the clients that have a launch URL and that the client gate admits
the caller to, each with its client id, name and launch URL and, when the client has a logo, its logo
URL, ordered by name. A client's login theme SHALL NOT supply its logo. The My apps section SHALL show
each of them as a tile linking to its launch URL, opening a new tab, with its logo, or a generic application
icon when it has none, its name and its launch URL's host, laid out and behaving as the admin Overview's
My applications, and an empty state when there is none. With more than 6 applications the section SHALL offer a filter
field narrowing the loaded list in the browser to the applications whose name or launch URL contains the
typed text, ignoring case, SHALL show a one-line "No applications match" in the list's place when none
does, and SHALL clear the field on Escape. The key "/" SHALL focus that field, unless the focus is in a
text field, select or editable element, a modifier other than Shift is held or a dialog or pop-up menu is open; elsewhere
in the profile app it SHALL do nothing.

#### Scenario: Gate applied
- **WHEN** the client `wiki` lists the group `wiki-editors`, the client `grafana` lists the root folder, both have a launch URL, and alice is not in `wiki-editors`
- **THEN** alice's list contains `grafana` and not `wiki`

#### Scenario: No launch URL
- **WHEN** the client `backup-job` lists the root folder and has no launch URL
- **THEN** no user's list contains `backup-job`

#### Scenario: Follows a move
- **WHEN** the client `wiki` has a launch URL and lists the folder `staff/engineering`, and alice is moved there from `staff/sales`
- **THEN** alice's list contains `wiki`

#### Scenario: Client logo, not theme logo
- **WHEN** alice may open `grafana`, which has the built-in logo `grafana`, and `wiki`, which has no logo while its login theme has one
- **THEN** `grafana`'s entry carries `/static/app-logos/grafana.svg` and `wiki`'s carries no logo URL, and My apps shows the generic icon for `wiki`

#### Scenario: Filtered by URL
- **WHEN** alice may open 8 applications and types `media.EXAMPLE` into the My apps filter, while only `jellyfin` has a launch URL on `media.example.org`
- **THEN** My apps lists only `jellyfin`

#### Scenario: Nothing matches
- **WHEN** alice may open 8 applications and types `zzz` into the My apps filter
- **THEN** My apps shows "No applications match" and no application

#### Scenario: Slash focuses the filter
- **WHEN** alice, with 8 applications, presses "/" on My apps with the focus outside any field
- **THEN** the filter field takes the focus and stays empty

#### Scenario: Slash typed into a field
- **WHEN** alice presses "/" while typing in the My apps filter
- **THEN** "/" is added to the filter text
