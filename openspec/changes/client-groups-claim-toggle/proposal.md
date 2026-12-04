## Why

This change is written **after the fact**. The work was done and tested in the working tree on `main`
(after `9f2a9eb`), uncommitted.

An OIDC client of idp, for example the wiki at `https://wiki.idp.acmealias.org`, can ask for the
**`groups` scope** when a user signs in. A scope is a word the client puts into its sign-in request to
ask for a set of claims, the fields of the ID token. With `groups`, the ID token carries a claim
`groups`: a list of the user's group names, which the wiki uses to decide who may edit.

Until now, each client had a setting **`groups_claim`** with two values:

- `client`, the default: the claim lists only those of the user's groups that the client itself lists
  under "Who may sign in", its **principals**. If `wiki` lists `wiki-editors` and alice is in
  `wiki-editors` and `staff`, the wiki gets `["wiki-editors"]`.
- `all`: the claim lists *every* group of the user, `["staff", "wiki-editors"]`, whatever the client
  lists.

Looking at the client page, the owner found that `all` is the wrong kind of choice. It hands every
client the user's whole group structure, including groups that have nothing to do with it (`hr`,
`finance`, `oncall`). Group names are often informative ("layoff-2027-q1"). The only thing missing was a
way to send *no* groups at all, for a client that asks for the scope by habit but should not get it.
The owner's words: "'Group claims' just a toggle: send or not."

## What Changes

- **The client setting `groups_claim` (`client` | `all`) is replaced by `send_groups`, a boolean.**
  - `send_groups: true`, the default: with the `groups` scope, the ID token's `groups` claim lists the
    user's groups that the client lists as principals, named by name or path as `groups_format` says.
    That is exactly what `client` did.
  - `send_groups: false`: no `groups` claim at all, even when the scope asks for it.
  - The scope gate stays: without the `groups` scope there is no claim either way.
- **Migration `00013_send_groups.sql`**, in `backend/migrations/{sqlite,postgres,mysql}/`:
  - adds `clients.send_groups`, a boolean, `NOT NULL DEFAULT` true (`INTEGER … DEFAULT 1` in SQLite);
  - drops `clients.groups_claim`.

  Every existing client keeps sending groups.
- **Behaviour change for clients that were `all`.** They now get only their listed groups:

  | client `wiki` | before 00013 | after 00013 |
  |---|---|---|
  | stored setting | `groups_claim = 'all'`, `groups_format = 'name'` | `send_groups = true`, `groups_format = 'name'` |
  | principals | `wiki-editors` | `wiki-editors` |
  | alice's groups | `staff`, `wiki-editors` | `staff`, `wiki-editors` |
  | `groups` claim | `["staff", "wiki-editors"]` | `["wiki-editors"]` |

  `deployment/README.md` carries an upgrade note: list the groups such a client needs as principals
  before upgrading. A group listed as principal also *admits* its members to the client (the client
  admission rule), which for a group the client needs in its claim is what one wants anyway.
- **Admin API:** client JSON carries `send_groups` instead of `groups_claim`, on `GET`, `POST` and
  `PATCH`. A `POST` without it creates a client that sends groups. A change is recorded in the audit
  event as `"send_groups": [true, false]`.
- **Admin app:** under Protocol, one field "Groups claim" holds the toggle "Send" and, beside it, the
  groups format select (Name/Path). The select is disabled while the toggle is off, but stays visible and
  keeps its value. In view mode, the toggle is shown read-only and the format is dimmed when not sent.

## Rejected alternatives

- **Keeping `all`, and adding "none" as a third value** (`client` | `all` | `none`). This would answer
  "send nothing", but keep the option that leaks unrelated groups. Its only use is a client that wants
  groups it does not list. Listing them is one click per group, and it makes the client's dependencies
  visible on its page.
- **Option (i): drop `all`, keep no toggle.** The owner was offered this first: every client with the
  `groups` scope gets its listed groups, and that's that. It is the smallest change, but it leaves no
  way to keep groups out of a token of a client that requests the scope regardless, for example a
  third-party app that cannot be configured. The owner chose option (ii), the toggle.
- **Deciding by whether the client lists any group** (no listed group means no claim). Implicit, and it
  breaks the existing scenario "Folder principals add no groups", where a client that lists only a folder
  gets `"groups": []`. That is an empty list, telling the client "this user is in none of your groups",
  not an absent claim.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: MODIFIED "Claims by scope" (no `groups` claim when the client does not send groups; no "all
  groups").
- `admin-api`: MODIFIED "Client administration" (`send_groups`, true by default).
- `admin-ui`: MODIFIED "Client editor" (the toggle sharing one field with the format). This builds on
  `admin-ui-lists-and-forms`' text of the same requirement and must be archived after it.

## Impact

- **Backend:**
  - `backend/internal/directory/clients.go` (model, input, patch, defaults, audit);
  - `backend/internal/oidc/claims.go` (gate on `SendGroups`; always the listed groups);
  - `backend/internal/oidc/oidc.go` (the built-in admin client sends groups);
  - `backend/internal/web/admin_objects.go`, `admin.go` (JSON);
  - migration `00013` in three dialects.
- **Frontend:**
  - `frontend/projects/admin/src/app/fields.ts` and `attr-form.ts` (`pair`/`paired`: a select shown
    beside a toggle in one cell; `disabled`);
  - `admin-api.ts` (types).
- **Docs:** `deployment/README.md`, the upgrade note.
- **Tests:**
  - `backend/internal/oidc/store_test.go` (path format with listed groups only; no claim when off);
  - `backend/internal/directory/store_test.go` (default on);
  - `attr-form.spec.ts`, `client-editor.spec.ts`.
- **Seed and dev data:** nothing referenced `groups_claim`.
- **No new dependency, table, setting or endpoint;** one column replaces another.
- **`passkey-levels`** also modifies `oidc`, but other requirements ("Sign-in for authorization", "Token
  format"), so it does not conflict with this change's "Claims by scope".
