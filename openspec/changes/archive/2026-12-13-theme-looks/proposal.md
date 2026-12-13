## Why

The sign-in pages are the first thing anyone sees of PicoIDP: in the demo at test.picoidp.dev, in the
screenshots on AlternativeTo and in every fresh install. With nothing configured they show a white card
on a flat light grey page (`--color-bg: #f6f7f9`) with a faint blue glow at the top. The owner's words:
"the first impression is very plain". A theme can already change the wordmark, heading, message, accent,
font, logo and a background *image*, but an administrator who wants a livelier page has to find or make
an image first, and nothing about the card's shape can be changed at all.

The owner's decisions (2026-12-13):

- Ship **predefined backgrounds** with the binary. A theme picks **either** one of them **or** an
  uploaded image, never both.
- Do **not** add the logo to the card's header: the card already carries the client band ("Signing in
  to Company Wiki") and the account chip ("alice"), a third mark there says nothing new.
- Let a theme adjust a few **design tokens**, "especially the rounding, and maybe some shadows", with
  a **preview**. A free-form CSS editor was discussed and set aside: class names would become a public
  API that every template change can break, and custom CSS on the sign-in page can hide what a user
  needs to see (which application they are signing in to, the consent list).

## What Changes

- **New theme field `background_preset`**: one of `plain`, `aurora`, `gradient`, `dots`, `grid`, `spectrum`, `deep`, empty
  meaning "inherit". Every preset is drawn by `idp.css` from the accent colour, in both colour schemes;
  none loads an image. It is the other half of the existing *background*: storing a preset removes the
  theme's uploaded background image, uploading a background image clears the preset, in the same
  transaction and the same audit event. "Clients may override" keeps one toggle, `background`, which
  covers both halves.
- **The built-in background becomes `aurora`**: soft clouds of the accent colour and two neighbouring
  hues. The flat look of 0.7.0 stays available as `plain`.
- **New theme fields `corners` and `shadow`**: `corners` one of `square`, `small`, `medium` (built-in),
  `large`, `round`; `shadow` one of `none`, `soft` (built-in), `strong`. They set the radii of the card,
  fields and buttons and the card's shadow on the sign-in pages only; the profile and admin apps are
  unchanged.
- The three are ordinary theme fields everywhere else: merged client-over-default, lockable (`corners`
  and `shadow` get their own toggles), configurable (`default.background_preset`, `IDP_SETTING_CORNERS`,
  …), returned and patched by the admin API, audited in `theme.update`. One migration adds three
  columns to `settings` (`00015_theme_looks`, all three dialects).
- **Admin Theming section**: the Background row offers the seven presets as small tiles drawn like the
  page, plus the upload; two new rows choose Corners and Shadow; the preview draws all three.

## Capabilities

### Modified Capabilities

- `theming`: Themes (three fields, the background's two halves), Themed pages (presets, corners,
  shadow, the new built-in background), Theme changes audited (nine overridable fields; a preset
  replacing an image).
- `admin-api`: Theme administration (the three fields in `GET`/`PATCH`; a preset and an image replace
  each other).
- `admin-ui`: Theme editing (the Background row's tiles, Corners and Shadow rows), Theme preview.

## Impact

- `backend/migrations/{sqlite,postgres,mysql}/00015_theme_looks.sql`
- `backend/internal/directory/{theme,settings,configured}.go`, `backend/internal/config/settings.go`
- `backend/internal/web/{theme,admin_theme}.go`, `templates/layout.html`, `static/idp.css`
- `frontend/projects/admin/src/app/{admin-api,login-theme,theme-editor,theme-preview}.ts`
- `i18n/*/admin.json` (the new labels in all seven languages)
- `docs/users/theming.md`, `docs/admin/configuration.md`
- Every server-rendered page's `<body>` gains three classes, so the golden pages are regenerated.
