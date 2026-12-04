## Context

This design is written after the work, so each decision below says what was built and why, and what was
tried or proposed and then dropped. The base is the admin app from `admin-ux` (archived 2026-12-03). All
code is in `frontend/projects/admin/src/app/` unless a path says otherwise.

The examples use the dev seed (`development/dev seed`, see `docs/development.md`):

- 25 people, among them `alice`, `bob`, `nina`, `yusuf` (expired 2027-03-31) and `zoe`;
- the folders `staff/engineering`, `staff/sales` and `apps/wiki`;
- the groups `eng-admins` and `wiki-editors`;
- the clients `wiki` and `crm`.

`bob` is the delegated administrator: his group's entries cover `staff/engineering` only.

**Relation to `passkey-levels`.** That change is still unarchived. It modifies the `oidc` requirements
"Sign-in for authorization" and "Token format" and three `authentication` requirements. None of them is
an `admin-ui` requirement, so the two changes do not overlap and can be archived in either order.

## Goals / Non-Goals

**Goals:**

- One pager, identical in every list, and no list that grows without bound in the view.
- Creating, adding and picking with the fewest moves: a create page with rows, add rows at the end of
  tables, pickers that show results at once.
- Nothing jumps:
  - not between view and edit;
  - not on hover;
  - not when a detail opens;
  - not between pages;
  - not while data loads.
- The specs say what the app does now.

**Non-Goals:**

- No change to the admin API. The audit range parameters are `audit-time-range`, and the groups claim
  toggle is `client-groups-claim-toggle`.
