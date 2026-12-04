## Context

The `groups` claim is built in `backend/internal/oidc/claims.go`. Before this change:

```go
if hasScope(scope, "groups") {
    gs, err := groupsClaim(tx, c, groups)   // c.GroupsClaim: "client" or "all"
    …
    m["groups"] = gs
}
// groupsClaim: unless "all", keep only listedGroups(tx, c.ID); then name or path
```

`listedGroups` returns the group principals of the client, the groups under "Who may sign in". A
client's principals both **admit** users (only users covered by a principal may sign in, change
`client-admission`) and, for groups, **select** what the claim carries.

The setting was stored in `clients.groups_claim`, created by migration `00007_oidc.sql`:
`TEXT NOT NULL` in SQLite and PostgreSQL, `VARCHAR(16) NOT NULL` in MariaDB. Migration `00008` wrote
`'client'` for the built-in admin client.

**Relation to other open changes:**

- **`passkey-levels`** modifies the `oidc` requirements "Sign-in for authorization" and "Token format",
  not "Claims by scope". The two `oidc` deltas are independent. Archived in either order, both apply
  cleanly, because a delta replaces whole requirements.
- **`admin-ui-lists-and-forms`** modifies "Client editor" too. This change's delta is that text plus the
  toggle sentence and one scenario, so it must be archived **after** `admin-ui-lists-and-forms`.
  Archived before it, `admin-ui-lists-and-forms` would overwrite the toggle sentence.

## Goals / Non-Goals

**Goals:**

- one boolean, "send the groups claim or not";
- what is sent is always the listed groups;
- existing clients keep their behaviour except the `all` case, which is documented.

**Non-Goals:**

- per-client claim mapping;
- renaming groups in the claim;
- a groups claim in the access token.

## Decisions

### 1. `send_groups` replaces `groups_claim`, default true

```go
// directory.Client
SendGroups bool `gorm:"column:send_groups"`
// ClientInput: SendGroups *bool   (nil: true)
// ClientPatch: SendGroups *bool   (nil: unchanged)
```

`ClientInput.SendGroups` is a pointer so that "not given" and "false" differ: `POST /api/clients`
without the field creates a sending client, as the old empty `GroupsClaim` meant `client`. The patch
records a change in the audit event like every other setting:

```json
{"changes": {"send_groups": [true, false]}}
```

The validation `must be "client" or "all"` is gone: a boolean has no invalid value.

### 2. The claim: gate, then always the listed groups

```go
if hasScope(scope, "groups") && c.SendGroups {
    gs, err := groupsClaim(tx, c, groups)   // listed groups only, then name or path
    …
}
```

Off means **no claim**, not `"groups": []`. An empty list says "this user is in none of your groups";
an absent claim says "not told". A client that requests the scope but is configured not to get it should
see the latter. Worked example, with alice in `wiki-editors` (folder `apps/wiki`) and `staff`, `wiki`
listing `wiki-editors`, scope `openid groups`:

| `send_groups` | `groups_format` | ID token |
|---|---|---|
| true | name | `"groups": ["wiki-editors"]` |
| true | path | `"groups": ["/apps/wiki/wiki-editors"]` |
| false | name or path | no `groups` |

The built-in admin client (`backend/internal/oidc/oidc.go`) is created with `SendGroups: true`. It does
not ask for the scope, so nothing changes for it.

### 3. Migration 00013: add with default true, then drop

```sql
-- sqlite
ALTER TABLE clients ADD COLUMN send_groups INTEGER NOT NULL DEFAULT 1;
ALTER TABLE clients DROP COLUMN groups_claim;
-- postgres
ALTER TABLE clients ADD COLUMN send_groups BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients DROP COLUMN groups_claim;
-- mysql (MariaDB)
ALTER TABLE clients ADD COLUMN IF NOT EXISTS send_groups BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients DROP COLUMN IF EXISTS groups_claim;
```

- **Default true for every existing row**, including those that were `all`. They keep *sending*;
  only the set shrinks to the listed groups.
- **Rejected: false for clients that were `all`.** It would silently stop a working claim. The shrunken
  claim at least still carries what the client lists.
- **Booleans follow the repo's convention per dialect:** `INTEGER` 0/1 in SQLite, `BOOLEAN` in
  PostgreSQL and MariaDB, as `confidential` in `00007`.
- **`IF [NOT] EXISTS` on MariaDB**, as in `00012`: MariaDB commits each DDL statement at once, so a rerun
  after a failure between the two statements must pass the step already done. PostgreSQL runs the
  migration in one transaction. SQLite's `DROP COLUMN` (since 3.35; the pure-Go driver bundles a newer
  one) works because `groups_claim` is in no index, constraint or view.
- **No Go step.** The old value is not needed to compute the new one.
- **No `-- +goose Down`**, as in every migration of the repo.

The migration test (`internal/db/migrate_test.go`) migrates up to version 8 and inserts rows with
`groups_claim`. That stays correct, because the column exists at that version. All of `development/dev
test` runs the whole chain on all three databases.

### 4. Admin app: one field "Groups claim" — [Send ◯] [Name ▾]

```
Protocol
 Grant types    ● authorization_code
                ● refresh_token
                ○ client_credentials
 Groups claim   [◉ Send]  [ Name        ▾ ]
                With the groups scope: the groups listed under Who may sign in.
```

The owner asked for the toggle and the format "together", as one setting. `attr-form.ts` gained two
field properties:

- `pair: 'groups_format'` on the toggle field `send_groups`;
- `paired: true` on `groups_format`, which then gets no cell of its own and is rendered beside the
  toggle.

Both stay separate fields of the form, so "send only changed fields" works unchanged: switching the
toggle off and saving sends `{"send_groups": false}`. `disabled: (form) => !form.send_groups` on
`groups_format` disables the select in edit mode and dims its value in view mode. The toggle's visible
text is "Send" and its accessible name "Send groups claim", so a screen reader does not announce just
"Send".

**Rejected: hiding the format while groups are not sent.** The cell would change height and content
when toggling, the kind of jump `admin-ui-lists-and-forms` removes everywhere. Hiding it would also
forget that `path` was chosen.

## Risks / Trade-offs

- **A relying party that depended on `all`** loses groups after the upgrade. → The upgrade note in
  `deployment/README.md`, placed with the other "Upgrading to …" notes, says to list those groups first.
  Listing a group also admits its members (client admission). For a group the client needs in its
  claim, that is normally intended. Where it is not, the client already admitted those users through
  another principal, since a user must be admitted to get a token at all.

## Migration Plan

1. Before upgrading, find the clients with `groups_claim = 'all'` and list the groups they need under
   "Who may sign in".
2. Upgrade: migration `00013` runs at start. Stop every replica first, as for every migration.
3. Nothing to roll back in data. A downgrade would need `groups_claim` re-added by hand, with `'client'`
   for every row.
