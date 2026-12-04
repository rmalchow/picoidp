## Context

The header of every server-rendered page (sign-in, MFA, sign-up, password reset, logout) comes from one
template, `backend/internal/web/templates/layout.html`:

```html
<a class="brand" href="/" aria-label="{{.Theme.Wordmark}} home">
  {{if .Theme.Logo}}<img class="brand-logo" src="{{.Theme.Logo}}" alt="{{.Theme.Wordmark}}">
  {{else}}<svg class="brand-mark" viewBox="0 0 220 100" …>…</svg>{{.Theme.Wordmark}}{{end}}
</a>
```

`.Theme` is the *merged theme* (`pageTheme` in `backend/internal/web/theme.go`). A client's stored
value wins, then the default's, then the built-in value. The built-in wordmark is `PicoIDP` and the
built-in accent is `#0b5cad`. Today the `{{else}}` branch draws the small PicoIDP mark
(`docs/brand/pico-mark-small.svg`) in `currentColor`, which is the text colour (`#161a20` light), and
writes the wordmark as text after it.

The admin app's Theming sections show a static preview (`frontend/projects/admin/src/app/theme-preview.ts`).
It draws the same fallback its own way: a CSS-only `.mark` (a coloured square with a white dot and stem)
followed by the wordmark in a `.word` span.

Both apps' top bars come from `frontend/projects/kit/src/top-bar.ts`. It inlines the same PicoIDP
mark (`viewBox="0 0 220 100"`) in `currentColor`, with no product name as text.

The dev seed draws the default theme's logo (`drawLogo` in `backend/scripts/seed/plan.go`): a 480×120
PNG with a rounded square in the accent, a white ring inside it, and three long, thin, square-ended bars
to the right, each shorter than the one above. `wiki` inherits that logo, which is how the owner saw it.

## Goals / Non-Goals

**Goals:**

- With no logo in the merged theme, the header shows a built-in logo in the theme's accent, and the
  wordmark appears only as the title and the text alternative.
- The admin preview shows the same logo, so the preview and the page agree.
- The profile and admin top bars show the same logo.

**Non-Goals:**

- The favicons, the PicoIDP files in `docs/brand/` and the documentation site keep the PicoIDP mark
  (the owner chose top bars and the sign-in fallback only).
- The top bars do not follow the theme: they show the built-in logo, not an uploaded one. Following the
  theme would need the apps to learn the default logo's URL, which is an API addition nobody asked for.
- No stored "built-in logo" value and no setting to choose between the old and new fallback.
- The dev seed keeps uploading its PNG. It shows that uploads work, and it differs from the built-in
  logo (white ring and its own colour), so the two stay distinguishable.

## Decisions

### 1. The shape: the seed's box, the PicoIDP bars, one colour

Decided by the owner after two rounds: "the box from the seed + the bars from my svg, all in one (the
accent's) colour".

- **Box** from `drawLogo`: a 96 px square with corner radius 12 and a ring of radii 18 to 30 at its
  centre. Scaled to 100 units, that is corner radius 12.5 and ring radii 18.75 to 31.25. The seed paints the
  ring white. In one colour it is **cut out** instead (three subpaths under `fill-rule="evenodd"`: square,
  outer circle, inner circle), so the page shows through the ring and the centre disc stays filled.
- **Bars** from `pico-mark-small.svg`: 25 units high, corner radius 10, 100, 90 and 60 long, at x 120.
- Rejected on the way: the PicoIDP box (radius 24, a solid round hole) with the seed's long square
  bars; and the seed's drawing exactly, with its white ring, which is two colours.

The result keeps the PicoIDP mark's `viewBox="0 0 220 100"`, so it replaces the mark at the same
aspect ratio:

```html
<svg class="brand-logo builtin" viewBox="0 0 220 100" fill="currentColor" aria-hidden="true" focusable="false">
  <path fill-rule="evenodd" d="M12.5 0h75a12.5 12.5 0 0 1 12.5 12.5v75a12.5 12.5 0 0 1-12.5 12.5h-75A12.5 12.5 0 0 1 0 87.5v-75A12.5 12.5 0 0 1 12.5 0zM50 18.75a31.25 31.25 0 1 0 0 62.5a31.25 31.25 0 1 0 0-62.5zM50 31.25a18.75 18.75 0 1 1 0 37.5a18.75 18.75 0 1 1 0-37.5z"/>
  <rect x="120" y="0" width="100" height="25" rx="10"/>
  <rect x="120" y="37.5" width="90" height="25" rx="10"/>
  <rect x="120" y="75" width="60" height="25" rx="10"/>
</svg>
```

### 1a. One master file in `currentColor`, recolourable

Asked by the owner: "make it so it can be re-rendered in whatever color". The master is
`docs/brand/builtin-logo.svg`. It holds the shape above with `fill="currentColor"` and no other colour
anywhere: no white ring, no background, no `style`. So one value picks the colour everywhere:

- **Inline in a page or app:** CSS sets `color` on the SVG (Decision 3). The fill follows it.
- **As a file at a fixed colour:** replace the one word and rasterise, for example
  `sed 's/currentColor/#c2410c/' docs/brand/builtin-logo.svg | magick -density 600 -background none svg:- -resize 512x128 crm-logo.png`.
  The density rasterises sharply instead of upscaling 220×100 pixels. The result is a valid upload as a
  theme logo (PNG, 512×128 at most).

