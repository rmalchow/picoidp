# PicoIDP brand

| File | Use |
|------|-----|
| `pico-logo.svg` | Mark and name, for large sizes (docs, README, slides) |
| `pico-logo-dark.svg` | The same in `#e6e6e6`, for dark backgrounds (the README in dark mode) |
| `pico-wordmark.svg` | The name with the mark as its "o" |
| `pico-mark.svg`, `pico-icon.svg` | Mark and icon at large sizes: square corner radius 10 of 100 |
| `pico-mark-small.svg`, `pico-icon-small.svg` | Below ~48 px (favicons): corner radius 24, so the rounding still reads |
| `builtin-logo.svg` | The built-in logo: the apps' top bars and the sign-in pages when no theme logo is set |

One colour, `#1a1a1a`; the favicons use the accent `#0b5cad`.

`builtin-logo.svg` is drawn in `currentColor` and nothing else. Inline, CSS `color` picks the colour
(the theme's link shade on the sign-in pages, the primary colour in the apps). As a file, replace the
one word and rasterise, for example:

```sh
sed 's/currentColor/#c2410c/' docs/brand/builtin-logo.svg | magick -density 600 -background none svg:- -resize 512x128 logo.png
```

Its four shape lines are copied verbatim into `backend/internal/web/templates/layout.html`,
`frontend/projects/kit/src/top-bar.ts`, `frontend/projects/admin/src/app/sidebar.ts` and
`frontend/projects/admin/src/app/theme-preview.ts`; `backend/scripts/check.sh` fails when a copy differs.
