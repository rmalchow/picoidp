## Why

The owner looked at a client's **Theming** tab (the panel in the admin app where an administrator sets how
the sign-in pages look for one OIDC client, here `dev-rp`) and said: *"the 'Own' label is a bit odd
here"*. Today each row of that panel reads, left to right:

```
Wordmark   [toggle] Own   [ ACME                                 ]   (Default)
Heading    [toggle] Own   [ Sign in to ACME                      ]   (Default)
Message    [toggle] Own   [ Use your company account.            ]   (Default)
Accent     [toggle] Own   [ ■ #216963                            ]   (Default)
```

- The **toggle labelled "Own"** decides whether the client has its own value for the field (switched on)
  or *inherits* it (switched off). "Inherit" here means: the field is empty in the client's theme, so
  the sign-in page takes the value of the **default theme** (the one theme every client starts from,
  edited under Settings › Theming), and where that is empty too, the **built-in look** (the idp's own
  wordmark `PicoIDP`, heading `Sign in`, accent `#0b5cad`).
- The **"Default" chip** on the right says where the value shown comes from when the toggle is off.
- The value box shows the inherited value *as if it were the client's own text*, in full contrast; only
  the chip tells you it is not.

Three controls (toggle, box, chip) for one fact ("does this client set this field?") is two too many, and
the word "Own" is jargon. The common UI idiom for "this field falls back to something" is an empty input
whose placeholder shows the fallback: type to override, empty it to fall back.

Two more requests came with it:

1. **The default theme cannot stop clients from overriding a field.** The Sign-in panel (the default
   sign-in policy under Settings › Sign-in) already has a column **"Clients may override"**: a toggle per
   row that decides whether a client's own value for that field counts. Theming has no such column: every
   client may override every theming field, always. An organisation that wants one logo on every sign-in
   page cannot enforce it.
2. **Images save outside Edit/Save.** In the Theming panel the texts and the accent are changed through
   the section's **Edit → Save / Cancel**, but the logo and the background have their own **Upload** and
   **Remove** buttons, always visible, and each click writes at once ("Uploading or removing an image
   saves it at once."). Cancel does not undo an upload. And the Upload/Remove buttons sit in a column of
   their own to the right of the image box, which on the default page would collide with a "Clients may
   override" column.

## What Changes

- **No "Own" toggle, no "Default" chip.** A client's field that follows the default is an **empty
  input** whose **placeholder** (the muted grey text an empty input shows) is the value that applies
  instead: the default's, else the built-in one. Typing a value, or picking an accent, makes it the
  client's own. An overridden field shows a small **reset** icon button (↺, "Use the default") right of
  the field; clicking it empties the field, which then follows the default again. The accent's swatch,
  when the accent follows the default, shows the default's colour muted inside a dashed outline. The
  intro line becomes: *"How the sign-in pages look for dev-rp. Empty fields follow the default theme."*
- **Read mode keeps the layout.** Outside editing, the same inputs are shown read-only in the same places
  (own values in normal text, followed values as the muted placeholder), so clicking Edit moves nothing,
  as on the Sign-in panel. The text inputs are read-only rather than disabled, which would grey an own
  value to the placeholder's colour (design Decision 7); toggles, swatches and locked rows are disabled.
- **"Clients may override" on the default theme.** The default's Theming panel gets the Sign-in panel's
  column: one header row with "Clients may override" over a column of toggles, one per field (wordmark,
  heading, message, accent, logo, background), disabled outside editing, enabled during it, saved with
  the section. All six start switched on: nothing changes for existing installations.
- **Locked fields on a client.** A field the default does not let clients override is shown on the
  client's panel disabled, with the **lock icon** right of it, as the Sign-in panel shows a locked row.
  The server **refuses** to set a client's value for a locked field (409, as it does for a locked sign-in
  policy field), accepts emptying it, and **ignores** a value kept from before the lock when rendering a
  sign-in page. The client panel names such a kept value ("dev-rp's own heading *…* has no effect") and
  offers to clear it.
- **Images under Edit/Save.** Upload and remove are offered only while editing; a picked image is shown
  at once (thumbnail and preview) but sent only on **Save**; **Cancel** discards it. A file the browser
  can already tell is refused (not PNG/JPEG/WebP, over 2 MiB) is refused at pick. Save sends up to three
  requests (each image, then the texts); one refused stops the rest, and what was stored before it stays
  stored. The image row's box is exactly as wide as the text inputs above it, with Upload (and, on the
  default, Remove; a client removes its own image with the reset button) inside the box, so the "Clients
  may override" column (default) or the reset/lock column (client) stays one aligned column for all six
  rows.
- **Backend.** A new settings column `theme_locked` (migration `00022` in all three dialects) holds the
  theming fields clients may *not* override. The theme API gains `overridable` on the default (read and
  `PATCH`), and `locked` plus the default theme's values (`default`) on a client's answer, so that a
  client's panel needs one request and works for an administrator without `read` on the root folder.
- **Configuration.** The settings file gains `default.theme_overridable` (a list of theming field names)
  and the variable `IDP_SETTING_THEME_OVERRIDABLE`; the existing `overridable` key stays the policy's.
  Naming a theming field in `overridable` now points to `theme_overridable` instead of saying theming
  fields are always overridable.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `theming`: "Themes" gains the default's list of fields clients may override; "Theme of a page" merges a
  client's field only where the default lets clients override it; "Theme changes audited" records the
  list's changes.
- `admin-api`: "Theme administration" (the `overridable` list on the default, `locked` and `default` on a
  client, 409 for a locked field or image).
- `admin-ui`: "Theme editing" (empty-follows-default inputs, reset button, override column, lock, images
  under Edit/Save, read mode = edit layout), "Theme preview" (locks and staged images).
- `platform`: "Settings configuration" (`theme_overridable`, `IDP_SETTING_THEME_OVERRIDABLE`, the
  start-time check of client fields under a configured theming lock).

## Impact

- **Backend:** `backend/internal/directory/theme.go` (`Theme.Locked`, the theming lock list),
  `directory/settings.go` (`settingsCols`, `UpdateTheme` takes the list, refuses locked client values;
  `SetThemeImage` refuses a locked image), `directory/configured.go` (overlay and `themeConfigured` for
  the list), `backend/internal/web/admin_theme.go` (answers and `PATCH`), `web/theme.go` (`merge` skips
  locked client fields), `backend/internal/config/settings.go` (`theme_overridable`, the variable, the
  start-time lock check). Migrations `backend/migrations/{sqlite,postgres,mysql}/00022_theme_locked.sql`.
- **Frontend:** `frontend/projects/admin/src/app/theme-editor.ts` (rewritten template: placeholder rows,
  reset and lock column, override column, staged images), `login-theme.ts` (`applied` honours locks),
  `theme-preview.ts` (staged images), `admin-api.ts` (`LoginTheme` gains `overridable`, `locked`,
  `default`; `patchTheme` takes `overridable`).
- **Docs:** `docs/users/theming.md`, `docs/users/admin-app.md`, `docs/admin/preconfigured-settings.md`,
  `docs/admin/configuration.md`.
- **No new endpoint, no new dependency.** One new column. The image endpoints stay as they are; the admin
  app calls them on Save instead of on pick.
- **Compatibility:** existing databases and settings files behave exactly as before (every theming field
  overridable). A settings file that names a theming field in `overridable` was refused at start before
  and still is, with a message that now names `theme_overridable`.
