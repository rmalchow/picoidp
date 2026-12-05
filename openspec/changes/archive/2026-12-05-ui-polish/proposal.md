## Why

Four owner tweaks (2026-12-05), UI only: the object actions' dialogs were not keyboard friendly and "/"
fired while a pop-up menu was open; the admin search sat off-centre in the top bar; the profile's My
apps looked unlike the admin Overview's My applications, which the owner prefers; a client's page
headline showed the generic kind icon even when the client has an app logo.

## What Changes

- **Focus in the actions' dialogs** (`admin/src/app/object-actions.ts`). Opening Disable, Enable,
  Approve or Move focuses the dialog's first field (Move's folder search) or else its confirming button;
  Delete's inline confirmation focuses "Confirm delete", its Cancel returns to the Delete item. Escape
  or Cancel closes and returns the focus to the opener, remembered as `document.activeElement` at open
  time: "Enable…" beside the state, "Approve…" in the User section, or, when the dialog was chosen from
  the ⋯ menu (whose item disappears), the ⋯ button. A click outside closes without moving the focus.
  A successful action closes the same way (review fix: the focused button went with the dialog, leaving
  the focus on the page); when the opener went with the action (Approve…, "Enable…"), the ⋯ button
  takes it.
- **"/" and pop-up menus** (kit `search-key.ts`). `isSearchKey` also stands down while any
  `[role="menu"]` exists. Every pop-up menu in both apps (⋯, the folder's "New", the user menu) carries
  that role and is rendered only while open, so no marker was added. This also applies in the profile
  app (its user menu), hence the profile wording.
- **Centred search** (kit `top-bar.ts`). From 60rem the bar is a grid `minmax(max-content,1fr)
  minmax(0,26rem) minmax(max-content,1fr)`: the outer columns are equal, so the middle sits at the bar's
  centre; 26rem is the search's existing maximum. The `max-content` minimum (review fix; it was 0) keeps
  a long user name from spilling over the search: such a name pushes the search off centre instead. Below 60rem the old flex layout returns
  (brand, search filling the space, menu). 60rem leaves the outer columns room for brand plus
  "Administration" and the user menu; at 48rem they would collide. Leading content and brand moved into
  a `.start` wrapper, the user menu into `.end`. The search's `margin-left`, which separated it from the
  brand in the flex layout, is dropped from 60rem (`live-search.ts`, same breakpoint) so it is not
  pushed off-centre. Profile has no middle content: brand left, menu right, as before.
- **Shared My applications** (kit `app-tiles.ts`, new `<idp-app-tiles>`). The Overview's card of tiles
  moved to the kit, styles self-contained (the card, head and tile looks copied from the admin's
  `.card.flush`, `.kit-section-head` and `.tile` values, so the Overview looks the same, and the profile,
  which has none of those global classes, the same as the Overview). Inputs: `heading`, `apps` (null
  while loading), `shortcut` (profile: "/" focuses the filter), `empty`; projected content shows
  messages (profile's load error). Each app keeps its data source. Headings kept: "My applications" in
  the admin, "My apps" in the profile, where it matches the tab and page title. The empty and no-match
  lines use `no-apps` / `no-match`, never `none` (app-logo's host class) or `empty` (admin global).
- **Client headline logo** (`object-pane.ts`). A client's headline shows `<idp-app-logo>` (2.5rem, the
  size of `.big-ico`) instead of the kind icon; the generic disc when it has none. The theming logo is
  not involved; the sign-in page is untouched.
- Docs: `docs/users/admin-app.md`, `applications.md`, `signing-in.md` (also corrected: the My apps logo
  is the client's logo, not the login theme's).
- Spec: `admin-ui` "Directory browser", "Permission-driven actions", "Search and object picking",
  "Overview"; `profile` "My applications".
