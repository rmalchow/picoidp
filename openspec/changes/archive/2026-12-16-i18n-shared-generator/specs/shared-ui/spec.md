## ADDED Requirements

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
