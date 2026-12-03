## Context

What exists on `main` after `admin-ui`, `client-admission`, `flat-groups` and `read-upwards` (all archived
2026-12-03; `openspec/specs` holds their text, which every MODIFIED requirement of this change starts from):

- **The admin app** (`frontend/projects/admin/src/app/`, Angular, standalone components, *signals* —
  Angular's reactive values: a template re-renders when a `signal()` or `computed()` it reads changes).
  The shell `app.ts` is the kit's top bar (search, "Audit log", "My profile", then the kit's user, theme
  button and sign-out) and two
  panes: the tree (`tree.ts`, `tree-store.ts`) on the left, the routed view on the right. Routes
  (`app.routes.ts`): `''` start cards, `objects/:id/:tab`, `objects/:id/new/:kind`, `search`, `audit`.
  The object pane (`object-pane.ts`) has tabs per kind (`rules.ts` `tabsOf`): Attributes, Members
  (group), Memberships (user, group), Access (with `acl`), Audit. Sections: `members.ts`,
  `memberships.ts`, `access.ts`, `audit-list.ts`, `client-editor.ts`, `user-attrs.ts`, `group-attrs.ts`,
  `folder-attrs.ts`; the picker `picker.ts` (search after 2 characters, the tree when folders are
  accepted); the top bar's dropdown `live-search.ts`. `AdminApi` (`admin-api.ts`) has one method per
  endpoint.
- **The kit** (`frontend/projects/kit/src/`): tokens (`styles/_tokens.scss`: `--color-*`, `--space-1…6`,
  `--radius-s` 3 px, `--radius-m` 6 px, `--font-size-xs…2xl`, light and dark), base/forms/tabs styles,
  `Icon` over lucide (an icon set imported per icon in `icons.ts`), `Avatar`, `TopBar`, `Theme`. The
  profile app uses the same kit.
- **The admin API** (`backend/internal/web/admin*.go`), the shapes this design changes:
  - `GET /api/search?q=` (`admin_objects.go` `search`): `q` 2–100 characters; `directory.Search` reads up
    to 200 per kind (`searchPerKind`) by `LIKE` on `name_key`, `username_key`/`email_key`, `slug`, ordered
    by key, folders first; `readable()` then keeps those the caller can read, at most 50
    (`searchLimit`). Results are full objects with `permissions`, no `path`.
  - `GET /api/groups/{id}/members` → `{"items": [{"member": {"id","kind","name"}, "expires_at", "note"}]}`,
    unpaged, direct members only.
  - `GET /api/principals/{id}/memberships` → `{"direct": [{"group": {"id","name"}, "expires_at", "note"}]}`,
    unpaged, users only (after `flat-groups`, which removed `all` and answers 404 for a group).
  - `GET /api/objects/{id}/acl` → `{"items": [entryOut]}`, `entryOut` =
    `{"id","permission","recursive","inherited","principal": {"id","kind","name"},"target": {"id","name"}}`
    (target without kind). Nothing lists entries by principal.
  - `GET /api/audit?object=&before=&limit=` → `{"items": [eventOut], "next": <event id>|null}`;
    `eventOut.target` is `{"id","kind"}` only. `next` is the id of the page's last event when the page is
    full; the server reads that event's `(occurred_at, id)` and continues strictly below it. An unknown
    `before` is 400 naming `before`. This is the **cursor convention** this change reuses.
  - References inside responses (`ref` in `admin.go`: `{"id","kind"?,"name"}`) carry no permissions,
    path, email or state.
- **Access** (`backend/internal/access/`): `Effective(user, paths)` (permissions per path, batched),
  `Entries(target)` (incoming), `EntriesFor(user, target)`, `Roots(user)`, `Grant`/`Revoke` (the granting
  rule; both refuse the `System` actor), unexported `put` (the insert-or-update with its `acl.grant` audit
  event, used by the bootstrap hook as `System`). Principal sets are cached 5 s. Table `acl_entries` with
  the index `acl_entries_principal (principal_id)` on all three dialects.
- **Directory** (`backend/internal/directory/`): `List(folder)`, `Search`, `Memberships(group)`,
  `MembershipsOf(member)`, `GroupsOf(member)` (direct groups only after `flat-groups`), `Members(group)` (one level after `flat-groups`),
  `UserByLogin`, `ClientBySlug`, `Children(folder)`. Keys (`name_key`, `username_key`, `email_key`) are the
  case-folded forms (`db.Key`) used for uniqueness and search. The root folder has the fixed id
  `00000000-0000-0000-0000-000000000001` (`directory.RootID`).
- **`client-admission`** (separate change, archived 2026-12-03): a client admits an explicit list of principals —
  users, groups, folders (a folder admits every active user in or below it); the `restricted` flag is gone;
  an empty list admits nobody. It adds `POST /api/clients/{id}/principals` (`{"principal_id": …}`) and
  `DELETE /api/clients/{id}/principals/{principal}`, both answering with the client, the client JSON field
  `principals: [{"id","kind","name","path"?}]` (`path` as the readable folders above, `{id, name}`, for a
  principal the caller can read) and the audit action `client.principals`. Those are *its* specification;
  this design uses them and only adds `permissions` and the displayed attributes to those references
  (Decision 12).
- **`read-upwards`** (archived after `flat-groups`): holding `read` on
  an object grants `read` on every folder above it — their attributes and path only; listings stay
  filtered per object. Consequence here: the `path` of every object the caller can read is complete, from
  the root folder down, and every caller with any entry can read the root folder. This change therefore has
  no leading "…" in paths, no root-id constant in the app, and its folder tree starts at the root for
  everyone (Decisions 1 and 3). The session's `roots` stay "where the caller's entries start" and gain
  `path` (Decision 7 shows it); `GET /api/objects/{id}/effective` gains `read_from_below` ("Check a user",
  Decision 10); and this change's read scope admits the folders above every target (Decision 5). Its deltas
  of admin-api "Browsing" and "ACLs over the API" and admin-ui "Directory browser" start from
  `read-upwards`' text; admin-ui "Object editing" too, except that the ACL clauses (including "read from
  below") move to this change's "Access section".
- **`flat-groups`** (archived, migrations `00010` Go flatten and `00011` schema): groups no longer
  nest. A group's members are users only; folders as principals take the place groups of groups had (a
  folder stands for every user in or below it). access-control's "Principals" then decides a user's
  permissions on the user, the groups it is a direct member of, and the folders above the user and above
  each of those groups (`access.expand`); the
  memberships listing of a user is its groups. This design assumes that model throughout: there are no
  nested memberships to page, filter or explain.
- **Dev stack**: `development/dev` (`up`, `status`, `test`, `check`, `ui-check`, `rp`, …); the dev relying
  party `backend/cmd/rp` already shows the pattern of a dev-only Go program that opens the dev database
  through `IDP_DATABASE_URL` and writes through `directory` as `System`.

