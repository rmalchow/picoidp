# topbar-style-restore

## Why

The login-theme cut (`login-theme-cut`, archived 2026-12-16) removed seven theme fields: heading, message, font,
corners, shadow, top bar style and logo plate. The owner decided to cut the theme down to four kept things (wordmark,
accent, logo, background), and the cut did that. But the top bar **style** was removed as a side effect of that
decision, and the owner never asked for it. Its reading was: "the top bar is always the normal look; its colour
comes from the accent". The owner has now confirmed the scope: the top bar style comes back, with its three choices.

Terms used below:

- **Top bar**: the strip across the top of every page. The logo or the built-in mark is on its left, the account menu
  on its right. It is drawn on the sign-in pages (`backend/internal/web/templates/layout.html`) and in the profile and
  admin apps (`shared-ui/angular/top-bar.ts`).
- **Top bar style**: one of three values of the theme's `topbar` field. `follow` (the default) draws the bar white in
  the light colour scheme and dark grey in the dark one, as the apps and the sign-in pages always did before the cut.
  `dark` draws it dark in both schemes, with light text. `accent` fills it with the theme's accent colour, with white or
  black text, whichever reaches 4.5 : 1 on that colour.
- **Theme row**: one row of the `settings` table holds one theme. The default theme has the all-zero id
  `00000000-0000-0000-0000-000000000000`, a client's theme has its client's id (for example `crm`). An empty column
  means "inherit", so a client's row only needs the columns it changes.
- **Override lock** (`theme_locked`): the list of theme fields a client's theme may NOT change, stored space-separated.
  The default's lock decides what clients see.
- **Logo plate**: a light rectangle behind a logo. It was the other field of the cut that touched the bar. It stays cut
  (see "Not restored" below).

## What Changes

### Worked example: the `topbar` column in the theme row

Take the example installation `ACME Git`, with a default theme and a client `crm`. The stored rows after `00017`
(the topbar-style change) and after the cut as it stood before this change look like this. Only the columns that
matter here are shown.

| row | column | after `00017`, before the cut | after the cut (as it stood) | after this change |
|---|---|---|---|---|
| default | `wordmark` | `ACME Git` | `ACME Git` | `ACME Git` |
| default | `accent` | `#c2410c` | `#c2410c` | `#c2410c` |
| default | `topbar` | `accent` | dropped | `accent` |
| default | `theme_locked` | `heading message font corners shadow topbar logo_plate` | `` | `topbar` |
| crm | `topbar` | `dark` | dropped | `dark` |
| crm | `accent` | `` | `` | `` |

Reading the rows as the sign-in page of `crm` draws them after this change:

- `crm`'s row says `topbar = dark`, so `crm`'s sign-in bar is dark in both colour schemes.
- The default's `theme_locked` is `topbar`, so a client may NOT change the top bar style. A client's `topbar` is kept
  and not applied, and `crm` falls back to the default's `accent` bar. That is the lock rule of the theming capability.
- When the default's lock is emptied, `crm`'s `dark` applies again: the stored value was never lost.

Before this change the cut dropped `topbar` and removed `topbar` from `theme_locked`, so the `dark` above would be gone
and the lock would have had no name to hold. Those are the two things this change reverses.

### Restored

- Migration `00018_theme_cut` (sqlite, postgres, mysql, kept in step) no longer drops `topbar`. It still drops
  `heading`, `message`, `font`, `corners`, `shadow` and `logo_plate`. Its lock rewrite removes only the names of those
  six, so `topbar` in `theme_locked` stays. The row-deletion rule now also requires `topbar = ''`, so a row whose only
  content is a top bar style is kept. `00017` is untouched.
- The model and the write path: `directory.Theme.Topbar`, `ThemePatch.Topbar`, `TopbarValues` (`follow`, `dark`,
  `accent`), `ThemeFields` (now `wordmark, accent, topbar, logo, background`), the settings key `topbar`
  (`IDP_SETTING_TOPBAR` through the generic settings path), `ConfiguredFields`.
- The API: `GET`/`PATCH` of the default theme and of a client's theme carry `topbar`; `brand` in `GET /api/me` and
  `GET /api/session` carries it so the apps draw their bar in the style.
- The sign-in pages: the header's class `bar-follow`, `bar-dark` or `bar-accent`. The CSS classes and tokens
  (`--color-topbar-bg`, `.bar-dark`, `.bar-accent`) are back in `backend/internal/web/static/idp.css` and in the shared
  copy `shared-ui/styles/`.
- The apps: `shared-ui/angular/top-bar.ts` takes the style from `brand.topbar`; `ThemeBrand` carries `topbar`.
- The admin Theme editor: a choice among `follow`, `dark`, `accent`, drawn like the other choices, and the Theme preview
  draws the top bar in the chosen style.
- Specs: `theming` (Themes, Themed pages, Theme changes audited, Top bar style), `admin-ui` (Theme editing,
  Theme preview, Top bar style editing). The `Top bar colour` requirement of the cut is removed.

### Not restored

- **The logo plate** (`logo_plate`). The owner has not asked for it back. The column is still dropped, the editor has no
  plate choice, and a theme's logo is drawn without a plate. Left open as a question for the owner.
- **Heading, message, font, corners, shadow.** They stay cut.
- **The accent-only bar.** The cut made every bar the accent. That rule is gone: a bar is the accent only when a
  theme sets `topbar = accent`. The owner's words, "the accent colour on the navbar applies to all apps", still hold for
  that choice: the accent is the navbar's colour wherever a theme picks it.

## Visible change

After this change an installation that sets nothing sees a **white bar** again in the light scheme and dark grey in the
dark one, where the cut had shown the blue `#0b5cad` bar. An installation whose default theme sets an accent but no
top bar style sees the same white bar, not the accent bar. The accent bar is one `topbar = accent` away.

## Rejected

- **Restoring the logo plate with the style.** The owner's decision named the style only. A plate has its own rule
  (a light plate in the dark scheme) that the owner has not reviewed since the cut.
- **Keeping `topbar` as a hidden column while the editor drops it.** The value would be stored and unseen, and the audit
  and lock code would still have to handle it. The cut's reasoning against hidden values still holds for the other
  fields; the top bar comes back as a visible field in the editor.
- **Re-running `00018_theme_cut` on existing databases.** Goose records a migration as applied once, so a database
  that already ran the cut version of `00018` has no `topbar` column. This is only the development stack (the cut is
  not released) and such a database must be reset or have the column added by hand. Noted for the owner.
- **Restoring the archived change as it was, by reverting the commit.** The cut and the restore share files with
  unrelated work (the shared UI foundation, the reference screenshots), so a revert would undo more than the top bar.

## Impact

- Store: `00018_theme_cut` in `backend/migrations/{sqlite,postgres,mysql}/` (edited, not yet released). `00017` unchanged.
- Configuration: `IDP_SETTING_TOPBAR` and `topbar` in the settings file and in the theme-lock list.
- API: `topbar` in the default and client theme answers, the admin `PATCH`, and `brand` in `/api/me` and `/api/session`.
- Audit: `theme.update` names `topbar` with old and new values, as it names the other fields.
- Pages and apps: the sign-in header class, `idp.css`, the shared UI top bar and brand, the admin preview and editor.
- Golden pages: the header class of every golden page (`class="top bar-follow"`); the cut's other differences stay.
- Specs: `theming` and `admin-ui`, as in `specs/`.
