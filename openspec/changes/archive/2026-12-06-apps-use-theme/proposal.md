## Why

After signing in on a page in the default theme's look (say ACME's logo and orange accent), a user lands
in My profile, which showed the PicoIDP mark in the built-in blue: the profile app linked no theme
stylesheet, and the kit's top bar always drew the built-in logo. The admin app followed the accent but
showed the mark too. The theme's *wordmark* (the text field "Wordmark", `ACME`) was never visible
anywhere, only in titles and text alternatives. (Review `findings/persona-designer.html`, D-01 and D-02.)
The owner: the apps use the default theme; PicoIDP's branding only where the theme sets nothing.

## What Changes

- `GET /api/me` and `GET /api/session` carry `brand`: the default theme's `wordmark` (`""` when unset) and
  `logo_url` (`/theme/default/logo?v=…`, versioned so it caches; `null` without a logo). Only the default
  theme counts: the apps belong to no client. (Go: `theme.go` `brand`, `me.go`, `admin_objects.go`.)
  Rejected: a new endpoint (the apps already load these two answers first), and probing
  `/theme/default/logo` for a 404 (an error in the console on every load without a logo, and no version
  for caching).
- The kit's top bar (and the admin sidebar's drawer head) shows the default theme's brand as the
  sign-in pages' top bar does (rule from the change `one-top-bar`, which replaced this change's first
  rule, "a wordmark without a logo shows the wordmark alone"): always a logo, the theme's (its text
  alternative the wordmark, else `PicoIDP`) or else the built-in mark, and beside it the wordmark as
  text only when the theme sets one. ACME with only a wordmark: the PicoIDP mark and "ACME".
- The profile app links the default theme stylesheet, as the admin app does, so its primary colour
  follows the accent in both colour schemes (the stylesheet carries the dark shade too). The link is
  relative (`../theme/default.css`): `ng serve` would prefix a root-relative link with `/profile/`, which
  the dev stack does not route to the idp.
- Not changed: the tab titles keep "My profile · PicoIDP" until the first route sets its own title (the
  routes' titles carry no product name). In the dark scheme an uploaded logo sits on a light plate (one-top-bar).

## Capabilities

### Modified Capabilities

- `profile`: "Own profile" (`brand`), "Profile app" (accent, top bar).
- `admin-api`: "Caller identity" (`brand`).
- `admin-ui`: "Admin app accent" (top bar brand; the "Profile app unaffected" scenario goes).
- `theming`: "Theme files" (both apps link the default stylesheet).
