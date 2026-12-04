## Context

**Where the accent lives today.** The default theme's accent is stored in `settings.accent` for the
default row, or configured (`IDP_SETTING_ACCENT`, settings file). `GET /theme/default.css`
(`themeStylesheet` in `backend/internal/web/theme.go`) serves it as:

```css
:root {
  --accent: #c64600;
}
```

and as `:root {\n}` when there is none. It is mounted by `mountShared`, so it answers on the base host
and on the admin host. Without `?v=` it is served `Cache-Control: no-cache` with an ETag, so a browser
revalidates it on each load and gets a 304 while it is unchanged. The sign-in pages turn `--accent` into
their palette in `idp.css` under `body.accent`.

**Where the admin app's colours come from.** `frontend/projects/kit/src/styles/_tokens.scss` defines
the semantic tokens in two mixins, `light` and `dark`. The `dark` one applies for the system preference
unless `data-theme="light"` is set, or when `data-theme="dark"` is. The primary family:

| Token | light | dark | Used for |
|---|---|---|---|
| `--color-primary` | `#0b5cad` (`--blue-600`) | `#7ab4ff` | button fills, toggles, focus outlines, the logo, *and* text on tints (below) |
| `--color-primary-hover` | `#094a8c` (`--blue-700`) | `#9cc7ff` | button hover |
| `--color-primary-subtle` | `#eaf2fb` (`--blue-50`) | `#16243a` | tints: chips, selected nav item, current page, avatar |
| `--color-primary-selected` | `#d3e4f7` (`--blue-100`) | `#1d3556` | defined, currently unused |
| `--color-link` | `#0b5cad` | `#7ab4ff` | links |
| `--color-text-inverse` | white | `#0e1116` | text on primary fills |

`--color-primary` is used as a **text colour** in eight places, seven on a tint and the active tab on the page. Example: `.chip` in
`admin/src/styles.scss:156` is `color: var(--color-primary); background: var(--color-primary-subtle)`.
The others are `admin/src/styles.scss:278` (pressed toggle button), `admin/src/app/pager.ts:41`,
`admin/src/app/sidebar.ts:100`, `kit/src/avatar.ts:26`, `kit/src/styles/_tabs.scss:20` (on the page), and two in the
profile app (`profile.ts:91`, `security.ts:72`). `--color-primary-hover` is text once, `a:hover` in
`kit/src/styles/_base.scss:62`. `--tone-info` (info chips and notices) is a separate blue and stays blue.

## Goals / Non-Goals

**Goals:**

- With an accent set, the admin app is visibly in that colour: buttons, toggles, focus, links, the selection,
  and the logo.
- Without an accent, every token keeps its exact current value: no rounding through `color-mix`.
- Text and graphics stay legible for every accent the theme accepts, in both schemes.

**Non-Goals:**

- The profile app keeps the built-in blue. Linking the same stylesheet there is a one-line follow-up if
  wanted.
- Client themes do not apply. The admin app belongs to no client; "global" is the default theme.
- No live update while the app is open: the stylesheet is read at load.

## Decisions

### 1. Load the existing stylesheet, no API

`frontend/projects/admin/src/index.html` gains `<link rel="stylesheet" href="/theme/default.css">`,
host-relative, so one build serves both layouts. The admin-ui "Admin app" requirement requires that.
Nothing new on the server: the route exists on both hosts, and the CSP allows `style-src 'self'`.

Rejected: reading the accent from `GET /api/theme` and setting it from TypeScript. That API needs
`read` on the root folder, which a folder-scoped administrator lacks, and the colour would flash in after
the first paint.

### 2. Tokens read `--accent` with exact fallbacks

The kit cannot ask "is `--accent` set?" in CSS, but it does not need to. A custom property whose value
uses `var(--accent)` without a fallback becomes *guaranteed-invalid* when `--accent` is unset (CSS
Custom Properties Level 1, "invalid at computed-value time"). A later `var(--that, fallback)` then
takes the fallback. So each mixin computes intermediates from the accent and falls back to today's
literal value:

```scss
@mixin light {
  --ac-hover: color-mix(in srgb, var(--accent), black 20%);
  --ac-subtle: color-mix(in srgb, var(--accent) 10%, white);
  --color-primary: var(--accent, var(--blue-600));
  --color-primary-hover: var(--ac-hover, var(--blue-700));
  --color-primary-subtle: var(--ac-subtle, var(--blue-50));
  --color-primary-text: var(--ac-hover, var(--blue-600));
  --color-link: var(--ac-hover, var(--blue-600));
  …
}
@mixin dark {
  --ac-hover: color-mix(in srgb, var(--accent), white 75%);
  --ac-subtle: color-mix(in srgb, var(--accent) 22%, #161a20);
  --ac-light: color-mix(in srgb, var(--accent), white 60%);
  --color-primary: var(--ac-light, #7ab4ff);
  --color-primary-hover: var(--ac-hover, #9cc7ff);
  --color-primary-subtle: var(--ac-subtle, #16243a);
  --color-primary-text: var(--ac-light, #7ab4ff);
  --color-link: var(--ac-light, #7ab4ff);
  …
}
```

