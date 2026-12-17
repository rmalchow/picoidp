# Reference page as a real Angular page

## What changes

The shared UI's reference page was two hand-copied HTML files: `frontend/shared-ui/reference/index.html` (the
shared components and tokens) and `frontend/projects/admin/reference/index.html` (the admin's own screens). Their
markup was copied from the Angular components, so it drifted: the components keep their styles inside their own
TypeScript files, and a copied rule stopped matching the component long before anyone noticed.

The reference becomes one Angular project, `reference`, in `frontend/projects/reference/`. It renders the actual
components (`kit-page-head`, `kit-pager`, `kit-combobox`, `kit-top-bar`, `kit-user-menu` open, `kit-app-tiles`, and
the rest) with fixed sample data in its own code. It is served in development by `ng serve reference` on port 4440,
and it is never built into the profile or admin bundles, nor into `backend/internal/spa/dist`.

Worked example. Today a change to the `kit-chip` padding in a component's styles does not reach the static page,
because the page repeats the old rule in its own `<style>` block. After the change, the page renders the component,
so the screenshot check (`development/dev ui-check`) shows the new padding as a difference, which is the point.

## Why a separate project and not a route in the admin app

- A route in the admin app would ship the reference in the admin bundle and the embedded `backend/internal/spa/dist`,
  which the binary serves to users. The owner asked that it be development-only.
- A separate project shares the admin's global styles and the same font stylesheet by path, so it reads the same
  tokens without a copy.

## Decisions to review

- Fonts: the reference bundles `backend/internal/web/static/fonts/fonts.css` as a global style. It cannot copy the
  font files as assets, because the Angular workspace root is `frontend/`, and an asset must lie inside it.
- Global styles: the same list as the admin app's `angular.json` entry (the shared-ui styles and
  `projects/admin/src/styles.css`). The accent colour (`/theme/default.css`, served by the backend) is not loaded, so
  the reference shows the token default blue rather than an installed theme's accent.
- The page head uses `kit-page-head` directly. The admin app wraps it in its own notice row (`idp-notice-row`), which
  is admin-specific and is not part of the reference.
- Segmented control and menu markup have no Angular component in `shared-ui/angular/`, so they stay plain markup with
  the class names of `shared-ui/styles/`.
- The screenshot check renders the running `ng serve reference` (`http://127.0.0.1:4440/`) through host networking
  (`development/dev` passes `--network host` to the container). Before this change the check rendered a file.
- Rejected: copying the static pages into the admin app as a route (see above), and generating the static pages from
  the components (more machinery than a page of fixed markup needs).

## Relation to other changes

This change MODIFIES two requirements of `shared-ui`. The "Shared UI location" requirement is written against the
text that `shared-ui-in-workspace` gives it (`frontend/shared-ui/`). Archive `shared-ui-in-workspace` first, then this
change, or the delta will not apply cleanly.
