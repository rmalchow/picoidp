## Why

Without a wordmark the top bars showed the card alone: the product's name was nowhere on the page but in
the tab title. The brand guidelines say "lockup first" wherever there is room for the name beside the card.
The owner: fall back to the icon and the wordmark in one where no wordmark is configured; a configured
wordmark keeps the card with that text beside it.

## What Changes

- New `docs/brand/builtin-lockup.svg`: `picoidp-punch-lockup.svg` in `currentColor`, its card line identical to
  `builtin-logo.svg`'s; inlined verbatim (guarded by `check.sh`) in the sign-in pages' layout, the kit's new
  `BrandLockup` and the built-in docs' header.
- Top bar, all three places and the admin theme preview: a theme's logo, else the card with the theme's wordmark,
  else the lockup in the accent's shade. The lockup stays on a narrow window (it is the logo, not text).
- The apps' top bar sets "Administration" beside the lockup on the name's baseline: the lockup's box ends at the
  name's baseline (y 17.22 of 23.136) and the card hangs into a margin below, so the bar can align on
  baselines without depending on the font's metrics. Centring both, as before, left them a pixel or two apart.
- One baseline everywhere (owner: "baseline alignment has to work for both PicoIDP and <custom> in both fonts"):
  the card beside a wordmark ends at the same baseline, so a theme's wordmark sits where "PicoIDP" would; an
  uploaded logo sits in a box one cap height (0.72em) tall that ends on the baseline and is centred on it, so
  centred on the capitals. Measured in Chromium with a zero-size marker at each text's end: 0.00 px between
  the name, the wordmark and "Administration", in Roboto Condensed and Noto Sans; the logo's centre 0.00 px
  from the capitals' middle. The sign-in pages, the apps and the admin theme preview follow the same rule.
- The wordmark's line height is 1.3, not 1: its hidden overflow (for the ellipsis) cut descenders ("Sign-in").
- Rejected: the name as tall as the card (owner: too big); the outlined name as a separate element beside the card (two things to keep in step, and the gap
  would no longer be the lockup's); typed "PicoIDP" in the UI font (not the brand's letters).

## Capabilities

### Modified Capabilities

- `theming`: Themed pages
- `profile`: Profile app
- `admin-ui`: Theme preview, Admin app accent

## Impact

`layout.html`, `idp.css`, 45 golden pages; `kit/src/brand-mark.ts`, `kit/src/top-bar.ts`, `kit/src/index.ts`,
`admin/src/app/theme-preview.ts`; `docs/site` header; `backend/scripts/check.sh`; `docs/brand`. No API or data.
