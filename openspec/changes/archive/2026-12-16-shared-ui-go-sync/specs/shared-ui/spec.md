## ADDED Requirements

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