The four inline copies (`layout.html`, `theme-preview.ts`, `top-bar.ts`, the admin `sidebar.ts`;
Decisions 4 and 5) repeat the master's four shape elements byte for byte, exactly as in Decision 1: the
`<path fill-rule="evenodd" d="…"/>` and the three `<rect x=… rx="10"/>`. They have no per-element `fill`
and no space before `/>`. A check in `backend/scripts/check.sh` takes those four lines from the master
(`grep -F '<path\|<rect'`, trimmed) and fails when any copy lacks one of them (`grep -qF`). Drift then
fails CI instead of relying on comments.

Rejected: an endpoint rendering the logo in a requested colour (`/theme/builtin-logo.svg?color=…`),
which is a new endpoint for something `sed` does. Rejected: a fill colour baked into the file, which
would need editing in several places for every colour.

### 2. Logo only, the wordmark as text alternative

Decided by the owner. The built-in logo takes the place of an uploaded logo, not of the mark: the bars
stand in for a name, so writing `ACME` after them would say the name twice. The link keeps
`aria-label="{{.Theme.Wordmark}} home"`, so a screen reader still hears `ACME home`, and the title stays
`Sign in · ACME`. The SVG is `aria-hidden`, as the mark is today.

Rejected: the logo where the mark was, followed by the wordmark. It is closer to today's page, but the
name appears twice, once drawn and once written.

### 3. Drawn in the accent, inline

Decided by the owner. The colour comes from CSS through `currentColor` (Decision 1a):
`.brand-logo.builtin { color: var(--color-link); }`. This is the *link colour*, not `--color-primary`
(the button fill), and the review showed why:

| Scheme | `--color-primary` | `--color-link` |
|---|---|---|
| light, no theme | `#0b5cad` | `#0b5cad` |
| light, crm `#c2410c` | `#c2410c` | `#c2410c` |
| dark, no theme | `#7ab4ff` | `#7ab4ff` |
| dark, crm `#c2410c` | `#c2410c`, about 3.7:1 on `#0e1116` | accent + 55 % white, readable |
| dark, accent `#1f2937` | `#1f2937`, about 1.3:1: the logo vanishes | accent + 55 % white, readable |

A button is a fill with white text on it, so a dark accent is right there. The logo is a figure drawn
*on* the page, so it needs the shade that is drawn on the page: the link colour. In light mode that is the
accent itself, which the accent rule (white text on it at 4.5:1) already makes dark enough against the
page. In dark mode it is the accent lightened by `idp.css`'s dark block. The theming delta adds the clause
that graphics drawn in a shade of the accent need 3:1 against their background (WCAG 1.4.11 for
non-text contrast). crm's page therefore draws the logo in `#c2410c` (light) with no new template data and no inline
style, and the CSP is unchanged: `fill` and `fill-rule` are presentation attributes, and the colour
comes from a class.

Rejected: a fixed `#0b5cad`, which would clash with a client's own accent. Rejected: a PNG or SVG file
served from `/static`, which would add a request and cannot follow the accent without a file per
colour.

**Size.** On the sign-in pages the logo is 2rem high (4.4rem wide at 220:100). That is larger than
the old 1.5rem mark, which had text beside it, and within the uploaded logo's box (`.brand-logo`: at
most 12.5rem × 2.5rem). An inline SVG with only a viewBox sizes unreliably in a flex parent, so the rule
pins it: `.brand-logo.builtin { color: var(--color-link); height: 2rem; width: auto; aspect-ratio: 220 / 100; flex: none; }`.
The `.brand-mark` rule is removed.

**The template comment** pointing at the master is `{{/* … */}}`, because `html/template` strips HTML
comments.

### 4. The admin preview draws the same SVG

`theme-preview.ts` replaces `.brand`, `.mark` and `.word` with the same `<svg>` inline in its template.
It has `color: var(--accent)`, because the preview sets `--accent` on its frame, and it always shows the
light scheme. It is sized explicitly (`height: 1.4rem; width: auto; aspect-ratio: 220 / 100; flex: none`),
which is the page's 2rem at the preview's scale of 1.75 to 2.5. Given only `.logo`'s max box, it would
stretch to 9rem and float centred in it. The shape is copied, not shared: the apps share no assets with
the Go templates, and the shape is four elements checked by CI (Decision 1a).

### 5. The apps' top bars

`top-bar.ts` swaps the mark's SVG for the built-in logo at its current size: the `.brand-mark` rule
(1.25rem high, `aspect-ratio: 220 / 100`, `flex: none`) stays and only gains a colour. The colour is
`color: var(--color-primary)` from the kit's tokens: `--blue-600` light, `#7ab4ff` dark. The apps are not
themed, so both values are fixed and both pass 3:1. The admin sidebar's drawer head
(`frontend/projects/admin/src/app/sidebar.ts`, shown at 48rem and below) inlines the same mark and gets
the same swap. Otherwise a narrow admin screen would show the new logo in the bar and the old mark in the
drawer. The documentation site (`docs/site/src/layouts/Page.astro`) keeps the PicoIDP mark: it documents
the product, it is not a tenant's page.

## Risks / Trade-offs

- [A deployment that set only a wordmark loses the visible name in the header] → named as BREAKING in
  the proposal and in `docs/users/theming.md`. Uploading a logo restores a named header.
- [Four inline copies of the master drift] → checked against `docs/brand/builtin-logo.svg` in CI
  (Decision 1a).
- [The rendered colour cannot be asserted by a Go test] → the tests check the SVG, the `accent` body
  class and the theme stylesheet; the colour in both schemes is checked by hand (task 4.3).
- [Golden pages change wholesale] → regenerated in one step; the diff is the header line only.
