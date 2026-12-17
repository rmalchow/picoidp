## Context

The server's copy of the shared stylesheets is the second copy of a file, and the design question is how the two copies are
kept equal. The repository already solved the same problem once, for fonts: `frontend/scripts/fonts.mjs` generates
`backend/internal/web/static/fonts` from packages in `node_modules`, the generated folder is committed, and
`frontend/scripts/check.sh` regenerates it into a temporary folder and compares (`diff -r`). The decisions below follow that
pattern where it fits and differ where the source is a plain folder in the repository rather than a package.

## Decisions

### Decision 1: the copy is a folder of files under its own names

`backend/internal/web/static/shared/` holds `base.css`, `forms.css`, `lists.css`, `menu.css`, `tabs.css` and `tokens.css`,
the same names as in `shared-ui/styles/`. Nothing is renamed, hashed or concatenated.

A worked example of why. The Go server will serve these files at `/static/shared/tokens.css` (in S5), and the apps read
`shared-ui/styles/tokens.css`. With identical names, a reader who searches for `tokens.css` finds both, and a diff between
the two folders is `diff -r shared-ui/styles backend/internal/web/static/shared` with no name mapping to remember.

The fonts folder is different: it names files by content hash (`<slice>.<8 hex>.woff2`) because the font files are cached
for a year. Stylesheets here are revalidated (`revalidated(...)` in `web.go`), so a hash in the name buys nothing.

Rejected: a single concatenated `shared.css`. It would make the copy one file, but a reviewer could no longer see which
source file changed, and the sign-in pages would load all six parts even when they use one.

### Decision 2: the comparison is byte for byte, and `--check` names every difference

`--check` reads each file of both folders as raw bytes (`Buffer.equals`) and reports three kinds of problem, one line each:
`missing: <file>` (in the source, not in the copy), `extra: <file>` (in the copy, not in the source) and
`changed: <file>` (both have it, the bytes differ). It exits 1 when there is any line and 0 otherwise.

A worked example. Someone adds a rule to `shared-ui/styles/menu.css` and runs `node scripts/sync-shared-css.mjs` once but
then saves the copy again by hand to fix a typo that is only in the copy. The check prints `changed: menu.css` and the
fix is to run the sync script again, not to edit the copy.

Rejected: comparing after normalising line endings or trailing whitespace. A tolerant comparison would let a hand edit that
changes only whitespace pass, and the copy would then differ from the source in a way the next sync silently undoes.

### Decision 3: without `--check` the script replaces the copy

The default run deletes `backend/internal/web/static/shared` and copies the source into it again. A file deleted from
`shared-ui/styles/` therefore disappears from the copy, and the check's `extra:` line has a single fix: run the script.

Rejected: a sync that only copies and never deletes. It would leave a removed stylesheet in the binary, still served after
S5 and invisible to a reader of the source.

### Decision 4: the check runs in `check.sh` next to the fonts check, with no package

`check.sh` gets one line after the fonts block: `node scripts/sync-shared-css.mjs --check`. It needs only Node and the
repository, so it is not behind `npm ci`. It runs in the same `frontend/` directory as the fonts check, so the relative
paths in the script (`../shared-ui/styles`, `../backend/internal/web/static/shared`) resolve the same way they do for
`scripts/fonts.mjs`.

`development/dev ui-check` runs `check.sh`, so the local check and CI's are the same. The task's commands do not include a
test run for this change; the check runs with the rest of the UI check.

### Decision 5: the embed is one directive for the folder

`web.go` gets `//go:embed static/shared` into `sharedStyles embed.FS`. A directory embed takes every regular file below it,
so a file added to `shared-ui/styles/` and copied by the sync script is embedded without a second directive. The
directive is in `web.go` beside the others (`idp.css`, the scripts), not in `fonts.go`, because the shared stylesheets are
not fonts.

The variable is not read yet. A package-level variable that nothing reads compiles without complaint; it is there so that
the binary carries the copy from the moment the copy exists, and S5 adds the handler that serves it. Rejected: adding the
handler now, because the sign-in pages do not use the shared CSS until S5 and a route nothing links to would be a second
look to test.

### Decision 6: the copy is committed, and the Docker build needs no change

The copy is a tracked folder, like the fonts, and it is meant to be committed with the change. This session leaves it in
the working tree for the owner to commit; nothing is staged or committed here. The Docker `gobuild` stage copies `backend/` whole, so the copy is in
the image with no edit to `deploy/Dockerfile` or its dockerignore.

## Risks

- **A hand edit to the copy is caught only by the check.** The check runs in `check.sh`, which CI and `development/dev
  ui-check` run. Nothing stops a local commit that edits only the copy; it fails the next check. Accepted: the same as the
  fonts.
- **The copy doubles the size of the stylesheets in the repository.** About 35 KB of CSS, uncompressed. Accepted: the
  binary embeds it once.
