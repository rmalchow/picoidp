## Why

Two owner tweaks (2026-12-05): a long My apps list is tedious to scan, and the admin app's top-bar
search needs a mouse click before typing.

## What Changes

- **Application filter.** My apps (profile app, `/profile/apps`) and the admin Overview's "My
  applications" show a filter field in the section header (`kit-section-head`, right side) when the
  list holds more than 6 applications. It filters the already-loaded list in the browser: the typed
  text, ignoring case, anywhere in the name or the launch URL (so `jelly` and `media.example` both find
  `https://media.example.org/jellyfin`). No API call, no query parameter. Escape clears it. When nothing
  matches, "No applications match" stands in the tile area, one tile row high, so the page does not
  jump. Tiles, logos and API unchanged.
- **"/" shortcut.** A bare "/" (Shift allowed) focuses the page's search: in the admin app the top-bar
  search on every route, in the profile app the My apps filter when it is shown, otherwise nothing. It is
  ignored while focus is in an input, textarea, select or contenteditable, with Ctrl, Alt or Meta held,
  or while a dialog is open; otherwise it is not typed (`preventDefault`). Both fields show a small "/"
  key badge, hidden while the field has focus or text and on devices without hover (touch).
- Spec: `profile` "My applications", `admin-ui` "Search and object picking" and "Overview" modified.

## Decisions a reviewer would ask about

- **One kit file**, `frontend/projects/kit/src/search-key.ts`, exported from the kit's `index.ts`:
  `isSearchKey` (the guard), the `SearchKey` directive (`<input idpSearchKey>`, a `document:keydown`
  listener), `filterApps` + `APP_FILTER_ABOVE` (6), and the `AppFilter` field component. The two lists
  render different tiles (rows in the profile, cards in the admin), so only the field and the matching
  are shared; the tiles are untouched.
- **No slug.** `/api/me/applications` and the admin API's applications carry client id, name, launch
  URL and logo, no slug; matching on the client id (a UUID) would only produce noise, so name and URL only.
- **"Dialog open"** is `dialog[open]`, `[role=dialog]`, `[role=alertdialog]` or `[aria-modal=true]` in the
  document. Today the only one is the object actions' pop-up (`object-actions.ts`, `role="dialog"`).
- **"Opens, if collapsed"**: the admin top-bar search never collapses (it only shortens its placeholder
  below 30rem), so "/" only focuses it; focusing it re-shows the last matches as before.
- **Admin Overview filter has no "/"**: there the top-bar search is the target, as on every admin route.
- **Profile header**: "My apps" sits in a `kit-section-head` only while the filter is shown; with 6 or
  fewer applications the plain heading stays, so nothing changes there.
- **Key badge** hidden below 30rem in the top bar (where its placeholder shortens); while shown, the
  field keeps room for it so the placeholder never runs under it.
- **"No applications match"** is a `role="status"` line with its own class `no-match`: the kit's
  `idp-app-logo` puts `none` on itself without a logo, and the admin app has a global `.empty`.
- **Better target in the profile app?** None: the profile app has no other search; on Profile and
  Security "/" does nothing.
