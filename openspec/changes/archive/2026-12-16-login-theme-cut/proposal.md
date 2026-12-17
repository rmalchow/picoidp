# login-theme-cut

## Why

The login theme (the look of the sign-in pages, which the profile and admin apps also take their top bar and
accent from) has grown to eleven settable fields. Each field the sign-in pages can change is a second visual system
that the shared sign-in pages (the S5 change of the shared-ui proposal) would have to carry, test and keep in step
with the Angular apps. The owner decided to cut the theme to four things: the **wordmark**, the **logo**, the
**background** and the **accent**.

Terms used below:

- **Theme**: the set of look fields stored for one scope. The scope is either the *default* theme (one row of the
  `settings` table, whose id is the all-zero UUID `00000000-0000-0000-0000-000000000000`) or one *client's* theme (the
  row whose id is that client's id, for example `crm`). A client's row inherits every field it leaves empty from the
  default's row.
- **Field**: one column of the theme in the `settings` table, one entry of the theme editor, one key of the API's JSON.
- **Wordmark**: the short name shown beside the logo in the top bar and in the page title, for example `ACME Git`.
- **Accent**: the one colour the theme sets, `#rrggbb`. From it the pages derive the shades they draw buttons, links
  and the top bar in, so none of those shades is stored.
- **Top bar**: the strip across the top of every page, the logo or wordmark on the left and the account menu on the
  right. It is on the sign-in pages and in the profile and admin apps.
- **Override lock**: the default theme's list of fields a client's theme may NOT change (stored as `theme_locked`,
  a space-separated list of the locked names).

## What Changes

Kept: wordmark, logo, background (an image or one of seven presets), accent.

Removed: heading, message, font, corners, shadow, top bar style, logo plate, and the editor rows and API fields
that set them.

### Worked example: a stored theme before and after the migration

The default theme of the example installation `ACME Git` is stored today like this (only the columns that matter
here are shown; `logo_digest` is the SHA-256 of its logo, abbreviated):

| column | before (`00017`) | after (`00018`) |
|---|---|---|
| `wordmark` | `ACME Git` | `ACME Git` |
| `heading` | `Sign in to ACME Git` | dropped |
| `message` | `Use your company account.` | dropped |
| `accent` | `#c2410c` | `#c2410c` |
| `font` | `noto-sans` | dropped |
| `corners` | `round` | dropped |
| `shadow` | `` (inherit) | dropped |
| `topbar` | `accent` | dropped |
| `logo_plate` | `light` | dropped |
| `background_preset` | `` | `` |
| `logo_digest` | `9f2a…` | `9f2a…` |
| `theme_locked` | `heading message font corners shadow topbar logo_plate` | `` |

Reading the `theme_locked` column: it lists the fields clients may NOT override. After the migration the removed
names are gone from that list. The default's list was the only one that said "clients may not change the heading".
Now the list is empty, so every kept field is overridable, the default theme still holds its wordmark, accent and logo,
and the row is kept.

The client `crm` has a row that sets only a heading and a top bar style:

| column | before | after |
|---|---|---|
| `heading` | `Sign in to Sales CRM` | dropped |
| `topbar` | `dark` | dropped |
| every other theme column | `` | `` |
| policy columns (`allow_signup`, …) | all NULL | all NULL |

After the migration every theme column of `crm` is empty and so is its policy. A row with nothing in it is not kept
anywhere in the code (the write path deletes a row that is zero: `saveSettings` in `backend/internal/directory/settings.go`),
so the migration deletes it. `crm` then inherits every field from the default, which is what its row said after the
removed fields were ignored. The sign-in page of `crm` changes only in what the cut removes.

A client `wiki` that sets only a heading but has an allowed sign-up policy (`allow_signup = 1`) keeps its row: its
theme part is empty, its policy part is not, so only its theme columns go.

### Visible changes for an installation

- **Sign-in pages**: the heading row and the message are gone. The top bar carries the name.
- **Top bar colour**: the top bar is always filled with the accent, the built-in blue `#0b5cad` where no theme sets
  one. Before this change the default bar was white in the light colour scheme and dark grey in the dark one.
  **This is the decision the owner should see first**: it reads the owner's words "The top bar is always the normal
  look; its colour comes from the accent" as one bar, not as a choice. A bar with no accent set is blue, not white.
