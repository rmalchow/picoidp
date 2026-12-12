## MODIFIED Requirements

### Requirement: Catalog check
Every language's catalogs, email templates and the list of offered languages SHALL be generated from one translation
source, English its reference, and committed. The structural checks SHALL fail when a generated file differs from
what the source generates; when a language's source lacks a key of the English source or holds a key it lacks; when an
entry's placeholders differ from the English entry's; when a counted entry lacks a plural category its language uses
or holds one it does not use; when an email exists in one language and not in another, lacks its subject or body, or
uses other values than the English email; when an entry of the server-rendered pages' catalog holds markup; when a key
of that catalog is used by no template or code; and when a template or code uses a key it lacks.

#### Scenario: Missing German key
- **WHEN** a key is added to the English source only
- **THEN** `development/dev ui-check` fails naming the key and the German source file

#### Scenario: Placeholder dropped
- **WHEN** the German entry for "No access to {app}" omits `{app}`
- **THEN** the check fails naming the key

#### Scenario: Unused key
- **WHEN** the last template using a key stops using it and the key stays in the catalogs
- **THEN** the check fails naming the key

#### Scenario: Markup in a catalog
- **WHEN** an entry's text contains `<b>`
- **THEN** the check fails naming the key

#### Scenario: Generated file edited
- **WHEN** a generated German catalog is edited by hand and the source is not
- **THEN** `development/dev ui-check` fails naming the file
