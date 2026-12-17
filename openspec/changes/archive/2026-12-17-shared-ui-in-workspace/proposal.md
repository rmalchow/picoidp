# Move shared-ui into the frontend workspace

## What changes

The shared user interface (the stylesheets, the Angular shell components and the reference page, all under
`shared-ui/`) moves from the repository root to `frontend/shared-ui/`, inside the Angular workspace that holds the
two apps (`frontend/projects/profile`, `frontend/projects/admin`) and the kit (`frontend/projects/kit`).

Every path that named the old location is rewritten. The most important ones are:

| Where | Before | After |
|---|---|---|
| `frontend/tsconfig.json`, the `@shared-ui` alias | `../shared-ui/angular/index.ts` | `./shared-ui/angular/index.ts` |
| `frontend/angular.json`, the app `styles` lists | `../shared-ui/styles/tokens.css` | `shared-ui/styles/tokens.css` |
| `frontend/package.json`, the `i18n` script | `node ../shared-ui/i18n/i18n.mjs` | `node shared-ui/i18n/i18n.mjs` |
| `deploy/Dockerfile`, the build stage | `COPY shared-ui/ /src/shared-ui/` beside `frontend/` | removed: `COPY frontend/ ./` already carries it |
| `backend/scripts/check.sh`, the token and brand checks | `../shared-ui/styles/tokens.css` | `../frontend/shared-ui/styles/tokens.css` |

The boundary rule does not change: a file under the shared UI still may not reach outside its own folder by a
relative path, and it still may not name a picoidp word. Only the folder's address moves.

## Why it has to move: two copies of Angular core

Angular keeps its running state in one module, `@angular/core`. If an app loads two copies of that module, the copy
that created an object and the copy that reads it disagree, and Angular stops with an error. The failure seen on the
test site is `NG0203` at bootstrap: `inject()` was called outside an injection context, because the function that
records the current injector lives in a different copy from the one the component's code was compiled against.

Here is the chain with the real paths, before the move.

1. The profile app's `frontend/projects/profile/src/app/app.ts` imports `@shared-ui`. The `tsconfig.json` alias
   maps that to `../shared-ui/angular/index.ts`, which is outside the `frontend/` folder.
2. The shared file `../shared-ui/angular/top-bar.ts` imports `@angular/core`. Node's module lookup for a bare name
   starts in the importing file's own folder and climbs upwards: `/repo/shared-ui/angular`, `/repo/shared-ui`,
   `/repo`, `/`. None of those holds `node_modules/@angular`, because the packages live in
   `/repo/frontend/node_modules`. The bundler therefore has to find the package by another route (the `paths`
   entry `@angular/*`, or a symlink, depending on the tool), and it can end up with a second, separately bundled
   copy of the package.
3. The dev server pre-bundles `@angular/core` once for the app's own imports (Vite's dependency cache, in
   `frontend/node_modules/.vite`). The app chunk that holds the shared code carries its own copy. Two copies of
   `@angular/core` now run in the same page. Bootstrap fails with `NG0203`.
4. The unit tests (`ng test profile`, configured by `frontend/vitest-base.config.mts`) build with a different
   pipeline from the dev server, and they also fail: `NG0912` (two components with the same component ID, because
   the same component class was loaded twice) and `getDefaultDocument` (the DOM helper of a second platform copy).
   Of the 55 profile unit tests, 38 failed in `development/dev ui-check`.

After the move, `shared-ui/angular/top-bar.ts` sits inside the workspace. Its bare import `@angular/core` is resolved
the same way as the app's own, from `frontend/node_modules`, by the same tool, in the dev server, in the production
build and in the unit tests. There is one copy.

## What was rejected

**Keep `shared-ui/` at the root and fix the dev server.** The fix would be a Vite alias or `resolve.dedupe` for
`@angular/core`, or `preserve-symlinks`. This makes the browser dev server agree with itself, but it still leaves
two problems. The unit-test runner (`@angular/build:unit-test`) does not read the dev server's configuration, so the
tests stay broken. And the production build, which goes through the same `angular.json` but a different bundler
setup, would need the same workaround kept in step by hand. The owner's observation was that the test runner does
not use the `@shared-ui` path aliases of the root `tsconfig.json` in that setup, which is the reason for the
configuration-by-configuration patch being rejected: it fixes one runner and leaves the next one blind.

**Publish `shared-ui` as an npm package now.** That adds a version, a release and an install step for a folder that
has one consumer, and it would need a registry. The shared UI is "field-tested here first" (the proposal in
`docs/proposals/shared-ui/`); extraction is wave 5 of that proposal, not this change.

**Symlink `frontend/shared-ui` to `../shared-ui`.** A symlink hides the real location from the image build and from
Windows checkouts, and it reintroduces the path the bundler resolved outside the workspace.

## What stays the same

- The spec's boundary, the copy check (`backend/internal/web/static/shared/` must equal the source), the
  translation generator and the reference page keep their behaviour. Only the folder's address changes.
- Git history follows the files: the tracked files moved with `git mv`, so `git log --follow` works on them.
- `backend/internal/web/static/shared/` keeps its byte-for-byte copy, checked by `node scripts/sync-shared-css.mjs --check`.
- Text the user sees is unchanged. The reference page's visible caption still says `shared-ui/angular/`, which
  names the folder, not the repository path, so the screenshot baseline is not touched by this change.

## Verification

`development/dev ui-check` runs the frontend checks (i18n, CSS, boundary, copy), the production builds of both apps,
and the unit tests of both apps. The profile URL `https://www.test.acmealias.org/profile/` is then fetched with
`curl -sk` to confirm it answers 200. A `curl` cannot see a bootstrap error, which happens in the browser; the browser
console is not checked by this change.
