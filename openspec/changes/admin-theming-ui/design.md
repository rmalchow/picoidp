## Context

### What A1 left for this change

`login-theming` (archived as `openspec/changes/archive/2026-12-04-login-theming/`) built the theme store,
the themed sign-in pages and the admin API. Its design.md says, in Decision 11: "It is the theme's
**own** values, `""` and `null` meaning 'inherits'. The merge is not part of the answer: A2's editor
shows 'Default: ACME' beside each field, from `GET /api/theme`, and computes the preview from both." and
"A2 shows the Settings page when the root folder's permissions hold `write`, and the client's Theming tab
read-only without `write` on the client." This change does exactly that, and nothing on the server.

### The API, as `backend/internal/web/admin_theme.go` implements it

Checked line by line against the handler file (not only against A1's design):

| Route | Permission (`themeTarget`) | Body | Answer |
|---|---|---|---|
| `GET /api/theme` | `read` on the root folder | – | 200 theme |
| `PATCH /api/theme` | `write` on the root folder | JSON | 200 theme |
| `PUT /api/theme/logo`, `…/background` | `write` on the root folder | the image bytes | 200 theme |
| `DELETE /api/theme/logo`, `…/background` | `write` on the root folder | – | 200 theme |
| `GET /api/clients/{id}/theme` | `read` on the client | – | 200 theme |
| `PATCH`, `PUT …/logo`, `PUT …/background`, `DELETE …` under `/api/clients/{id}/theme` | `write` on the client | as above | 200 theme |

The **theme** answer (`themeJSON`), the same for the default and for a client; here crm's in the dev seed:

```json
{
  "wordmark": "",
  "heading": "Sign in to Sales CRM",
  "message": "",
  "accent": "#c2410c",
  "logo": { "url": "/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40/logo?v=7c2e5b19d04a8f31", "content_type": "image/png" },
  "background": null,
  "updated_at": "2026-12-04T10:15:00Z"
}
```

- `""` (a text or the accent) and `null` (an image) mean "inherits". `updated_at` is `null` when nothing
  is stored.
- The image `url` is **host-relative** (`/theme/…`), and `?v=` carries the first 16 hex digits of the
  image's digest, so a new image is a new URL and the browser never shows a stale thumbnail. The
  `/theme/…` files are mounted on both hosts (`mountShared`, A1 Decision 13), so the thumbnails load
  whether the admin app runs at `https://www.idp.acmealias.org/admin/` or on an admin host of its own.
- **PATCH** decodes `wordmark`, `heading`, `message`, `accent` as `optional[string]`: an absent field is
  left alone, `""` makes it inherit, and `null` is refused with **400** `{"error": "bad_request",
  "message": "malformed or out of range", "field": "heading"}`. An unknown field is 400 too. A refused
  value is **422** naming the field; the server checks one field after the other and reports the first
  refusal only.
- The **accent refusal** is a 422 whose message carries the ratio, produced in
  `backend/internal/directory/theme.go`:
  `{"error": "invalid", "message": "white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed", "field": "accent"}`.
  There is no separate numeric field; the message is the place the ratio lives, and it is cut (never
  rounded up) to two decimals.
- **PUT** of an image checks, in order: permission (404/403), the declared `Content-Type` (`image/png`,
  `image/jpeg` or `image/webp`, else **415** `"the body must be image/png"` *without* a field), the size
  (more than 2 MiB: **413** `"the image must be at most 2 MiB"` with `field: "logo"` or
  `"background"`), then decoding (**422** naming the field: not an image, more than 8192 pixels a side
  or 12 582 912 in all, too large once re-encoded). The server **fits** the image itself (a logo into
  512×128, a background into 2560×1600) and re-encodes it; the client never needs to resize.
- **DELETE** answers 200 with the theme also when there was no image (a no-op, no audit event).
- Every write answers with the whole resulting theme.

So the API covers everything the UI needs. **No API gap** was found; the two places where the UI has to
know something the API does not say are covered by Decisions 2 and 10.

### The admin app today

- `app.routes.ts`: lazy routes per view; `/audit` is guarded by `wholeLog`, which sends a caller without
  `admin` on the root folder to the Overview.
- `sidebar.ts`: Overview, then "Directory" (Users, Groups, Clients, Folders), then, only when the shell
  passes `[audit]="true"`, the heading "Administration" and "Audit log". `sectionOf(url, kind)` decides
  which entry is highlighted.
- `rules.ts`: pure helpers. `can(obj, p)` reads the server's permission list ("the app never derives a
  permission itself"); `holdsWholeDirectory(roots)` is the rule for the audit log; `tabsOf(obj)` lists the
  sections an object offers (`attributes`, `access`, `audit`); `patchOf(loaded, current)` computes what a
  PATCH sends.
- `object-pane.ts`: `/objects/:id/:tab`, the page head with breadcrumb, title, tabs, and a `@switch` over
  the tab. A tab the object does not offer is redirected to `attributes`.
- `page-head.ts`: the fixed page head (breadcrumb, title, line below, tab bar; every row kept when
  empty). `audit-page.ts` is the model of a page outside the directory: breadcrumb "Administration ›
  Audit log", a plain icon, a one-line subtitle, no tabs.
- `attr-form.ts`: the attribute section. A head with the title and Edit (or Save and Cancel) at its
  right; groups of fields under small uppercase headings separated by a full-width rule; every field a
  label and a box of the same height in view and edit; toggles for editable booleans, status pills for
  states. It saves with `AdminApi.patch(id, body)` (`PATCH /api/objects/{id}`) and emits the
  `DirObject` the API answers.
- Global layout classes in `styles.scss`, usable by any component: `.kit-section`, `.kit-section-head`,
  `.adm-fields` (grid), `.split` (label column of 11rem, control beside it), `.adm-group` (group heading),
  `.adm-label`, `.adm-box` (the outlined value box, `.out` for a shown value), `.adm-text`, `.form-foot`.
- Shared parts: `Toggle` (kit), `Confirm` (inline "Remove? [Remove] [Cancel]"), `Notices` (toasts),
  `apiError` (kit; `{status, error, message, field}`).
- The profile app's avatar (`frontend/projects/profile/src/app/profile.ts`): a hidden
  `<input type="file" accept="image/png,image/jpeg,image/webp">` behind an "Choose a picture" button;
  picking a file uploads it at once; "Remove" deletes it; the error is shown above the row.
- The admin app's CSP (`backend/internal/spa/spa.go`) allows `style-src 'self' 'unsafe-inline'` and
  `img-src 'self' data: blob:`: style bindings for the accent and `/theme/…` images both work.

## Goals / Non-Goals

**Goals:**

- the default theme edited on a Settings page, shown only to root-folder writers;
- a client's theme edited on its Theming tab, each field inheriting or the client's own;
- images uploaded and removed at once, texts and accent through Edit/Save;
- the API's refusals shown at the field, the accent's with its contrast ratio;
- a preview of the merged result, following the form while it is edited;
- the Settings page and the client tabs ready for `sign-in-policy`'s "Sign-in" section and tab.

**Non-Goals:**

- any backend change;
- the "Sign-in" section and tab themselves (`sign-in-policy`), and showing settings fixed by
  configuration (`settings-provisioning`);
- a dark-mode preview, an interactive preview, or a preview of pages other than `/login`;
- theming the admin or profile app.

## Decisions

### 1. Files

| File | What it holds |
|---|---|
| `login-theme.ts` (new) | the theme types' helpers, no Angular: `BUILT_IN` (Decision 10), `applied(def, own)` (the merge), `sourceOf(field, def, own)` (`'own'`, `'default'`, `'built-in'`), `isHex(v)` |
| `theme-editor.ts` (new) | `<idp-theme-editor [client]="…" [editable]="…">`: the Theming section, one component for both pages; `client` is a `ClientObj` or `null` (the default) |
| `theme-preview.ts` (new) | `<idp-theme-preview [theme]="…">`: the static preview of a merged theme |
| `settings-page.ts` (new) | `/settings`: page head and the section stack |
| `admin-api.ts` | type `LoginTheme`, methods `theme(id)`, `patchTheme(id, body)`, `putThemeImage(id, which, file)`, `deleteThemeImage(id, which)`; `id` is a client's object id, or `null` for the default (`/api/theme`) |
| `rules.ts` | `writesRootFolder(roots)`; `Tab` gains `'theming'`; `tabsOf` offers it for clients |
| `app.routes.ts` | the `settings` route; one `rootGuard(rule)` that builds both `wholeLog` (`holdsWholeDirectory`) and `writesRoot` (`writesRootFolder`) from the session's roots |
| `sidebar.ts`, `app.ts` | the Settings entry and the "Administration" heading shown when either entry is |
| `object-pane.ts` | the Theming tab's label and its `@case`, guarded by `o.kind === 'client'` |
| `confirm.ts` | an optional input `name`, the trigger button's accessible name when it differs from its label ("Remove logo" for a button reading "Remove") |

The pure rules (merge, source, built-in values, who sees Settings) live outside components so that their
tests need no TestBed. The name `login-theme.ts` avoids a clash with the kit's `Theme`, which is the
app's light/dark colour scheme.

### 2. Who sees Settings: the root folder among the session's roots, with `write`

```ts
/** Whether a root is the root folder with write: the default theme (and later the sign-in policy) may be changed. */
export function writesRootFolder(roots: readonly Pick<DirObject, 'kind' | 'folder_id' | 'permissions'>[]): boolean {
  return roots.some((r) => r.kind === 'folder' && r.folder_id === null && can(r, 'write'));
}
```

This is `holdsWholeDirectory` with `write` instead of `admin`. It is exact, not a guess:

- `PATCH /api/theme` checks `write` on the root folder (`themeTarget` → `target(RootID)` → `need(set,
  Write)`).
- `write` can only come from an ACL entry whose target is the root folder itself: recursive entries pass
  permissions *down*, and nothing lies above the root folder. (Read-upwards gives `read` only.)
- `access.Roots` (`backend/internal/access/admin.go`) lists every entry's target that is not below
  another recursive entry's target; an entry on the root folder is below nothing, so the root folder is
  then a root, and the session lists it with the caller's **effective** permissions, `admin` expanded to
  all eight.

So `writesRootFolder(session.roots)` is true exactly when `PATCH /api/theme` would succeed. The sidebar
shows "Settings" then; a guard `writesRoot` on the route, made by the same `rootGuard(rule)` as
`wholeLog` (review nit: one small factory instead of two copies), sends anyone else to
the Overview (`/admin/settings` typed by `walter` shows the Overview, as `/admin/audit` does).

The "Administration" heading is shown when Audit log or Settings is: the shell passes both flags to the
sidebar (`[audit]`, `[settings]`). Order under the heading: Audit log, Settings, as the shaping sketch
drew it. `sectionOf` maps `settings` to the new section so the entry is highlighted on the page.

Rejected:

- **`GET /api/objects/{root}` to read the root folder's permissions.** An extra request on every app
  start, and the root folder's id would become a constant in the app. The session already carries it.
- **Probing `GET /api/theme`.** It needs only `read`, which every administrator holds on the root folder
  since read-upwards; it says nothing about `write`.
- **A `writable` flag in the theme answer.** A1 rejected it (Decision 11): it says again what the objects'
  permissions already say.

The session is loaded once per app start, as for the audit log: a caller who gains or loses `write` on
the root folder sees the change after a reload. An outdated Settings page fails safe: the server refuses
the save with 403 and the editor shows the refusal.

### 3. The Settings page: a stack of sections, no tabs

```
Administration › Settings
⚙ Settings
How the sign-in pages look for everyone. Clients can override it on their Theming tab.
──────────────────────────────────────────────── (empty tab row, the head keeps its height)
┌ Theming ──────────────────────────────────────── [Edit] ┐
│ …                                                       │
└─────────────────────────────────────────────────────────┘
```

- Page head exactly like `audit-page.ts`: breadcrumb "Administration › Settings", `cog` icon in a plain
  circle (`.big-ico.plain`), headline "Settings", one line below it, no tabs (the row is kept empty, as
  "Directory browser" requires of every page).
- Content: a `.kit-stack` of sections. Today only `<section class="kit-section"><idp-theme-editor
  [client]="null" [editable]="writes()" /></section>`, `writes` being `writesRootFolder(session.roots)`:
  the guard already holds it, but the page does not rely on the guard alone.
- **Ready for `sign-in-policy`.** That proposal's § 6 draws Settings as "Sign-in" (toggles with a
  "Clients may override" column) above "Theming". It will add a second `<section>` before this one and
  nothing else: each section has its own head with its own Edit/Save, so neither knows of the other. The
  subtitle is written for theming today ("How the sign-in pages look for everyone…"); `sign-in-policy`
  rewords it when it adds its section.

