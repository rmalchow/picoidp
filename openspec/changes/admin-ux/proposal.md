## Why

The admin app (change `admin-ui`, archived 2026-12-03) can do every operation of the admin API, but a
Playwright usability run on 2026-12-03 (signed in as the full administrator `e2e-admin` and as the
delegated administrator `bob`, 75 screenshots) and the owner's hand check found it hard to *use*:

- **Navigation is a folder tree and nothing else.** To find "all groups" or "every client" one opens
  folders one by one. The tree is always on screen, also on pages where it adds nothing (a client's
  settings), and it shows users, groups and clients mixed with folders.
- **Objects are named inconsistently.** A member is a link with an icon, an ACL principal is a link with
  an icon, a search result has a muted second line, an audit row shows the word `user` as its target's
  link text. Nowhere does a name say *where* the object sits, so two folders called `engineering` read
  the same.
- **Memberships hide on their own tab.** A group's members and a user's groups are what an administrator
  looks at first, yet both are one click away from the object's first page. (The tester was also puzzled by
  "Also through nesting" on alice's memberships; that puzzle goes away with nesting itself, see the
  `flat-groups` dependency below.)
- **The Access tab answers only half the question.** It lists who may do what *on this object*
  ("incoming"). It cannot answer "what may `eng-admins` do, and where?" ("outgoing"): there is no
  endpoint listing ACL entries by principal. Its grant form sits in a box above the table and grants one
  permission at a time, its table overflows a 390 px phone screen (`scrollWidth` 407, the Revoke buttons
  outside the card), and the permission names come without their consequences (`admin` silently
  includes `credentials` and `acl`).
- **The audit log is hard to read**: the target column shows the kind word, details are raw JSON pairs
  (`changes: {"enabled":[true,false]}`), ids are full UUIDs, the time wraps.
- **A delegated administrator has no statement of scope.** `bob` lands on a list of cards and is never
  told what he may do or why "New user" is missing; a breadcrumb starting at his root (`engineering`)
  does not show that it lies below something.
- **Small things**: success notices go stale ("Created eng-admins." still shown three actions later),
  an empty folder reads "Nothing here you can see." (sounds like a permission problem), a user's state
  reads "Inactive (disabled or expired)" instead of which of the two, typing `ali` ranks `admin` and
  `e2e-admin` (their email domain `acmealias.org` contains `ali`) among `alice`, the new-user form has
  its "email a link" checkbox below the button and no Cancel.
- **The look is form-over-table.** The owner asks for a modern, fresh app: whitespace, clear hierarchy,
  soft chip and card surfaces, restrained per-kind colour, polished empty states, both themes good.
- **Trying any of this needs data.** The dev database holds a few hand-made objects from the test run;
  there is no repeatable way to get a realistic directory with delegations, groups and expiring
  memberships.

The owner decided the shape (brief of 2026-12-03, section A): a sidebar, flat server-paged lists, one
entity chip everywhere, members and memberships on the first page, Access as Incoming/Outgoing, a
readable audit log, a merged client page, and a dev seed. This change designs and specifies it.

A few terms used throughout, explained once (the design repeats them where they matter):

- **Entity chip**: the one visual element that names a directory object wherever one appears — avatar or
  kind icon, the name as a link, for a user the email muted beside it, and below it the folder path as
  breadcrumb links ("Directory › staff › engineering"). Lists add a third line (description).
- **Principal / target**: an ACL entry grants one *permission* to a *principal* (a user, group or folder:
  "who") on a *target* (any object: "on what"). Example: `eng-admins` (principal) holds `credentials`
  recursively on the folder `staff/engineering` (target).
- **Incoming / outgoing** entries of an object: *incoming* are the entries whose target is the object or a
  folder above it (who may do what here); *outgoing* are those whose principal is the object (what this
  user/group/folder may do elsewhere).
- **Cursor paging**: a list answers one page and a `next` value; the client asks for the next page by
  sending it back (`after=<next>`). The audit log already pages this way (`before=<event id>`).
- **Read scope**: the part of the directory a caller can read, i.e. the targets of the caller's ACL
  entries, the recursive ones with everything below them. `bob`'s read scope is `staff/engineering` and
  everything in it.

## What Changes

