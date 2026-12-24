## Why

Folders are the directory's containers: `staff`, `staff/engineering`, `people/signups`. Today a folder carries only a name, so an administrator who sees a folder in a list or in a client's Access tab cannot tell what it is for. Groups already have an optional description (a sentence such as "Members of the on-call rota"), shown in their details and on their chip. The request is to give folders the same, so the two kinds behave alike.

## What Changes

- A folder gets an optional **description**, stored and validated exactly as a group's description is: optional, up to 1024 characters, searchable with the same rule (a search term matches it case-insensitively, by the same key the group description uses).
- Creating a folder (the create form and the admin API) accepts a description. Editing a folder (its details card and the admin API patch) changes it. Each change is written to the audit trail like a group description change.
- A folder's chip in lists and search results shows its description under the name. A folder without one shows the italic text *no description*.
- **Groups change too, slightly:** a group's chip shows *no description* in italics when it has none. Today the chip shows nothing in that case, which the existing requirement already describes as "a statement that there is none". This is the same placeholder, so folders and groups look alike.

Nothing else changes: no new endpoint, no new permission, no change to how folders are moved, deleted or shown in the tree.

### Worked example

Today the directory holds the folder `people/signups`. After this change the administrator opens it, sees the Description field empty, types "Self-service sign-ups, waiting for approval", and saves. The audit trail records a `folder.update` with the old and new description. In the Folders list, the chip reads:

| Object | Chip |
|---|---|
| folder `people/signups` (described) | name, then "Self-service sign-ups, waiting for approval" |
| folder `staff` (no description) | name, then *no description* in italics |
| group `coaches` (no description) | name, then *no description* in italics |

### Why no migration

The request's first design guess was a new column on the `folders` table, with a database migration in each of the three dialects (SQLite, PostgreSQL, MariaDB). That is not needed. The directory keeps every kind of object in one shared table, `directory_objects`, and that table already has a `description` column and a `description_key` column for the group description. The `folders` table only holds the folder's id. A folder's row therefore has room for a description today, and the migration would only duplicate columns that exist. The change reads and writes those existing columns for folders.

### Rejected

- **A `folders.description` column with a migration.** Rejected: the shared table already holds the column, so a second one would be two places for the same value.
- **A description on the root folder that cannot be edited.** Rejected: the root folder cannot be renamed or moved, but its description is not its name. The root folder accepts a description like any other folder, so the directory's top level can say what it is.
- **Showing the description only in the details card, not on the chip.** Rejected: the request asks for the chip too, and a chip with the description is what makes folders scannable in lists.
- **A separate "note" field.** Rejected: a group's description already does this job, so a second field would only confuse which one to fill in.

## Capabilities

### New Capabilities

None. The change adds a field and a placeholder to existing capabilities.

### Modified Capabilities

- `directory`: folders have an optional description, validated and searchable like a group's; creating and changing it is audited.
- `admin-api`: folder objects carry `description`; the folder create and patch calls accept it; search matches it.
- `admin-ui`: the folder details card and the folder create form show the description field; the chip of a folder or a group shows its description or the italic *no description*.

## Impact

- **Backend, `internal/directory`:** `Folder` gains `Description` and `DescriptionKey`; `folderObject` writes them to the shared row; `objectRow.folder()` reads them; `CreateFolder` and `UpdateFolder` take a description (`UpdateFolder` becomes a patch, as `UpdateGroup` already is); both validate with the group's length rule.
- **Backend, `internal/web/admin_objects.go`:** the folder create and patch handlers accept `description`; the folder JSON carries it.
- **Backend, migrations:** none.
- **Frontend, admin app:** `object-attributes.ts` (folder section gets a description textarea, as the group section has), `create-page.ts` (folder create form), `object-chip.ts` (folder and group placeholder), `admin-api.ts` (folder type).
- **Translations:** one new key, `admin.object_chip.no_description` (or the nearest existing name), in all seven languages.
- **Profile app:** not changed. Its chips show groups only; the folder chip there is not requested.