Rejected:

- **Tabs on Settings** (`/settings/theming`, `/settings/sign-in`). Two short sections read better on one
  page than behind two clicks, and the sign-in-policy sketch stacks them. Tabs would also need a second
  routing level for a page with nothing else.
- **"Settings" as a folder action** (on the root folder's page). The default theme belongs to the idp,
  not to the folder; the shaping proposal put it under Administration.

### 4. The client's Theming tab

- `Tab` becomes `'attributes' | 'access' | 'theming' | 'audit'`, and `tabsOf(obj)` inserts `theming`
  before `audit` for `kind === 'client'`:

  | Object | Tabs |
  |---|---|
  | client `crm`, caller with `acl` on it | Attributes · Access · Theming · Audit |
  | client `wiki`, caller with `read` only | Attributes · Theming · Audit |
  | user `alice` | Attributes · Access · Audit (unchanged) |

  `/admin/objects/{alice}/theming` is redirected to alice's Attributes by the existing rule ("a section
  path that the object does not offer SHALL lead to its Attributes").
- The tab is offered to every reader of the client, because `GET /api/clients/{id}/theme` needs only
  `read`. Without `write` on the client the editor is read-only: no Edit, no Upload, no Remove; the "Own"
  switches are shown disabled, still telling on from off (house rule for toggles).
- The `@case ('theming')` renders, inside `@if (o.kind === 'client')`, `<section class="kit-section">
  <idp-theme-editor [client]="$any(o)" [editable]="can(o, 'write')" /></section>`. The redirect effect
  already sends a non-client away from `/theming`; the `@if` makes sure the editor never renders for one
  even for the moment before that redirect lands (review fix).
- **Ready for `sign-in-policy`**, whose sketch adds "[Sign-in]" after "[Theming]": one more `Tab` value,
  one more `@case`, nothing in this change's code moves.

Rejected: **theming inside the client's Attributes tab.** The client editor already holds two sections
(Identity and protocol, Who may sign in) plus the secret; a third section with its own images and preview
would make it the longest page of the app, and its uploads that save at once would sit next to
attributes that wait for Save.

### 5. One theme editor for both pages, not `attr-form`

The editor is one component, `ThemeEditor`, with `client: ClientObj | null` (`null`: the default
theme) and `editable: boolean`. What `attr-form` would need to serve it, and why that is not done:

| Need | `attr-form` today | Would need |
|---|---|---|
| save target | `PATCH /api/objects/{id}`, emits `DirObject` | a pluggable save function and answer type |
| per-field "Own" switch (client) | none; every field is an API field | a form state that is no API field, mapped to `""` on save |
| "applies instead" display | none | a second value per field (the default's) and its source |
| multi-line text | none (`lines` is a list) | a `textarea` type |
| colour | none | a `color` type with a synced hex field |
| images | none | rows outside Edit/Save, with upload, confirm, busy state, errors per row |
| live preview | the draft is private | the draft exposed as output or signal |

Six of seven needs would exist for this one caller. `attr-form` is 438 lines used by every object page;
growing it by half to serve one section makes every other use harder to follow. A separate editor
reuses what is shared:

- the global classes for the parts of an attribute section (`.kit-section-head`, `.kit-form-actions`,
  `.adm-group`, `.adm-label`, `.adm-box`, `.adm-box.out`, `.kit-field-error`), so it *looks* like every
  attribute section: head with Edit or Save/Cancel at its right, groups under small headings with a
  full-width rule, every field a label and a box of the same height in view and edit;
- `patchOf` (only changed fields), `Toggle`, `Confirm`, `Notices`, `apiError`.

That reuse is not free: the rows of this editor have more cells than `.adm-fields`' two-column grid or
its `.split` row (label, control) offer, so the editor brings **its own row grid** (review fix; the first
draft claimed the reuse came "at no cost", which was wrong).

**Rows.** One field per row, in both scopes, so the default and a client look alike. Every row is one
grid of five cells, the same columns for every row of the section, so that boxes line up:

```
label 9rem │ switch (auto) │ value (1fr) │ tag (auto) │ actions (auto)
Wordmark   │ ( ○ Own )     │ ACME        │ Default    │
Logo       │               │ [thumbnail] │            │ [Upload] [Remove]
```

The switch cell exists only on a client (on Settings the grid has no switch column); the tag cell is
empty for an own value; the actions cell holds the image buttons. Below 40rem (the width at which
`.adm-fields` already stacks), a row stacks: the label on its own line, then switch, value and tag on
one line (the value taking the rest), then the actions, right-aligned.

Groups: **Texts and accent** (Wordmark, Heading, Message, Accent; review nit: one group instead of a
group "Accent" holding one field), **Images** (Logo, Background), **Preview**.

**View and edit.** Not editing, every box is an outlined value (`.adm-box.out`); editing swaps the boxes
of the texts and the accent for inputs of the same height. The message's box is four lines high in both
modes (`white-space: pre-line` when shown; a `textarea` of four rows when edited). A shown message longer
than four lines **scrolls** inside its box (`overflow-y: auto`), so all of it stays readable without the
row growing; clamping with a tooltip was the alternative and loses text on touch devices. Nothing moves.

**Save.** The body is `patchOf(loaded, current)` over the four fields, `""` for a field that inherits
(Decision 6), the accent trimmed and lower-cased first (review nit: `#C2410C` typed over a stored
`#c2410c` is no change, and the server stores lower case anyway). An empty patch just leaves edit mode, as `attr-form` does. The answer replaces the loaded
theme; the notice says "Saved the default theme." or "Saved the theme of crm." (the client's
`client_id`).

### 6. Inheriting, shown and chosen per field

A field's **source** is where its applied value comes from:

| Scope | Own value | Source | Box shows (view mode) |
|---|---|---|---|
| default | `ACME` | own | `ACME` |
| default | `""` | built-in | `PicoIDP`, tagged "Built-in" |
| crm | `""`, default `ACME` | default | `ACME`, tagged "Default" |
| crm | `""`, default `""` | built-in | `PicoIDP`, tagged "Built-in" |
| crm | `Sales` | own | `Sales` |

For the message the built-in value is none: the box reads "None", tagged "Built-in".

**Inherited values are shown at normal strength**, not faded or muted (review fix): a faded box reads as
a disabled control, which "Attribute display" keeps for disabled controls only, and the value *is* what
the sign-in page shows. The tag beside it, a neutral pill, says where it comes from; it is tied to its
field with `aria-describedby`, so a screen reader announces "ACME, Default".

**On the Settings page** there is no switch: the default has only the built-in look above it, and an
empty field is the way to ask for it. Editing, an empty input shows the built-in value as placeholder
(`PicoIDP`, `Sign in`).

**On a client** each text row and the accent row carry a toggle labelled "Own" (accessible name "Own
wordmark", "Own heading", …):

- **off**: the box shows the applied value with its source tag, also while editing (it is not an
  input); saving sends `""` if the field had an own value;
- **on**: the box is the client's own value; switching it on while editing fills the input with the
  client's own value as loaded if it had one, else with the value that applied until then (`ACME` for
  the wordmark; `#0b5cad` for the accent), so an administrator who wants "Sign in to Sales CRM" starts
  from "Sign in to ACME", and off-then-on within one edit loses nothing;
- an own field left empty is saved as `""`, so after the save its switch reads off: "empty" and
  "inherit" are one thing in the API, and the form does not pretend otherwise;
- not editing, the toggles are shown read-only.

Worked example, crm in the dev seed, the administrator switches the message on, types "CRM access is for
the sales team only.", switches the heading off, and saves:

```
PATCH /api/clients/{crm}/theme
{"heading": "", "message": "CRM access is for the sales team only."}
```

The answer has `heading: ""`; the heading row now shows `Sign in to ACME`, tagged "Default".

On a client the editor needs both themes; a failed `GET /api/theme` is a load failure of the section
like a failed client theme (Decision 11). It should not happen: every reader of a client holds `read` on
the root folder through read-upwards. (The first draft had a fallback showing "Default" without a value;
the review called it over-built, and it is dropped.)

Rejected:

- **Radio buttons "(•) Default ( ) Own"**, as the shaping sketch drew them. Two controls for one
  boolean, against the house rule that an editable boolean is a toggle ("Attribute display"); disabled
  radios in view mode also read worse than a disabled toggle.
- **Placeholders only** (an empty input whose placeholder is the default, no switch). Works for texts,
  but not for the accent (a colour input cannot be empty) nor for the policy settings `sign-in-policy`
  will add to the client's "Sign-in" tab (a boolean "require MFA" has no empty value). The switch is the
  one pattern that serves all of them: label, "Own" switch, value control.

### 7. The accent: a colour input and a hex field, checked by the server only

```
Accent   [■] [#c2410c        ]
```

- Both controls edit one value, the hex string. Their accessible names are "Accent colour" and
  "Accent hex". Picking in `<input type="color">` writes its
  lower-case `#rrggbb` into the hex field. Typing in the hex field updates the swatch whenever the text
  is a valid `#rrggbb`; while it is not (half typed, `#c40`, `orange`), the swatch keeps the last valid
  colour and the text is sent as typed, so the server's 422 explains it.
- An empty hex field means inherit (Settings: the built-in blue; a client with "Own" on: saved as `""`).
  The swatch then shows the colour that applies.
- View mode: a swatch and the hex in the box, tagged by source as in Decision 6.
- **No contrast check in the browser.** The server refuses an accent that white text cannot be read on,
  and its message carries the ratio, shown verbatim under the field. Duplicating WCAG's formula in
  TypeScript would give two implementations that can disagree right at 4.5 (A1 cuts the ratio, never
  rounds up, and its tests pin `#767676` at 4.54 and `#777777` at 4.47). The preview's button already
  shows white text on the chosen colour, so a poor choice is visible before saving.

Rejected: **the colour input alone.** It cannot be empty, and administrators usually paste a brand colour
as hex. **`maxlength`/pattern on the hex field**: the server's message is better than the browser's
generic one.

### 8. Images: upload and remove at once, outside Edit/Save

```
Logo         [ thumbnail 4rem high ]                     [⇧ Upload] [🗑 Remove]
Background   [ thumbnail 16:10     ]   Default           [⇧ Upload]
```

- **Immediate, like the avatar.** "Upload" is a `<label>` styled as a button over a hidden `<input
  type="file" accept="image/png,image/jpeg,image/webp">`; choosing a file sends `PUT …/logo` with the
  `File` as the body and `Content-Type: file.type`, at once, and resets the input (`value = ''`, as
  `profile.ts` does), so picking the same file again uploads again. "Remove" asks for confirmation
  (`Confirm`) with the generic question "Remove the logo?" (review nit: the consequence differs by scope
  and the tag already shows what applies afterwards) and sends `DELETE`. Accessible names: "Upload
  logo", "Remove logo", "Upload background", "Remove background"; `Confirm` gets an optional `name`
  input for that, since its text button has no `aria-label` today.
- **Independent of the texts' Edit/Save.** Both buttons are there for a caller who may write, whether
  or not the texts are being edited. **From an image answer the editor takes only `logo`, `background`
  and `updated_at`** into the loaded theme; from a PATCH answer it takes everything (review fix). Taking
  the whole image answer would also take texts another administrator saved meanwhile into "loaded",
  and the later save would then compare the draft with values the form never showed. The draft is kept:
  an upload during an edit of the heading does not lose the typed heading. A hint under the "Images"
  heading says so: "Uploading or removing an image saves it at once."
- **One write at a time per editor** (review fix): while an image operation runs, Save is disabled
  and all image buttons are; while a save runs, the image buttons are disabled. So two answers never race
  into the loaded theme. The server normalises one theme image at a time anyway (A1 Decision 9). The row
  says "Uploading…" while its upload runs.
- **The file is sent as chosen.** The server fits and re-encodes it. Unlike the avatar, which the
  profile app centre-crops to a square in a canvas first, a logo keeps its proportions and a background
  must not be cropped by the browser. Rejected: client-side downscaling (the server does it, keeping the
  JPEG/PNG choice A1 specified).
- **One check in the browser: the file type.** A file whose type is not `image/png`, `image/jpeg` or
  `image/webp` (a GIF chosen via "All files", or a file the browser gives no type) is not sent; the row
  says "Choose a PNG, JPEG or WebP image." Sent, it would get the 415 `the body must be image/png`,
  which misleads an administrator holding a JPEG. The size is not checked in the browser: the 413
  `the image must be at most 2 MiB` is precise, and the limit stays the server's.
- **Errors at the row.** Any refusal of an upload or removal is shown under that image's row, whatever
  field the answer names (the 415 names none); a 413 without a JSON body (cut off by a proxy) still
  reads "The image must be at most 2 MiB." The previous image stays shown.
- **Thumbnails.** The logo: at most 4rem high and 16rem wide, proportions kept, on the surface colour.
  The background: a 16:10 box 4rem high, `object-fit: cover`. Image rows have this one height in view
  and edit. On a client without an own image, the box shows the default's image at normal strength
  (Decision 6), tagged "Default"; without a default image either, "Built-in mark" (logo) or "None" (background), tagged
  "Built-in". `alt` texts: "Logo", "Background".
- **Notices:** "Uploaded the logo." / "Removed the background." (and the client's id on a client:
  "Uploaded crm's logo.").

Rejected: **staging the uploads until Save.** The API stores on `PUT`; staging would need a second save
path and `blob:` previews of unsent files, and the shaping proposal decided "uploads save immediately".
**A toggle "Own" for images**: switching it on without an image means nothing, and switching it off is
the removal, which needs a confirmation anyway.

### 9. The preview: an Angular rendering of `/login`, light scheme, following the draft

```
┌ ▭ Sign in · ACME ──────────────────────────────────┐   ← a tab strip: the title the page will have
│ [logo]            (or ■ ACME: mark and wordmark)    │   ← header, as layout.html
│                                                     │
│              ┌────────────────────────┐             │   ← background image behind, cover
│              │ Sign in to Sales CRM   │             │   ← heading
│              │ Use your company       │             │   ← message, line breaks kept
│              │ account.               │             │
│              │ ▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭▭   │             │   ← one field placeholder
│              │ [      Sign in       ] │             │   ← button: accent fill, white text
│              └────────────────────────┘             │
└─────────────────────────────────────────────────────┘
  Light colour scheme. In dark mode the background is darkened.
```

- `ThemePreview` takes one input, the **applied** theme (`applied(def, own)` with built-in values filled
  in), and draws it: no requests besides the images' URLs, no buttons or links (nothing in it is
  focusable), `role="img"` with the label "Preview of the sign-in page".
- The editor feeds it the **form's current values**: while editing, the draft; otherwise the loaded
  theme. Typing a heading changes the preview at once. A hex field that is not yet a valid colour leaves
  the preview on the last valid one.
- It mirrors `templates/layout.html` and the `/login` card: logo alone (with the wordmark only in the
  tab title), or the keyhole mark followed by the wordmark; the heading; the message with line breaks;
  a field and a full-width button in the accent with white text, as A1's themed pages always use.
- **Its CSS is its own**, about forty lines approximating `static/idp.css` at a smaller scale (a 16:10
  frame up to 36rem wide, shrinking with the section). It is a picture of the look, not a copy of the
  page; small differences in spacing are accepted.
- **Fixed light colours** (review fix), copied from `idp.css`'s light palette: page `#f6f7f9`, card
  `#ffffff`, border `#dde1e7`, text `#161a20`, muted text `#525b68`; the accent fills the button and the
  keyhole mark, with white on it. No `--color-*` token of the admin app is used: those follow the admin
  app's own light or dark mode, and a preview in the admin's dark palette would show a page that does
  not exist.
- **Light scheme only.** A themed accent is the same in dark mode (A1 Decision 7); the only difference
  is the scrim over the background. A caption under the preview says so.

Rejected:

- **An `<iframe>` of `/login?return=/oauth2/authorize?client_id=crm`.** The sign-in pages send
  `frame-ancestors 'none'`; a preview would need an exception that weakens their clickjacking
  protection, and it could only show saved values. The shaping proposal ruled it out.
- **Loading `/static/idp.css` into the admin app.** Its global selectors (`body.auth`, `.card`,
  `button`) would restyle the admin app itself; scoping it would mean rewriting it.
- **Two previews, light and dark.** Twice the space for a scrim.

### 10. Built-in values are constants in the app

```ts
/** The built-in look: backend/internal/web/theme.go builtinWordmark and builtinHeading, and idp.css's
 *  light --color-primary; what a field shows when no theme sets it. */
export const BUILT_IN = { wordmark: 'PicoIDP', heading: 'Sign in', message: '', accent: '#0b5cad' } as const;
```

The API answers the stored values only; the built-in look is what the server's templates write when a
field is empty everywhere. The app shows these values (as "Built-in" and in the preview), so it has to
know them. They are the product name the app already shows in its own header, the heading every
sign-in page had before theming, and `idp.css`'s light `--color-primary`. A unit test pins them.

Rejected: **a `built_in` object in the theme answer.** A new API surface for three constants that have
not changed since the first sign-in page.

### 11. Errors

- **Save (PATCH):** a 400 or 422 naming `wordmark`, `heading`, `message` or `accent` is shown under that
  field (`.kit-field-error`), the field gets `aria-invalid="true"`, the form stays in edit mode with the
  draft, and editing that field clears the message. Any other refusal (403 after a lost permission, 404
  for a client deleted meanwhile, a network error) is shown under the section head. Only the first refused field is reported, because the
  server stops at the first; fixing it and saving again reports the next, if any.
- **Images:** at the row (Decision 8).
- **Loading:** if a theme cannot be loaded (the default's or the client's, any status, 404 included),
  the section shows the error under its head and offers no Edit and no upload (review nit: no special
  case for 404).
- **Messages the app writes itself:** two, both for images: "Choose a PNG, JPEG or WebP image." (a
  file not sent) and "The image must be at most 2 MiB." (a 413 without a message). Every other refusal
  shows the admin API's message as it came.

### 12. Concurrent changes

Two administrators editing crm's theme: each save sends only the fields that administrator changed, so
one changing the heading and the other the accent both win. Both changing the same field: the later
save wins, as for every attribute in the app, and the audit log (`theme.update`, with old and new
values) shows both. No `If-Match`/ETag on the theme; the API has none, and adding it for this case
alone is not worth a backend change.

### 13. Another client in the same editor

Angular reuses the `ObjectPane` and its `ThemeEditor` when the route goes from `/objects/{crm}/theming`
to `/objects/{wiki}/theming` (a link in the audit list, the search). The editor therefore keys its
loading on the client's **id** (`null` for the default), in an `effect` over that id, as `ObjectPane`
does for the object (review fix):

- when the id changes, the edit, the draft, the field and section errors and the image errors are reset,
  and both themes are loaded again;
- every answer, of a load or of a write, is checked against the id it was asked for; an answer for an
  id that is no longer current is dropped (the `if (id !== this.id()) return;` of `ObjectPane.load`);
- a change of the same client's object (its attributes saved elsewhere on the page) keeps the id and
  therefore keeps the edit.

### 14. Prepared for later changes, nothing built for them

- `sign-in-policy`: Settings gets a section above Theming (Decision 3); clients get a "Sign-in" tab after
  Theming (Decision 4); its rows reuse the pattern label · "Own" switch · value control (Decision 6).
- `settings-provisioning` (values fixed by `IDP_SETTINGS_FILE` or `IDP_SETTING_*`): a provisioned field
  will need a lock mark where the switch or the input is, and no Edit for it. The row layout has that
  cell; nothing is built for it.
- `admin-api.ts` keeps the theme calls in four methods, so if `sign-in-policy` moves them under
  `/api/settings`, only those methods change.

## Implementation notes

Decided while implementing (2026-12-04, owner away); none changes a requirement.

- **One grid for the whole section, not one per group.** Decision 5 said "one set of columns for every
  row of a group"; with a grid per group, the image rows' wider actions column narrowed their value
  column, and the image boxes no longer lined up with the text boxes. The texts and the images now sit
  in one grid, their headings and the images' hint spanning all columns; the preview stays below it.
- **The Settings page's subtitle is generic:** "Settings that apply to the whole idp." The Theming
  section starts with its own line ("How the sign-in pages look for everyone. Each client can override
  any field on its Theming tab."; on a client: "How the sign-in pages look for crm. A field not switched
  to Own follows the default theme."), so the page head would otherwise say the same thing twice, and
  `sign-in-policy` needs no rewording when it adds its section (replaces Decision 3's subtitle).
- **The preview's tab strip** has a neutral grey square where a browser shows the favicon: the favicon
  is not themed, so the accent there would promise something the page does not do.
- **Below 40rem** the tag column stays beside the value (`auto`), so a tagged row and an untagged one
  keep the same value width; the label goes above, the actions below, right-aligned.
- **The message keeps its line breaks** through `white-space: pre-line` on the text itself, not on the
  box, so the template's own line breaks around it are not shown.
- **`rootGuard(rule)`** is exported from `app.routes.ts` so that its test runs it with a stubbed session.
- **Unit tests flush one macrotask** after `whenStable()` (`theme-editor.spec.ts`): the editor's loads
  and writes are plain promises that the test fixture does not track.
- **The archived proposal** (`docs/proposals/archive/login-theming/`) links back to
  `../../index.html`. The older `archive/idp-core/` links to `../index.html`, which does not exist; left
  as it is, outside this change.
- **API:** no gap; nothing in `backend/` changed.

## Rejected alternatives (summary)

- An `<iframe>` of `/login` as preview (Decision 9).
- Loading `idp.css` into the admin app (Decision 9).
- Extending `attr-form` for the theme (Decision 5).
- Radio buttons for Default/Own; placeholders as the only sign of inheritance (Decision 6).
- A browser-side contrast check; a colour input without hex; `maxlength` on texts (Decision 7, 11:
  `maxlength` counts UTF-16 units while the server counts characters, so it would refuse some valid
  wordmarks with emoji).
- Staging uploads; downscaling in the browser; a toggle for images (Decision 8).
- Tabs on Settings; Settings on the root folder's page; theming inside the client's Attributes
  (Decisions 3, 4).
- `GET /api/objects/{root}` or a theme probe to decide who sees Settings; a `writable` flag
  (Decision 2).
- A `built_in` object in the API (Decision 10); an ETag on the theme (Decision 12).

## Risks / Trade-offs

- **The preview is an approximation.** If `idp.css` changes its layout, the preview does not follow
  automatically. Accepted: it shows the theme's values in their places, which is what an administrator
  checks; the real page is one click away.
- **Built-in values copied into the app** (Decision 10) could drift from the templates. Accepted; they are
  three constants, pinned by a test, and changing the product name would touch the app's header anyway.
- **Settings visibility follows the session loaded at app start** (Decision 2). Stale for one session at
  most; the server refuses what the caller may no longer do.
- **Images save at once while texts wait for Save.** Two rhythms in one section; the Images group says so
  in its hint, as the shaping proposal decided.

## Migration Plan

None: a frontend change in the binary's embedded build. Rollback is the previous image.

## Open Questions

None. Everything the owner left open is decided above and listed in the report of this change; the owner
may revisit any of it at the hand check.
