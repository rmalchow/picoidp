# PicoIDP brand

The mark is a **lanyard card**: a rounded card, 3:2, with a punched slot near its top edge where the clip goes.
The pictures for everything below are in [`guidelines.html`](guidelines.html).

## Files

| File | What | Use |
|------|------|-----|
| `picoidp-punch-lockup.svg`, `-dark.svg` | The card with the name beside it | README, docs, slides: the default wherever there is room |
| `picoidp-punch-bold.svg`, `-dark.svg` | The card alone | Where the name is already said next to it, or there is no room for it |
| `picoidp-tag.svg`, `-dark.svg` | The card with the name on it, in white | Only where the lockup does not fit: stickers, avatars, square social images; not used by the app |
| `picoidp-hello.svg` | The big card with a hand-drawn "hello!" in white; switches to the dark shade by itself | Welcome screens, empty states, slides; 48 px high and up only |
| `builtin-logo.svg` | The card in `currentColor` | The built-in logo: the top bars, beside a theme's wordmark, when the theme sets no logo |
| `builtin-lockup.svg` | The lockup in `currentColor` | The top bars when the theme sets neither a logo nor a wordmark |
| `favicon.svg` | The **square** card, switching to the dark shade under `prefers-color-scheme: dark` | The browser tab icon only; copied to `backend/internal/web/static/` |

Which to use:

- **Lockup first.** Wherever there is room for the name beside the card, use the lockup. The tag (the name
  *on* the card) is for spaces that are about as wide as they are high, where the lockup would be tiny.
- **The hello card greets; it does not name.** It never stands in for the logo: use it where the name is
  already on the page (a top bar, a lockup in the header) or not needed at all.

`-dark` files are for dark backgrounds. `picoidp-hello.svg` and `favicon.svg` pick their shade themselves.

## Colours

| | Value | Where |
|-|-------|-------|
| Accent | `#0b5cad` | The card on light backgrounds |
| Dark shade | `#5b9be0` | The card on dark backgrounds |
| White | `#fff` | Text on the card (the tag's name, "hello!"), in both schemes |

Inline, the built-in logo takes the page's colour (`currentColor`): the theme's link shade on the sign-in
pages, the primary colour in the apps. Nothing else recolours the mark.

## Geometry

In card units, the card 34.704 × 23.136 (3:2), origin at its top left:

- Corners: radius 3, on every size of card. It is not scaled with the width.
- **Slot of the mark**: 11.568 × 2.892, a pill (radius 1.446), centred, top at 3.856: a third of the card's
  width. At 24 px high it lands on whole pixels (12 × 3 px), at 16 px too (8 × 2 px). It is large on purpose,
  so that it still reads at top-bar size.
- **Slot of the big card** (`picoidp-hello.svg`): 85 % of the mark's (9.833 × 2.458), top at 3.462. At large
  sizes the mark's slot looks heavy; the smaller, higher slot keeps the family likeness.
- The name in the lockup sits 6.478 to the right of the card.

## Sizes

- The card: at least **16 px** high. The top bars draw it 1.5rem (24 px) high.
- The hello card: at least **48 px** high. Below that the "e" closes up and the slot is lost.
- The favicon stays **square**. A 3:2 card letterboxed in a 16 px tab icon would be 11 px high, and its
  slot would be gone. Nobody compares a tab icon's shape with the top bar's.

## Clear space

Keep free space around the mark at least as high as the mark's slot (about one eighth of the card's height):
2.9 units, 3 px at 24 px high. The files are cropped to the artwork, so the space is yours to add.

## Don't

- Stretch or squash the card; scale it only as a whole, 3:2.
- Move, resize or round off the slot, or use the big card's slot on the small mark.
- Use the card in other colours than those above, add outlines, shadows or gradients, or rotate it.
- Cut "hello!" or the name out of the card: the letters are white, so that they stay white on a dark page.
- Use the hello card below 48 px high, or with other words without redrawing them (the letters are outlines,
  not text).
- Use the tag where the lockup fits.
- Use the hello card as the logo, or build a lockup of it with the name.
- Put the lockup or the tag in a browser tab: use `favicon.svg`.

## Where the mark is copied

`builtin-logo.svg`'s one shape line (the card, its slot cut with `evenodd`: no mask, no id) and
`builtin-lockup.svg`'s three (the same card line, then the name) are copied verbatim into
`backend/internal/web/templates/layout.html`, `frontend/projects/kit/src/brand-mark.ts` (the apps'
`<idp-brand-mark>` and `<idp-brand-lockup>`) and `docs/site/src/layouts/Page.astro`. The card stands beside a
theme's wordmark, the lockup where no wordmark is set. In the top bars both end at the name's baseline (y 17.22
of 23.136): the sign-in pages cut the `viewBox` there, the apps the box, and the rest is drawn into a margin
below, so that the name, a wordmark and text beside them ("Administration") share one baseline in any font. `backend/scripts/check.sh` fails when a copy
differs from it, or when the served favicon differs from `favicon.svg`.

As a picture file, replace the one word and rasterise, for example:

```sh
sed 's/currentColor/#c2410c/' docs/brand/builtin-logo.svg | magick -density 600 -background none svg:- -resize x256 logo.png
```

## Fonts

- The name in the lockup and the tag is outlined; no font is needed to show it.
- "hello!" is drawn from [Delicious Handrawn](https://fonts.google.com/specimen/Delicious+Handrawn)
  (SIL Open Font License 1.1), thickened with a 0.32 rounded outline and tilted −6°, then outlined.