**Dependency.** The separate change `client-admission` (written in parallel, implemented and archived
*before* this one) makes every OIDC client restricted to an explicit list of principals — users, groups or
folders — removes the open/restricted flag, and adds `POST /api/clients/{id}/principals` and
`DELETE /api/clients/{id}/principals/{principal}`. This change builds the client page's "Who may sign in"
list on those endpoints; it specifies neither them nor that change's migration, and only adds
`permissions` and displayed attributes to the client's `principals`, like every other related object.

**Dependency.** The separate change `read-upwards` (owner decision, archived after `flat-groups` and before
this one): `read` on an object grants `read` on every folder above it (attributes and path only; listings
stay filtered per object). So a readable object's path is always complete, the folder tree starts at the
root for every caller, and an unreadable reference stays unlocated.

**Dependency.** The separate change `flat-groups` (owner decision: no nested groups; migrations `00010` Go flatten and `00011` schema,
archived after `client-admission` and *before* this one) makes groups contain users only. This change
therefore has no direct/nested filters, no `via` on member or membership rows and no rule about expanding
nesting only through readable groups (review blocking item 3 is moot); a group's members are users and only
users have memberships. Its migration is `00012`; `GET /api/principals/{id}/memberships` answers 404 for a group, so a group's first page shows Members only and a user's Memberships.

