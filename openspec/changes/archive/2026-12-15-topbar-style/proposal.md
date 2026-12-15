## Why

The top bar is the strip across the top of every page: in the apps the logo or built-in mark on the left, the
search and the user menu on the right; on the sign-in pages the same. Today it is white in the light colour scheme
and dark grey in the dark one, and nothing else. An owner who wants a stronger identity, for example a bar in the
theme's own accent colour (the blue or orange the brand uses), has no way to say so.

Its logo has a related problem. In the dark colour scheme every theme logo is drawn on a light plate, whatever the
logo looks like. A logo that already has a light background looks doubled on that plate, and a logo that is dark on
transparency needs one, but the rule gives the owner no say.

This change adds two look fields to a theme, next to corners and shadow, so the default theme and each client's theme
can set them in the admin app's Theme editor:

- **Top bar**, one of three: `follow` (the default: white in light, dark grey in dark, today's look), `dark` (a dark
  bar in both colour schemes), `accent` (the bar takes the theme's accent colour).
- **Logo plate**, one of two: `none` (the default: no plate) or `light` (a light plate behind the logo, drawn only where
  the bar is dark, which is where a dark logo would otherwise disappear).

## What Changes

With a worked example.

Take the default theme of ACME Git: accent `#c2410c` (orange), logo `acme.png`, a dark logo on a transparent
background, wordmark `ACME Git`. Today, in the dark colour scheme, the logo sits on a light plate because the rule is
fixed. After this change the admin chooses, in Theme editor › Top bar:

| Admin's choice | Light scheme | Dark scheme |
|---|---|---|
| Top bar `follow`, plate `none` (the default) | white bar, logo without plate | dark bar, logo without plate: a dark logo on dark grey is hard to see, so the admin picks `light` |
| Top bar `follow`, plate `light` | white bar, logo without plate (no plate on a light bar) | dark bar, logo on a light plate: the look today's dark scheme has |
| Top bar `accent`, plate `light` | orange bar `#c2410c`, white text, logo on a light plate | the same: the bar is the accent in both schemes |
| Top bar `dark`, plate `none` | dark bar in the light scheme, light text | dark bar |

**Visible change for existing installs.** A default theme with a logo and no look set gets plate `none`. In the dark
scheme its logo therefore loses the light plate it had. An owner who wants today's dark look sets the plate to `light`
(one field, in the same editor). This is the only change for an install that sets nothing new; the light scheme is the
same as before.

The built-in mark (the picoidp tile) follows the bar. On a white or dark bar its tile takes the accent's fill, as now.
On an accent bar the tile is near-black `#161a20`, so that its white lines stay visible on any accent; its lines are
white on every bar, as the built-in logo always is.

## Terms explained

- **Look field**: a theme field with a closed set of values, like `corners` (`square`…`round`) and `shadow`
  (`none`, `soft`, `strong`). An empty value inherits from the default theme; the default's built-in value applies
  when nothing sets it. `topbar` and `logo_plate` are look fields of this kind.
- **Override lock**: the default theme decides which of its fields a client's theme may change
  (`ConfiguredFields` and the "may override" set). A locked field keeps the client's stored value, unused, as the
  other fields do.
- **On-colour**: the colour of text and icons drawn on a fill. For the `accent` bar it is `--accent-on`, which the
  theme's stylesheet (`/theme/{key}.css`) already derives as white or black, whichever reaches 4.5 : 1 on the accent.
- **Plate**: a light rectangle behind a logo, so that a logo drawn for a light background stays visible on a dark one.

## Rejected

- **A free colour for the bar.** A free colour lets an owner choose one that makes the bar's text unreadable, and it
  needs a second colour next to the accent. Three fixed styles, one of them the accent, keep the contrast rules of the
  theming capability in force.
- **Keeping the forced plate in the dark scheme.** It is the behaviour this change replaces. Some logos look worse on a
  plate than on the dark bar, so the owner chooses.
- **A bar choice per user.** The bar is part of the instance's identity, like the logo. A per-person setting would be a
  second appearance to test on every page, and nobody asked for it.
- **A plate colour picker.** Light or none covers a logo drawn for a light background. A coloured plate would be a third
  theme to keep readable.
- **Settings only in the environment (`IDP_SETTING_*`), not in the editor.** Look fields are editable in the editor
  like corners and shadow; the environment still sets them for a preconfigured instance through the same generic path.

## Impact

- Store: migration `00017_topbar_style` in all three dialects: two columns on `settings`, `topbar` and `logo_plate`,
  default `''` (inherit), as `00015_theme_looks` added its columns.
- Configuration: `IDP_SETTING_TOPBAR` and `IDP_SETTING_LOGO_PLATE`, and the two names in the theme-lock setting, through
  the generic settings path.
- API: `GET`/`PATCH` of the default theme and of a client's theme carry the two fields; `brand` in `GET /api/me` and
  `GET /api/session` carries `topbar` and `logo_plate` so the apps draw their bar in the style.
- Audit: `theme.update` names the two fields with old and new values, as it names the other fields.
- Pages: the sign-in bar's class and plate attribute; the apps' top bar classes; the admin Theme editor and preview.
- Docs: `docs/users/theming.md`, `docs/admin/configuration.md`, `CHANGELOG.md` (unreleased).
- Specs: `theming` (Themes, Themed pages, new Top bar style), `admin-ui` (new Top bar editing requirement).