Both mixins declare the same intermediate names, so the dark block, which applies on `:root` with higher
specificity, replaces the light intermediates rather than inheriting them. (`--ac-light` is
light-unused, and the light mixin sets nothing under that name.) Without the stylesheet, as in the profile
app or after a failed load, `--accent` is unset and every token is its current literal.
`--color-primary-selected` is unused and keeps its literal value: deriving it would add a tint that
accent text fails 4.5:1 on, for no user.

Rejected: a class on `<html>` set by script when the accent exists, which adds JavaScript and a
flash of the built-in colour. Rejected: `color-mix` of the fallback blue, which changes the built-in look
by rounding (for example, black 20% of `#0b5cad` is `#09498a`, not `#094a8c`).

### 3. Fills stay the accent; text gets the hover shade (light scheme)

Measured exhaustively over every accent the theme accepts (white text on it at least 4.5:1), the light
scheme's worst cases are:

| Drawn | On | accent itself | accent + 20 % black |
|---|---|---|---|
| text | page `#f6f7f9` | **4.20:1** | 5.96:1 |
| text | 10 % tint | **3.78:1** | 5.48:1 |
| text | row hover `#f0f2f5` | n/a | 5.70:1 |
| white text | accent fill | 4.5:1 (the accent rule) | 6.36:1 (hover fill) |

So fills (buttons, toggles, the logo, focus rings) use the accent itself, and the sign-in pages' orange
and the admin's orange are the same colour. Text drawn in the accent uses a new token,
`--color-primary-text`, which is the accent with 20 % black. `--color-link` uses the same value. This is the
sign-in pages' `--color-on-subtle` mix (`idp.css`) and the button hover colour, so no new shade is introduced.
The eight text places switch from `--color-primary` to `--color-primary-text`. Without an accent that token
is `#0b5cad` light and `#7ab4ff` dark, exactly what they draw today. For the dev stack's `#c64600`, text
is `#9e3800`.

Divergence from the sign-in pages, deliberate: there, light links are the accent itself, because their
links sit on a white card. In the admin app, links sit on the `#f6f7f9` page and on hovered rows, where the
accent itself can fall to 4.2:1.

Rejected: darkening the fills too (one token, simpler). The admin's buttons would then be visibly darker
than the sign-in pages' buttons. Rejected: accepting 3.8:1. The `theming` spec holds accent-coloured
text to 4.5:1.

### 4. Dark scheme: the accent lightened by 60 %

The kit's dark palette draws primary as a light colour (`#7ab4ff`) with dark text on fills. The admin
keeps that shape under an accent. Measured worst cases:

| Token | dark value | worst case |
|---|---|---|
| `--color-primary`, `-text`, `--color-link` | accent + 60 % white | 6.64:1 on `#0e1116`, 5.14:1 on the hovered row `#232932`; dark text on it 6.64:1 |
| `--color-primary-hover` | accent + 75 % white | dark text on it 10.3:1 |
| `--color-primary-subtle` | 22 % accent on `#161a20` | primary text on it 6.48:1 |

The sign-in pages lighten dark links by 55 %. At 55 %, near-black accents fall to 4.35:1 on a hovered row
(`live-search.ts`), which the sign-in pages do not have, so the admin uses 60 %.

Divergence from the sign-in pages, deliberate: in dark mode they keep the accent as the button fill
with white text (the "Themed pages" rule). The admin keeps the kit's dark shape, a light fill with dark
text, so that its dark palette stays one family.

## Risks / Trade-offs

- [An accent changed while the app is open shows at the next load] → stated in the spec; the
  stylesheet is revalidated on each load, so a reload suffices.
- [The profile app and the admin app now differ in colour under an accent] → a deliberate scope; noted
  as a follow-up in the proposal.
- [`color-mix` needs current browsers] → the sign-in pages use it already; no new floor.
- [The rendered colours cannot be unit-tested] → the kit has no test target, and the apps' unit-test
  builder does not load global styles. The mechanism is standard CSS. The fallbacks are reviewed against
  today's literals in the diff, and the result is checked by hand in both schemes (task 3.3).
