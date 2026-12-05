---
title: "Theming"
description: "Branding the sign-in pages: wordmark, heading, message, accent colour, logo and background, by default and per application."
order: 9
---

## What can be themed

Theming changes the look of the idp's **sign-in pages**: sign-in, the second step, sign-up, password
reset, sign-out, and the error and notice pages. It does not change My profile or the admin app.

| Field | Where it shows | Rules |
|---|---|---|
| Wordmark | Every page title (`Sign in · ACME`) and the header logo's text alternative; not shown as text | Plain text, one line, at most 40 characters |
| Heading | Replaces "Sign in" on the sign-in page | Plain text, one line, at most 80 characters |
| Message | Under the heading on the sign-in page, line breaks kept | Plain text, at most 500 characters |
| Accent | Buttons, links and the focus ring; lighter and darker shades are derived from it. The default theme's accent also colours the administration (from its next load), not My profile | `#` and six hex digits; any colour |
| Logo | The page header, in place of the built-in logo; the wordmark is its text alternative. My apps and the admin Overview show the client's own [logo](/docs/users/applications/#logo) instead | PNG, JPEG or WebP, upload ≤ 2 MiB; scaled down to fit 512 × 128 |
| Background | Fills the page behind the sign-in card (darkened in dark mode) | PNG, JPEG or WebP, upload ≤ 2 MiB; scaled down to fit 2560 × 1600, stored as JPEG |

Texts are always shown as text: `<b>ACME</b>` appears literally, with the angle brackets. Invisible
formatting characters (such as right-to-left overrides) are refused.

**Any accent colour works; the idp keeps text readable.** Button text on the accent is white where
white is readable on it, otherwise black: `#f59e0b` (amber) gets black button text. Links, the logo
and the other lines and marks drawn in the accent use its text shade, the accent darkened (in dark mode
lightened) only as far as needed to stay readable on the page: `#0b5cad` keeps its colour, `#f59e0b`
becomes `#935f07` for links. The administration follows the same rule.

Without any theme, the pages show the built-in look: the built-in logo (a rounded square with a ring
and three bars, a placeholder for your own), the heading "Sign in", the accent `#0b5cad`, and the title
`Sign in · PicoIDP`.

**Without a logo the header shows the built-in logo, never the wordmark as text.** It is drawn in the
accent's text shade (above), so a client with its own accent gets the logo in its colour.
To show your name in the header, upload a logo. The built-in logo is also available as an SVG in any
colour: `docs/brand/builtin-logo.svg` in the repository, drawn in `currentColor`.

## Default theme and client themes

There is one **default theme** (**Settings › Theming**, needs `write` on the root folder to change)
and each client may have **its own** (the client's **Theming** tab, needs `write` on the client).

A page shows the client's theme **merged field by field over the default**: whatever the client sets
wins, anything it leaves empty comes from the default, and anything empty in both shows the built-in
look.

Example, as the development data sets it up:

| Field | Default theme | crm's theme | crm's sign-in page shows |
|---|---|---|---|
| Wordmark | `ACME` | — | `ACME` (title `Sign in · ACME`) |
| Heading | `Sign in to ACME` | `Sign in to Sales CRM` | `Sign in to Sales CRM` |
| Message | `Use your company account.` | — | `Use your company account.` |
| Accent | `#0b5cad` | `#c2410c` | orange `#c2410c` |
| Logo | blue ACME logo | orange logo | crm's logo |
| Background | — | — | none |

### Which pages get a client's theme

A page uses a client's theme when it is clearly part of signing in to that client: the sign-in page
and the second step and the email confirmation ("Confirm your address") reached from that client's
sign-in, sign-up started from it (including the page
the emailed link opens), and the sign-out confirmation when the client sent the user there. Every other
page uses the default theme; notably:

- signing in to **My profile** or the admin app;
- **Forgot your password?** and the reset page, even when reached from a client's sign-in;
- the page the link in an email confirmation message opens (often on another device);
- any page naming a client that does not exist.

## Editing a theme

The Theming section shows each field in the same place whether you view or edit it, and a live
**preview** of the sign-in card as it will look, merged with the default.

- **Texts and the accent** are changed together: Edit, change, Save (or Cancel). The swatch next to
  the accent opens a choice of colours: one click picks a colour and closes it (so do Escape and a
  click outside). "More colours…" opens the browser's own colour picker, and the hex can always be
  typed.
- **On a client**, each text and the accent has a toggle: on, the client uses its own value; off, it
  inherits. A field that inherits shows the value that applies, marked as the default's or as
  built-in. Switching the toggle on starts from that value, ready to be changed.
- **Logo and background** are uploaded and removed at once, without Edit/Save, and shown as
  thumbnails. Removing asks for confirmation. Uploading while you are editing texts keeps your unsaved
  edits.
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
settings file that can also set client themes). Such a field shows a lock and where it is set, and
cannot be changed or uploaded in the admin app. If every field of a section is fixed, the section
offers no Edit.

## Changes are recorded

Every change is recorded as "Theme changed": on the client, or on the root folder for the default
theme, with each changed field's old and new value. Images are recorded by format, size and pixel
size, never their content. A theme deleted along with its client is recorded only by the client's
deletion.

> **Caveat:** Images and stylesheets of themes are public: anyone can fetch them without signing in.
> Do not put anything confidential in a logo or background.
