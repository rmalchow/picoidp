## Context

**The rule being dropped.** `normalizeAccent` (`backend/internal/directory/theme.go:84`) refuses an accent
unless `ContrastWithWhite(rgb) >= MinAccentContrast` (4.5). The rule exists because every consumer
assumes white text on the accent and derives the text shades with fixed percentages:

| Consumer | Text on fill | Text shades |
|---|---|---|
| sign-in pages, `idp.css` `body.accent` | `--color-on-primary: #ffffff` | light: accent, and accent + 20 % black on tints; dark: accent + 55 % white |
| admin app, kit `_tokens.scss` (`admin-accent`) | `--color-text-inverse` (white) | light: accent + 20 % black; dark: accent + 60 % white |
| admin preview, `theme-preview.ts` | `color: #ffffff` | n/a |

`backend/internal/web/theme_contrast_test.go` proves the fixed percentages over *accepted* accents only.
A light accent like `#f59e0b` would get white button text at 2.14:1 and links at about 2:1, so it is
refused instead.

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
| `--accent-on` | `#ffffff` if white has ≥ 4.5:1 on `A`, else `#000000` | When white falls short, `A`'s luminance is above 0.183, so black has ≥ 4.67:1. Over all colours the worse of the two choices is 4.58:1. `#161a20` (the page text colour) is not enough: 4.18:1 worst case. |
| `--accent-hover` | white text: `A` + 20 % black; black text: `A` + 20 % white | moves away from the text colour, so the hover fill only gains contrast |
| `--accent-text` | `A` mixed with black in 5 % steps, the first step reaching ≥ 4.5:1 against the hovered row `#f0f2f5` and against `A`'s 10 % tint on white | the light scheme's darkest backgrounds that text in the accent sits on. The page `#f6f7f9` and white are lighter, so they pass too. |
| `--accent-text-dark` | `A` mixed with white in 5 % steps, the first step reaching ≥ 4.5:1 against the dark hovered row `#232932` and against `A`'s 22 % tint on `#161a20` | the same for the dark scheme |

Measured over all colours (5-unit grid), the darkening needs at most 60 % and the lightening at most 60 %.
Examples:

| Accent | `--accent-on` | `--accent-text` | `--accent-text-dark` |
|---|---|---|---|
| `#0b5cad` (built-in blue) | white | `#0b5cad` (0 %) | `#6095ca` (35 %) |
| `#c64600` (dev stack) | white | `#bc4200` (5 %) | `#d77e4d` (30 %) |
| `#f59e0b` (amber) | black | `#935f07` (40 %) | `#f59e0b` (0 %) |
| `#ffff00` | black | `#666600` (60 %) | `#ffff00` (0 %) |

Mixing is per gamma-encoded channel, rounded, which is `color-mix(in srgb, …)`, the same arithmetic the
contrast test already uses. The stylesheet stays computed per request from the stored theme and is never
stored, so its ETag and `?v=` change with the accent as before.

Rejected: a lower threshold (3:1). It still refuses yellow and light colours, and white button text at
3:1 is below AA for body-size text. Rejected: computing contrast in CSS (`contrast-color()`). It is not
available in current Firefox or Safari releases.

### 2. Consumers read the variables

- **Sign-in pages** (`idp.css`, `body.accent`): `--color-on-primary: var(--accent-on)`,
  `--color-primary-hover: var(--accent-hover)`, `--color-link` and `--color-on-subtle:
  var(--accent-text)`; in dark mode `var(--accent-text-dark)`. The fill stays `var(--accent)`.
- **Admin app** (kit `_tokens.scss`): light `--color-primary: var(--accent, …)`,
  `--color-primary-hover: var(--accent-hover, …)`, `--color-primary-text` and `--color-link:
  var(--accent-text, …)`, and a new `--color-on-primary: var(--accent-on, var(--white))`. Dark:
  `--color-primary`, `--color-primary-text` and `--color-link: var(--accent-text-dark, #7ab4ff)`. Dark
  text `#0e1116` on that fill has at least the 4.5:1 it has against `#232932`, which is lighter. The dark
  hover is `color-mix(in srgb, var(--accent-text-dark), white 30%)`. The fallbacks are today's literals,
  so the profile app and an unthemed admin are unchanged.
- Button text in the kit (`_forms.scss:82`, `admin/src/styles.scss:91-92`) moves from
  `--color-text-inverse` to `--color-on-primary`.
- **Logos:** the top bar and the admin drawer draw the logo in `--color-primary-text`, not
  `--color-primary`, so `#f59e0b` gives a `#935f07` logo on the white bar. The sign-in pages already use
  the link colour.
- **Preview** (`theme-preview.ts`): the button text is computed in TypeScript with the same rule
  (white if ≥ 4.5:1, else black). That is about ten lines of luminance code, kept next to the preview.

The variable names are a contract between `theme.go`, `idp.css` and the kit. A Go test asserts that the
stylesheet emits all five, and the kit's comment names `theme.go`.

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

Rejected: keeping only the native input. Its popup cannot be closed by the page. Rejected: a custom
gradient picker, which is a lot of code for what the hex field and "More colours…" already cover.

## Risks / Trade-offs

- [Light-scheme links of formerly valid accents may move slightly darker (`#c64600` → `#bc4200` text)]
  → only where the old shade did not reach 4.5:1 on a hovered row or tint. That is a fix, not a change of
  look.
- [Dark-scheme admin primary under an accent changes from accent + 60 % white to the smallest lightening
  that works (`#c64600`: `#d77e4d` instead of `#e8b599`)] → more of the accent's colour, still ≥ 4.5:1.
- [Black text on very light accents is a strong look] → the owner asked for any colour. Black is the only
  choice that holds 4.5:1 for all of them.
- [Three consumers depend on five variable names] → one Go test on the emitted names; the fallbacks keep
  an old stylesheet harmless.
