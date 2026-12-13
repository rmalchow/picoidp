## Context

A *theme* (openspec/specs/theming) is a row of the `settings` table: the default's (id = the nil UUID)
or one client's (id = the client's object id). Every field is a string, empty meaning "inherit": a
client's empty field takes the default's value, the default's empty field the *built-in look*, what
`idp.css` draws when nothing is stored. A page merges the two rows field by field (`web/theme.go`
`merge`), and the merged values reach the page two ways:

- as escaped template output (`layout.html`: the wordmark, the heading, the logo's URL, and body
  classes such as `accent` and `backdrop`);
- through `/theme/{key}.css`, a generated stylesheet that only sets custom properties (`--accent`,
  `--backdrop: url(…)`, `--font`), every rule using them living in `idp.css`.

The profile and admin apps link `/theme/default.css` as well, so that they follow the default's accent
and font. Anything this change puts into that stylesheet would reach the apps too.

## Goals / Non-Goals

**Goals**: a livelier built-in look; presets as an alternative to an uploaded background; the card's
rounding and shadow as theme choices; all of it previewed in the admin app.

**Non-Goals**: free-form CSS (see *Rejected*); changing the apps' look; per-language or per-scheme
choices; more tokens than corners and shadow.

## Decisions

### Decision 1: Body classes, not stylesheet variables

The three new fields are enums, so each value can be a class: the merged theme of crm with
`background_preset: dots`, `corners: round` and nothing else gives

```html
<body class="auth accent bg-dots corners-round shadow-soft">
```

and `idp.css` holds `body.bg-dots { background: … }`, `body.corners-round { --radius-m: 1.375rem; … }`.
The classes come from a closed list checked at the merge (a hand-edited row with `corners: blob` gets
the built-in `corners-medium` and an error in the log, as an accent that is not `#rrggbb` is dropped
today), and the template escapes them anyway.

*Rejected*: writing `--radius-m: 22px` into `/theme/{key}.css`. The apps link `/theme/default.css` and
their kit uses the same token names (`--radius-m`), so the default's corners would round the admin app's
buttons too. Renaming the tokens for the sign-in pages only would work but spreads the change through
`idp.css` for nothing a class cannot do.

The classes are written for every page, built-in values included (`bg-aurora corners-medium
shadow-soft` on an unthemed page), so that "nothing stored" still equals "no theming" (Themed pages,
scenario *Nothing stored*) and the error page, served in the built-in look, carries the same classes.

### Decision 2: The background is one field with two halves

A theme's background is either a preset or an image. The table gets a column `background_preset`
next to `background`/`background_type`/`background_digest`, and the store keeps at most one of them:

| Action on crm's theme                         | `background_preset` | `background` (image)  | `theme.update` records             |
|-----------------------------------------------|---------------------|-----------------------|------------------------------------|
| `PATCH {"background_preset": "dots"}`, image stored | `""` → `dots`  | image → removed       | `background_preset` and `background` |
| `PUT …/background` (PNG), preset `dots`        | `dots` → `""`       | none → the PNG        | `background` and `background_preset` |
| `PATCH {"background_preset": ""}`              | `dots` → `""`       | unchanged (none)      | `background_preset`                 |

The merge treats the two as one unit: the client's background (image, else preset) over the default's
(image, else preset) over the built-in `aurora`. A client can thus pick `plain` to drop the default's
image or preset for itself. "Clients may override" keeps one toggle named `background`, covering both
halves; `background_preset` is not a name in the overridable list.

*Rejected*: two independent fields with an order of precedence (image wins over preset). A client
inheriting the default's image could not choose a preset without uploading something, and the editor
would have to explain which of two stored values shows.

*Rejected*: shipping WebP images as presets. A few hundred KB in the binary, one image per preset that
cannot follow the accent or the dark scheme, and licences to track. Gradients drawn by CSS cost nothing
and take the accent's hue.

### Decision 3: The presets

Each preset is a `background` on `body` built from `--color-primary` (the accent under `body.accent`,
the built-in blue otherwise) mixed with the page colour, and in the dark scheme with lower strength over
the dark page colour:

- `plain`: the page colour lit from above: 0.7.0's glow, a faint white specular highlight at the top
  left, and a slight fall-off towards the accent at the bottom. Not a flat colour: a flat page was the
  "very plain first impression" this change started from.
- `aurora` (built-in): a solid sky of the accent's hue turned 90°, with the accent glowing from the
  top left and its complement (turned 180°) from the bottom right, both strongly coloured. The hues
  are turned in CSS with relative colours (`oklch(from var(--color-primary) l c calc(h + 90))`),
  under `@supports`; older browsers get the accent and its teal and violet mixes. Rejected, in order: three glows (accent, teal and
  violet mixes) fading to the grey page colour, which made the colours look like blobs; a straight
  gradient from the accent to the complement, whose middle is grey because opposite colours mix to
  grey; the same with a light ribbon across the middle, which still read as two halves; ribbons on
  a pale sky of the accent itself, which looked washed out; a gradient
  round the colour wheel, which is lovely but a rainbow rather than the accent (it became
  `spectrum`). The lesson: colour has to be drawn on a coloured ground, never fade to grey.
