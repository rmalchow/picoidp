# app-texts Specification

## Purpose
TBD - created by archiving change app-texts-kit-i18n. Update Purpose after archive.
## Requirements
### Requirement: App texts are read by key
The admin and profile apps SHALL show every text a person reads from the app's catalogue, by its key. A component SHALL NOT
hold a text of its own. A text SHALL be written in the catalogue for each offered language, and the generated modules SHALL
be checked by the kit's message tool.

#### Scenario: A new text
- **WHEN** a component needs a text that no catalogue holds
- **THEN** the key is added to the English catalogue and to every other language before the check passes

#### Scenario: A literal word in a template
- **WHEN** a template holds a word a person reads that is not a key and is not listed in the allow list
- **THEN** the message tool's check fails

### Requirement: Language chosen in the apps
The admin and profile apps SHALL show the language the server returns for the browser (`language` in `GET /api/session` or
`GET /api/me`). Their language menu SHALL list every offered language, named in itself, and SHALL save a choice with the
app's `PATCH` endpoint before showing it.

#### Scenario: Choosing German
- **WHEN** a reader chooses Deutsch in the language menu
- **THEN** the page shows its texts in German and the choice is saved for the browser

#### Scenario: Unknown language
- **WHEN** the server returns a language that is not offered
- **THEN** the page shows English

