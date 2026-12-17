# Drop the built-in lockup

## What the lockup is

The **built-in lockup** is the picoidp card (the rounded square with its two cut-outs) and the name `PicoIDP` drawn
as one SVG graphic, in `docs/brand/builtin-lockup.svg`. The top bar of every page uses it when the theme sets
neither a logo nor a wordmark. Before this change the code carried the graphic in three places: the apps'
logo component, the shared kit's `BrandLockup`, and the documentation site's header. `check.sh` compared each copy
byte for byte with the SVG file.

## Why it goes

The lockup is a picture of the name, so the name cannot be translated, restyled or set in the theme's font.
The shared top bar already draws the card on its own and the name as text, and that text is what a theme's
wordmark replaces. Keeping both paths meant two ways to draw the same bar, and the test suites were already
written against the text form (`top-bar.spec.ts`: "shows the built-in mark and the product name as text when the
theme sets neither"). The lockup check in `check.sh` then failed on the text form, which is the one the code ships.

## Worked example

A theme sets only the accent `#c2410c`, no logo and no wordmark. The sign-in page at 1280 pixels wide:

| Before (lockup) | After (this change) |
|---|---|
| card and `PicoIDP` as one graphic, in a shade of `#c2410c` | card in a shade of `#c2410c`, the text `PicoIDP` beside it in the theme's font |
| 390 pixels wide: the graphic | 390 pixels wide: the card alone (the text is hidden below 40rem) |

The same rule holds for the admin app's top bar (`Administration` beside the name) and for the theme preview in
the admin app.

## What changes

- Specs (`theming`, `admin-ui`): the top bar shows the built-in logo; beside it the wordmark, else the text
  `PicoIDP`. Four requirements are modified: *Themed pages*, *Theme texts in every language*, *Theme preview*,
  *Admin app accent*.
- Code: the lockup component and its `BUILTIN_BRAND` slot, the `.bar-accent` lockup rule, and the three lockup
  copies in the apps, the shared kit and the documentation header (`Page.astro`).
- `backend/scripts/check.sh`: the built-in lockup section is removed; the built-in logo and the favicon checks stay.
- `docs/brand/`: `builtin-lockup.svg` is deleted, and the README and guidelines stop describing it.
- `docs/users/theming.md`: the "built-in look" paragraph.

## Rejected

- **Keep the lockup and fix the check to look elsewhere.** The check would then guard a graphic nothing shows.
- **Keep the lockup for the documentation header only.** The header is the same product name on the same bar
  style; one rule for every page is simpler than two.
- **Keep the lockup as a theme option.** Adds a setting for a look nobody asked for (see "prefer simple over
  configurable").
