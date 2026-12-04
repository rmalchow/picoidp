## Why

This change is written **after the fact**. On 2026-12-04 the owner hand-checked the admin app again and
asked for a round of corrections, which were implemented, tested and committed on `main` straight away:

| Commit    | What it did                                                                                   |
|-----------|-----------------------------------------------------------------------------------------------|
| `9319e06` | a folder's Children end in a "New ▾" menu; create pages in one section; Delete confirmed inline |
| `b33b519` | the picker's "Browse" tree floats over the page                                                |
| `615b86d` | a create page creates one object and then opens its page; a client may have no redirect URI    |
| `a02dc91` | the Settings page shows its two editors as tabs, Sign-in and Theming                           |
| `402629b` | Sign-in settings: the override column follows the values (pure layout)                         |

The specs `openspec/specs/admin-ui/spec.md` and `openspec/specs/oidc/spec.md` still describe the app as it
was before: a create page taking "one row per new object", a folder ending in four "New …" buttons, a
Delete dialog, a Settings page stacking its sections, and a client store that refuses `authorization_code`
without a redirect URI. This change brings the spec text in line with the code. Nothing in it is a plan;
`tasks.md` lists what was done.

What the owner found, in the order it came up:

- **The folder's add row was four buttons.** A folder page (`/admin/objects/{id}/attributes` of a
  folder) lists its children and, for a caller holding `create` on the folder, ended in four buttons:
  "New folder", "New user", "New group", "New client". On a narrow window they wrapped onto two lines and
  read like actions on the folder itself. They are now one button "New ▾" opening a small menu (the same
  pop-up menu the object header's "⋯" uses) with Folder, User, Group and Client, each leading to the
  create page of its kind with this folder already filled in, e.g. `/admin/users/new?folder={staff}`.
- **The create page tried to do too much.** It took "one row per new object": a table where every row
  was a new user (or group, client, folder) with every field the API accepts at creation, and one Create
  button that created the filled rows in turn, removed the created ones and named them as chips (an
  *entity chip* is the small icon-plus-name badge the app uses for any directory object). In practice an
  administrator creates one object and then wants to *work on it*: give it members, grant access, set its
  redirect URIs. The table also forced the client's whole configuration (redirect URIs, grant types,
  lifetimes) into a row. The owner asked for: one object, only what it cannot exist without, then its page.
- **Typing a user was repetitive.** For `dave.miller@acmealias.org` an administrator typed the username
  `dave.miller`, the display name `dave.miller`, the given name `dave` and the family name `miller`. The
  page now fills these from the email while they have not been typed into.
- **Deleting needed a dialog on top of a menu.** "Delete…" in the object header's "⋯" menu opened a
  second floating box with the question and the buttons. The confirmation now happens inside the menu:
  Delete turns into the consequence line plus "Confirm delete" and "Cancel".
- **"Browse" pushed the form down.** The picker (the search field used to choose a second object, here
  a folder) has a "Browse" button that shows the folder tree. On the create page the tree opened in the
  flow of the page and pushed the fields below it down. It now floats over the page like the picker's
  results do.
- **Settings was a long page.** `/admin/settings` stacked the default sign-in policy editor above the
  default theme editor, with the theme preview making it very tall. A client's page already shows the
  same two editors as tabs (`/admin/objects/{crm}/sign-in`, `/admin/objects/{crm}/theming`); Settings now
  does the same: `/admin/settings/sign-in` and `/admin/settings/theming`.
- **A client could not be created without its URLs.** The directory refused a client allowed
  `authorization_code` (every new client from the create page is) without a redirect URI. With the create
  page asking only for client id, display name and confidentiality, that rule made every creation fail.
  The rule is dropped: such a client exists, but cannot complete an authorization until a redirect URI is
  registered, because `/oauth2/authorize` only accepts a `redirect_uri` that matches a registered one.

## What Changes

- **admin-ui, Object editing**: the create page creates one object (folder first, then only the fields
  the object is created with, disabled until a folder is picked; user fields guessed from the email),
  then opens the new object's page, or names an unreadable one in a notice and shows its list. Replaces
  the rows and the "Several at once" scenario.
- **admin-ui, Directory browser**: a folder's Children end in a "New" menu listing the kinds.
- **admin-ui, Permission-driven actions**: deleting an object is confirmed inline in its actions menu,
  with the consequence; the menu's other actions keep their dialog.
- **admin-ui, Client editor**: a secret returned on creation is shown on the create page until the
  administrator continues to the client's page.
- **admin-ui, Search and object picking**: the folder tree opened by "Browse" floats over the page,
  except where the picker opens with the tree already shown (the Move dialog, the sign-up folder).
- **admin-ui, Settings page**: tabs Sign-in and Theming under `/admin/settings/{tab}`; `/admin/settings`
  opens Sign-in.
- **oidc, Client settings**: `authorization_code` no longer requires a redirect URI.

Pure layout (column alignment in the sign-in settings, spacing under the theme Images note, the create
page's single section) needs no spec text.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`: Directory browser, Permission-driven actions, Object editing, Client editor, Search and
  object picking, Settings page.
- `oidc`: Client settings.

## Impact

- Code: none; already on `main` (`frontend/projects/admin/src/app/create-page.ts`, `folder-attrs.ts`,
  `object-actions.ts`, `picker.ts`, `settings-page.ts`, `app.routes.ts`;
  `backend/internal/directory/clients.go`).
- API: no new endpoint or field. `POST /api/folders/{id}/clients` (and `PATCH` on a client) now accept a
  client allowed `authorization_code` with an empty `redirect_uris`.
- Security: unchanged. A client without redirect URIs fails at the first step of `/oauth2/authorize`
  with an error page, never a redirect, exactly as an unregistered `redirect_uri` does today.