- No server-side paging for the endpoints that still answer whole lists (see the proposal's follow-ups).

## Decisions

### 1. Numbered pages on top of the cursor, without a count endpoint

The admin API pages by cursor: `GET /api/search?kind=user&limit=25` answers
`{"items": [...25...], "next": "<id of the 25th>", "total": 60}`, and the next page is
`…&after=<that id>`. A cursor cannot jump to page 3 directly. The pager therefore shows only the pages
next to the current one, and `Paging` (`paging.ts`) keeps the cursor of every page it has visited:

```
cursors = [undefined, "<id 25>", "<id 50>"]      // page 1, 2, 3
page 1 of 60 users, size 25:   [25 ▾] [‹]  [  ]  [ 1 ]  [ 2 ]  [›]    ‹ disabled, prev slot empty
page 3 of 60 users, size 25:   [25 ▾] [‹]  [ 2 ]  [ 3 ]  [  ]  [›]    next is null: › disabled
```

"Previous" re-asks with `cursors[page - 2]`. "Next" exists exactly when the last answer's `next` is not
null. Changing the page size, the search text or a filter starts again at page 1 with an empty cursor
list.

The number slots are always rendered, each at least two digits wide, and hidden with
`visibility: hidden` when empty. So `‹ 9 [10] 11 ›` and `‹ [1] 2 ›` take the same width, and the arrows
do not move as one pages along. The page sizes are numbers alone (`10 25 50 100`) in a fixed-width
select. Every button has an `aria-label` ("Previous page", "Page 2"), and the current number carries
`aria-current="page"`.

**Rejected: a count endpoint to show "page 3 of 12" and jump to any page.** `total` already gives the
count, so a last-page number could be shown. But jumping to page 9 needs the cursor of page 8, and
getting it means either an offset parameter (`?offset=200`) or a walk through pages 1 to 8:

- An offset is exactly what the cursor design avoided: rows shift under it when objects are created or
  deleted between requests.
- It would also need a new parameter on every listing.

Nobody asked to jump. The search field reaches any object faster than paging does.

**Audit log.** `GET /api/audit` returns no `total`. Its cursor is `before=<event id>`, and it gives a
cursor only when older events follow; the latter is fixed by `audit-time-range`. The same pager works on
it, without a count.

**A folder's children.** `GET /api/folders/{id}/children` answers the whole listing. `folder-attrs.ts`
fetches it once and `pageOf(all, cursor, limit)` cuts pages out of it, the cursor being the offset as a
string. So the view is bounded and the pager identical, but the network request is not. That request is
a follow-up: `?after=&limit=` on the endpoint.

**Deviation: a client's principals and the Access entries** are shown whole, because the API returns
them whole, and in practice they are short (a handful of principals, a few entries per object). They
are named as a deviation in the "Paged lists" requirement so that the rule stays general.

### 2. Folders become a list; the tree leaves the folder pages

Before, `/admin/objects/{staff}` had the folder tree on the left (`folder-tree.ts`) and the folder's
content on the right. Now:

- `/admin/folders` is a list section like Users, served by `GET /api/search?kind=folder`.
- A folder's Attributes show its name (editable) and one **Children** block. It holds every kind
  mixed, in the API's order, each row the same two-line entity chip as the lists (name, then email, description or display name), its kind told by its icon alone, paged as in Decision 1. (Rejected: the one-line chip with the kind spelled out next to the name: the icon already says it, and the row then carried less than the same object in its own list.)
- For a caller with `create` on the folder, the block ends with an add row of links to the create
  pages: "New folder · New user · New group · New client", each carrying `?folder=<id>`.
- `folder-tree.ts`, its spec and `TreeStore`'s reveal/selection logic are deleted.

The tree survives in one place: the picker's "Browse" button, where choosing a folder by walking down is
genuinely useful (the move dialog, "Who may sign in"). That is why "Search and object picking" keeps
"from the folder tree on request" and its scenarios.

**Rejected: keeping the tree beside folder pages only.** It showed nothing the breadcrumb
(`Directory › staff › engineering`, each part a link) and the Children block do not show. It also cost
a third of the width on every folder page.

### 3. The "in folder" filter is removed from the lists

Users, Groups and Clients had a filter "in folder ▾" sending `under=<folder id>`. With the Children
block on every folder page, "what is in `staff/engineering`" is one click away and paged. The filter
needed a folder picker in a list toolbar, which made the toolbar wrap on narrow screens. It is removed.
The URL keeps `q` and, for users, `inactive=1`. The API parameter `under` stays specified and tested;
deprecating it is a follow-up.

### 4. A separate create page instead of the inline create form

**Rejected first, then replaced: the inline create form.** `admin-ux` had "New user" open a form above
the list, inside the list page (`create.ts`). An intermediate version during this work moved it into a
shared `create-form.ts` and opened it at the top of the Children block. Both had the same faults:

- one object per submit;
- the list below jumped down by the form's height;
- after creating, the app navigated to the new object, so creating five users meant five round trips
  back to the list.

**Chosen: a create page per kind**, `/admin/users/new` (also `groups`, `clients`, `folders`), in
`create-page.ts`, reached by the "New user" button in the list's headline or by the links at the end of
a folder's Children:

```
New users
 Folder   [ staff/engineering  × ]                ← picker: only folders with `create`; ?folder= preselects
 USERNAME*   EMAIL*            DISPLAY NAME  GIVEN NAME  FAMILY NAME
 [dave    ] [dave@acme…     ] [          ] [        ] [         ]  ×
 [erin    ] [alice@acme…    ] [          ] [        ] [         ]  ×
   ⚠ email: already in use
 [        ] [               ] [          ] [        ] [         ]     ← always one empty row last
 [◯ Email each new user a link to set a password]        [Cancel] [+ Create 2]
```

- One row per new object, with only the fields needed to create it (`ROW_FIELDS`). Everything else
  (expiry, lifetimes, grant types) is edited on the object afterwards.
- Typing into the last row adds a new empty one.
- "Create" sends one `POST` per filled row, in order:
  - a created row leaves the table and its object appears under "Created:" as an entity chip, a link
    when it is readable, plain text otherwise, as frank's `eve` in the spec;
  - a refused row stays, with the API's message at the field it names.
- A confidential client's secret is shown once on this page, in the same box as before, until dismissed.
- The folder can be changed until the first object is created. After that the created objects would sit
  in two folders, which the "Created:" line would not show.

### 5. Add rows at the end of tables

Members, memberships, "Who may sign in" and the Access grant form all used to be a box above their
table. Each is now the **last row** of its table, aligned to the table's columns:

```
 MEMBER                       EXPIRES       NOTE
 alice   alice@acme…          —             —                 ⋯
 zoe     zoe@acme…            2027-02-28    contractor        ⋯
 [chips of the picked users]
 [🔍 Add…                 ]  [date      ]  [note         ]   [Cancel] [Add]
```

Cancel empties the row: picked objects, date and note. The buttons sit at the bottom right, as in every
form (`.form-foot`). The grant row in Access follows the same pattern: first only the picker, and once
something is picked, the permissions, "and below", Cancel and Grant.

### 6. Pickers: results on focus, floating, closed on outside click, picks above

`picker.ts`:

- **Results open on focus.** One bounded search per accepted kind is sent (`limit` 20,
  `permission=<need>`), so "Add member" shows users before anything is typed. Typing narrows it,
  debounced by 250 ms.
- **The results are an overlay** (`position: absolute` inside `.search-field`), so the table below does
  not move.
- **They close on a click outside, on Escape and when the focus leaves.** This is the `Dismiss`
  directive (`dismiss.ts`), used by the picker and by the top bar's live search. A click inside the
  results does not close them; `mousedown` is prevented on results so the field keeps the focus.
- **Picked objects (in multi-pick) are chips above the field**, not below it, so the results overlay
  never covers them.

### 7. One layout for view and edit; toggles and pills

`attr-form.ts` renders every field in a cell of `.adm-fields`, a two-column grid:

- every cell has a label and a box of `--control-height` (2 rem);
- in view mode the box holds the value inside a faint outline (`.adm-box.out`), in edit mode the input;
- a hint shows in both modes. (Rejected: keeping its line in view mode but invisible — the blank line read as a section break in the wrong place, and drowned the real breaks between groups.)
- each group after the first opens with a thin rule and extra space above its heading; the heading sits closer to its own fields than to the previous group.

So pressing "Edit" changes what is inside the boxes and nothing else. Fields are grouped under headings
by `group` on the field that opens a group. The user has Identity (username, email, display name, given
and family name, the last two sharing a row) and Account (Enabled, Active, Expires).

Booleans follow one rule: **editable booleans are toggles; non-editable states are status pills.**

| field | can this form change it? | view | edit |
|---|---|---|---|
| user `enabled` | yes | toggle, disabled look | toggle |
| user `active` | no (computed from `enabled` and `expires_at`) | pill "Active" (ok) / "Inactive" (bad, tooltip "Disabled" or "Expired 2027-03-31") | the same pill |
| client `confidential` | no (fixed at creation) | pill "Confidential" (info) / "Public" | the same pill |
| client `send_groups` | yes (`client-groups-claim-toggle`) | toggle, disabled look | toggle |

The pill uses the app's one `.pill` style, the same as "Disabled" in list rows and "2FA" in the user's
head, in a box of the same height, so nothing moves between modes. A toggle in view mode is the kit
toggle with `readonly` (`frontend/projects/kit/src/toggle.ts`):

- it is a real disabled `<input role="switch">`;
- it has the plain disabled look: grey track, grey knob without shadow, muted text, not-allowed cursor;
- "on" keeps a muted primary track and the knob on the right, so on and off stay apart.

**Rejected: a 0.85-opacity read-only toggle.** It looked operable but faint, and the owner read it as
broken.

**Rejected: a toggle for Active.** A toggle says "you could flip this", and Active cannot be flipped. It
follows from Enabled and the expiry date.

On the create page, `confidential` is a toggle, because there it can be set.

**Disabled controls** share one look, set in the kit (`frontend/projects/kit/src/styles/_forms.scss`,
tokens in `_tokens.scss`) for `input`, `select`, `textarea` and `button`:

| | text | border | background |
|---|---|---|---|
| enabled control | `--color-text` | `--color-border-strong` | surface |
| read-only value (`.adm-box.out`) | `--color-text` | `--color-border` at 60 % | none |
| disabled control | `--color-disabled-text` (muted text 65 % on surface, legible) | `--color-disabled-border` (near the card) | `--color-disabled-bg` (light tint) |

The cursor is not-allowed. A native select's arrow follows `color`, so it fades along. Read-only values
keep full-strength text: they are "present but not edited here", while a disabled control is "off".
`attr-form.ts` used to set its own select border and colours, which outranked the kit's zero-specificity
rules. It now sets only the width. `button.primary:disabled` in the app's `styles.scss` uses the same
tokens instead of `opacity: 0.45`.

**Rejected: lower opacity on disabled controls.** Opacity fades the background too, so on a grey card a
disabled select reads as "slightly transparent", not "off". It was what the owner found insufficient.

**Value lists** (a client's redirect and post-logout URIs) are one row per value, label on the left:

- in view mode, each value sits in its own outlined box;
- in edit mode, each value is an input with its remove button inside it, at the right end ("append"), and an add row with a + inside its input ends the list; view rows have the same full width, so every box in the URLs group ends at the same edge. (Rejected: the button beside the input, with view rows reserving its width: a single-valued Launch URL then ended further right than the lists below it.)
- grant types are one toggle per option, one per row, under the label on the left: each is an editable on/off, so the toggle rule applies to it; the groups claim (toggle and format) has its label on the left as well, so a group never mixes label positions.
- a value typed into the add row but not yet added is included on save.

### 8. Client editor headings

```
Identity    Client id · Display name · Client type (pill)
URLs        Launch URL · Redirect URIs · Post-logout redirect URIs
Protocol    Grant types · groups claim settings
Lifetimes   Access token · Online session · Offline idle · Offline maximum
```

The launch URL moved from Identity to open URLs, the only reordering. Under Protocol, this change keeps
the groups claim settings as they were (`groups_claim` select and `groups_format`).
`client-groups-claim-toggle` replaces the first with the toggle and puts both in one cell. Its delta
for "Client editor" is this change's text plus that.

### 9. Access: always all entries; no jump on hover

The Outgoing view of a user had a switch "Direct / All". "Direct" listed only entries naming the user;
"All" added those held through the user's groups and the folders above (`GET /api/principals/{id}/acl`
with `scope=direct` or `scope=all`).

**Rejected: keeping the switch.** "What may bob do?" has one true answer, and "Direct" gave a wrong one
(bob holds nothing directly; everything comes via `eng-admins`). Each derived entry already says where it
comes from ("via eng-admins"). The app now always sends `scope=all` (`admin-api.ts` `principalAcl`). The
API default `scope=direct` stays; changing it is a follow-up.

The revoke "×" on each permission pill used to appear on hover and take space, which moved the row.
It now always has its space and is only made visible on hover or focus (`.perm-pill button`), and is
always visible on touch screens.

### 10. Audit: time range and row layout

```
[2026-11-27] – [2026-12-04] [Last week ▾]          [25 ▾] [‹] [ ] [1] [2] [›]
   ›  2026-12-04 09:12  carol   Membership added   → wiki-editors  + nina
   ⌄  2026-12-04 09:10  carol   User changed       → alice
        enabled  true → false
```

The From and To dates are always shown, left, with the range select beside them:

- **A preset** (Last 24h, Last week, Last month) fills both days and disables them. The request carries
  an exact `since` = now − 24 h / 7 d / 30 d, not the start of a day. For example "Last week" on
  2026-12-04 at 09:30 sends `since=2026-11-27T09:30:00Z` (in UTC) and shows From 2026-11-27.
- **Custom** enables the days. From sends the start of that local day; To sends the start of the *next*
  local day as `until`, because `until` is exclusive (`audit-time-range`). So 2026-12-01 to 2026-12-03 in
  Berlin sends `since=2026-11-30T23:00:00Z&until=2026-12-03T23:00:00Z`.
- **Any time** clears both days.

**Rejected: preset buttons.** The first version had a row of buttons "24h · Week · Month · Custom" that
opened the date inputs only for Custom. The inputs appearing and disappearing moved the pager. With the
dates always visible, the user also sees which days a preset means. A second version put everything
behind one dropdown, which hid the dates. Always-visible dates with the dropdown beside them is what the
owner chose.

The detail chevron moved to the **first** column. Opening a row adds the detail below it, spanning the
columns, and leaves the row's own columns where they were. Before, the chevron at the end changed the
last column's width.

### 11. One page head with fixed rows

`page-head.ts` (`<idp-page-head>`) is used by every page: object pane, lists, create pages, audit,
search, overview. It has four rows of fixed height, each kept when empty:

| row | height | content |
|---|---|---|
| `.ph-crumbs` | 1.5 rem | breadcrumb (`.adm-crumbs`), one line |
| `.ph-title` | 2.5 rem | icon circle, `h1` (ellipsis), pills, actions, one line |
| `.ph-sub` | 1.5 rem | the line below (`.page-sub`): count, description |
| `.ph-tabs` | 2.5 rem | tab bar (`.kit-tabs`), its bottom line drawn even without tabs |

The parts are projected by class, so a page writes its markup as before inside `<idp-page-head>`. The
object pane renders the head before the object arrives, with empty rows, so the content starts at the
same height on `/admin/users`, on alice's Attributes, and while alice is loading.

**Rejected: reserving the space per page with margins.** Each page would carry its own idea of the tab
row's height, and the first new page would get it wrong. One component makes it a property of the
layout.

The profile app needs nothing: its tab bar (My apps · Profile · Security) is on every page.

### 12. Small things

- The sidebar heading above Audit log is "Administration" (was "Activity"); Settings/Theming will go
  there later.
- The Users, Groups, Clients, Folders, Audit log, Search and Overview headlines carry their icon circle,
  as object pages already did.
- One control height, `--control-height` (2 rem), for inputs, selects, buttons, the pager and the boxes
  of the attribute form.

## Risks / Trade-offs

- **Folder children are still fetched whole.** A folder with 5 000 users still downloads 5 000 rows,
  only showing 25. → Follow-up: server-side paging on `/api/folders/{id}/children`.
- **A fixed one-line title row cuts long names.** A client with a 60-character display name and a user
  with three pills overflow. → The `h1` truncates with an ellipsis and keeps the full name as text; the
  breadcrumb and the Identity fields still show it whole.
- **No jump to page N.** → Search reaches any object directly (Decision 1).
- **"Created:" lives only on the page.** Leaving the create page forgets which objects were created in
  it. → The audit log records each creation.

## Migration Plan

None: frontend only, no stored state. The URL parameter `under` on the list pages is no longer read. An
old bookmark `/admin/users?under=…` shows the unfiltered list.

## Open Questions

None. The owner's hand check in the browser is the open task.
