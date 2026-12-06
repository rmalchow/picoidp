## Why

The designer persona review (`findings/persona-designer.html`, Nadia Ferreira) found the sign-in pages'
header and the apps' top bar to be two different things: on a page with a background image the header was
a frosted, rounded plate as wide as the window holding one small logo (D-06); signed in, it showed the
user's name and "Sign out" as two bare text links that come and go (D-23), and not on every page (the
recovery codes page had none); the theme's wordmark was never visible (D-02); uploaded logos had no
dark-mode treatment (D-03); on a phone the card floated mid-screen under a dead band and jumped when an
error appeared (D-12); and errors stood above the page heading, away from the field they were about (D-24).

The owner's decision: the sign-in pages' header becomes the apps' top bar.

## What Changes

- **One bar, one written spec, two drawings.** `layout.html`'s `<header class="top">` is drawn to the
  kit's `top-bar.ts` values: 3.25rem high (`--topbar-height`), padding `0 1rem` (`0 .75rem` below
  40rem), a 1px bottom border, no shadow, opaque `--color-topbar-bg` also over a background image (the
  frosted plate goes), full window width. The pages share no code with the Angular kit; instead the tokens
  carry the same names and values in `idp.css` and the kit's `_tokens.scss`, and `backend/scripts/check.sh`
  compares them, as it already compares the copies of the built-in logo. Rejected: serving the kit's CSS to
  the sign-in pages (a build dependency of the binary's pages on the frontend build, for a dozen lines).
- **Brand rule, both bars** (replaces apps-use-theme's "a wordmark without a logo shows the wordmark
  alone"): the logo is always shown, the theme's or else the built-in PicoIDP mark; the wordmark stands
  beside it, 17px bold, only when a theme sets one, and is hidden below 40rem. Four cases:

  | Theme sets | Bar shows |
  |---|---|
  | logo + `ACME` | logo, "ACME" |
  | only `ACME` | PicoIDP mark, "ACME" |
  | only a logo | logo (alt "PicoIDP"), no text |
  | nothing | PicoIDP mark, no text |

  The text "PicoIDP" is never drawn as a fallback: it stays the title's and the logo's text alternative
  (`.Theme.Wordmark`); the template shows `.Theme.WordmarkText`, empty when unset, as the API's
  `brand.wordmark` already is. In dark mode an uploaded logo gets a light plate (`--logo-plate`).
  The admin theme preview draws the same bar.
- **Account menu.** Signed out the bar's right is empty. Signed in it holds the apps' avatar button
  (avatar or initials, name, chevron) opening "My profile" and "Sign out" through `<details>`/`<summary>`,
  since the pages run no script but the passkey and recovery-copy scripts. Every page rendered for a
  signed-in request carries it: `page` puts the request's session in the context for `render`, and the
  recovery codes page is drawn for the session its response starts. Not on `/attributions`, which the
  platform spec keeps the same for every visitor (it looks no session up).
- **Card placement.** The card stays centred below the bar; below 30rem it starts right under the bar.
- **Errors (D-24).** The `messages` block moves from `layout.html` into each page after its heading and
  lede; a handler names the input an error is about (`view.Field`), which gets `aria-invalid="true"`,
  `aria-describedby="error"` and the error colour.

## Capabilities

### Modified Capabilities

- `authentication`: new "Page top bar" and "Form errors".
- `theming`: "Themed pages" (brand rule, dark plate, opaque bar over a background).
- `admin-ui`: "Theme preview" (the bar with the wordmark).
- apps-use-theme's open deltas (`profile` "Profile app", `admin-ui` "Admin app accent") carry the new brand
  rule.

## Impact

- `backend/internal/web/templates/*.html`, `static/idp.css`, `web.go`, `theme.go`,
  `enrol.go`, `code.go`, `pages.go`, `mfa.go`, `me.go`; `backend/scripts/check.sh`.
- `frontend/projects/kit/src/{brand-mark,top-bar}.ts`, `styles/_tokens.scss`;
  `admin/src/app/{login-theme,theme-preview}.ts` and specs.
- `docs/users/theming.md`, `docs/brand/README.md`. No API, data or setting change.