The inputs: the owner's brief of 2026-12-03 (section A decided, B findings, D visual quality), the Playwright
run's screenshots, and a reviewer's proposal (Incoming/Outgoing, the outgoing endpoint's visibility rule),
which this design follows except where the owner decided otherwise (the reviewer kept the tree as main
navigation and kept a Members tab; both are gone here).

## Goals / Non-Goals

**Goals:**

- An administrator finds any user, group or client in two clicks, without knowing its folder.
- Every object is named the same way everywhere, with where it sits.
- A group's members and a user's groups are on the object's first page.
- "Who may do what here" and "what may this one do, where" are both one tab away, in the same row layout.
- A delegated administrator sees their scope stated, not inferred.
- The app looks modern and calm in both themes, at 1440 px and at 390 px.
- A rerunnable dev seed gives everyone the same realistic directory to try this on.
- API additions stay within the existing visibility rules; nothing new is disclosed.

**Non-Goals:**

- **Client admission itself** (the principal list, migration of open clients): `client-admission`.
- **Bulk operations**, CSV import/export, drag and drop: not asked for.
- **Paging a folder's children.** `GET /api/folders/{id}/children` stays unpaged; a large folder is read
  through the Users list with "in folder" (Decision 4).
- **Real-time updates**, translations: as in `admin-ui`.

## Decisions

### 1. Navigation: a sidebar, flat lists, and the tree only for folders

The shell becomes **top bar + sidebar + content**. The top bar keeps brand and search and ends in the
user menu (Decision 19: "My profile", the theme switch and "Sign out" in one dropdown); "Audit log" moves
into the sidebar.

```
┌───────────────────────────────────────────────────────────────────────────────────────────┐
│ ◉ PicoIDP  Administration        [ 🔍 Search users, groups, clients…  ]     (EA) Erika Admin ▾ │
├──────────────────┬────────────────────────────────────────────────────────────────────────┤
│                  │                                                                        │
│  ◫  Overview     │   (routed content, max 72rem wide, padding 2rem)                       │
│                  │                                                                        │
│  DIRECTORY       │                                                                        │
│  👤 Users        │                                                                        │
│  👥 Groups       │                                                                        │
│  🔌 Clients      │                                                                        │
│  📁 Folders      │                                                                        │
│                  │                                                                        │
│  ACTIVITY        │                                                                        │
│  📜 Audit log    │   ← only when a root is the root folder carrying admin (as today)      │
│                  │                                                                        │
└──────────────────┴────────────────────────────────────────────────────────────────────────┘
   15rem, --color-surface-sunken, active item: pill in --color-primary-subtle, icon tinted
```

Routes (relative to `/admin/`):

| Path | View | Sidebar item |
|---|---|---|
| `` | Overview (Decision 7) | Overview |
| `users`, `groups`, `clients` (`?q=&inactive=1&under=<folder id>`) | list page (Decision 4) | Users / Groups / Clients |
| `folders` | redirect to the caller's first folder root (`objects/<id>/attributes`); without one, "You cannot browse any folder." | Folders |
| `objects/:id/:tab` | object page, `tab` ∈ `attributes`, `access`, `audit` (Decision 8) | by the object's kind |
| `objects/:id/access?view=outgoing` | Access, Outgoing view (Decision 10) | by kind |
| `objects/:id/new/:kind` | create form | Folders |
| `search?q=&kind=` | search page (Decision 5) | none |
| `audit` | whole-directory audit log | Audit log |
| `**` | redirect to `` | |

**Folder pages carry the tree.** On every folder's object page (and so on `folders`), the content area is
split: the tree on the left (16rem), the folder's page on the right. On a user, group or client page there
is no tree: the chip's path line and the breadcrumb say where it sits. The tree shows **folders only**
(users, groups and clients are in the folder's contents list and in the flat lists).

**Tree behaviour** (owner decision): a click on a folder's name selects it (navigates to its page) *and*
toggles it open or closed; a click on the chevron only toggles. The tree starts at the root folder
`Directory` for every caller (with `read-upwards`, any entry makes the root and every folder above the
caller's objects readable), and on load it is open along the path to each of the caller's roots: the full
administrator sees `Directory` open with `staff` and `contractors`; bob sees `Directory › staff ›
engineering` open, with no other folder under `Directory` or `staff`, because listings stay filtered per
object. All of that already exists since `read-upwards` (its implementation notes): `TreeStore.start(roots)`
sets `top` (the root folder), `nodes` is `[top]` or `[]`, an `effect` on the session's roots calls it, and
`reveal` opens the way down from the root; the session's roots carry `path` (`[]` for the root folder
itself). This change moves that tree into `folder-tree.ts` on folder pages and adds the click-to-toggle
behaviour; it does not rebuild the store.

Worked example, `e2e-admin` clicks `staff` twice:

```
 click 1 on "staff"  →  /admin/objects/<staff>/attributes, staff opens     ▾ 📁 Directory
                                                                               ▾ 📁 staff   ← selected
                                                                                 ▸ 📁 engineering
                                                                                 ▸ 📁 finance …
 click 2 on "staff"  →  stays on staff's page, staff closes                    ▸ 📁 staff   ← selected
 click on ▸ of "engineering" (chevron)  →  engineering opens, staff stays selected
```

**Mobile (below 48rem):** the sidebar becomes a drawer behind a menu button at the left of the top bar
(new kit icon `menu`); on folder pages the tree collapses behind a "Folders" button above the content,
as the whole-app tree does today. Navigating closes both.

*Rejected:* keeping the tree as the main navigation (the reviewer's proposal). Finding "every client"
means opening every folder; the owner decided for flat lists. *Rejected:* a tree that also shows users,
groups and clients (today). With 25 people in six folders the tree becomes the list it was meant to
replace, and the folder's page lists its contents anyway. *Rejected:* tabs in the top bar instead of a
sidebar. Six sections plus search plus user do not fit at 1024 px, and a sidebar is where administrators
expect section navigation.

### 2. Visual language

The owner asks for a modern, fresh look (brief D): generous whitespace, clear hierarchy, soft chip and card
surfaces, restrained per-kind colour, consistent icon sizes, aligned columns, calm typography, subtle hover
and selected states, polished empty states, both themes good. Where a strict accessibility rule would block a
nicer pattern (hover-revealed row actions, icon-only buttons with tooltips, denser chips, custom controls),
the nicer pattern wins, keeping three basics: **every control reachable by keyboard, a visible focus ring,
readable contrast** (text ≥ 4.5:1 on its surface; muted text ≥ 4.5:1 too, which the existing
`--color-text-muted` meets in both themes).

**Tokens.** The kit's existing tokens keep their values (the profile app must look the same); the kit gains
*additive* tokens, and the admin app's `styles.scss` defines the per-kind accents:

| Token | Light | Dark | Use |
|---|---|---|---|
| `--radius-l` (kit, new) | 10px | 10px | cards, list containers, popovers |
| `--radius-xl` (kit, new) | 14px | 14px | overview tiles, empty-state panels |
| `--space-7` (kit, new) | 3rem | 3rem | page top padding, empty states |
| `--shadow-card` (kit, new) | `0 1px 2px rgb(22 26 32/.04), 0 4px 12px rgb(22 26 32/.04)` | `0 1px 2px rgb(0 0 0/.3)` | cards (replaces the hard border look) |
| `--color-surface-raised` (kit, new) | `#ffffff` | `#1b2028` | cards on `--color-bg` |
| `--kind-folder`, `--kind-folder-bg` | `#b26a00`, `#fdf3e1` | `#f0b45a`, `#33260f` | folder icon and its soft circle |
| `--kind-user`, `--kind-user-bg` | `#0b5cad`, `#eaf2fb` | `#7ab4ff`, `#16243a` | user |
| `--kind-group`, `--kind-group-bg` | `#6b3fb5`, `#f1ebfb` | `#b79cf0`, `#261c3a` | group |
| `--kind-client`, `--kind-client-bg` | `#0f7c74`, `#e3f5f2` | `#5cc8bc`, `#122f2c` | client |

Accent pairs are used only for the kind icon and its circle, the sidebar item's icon and the tree's folder
icons — never for text or whole rows ("restrained"). Status colours stay the kit's tones (`--tone-ok`,
`--tone-bad`), plus a muted amber `--tone-warn`/`--tone-warn-bg` (kit, new) for "expires on …".

**Spacing scale and rhythm.** Page padding `--space-6` (2rem) at ≥ 48rem, `--space-4` below; vertical gap
between cards `--space-5` (1.5rem); inside a card `--space-5` padding, `--space-4` between field rows; list
rows 3.5rem (chip with two lines) or 4.25rem (three lines), dividers `1px var(--color-border)` inset by the
chip's avatar width so they start under the text. Content width at most 72rem.

**Typography.** One scale, calm: page title `--font-size-2xl` weight 600; card title `--font-size-l`
weight 600; field labels `--font-size-xs`, weight 500, muted, letter-spacing .02em; body `--font-size-m`;
chip line 2 and 3 `--font-size-s`, muted. No uppercase except the sidebar's group labels ("DIRECTORY").

**Icons.** 16 px inline, 18 px in buttons and the sidebar, 20 px in chips' circles (32 px circle), 14 px in
compact chips (24 px circle). New kit icons: `menu` (Menu), `external-link` (ExternalLink), `info` (Info),
`arrow-right` (ArrowRight), `more` (Ellipsis), `filter` (ListFilter), `cog` (Settings, for the `system`
actor), `layout` (LayoutDashboard, Overview), `clock` (Clock, expiry marks).

**Cards and lists.** A card (`kit-section`, restyled in the admin app's `styles.scss`) is
`--color-surface-raised`, `--radius-l`, `--shadow-card`, no visible border in light, a `--color-border`
hairline in dark. A list is one card whose rows are chips; row hover `--color-surface-hover`; the
selected/current row `--color-primary-subtle`.

**Row actions.** Per-row actions (Revoke, Remove, Renew) are **icon buttons** (`delete`, `x`, `refresh`)
with a `title` tooltip and an `aria-label`, revealed on row hover and on `:focus-within` (so keyboard users
reach them by tabbing into the row); on touch devices (`@media (hover: none)`) they are always visible. A
destructive one still asks inline (the existing `Confirm` turns the icon into "Revoke read on staff from
alice? Confirm · Cancel").

**Buttons.** Primary actions (Save, Grant, "New user") are filled `--color-primary` with `--radius-m`;
secondary are ghost buttons; "New …" links are styled as primary buttons everywhere, consistently.

**Empty states.** A soft panel: the kind icon in a 48 px accent circle, one sentence, and the action when
the caller may take it. Examples: "No groups match “wiki”." with "Clear search"; "This folder is empty." with
"New user" / "New group" when the folder's permissions contain `create`; "No one may sign in to wiki yet."
with "Add".

**Budgets.** Angular's per-component style budget (6 kB warning, 8 kB error, `angular.json`) is why shared
styles (chip, list rows, cards, row actions, Access grid) live in `projects/admin/src/styles.scss`, not in
component styles, as `.adm-table` does today.

*Rejected:* a UI component library (Angular Material, PrimeNG). A new dependency of several hundred kB for
a dozen patterns the kit's tokens already carry, and a look the owner would have to restyle anyway.
*Rejected:* changing existing kit token values (e.g. `--radius-m` to 10 px): it would restyle the profile
app as a side effect. *Rejected:* colour-coding whole rows by kind: loud, and the icon circle already says
it.

### 3. The entity chip

One component, `EntityChip` (`frontend/projects/admin/src/app/chip.ts`, selector `idp-chip`), names every
directory object in the app. Inputs: `obj` (a full object or a reference, Decision 12), `size`
(`'list'` three lines, `'compact'` two lines, `'inline'` one line), `link` (default true), `showPath`
(default true).

```
 list (Users list, search page)                          compact (members, Access rows, audit)
 ┌──────────────────────────────────────────────────┐    ┌──────────────────────────────────────┐
 │ (AS)  alice  alice@idp.acmealias.org        ⏱ expires │    │ (👥) eng-admins                       │
 │       Directory › staff › engineering   31 Mar 27 │    │      Directory › staff › engineering     │
 │       Alice Smith                                 │    └──────────────────────────────────────┘
 └──────────────────────────────────────────────────┘
   avatar 32px (image, else initials       line 1: name = link (weight 500) + muted email (users)
   in the kind's soft circle; non-user     line 2: folder path, each folder a link, "›" between;
   kinds: the kind icon in its circle)              "Directory" for the root (always first:
                                                    paths are complete, `read-upwards`)
                                           line 3: description / display name, or italic
                                                    "no description" (list size only)
 inline (audit details, notices):  (👥) eng-admins
```

**Line 3 by kind**: user → display name; group → description; client → display name; folder → nothing.

**Status marks** sit at the end of line 1 as small pills: `Disabled` (bad tone), `Expired 2027-03-31` (bad),
`Expires 2027-03-31` (warn, `clock` icon), `Deleted` (muted, audit only). A disabled or expired user's
name is muted.

**Links.** The name links to `/admin/objects/<id>` and each path folder to its page. A reference whose
`permissions` are empty (the caller cannot read it, e.g. a member outside the caller's delegation) renders
its name as plain text with the tooltip "You cannot open this object", instead of a link to the 404 view
(admin-ui Decision 6's accepted wart goes away, because references now carry permissions: Decision 12).

**Path line.** `path` lists the folders above the object, root first. With `read-upwards` every folder
above a readable object is readable, so for a readable object the path is complete: bob, who holds entries
only on `staff/engineering`, sees alice's chip read "Directory › staff › engineering", each folder a link
he can open (its attributes; its listing shows only what he may read). A reference the caller cannot read
carries no path at all (Decision 12) and its chip shows no path line — "unlocated", not "…".

Used in: the three lists, folder contents (`showPath` false: every row is in this folder), the top bar's
dropdown (compact) and the search page (list), picker results (compact), Access rows (compact), members and
memberships (compact), the Overview's roots (compact), audit actor and target (compact) and details
(inline), the client's "Who may sign in" (compact).

*Rejected:* separate "user row", "group row", … components per context (today's state, the cause of the
inconsistency). *Superseded by `read-upwards`:* the leading "…" for paths that start below the root, and the root-id
constant `ROOT_ID` in `rules.ts` (with its Go test) that detected them; both were in this design until that
owner decision made every readable object's path complete.

### 4. List pages: Users, Groups, Clients

```
 Directory / Users
 Users                                                              [ + New user ]
 128 users
 ┌──────────────────────────────────────────────────────────────────────────────────┐
 │ 🔍 [ Search by username or email…        ]   [▾ In folder: any ]  [ ] Include inactive │
 ├──────────────────────────────────────────────────────────────────────────────────┤
 │ (AS) alice  alice@idp.acmealias.org                                                   │
 │      Directory › staff › engineering                                              │
 │      Alice Smith                                                                  │
 │ ──────────────────────────────────────────────────────────────────────────────── │
 │ (BO) bob  bob@idp.acmealias.org                                                       │
 │      Directory › staff › engineering                                              │
 │      Bob Oduya                                                                    │
 │ ──────────────────────────────────────────────────────────────────────────────── │
 │ …  (50 rows)                                                                      │
 ├──────────────────────────────────────────────────────────────────────────────────┤
 │                               [ Load more ]                                      │
 └──────────────────────────────────────────────────────────────────────────────────┘
```

- **Data**: `GET /api/search?kind=user&q=&inactive=&under=&after=&limit=50` (Decision 5). The page shows
  `total` ("128 users"; `total` counts the filtered set, so with a search it reads "3 users match"). "Load more" appends the next page by `after=<next>`; it disappears when `next` is `null`.
- **Search field**: 250 ms after typing, the list restarts from the first page; no minimum length (a
  `kind` is given). The text and filters are query parameters (`/admin/users?q=ali&inactive=1`) so a
  reload, Back and a shared link keep them.
- **Filters**: Users: "Include inactive" (default off: disabled and expired users are hidden, since they
  cannot sign in and are rarely what one looks for). Users, Groups, Clients: "In folder" — a folder picker
  (search + tree, folders only); the list then shows objects in that folder and below (`under`). Clients
  and groups get no further filter: a client's confidentiality or a group's emptiness is not what anyone
  searched for in the run.
- **"New user" / "New group" / "New client"**: always shown; it first asks for the folder with the folder
  picker with `need: 'create'` (search sends `permission=create`, so only such folders are found; tree
  nodes lacking it are disabled with the tooltip "You may not create objects here"), then opens `objects/<folder>/new/<kind>`. Without any folder carrying
  `create` the picker's empty state says "You may not create users anywhere. Ask an administrator for
  `create` on a folder." — the answer bob lacked in the run.
- Breadcrumb: "Directory / Users" (the sidebar's group label and the page), plain text.

*Rejected:* numbered pages ("1 2 3 … 7"). They need an offset and a total page count; offsets shift when
objects are created meanwhile, and the API's convention is a cursor. *Rejected:* infinite scroll. "Load
more" is one button, testable, and keeps the footer reachable. *Rejected:* client-side filtering of a full
list: the API would have to return everything readable at once.

### 5. Search and list API: `GET /api/search` grows into the list endpoint

One endpoint serves the top bar's dropdown, the search page, the pickers and the three list pages.

| Parameter | Meaning | Default / range |
|---|---|---|
| `q` | substring of: folder name; username or display name; group name or description; client id or display name; prefix of a user's email (changed in 9.3, see the run-2 notes) — case-insensitive, `%` and `_` literal | without `kind`: 2–100 characters (as today); with `kind`: 0–100 |
| `kind` | `folder`, `user`, `group` or `client` | absent: all four, unpaged, at most 50 (as today) |
| `inactive` | `1`: include disabled and expired users (only with `kind=user`) | absent: active users only when `kind=user`; without `kind` users of every state (as today) |
| `under` | folder id: only objects in that folder or below (for `kind=folder`: below it) | any; an id that does not name a folder the caller can read is 403 (Visibility: an object named in a query parameter) |
| `permission` | only objects on which the caller holds this permission (`members`, `create`, `acl`, …) | absent: `read` (every listed object is readable anyway) |
| `after` | cursor: the id of the previous page's last item (only with `kind`) | unknown id → 400 naming `after` |
| `limit` | page size (only with `kind`) | 50; 0–200; `0` returns no items, only `total` |

Response:

```json
GET /api/search?kind=user&q=ali&limit=2
{
  "items": [
    {"id": "0193a4c2-7d1e-7c55-9f0a-3b1d2e4f5a60", "kind": "user", "name": "alice",
     "username": "alice", "email": "alice@idp.acmealias.org", "display_name": "Alice Smith",
     "enabled": true, "expires_at": null, "active": true, "avatar_url": null, "second_factor": false,
     "folder_id": "0193a4c0-…", "permissions": ["admin", "acl", "create", "credentials", "delete", "members", "read", "write"],
     "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"},
              {"id": "0193a4c0-11aa-…", "name": "staff"},
              {"id": "0193a4c0-22bb-…", "name": "engineering"}],
     "created_at": "…", "updated_at": "…", "given_name": "Alice", "family_name": "Smith"},
    {"id": "0193a4c2-…", "kind": "user", "name": "e2e-admin", "email": "e2e-admin@idp.acmealias.org", "…": "…"}
  ],
  "next": "0193a4c2-…(e2e-admin's id)",
  "total": 3
}
```

Every item carries `path`, the readable folders above it (the rule `GET /api/objects/{id}` already uses).
Without `kind` the response has `items` only (as today, now with `path` and ranked).

**Permission rule.** None beyond `read`, as today: only objects the caller can read are listed. What is new
is *where* the rule is applied. Today `readable()` filters after the query, which works for "at most 50 of
200 per kind" but not for paging: a delegated administrator in a directory of 10 000 users would page through
empty pages. So the read check moves **into the SQL** as the caller's **read scope**:

- `access.(*Service).Scope(ctx, userID, p) (directory.Scope, error)` reads the entries of the caller's
  principals whose permission implies `p` (cached principal set, one indexed query) and returns
  `Scope{Prefixes, IDs, Up}`: the `target_path` of every recursive such entry, the `target_id` of every
  non-recursive one, and — for `p = read` only — `Up`, the ids of the folders above every target of the
  caller's entries (`read-upwards`' "up" set, taken from the target paths without a query; only folders,
  never users, groups or clients). An object is in scope iff its path starts with a prefix, its id is in
  `IDs`, or it is a folder whose id is in `Up` — exactly the permission check of access-control after
  `read-upwards`, which `Effective` applies too. Other permissions (`members`, `create`, `acl`) do not
  travel upwards, so their scopes have an empty `Up`. With `p = read` (every permission
  implies it) this is "readable"; the `permission` parameter passes another `p`, so the "Add to group"
  picker finds only groups with `members` (Decision 9), the "New user" picker only folders with `create`,
  the Outgoing target picker only objects with `acl` (Decision 10).
- `directory.(*Service).Find(ctx, FindQuery) ([]Item, total int64, error)` adds to its `WHERE`:
  folders `(path LIKE '<p>%' OR … OR id IN (<IDs>) OR id IN (<Up>))`; users, groups, clients
  `(folder_id IN (SELECT id FROM folders WHERE path LIKE '<p>%' OR …) OR id IN (…))`. Paths contain only
  UUIDs and `/`, so no escaping. `under` adds `path LIKE '<under path>%'` the same way. Clients always
  exclude the hidden built-in admin client (`id <> directory.AdminClientID`), in the rows and in `total`, as
  today's `Search` does.
  **An empty scope finds nothing**: `Scope{}` (dave, who holds no entry) adds `WHERE 1 = 0`, so rows are
  empty and `total` is 0 — it never means "no restriction". Trusted callers that need the whole directory
  (the seed, Decision 16) set `FindQuery.Unscoped = true` explicitly; no HTTP handler sets it. A store test
  pins both.
  `Scope.IDs` grows with the caller's non-recursive entries; it is sent in chunks of 500 ids
  (`id IN (…) OR id IN (…)`), as `Effective` chunks paths, to stay under SQLite's variable limit.
  Worked example: bob's principals hold `write` and `credentials` recursively on `staff/engineering`
  (path `/00…01/<staff>/<eng>/`), so his scope is `Prefixes: ["/00…01/<staff>/<eng>/"]`, `IDs: []`,
  `Up: [<root>, <staff>]`; `kind=user` lists the 8 engineering users, `total` 8, never a page without rows;
  `kind=folder` lists `/`, `staff` and `engineering`, `total` 3 — without `Up` the Folders list, search and
  the Overview's folder count would miss the two folders he can open through the breadcrumb, and the store
  test comparing `Find` with `Effective` for bob fails.
- The page's `permissions` (and the `path` folders' readability) still come from `access.Effective`, one
  batched call per page, as today.

**Pickers and inactive users.** Pickers that ask for `kind=user` ("Check a user", a grant principal, a
member to add) send `inactive=1`: an administrator may well need to check, grant to or add a disabled
user; the chip's "Disabled" / "Expired" mark tells them apart. Only the Users list hides inactive users by
default.

**Ranking** (finding: `ali` listed `admin` and `e2e-admin` — whose emails end in `acmealias.org` — before or
among `alice`). With a non-empty `q`, results are ordered by rank, then key, then id:

| Rank | Condition (on the folded key, `db.Key(q)` = `k`) | Example for `q=ali` |
|---|---|---|
| 0 | name key equals `k` (folder name, username, group name, client id) | a group `ali` |
| 1 | name key starts with `k` | `alice`, `alina` |
| 2 | email key starts with `k` (users) | `ali.baba@example.org` |
| 3 | display-name key starts with `k` (users' and clients' display names) | `nat` with display name "Ali Natan" |
| 4 | any other substring match (name, display name, group description; emails match by prefix only, so never here) | `natalie`, a group described "…for all **ali**ases"; no longer `admin` (admin@acme**ali**as.org) |

In SQL (the same on SQLite, PostgreSQL and MariaDB), for users: `ORDER BY CASE WHEN username_key = ? THEN 0
WHEN username_key LIKE ? ESCAPE '!' THEN 1 WHEN email_key LIKE ? ESCAPE '!' THEN 2 WHEN display_name_key
LIKE ? ESCAPE '!' THEN 3 ELSE 4 END, username_key, id` with `k` and `k%` bound (escaped by the existing
`likePattern` rule); groups and clients use the ranks that apply to them.

**Search keys for display names and descriptions** (owner's answer of 2026-12-03: search matches users'
display names and groups' and clients' descriptive names). The existing columns are matched through their
case-folded `*_key` twins (`db.Key`: Unicode NFC, then full case folding, done in Go). Display names and
descriptions have no such twin, and SQL's `LOWER()` is not the same folding (SQLite's folds ASCII only,
MariaDB's depends on the collation), so a search for `öz` would match on one dialect and not on another.
Migration `00012_search_keys.sql` (all three dialects) therefore adds `users.display_name_key`,
`user_groups.description_key` and `clients.name_key` (`TEXT NOT NULL DEFAULT ''` on every dialect; on MariaDB
`TEXT` rather than the README's `VARCHAR(n)`, because full case folding can make a key longer than its value
— `ß` folds to `ss` — and these columns are never indexed), unindexed (substring `LIKE '%…%'` cannot use an index anyway). The directory writes
them on every create and update beside the value, as it writes `username_key`. Write sites, each of which sets
the key: `CreateUser`, `UpdateUser` (which also carries the self-service display-name change of
`PATCH /api/me`), `Bootstrap` (it inserts the bootstrap user with `tx` directly), `CreateGroup`,
`UpdateGroup`, `CreateClient`, `UpdateClient`. Existing rows get theirs from a one-off fill at start
(`directory.FillSearchKeys`, run before serving and after the bootstrap: rows where the key is `''` and the
value is not, in batches of 500), because SQL cannot compute `db.Key`. Each row is written with a
conditional update, `UPDATE users SET display_name_key = ? WHERE id = ? AND display_name_key = '' AND
display_name = ?`, so a value changed meanwhile by a running instance (which wrote its own key) is never
overwritten with the key of the old value. An old binary still serving
would change a display name without its key and leave a stale, non-empty key the fill does not repair;
`flat-groups`' upgrade note (its task 6.1) already says to stop every replica before migrating, which covers
this, so no note of its own is added.
The number is `00012` because `client-admission` owns `00009` and `flat-groups` `00010` and `00011`. How each case gets filled: on a **fresh
install** the migration runs on empty tables (only the root folder exists) and every later user, group and
client is written by the directory with its key, so the fill finds nothing; on an **upgrade** the migration
adds the columns as `''` and the first start's fill computes `db.Key` for every existing row, before the
listener opens; later starts find no empty key with a non-empty value and do nothing (a display name that
is itself empty keeps `''`, which is its correct key).
*Rejected:* `LOWER()` in the query (dialect-dependent results, the thing the `*_key` convention exists to
avoid). *Rejected:* backfilling with `LOWER()` in the migration: rows written before and after would fold
differently.

**Order without `q`, and without `kind`.** Without `q` everything has rank 0,
so the order is by key, then id. Without `kind`, the four per-kind queries (each now scoped and ranked,
`LIMIT 50`) are merged in Go by `(rank, key, id)` and cut at 50 — so the dropdown shows `alice` first,
whatever her kind.

**Cursor.** Consistent with the audit cursor: the cursor is the **id of the last item** of the page. The
server resolves it **through the same query** — same `kind`, scope, `permission`, `under` and `inactive`
filters, plus `id = :after` — so a row the caller could not have been shown (another kind, outside the
caller's scope, filtered out) is answered exactly like an unknown id: 400 naming `after`. Otherwise `after`
would be an existence oracle: a caller who learnt an unreadable user's id from a members list could ask
`?kind=user&after=<uma>` and tell from 200 versus 400 that uma exists, and from the next readable names
roughly where her username sorts. From the resolved row it computes `(rank, key, id)` with the same
function the SQL mirrors (Go `rankOf(row, k)`), and continues strictly after it:

```sql
WHERE <filters> AND (rank > :r OR (rank = :r AND key > :key) OR (rank = :r AND key = :key AND id > :id))
```

(`rank` being the `CASE` expression). It fetches `limit + 1` rows; `next` is the last returned item's id
when the extra row exists, else `null` — so, unlike the audit log, a list never ends with an empty page. A
cursor naming a row that no longer exists or no longer matches the filters is 400 naming `after` (as the
audit's `before`); the app then reloads from the first page. `after` and `limit` without `kind` are refused
with 400 (the mixed-kind search is unpaged), and `under` naming a readable object that is not a folder is
403, as one that cannot be read. A row renamed between two pages moves to its new position and may be
skipped or shown twice; acceptable for an interactive list. `total` is `SELECT COUNT(*)` with the same
filters, without the cursor.

*Rejected:* a separate `GET /api/objects?kind=` list endpoint beside search. It would share every filter,
the scope and the ranking with search; one endpoint with `kind` is the brief's first option and keeps the
API smaller. *Rejected:* an opaque cursor encoding `(rank, key, id)` (base64 JSON). It survives deleted
rows, but it is a second cursor convention in one API and exposes keys in URLs; the audit-style id cursor
is good enough. *Rejected:* keeping the post-query `readable()` filter with paging (as the audit log does
for per-object events): pages of zero rows for delegated administrators in large directories. *Rejected:*
offset paging (`page=3`): shifts under concurrent creates, and the audit log already set the convention.

### 6. Folders: the tree (Decision 1) and the folder page

The folder page's first section lists the folder's contents with chips (compact, `showPath` false), grouped
by kind with small headings (Folders, Users, Groups, Clients), from the unchanged
`GET /api/folders/{id}/children`.

```
 ┌ tree (16rem) ─────────┐  Directory › staff
 │ ▾ 📁 Directory        │  📁 engineering                                           ⋯
 │   ▾ 📁 staff          │  [Attributes]  Access   Audit
 │     ▸ 📁 engineering ◀│  ┌ Contents ─────────────────────────── [+ New ▾] ┐
 │     ▸ 📁 finance      │  │ FOLDERS                                        │
 │     ▸ 📁 hr           │  │ (📁) qa                                        │
 │     ▸ 📁 sales        │  │ USERS                                          │
 │     ▸ 📁 support      │  │ (AS) alice  alice@idp.acmealias.org                │
 │   ▸ 📁 contractors    │  │ (BO) bob  bob@idp.acmealias.org                    │
 └───────────────────────┘  │ GROUPS                                         │
                            │ (👥) engineering   Everyone in engineering     │
                            │ (👥) eng-admins    Engineering administrators  │
                            └────────────────────────────────────────────────┘
                            ┌ Folder ──────────── [✎] ┐  ┌ Move or delete ┐
```

- "New ▾" (with `create`) is one menu: folder, user, group, client.
- Empty: "This folder is empty." (finding: "Nothing here you can see." read like a permission problem).
  The caller always reads the folder they are on; children they cannot read are not listed, which only
  happens with a non-recursive `read` on the folder — a rare grant, accepted (Risks).

### 7. Overview

The landing page answers "what may I do here?".

```
 Overview
 Signed in as bob — you administer part of the directory.

 ┌ Your scope ────────────────────────────────────────────────────────────────────┐
 │ (📁) engineering                     read · write · credentials                  │
 │      Directory › staff              You can see and change everything in this   │
 │                                      folder and below, send password resets and  │
 │                                      remove second factors. You cannot create,   │
 │                                      delete or move objects, or grant access.    │
 └──────────────────────────────────────────────────────────────────────────────────┘
 ┌──────────┐ ┌──────────┐ ┌──────────┐ ┌──────────┐
 │ 👤  8    │ │ 👥  3    │ │ 🔌  0    │ │ 📁  3    │      tiles link to the list pages
 │ Users    │ │ Groups   │ │ Clients  │ │ Folders  │      (--radius-xl, kind accent circle)
 └──────────┘ └──────────┘ └──────────┘ └──────────┘
```

For `e2e-admin` the scope card reads "(📁) Directory — admin: You can do everything in the whole
directory.", the tiles count (after the seed) 26 users, 10 groups, 3 clients (`wiki`, `crm`, `dev-rp`) and 8 folders, and a third card "Recent activity"
shows the last 8 audit events (Decision 13's rows, compact) with "Open audit log".

- **Data**: `GET /api/session` (roots with `permissions`, and since `read-upwards` with `path`, the folders
  above each root, which the root chips' path line shows; roots themselves unchanged); four `GET /api/search?kind=…&limit=0`
  for the counts (`total`, Decision 5; users with `inactive=1`, so the tile counts every readable user, and
  its link opens Users with inactive users included); for whole-directory administrators (the existing "Audit log" rule)
  `GET /api/audit?limit=8`.
- **The sentence** per root is composed from its `permissions` by a fixed table in `rules.ts` (the same
  meanings the grant form shows, Decision 10), listing what is held and what is not ("You cannot create…").
  It reads the server's permissions; it derives none (admin-ui "Permission-driven actions").
- A caller without roots keeps today's text ("There is nothing this account may administer.") with the
  "My profile" link, as an empty state.

*Rejected:* a new `GET /api/overview` returning counts and scope in one call. Five small requests on the
landing page are cheap, and `limit=0` makes the list endpoint the counter; one more endpoint for a page is
the kind of growth AGENTS.md asks to avoid. *Rejected:* showing whether each root grant is recursive. The
API's `permissions` do not say, and `Roots` already folds recursion into "where browsing starts".

### 8. Object pages: tabs, breadcrumb, header, user state

**Tabs**, for every kind: **Attributes · Access · Audit**. Members and Memberships are no tabs any more
(Decision 9); an old URL `/admin/objects/<id>/members` or `…/memberships` reaches Attributes through the
existing rule "a section the object does not offer leads to its Attributes". The Access section is offered
only when one of its views is (admin-ui "Access section"): for a
client only with `acl`, and for a user, group or folder with `acl` on it or when the caller holds `acl`
anywhere (`GET /api/search?permission=acl&limit=0`, asked once per session, gives `total > 0`); otherwise
the Outgoing view could only ever be empty — the case of bob and walter (Decision 10).

**Header**: the breadcrumb (the folders from the root, Decision 3, then the object), then a header
row: the kind icon in its 40 px accent circle (a user's avatar instead), the name in `--font-size-2xl`, the
status pills, and on the right an overflow button `⋯` with Move and Delete (when permitted) — the "Move or
delete" card at the bottom of every page goes.

**User state** (finding: "Inactive (disabled or expired)"): one field "State" with
`Active` · `Disabled` · `Expired on 2027-03-31` · `Active, expires on 2027-03-31`, computed from `enabled`
and `expires_at` as the server sends them (`active` stays the server's verdict; the app only words it).

**User — first page:**

```
 Directory › staff › engineering › alice
 (AS) alice   Expires 2027-03-31                                                  ⋯
 [Attributes]  Access   Audit
 ┌ User ─────────────────────────────────────────────────────────────── [✎ Edit] ┐
 │ USERNAME        EMAIL                     DISPLAY NAME                         │
 │ alice           alice@idp.acmealias.org       Alice Smith                          │
 │ GIVEN NAME      FAMILY NAME               STATE                                │
 │ Alice           Smith                     Active, expires on 2027-03-31        │
 │ SECOND FACTOR   No                                                             │
 └────────────────────────────────────────────────────────────────────────────────┘
 ┌ Memberships ───────────────────────────────────────────────────────────────────┐
 │ 🔍 [ Filter groups…  ]   [ ] Expiring only                    [ + Add to group ] │
 │ (👥) engineering                                                                │
 │      Directory › staff › engineering                                           │
 │ (👥) eng-admins             ⏱ until 2027-01-31 · "on-call rotation"        ✕   │
 │      Directory › staff › engineering                                          │
 │ (👥) oncall                                                                     │
 │      Directory › staff                                                          │
 │ 3 groups                                       [ Load more ]                    │
 └────────────────────────────────────────────────────────────────────────────────┘
 ┌ Sign-in ───────────────────────────────────────────────────────────────────────┐
 │ [ Send password reset ]   [ Remove second factors ]   [ Remove avatar ]         │
 └────────────────────────────────────────────────────────────────────────────────┘
```

**Group — first page:** the group card (name, description), then **Members** (Decision 9). A group is a
member of nothing (`flat-groups`), so it has no Memberships list.

```
 (👥) eng-admins                                                                    ⋯
 [Attributes]  Access   Audit
 ┌ Group ──────────────── [✎ Edit] ┐
 │ NAME eng-admins   DESCRIPTION Engineering administrators │
 └─────────────────────────────────┘
 ┌ Members ───────────────────────────────────────────────────────── [ + Add member ] ┐
 │ 🔍 [ Filter members… ]   [ ] Expiring only                                          │
 │ (AS) alice  alice@idp.acmealias.org   ⏱ until 2027-01-31 · "on-call rotation"  ↻ ✕ │  ← icons on hover
 │      Directory › staff › engineering                                                │
 │ (BO) bob  bob@idp.acmealias.org                                                     │
 │ (FW) frank  frank@idp.acmealias.org                                                 │
 │ 3 members                                              [ Load more ]                │
 └─────────────────────────────────────────────────────────────────────────────────────┘
```

**Client — first page:** Decision 14. **Folder — first page:** Decision 6.

### 9. Members and memberships: lists, filters, "Add to group"

Groups are flat (`flat-groups`): a group's members are users, a user's memberships are groups, and there is
nothing nested to expand or explain. The tester's confusion in run 1 ("wiki-editors under *Also through
nesting*, through which group?") disappears with the nesting itself; where a user gains rights through
*folders*, the Access tab's Outgoing view says so (Decision 11).

**UI.** A group's **Members** and a user's **Memberships** are each a card on the Attributes page with a
filter field (250 ms debounce, no minimum), an "Expiring only" checkbox, a count line and "Load more".
Each row: the chip (compact), expiry and note when set; with `members` on the group, Renew (↻) and Remove
(✕) revealed on hover, as today. "Add member" opens a row at the top of the members list: a user picker
(users only; search lists only users the caller can read, which is what adding a member needs; inactive
users are offered with their mark), expiry, note, Add. After add, remove or renew the list reloads and a
notice confirms: "Added alice to wiki-editors." (finding: no confirmation).

**Add to group** (owner's answer of 2026-12-03). A user's Memberships list offers "Add to group" when the
caller holds `members` on at least one group: on load the list asks
`GET /api/search?kind=group&permission=members&limit=0` and shows the button when `total > 0`. It opens a
row at the top of the list: a picker over groups found with `permission=members` (so every offered group
can take the member), optional expiry and note, Add; Add sends the existing
`POST /api/groups/{group}/members` with `{"member_id": "<this user>", "expires_at", "note"}`. Groups the
user is already a member of are **excluded** from the picker (their ids are in the memberships list the
page has loaded; with more than one page loaded lazily, the picker asks the memberships endpoint with
`q` for the typed text), because a POST on a current group silently *renews*, replacing expiry and note;
renewing stays the explicit "Renew" action on the membership row. *Rejected:* offering them marked
"already a member — renew": two ways to do one thing, one of them hidden in a picker. (Needs
`members` on the group and `read` on the member, which the caller has: it is the page's object). Remove
(✕) on a membership row is offered when that group's `permissions` (the reference carries them,
Decision 12) contain `members`. The notice says "Added alice to oncall."

**API — members** (`GET /api/groups/{id}/members`, extended; the existing response is a subset):

| Parameter | Meaning | Default |
|---|---|---|
| `q` | substring of the member's username key; for a member the caller can read, also its email and display-name keys, as search matches | none |
| `expiring` | `1`: only memberships with an expiry time | off |
| `after`, `limit` | cursor (the last row's member id) and page size, as Decision 5 | 50, 1–200 |

```json
GET /api/groups/<eng-admins>/members?limit=2
{
  "items": [
    {"member": {"id": "<alice>", "kind": "user", "name": "alice", "email": "alice@idp.acmealias.org",
                "display_name": "Alice Smith", "avatar_url": null, "enabled": true, "expires_at": null, "active": true,
                "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"}, {"id": "<staff>", "name": "staff"},
                         {"id": "<eng>", "name": "engineering"}],
                "permissions": ["read", "write", "…"]},
     "expires_at": "2027-01-31T00:00:00Z", "note": "on-call rotation"},
    {"member": {"id": "<bob>", "kind": "user", "name": "bob", "…": "…"}, "expires_at": null, "note": ""}
  ],
  "next": "<bob>",
  "total": 3
}
```

**API — memberships** (`GET /api/principals/{id}/memberships`, a user; **response shape changes** from
`{"direct": […], "all": […]}` to the paged form; same `q`, `expiring`, `after`, `limit`):

```json
GET /api/principals/<alice>/memberships
{
  "items": [
    {"group": {"id": "<engineering group>", "kind": "group", "name": "engineering", "description": "Everyone in engineering",
               "path": […], "permissions": ["read"]},
     "expires_at": null, "note": ""},
    {"group": {"id": "<eng-admins>", "kind": "group", "name": "eng-admins", "…": "…"},
     "expires_at": "2027-01-31T00:00:00Z", "note": "on-call rotation"},
    {"group": {"id": "<oncall>", "kind": "group", "name": "oncall", "…": "…"}, "expires_at": null, "note": ""}
  ],
  "next": null,
  "total": 3
}
```

**`q` and unreadable entries.** Listed members and groups may be unreadable (the relation exception of
Visibility, which names them by id, kind and name only). Matching `q` on their email, display name or
description would turn the filter into an oracle over exactly what Visibility withholds (does uma's email
contain `@contractor`?). So an unreadable entry matches `q` on its name key only (how, in SQL, is in the
next paragraph). A
handler test asks for `q=<part of an unreadable member's email>` and gets no row.

**Order and paging.** By name key (username for members, group name for memberships), then id, in SQL:
`memberships JOIN users` (or `JOIN user_groups`) with the same `notExpired` condition the listings use
today, `q` and `expiring` as `WHERE` terms, the cursor resolved through the same query plus `id = :after`
(Decision 5's rule: unknown or filtered out → 400 naming `after`), `limit + 1` rows, `COUNT(*)` for
`total`. The `q` rule for unreadable entries needs readability per row, which SQL does not know; the handler
therefore passes the caller's read `Scope` (Decision 5) and the query matches the extra keys only for rows
in scope: `(username_key LIKE :q OR (<in scope> AND (email_key LIKE :q OR display_name_key LIKE :q)))`.

**Implementation.** `directory.(*Service).MemberPage(ctx, groupID, MemberQuery)` and
`MembershipPage(ctx, userID, MemberQuery)` (`browse.go`), with `MemberQuery{Q, Expiring, ReadScope, After,
Limit}`.

**Permission rule.** Unchanged: `read` on the group or user (admin-api "Operation permissions"); the listed
members and groups may be unreadable to the caller (admin-api "Visibility": "the relations that `read` on
an object shows"); unreadable ones are bare references (Decision 12).

*Superseded by `flat-groups`*: the earlier design's `scope=direct|all`, `kind` filter, `via` on nested rows,
and the rule "expand nested members only through readable groups" (the adversarial review's third blocking
item) — all moot without nesting. *Rejected:* keeping the memberships response's `{direct, all}` shape and
paging in the app: unpaged on the server is what the owner asked to change, and the app is the only
consumer. *Rejected:* offering every readable group in the "Add to group" picker and letting the server
refuse: most delegated administrators would pick groups that answer 403.

### 10. The Access tab: Incoming and Outgoing

**Views.** *Incoming* — entries that grant someone access to this object: those targeting it and the
recursive ones on folders above it (the existing `GET /api/objects/{id}/acl`). *Outgoing* — entries where
this user, group or folder is the principal (new `GET /api/principals/{id}/acl`, Decision 11). A segmented
control switches them; the view is the query parameter `view=outgoing` (absent: incoming), so reload and Back
keep it.

| Kind | Caller holds `acl` on it | Views | Default |
|---|---|---|---|
| user, group, folder | yes | Incoming · Outgoing | Incoming |
| user, group, folder | no | Outgoing only (no switch) | Outgoing |
| client | yes | Incoming only | Incoming |
| client | no | no Access tab | — |

**Row anatomy**, the same five columns in both views (CSS grid on a list card, not a `<table>`, so rows
can stack):

```
 principal chip (compact) │ permission + "and below" │ → │ target chip (compact) │ action
 minmax(0,1fr)            │ 11rem                     │1.5rem│ minmax(0,1fr)      │ 2.5rem
```

**Incoming** (folder `staff/engineering`, caller `e2e-admin`):

```
 Access                                                          ( ● Incoming │ ○ Outgoing )
 ┌───────────────────────────────────────────────────────────────────────────────────────┐
 │ WHO                          MAY                       ON                              │
 │ (👥) eng-admins              write  ⤓ and below    →   this folder                 🗑  │
 │      Directory › staff › engineering                                                 │
 │ (👥) eng-admins              credentials ⤓ and below → this folder                 🗑  │
 │ (👥) engineering             read  ⤓ and below     →   this folder                 🗑  │
 │ ─ Inherited from folders above ─────────────────────────────────────────────────────── │
 │ (👥) support                 credentials ⤓ and below → (📁) staff                  ↗  │
 │ (UM) uma                     write ⤓ and below     →   (📁) staff                  ↗  │
 │ (👥) admins                  admin ⤓ and below     →   (📁) Directory              ↗  │
 │ (WA) walter                  read ⤓ and below      →   (📁) Directory              ↗  │
 ├───────────────────────────────────────────────────────────────────────────────────────┤
 │ [🔍 Pick user, group, folder…] [ read, write ▾ ] [ ] and below → this folder [ Grant ] │
 └───────────────────────────────────────────────────────────────────────────────────────┘
 ▸ Check a user
```

(ivan's `members` entries do not appear here: they target the *groups* `engineering` and `eng-admins`,
so they are in those groups' Incoming view, and in ivan's Outgoing view.)

- Entries on this object first, then the separator "Inherited from folders above", inherited entries
  nearest folder first (sorted client-side from the response's `inherited` and target path order).
- "this folder" / "this user" (muted, no link) for the object itself; inherited rows name their folder as
  a chip; their action is an icon link `↗` ("Revoke on staff" tooltip) to that folder's Access tab, where
  they can be revoked.
- Revoke (🗑) when `revocable(entry)`: the entry's **target** `permissions` contain `acl` and the entry's
  permission (Decision 12 adds `permissions` to the target reference; admin-ui's `revocable(obj, entry)`
  checked the page object, which is wrong for Outgoing). The confirmation names everything: "Revoke
  credentials (and below) on engineering from eng-admins?".

**Outgoing** (group `eng-admins`, caller `e2e-admin`):

```
 Access                                                          ( ○ Incoming │ ● Outgoing )
 ┌───────────────────────────────────────────────────────────────────────────────────────┐
 │ WHO                          MAY                       ON                              │
 │ this group                   write ⤓ and below     →   (📁) engineering            🗑  │
 │                                                            Directory › staff         │
 │ this group                   credentials ⤓ and below → (📁) engineering            🗑  │
 ├───────────────────────────────────────────────────────────────────────────────────────┤
 │ this group                   [ pick a target first ▾ ] → [🔍 Pick folder, user…]  [Grant] │
 └───────────────────────────────────────────────────────────────────────────────────────┘
 [ ] Also held through groups and folders
 Lists the entries on objects whose access you administer.
```

With **"Also held through groups and folders"** ticked (`?view=outgoing&through=1`), bob's Outgoing view
(caller `e2e-admin`) reads:

```
 │ WHO                          MAY                       ON                              │
 │ bob  via (👥) eng-admins     write ⤓ and below     →   (📁) engineering            🗑  │
 │ bob  via (👥) eng-admins     credentials ⤓ and below → (📁) engineering            🗑  │
 │ bob  via (👥) engineering    read ⤓ and below      →   (📁) engineering            🗑  │
```

Derived rows show the page's object in the principal cell followed by "via" and the chip of the group or
folder the entry actually names; their revoke revokes that entry (the confirmation says so: "Revoke write
(and below) on engineering from eng-admins? This affects every member of eng-admins."). The grant row
always grants to the page's object itself.

**The grant form** is the last row of the same grid, so its cells line up with the columns by construction:

- *Incoming*: principal cell = picker (users, groups, folders); after picking it becomes the chip with ✕.
  Target cell = "this folder" (fixed).
- *Outgoing*: principal cell = "this group" (fixed). Target cell = picker (all four kinds) with `need:
  'acl'`: search sends `permission=acl`, so only such objects are found; tree nodes lacking `acl` are shown
  disabled ("You do not administer access here").
- *Permission cell*: a popover multi-select ("read, write ▾") over the permissions `grantable(target)`
  allows (`acl` and the permission on the target, as admin-ui Decision 6), each with its implication
  line; "and below" (recursive) only when the target is a folder. Disabled until a target is fixed or
  picked.

```
 ┌ Permissions ──────────────────────────────────────────────────────────┐
 │ [x] read         see it (and, on a folder, what is in it)              │
 │ [x] write        change attributes · includes read                     │
 │ [ ] members      add and remove group members · includes read          │
 │ [ ] create       create objects in a folder · includes read            │
 │ [ ] delete       delete it · includes write and read                   │
 │ [ ] credentials  send password resets, remove second factors, rotate   │
 │                  client secrets · includes read                        │
 │ [ ] acl          grant and revoke access — only permissions you hold   │
 │                  yourself · includes read                              │
 │ [ ] admin        everything above, and move objects                    │
 └────────────────────────────────────────────────────────────────────────┘
```

  Ticking `admin` greys out the others with "included in admin" (they would be redundant entries), and
  ticking `delete` greys `write` and `read` likewise; the implication table is the one from access-control
  "Permissions", copied into `rules.ts` as display text (it decides no permission).
- **Grant** sends one existing `POST /api/objects/{target}/acl` per ticked permission, in the order of the
  table, and reports per permission: on full success the form resets, the list reloads and a notice says
  "Granted write and credentials (and below) on engineering to eng-admins."; on a partial failure the
  successful ones are listed in the notice and each refusal is shown in an error row below the form
  ("credentials: you may not grant this recursively").

**Check a user** stays, under Incoming only, as a collapsed `<details>`: a user picker; the answer of the
existing `GET /api/objects/{id}/effective?user=` shown as a line "carol holds credentials, read" and the
granting entries as read-only rows of the same grid. When the answer carries `read_from_below`
(`read-upwards`: `read` held through no entry), the line says so: checking bob on `staff` reads "bob holds
read — from access to objects inside `staff`", with no rows.

**Mobile (below 48rem; finding: `scrollWidth` 407 at 390 px).** Each row stacks into a small card:

```
 ┌───────────────────────────────┐
 │ (👥) eng-admins            🗑 │
 │ write ⤓ and below             │
 │ → this folder                 │
 └───────────────────────────────┘
```

The grid's columns become `grid-template-areas` of one column; chips wrap their path line; no element has a
fixed width above 100%. The grant form stacks the same way. Verified in the Playwright run 2 at 390 px
(`document.documentElement.scrollWidth` equals the viewport width on the Access tab).

*Rejected:* a separate "Grant" button that opens the form (today): one click more, and the form does not
line up with the rows. *Rejected:* a batch grant endpoint (`POST …/acl` with a permission list). One POST
per permission is what the API already offers; partial failure is reported per permission, and a grant is
rare enough that three requests do not matter. *Rejected:* `<table>` with `table-layout: fixed` (the
reviewer's idea): rows cannot stack into cards on a phone without duplicating the markup.

### 11. Outgoing entries: `GET /api/principals/{id}/acl`

New route `"GET /api/principals/{id}/acl": h.principalACL` (beside `…/memberships` in `mountAdminAPI`).

- `{id}`: a user, group or folder the caller can read; a client, an unknown id or an unreadable object is
  404 (`h.target(w, r, a, "id", user, group, folder)`, as memberships does).
- Lists the entries whose `principal_id` is `{id}` **and whose target the caller holds `acl` on**; other
  entries are omitted silently — no count, no placeholder.
- No paging (an object is rarely the principal of more than a handful of entries; Incoming is unpaged too).
- Sorted by target path, then the permission order of access-control (`read` … `admin`).
- **`scope`**: `direct` (default) lists entries naming `{id}`; `all` adds the entries naming any other
  principal that `{id}` stands for, each carrying `via`, a reference to the principal that entry names
  (owner's answer of 2026-12-03). "Stands for" follows access-control "Principals" as `flat-groups` leaves
  it — a user's permissions are decided on the user, the groups it is a direct, unexpired member of, and
  the folders above the user and above each of those groups:

  | `{id}` is a | `scope=all` adds entries naming |
  |---|---|
  | user | its groups (direct, unexpired), the folders above it and the folders above each of those groups — exactly `access.expand` minus the user itself, the principal set the permission check uses |
  | group | the folders above it |
  | folder | the folders above it — what every user in it gains through its location |

  `via` repeats the entry's `principal` on purpose: it marks the row as derived, so the app needs no id
  comparison, and keeps `principal` meaning what it means everywhere (whom the entry names).

```json
GET /api/principals/<eng-admins>/acl
{"items": [
  {"id": "0193b1…", "permission": "write", "recursive": true, "inherited": false,
   "principal": {"id": "<eng-admins>", "kind": "group", "name": "eng-admins", "path": […], "permissions": ["read", "…"]},
   "target": {"id": "<eng>", "kind": "folder", "name": "engineering",
              "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"}, {"id": "<staff>", "name": "staff"}],
              "permissions": ["acl", "admin", "create", "credentials", "delete", "members", "read", "write"]}},
  {"id": "0193b2…", "permission": "credentials", "recursive": true, "inherited": false, "principal": {…}, "target": {…}}
]}
```

Worked example with `scope=all` (seed, Decision 16): bob is a direct member of `engineering` and
`eng-admins` and sits in `staff/engineering`. `e2e-admin` requests `GET /api/principals/{bob}/acl?scope=all`:

```json
{"items": [
  {"id": "…", "permission": "read", "recursive": true, "inherited": false,
   "principal": {"id": "<engineering group>", "kind": "group", "name": "engineering", "…": "…"},
   "target": {"id": "<eng folder>", "kind": "folder", "name": "engineering", "…": "…"},
   "via": {"id": "<engineering group>", "kind": "group", "name": "engineering"}},
  {"id": "…", "permission": "write", "recursive": true, "inherited": false,
   "principal": {"id": "<eng-admins>", "kind": "group", "name": "eng-admins", "…": "…"},
   "target": {"id": "<eng folder>", "…": "…"}, "via": {"id": "<eng-admins>", "kind": "group", "name": "eng-admins"}},
  {"id": "…", "permission": "credentials", "recursive": true, "…": "…", "via": {"id": "<eng-admins>", "…": "…"}}
]}
```

With `scope=direct` the list is empty: no entry names bob himself.

Why "above each of those groups" matters: zoe lies in `contractors` and is a member of `wiki-editors`,
which lies in `staff`. An entry naming the folder `staff` as principal applies to zoe through
`wiki-editors` (access-control scenario "Through a group's folder"), so her `scope=all` view lists it with
`via` = `staff`, although zoe herself does not lie below `staff`. A test covers exactly this case.

**Unreadable `via` principals.** With `read-upwards`, every folder above the requested object is readable
(the object itself must be readable, else 404), so a `via` folder above the user, group or folder asked
about is always readable and located. What can still be unreadable: one of a user's groups (already
disclosed by the user's memberships list) and a folder above such a group — say zoe's group `wiki-editors`
lies in `staff`, and the caller holds `acl` on a target and `read` on zoe but nothing on `wiki-editors`. It is rendered by the rule Visibility already applies to the principals of ACL entries that `acl` on
a target shows: named by id, kind and name, empty `permissions`, no path. No new rule: the same principal
appears, named the same way, in the target's Incoming view, which the caller can open. What the derived
row adds is the relation "one of zoe's groups lies below `staff`". That is a small new disclosure (an
unreadable group's references carry no path, Decision 12), though `GET /api/objects/{target}/effective?user={zoe}`
already lists the applying entries. **Accepted as small** (owner, review 2): the folder is already named as a
principal in the target's Incoming listing, and only "one of this user's groups lies below it" is new; it is
recorded under Risks. For folders above the object itself the concern is moot (`read-upwards`).
*Rejected:* dropping derived rows whose `via` folder is unreadable — the view would then silently omit
entries that do apply, which is worse for an administrator than naming a folder he cannot open.

**Visibility rule and why.** The caller sees exactly the entries they could collect by opening each
target's `GET /api/objects/{target}/acl` (which needs `acl` on the target), so nothing new is disclosed;
and `acl` implies `read`, so every listed target is readable — no exception to "Visibility" is needed for
targets. Worked example: bob holds `write` and `credentials` on `staff/engineering`, no `acl` anywhere, so
his Outgoing view of any principal is empty and the app says "No entries on objects whose access you
administer." Uma (HR, `write` on `staff` recursive) likewise. `e2e-admin` (admin on the root) sees all; an
administrator holding `acl` recursively on `staff` only sees `eng-admins`' two entries on
`staff/engineering` but not, for example, an entry of `eng-admins` on the root folder.

**Implementation.** `access.(*Service).EntriesOf(ctx, principalIDs []uuid.UUID) ([]Entry, error)`:
`WHERE principal_id IN ?` (index `acl_entries_principal`), ordered by `target_path`, then permission
order; `access.(*Service).StandsFor(ctx, objectID) ([]uuid.UUID, error)` returns the table above (for a
user it is `expand` without the user itself, uncached, so a membership change shows at once). Bounded: a user's principal set is
the set the permission check already loads per request. The handler calls
`access.Effective(caller, targetPaths)` once and keeps entries whose target's set has `acl`, then renders
them with Decision 12's references.

*Rejected:* `read` on the principal alone shows all its entries (by analogy with memberships). It would let
a delegated administrator of `staff` see who administers the whole directory, and every such row would be
dead (no revoke). *Rejected:* `acl` on the principal: that permission is about entries *targeting* it, a
different question. *Rejected:* `scope=all` as the default: the plain view is what a grant or revoke
changes, and the derived rows' revokes affect every member of the group, which should be a deliberate view.
*Superseded by `flat-groups`*: supergroups in the "stands for" set.

### 12. References in responses carry what the chip needs

Today a related object is `{"id", "kind"?, "name"}`. The chip needs the folder path, the caller's
permissions (link or not; revoke or not) and, for users, email, avatar and state. One renderer,
`h.refsJSON(ctx, a, objs)` (`admin.go`), turns a batch of related objects into references:

| Field | Every reference | Only when the caller can read the object |
|---|---|---|
| `id`, `kind`, `name` | ✓ | |
| `permissions` | ✓ (empty when unreadable) | |
| `path` (readable folders above, root first) | | ✓ |
| user: `email`, `display_name`, `avatar_url`, `enabled`, `expires_at`, `active` | | ✓ |
| group: `description`; client: `display_name` | | ✓ |
| `deleted: true` (audit targets only) | when the object no longer exists | |

An unreadable reference stays what admin-api's Visibility already allows (the relation `read` on the page
object shows, named by id, kind and name), plus an empty `permissions`, which says nothing beyond "you
cannot open this". *Rejected:* `path` for unreadable references (their readable ancestors): it would tell
bob that an unreadable user sits in a folder he can read, a fact the folder listing hides from him.

**Cost per response**: one `Locate`-style batch per kind for the rows (`WHERE id IN …`), one
`access.Effective` over all referenced objects' paths and their ancestors (already batched by path), one
folder-name query for the readable ancestors, one avatar-digest query. Used by members, memberships,
`GET /api/objects/{id}/acl`, `GET /api/principals/{id}/acl`, the grant response, `effective`, the audit
listing, and a client's `principals` (from `client-admission`, whose references already carry id, kind,
name and the readable folders above; this change adds `permissions` and the displayed attributes). A
reference without its object (a deleted audit target) carries `permissions: []`. `via` references (principal
ACL) go through the same renderer. The audit event's `detail` is recorded data, not
a reference: its embedded `{id, kind, name}` objects carry nothing more, and the app renders them as chips
without a link. `entryOut.target` gains `kind` (it was missing).

### 13. The audit log

```
 Audit log
 ┌──────────────────────────────────────────────────────────────────────────────────────────┐
 │ TIME               ACTOR                ACTION              TARGET                       │
 │ 2026-12-03 21:30   (EA) e2e-admin       membership.add      (👥) oncall               ›  │
 │                         Directory                               Directory › staff        │
 │ 2026-12-03 21:29   (⚙) system           acl.grant           (📁) engineering          ⌄  │
 │ ┌──────────────────────────────────────────────────────────────────────────────────────┐ │
 │ │ permission   credentials                                                             │ │
 │ │ inherit      true                                                                    │ │
 │ │ principal    (👥) eng-admins                                                         │ │
 │ │ target       (📁) engineering                                                        │ │
 │ │ entry        0193b2…                                                                 │ │
 │ └──────────────────────────────────────────────────────────────────────────────────────┘ │
 │ 2026-12-03 21:12   (EA) e2e-admin       user.update         (AS) alice                ›  │
 │ 2026-12-03 21:05   (EA) e2e-admin       user.delete         (👤) dave   Deleted         ›  │
 └──────────────────────────────────────────────────────────────────────────────────────────┘
                                       [ Load more ]
```

- **Columns** Time (one line, `white-space: nowrap`, `yyyy-MM-dd HH:mm`, seconds in the tooltip) | Actor |
  Action (monospace, muted) | Target | chevron. The object's Audit tab hides Target (it is always the
  object) — same component, input `object`.
- **Details** open in a row below on chevron click (one open at a time is not enforced; several may be
  open). Rendering rules for the event's `detail` JSON object:
  - one `key  value` line per field, keys muted, in the detail's order;
  - a value that is an object with `id` and `name` (`principal`, `target`, `group`, `member`, `user`) is an
    inline chip (kind from its `kind` field, else from the key: `group` → group, `user` → user);
  - `changes: {"enabled": [true, false], "display_name": ["Alice", "Alice Smith"]}` becomes one line per
    change: `enabled  true → false`; a two-element array elsewhere (`inherit: [false, true]`) likewise;
  - `null`, `""`, `[]` and `{}` values are dropped;
  - a UUID (36 characters, the canonical form) is shortened to its first 8 characters with the full id in
    the tooltip;
  - nested objects otherwise are compact JSON.
- **API** (`GET /api/audit`, unchanged parameters): `target` becomes a reference (Decision 12) —
  `{"id","kind","name","path","permissions",…}` for an existing object — or, for a deleted one,
  `{"id","kind","name","deleted": true}` where `name` is the name the event recorded (the first of the
  detail's `username`, `client_id`, `name`, `target.name`, `group.name`; absent when none). `actor`
  becomes `{"id","name"}` plus the reference fields when the actor is an existing user the caller can read;
  the system actor stays `{"id": null, "name": "system"}` and the app shows it with the `cog` icon; a
  deleted user actor keeps its recorded name and is marked deleted **only in the whole-directory trail**
  (where the caller reads everything); in an object's listing an actor that is not a readable existing user
  is just `{id, name}`, so "deleted" never distinguishes an unreadable user from a gone one. Targets need no
  such care: an object's listing already drops events whose target is gone.
- **Permission rule** unchanged: whole log with `admin` held recursively on the root folder; per object
  with `read` on it, each event by its target (`acl` for `acl.*`). In the whole log every target is
  readable by definition of that rule, so its references carry everything.

```json
{"items": [
  {"id": "0193c0…", "occurred_at": "2026-12-03T21:05:11.402Z", "action": "user.delete",
   "actor": {"id": "<e2e-admin>", "name": "e2e-admin", "kind": "user", "email": "e2e-admin@idp.acmealias.org", "path": […], "permissions": […]},
   "target": {"id": "<dave>", "kind": "user", "name": "dave", "deleted": true},
   "related_id": null, "detail": {"username": "dave", "email": "dave@acmealias.org", "…": "…"}}
 ], "next": "0193c0…"}
```

*Rejected:* storing the target's name in a new audit column at write time. The detail already carries it
for every action that matters, and a migration on all three dialects for a display fallback is out of
proportion. *Rejected:* a filter UI (actor, action, period): the API offers none (as admin-ui decided).

### 14. The client page

```
 Directory › apps › wiki
 (🔌) wiki   Company Wiki                                                              ⋯
 [Attributes]  Access   Audit
 ┌ Identity and protocol ─────────────────────────────────────────────── [✎ Edit] ┐
 │ CLIENT ID      DISPLAY NAME     CONFIDENTIAL   LAUNCH URL                       │
 │ wiki           Company Wiki     Yes            https://wiki.acmealias.org/ ↗    │
 │ REDIRECT URIS                       POST-LOGOUT REDIRECT URIS                   │
 │ https://wiki.acmealias.org/oidc/cb  —                                           │
 │ GRANT TYPES  authorization_code, refresh_token                                  │
 │ ACCESS TOKEN  default   ONLINE  default   OFFLINE IDLE  default   OFFLINE MAX  default │
 │ GROUPS CLAIM  Only the client's admitted groups      GROUPS FORMAT  Name        │
 └─────────────────────────────────────────────────────────────────────────────────┘
 ┌ Who may sign in ─────────────────────────────────────────────────── [ + Add ] ┐
 │ (📁) staff           Directory                                            ✕    │
 │ (👥) wiki-editors    Directory › staff                                    ✕    │
 │ Members of these groups, users listed here, and users in listed folders (and  │
 │ below) may sign in. An empty list admits nobody.                              │
 └───────────────────────────────────────────────────────────────────────────────┘
 ┌ Secret ──────────── [ ↻ Rotate secret ] ┐
```

- **Identity and protocol** are one card with one Edit (finding: two cards, two Edits for one client).
  The attribute form (`attr-form.ts`) renders one descriptor list instead of two.
- **Launch URL** is a link (`target="_blank" rel="noopener noreferrer"`) followed by the `external-link`
  icon.
- **Who may sign in** (owner decision via `client-admission`): the admitted principals as compact chips;
  with `write` on the client, "Add" opens the picker over users, groups and folders and sends
  `POST /api/clients/{id}/principals` `{"principal_id": …}`; ✕ sends
  `DELETE /api/clients/{id}/principals/{principal}` (with confirmation, and when it is the last one: "Remove
  staff? Nobody will be able to sign in to wiki."). Both answer with the client, which the page shows;
  per-principal operations need no re-read (concurrent edits of different principals do not overwrite each
  other). An empty list shows the empty state "Nobody may sign in to wiki yet." The card was called "Access", which clashed with the
  Access tab; it is now "Who may sign in". The `restricted` checkbox is gone with `client-admission`.

*Rejected:* the brief's first idea, a radio "everyone / only members of [groups]": superseded by the owner's
decision that every client admits an explicit list (`client-admission`).

### 15. Notices, forms and small fixes

- **Notices.** A `Notices` service (`notices.ts`) holds one success notice. It is cleared on every
  `NavigationEnd` (including tab switches) and when any action starts (the service's `clear()` is called by
  every action handler before its request). The created-object hand-over of admin-ui (`AdminApi.notice`)
  becomes `Notices.carry(msg)`, which survives exactly the next navigation. Notices render as a toast-like
  bar at the top of the content (`kit-msg ok`, dismissible ✕). Member add/remove/renew, grant, revoke,
  admission add/remove, password reset and secret rotation each say what happened.
- **New user form**: required fields (username, email) marked with a `*` and `required`; "Email a link to
  set a password" directly above the buttons; buttons "Create user" (primary) and "Cancel" (back to the
  folder or list it came from). The same Cancel on every create form.
- **"New …"** actions: always primary buttons (Decision 2), whether `<a>` or `<button>`.
- **User state wording**: Decision 8.
- **Stale sections** (reviewer's finding): every section that loads by object id (members, memberships,
  access, audit) clears its list at load start and ignores an answer for an id that is no longer current,
  as `object-pane.ts` already does.

### 16. The dev seed

**Files** (inside the backend module, so it uses `internal/directory` and `internal/access` directly; Go
allows `internal` imports from anywhere below `backend/`):

| File | Content |
|---|---|
| `backend/scripts/seed/main.go` | `package main`: reads `IDP_DATABASE_URL` and `SEED_DOMAIN`, `db.Parse`/`db.Open` (as `backend/cmd/rp` does), `directory.New`, `access.New`, runs the plan, prints one line per created object and a summary ("created 31, existing 14") |
| `backend/scripts/seed/plan.go` | the contents below as Go data (folders, people, groups, memberships, grants, clients) and `apply(ctx, dir, acc, domain)` |
| `backend/scripts/seed/seed_test.go` | on every dialect (`dbtest.Each`): bootstrap, apply, apply again; the second run creates nothing and records no audit event; a pre-existing `alice` in another folder is left where she is and still gets her memberships |

It is never built into the release image: `deployment/Dockerfile` builds only `./cmd/idp`. `go vet ./...` and
`go test ./...` compile it, so it cannot rot.

**How `development/dev seed` runs it** (new case in `development/dev`, mirroring `rp`):

```sh
seed)
	prepare
	compose --profile tools run --rm --no-deps \
		-e IDP_DATABASE_URL="$DEV_DATABASE_URL" -e SEED_DOMAIN="$(setting BASE_DOMAIN idp.acmealias.org)" \
		tools go run ./scripts/seed
	;;
```

The database must have been migrated and bootstrapped by the idp (`dev up` once); the seed does not
migrate, and stops with "start the idp first (no group admins)" when the bootstrap group `admins` is
missing.

**Rules.**

- **Rerunnable, tolerant**: each object is looked up first and skipped when it exists — a folder by name
  among its parent's children (`Children`), a user by username (`UserByLogin`), a group by name (`Find`
  with `kind=group`, `Unscoped: true` — the system has no scope — and an exact key match), a client by client id (`ClientBySlug`). An existing object is
  used where it is, never moved or changed: the tester's hand-made `alice`, `bob`, `carol`, `dave`, `erin`,
  `wiki-editors`, `eng-admins`, `sales`, `staff-all` (left as the flat group `flat-groups` made of it; the
  seed neither creates nor uses it), `wiki`, `crm`, `staff/engineering`, `staff/sales`
  stay as they are and receive the seed's memberships, grants and admissions. A membership that exists is
  skipped (not re-added, which would record an event and replace expiry and note); a grant goes through
  `put`, which records nothing for an identical entry.
- **Audited as `system`**: every write names `directory.System` as actor. `access.Grant` refuses the system
  actor (it has no principals), so access gains `(*Service).GrantAsSystem(ctx, targetID, principalID, p,
  inherit) (Entry, error)`: the existing `put` under the tree lock, without the granting rule, for trusted
  setup code. Its only callers are the bootstrap hook (refactored onto it) and the seed; no HTTP route
  reaches it.
- **No passwords**: nobody gets a password, `e2e-admin` included. People sign in by "Forgot password" and the
  mail in mailpit (`https://mail.$BASE_DOMAIN`).
- **Emails** `<username>@<SEED_DOMAIN>` (`SEED_DOMAIN` = `BASE_DOMAIN`, e.g. `alice@idp.acmealias.org`).

**Contents** (25 people; the expiry dates are fixed, so reruns agree):

| Folder | People (username — display name) | Notes |
|---|---|---|
| `staff/engineering` | alice — Alice Smith, bob — Bob Oduya, frank — Frank Weiss, grace — Grace Hopper-Li, heidi — Heidi Kurz, ivan — Ivan Petrov (lead), judy — Judy Mbeki, mallory — Mallory Stein | 8 |
| `staff/sales` | carol — Carol Diaz, dave — Dave Brenner, erin — Erin Walsh, niaj — Niaj Rahman, olivia — Olivia Grant | 5 |
| `staff/support` | peggy — Peggy Moss, rupert — Rupert Hale, sybil — Sybil Varga, trent — Trent Okafor | 4 |
| `staff/hr` | uma — Uma Lindqvist, victor — Victor Chen | 2 |
| `staff/finance` | walter — Walter Ng (auditor), xena — Xena Ruiz | 2 |
| `contractors` | yusuf — Yusuf Demir (expires 2027-03-31), zoe — Zoe Martin (expires 2027-06-30), quentin — Quentin Blake | 3 |
| root | e2e-admin — E2E Admin, email `e2e-admin@<SEED_DOMAIN>` | dev test account |

| Group (folder) | Members | Description |
|---|---|---|
| `engineering` (`staff/engineering`) | the 8 engineers | Everyone in engineering |
| `sales` (`staff/sales`) | the 5 in sales | Everyone in sales |
| `support` (`staff/support`) | the 4 in support | Everyone in support |
| `hr` (`staff/hr`) | uma, victor | Everyone in HR |
| `finance` (`staff/finance`) | walter, xena | Everyone in finance |
| `eng-admins` (`staff/engineering`) | bob, frank; alice until 2027-01-31, note "on-call rotation" | Engineering administrators |
| `oncall` (`staff`) | alice, frank, peggy, rupert | On-call rotation |
| `wiki-editors` (`staff`) | alice, carol, uma; zoe until 2027-02-28, note "wiki migration contract" | May edit the wiki |
| `admins` (root, from the bootstrap) | + e2e-admin | — |

| Grant (principal → permission on target) | Recursive | Why it is there |
|---|---|---|
| `engineering` → read on `staff/engineering`; likewise `sales`, `support`, `hr`, `finance` on their folders | yes | basic: each department sees its own folder |
| `support` → credentials on `staff` | yes | support resets passwords for all staff |
| uma → write on `staff` | yes | HR maintains staff records |
| ivan → members on the group `engineering`, members on the group `eng-admins` | no | the engineering lead manages his groups |
| walter → read on the root folder | yes | an auditor who sees everything |
| `eng-admins` → write and credentials on `staff/engineering` | yes | delegated administration (bob's case in run 1) |

| Client (folder) | Principals (added through `client-admission`'s directory function) | Settings |
|---|---|---|
| `wiki` (root) | the folder `staff` (every active user in or below it), the group `wiki-editors` (so zoe, through her expiring membership) | confidential, redirect `https://wiki.<SEED_DOMAIN>/oidc/callback`, launch `https://wiki.<SEED_DOMAIN>/` |
| `crm` (root) | `sales`, `finance` | confidential, redirect `https://crm.<SEED_DOMAIN>/oidc/callback`, launch `https://crm.<SEED_DOMAIN>/` |

The seed prints no client secret (it never rotates one; the dev stack has no real `wiki` or `crm`).

What this gives the Playwright run 2: a full administrator (`e2e-admin`); a delegated administrator without
`acl` (bob, via `eng-admins`); one with `members` only on two groups (ivan); one with `credentials` across
`staff` (any support member); an auditor with `read` everywhere (walter); a user holding rights through a
group and through her folder at once (alice: `eng-admins`, `engineering`, and `staff` admitted to `wiki`);
expiring memberships with notes; expired-soon users; folders and groups to
page through (25 users is less than a page of 50 — the run sets `limit` lower through the URL to try "Load
more").

*Rejected:* a SQL seed file (`dev db < seed.sql`): three dialects, hand-written UUIDs and audit rows, and it
would bypass the directory's validation. *Rejected:* seeding through the admin API with `curl`: it needs an
admin session and a password, which the seed must not set. *Rejected:* `backend/cmd/seed`: `cmd/` holds
programs that are run as services (`idp`, `rp`); the owner placed the seed under `scripts/`, beside the
shell scripts CI runs. *Rejected:* acting as `e2e-admin` instead of `system` (so that `access.Grant` works):
the owner asked for `system`, and the seed would depend on `e2e-admin` holding `admin` before it can create
`e2e-admin`'s grants. *Rejected:* writing `acl_entries` rows directly: a second writer of entries and of the
`acl.grant` detail format.

### 17. Tests

- **Go, store tests on all three dialects** (`dbtest.Each`): `directory.Find` — scope by prefix and by id,
  `under`, `inactive`, ranking order for `ali` (`alice` before `admin`), cursor continuation across ranks,
  `limit=0` total, unknown cursor; `MemberPage`/`MembershipPage` — order, `q` (extra keys only in the read
  scope), expiring, expired memberships absent, cursor;
  `access.Scope` for `read` and for `members`, `access.StandsFor` per kind (user: groups, folders above it and
  above each group — zoe in `contractors`, member of `wiki-editors` in `staff`, stands for `staff`; an expired
  membership excluded; group and folder: folders above), `access.EntriesOf` ordering, `GrantAsSystem` recorded as system; `Find` matching a
  display name and a group description with non-ASCII case folding (`Öz` finds `özlem`), rank 3 before 4;
  `FillSearchKeys` fills empty keys once and is idempotent; every write site keeps the new keys current
  (`CreateUser`, `UpdateUser` from the admin API and from self-service `/api/me`, the bootstrap,
  `CreateGroup`/`UpdateGroup`, `CreateClient`/`UpdateClient`).
- **Go, handler tests** (`backend/internal/web/admin_test.go`): search with `kind` and no `q`; paging to
  the end (`next: null`); bob-style delegated caller sees only his scope and a full first page; `under`
  naming an unreadable folder → 403; memberships new shape; members `q` and `expiring`;
  `GET /api/principals/{id}/acl` — admin sees all, a caller with `acl` only below `staff` does not see the
  root entry, client id → 404, unreadable principal → 404, `scope=all` for bob lists the `eng-admins` and
  `engineering` entries with `via`; search with `permission=members`; references carry `permissions`, unreadable ones
  carry no email or path; audit target name and `deleted`.
- **Review-driven tests**: `Find` with an empty scope returns nothing and total 0, `Unscoped` returns
  all; `Find` and totals exclude `AdminClientID`; `Scope` edge cases — a non-recursive `read` on a folder
  excludes its children, a folder principal, a group, an expired membership excluded, `members` found
  through `admin`; handler: `after=<unreadable user>` → 400 like an unknown id; members `q` on an unreadable
  member's email finds nothing; the bootstrap user
  has its `display_name_key`; `FillSearchKeys`' conditional update leaves a key written after a concurrent
  change.
- **Seed**: `seed_test.go` (Decision 16).
- **Admin app (vitest)**: chip — complete path, no path line for an unreadable reference, link vs plain text by `permissions`, status pills;
  `revocable(entry)` on the target's permissions; grant multi-select greys implied permissions; audit
  detail formatting (`[a,b]` → "a → b", nulls dropped, UUIDs shortened, references as chips); list page
  appends on "Load more" and restarts on 400 `after`; `Notices` cleared on navigation and on action start;
  tree click selects and toggles, chevron only toggles; `tabsOf` for the new tab table; Access view choice
  per kind and `acl`.

### 18. Frontend files

Compactness applies to the app too: one component per pattern, not per kind.

| File (`frontend/projects/admin/src/app/`) | What | Replaces |
|---|---|---|
| `shell.ts` (the `App` component in `app.ts`) | top bar, sidebar, drawer, router outlet | today's two-pane shell |
| `sidebar.ts` | the six items, active by route or object kind | the tree pane in `app.ts` |
| `overview.ts` | Decision 7 | `start.ts` (goes) |
| `object-list.ts` | **one** list page for users, groups and clients; the kind comes from route data (`data: {kind: 'user'}`) | — |
| `paging.ts` | **one** cursor-paging helper: signals `items`, `next`, `total`, `loading`, `error`; `load(params)`, `more()`, restart on 400 naming `after` | used by `object-list.ts`, `relations.ts`, `audit-list.ts`, the search page |
| `chip.ts` | the entity chip (Decision 3) | the icon+link markup in every section |
| `notices.ts` | Decision 15 | `AdminApi.notice` |
| `relations.ts` | **one** component for members and memberships (input `mode: 'members' \| 'memberships'`), with filter, expiring, add/renew/remove and "Add to group" | `members.ts`, `memberships.ts` (both go) |
| `folder-tree.ts` | the folders-only tree for folder pages (Decision 1) | `tree.ts`'s navigation mode (`tree.ts` stays as the picker's browser) |
| `access.ts` | the two views, the grid, check a user | today's `access.ts` |
| `grant-row.ts` | the aligned grant row with the permission multi-select (split out: `access.ts` is the largest component and near the style budget) | the grant box in `access.ts` |
| `audit-list.ts` | rows, details, chips (`audit-page.ts` stays as the thin `audit` route wrapper) | today's `audit-list.ts` |
| `client-editor.ts` | Decision 14 | today's, three cards → two |
| `picker.ts` | chips, `need` → `permission`, Browse toggle | today's |

Kit (`frontend/projects/kit/src/`): `top-bar.ts` gains a second, *leading* content slot
(`<ng-content select="[leading]">`, before the brand) for the admin app's menu button (the profile app
projects nothing there), and its user, theme button and sign-out give way to `user-menu.ts` (Decision 19).

### 19. The user menu in the kit's top bar

**Today** the kit's `TopBar` (`frontend/projects/kit/src/top-bar.ts`, shared by both apps) ends in four
loose controls, and the admin shell adds two links before them:

```
admin:    … [ search ]   📜 Audit log   👤 My profile   (EA) Erika Admin   🖥   ⇥ Sign out
profile:  …              Administration                  (AL) Alice         🖥   ⇥ Sign out
```

The theme button (`theme-button.ts`) cycles System → Light → Dark and shows the *current* choice as an
icon (monitor, sun, moon): the tester could not tell what a click would do, and "System" is a third state
few people want to pick explicitly. At 390 px the row does not fit.

**After** (owner decision): the avatar and display name become **one menu button**; everything personal
lives in its dropdown. "Audit log" is in the sidebar (Decision 1); the profile app keeps its
"Administration" link in the top bar, because the `profile` spec places it there and it is not personal.

```
admin:    ☰ ◉ PicoIDP Administration   [ 🔍 Search…            ]            (EA) Erika Admin ▾
                                                                   ┌────────────────────────┐
                                                                   │ 👤 My profile          │
                                                                   │ 🌙 Dark mode           │
                                                                   ├────────────────────────┤
                                                                   │ ⇥  Sign out            │
                                                                   └────────────────────────┘
profile:  ◉ PicoIDP                                Administration   (AL) Alice ▾
```

- **"My profile"**: the kit component `user-menu.ts` takes `profileHref` as an input. The admin app passes
  `session.profile_url` (`https://www.idp.acmealias.org/profile/` when the admin app runs on
  `admin.idp.acmealias.org`, as the "Profile link on a separate host" scenario says); the profile app
  passes `/profile/profile`, its own Profile section, as a router-independent link.
- **Theme toggle labelled by its target.** In light mode the item reads "🌙 Dark mode", in dark mode
  "☀ Light mode": the label says what the click *does*, not what is. `Theme` (`theme.ts`) shrinks from three
  choices to two plus "not chosen": with nothing in `localStorage['idp.theme']` the app follows the system
  (`prefers-color-scheme`, watched through `matchMedia` so a system switch at dusk is followed live, and
  `data-theme` left unset so `_tokens.scss` keeps doing what it does today); the first click stores the
  *opposite of the mode currently shown* (`light` or `dark`) and from then on that choice wins. A stored
  `system` from today's build is read as "not chosen". There is no way back to "follow the system" short
  of clearing site data — *rejected:* a third item "Use system theme", because it brings back the
  three-state confusion for a case the owner does not care about.
- **"Sign out"** stays a plain link to `/logout` on the app's own host (the session rule is unchanged),
  last and set apart by a separator so it is not hit by accident.
- **Keyboard and closing.** The button carries `aria-haspopup="menu"` and `aria-expanded`; Enter, Space or
  ArrowDown opens it and focuses the first item, ArrowUp/ArrowDown move, Escape closes and returns the
  focus to the button, Tab closes and moves on; a pointerdown outside the menu closes it. Items are
  ordinary `<a>`/`<button>` elements with `role="menuitem"`, so the theme toggle needs no special handling.
- **Small screens.** Below 48rem the display name is hidden and the avatar alone is the button (with an
  `aria-label` carrying the name); the dropdown is anchored right and never wider than the viewport.

*Rejected:* keeping the separate theme button next to the menu (the owner wants one personal control; it
was also the least understood control in run 1); a native `<details>` dropdown (no Escape, no outside click,
and no focus return without the same script anyway); a CDK overlay (a new dependency for one menu —
absolute positioning under the button is enough).

Removed: `theme-button.ts`, its export in `kit/src/index.ts`, the `monitor` icon; the admin shell's "My
profile" and "Audit log" links. The profile app's look changes only in its top bar.

## Risks / Trade-offs

- [The id cursor breaks when the cursor's row is deleted between pages] → 400 naming `after`; the app
  restarts the list from its first page. Same as the audit cursor.
- [Ranking computed twice: in SQL for ordering, in Go for the cursor] → a disagreement would skip or repeat
  rows. Both work on the folded keys and the same three comparisons; a store test pages through a ranked
  result on all three dialects and checks every row appears once.
- [Read scope in SQL duplicates the permission rule] → `Scope` is derived from the same entries and the
  same "every permission implies read" rule as `Effective`; a store test compares `Find` against
  `Effective` for a delegated caller. The page's `permissions` still come from `Effective`.
- ["This folder is empty." can be wrong] → with a non-recursive `read` on a folder, children the caller
  cannot read are hidden. That grant is rare; the alternative (a count of hidden children) would disclose
  their existence.
- [`read-upwards` not yet archived when this change is implemented] → complete paths, the tree from the root
  and the narrower "held through" disclosure assume it; implement and archive it first. It does not touch
  admin-api "Visibility"; its "Browsing", "ACLs over the API", "Directory browser" and "Object editing" are
  this change's base.
- [Hover-revealed actions are less discoverable] → owner's choice (brief D); they are always visible on
  touch devices and on keyboard focus, and the Playwright run 2 judges it.
- [Style budget] → shared styles go to `styles.scss`; a component approaching 6 kB fails the build early.
- [`flat-groups` not yet archived when this change is implemented] → members, memberships, "stands for"
  and the seed assume flat groups; implement and archive `flat-groups` first.
- [Deltas built on two earlier changes] → admin-ui "Client editor" and admin-api "Operation permissions" and
  "Browsing" take `client-admission`'s (archived) text as their base; admin-api "Visibility" and
  "Memberships over the API" and admin-ui "Directory browser" and "Object editing" take `flat-groups`' text;
  archive `flat-groups` first.
- [Outgoing `scope=all` names a `via` folder the caller cannot read] → applies only to the folders of a user's
  groups that the caller cannot read (every folder above the requested object is readable, `read-upwards`); discloses only
  that one of the user's groups lies below that folder; the folder itself is already named as a principal in the
  target's Incoming listing. Accepted as small (Decision 11).
- [Rollback, then upgrade again] → the previous image writes display names, descriptions and client names
  without keys; the fill repairs only empty keys, so a key set before the rollback stays stale for a value
  changed during it. Accepted: after such a round trip, clearing the three key columns
  (`UPDATE users SET display_name_key = ''` and likewise) before the start makes the fill rebuild them.
- [A one-off key fill at start] → runs only over rows with an empty key; on a large directory the first
  start after the upgrade takes longer once. The fill is idempotent and its conditional update never
  overwrites a key written meanwhile; mixed old and new binaries are not supported (every replica stopped
  before migrating, as `flat-groups`' upgrade note says).
- [`path LIKE 'p%'` cannot use the path index on SQLite (LIKE is case-insensitive there) or on PostgreSQL
  with a non-C collation] → a scan of `folders` per listing; harmless at this idp's size.
- [Five requests on the Overview] → small, parallel, cached by nothing; acceptable on a landing page.

## Migration Plan

One migration, `00012_search_keys.sql` on all three dialects (three nullable-free text columns with
default `''`), and the start-up fill of their values (Decision 5). The API changes are additive except the
memberships response shape, whose only consumer is the admin app shipped in the same binary, so they
deploy together. Rollback is the previous
image. In the dev stack: `development/dev seed` after `dev up`.

## Open Questions

None. The owner answered the earlier ones on 2026-12-03: search matches display names and descriptions
(Decision 5), Outgoing shows entries held through groups and folders (Decision 11), Memberships offer "Add
to group" (Decision 9). The root-id constant they also settled is superseded by `read-upwards` (Decision 3).

## Implementation notes

Part A (API, migration, seed), 2026-12-03. Where the code differs in detail from the decisions above:

- **`Find` returns a `Page`.** `directory.(*Service).Find(ctx, FindQuery) (Page, error)` with
  `Page{Items, Next, Total}` instead of `(items, total)`: the directory fetches `limit + 1` rows and
  decides `next` itself, so the handler only renders. `MemberPage`/`MembershipPage` likewise return
  `MemberList{Items, Next, Total}`, whose entries are only `{ID, ExpiresAt, Note}`; the handler renders
  the other side through `refsJSON`, which loads the rows in one batch per kind (`directory.Items`).
- **`FindQuery.Under` is the folder's path**, not its id: the handler has to locate the folder anyway
  (403 unless it is a folder the caller can read, an unknown id included) and passes its path; the
  directory then needs no lookup.
- **Ranking in SQL and in Go**, as designed: the SQL `CASE` orders, Go `rankOf` places the cursor's row
  and merges the four kinds of a search without `kind` (ties of rank and key: folder, user, group,
  client). The store test pages through ranked results (`ali`, `a`, empty) on all three dialects and
  compares with the unpaged result.
- **`FillSearchKeys` skips the reserved admin client row** (`directory.AdminClientID`, migration
  00008), which has a name but is no directory object; so a fresh install's fill really finds nothing.
  The per-row conditional update is `fillKey`, which the store test calls with a stale value to pin the
  "concurrent change keeps its key" rule.
- **`ReadScope` only when filtering.** The members and memberships handlers compute the caller's read
  scope only when `q` is given; without `q` it has no effect.
- **Parameter values.** `inactive` and `expiring` accept `1` (on) and `0` or absent (off); anything else
  is 400 naming the parameter. `permission` with an unknown name is 400 naming `permission`; `scope` on
  the principal ACL other than `direct`/`all` is 400 naming `scope`. `q` of members and memberships is
  at most 100 characters, as search's.
- **Audit actor.** An actor becomes a reference when it is an existing user the caller can read (the
  reference carries `path` then); otherwise `{id, name}`, plus `deleted: true` only in the whole trail
  when the user no longer exists. A gone target's reference is `{id, kind, name?, deleted: true,
  permissions: []}`.
- **Client principals** are rendered by `refsJSON` too; the former `principalOut` type is gone. The
  answer keeps `client-admission`'s fields (id, kind, name, `path` when readable) and gains
  `permissions` and the displayed attributes.
- **`GrantAsSystem` checks the principal's kind** (user, group or folder) and `inherit` only on folders,
  as `Grant` does, without the granting rule; the bootstrap hook calls its in-transaction form, since
  the bootstrap already holds the tree lock.
- **The seed** looks up memberships and ACL entries by reading `memberships` and `acl_entries` directly
  (read-only), because the directory offers no "membership exists, expired or not" lookup and adding a
  lookup for one dev program is not worth an API; every write still goes through `directory` and
  `access` as `system`. All folders of the plan are resolved first, so a rerun's "existing" count
  equals the first run's created plus existing. Given and family names are the display name split at
  its first space.
- **`TestMigration00011Guard`** now migrates up to version 11 only: its MariaDB rerun unrecords 11,
  which with 00012 applied would be an out-of-order gap goose refuses.
- **Part A checkpoint.** `dev check`, `dev test` (three dialects), `dev ui-check` and `openspec validate
  admin-ux --strict` pass. On the dev database 00012 applied and the start-up fill keyed 14 rows; `dev
  seed` created 68 (4 folders, 19 users, 5 groups, 28 memberships, 10 entries, 2 admissions) beside the
  tester's data and found 23 existing; the second run created nothing. Alice's memberships in the
  existing app: checked through the API shape (handler test) and the strict template type-check
  (`ng build`); no browser was available for a visual look, which Part B's run 2 covers.

Part B (the admin app), 2026-12-03. Where the app differs in detail from the decisions above:

- **"`acl` anywhere" is four requests.** `GET /api/search` refuses `limit` without `kind` (Decision 5),
  so the once-per-session question of Decision 8 is asked as `kind=folder|user|group|client` with
  `permission=acl&limit=0` in parallel (`AdminApi.holdsAclAnywhere`), true when any `total` is above 0.
  Until it is answered an object page shows no Access tab, and `…/access` waits for the answer before it
  leads to Attributes.
- **No leading "…" in breadcrumbs.** Task 8.1 still names it; Decision 3 records that `read-upwards`
  made every readable path complete, so breadcrumbs always start at "Directory".
- **Move dialog.** The ⋯ menu's Move opens a small dialog under the button with the folder picker,
  tree open, only folders carrying `create` pickable (`CanMove` asks `create` on the destination), then
  a confirmation. Delete confirms in the same dialog. Both report through the notice.
- **"Add to group" exclusion.** When "Add to group" opens, the app reads all of the user's memberships
  (pages of 200; a user is in few groups) and leaves those groups out of the picker, instead of asking
  the memberships endpoint per typed text. "Add member" leaves out the members already loaded.
- **Inherited rows** lead to their folder's Access tab with the `arrow-right` icon (no further kit
  icon); a revoke asks in a full-width row below the entry, because the action column is too narrow for
  the question.
- **The theme switch closes the menu** and returns the focus to the menu button; the scenario's "the
  menu then offers Light mode" holds when it is opened again. The kit has no test target of its own, so
  the user menu's test lives in the admin app (`user-menu.spec.ts`, importing `@idp/kit`).
- **List pages honour `?limit=`** (1–200, the API's range), so a run can try "Load more" on the
  25 seeded users. The Overview's user tile links to `/users?inactive=1`, the set it counts.
- **`/folders`** opens the caller's first folder root, else the folder above the first root (a caller
  whose roots are groups or users), else says "You cannot browse any folder."
- **Audit times** are shown in the browser's time zone, as before; dates in chips and states
  (`Expires 2027-03-31`) are the UTC date of the API time, so the seed's midnight-UTC dates read as
  written.

Run 2 fixes (task 9.3), 2026-12-04. The Playwright run 2 and its design review found 13 bugs, some friction
and 19 design points; what changed in behaviour, and why, is below. Before and after screenshots of the
whole sweep (26 views at 1440 and 390 px, light and dark) were taken; the findings themselves live in the
orchestrator's notes, not here.

- **Notices are toasts.** The banner above the view became a toast at the bottom right
  (`position: fixed`, at most 28rem wide) that goes away after 5 s, on navigation, and on the next button
  pressed anywhere outside it. The attribute form's own "Saved." line is gone: a save now says "Saved
  user." through the same toast. Errors are never toasts; they stay next to the form or row. Why: run 2
  saw "A password reset link was sent…" still standing after bob's next Save (bug 1): the banner was
  cleared only by actions that remembered to clear it, and the form's save did not. Clearing on any
  button press makes "the next action" a rule of the shell instead of a duty of every component.
  Rejected: keeping the banner and adding `notices.clear()` to the form only, which fixes the one case
  and leaves the next forgotten one.
- **Access: one row per principal and target.** `eng-admins` holding `write` and `credentials`
  recursively on `staff/engineering` was two rows that differed in one word; it is now one row with two
  permission pills, a ✕ on each pill (shown on hover or focus) revoking that permission alone, and the
  recursion stated once as a muted "↳ below" tag. The old "⌄ and below" looked like a dropdown. Entries
  that differ in recursion, inheritance or the group they are held through stay separate rows, because a
  single row could no longer say which pill is recursive. The grant row's "Also everything below" starts
  ticked on folders, which is what a folder grant almost always wants. `groupEntries` in `access.ts` does
  the grouping and has a test.
- **Outgoing: Direct · All.** For a user the Outgoing view now lists entries held through groups and
  folders by default: a user's own direct entries are rare, so the old default answered "nothing" for
  most users. The checkbox under the card became a segmented control "Direct · All" in the card header
  (`?through=0|1`, absent meaning All for users and Direct for groups and folders). The repeated italic
  "this user" in the first column is gone; the column is now "Through" and shows "via eng-admins" where an
  entry is derived.
- **Disable and Enable in the ⋯ menu.** A user's actions offer "Disable…" or "Enable…" (with `write`),
  confirmed in the same small dialog as Move and Delete, sending `PATCH {"enabled": false|true}`. A
  disabled user's header shows "Enable…" next to the Disabled pill. Before, disabling meant Edit, untick
  Enabled, Save.
- **Add to groups / Add members: several at once.** The button opens a popover under itself instead of
  a form above the list. Picks collect as chips (the picker empties and stays open after each pick, and
  leaves out what is chosen), with one expiry and note for all of them, then "Add 2": one request per
  pick, each refusal reported with its name, one notice naming everyone added. The expiry is a date
  (`<input type=date>`), stored as the end of that day in UTC (`2027-01-31T23:59:59Z`), so it reads as the
  same date wherever dates are shown (chips show the UTC date). The user's own Expires field uses the same
  date input and rule.
- **Sign-out in one click, on the admin host only.** The finding proposed sending `id_token_hint` to
  `/oauth2/logout`. Neither app holds an ID token: the admin host signs in through the idp server side and
  keeps only its own session cookie, and the profile app uses the idp session directly. So the menu's
  "Sign out" on an admin host of its own is now a form posting to that host's `/logout`, which is guarded
  by Go's same-origin check (`http.CrossOriginProtection`) and needs no token: one click. In the profile
  app, and in the single-host layout where `/logout` is the base host's, it stays a link to the
  confirmation page, because that `POST /logout` requires a form token bound to the session that the app
  cannot read. Rejected: exposing the form token through `/api/me` (a new API field for one button), and
  dropping the token for same-origin posts on the base host (weakens a spec'd CSRF rule).
- **Theme carried between hosts.** The pick is in `localStorage`, which is per host, so
  `www.idp.acmealias.org` and `admin.idp.acmealias.org` disagreed. Links between the apps ("My profile",
  "Administration") now carry `?theme=dark` when a theme was picked; the receiving app stores it and
  removes the parameter from the address bar. No cookie on the parent domain: that would tie the apps to
  a shared domain the deployment does not promise. The profile app's own menu no longer offers "My
  profile".
- **Overview counts are the lists' counts.** Run 2 saw 27 users on the Overview and 25 in the list (the
  tile counted inactive users) and bob's 3 folders against the 1 he administers. Tiles now send the lists'
  default query (users active only), and the folder count leaves out the folders above the caller's roots
  — those `read-upwards` shows on the way down (for bob: Directory and staff) but the caller does not
  administer. Rejected: a new counting endpoint. The Overview's wording follows the permissions held:
  walter, holding only `read`, is told he "may look at the whole directory, without changing anything".
  "via eng-admins" on Overview scope rows is **not** done: `/api/session` roots do not say which principal
  they come through, and `/api/principals/{me}/acl?scope=all` lists only targets the caller holds `acl`
  on, which bob does not. It needs an API field on the roots; left for a later change.
- **`/admin/audit` guarded.** A caller without admin on the root folder is led to the Overview instead of
  seeing a raw refusal and "No events yet." (bug 7); the sidebar already hid the link.
- **"New …" only when creating is possible somewhere.** One `kind=folder&permission=create&limit=0`
  request per session (`AdminApi.createsAnywhere`); bob and walter no longer see "New user".
- **Audit rows** name actions in words with a dot for adding (green), removing (red) or changing
  ("Membership added", not `membership.add`), and sum up the subject next to the target ("oncall − nina",
  "hr + create for hr", "crm + finance"); chips are 24 px circles without email or folder path, rows 3 rem.
  On phones the action and time lead and an arrow joins actor to target.
- **Lists are full-width grid rows** at 64rem and up: name (a user by display name, "username · email"
  below), folder path, status pills, an Open link revealed on hover. Narrower, the cells stack.
- **Search matches emails from their start only** (`backend/internal/directory/search.go`,
  `prefixPattern`): "ali" found 23 users through the domain `acmealias.org`. An email now matches when the
  query starts the address (the local part, or as much of the address as typed); names, display names and
  descriptions stay substring matches. Members and memberships filters follow. Developed and tested in a
  worktree, then fast-forwarded, so the running dev idp never saw a broken build.
- **Favicon.** The apps' person icon became the keyhole mark of the top bar; the server-rendered pages
  link `/static/favicon.svg`, and `/favicon.ico` serves the same SVG, both hosts (host routing's "static
  files of the pages"). The 404s came from the sign-in pages, which had no icon link.
- **Smaller fixes.** Pickers clear their text and close after a pick ("Check a user" kept "peg"); picker
  chips no longer say "You cannot open this object" for readable objects (the title followed "not a link"
  instead of "not readable"); several kinds in one picker name the kind next to the name, and objects
  sharing a name sort folder, group, user, client; grant pickers drop "Browse" so the field is wide enough
  ("Grant to use…" was cut at 130 px); initials take the first and last word ("Frank R. Weiss": FW); a
  row that asks a confirmation hides its other actions; one confirm look (question inline, red outlined
  button) and one ghost Cancel everywhere; the folder tree hides the chevron of folders without
  subfolders (their children are loaded when shown); the top-bar search says "Search…" below 30rem; the
  drawer carries the brand and a close button; dark kind circles are darker; filter toggles are
  `aria-pressed` chips instead of checkboxes; forms validate inline (`novalidate`, "Username is
  required." under the field) instead of browser bubbles; client protocol fields drop "(one per line)" in
  read mode (it is the edit hint now) and long values span two columns; the profile app's cards share the
  admin card look (raised surface, larger radius, soft shadow), through the kit's `.kit-section`.
- **Deferred: audit log filters** (by actor, action, target). The audit API filters by object only; a
  filter by actor or action needs new query parameters and indexes, so it belongs to a later change of
  its own, not to a usability pass.
