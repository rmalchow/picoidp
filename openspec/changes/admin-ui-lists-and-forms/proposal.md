## Why

This change is written **after the fact**. The owner hand-checked the admin app that `admin-ux`
(archived 2026-12-03) produced, and asked for corrections one at a time. Each one was implemented and
tested straight away in the working tree (branch `feat/passkey-levels`, merged into `main` at `9f2a9eb`, the
work still uncommitted). This change records that work so that `openspec/specs/admin-ui` describes the app
as it now is. Nothing in it is a plan; `tasks.md` lists what was done, and the one open task is the owner's
look at it in a browser.

What the owner found, in the order it came up:

- **Lists had no shape for "many".** The Users, Groups and Clients lists had a "Load more" button that
  appended pages to an ever-longer list. A folder's children came as one unpaged block, and the audit log
  also grew by "Load more". With the dev seed (25 people, about 60 audit events per run) that is still
  readable; with a few thousand users it would not be. The owner asked for one pager layout, the same in
  every list header, with an exact order:
  `[filters] … [page size] [‹] [prev number] [current] [next number] [›]`.
- **The "in folder" filter on the lists** duplicated what a folder page already shows, and it needed a
  folder picker inside a list toolbar. The owner asked for it to be removed.
- **Folder pages carried the folder tree** that `admin-ux` had kept from the first app. The tree pushed
  the folder's own content to the right and showed nothing the Folders list and the breadcrumbs did not
  already show. The owner asked for folders to be a list section like the others, with a folder page
  showing its name and a flat, paged **Children** block.
- **Creating objects** happened in a form above the list (the "inline create form"). It took one object
  at a time and pushed the list down. The owner asked for a separate **create page** per kind, reached by
  a "New user" / "New group" / … button in the list's headline, where several objects can be typed in as
  rows and created in one go.
- **Adding things to a list** (members, memberships, a client's "Who may sign in", an ACL grant) used a
  box above the table. The owner asked for an **add row**: the last row of the table itself, with Cancel
  resetting it and the buttons at the bottom right.
- **Pickers.** A picker is the search field used to choose a second object for an operation (the user to
  add as a member, the folder to create in). It searched only after typing, pushed the page down with its
  results, and stayed open when one clicked elsewhere. The owner asked for results that open on focus,
  float over the page, close on a click outside, and show the already picked objects as chips *above* the
  field.
- **Booleans** (Enabled, Confidential) were checkboxes in edit mode and the words "yes"/"no" in view mode.
  The owner asked for toggles, read-only in view mode, and then made two corrections:
  - A toggle only where the form can change the value. A user's Active is computed from Enabled and the
    expiry date, and a client's confidentiality is fixed at creation. Both are now coloured status pills:
    - Active is "Active" (green) or "Inactive" (red), with the reason "Disabled" or "Expired 2027-03-31"
      as a tooltip;
    - the client's type is "Confidential" or "Public".
  - A toggle in view mode looks plainly disabled: greyed track and knob, a not-allowed cursor. Before,
    it was dimmed to 85 %, which read as "on but faint". Off and on stay distinguishable: a disabled "on"
    keeps a muted primary track and the knob on the right.
- **Disabled controls looked enabled.** A disabled select (the groups format while groups are not sent)
  or date input (the audit days under a preset) differed from an enabled one only slightly. The owner:
  "text and outline should be more faded". The kit now has one disabled look for inputs, selects,
  textareas and buttons, in `frontend/projects/kit/src/styles/_forms.scss`:
  - faded text that stays legible, with the select's arrow fading along;
  - a border close to the card background;
  - a light tint;
  - the not-allowed cursor.

  It is set apart both from enabled controls and from the faint outlines of read-only values, which keep
  full-strength text.
- **View and edit looked different.** Pressing "Edit" moved every field because inputs and text have
  different heights. The owner asked for one layout in both modes, with read-only values in faint outlines,
  and for the user page to group its fields under **Identity** and **Account**.
- **Second factor** was a line among the attributes. The owner asked for a "2FA" badge beside the
  user's name and a Second factor section of its own.
- **Client page:** the redirect URI lists were textareas, one URI per line. The owner asked for one row
  per URI with the label on the left, and for headings **Identity**, **URLs**, **Protocol** and **Lifetimes**.
- **Access:** the Outgoing view had a "Direct / All" switch. It answers "what may this user do?", and
  that answer is wrong without the entries held through groups and folders. The owner asked for the switch
  to be removed so the view always shows everything. Hovering a row also made it jump, because the revoke
  buttons appeared and took space.
- **Audit log:** there was no time filter. The detail chevron sat at the end of the row, and opening a row
  shifted its columns.
- **The start of the page moved.** An object page has tabs (Attributes · Access · Audit), a list page has
  none, and while an object loads its page has no head at all. Going from Users to alice therefore moved
  her content down by the height of the tabs, and once more when she arrived. The owner asked to always
  reserve the room for the tab row, so the content always starts at the same height.
- **Small things:**
  - the sidebar heading "Activity" above Audit log is now "Administration";
  - list pages and the audit and search pages have a headline icon, as object pages already did;
  - all controls share one height.

A few words used throughout:

- **Cursor paging.** The admin API does not answer "page 3". It answers one page plus `next`, the id of
  the page's last entry, and the client asks for the following page with `after=<next>`. The audit log
  does the same with `before=<event id>`. The API also returns `total`, the number of all matching
  entries, except for the audit log.
- **Numbered pages on a cursor.** The app keeps the cursor of each page it has visited. Page 1 has no
  cursor, page 2 has page 1's `next`, page 3 has page 2's `next`. "Previous" re-asks with the stored cursor
  of the page before. "Next" exists exactly when the current page returned a non-null `next`.
- **Add row.** The last row of a table, shaped like the rows above it. It is used to add one more entry:
  pick an object, fill in the expiry or permissions, then Cancel or Add.
- **Status pill.** The small rounded coloured label the app already uses for "Disabled" in lists and for
  "2FA" on a user's page (`.pill` in `frontend/projects/admin/src/styles.scss`, tones `ok`, `bad`, `warn`,
  `info` and neutral).