- `gradient`: one diagonal gradient from the accent's tint to its violet neighbour's.
- `dots`: a faint dot grid of the accent over the page colour, and in a few irregular patches larger,
  brighter dots that seem to stand off the page: each casts a short shadow, and towards the middle
  of a patch a second, longer and softer one, so the patches seem to rise towards their centres.
  CSS cannot shift each dot by its own amount, so the "height" is two shadow layers: the bright
  dots and their short shadows in `::before`, masked by five radial blobs that fade out over their
  whole radius, and the long shadows in `::after`, masked by the same blobs' cores.
  The arrangement varies: for every page the server draws one of 24 classes (`turn-0` …
  `turn-23`) at random, each turning the five blobs another 15° around the middle of the page,
  their centres computed in CSS with `cos()` and `sin()` from that angle. Every load, a wrong
  password's included, shows another arrangement: the point is variety. Browsers without
  trigonometric functions keep the fixed arrangement (under `@supports`). Rejected: one arrangement
  per hour of the server's clock (tried first: a reload looked the same, so the variety went
  unnoticed), a script choosing it in the browser (the server already renders the class, at no
  cost), and one arrangement per theme (does not vary).
- **Grid** got the same raised patches afterwards (owner's request): inside the blobs the lines are
  brighter and cast a short hard shadow down and to the right, inside the cores a longer soft one;
  the same masks and the same `turn-N` class, so both presets share one block of CSS.
  Static. Rejected: waves of brightness travelling through the grid (a `repeating-radial-gradient`
  mask moved by animating a registered `@property` length). It looked right, but redrawing a
  full-screen masked layer on every frame made the browser work hard, and a four times wider grid,
  tried to lighten that, no longer read as a dot field. No preset moves, for the same reason: a
  moving gradient behind a form costs battery and reads as a screensaver.
- `grid`: a fine line grid of the accent that fades out towards the edges.
- `spectrum`: from the accent the long way round the colour wheel to its complement
  (`linear-gradient(in oklch longer hue …)`), strongly coloured in both schemes, with a white sheen
  at the top. The bold choice; it replaces a first `vivid` (the aurora's three glows at full
  strength), which was as blobby as the first aurora.
- `deep`: a dark gradient from the accent to near black, with the accent glowing at the top and a
  faint specular highlight, the same in both schemes. Nothing but the opaque top bar and the card sit
  on the page, so no text has to be readable on it.

The top bar stays opaque over every preset (as over an image). The admin preview mirrors these rules
in `theme-preview.ts`, in both schemes (a Light / Dark switch below it, starting in the admin app's own scheme), as it mirrors the accent's light and dark shades.

### Decision 4: Corners and shadow

| `corners` | `--radius-s` | `--radius-m` (fields, buttons) | `--radius-l` (card) |
|-----------|--------------|--------------------------------|---------------------|
| `square`  | 0            | 0                              | 0                   |
| `small`   | 2px          | 4px                            | 6px                 |
| `medium`  | 3px          | 6px                            | 12px (built-in)     |
| `large`   | 6px          | 10px                           | 20px                |
| `round`   | 8px          | 1.375rem (half a field: pills) | 28px                |

`shadow` sets `--shadow-card`: `none` (only the card's border), `soft` (built-in, 0.7.0's value),
`strong` (a deeper, wider shadow). A sorted bar of levels rather than numbers, as the owner prefers few
named steps over free values.

### Decision 5: Field order and names

`ThemeFields`, the canonical order of the overridable list and the editor's rows, becomes `wordmark
heading message accent font corners shadow logo background`. The stored lock list
(`theme_locked`) is a space-separated list of names, so existing rows stay valid. On the default the
editor sends the built-in choice as `""`, as it does for the font, so that the default follows a later
built-in change; a client sends its pick explicitly, since `""` there means "follow the default".

## Risks / Trade-offs

- Existing installations without a background change look on upgrade (plain to aurora). Intended: it is
  the point of the change; `plain` brings the old look back, and the changelog says so.
- Presets are drawn by the browser, so the exact look differs slightly between engines (blur, gradient
  interpolation). Acceptable for a background.

## Decision 6: An image is calmed under the card, not darkened everywhere

Until now a background image was darkened over the whole page in the dark scheme (a 55 % black
scrim), which dulled a photo everywhere and left it untouched under the card in the light scheme,
where a busy photo could fight the card's edge. Now the image is shown as it is in both schemes,
and the card's `::before` lays a soft blob under the card, reaching 28 rem beyond it at the sides
and 20 rem above and below, its edge masked off. It tints the image with the text colour (24 % at the
centre, fading out): a darkening in the light scheme, a brightening in the dark one, which sets the
card apart from the photo by contrast, with no rule per scheme. The photo stays sharp everywhere.
In the dark scheme the card's shadow over an image stays light whatever the Shadow setting (except
None): the Strong shadow there (60 % black, 72 px) laid a dark halo round the card that darkened the
photo and drowned the light glow. Rejected: keeping the dark scrim as
well (the point was to stop dulling the photo); tinting with the page colour (tried first:
lightening in the light scheme and darkening in the dark one washed the card's surroundings into
the card); a blur that fades out with the glow (`backdrop-filter`, tried at 16 to
40 px: the ring of half-blurred image between the card and the sharp photo looked smudged); a
hard-edged frosted panel (looks like a second card); blurring the whole photo evenly (softens the
image everywhere, against showing it as it is).
