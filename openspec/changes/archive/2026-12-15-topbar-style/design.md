# Design: topbar-style

This builds on `theme-looks` (archived 2026-12-13), which added the look fields `corners` and `shadow`. The
two new fields follow that change's pattern exactly, so this document says only where they differ.

## Decision 1: two look fields, stored like `corners` and `shadow`

`settings` gains two columns, both `TEXT NOT NULL DEFAULT ''` (empty = inherit), in all three dialects:

```sql
-- 00017_topbar_style.sql
ALTER TABLE settings ADD COLUMN topbar TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN logo_plate TEXT NOT NULL DEFAULT '';
```

Each row of `settings` is one theme: the default (`directory.DefaultThemeID`-style zero id) or one client. A client's
row with `topbar` empty inherits the default's value. Values are checked in Go (`directory/theme.go`, `lookValues`),
not by a CHECK constraint, because `corners` and `shadow` have none either; a value the code does not know reads as
inherit, and the validator refuses it on write.

| Field | Values | Built-in (`BuiltinLooks`) | Refused as |
|---|---|---|---|
| `topbar` | `follow`, `dark`, `accent` | `follow` | `topbar` must be one of follow, dark, accent |
| `logo_plate` | `none`, `light` | `none` | `logo_plate` must be one of none, light |

The built-in `follow` is today's look, so an install that sets nothing sees no change in the light scheme and the bar
keeps its colour in the dark one.

## Decision 2: the bar's style is a class on the bar, the rest follows from tokens

The sign-in bar (`layout.html`, `idp.css`) and the apps' bar (kit `top-bar.ts`) already draw their colours from the
tokens `--color-topbar-bg`, `--color-text` and `--color-text-muted`. The style sets those tokens for its bar only:

- `bar-follow`: no class change; the bar is what it is today.
- `bar-dark`: `--color-topbar-bg: #161a20`, `--color-text: #e6e9ee`, `--color-text-muted: #aab2bf`.
- `bar-accent`: `--color-topbar-bg: var(--accent)`, `--color-text: var(--accent-on)`, `--color-text-muted: var(--accent-on)`.
  Without a theme accent the fallback is the built-in blue, as the apps' primary colour already is. The built-in mark
  on this bar is near-black (`#161a20`). Its lines are not a second white path, as picogit's mark has: the picoidp
  mark is one path whose lines are holes in the tile, so they show the bar's colour. That reads on near-black, and it
  keeps `docs/brand/builtin-logo.svg` verbatim (check.sh holds the shape).

Panels opened from the bar (the account menu, the language menu, the apps' search results) keep the page's tokens, so
that an accent bar's white text never reaches a white menu. The mechanism is a pair of variables the page sets once
(`--page-text`, `--page-text-muted`, `--page-surface-sunken`) that the menus read back, the way picogit's kit does it.

The `accent` search field on the apps' bar takes `color-mix(in srgb, var(--accent) 88%, var(--accent-on))`: a field
slightly lighter or darker than the bar, readable in either case.

## Decision 3: the plate is chosen, not forced

Today `--logo-plate` is set in the dark scheme for every logo. The new rule is one selector family:

```css
.bar-dark[data-plate='light'] .brand-logo,
.bar-accent[data-plate='light'] .brand-logo,
.bar-follow[data-plate='light'] .brand-logo { background: var(--logo-plate-colour); }   /* dark scheme only for follow */
```

For `follow` the plate applies only in the dark scheme (`:root[data-theme='dark']`, or `prefers-color-scheme: dark`
with no pick), because the light bar gets no plate. The padding of the plate is reserved in both schemes, so the bar
does not move when the scheme changes (as the current CSS does, idp.css `.brand-logo`).

The apps' plate is the same rule in `kit`'s brand component.

## Decision 4: the apps learn the default's bar from the brand they already get

`brandOut` (`web/theme.go`) gains `topbar` and `logo_plate`, the default theme's merged values. The apps' `ThemeBrand`
interface (`kit/src/brand-mark.ts`) gains the same two fields. No new request: `GET /api/me` and `GET /api/session`
already carry the brand. A caller that ignores the fields keeps working, because they are additive.

## Decision 5: the editor shows the bar it will draw

The admin Theme editor (`theme-editor.ts`) gets a row "Top bar" with three radio options (`follow`, `dark`, `accent`)
and a row "Logo plate" with two (`none`, `light`), placed after Shadow. Each option's preview (`theme-preview.ts`)
draws the bar in that style, with the theme's logo on the plate rule of Decision 3, so the owner sees what a person
will see. Both rows join the editor's existing dirty check and Save.

## Decision 5a: the locks

`ConfiguredFields` and the default theme's overridable set gain `topbar` and `logo_plate`, as `corners` and `shadow` are
in them. A default theme that does not let clients override the bar keeps every client's bar at the default's style;
a client's stored value stays under the lock, as the existing rule says.

## Measured effect

- Queries per request: none added. The default's brand is read by the call that already reads it.
- The sign-in pages gain two body or header classes and one attribute; the golden test files are updated, not the
  rules.
- The stylesheet gains a few selectors (under 1 kB); the apps' bundle grows by the editor's two rows.

## Rejected

- **A free bar colour.** It removes the contrast rules of the theming capability, which the accent depends on (see the
  proposal).
- **A CHECK constraint in SQL.** `corners` and `shadow` have none, and the values are checked in Go for every field;
  one place for the rule is easier to keep in step with the three dialects.
- **Putting the bar style into `/theme/{key}.css`.** That file is cached by its digest, which changes with the accent,
  not with the bar. A bar style there would invalidate the cached stylesheet for a setting that changes no colour
  the page draws from the accent.
- **Making the two fields required in the API.** A client that writes the theme without them keeps working; an absent
  field keeps its stored value, as an absent `corners` does.
- **Keeping the forced plate as the default.** It would keep the one visible behaviour the owner asked to make
  a choice. The default `none` is the documented change; the install that wants today's dark look sets `light`.
