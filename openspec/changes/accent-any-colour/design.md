## Context

**The rule being dropped.** `normalizeAccent` (`backend/internal/directory/theme.go:86`) refuses an accent
unless `ContrastWithWhite(rgb) >= MinAccentContrast` (4.5). The rule exists because every consumer
assumes white text on the accent and derives the text shades with fixed percentages:

| Consumer | Text on fill | Text shades |
|---|---|---|
| sign-in pages, `idp.css` `body.accent` | `--color-on-primary: #ffffff` | light: accent, and accent + 20 % black on tints; dark: accent + 55 % white |
| admin app, kit `_tokens.scss` (`admin-accent`) | `--color-text-inverse` (white) | light: accent + 20 % black; dark: accent + 60 % white |
| admin preview, `theme-preview.ts` | `color: #ffffff` | built-in logo in `var(--accent)` itself |

`backend/internal/web/theme_contrast_test.go` proves the fixed percentages over *accepted* accents only.
A light accent like `#f59e0b` would get white button text at 2.14:1 and links at about 2:1, so it is
refused instead.

**What the admin app draws in `--color-primary` today.** In the kit's light scheme `--color-primary` is
the accent itself, and much more than buttons is drawn in it on white or near-white surfaces. These are
*graphics* in WCAG's sense (WCAG 2.1 success criterion 1.4.11, "non-text contrast": a control's state
indicator needs 3:1 against what is next to it):

