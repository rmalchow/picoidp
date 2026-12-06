## Why

The built-in logo (`docs/brand/builtin-logo.svg`, the card with its punched slot) and the favicon were
copied into nine places. Five inline copies of the logo's one `<path>`: the sign-in pages' `layout.html`,
the kit's top bar, the admin sidebar's drawer head, the admin theme preview and the documentation site's
`Page.astro`; and four byte-identical `favicon.svg` files: the master in `docs/brand/`, the server's
`backend/internal/web/static/favicon.svg` (served at `/static/favicon.svg` on both hosts) and one in each
app's `public/` folder. `backend/scripts/check.sh` compared four of the inline copies with the master; the
documentation site's copy and the favicons were unguarded. (Review `findings/simplification.html` F3.)

## What Changes

- Both apps' `index.html` link the server's icon, `../static/favicon.svg` (relative: `ng serve` prefixes a
  root-relative link with the base href `/admin/` or `/profile/`, which would miss the idp in the dev stack;
  relative to that base it is `/static/favicon.svg` in both the dev stack and production). The two
  `public/favicon.svg` copies and their `angular.json` asset entries go.
- One kit component, `<idp-brand-mark>` (`frontend/projects/kit/src/brand-mark.ts`), draws the logo in the
  top bar, the sidebar's drawer head and the theme preview (which recolours it to the page's link shade).
- `check.sh` compares the three remaining inline copies (`layout.html`, `brand-mark.ts`, `Page.astro`) with
  the master, the served favicon with `docs/brand/favicon.svg`, and checks that the sign-in pages' inline
  "plug" application icon names the Lucide version `frontend/package.json` pins (the apps draw the same
  icon from that package).
- No visible change. Result: three inline logo copies and two favicon files, all guarded.

## Capabilities

### Modified Capabilities

- `platform`: "Embedded web apps" says the apps take their icon from the server's static files.
