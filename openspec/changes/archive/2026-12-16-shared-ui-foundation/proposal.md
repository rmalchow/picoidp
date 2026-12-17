## Why

Shared UI (`docs/proposals/shared-ui/`) moves the parts of the picoidp look that more than one screen needs into one
place, to be field-tested here before they become their own repository. Nothing can move until the files have a home
the build can reach.

Today the six kit stylesheets sit in `frontend/projects/kit/src/styles/`, next to the Angular code, and only the two
apps' build configurations list them. The Docker image's frontend stage copies `frontend/` and nothing else, so a
directory beside it would be missing from the image. This change gives the shared files their place and wires them, with
no change to any screen.

## What Changes

With a worked example, using the real paths.

- **Stylesheets move.** `frontend/projects/kit/src/styles/{tokens,base,forms,tabs,lists,menu}.css` become
  `shared-ui/styles/…`, with `git mv`, so their history follows them. Nothing else in them changes.
- **A path alias.** `frontend/tsconfig.json` gets `@shared-ui` and `@shared-ui/*`, pointing at `../shared-ui/angular/`.
  The kit's `index.ts` re-exports `SHARED_UI_VERSION` from `@shared-ui`, so the alias is used by a file the build reaches
  and is proven by `ng build`.
- **Build configurations.** `frontend/angular.json` lists `../shared-ui/styles/…` instead of `projects/kit/src/styles/…`
  in the `profile` and `admin` configurations, so the two apps read one file.
- **The image.** `deploy/Dockerfile` copies `shared-ui/` into `/src/shared-ui` in the `uibuild` stage before
  `COPY frontend/ ./`, so the relative paths resolve the same way in the image as in the checkout.
  `deploy/Dockerfile.dockerignore` admits `shared-ui/`, which is excluded by its leading `*`.
- **The CSS check.** `frontend/scripts/check-css.mjs` reads the token file from `shared-ui/styles/tokens.css`. Its rules
  do not change: no literal colour outside the token file.
- **A reference skeleton.** `shared-ui/reference/index.html` lists the tokens and links the stylesheet. It is not
  screenshot-checked yet (change S2).
- **A boundary check.** `frontend/scripts/check-shared-ui.mjs` fails when a file under `shared-ui/` reaches outside
  the folder by a relative path, or contains a picoidp word: `idp-`, `@idp/`, `/api/`, `/admin`, `/profile`, `picoidp`.
  It runs from `check.sh`. It has its own test, which feeds it a fixture that must fail.

## Rejected

- **A package under `node_modules`.** The owner excluded an extra package, and the server pages would need a build step
  for it. See the Shared UI proposal, section 7.
- **Leaving the styles where they are and pointing the alias at them.** Then the "shared" folder would be the app's
  own, and the extraction into a repository would move the Angular code and leave the CSS behind.
- **Moving the Go copy of the CSS now.** The sign-in pages do not use the shared CSS until change S5. Copying now would
  add a file nothing reads, and a check for it, before there is a reason.
- **A `VERSION` file as well as the constant.** One source of the version is enough until the extraction needs one.

## Terms

- **Path alias**: a name such as `@shared-ui/angular` that the TypeScript compiler and Angular resolve to a folder, so that
  imports do not depend on how deep the importing file sits.
- **Build context**: the set of files Docker sends to the builder. Anything outside it cannot be copied into the image.
- **Boundary**: the line between `shared-ui/`, which may be copied to another repository, and the picoidp code that may not.