| Where | What |
|---|---|
| `kit/src/toggle.ts:29`, `admin/src/app/policy-controls.ts:40` (the passkey-matrix Sign-in panel's switches) | the "on" track |
| `admin/src/app/policy-controls.ts:126` (the Sign-in panel's fill bars) | the filled steps |
| `kit/src/styles/_base.scss:65`, `policy-controls.ts:128`, `folder-field.ts:48` | focus outlines |
| `kit/src/styles/_forms.scss:36-40,78`, `theme-editor.ts:162` | the focused field's border |
| `kit/src/styles/_tabs.scss:20` | the active tab's underline |
| `kit/src/top-bar.ts:42`, `admin/src/app/sidebar.ts:87,101` | the built-in logo, the current section's icon |
| `admin/src/app/client-logo.ts:75` | the chosen cell's border |

With every accent valid, `#f59e0b` would draw all of these at 2.14:1 against white. Fixing only the
button text and the links (the first draft of this design) would have left them below 3:1.

**The picker.** `theme-editor.ts:86` renders `<input type="color" class="swatch">` next to the hex
field. Its popup is the browser's: in Chrome on Linux it is a panel with a gradient, hue slider and
eyedropper that stays open until the user clicks outside it.

## Goals / Non-Goals

**Goals:**

- Any `#rrggbb` is a valid accent; pages stay readable with it: text 4.5:1, graphics 3:1.
- Accents that were valid before look as before, or as close as the new rule allows (below).
- One click on a preset picks it and closes the picker.

**Non-Goals:**

- No change to how a theme is stored: the stored accent is still exactly what was chosen.
- The focus ring and tints keep their CSS-side mixes. They are not text, and the tint is a background
  the text shade is checked against.
- No palette editing: the presets are fixed in the app.

## Decisions

### 1. Accept every accent; the server derives the rest

`normalizeAccent` checks syntax only. `MinAccentContrast` and the refusal message go. Settings
configuration uses the same function, so `IDP_SETTING_ACCENT=#f59e0b` starts.

`mergedTheme.css()` (`backend/internal/web/theme.go`) computes four more values from the merged accent
`A` and emits them next to `--accent`:

| Variable | Value | Why |
|---|---|---|
| `--accent-on` | `#ffffff` if white has ≥ 4.5:1 on `A`, else `#000000` | When white falls short, `A`'s relative luminance (WCAG's measure of lightness, 0 for black, 1 for white) is above 1.05/4.5 − 0.05 ≈ 0.183, so black has more than 0.233/0.05 ≈ 4.67:1. The rule's floor is therefore 4.5:1, reached by white at the threshold. `#161a20` (the page text colour) instead of black is not enough: for the colour where it does best against white, it still only reaches 4.18:1. |
| `--accent-hover` | white text: `A` + 20 % black; black text: `A` + 20 % white | moves away from the text colour, so the hover fill only gains contrast |
| `--accent-text` | `A` mixed with black in 5 % steps, the first step reaching ≥ 4.5:1 against the hovered row `#eceef2` (the kit's `--color-surface-hover`, `--gray-100`) and against `A`'s 10 % tint on white | the light scheme's darkest backgrounds that text in the accent sits on. The page `#f6f7f9`, the sunken surface `#fbfcfd` and white are lighter, so they pass too. |
| `--accent-text-dark` | `A` mixed with white in 5 % steps, the first step reaching ≥ 4.5:1 against the dark hovered row `#232932` and against `A`'s 22 % tint on `#161a20` | the same for the dark scheme |

Measured over all colours (5-unit grid), the darkening needs at most 60 % and the lightening at most 60 %.
Examples:

| Accent | `--accent-on` | `--accent-text` | `--accent-text-dark` |
|---|---|---|---|
| `#0b5cad` (built-in blue) | white | `#0b5cad` (0 %) | `#6095ca` (35 %) |
| `#c64600` (dev stack) | white | `#bc4300` (5 %) | `#d77e4d` (30 %) |
| `#f59e0b` (amber) | black | `#935f07` (40 %) | `#f59e0b` (0 %) |
| `#ffff00` | black | `#666600` (60 %) | `#ffff00` (0 %) |

Mixing is per gamma-encoded channel, rounded, which is `color-mix(in srgb, …)`, the same arithmetic the
contrast test already uses. The stylesheet stays computed per request from the stored theme and is never
stored, so its ETag and `?v=` change with the accent as before.

The table was recomputed at review (2026-12-05) against the kit's current hovered row `#eceef2`; the
first draft had used `#f0f2f5`, which the kit no longer has. The steps did not change. Two more rows
the scenarios use: `#c2410c` gives white, `#b83e0b` (5 %) and `#d47a55` (30 %); `#0f766e` gives white,
`#0f766e` (0 %) and `#579f9a` (30 %). `#777777` gives black (4.69:1; white would have 4.48:1). The
`--accent-hover` of a pure `#000000` or `#ffffff` accent equals the accent, since mixing it further
away from the text colour changes nothing; harmless, the button text stays at 21:1.

**CSP.** The sign-in pages' policy is `style-src 'self'` (`backend/internal/web/web.go:35`): no inline
style. The four new values travel the same way `--accent` does, as declarations in the stylesheet
`/theme/{key}.css` that the idp serves itself, and each is a `#rrggbb` the server formatted from
numbers, so `css()` still needs no escaping. Nothing is added to the page's HTML.

**Settings provisioning.** `config/settings.go:375` calls `directory.NormalizeAccent`, the same function,
so `IDP_SETTING_ACCENT` and `default.accent` / `clients.<id>.accent` in the settings file accept every
`#rrggbb` with no code of their own; malformed values are still refused naming the variable or key.

Rejected: a lower threshold (3:1). It still refuses yellow and light colours, and white button text at
3:1 is below AA for body-size text. Rejected: computing contrast in CSS (`contrast-color()`). It is not
available in current Firefox or Safari releases.

### 2. Consumers read the variables

- **Sign-in pages** (`idp.css`, `body.accent`): `--color-on-primary: var(--accent-on)`,
  `--color-primary-hover: var(--accent-hover)`, `--color-link` and `--color-on-subtle:
  var(--accent-text)`; in dark mode `--color-link: var(--accent-text-dark)` (`--color-on-subtle` and the
  focus ring already follow `--color-link` there). The fill stays `var(--accent)` in both schemes, so
  `--accent-on` is right in both. Here `--color-primary` is used only as the button fill
  (`idp.css` `button, .button`); every line, ring and logo is drawn in `--color-link`, so no split is
  needed.
- **Admin app** (kit `_tokens.scss`): the kit's `--color-primary` is drawn on surfaces (Context, second
  table), so it becomes the *drawn* shade, and the button fill gets tokens of its own. A worked example
  with `#f59e0b`, light scheme: `--color-primary` = `#935f07` (toggle tracks, fill bars, focus outlines,
  tab underline, top-bar logo), `--color-primary-fill` = `#f59e0b` with `--color-on-primary` = black
  (primary buttons). With `#0b5cad` both are `#0b5cad`, as today.

  | Token | Light | Dark |
  |---|---|---|
  | `--color-primary`, `--color-primary-text`, `--color-link` | `var(--accent-text, var(--blue-600))` | `var(--accent-text-dark, #7ab4ff)` |
  | `--color-primary-hover` (link hover text) | `var(--ac-text-hover, var(--blue-700))`, `--ac-text-hover` = `--accent-text` + 20 % black | `var(--ac-text-hover, #9cc7ff)`, `--ac-text-hover` = `--accent-text-dark` + 30 % white |
  | `--color-primary-fill` (new) | `var(--accent, var(--blue-600))` | `var(--color-primary)` |
  | `--color-primary-fill-hover` (new) | `var(--accent-hover, var(--blue-700))` | `var(--color-primary-hover)` |
  | `--color-on-primary` (new) | `var(--accent-on, var(--white))` | `var(--color-text-inverse)` (`#0e1116`) |
  | `--color-primary-subtle` | unchanged: `--accent` 10 % on white | unchanged: `--accent` 22 % on `#161a20` |

  `--ac-text-hover` uses the kit's existing trick (admin-accent design Decision 2): a custom property
  whose `var()` has no fallback becomes *guaranteed-invalid* when that variable is missing, so the token
  reading it falls back to the literal. Every fallback is today's literal, so the profile app (which
  never links the theme stylesheet) and an unthemed admin are pixel-identical to today. The old
  `--ac-hover` and `--ac-light` go.

  Dark buttons keep today's shape: filled with the lightened shade and dark text. `#0e1116` on
  `--accent-text-dark` has more than 4.5:1, because that shade has 4.5:1 against `#232932` and
  `#0e1116` is darker still. `--accent-on` is not used in the dark scheme, as the dark fill is not `A`.
