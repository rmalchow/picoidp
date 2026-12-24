## ADDED Requirements

### Requirement: Folder description in the app
The app SHALL show and edit a folder's description as it shows and edits a group's: in the folder's details,
with the same field and the same change rule, and on the folder's create page, after the name, disabled
until a folder is picked. An entity chip of a folder or of a group in lists and search results SHALL show
its description under the name, or, when it has none, the words "no description" in italics.

#### Scenario: Folder without description in a list
- **WHEN** a list shows the folder `staff` with no description
- **THEN** its chip shows "no description" in italics under the name

#### Scenario: Group without description in a list
- **WHEN** a list shows the group `coaches` with no description
- **THEN** its chip shows "no description" in italics under the name, as a folder's chip does

#### Scenario: Folder described in details
- **WHEN** an administrator changes the description of `people/signups` in its details and saves
- **THEN** only the description is sent, and the chip of `signups` shows the new text