## What Changes

- **admin-ui, new requirement "Paged lists".** Every list that grows with the directory is shown one page
  at a time through one pager:
  - the page size offers 10, 25, 50 or 100 (25 by default), as numbers alone;
  - previous, the previous page's number, the current page's number, the next page's number, next;
  - a control with no page to go to is disabled, and its number's place stays empty but keeps its width
    (two digits), so nothing moves.

  A client's principals and the Access entries are the deviation: the admin API returns them whole
  (follow-up below).
- **admin-ui, new requirement "Attribute display".**
  - The same layout is used in view and edit.
  - A toggle in view mode is shown as disabled, its value still readable.
  - A disabled control is shown faded in text and outline, apart from enabled controls and from
    read-only values.
  - A boolean the form can change is a toggle, read-only in view. A state the form never changes (a
    user's Active, a client's confidential/public type) is a status pill in both modes.
  - A list of values is shown one row per value, with an add row while editing.
  - The user page is grouped under Identity and Account, and has the 2FA mark and a Second factor section.
- **admin-ui, modified requirements:**
  - **Directory browser:**
    - no tree on folder pages;
    - a folder's Attributes list its children in one paged block, ending with links to the create pages;
    - the "Administration" heading;
    - headline icons;
    - a page head of fixed height on every page, with the tab bar's row reserved even without tabs, so
      the content area starts at the same position everywhere.
  - **Object editing:** the create page replaces the inline create form.
  - **Client editor:**
    - the four headings;
    - "Who may sign in" ends with an add row;
    - the secret on creation is shown on the create page.
  - **Search and object picking:**
    - results open on focus, float, and close on a click outside;
    - picked objects are shown above the field.
  - **Audit log in the app:**
    - numbered pages;
    - the time range;
    - the detail control first, and opening a row does not move its columns.
  - **Object lists:**
    - Folders joins the list sections;
    - the "in folder" filter is gone;
    - the "New …" button sits in the headline.
  - **Overview:** one scenario no longer refers to the folder tree.
  - **Members and memberships:** pages, the add row, picked groups shown above the field, Cancel resets.
  - **Access section:**
    - the Outgoing view always includes entries held through groups and folders;
    - the grant form is the last row;
    - hovering does not move rows.
- **No API change.** The audit time filter's backend parameters are the separate change
  `audit-time-range`. Turning the client's groups claim into a toggle is the separate change
  `client-groups-claim-toggle`, which builds on this change's client editor text.

## Out of scope (follow-ups)

These were found while doing the work. Each needs an API or spec change of its own and none is done here:

- **Server-side paging** for:
  - `GET /api/folders/{id}/children`. The app pages it in the browser for now: it fetches the whole
    listing and cuts pages from it. A proposal would be `?after=&limit=` in the shape of the other
    listings.
  - The ACL listings (`/api/objects/{id}/acl`, `/api/principals/{id}/acl`).
  - The profile app's `/api/me/sessions` and `/api/me/applications`.
- **An endpoint listing a user's second factors** (for example `GET /api/users/{id}/second-factors`).
  The admin API exposes only the boolean `second_factor`, so the Second factor section cannot say
  "authenticator app" or "2 passkeys".
- **Settings/Theming** in the sidebar's Administration group. The owner asked to leave it out for now.
- **Deprecating `under`** on `GET /api/search`. With the "in folder" filter gone, the app no longer sends
  it. The same goes for **the `scope=direct` default** of `GET /api/principals/{id}/acl`: the app now
  always sends `scope=all`. Both API features stay specified and tested until a change removes them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`:
  - ADDED: Paged lists, Attribute display;
  - MODIFIED: Directory browser, Object editing, Client editor, Search and object picking, Audit log in
    the app, Object lists, Overview, Members and memberships, Access section.

## Impact

- **Frontend only**, `frontend/projects/admin/src/app/`:
  - new:
    - `pager.ts`, `paging.ts`;
    - `create-page.ts`;
    - `dismiss.ts`, the outside-click directive;
    - `page-head.ts`, the shared page head;
    - specs for these and for `attr-form`, `folder-attrs`, `relations` and `picker`.
  - deleted: `create.ts`, `folder-tree.ts` and its spec;
  - reworked:
    - `attr-form.ts`, `fields.ts`;
    - `object-list.ts`, `folder-attrs.ts`, `relations.ts`, `picker.ts`, `audit-list.ts`;
    - `access.ts`, `grant-row.ts`, `client-editor.ts`, `user-attrs.ts`, `object-pane.ts`, `sidebar.ts`;
    - `styles.scss`.
  - Kit:
    - `toggle.ts` (`readonly` with the plain disabled look, `label`);
    - `_tokens.scss` and `_forms.scss`: `--color-disabled-text`, `--color-disabled-border`,
      `--color-disabled-bg` and one disabled rule for inputs, selects, textareas and buttons;
    - the `chevron-left` icon;
    - `:where(select)` sizing.
- **Profile app:** unchanged. Its tabs (My apps · Profile · Security) are on every page already, so its
  content already starts at one height.
- **No new dependency, table, setting or endpoint.**
- **Order:**
  - independent of `passkey-levels` (it touches `oidc` and `authentication`, not `admin-ui`);
  - `audit-time-range` is needed by this change's time range at run time;
  - `client-groups-claim-toggle` modifies "Client editor" again and is archived after this change.