- **User menu** (kit top bar, both apps): the avatar and display name become one button opening a
  dropdown — "My profile" (admin: the profile app; profile: its Profile section), a theme switch labelled
  by the mode it switches to ("Dark mode" in light mode, "Light mode" in dark mode; until the user picks,
  the system's theme is followed; the System/Light/Dark cycling button goes) and, set apart and last,
  "Sign out". Escape and a click outside close it; it is keyboard reachable. The admin top bar's separate
  "My profile" and "Audit log" links go ("Audit log" is in the sidebar); the profile app keeps its
  "Administration" link.
- **Navigation** (admin app): a left **sidebar** — Overview · Users · Groups · Clients · Folders · Audit
  log (the last only for whole-directory administrators, as today) — replaces the always-visible tree.
  - **Users, Groups, Clients**: flat lists of entity chips, paged by the server, with a search field and
    filters (users: "include inactive"; all three: "in folder … and below"), the count, and "New …".
  - **Folders**: the tree stays, folders only; a click on a folder selects it *and* toggles it, the
    chevron only toggles, the root (or the caller's first root) is open on load.
  - **Overview** (new landing page): the caller's scope — each root as a chip with the permissions held
    there and what they allow — counts of readable users, groups, clients and folders, and for
    whole-directory administrators the latest audit events.
- **Entity chip** (new shared component) used in every list, the search dropdown and page, pickers,
  Access rows, members and memberships, folder contents, audit actor/target and details. Status marks
  (disabled, expired, expires on …, deleted) live inside the chip.
- **Object pages**: tabs become Attributes · Access · Audit for every kind. A group's **Members** (users)
  and a user's **Memberships** move onto the Attributes page as searchable, server-paged lists with an
  "expiring" filter; the members picker offers users only. Memberships offer
  "Add to group" over the groups on which the caller holds `members` and the user is not yet a member of. The Members and
  Memberships tabs go (old URLs fall back to Attributes). Breadcrumbs and chips show the complete path
  from the root (`read-upwards` makes every folder above a readable object readable).
- **Access tab**: two views, **Incoming** and **Outgoing**, each entry one row *principal chip |
  permission (+ "and below") | → | target chip | action*, and the grant form aligned to the same columns
  below the table (Incoming: target fixed, principal picked; Outgoing: principal fixed, target picked).
  The form grants several permissions at once and explains each one's implications. Outgoing can also show
  the entries an object holds *through* what it stands for, each marked "via `<group/folder>`": for a user
  its groups, the folders above it and those above each of its groups, for a group or folder the folders
  above it (bob's `write` and
  `credentials` on `staff/engineering` come via `eng-admins`). "Check a user" stays under
  Incoming, answered in the same row layout. No horizontal overflow at 390 px.
- **Audit log**: rows *Time | Actor | Action | Target | chevron*, actor and target as chips with current
  names, a deleted target marked deleted with the name the event recorded; the chevron opens a details
  row (`key: value`, references as chips, `[a, b]` as "a → b", empty values dropped, ids shortened). The
  object's Audit tab uses the same component without the target column.
- **Client page**: Identity and Protocol in one section; the launch URL is a link opening a new tab with
  an external-link icon; "Who may sign in" lists the admitted principals as chips with add (picker over
  users, groups and folders) and remove, and says that an empty list admits nobody.
- **Smaller fixes**: notices cleared on navigation and on the next action, member add/remove confirmed by
  a notice; "This folder is empty."; user state "Disabled" / "Expired on 2027-03-31" / "Expires on …";
  new-user form with required markers, the e-mail checkbox above the buttons and a Cancel; consistent
  "New …" buttons.
- **Visual language**: a modern, airy look built on the existing kit tokens plus a few additive ones
  (larger radius, softer surfaces, per-kind accent colours), hover-revealed row actions with icon buttons
  and tooltips, polished empty states, both themes.
- **Admin API** (all within today's visibility rules):
  - `GET /api/search` gains a `kind` filter, cursor paging (`after`, `limit`, `next`, `total`), the
    filters `inactive`, `under` and `permission` (only objects the caller holds that permission on), also
    matches users' and clients' display names and groups' descriptions, and ranks results (exact name, name
    prefix, email prefix, display-name prefix, other); with a `kind` the 2-character minimum is dropped.
    Every result carries its folder `path`.
  - `GET /api/groups/{id}/members` and `GET /api/principals/{id}/memberships` gain `q`, `expiring` and
    cursor paging, paged in SQL. The memberships response becomes the paged `{items, next, total}`.
  - **New** `GET /api/principals/{id}/acl`: the entries naming a user, group or folder as principal, on
    targets the caller holds `acl` on; with `scope=all` also those naming what it stands for (a user's
    groups, the folders above it and above each of its groups — its principal set under access-control —;
    a group's or folder's folders above it), each with `via`.
  - Objects named inside responses (members, memberships, ACL principals and targets, audit actors and
    targets) carry what the chip needs: kind, folder path (readable folders only), the caller's
    permissions, and for readable objects email, avatar and state. Audit targets carry their current name
    or `deleted`.
- **Dev seed**: `development/dev seed` runs a dev-only Go program `backend/scripts/seed/` that fills the
  dev database with about 25 people in `staff/{engineering, sales, support, hr, finance}` and
  `contractors`, department and cross-cutting groups, delegations and two clients; rerunnable, tolerant of
  existing objects, audited as `system`, setting no passwords.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`: the user menu, navigation (sidebar, lists, folder tree, overview), the entity chip, object sections
  (members and memberships on the first page), the Access section's two views and aligned grant form,
  the audit rows and details, the client page's sign-in list, notices, search ranking as shown.
- `admin-api`: search as a paged, kind-filtered, ranked list; paged and filtered members and memberships; the new outgoing ACL listing; richer references in responses; audit targets with names.

`access-control` and `directory` are unchanged: the outgoing listing is a view over existing entries under
the existing `acl` rule, and `via` is a property of that listing. The dev seed is dev
tooling, which no spec covers (`platform` specifies the binary and the release image); it is specified in
design.md and tasks.md only.

## Impact

- **Backend**: `internal/directory` (paged, scoped, ranked object listing; paged member and membership
  listings, case-folded search keys for display names and descriptions with a one-off fill at
  start), `internal/access` (permission scope of a user, the principals an object stands for, entries by
  principal, a system grant for setup code), `internal/web` (`admin_objects.go` search, `admin_members.go`,
  `admin_acl.go`, audit handler, reference rendering, one new route). One migration on all three dialects,
  `00012_search_keys.sql`: `users.display_name_key`, `user_groups.description_key`, `clients.name_key`. Entries by
  principal use the existing index `acl_entries_principal`.
- **Frontend**: `frontend/projects/admin/src/app/` (shell, sidebar, list pages, overview, chip, object
  pages, Access, audit, client editor, picker, tree); in `frontend/projects/kit/src/` additive tokens and
  icons, the user menu replacing the top bar's user, theme button and sign-out. The profile app changes
  only in its top bar; the `profile` spec names only its "Administration" link there, which stays, so it
  needs no delta.
- **Dev tooling**: `backend/scripts/seed/` (package `main`, never built into the release image),
  `development/dev seed`, `docs/development.md`.
- **APIs**: one new endpoint; `GET /api/principals/{id}/memberships` changes its response shape (the admin
  app is its only consumer); every other change adds query parameters or response fields.
- **Dependencies**: none new.
- **Order**: after `client-admission` (archived), `flat-groups` and `read-upwards`. The deltas of admin-ui "Client editor"
  and admin-api "Operation permissions" and "Browsing" take `client-admission`'s text as their base; admin-api
  "Visibility" and "Memberships over the API" and admin-ui "Directory browser" and "Object editing" take
  `flat-groups`' text.