- Button fills (`kit/src/styles/_forms.scss:82-83`, `admin/src/styles.scss:91-92`) move from
  `--color-text-inverse` / `--color-primary` / `--color-primary-hover` to `--color-on-primary` /
  `--color-primary-fill` / `--color-primary-fill-hover`. Nothing else in the frontend changes: the
  graphics of the Context table, the top bar's and drawer's logo included, follow `--color-primary`
  and so get the drawn shade for free.
- **Preview** (`theme-preview.ts`): it draws the sign-in page's light scheme from the edited values,
  without the stylesheet, so it computes two of the four values in TypeScript with the same rule:
  `--accent-on` for the button text and `--accent-text` for the built-in logo (the sign-in page draws
  it in `--color-link`). About twenty-five lines (luminance, contrast, a 5 % mixing loop), kept next to
  the preview and pinned by one spec test with `#f59e0b` → black and `#935f07`, the values in the
  table above, so that it cannot drift from `theme.go` unnoticed. They reach the frame through
  `[style.--accent-on]` / `[style.--accent-text]` bindings, as `--accent` does today (the admin app's
  CSP permits style bindings; the sign-in pages are not involved).

The variable names are a contract between `theme.go`, `idp.css` and the kit. A Go test asserts that the
stylesheet emits all five, and the kit's comment names `theme.go`.

Rejected: keeping `--color-primary` as the raw accent and pointing each graphic of the Context table at
`--color-primary-text` instead. That touches about ten files, and every future use of
`--color-primary` on a surface would silently be below 3:1 for light accents; splitting off the one
use that needs the raw accent (the button fill) is two rules. Rejected: making the button fill the
drawn shade too. `#f59e0b` would then give brown buttons, which is not the colour the owner chose.
Rejected: computing the preview's shades on the server (an endpoint taking a colour). A new endpoint
for a picture; the twenty-five lines are cheaper.

### 3. The picker: presets in a popover

The swatch becomes a button showing the current colour. It opens a small popover under the field:

- 14 presets in two rows: `#0b5cad` `#4338ca` `#7e22ce` `#be185d` `#b91c1c` `#c2410c` `#b45309`, and
  `#f59e0b` `#ca8a04` `#4d7c0f` `#15803d` `#0f766e` `#0369a1` `#334155`. Light ones are included now that
  they are valid.
- A click on a preset sets the field, which the preview follows, and closes the popover. Enter on a
  focused preset does the same.
- Escape, a click outside, or a second click on the swatch closes it without a change, as the object
  picker's results already do (admin-ui "Search and object picking").
