## Why

Two complaints from the owner while choosing an accent in the dev stack:

1. **"Don't fail on low contrast (or do a lower threshold)."** Today an accent is refused unless white text
   on it reaches 4.5:1 (theming "Accent contrast"). `#f59e0b` (amber) is refused with "white text on
   #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed", and so is almost every light or mid
   colour: yellow, light orange, sky blue, mint. That rule rejects valid brand colours.
   The cause is in the pages, not the colour: they always put *white* text on the accent and always use
   fixed `color-mix` percentages for the text shades, both of which only work for dark accents.
2. **"For the colour: pick and close on click."** The accent swatch in the Theming section is the
   browser's `<input type="color">`. In Chrome its popup stays open while you click around in it, so
   choosing a colour takes a click into the popup and another click outside it.

## What Changes

- **Every `#rrggbb` accent is accepted.** Only the syntax is checked (API, settings file,
  `IDP_SETTING_ACCENT`).
- **The idp picks the text colour on accent fills.** White where white reaches 4.5:1, otherwise black. Black
  reaches at least 4.58:1 on any colour where white falls short. `#f59e0b` gets black button text.
- **The idp computes the text shades.** `/theme/{key}.css` gains `--accent-on` (text on fills),
  `--accent-hover`, `--accent-text` (light scheme: the accent darkened only as far as needed for 4.5:1
  on the page, a hovered row and the accent's tint) and `--accent-text-dark` (dark scheme: lightened as far
  as needed). The sign-in pages (`idp.css`) and the admin app (the kit's tokens) use these instead of fixed
  mixes. Dark accents that passed before keep their look: `#0b5cad` needs no darkening.
- The top bar's logo is drawn in the text shade, so a light accent's logo stays visible on a white bar.
- **The accent picker is a popover of preset colours.** A click on a preset sets the hex field and closes
  it; Escape and a click outside close it too. "More colours…" opens the browser's own picker for anything
  else, and the hex field stays.
- The admin preview puts the same text colour on its button (black on `#f59e0b`).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `theming`: "Accent contrast" (accept every accent; the text colour on fills and the shades are derived
  so that contrast holds), "Themed pages" (text on fills follows that rule instead of always white).
- `admin-ui`: "Theme editing" (the picker: presets, one click picks and closes; the light accent is saved,
  no longer refused), "Admin app accent" (shades and text colour come from the stylesheet; the light-accent
  case).
- `platform`: "Settings configuration" (a light accent configured is accepted; a malformed one still
  stops the start).

## Impact

- `backend/internal/directory/theme.go` (syntax-only `normalizeAccent`), `backend/internal/web/theme.go`
  (`css()` emits the derived values), `backend/internal/web/static/idp.css` (`body.accent` reads them).
- `frontend/projects/kit/src/styles/_tokens.scss`, `_forms.scss`, `top-bar.ts`, `admin/src/styles.scss`,
  `admin/src/app/sidebar.ts`, `theme-editor.ts` (picker), `theme-preview.ts` (text colour).
- Tests: `directory/theme_test.go`, `web/theme_contrast_test.go` (now over every accent), `web/theme_test.go`,
  `web/admin_theme_test.go`, `config/settings_test.go`, `theme-editor.spec.ts`, `theme-preview.spec.ts`.
- Docs: `docs/users/theming.md`, `docs/admin/preconfigured-settings.md`, `docs/admin/troubleshooting.md`.
- No storage, migration or dependency change.