- **Logo plate**: a logo sits directly on the bar. A dark logo on the blue bar is harder to see than on a light plate.
  An operator who needs a plate puts a logo with its own light background in the file.
- **Font**: Roboto Condensed everywhere. The apps no longer follow a Noto Sans choice.
- **Corners and shadow**: medium corners and a soft shadow everywhere. These are the built-in values, so an
  installation that set nothing sees no change there.
- **Configuration**: the settings keys `heading`, `message`, `font`, `corners`, `shadow`, `topbar` and `logo_plate`
  (in the settings file and as `IDP_SETTING_*` variables) are unknown settings from now on. The binary refuses to
  start with them, as it does for any unknown key. An operator removes them before upgrading. The `theme_overridable`
  list naming one of them is refused in the same way.

## Rejected

- **Keeping the removed fields as hidden values**, so that switching back would restore them. A stored value nobody
  can see or set is a second look that tests and the audit still have to handle. The cut is meant to remove that
  second look, and a field that comes back needs a decision, not a column that was never dropped.
- **A migration that differs per dialect.** The three dialects keep the same columns (migrations are kept in step: a
  migration is added to all three or to none). The statements differ only where the SQL dialect does: `||` for
  concatenation in sqlite and PostgreSQL, `CONCAT` in MariaDB, and `DROP COLUMN IF EXISTS` where the dialect has it.
  The sqlite migration uses plain `DROP COLUMN`, as `00016_client_lifetimes` already does, because the sqlite driver
  here supports it.
- **Keeping an empty theme row.** A row with no theme and no policy is not kept by the write path, and a read would
  find a stored theme that says nothing. The migration applies the same rule to existing rows.
- **Keeping the top bar style as a choice of three** (follow, dark, accent). The owner's kept fields are four, and the
  bar is one look with its colour from the accent. A free bar colour was rejected for the same reason the top bar style
  was: it needs its own contrast rule next to the accent's.
- **Keeping the logo plate as a choice.** The plate existed to show a dark logo on a dark bar. With one bar colour from
  the accent the plate has no job the owner asked the theme to do.
- **Accepting the removed configuration keys and ignoring them.** A silently ignored key is a setting an operator
  believes is in force. The start refuses it, naming the key, as it refuses every unknown setting.
- **Migrating the removed texts into the wordmark.** A heading such as `Sign in to Sales CRM` is not a wordmark.

## Affected components

- `backend/migrations/{sqlite,postgres,mysql}/00018_theme_cut.sql`: the new migration.
- `backend/internal/directory/theme.go`, `settings.go`, `configured.go`: the model, the patch, the configured fields.
- `backend/internal/config/settings.go`: the settings keys.
- `backend/internal/web/theme.go`, `admin_theme.go`: the merge, the page's view, the brand, the admin API.
- `backend/internal/web/templates/layout.html`, `login.html`, `resume.html`: the top bar markup, the heading row.
- `backend/internal/web/static/idp.css`: the top bar rules and the corners and shadow rules.
- `backend/internal/web/fonts.go` and the font stylesheet: only the preload choice.
- `backend/internal/i18n/keys.go` and `i18n/*/server.json`: the `login.heading` key, which nothing uses any more.
- `backend/scripts/seed/plan.go`: the seed's theme.
- `frontend/projects/admin` (theme editor, preview, API types), `frontend/projects/kit` (top bar, brand), and the
  Angular apps' specs.
- `i18n/*/app/admin.json`: the editor's labels for the removed fields.
- `docs/users/theming.md`, `docs/admin/*.md`: the fields the docs name.
- Specs: `theming`, `admin-ui`, `admin-api`, `platform`, `authentication` (see `specs/`).

## Not in this change

- The Noto Sans font files stay. Nothing chooses Noto Sans for Latin text any more, so its Latin files are unused.
  Removing them touches the font stylesheet, its generated list, the attributions and the documentation site's copy,
  which is a separate change.
- The sign-in stylesheet is still `idp.css`. The S5 change replaces it with the shared CSS; this change edits the rules
  that exist.