- "More colours…" is a `<label>` wrapping a visually hidden `<input type="color">`. It opens the
  browser's picker for any other colour, and that input's `input` event sets the field as today. The hex
  field stays the precise way in.
- Each preset is a `<button type="button">` named by its hex value (`aria-label="#f59e0b"`), coloured
  through a `[style.background]` binding as the view mode's `chip-swatch` already is
  (`theme-editor.ts:98`); no `style="…"` attribute is written into the template.

Rejected: keeping only the native input. Its popup cannot be closed by the page. Rejected: a custom
gradient picker, which is a lot of code for what the hex field and "More colours…" already cover.

## Risks / Trade-offs

- [Light-scheme links of formerly valid accents move a little] → on the sign-in pages they get slightly
  darker (`#c64600` → `#bc4300`), only where the accent itself did not reach 4.5:1 on a hovered row or
  tint: a fix. In the admin app they get slightly lighter, from today's fixed accent + 20 % black
  (`#9e3800`) to the smallest darkening that works (`#bc4300`): closer to the chosen colour, still
  ≥ 4.5:1. The same holds for the admin's toggles, fill bars and focus outlines, which were the raw
  accent and are now the drawn shade (`#c64600` → `#bc4300`).
- [Dark-scheme admin primary under an accent changes from accent + 60 % white to the smallest lightening
  that works (`#c64600`: `#d77e4d` instead of `#e8b599`)] → more of the accent's colour, still ≥ 4.5:1.
- [Black text on very light accents is a strong look] → the owner asked for any colour. Black is the only
  choice that holds 4.5:1 for all of them.
- [The tints are mixed by the browser, unrounded] → the server checks the text shades against the
  *unrounded* tint (Implementation notes, below), so what it guarantees is what the browser draws.
- [Three consumers depend on five variable names] → one Go test on the emitted names; the fallbacks keep
  an old stylesheet harmless.

## Implementation notes (2026-12-05)

Details the decisions above left open, settled while implementing, each the most compact option.

- **Rounding.** Every emitted shade is rounded half away from zero per channel (Go's `math.Round`,
  JavaScript's `Math.round` agree for positive values). For `#c64600` darkened 5 % the green channel
  is 0x46 × 0.95 = 66.5, which rounds to 67, so the shade is `#bc4300`, not the `#bc4200` the first
  table showed (round-half-even). The table and Risks above are corrected; no other example changes.
- **The tints are checked unrounded.** The first draft checked `--accent-text` against tints rounded
  to whole channels. Over the 5-unit grid that leaves one accent whose shade has only 4.48:1 against
  the tint as the browser mixes it (unrounded). The server now keeps colours as floating-point
  channels: the candidate shade is rounded (it is what the stylesheet names), the tint and the
  hovered rows are not. The worst case over the grid is then exactly 4.50:1; the examples are
  unchanged. Rejected: a safety margin (say 4.6:1), which would darken every accent a step more
  than needed for a rounding artefact.
- **Where the contrast maths live.** `Luminance`, `Contrast` and `ContrastWithWhite` were in package
  `directory` only for the refusal. With the refusal gone their one user is `web/theme.go`, which
  needs them on unrounded (`float64`) colours, so they move there as `luminance` and `contrast` on a
  small `colour` type (`[3]float64`). Rejected: keeping them exported from `directory` with a
  `[3]uint8` signature (tasks 1.1's first wording), which cannot take the unrounded tints and would
  leave an exported API without a caller in that package.
- **The picker's popover** reuses the admin app's `Dismiss` directive (`admin/src/app/dismiss.ts`,
  the object picker's): a pointerdown outside, Escape, or Tab away closes it. Leaving edit mode closes
  it too. The swatch is a `<button>` with `aria-expanded`; a preset is a `<button>` with
  `aria-pressed` for the current colour.
- **Tests.** The owner's no-test mode for this step: no new tests were written. Existing tests were
  only changed where the change breaks them: the old refusal is now acceptance (or a malformed value
  where the test is about refusals), the exact stylesheet strings carry the four new variables (one
  case uses `#f59e0b`), and `web/theme_contrast_test.go` is rewritten over every accent because it
  used the removed `MinAccentContrast`. The planned spec tests for the preview's TypeScript (2.3) and
  for pick-and-close (2.4) were not written.
