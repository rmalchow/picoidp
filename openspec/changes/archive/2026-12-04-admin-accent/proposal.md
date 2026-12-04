## Why

The default theme's *accent* is the one colour an installation picks for itself. The *default theme* is
the set of sign-in page values stored for the whole installation (Settings › Theming in the admin app),
or configured through `IDP_SETTING_ACCENT` / the settings file. The accent colours buttons, links and the
focus ring on every sign-in page. In the dev stack it is `#c64600` (orange), so the sign-in pages are
orange.

The admin app ignores it: it is always the kit's built-in blue `#0b5cad`, buttons, links, selected rows
and, since `builtin-logo`, the logo in the top bar. An operator who has branded the sign-in pages orange
then signs in and lands in a blue administration. The owner wants the admin app to use the "global"
accent, meaning the default theme's accent, too.

## What Changes

- The admin app loads the default theme's stylesheet, `/theme/default.css`. The idp already serves it
  on both hosts; it sets `--accent` when the default theme (or the configuration) has one. The link is one
  `<link>` in the app's `index.html`.
- The kit's colour tokens derive the primary family (`--color-primary`, `-hover`, `-subtle`,
  `--color-link`, and a new `--color-primary-text`) from `--accent` when it is set. In the light scheme that is the accent and
  darker or lighter mixes of it. In the dark scheme it is the accent lightened, as the sign-in pages
  already do for links.
- Without an accent, every token keeps its exact current value: the fallbacks are the current values,
  not mixes of the blue.
- Accent changes reach an open admin app at its next load. The stylesheet is revalidated through its
  ETag, so it needs no new endpoint or API.
- The profile app is unchanged: it shares the kit's tokens but does not link the stylesheet, so it keeps
  the built-in blue.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`: a new requirement "Admin app accent": the app's primary colours follow the default
  theme's accent, keep the built-in palette without one, and stay legible in both schemes.
- `theming`: "Theme files": sign-in pages link theme files with a version parameter, as now; the admin
  app links the default stylesheet without one and revalidates it at each load.

## Impact

- `frontend/projects/admin/src/index.html`: one stylesheet link.
- `frontend/projects/kit/src/styles/_tokens.scss`: the primary family reads `--accent` with fallbacks;
  a new `--color-primary-text` for text drawn in the accent, used in eight places.
- `docs/users/theming.md`.
- No backend, API, storage or configuration change: `/theme/default.css` exists on both hosts
  (`mountShared` in `backend/internal/web/web.go`). The app's CSP already allows `style-src 'self'`.
