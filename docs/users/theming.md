---
title: "Theming"
description: "Branding the sign-in pages: wordmark, heading, message, accent colour, font, corners, shadow, top bar, logo plate, logo and background, by default and per application."
order: 9
---

## What can be themed

Theming changes the look of the idp's **sign-in pages**: sign-in, the second step, sign-up, password
reset, sign-out, and the error and notice pages. The default theme also brands My profile and the admin app:
their accent, their font and their top bar's logo and wordmark (from their next load). The sign-in pages and the apps
share one top bar: the logo on the left (on a phone the logo alone), and once signed in the account menu on the right.

| Field | Where it shows | Rules |
|---|---|---|
| Wordmark | Every page title (`Sign in · ACME`), the top bar logo's text alternative, and text beside the logo in the top bar (not on a phone). The default theme's wordmark also shows in the apps' top bar | Plain text, one line, at most 40 characters |
| Heading | Replaces "Sign in" on the sign-in page. Shown as written in every language: leave it empty to keep the built-in heading, which follows the page's language | Plain text, one line, at most 80 characters |
| Message | Under the heading on the sign-in page, line breaks kept; shown as written in every language | Plain text, at most 500 characters |
| Accent | Buttons, links and the focus ring; lighter and darker shades are derived from it. The default theme's accent also colours My profile and the administration (from their next load) | `#` and six hex digits; any colour |
| Font | The text of every page: **Roboto Condensed** (the built-in font) or **Noto Sans**, wider and rounder. The default theme's font is also the apps' | One of the two |
| Corners | How round the card, fields and buttons of the sign-in pages are: **Square**, **Small**, **Medium** (built-in), **Large** or **Round** (pill-shaped fields and buttons). The apps keep their own | One of the five |
| Shadow | The sign-in card's shadow: **None**, **Soft** (built-in) or **Strong** | One of the three |
| Top bar | The colour of the top bar on the sign-in pages and in the apps: **Follow the colour scheme** (built-in: white in light mode, dark grey in dark mode), **Dark** (dark in both modes) or **Accent** (the accent colour, with white or black text, whichever reads better). The page below keeps its colour scheme | One of the three |
| Logo plate | Whether the logo sits on a light plate in the top bar: **None** (built-in) or **Light**. A plate is drawn only on a dark or accent bar, and on a bar that follows the colour scheme in dark mode; a dark logo on a dark bar needs **Light** | One of the two |
| Organisation logo | The top bar, in place of the built-in logo, at most 2rem high and 10rem wide; on a light plate where the logo plate says so. The default theme's logo also heads the apps' top bar. My apps and the admin Overview show the client's own [logo](/docs/users/applications/#logo) instead | PNG, JPEG or WebP, upload ≤ 2 MiB; scaled down to fit 512 × 128 |
| Background | Fills the page behind the sign-in card: either one of the included backgrounds, drawn in the accent colour (**Plain**, **Aurora** (built-in: the accent and its opposite colour glowing on a sky of a third colour), **Gradient**, **Dots**, **Grid**, and the bolder **Spectrum**, a rainbow from the accent to its opposite colour, and **Deep**, dark in both schemes). **Dots** and **Grid** have patches of brighter dots or lines that seem to stand off the page, arranged differently on every page load; or your own image, shown as it is, with a soft glow under the card (darker in light mode, lighter in dark mode). Choosing one replaces the other | An included background, or PNG, JPEG or WebP, upload ≤ 2 MiB; scaled down to fit 2560 × 1600, stored as JPEG |

**Languages.** Both fonts cover Latin (with Central European and Vietnamese letters), Cyrillic and
Greek. Hebrew is drawn in Noto Sans Hebrew whichever font is chosen; a browser downloads only the
parts of the fonts a page shows, so an English page loads no Hebrew font. Chinese, Japanese, Korean
and other scripts use the system's fonts, which every desktop and phone ships.

Texts are always shown as text: `<b>ACME</b>` appears literally, with the angle brackets. Invisible
formatting characters (such as right-to-left overrides) are refused.

**Any accent colour works; the idp keeps text readable.** Button text on the accent is white where
white is readable on it, otherwise black: `#f59e0b` (amber) gets black button text. Links, the logo
and the other lines and marks drawn in the accent use its text shade, the accent darkened (in dark mode
lightened) only as far as needed to stay readable on the page: `#0b5cad` keeps its colour, `#f59e0b`
becomes `#935f07` for links. The administration follows the same rule.

Without any theme, the pages show the built-in look: the built-in lockup (the card and the name PicoIDP,
in the accent), the heading "Sign in", the accent `#0b5cad`, and the title
`Sign in · PicoIDP`.

**The top bar always shows a logo: yours, else the built-in one; the wordmark beside it only when you
set one.** With a wordmark and no logo, the bar shows the built-in card with your wordmark beside it; with
neither, the built-in lockup, card and name PicoIDP in one. The wordmark sits on the baseline the name has
in the lockup, in any font, and your logo is centred on the wordmark's capitals. The built-in logo and
lockup are drawn in the accent's text shade (above), so a client with its own accent gets them in its colour.
The bar stays opaque over a background image. The built-in logo is also available as an SVG in any
colour: `docs/brand/builtin-logo.svg` in the repository, drawn in `currentColor`.

## Default theme and client themes

