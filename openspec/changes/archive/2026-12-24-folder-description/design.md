## Context

A group's description lives in the shared `directory_objects` table, in the `description` and
`description_key` columns. The table holds every kind of object (folders, users, groups, clients), one row
each, and the kind-specific columns are NULL for the kinds that do not use them. The `folders` table only
holds the folder's id, which points to the row in `directory_objects`.

So a folder already has columns that can hold a description. What is missing is the code: the `Folder`
type has no description field, `folderObject` writes none, `objectRow.folder()` reads none, the folder
create and update calls take only a name, and the admin app shows no description for a folder.

Worked example, on the folder `people/signups` (its row has `description` NULL today): after the change,
the administrator's save writes `description = 'Self-service sign-ups, waiting for approval'` and
`description_key = db.Key(...)` to the same row, and the search key that already covers group descriptions
(`o.description_key LIKE ...` in `internal/directory/search.go`) finds the folder with no change to the
search code.

## Goals / Non-Goals

**Goals:**
- A folder can carry a description that is validated, stored, audited, searchable and shown exactly as a group's.
- The change adds no table, column or migration, and no new endpoint.

**Non-Goals:**
- Changing the description rules for groups or any other kind.
- Showing folder descriptions in the profile app (its chips show groups only).
- Replacing the `directory_objects` shared table with per-kind tables.

## Decisions

**Use the existing shared columns, no migration.** The alternative was a `folders.description` column with
a migration in all three dialects (SQLite, PostgreSQL, MariaDB). Rejected: a second column for the same
value would need every write to keep two copies in step, and the three migrations would duplicate what the
baseline already has. The store tests, which run on all three databases, cover the existing columns.

**`UpdateFolder` becomes a patch, as `UpdateGroup` is.** `UpdateGroup` takes a `GroupPatch` whose fields
are pointers, so a change names only what it sets. `UpdateFolder` took a name. It now takes a
`FolderPatch{Name, Description *string}`, so the admin API has one shape for both kinds. Its only callers
are the admin API's patch path and one directory test. Rejected: a second method `UpdateFolderDescription`,
which would add a call path with its own audit and validation to keep in step.

**`CreateFolder` keeps its signature; a new `CreateFolderWithDescription` takes the description.** The
existing `CreateFolder(ctx, actor, parentID, name)` has about sixty call sites, in the directory tests, the
web tests, the OIDC tests and the seed script, all of which create folders without a description. Changing
its signature would touch every one for no behaviour. `CreateFolder` now delegates with "", and the admin
API's create path calls `CreateFolderWithDescription` with the body's value.

**Root folder accepts a description.** The root cannot be renamed, moved or deleted, but its description is
not its name, so it is editable. The alternative, a fixed description, was rejected because the top level
is where an administrator most needs to say what the directory is for.

**The placeholder is shared.** A folder chip and a group chip both show "no description" in italics when
empty. Groups already had the rule in the spec ("or a statement that there is none") but the chip showed
nothing; the change makes the code match the spec for both kinds at once.

**Spec deltas are ADDED, not MODIFIED.** The three existing requirements that mention descriptions (Folder
tree, Directory writes, Search) keep their text. The new behaviour is a new requirement in each capability,
which keeps the change reviewable without copying long blocks and risking a change to their wording at
archive time.

## Risks / Trade-offs

- **Signature change of `UpdateFolder`.** → Compile-checked; its callers are the admin API's patch path and
  one directory test, and `go build` and `go vet` pass across the module.
- **A folder's description that was stored before this change.** → None can exist: the columns are NULL for
  folders today, and the migrations do not touch them.
- **The chip placeholder appears on every group without a description.** → Intended; the spec already asks
  for it, and it tells an administrator where to add one.
- **Audit detail for an unchanged description.** → The patch records a change only when the value differs
  (as `UpdateGroup`'s `setChange` does), so saving an unchanged folder writes no event.

## Migration Plan

None: no schema change. Deploying the change is a normal release. Rollback is a code revert; folder
descriptions written while the change was live stay in the shared column and are simply not shown by the
older code, which is harmless.

## Open Questions

- The profile app's chips show groups; if folder chips appear there later, they should follow this change's
  placeholder. Not decided here.
