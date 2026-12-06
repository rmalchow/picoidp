# PicoIDP brand

| File | Use |
|------|-----|
| `picoidp-punch-lockup.svg`, `-dark.svg` | The card with the name beside it: README, docs, slides |
| `picoidp-punch-bold.svg`, `-dark.svg` | The card alone: the rounded square with its punched slot |
| `picoidp-tag.svg`, `-dark.svg` | The card with the name inside it (not used by the app) |
| `favicon.svg` | The mark, switching to the dark shade under `prefers-color-scheme: dark`; copied to `backend/internal/web/static/`, which serves it to the pages and both apps |
| `builtin-logo.svg` | The card in `currentColor`, the built-in logo: the sign-in pages' and the apps' top bars when the theme sets no logo |

Accent `#0b5cad`, dark shade `#5b9be0`.

`builtin-logo.svg` is drawn in `currentColor` and nothing else. Inline, CSS `color` picks the colour
(the theme's link shade on the sign-in pages, the primary colour in the apps). As a file, replace the
one word and rasterise, for example:

```sh
sed 's/currentColor/#c2410c/' docs/brand/builtin-logo.svg | magick -density 600 -background none svg:- -resize 256x256 logo.png
```

Its one shape line (the card, its slot cut with `evenodd`: no mask, no id) is copied verbatim into `backend/internal/web/templates/layout.html`,
`frontend/projects/kit/src/brand-mark.ts` (the apps' `<idp-brand-mark>`) and `docs/site/src/layouts/Page.astro`;
`backend/scripts/check.sh` fails when a copy differs, or when the favicon's copy does.
