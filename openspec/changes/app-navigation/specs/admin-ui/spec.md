## MODIFIED Requirements

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of users, groups,
clients and folders as their sections list them by default (active users only; no folder above the caller's
roots), each linking to its section, and, for a caller offered the whole directory's audit log, its latest
events and the sign-in statistics card. A caller who holds no more than `read` on any root SHALL be told
that they may look but not change anything. For every caller, roots or none, the Overview SHALL show a
section "My applications" listing the caller's applications as the admin API returns them, each with its
logo or a generic application icon and its name, as a link to its launch URL opening a new tab, and SHALL
leave the section out when the list is empty or cannot be read.

#### Scenario: Delegated scope stated
- **WHEN** bob, holding `write` and `credentials` recursively on `staff/engineering`, opens the admin app
- **THEN** the Overview shows `engineering` with `read`, `write` and `credentials`, and says that he cannot create, delete or move objects or grant access there

#### Scenario: Counts as the lists
- **WHEN** bob, whose root `staff/engineering` holds 8 users of whom alice is disabled and no subfolder, opens the Overview
- **THEN** it shows 7 users, as the Users list shows them, and 1 folder, his root

#### Scenario: Read-only caller
- **WHEN** walter, holding only `read` on the root folder, opens the Overview
- **THEN** it says that he may look at the whole directory without changing anything, and shows no sign-in statistics

#### Scenario: My applications
- **WHEN** carol, whom `grafana` and `wiki` admit, both with a launch URL, opens the Overview
- **THEN** a section "My applications" lists `grafana` and `wiki`, each linking to its launch URL

#### Scenario: No applications
- **WHEN** walter, whom no client with a launch URL admits, opens the Overview
- **THEN** it shows no "My applications" section