There is one **default theme** (**Settings › Theming**, needs `write` on the root folder to change)
and each client may have **its own** (the client's **Theming** tab, needs `write` on the client).

A page shows the client's theme **merged field by field over the default**: whatever the client sets
wins, anything it leaves empty comes from the default, and anything empty in both shows the built-in
look.

**The default decides which fields clients may override.** Each field of the default theme has a
"Clients may override" switch; all six are on unless switched off. A field switched off is **locked**:
a client cannot set it, and every client's sign-in page shows the default's value for it. A value a
client already had before the lock is **kept but has no effect**: the client's Theming tab names it
("crm's own organisation logo has no effect") and offers to clear it. Switching the field back on brings that value
back without anyone setting it again.

Example, as the development data sets it up:

| Field | Default theme | crm's theme | crm's sign-in page shows |
|---|---|---|---|
| Wordmark | `ACME` | — | `ACME` (title `Sign in · ACME`) |
| Heading | `Sign in to ACME` | `Sign in to Sales CRM` | `Sign in to Sales CRM` |
| Message | `Use your company account.` | — | `Use your company account.` |
| Accent | `#0b5cad` | `#c2410c` | orange `#c2410c` |
| Logo | blue ACME logo | orange logo | crm's logo |
| Background | — | — | Aurora, in orange |

### Which pages get a client's theme

A page uses a client's theme when it is clearly part of signing in to that client: the sign-in page
and the second step and the email confirmation ("Please confirm your email address") reached from that client's
sign-in, sign-up started from it (including the page
the emailed link opens), and the sign-out confirmation when the client sent the user there. Every other
page uses the default theme; notably:

- signing in to **My profile** or the admin app;
- **Forgot your password?** and the reset page, even when reached from a client's sign-in;
- the page the link in an email confirmation message opens (often on another device);
- any page naming a client that does not exist.

The application's logo and name at the top of the card are **not** part of the theme: they take no
colour from it, and are shown only when the page belongs to a valid sign-in request of a registered
client (its client id and one of its redirect URIs), never just because a page uses its theme.

## Editing a theme

The Theming section shows each field in the same place whether you view or edit it, so nothing moves
when you click Edit, and a live **preview** of the sign-in card as it will look, merged with the
default. A client's preview also shows the client's logo and name at the top of the card,
as its users see it; the default theme's preview does not. **Light** and **Dark** below the preview
switch it between the two colour schemes; it starts in the one the admin app shows.

- **Every change goes through Edit, Save (or Cancel)**, images included. The swatch next to the
  accent opens a choice of colours: one click picks a colour and closes it (so do Escape and a click
  outside). "More colours…" opens the browser's own colour picker, and the hex can always be typed.
- **Fields without an own value follow the default.** On a client, a field it does not set shows the
  value that applies instead (the default's, else the built-in one) in a dashed outline with muted
  text and background; an accent's swatch and an image are faded the same way. Own values look like
  ordinary fields. While editing, type into a following field (it starts from the value shown) or pick
  an accent or image to make it the client's own; merely clicking into it changes nothing. A field
  with an own value has a **reset** button (↺, "Use the default") right of it while editing: the field
  then follows the default again, from Save on. Emptying a text field and leaving it does the same. A value typed equal to the default's stays the
  client's own and no longer follows later changes of the default.
- **On the default**, empty fields show the built-in look the same way. A column of switches headed
  **Clients may override** says, per field, whether clients may set it; they are changed and saved
  with the section.
- **A locked field** (one the default does not let clients override) shows the default's value in the
  same following look on the client, cannot be changed, and has a lock right of it. A value the
  client kept from before the lock is named under the row; while editing, **Clear** empties it on Save.
- **Corners, shadow, top bar and logo plate** are rows of buttons, like the font: the chosen one is marked.
- **Background** shows the seven included backgrounds as tiles, drawn in the accent being edited,
  above the image's box. Choosing a tile drops the uploaded image on Save, and uploading an image
  deselects the tiles.
- **Logo and background** are shown as thumbnails, each in a box as wide as the text fields, with
  Upload (and, on the default, Remove) inside it while editing; an image dropped on the box counts as
  uploaded. A client removes its own image with
  the reset button. A picked image shows at once in the thumbnail and the preview but is sent only on
  **Save**; Cancel discards it. A file that is not PNG, JPEG or WebP, or larger than 2 MiB, is refused
  as soon as you pick it.
- **Save sends up to three requests**: each changed image (logo, then background), then the texts.
  If one is refused, Save stops there: the refusal is shown at its field, what was saved before it
  stays saved (a notice says what), and the rest stays being edited.
- A refused value is shown at its field.

A theme whose fields are all empty is removed; the client then simply follows the default.

## Images

- The idp re-encodes uploaded images: it decodes them, scales them down (never up), and stores only
  its own output, so metadata such as camera or location data is dropped.
- A logo is stored as JPEG if uploaded as JPEG, otherwise as PNG (use PNG for a logo with transparency).
  A 2000 × 400 PNG becomes 512 × 102.
- A background is always stored as JPEG.
- Very large images (over 8192 pixels on a side or about 12.5 megapixels in all) are refused even if
  the file is small.

## Settings fixed by configuration

Your operator can fix theme fields in the configuration (for example `IDP_SETTING_ACCENT`, or a
settings file that can also set client themes). Such a field shows a lock, "Set by configuration", and
cannot be changed or uploaded in the admin app. A configured `theme_overridable` fixes the whole
"Clients may override" column (the lock then sits in its header). If every field of a section is
fixed, the section offers no Edit.

## Changes are recorded

Every change is recorded as "Theme changed": on the client, or on the root folder for the default
theme, with each changed field's old and new value, and the fields clients may override as the old
and new list. Images are recorded by format, size and pixel size, never their content. A Save that
changes a logo and a text records one entry per request: one per image, one for the texts. A theme deleted along with its client is recorded only by the client's
deletion.

> **Caveat:** Images and stylesheets of themes are public: anyone can fetch them without signing in.
> Do not put anything confidential in a logo or background.
