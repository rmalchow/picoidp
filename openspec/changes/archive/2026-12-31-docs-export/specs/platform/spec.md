## ADDED Requirements

### Requirement: Documentation export
The binary SHALL write its embedded documentation site to a folder with the command `idp docs export <dir>`, and
exit. The command SHALL read no configuration, credentials or database, and SHALL NOT start the server. It SHALL
write every file of the site under its embedded path, with the same bytes the server serves under `/docs/`. It
SHALL create `<dir>` when it does not exist, and SHALL refuse, without writing anything, a `<dir>` that holds any
entry. It SHALL exit 0 when every file is written, 2 on wrong arguments, and 1 otherwise, including a binary
built without the site.

#### Scenario: Export
- **WHEN** `idp docs export /tmp/out` runs on a binary with the site built, with no `IDP_*` variable set
- **THEN** `/tmp/out/index.html` exists with the bytes the server answers at `/docs/`, and the command exits 0

#### Scenario: Folder not empty
- **WHEN** `idp docs export /tmp/out` runs and `/tmp/out` holds a file
- **THEN** the command exits 1 naming `/tmp/out`, and writes nothing

#### Scenario: Wrong arguments
- **WHEN** `idp docs` or `idp docs export` without a folder, or with an extra argument, runs
- **THEN** the command exits 2 with a usage line on standard error

#### Scenario: No built site
- **WHEN** the binary has no built site
- **THEN** `idp docs export <dir>` exits 1 naming the missing build, and writes nothing
