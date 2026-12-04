## Why

A sign-in page whose theme has no logo shows the *built-in mark* followed by the *wordmark*. The built-in
mark is the small PicoIDP mark (`docs/brand/pico-mark-small.svg`), inlined in `layout.html` and drawn in
the text colour, nearly black. The *wordmark* is the theme's name text: `PicoIDP` when nothing is stored,
`ACME` in the dev seed. A *theme* is the set of sign-in page values (wordmark, heading, message, accent,
logo, background) stored for the default and optionally per client. Wherever a client's theme leaves a
field empty, the default's value applies, and failing that the *built-in look*.

The development stack shows the difference side by side. `wiki` sets no logo of its own, so it inherits the
default theme's logo, which the seed draws (`drawLogo` in `backend/scripts/seed/plan.go`): a blue rounded
square with a white ring, and three bars to its right standing in for a name. That logo reads as "a
placeholder company logo" and picks up the theme's colour. The built-in mark plus the text `PicoIDP`
reads as the identity provider advertising itself on someone else's sign-in page. The owner wants the
drawn logo as the built-in default: an installation that has not uploaded a logo looks unbranded, not
PicoIDP-branded. The owner also wants the same logo in the profile and admin apps' top bars instead
of the PicoIDP mark.

## What Changes

- A **built-in logo**, master file `docs/brand/builtin-logo.svg` in `currentColor`, so it can be rendered
  in any colour (inline by CSS `color`, as a file by replacing one word), drawn in one colour: the seed's box (a rounded square with a ring
  cut out of it) and the PicoIDP mark's three rounded bars.
- With no logo in the merged theme, the sign-in page header shows the built-in logo in the accent's link
  shade. In the light scheme that is the accent itself: `#0b5cad`, the built-in accent, when none is set,
  and `#c2410c` for a client like `crm` with its own accent. In the dark scheme it is the lightened accent
  links use, so a dark accent stays visible.
- The built-in logo **replaces both the mark and the wordmark text**, as an uploaded logo does today. The
  wordmark stays the page title (`Sign in · ACME`) and becomes the logo's text alternative (`aria-label`
  on the header link, as now).
- The admin app's theme preview draws the same built-in logo instead of its CSS mark and wordmark.
- **BREAKING (looks only):** a deployment that relies on the header showing its wordmark as text, with no
  logo uploaded, now shows the placeholder logo instead. Uploading a logo restores a named header.
- The profile and admin apps' top bars, and the admin sidebar's narrow-screen drawer, show the built-in
  logo in the apps' primary colour instead of the PicoIDP mark. The bars stay logo-only, with no product name as text.
- The favicons and the PicoIDP files in `docs/brand/` stay as they are.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `theming`: "Themed pages": the header shows the theme's logo or else the built-in logo in the accent,
  never the wordmark as text; the wordmark is the title and the text alternative. Its scenarios "Logo
  replaces the mark" and "Wordmark without logo" change accordingly.
- `admin-ui`: "Theme preview": the preview shows the logo or else the built-in logo (not the built-in
  mark followed by the wordmark); the "Nothing stored" scenario changes.

## Impact

- `backend/internal/web/templates/layout.html`: the `{{else}}` branch of the header.
- `backend/internal/web/static/idp.css`: `.brand-mark` replaced by a rule for the built-in logo.
- `backend/internal/web/theme_test.go`, the golden pages under `backend/internal/web/testdata/golden/`
  that show the header.
- `frontend/projects/admin/src/app/theme-preview.ts` and its spec.
- `frontend/projects/kit/src/top-bar.ts` (both apps' top bar), `frontend/projects/admin/src/app/sidebar.ts`.
- `docs/users/theming.md`.
- `docs/brand/builtin-logo.svg` and `README.md`; a drift check in `backend/scripts/check.sh`.
- No API, storage, migration, configuration or dependency changes.
