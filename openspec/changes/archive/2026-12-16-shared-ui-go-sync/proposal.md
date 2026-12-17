## Why

The shared stylesheets now live in `shared-ui/styles/` at the repository root (change `shared-ui-foundation`). The Go server
has to serve them too, because the sign-in pages are server-rendered HTML and their look comes from the same CSS as the
apps. The server cannot read that folder directly, for a reason that is a rule of the Go toolchain and not a choice of
this project:

- **`go:embed`** is the Go directive that bakes files into the compiled binary, so the binary needs no files beside it at
  run time. It is written as a comment line above a variable, for example `//go:embed static/idp.css`, and the path it
  names is resolved from the directory of the Go source file, the module root `backend/`.
- Because of that, `go:embed` may only name files at or below `backend/`. The path `../shared-ui/styles` is refused by the
  compiler: the error is `pattern ../shared-ui/styles: invalid pattern syntax` or the file is simply not found.

So the server needs its own copy of the six files. Today nothing has one, and the sign-in pages still draw from their own
1004-line `idp.css`. The copy is what this change makes. The problem that comes with any copy is **drift**: the copy and
the source are two files that can be edited apart, so the server can quietly serve yesterday's stylesheet while the apps
show today's. This change exists to make drift fail the check, not to make the copy.

### A worked example

Take the token file as the reader will meet it.

- The source is `shared-ui/styles/tokens.css`. A designer changes the accent blue for the light theme in that file.
- The copy is `backend/internal/web/static/shared/tokens.css`, which the Go server will embed.
- Without a check, a commit that changes only the source passes every test, the apps are right (they read the source),
  and the sign-in pages, once S5 switches them over, keep the old blue until someone notices.
- With this change, `frontend/scripts/check.sh` runs `node scripts/sync-shared-css.mjs --check`. It compares the two
  folders byte for byte and fails with a line such as `changed: tokens.css`. The fix is to run the sync script, which
  rewrites the copy, and to commit both files together.

Byte for byte means the comparison reads both files as raw bytes and compares every byte, not the text after decoding or
after formatting. That is stricter than needed for a CSS file, and deliberately so: a copy that differs only in a trailing
newline is still a copy that someone edited by hand, and the check's purpose is to say which folder was edited.

## What Changes

- **A sync script.** `frontend/scripts/sync-shared-css.mjs` copies `shared-ui/styles/` into
  `backend/internal/web/static/shared/`. Run without arguments it rewrites the copy (it first removes the copy, so a file
  deleted from the source disappears from the copy too). Run with `--check` it writes nothing and exits with status 1 when
  any file is **missing** from the copy, **extra** in the copy (a file the source no longer has), or **changed** (the bytes
  differ). It names each problem on its own line.
- **The copy, committed.** The six files are copied under their own names: `base.css`, `forms.css`, `lists.css`,
  `menu.css`, `tabs.css`, `tokens.css`. The copy is a normal tracked folder, like `backend/internal/web/static/fonts`.
- **The check in `frontend/scripts/check.sh`.** The fonts check is the model: a generated, committed copy that the check
  regenerates or compares and fails on a difference. The new check runs right after the fonts check. It needs no
  package, so it can run before `npm ci` in principle, but it stays next to the fonts check it mirrors.
- **The embed.** `backend/internal/web/web.go` gets `//go:embed static/shared` into a variable `sharedStyles`. The folder
  is one directory of the binary's embedded files, so every file in it is covered, and a file added later is embedded
  without a second directive. Nothing serves the files yet: the sign-in pages start using them in change S5.

## Rejected

- **A symbolic link from `backend/internal/web/static/shared` to `../../../../shared-ui/styles`.** It would avoid the copy
  entirely, and it is the first thing a reviewer reaches for. It does not work here: `go:embed` will not embed a symbolic
  link (the compiler reports an irregular file), so the link cannot carry the stylesheets in. And in the image the Go build
  stage (`gobuild` in `deploy/Dockerfile`) copies `backend/` alone, so a link into `shared-ui/` would dangle there. A real
  copy inside `backend/` is the only form that reaches the binary.
- **A `go generate` step with no check.** `//go:generate` can run the sync script as part of `go generate ./...`, which is
  a normal Go habit. Without a check it only helps someone who remembers to run it, and it is not run by `go build`,
  `go test` or CI unless something calls `go generate` explicitly. The drift would still be silent. The chosen design
  keeps the copy script in `frontend/scripts/` next to the fonts script, so the one check that CI runs already covers it.
- **A git submodule for `shared-ui/`.** A submodule would turn the shared folder into its own repository, which is the
  long-term plan of the shared UI proposal, but not yet. It would also need the Docker image and every checkout to clone
  it, and it would make the folder's changes a two-step commit. The boundary check (`shared-ui-foundation`) keeps the
  folder free of picoidp names so that the extraction stays a move; a submodule now would make it a dependency before
  anyone has decided the extraction.
- **Copying the whole `shared-ui/` folder, not only `styles/`.** The Angular parts and the reference page are not read by
  the server. Copying them would add files nothing reads, and a check for them, before there is a reason.
- **A hash file instead of a copy of the bytes.** A checksum manifest would catch drift, but the server would still need the
  files to embed, so the copy is needed anyway; a manifest would be a second thing to keep in step.

## Scope

Only the copy, its check and the embed. No screen changes, no new endpoint, no new setting. The sign-in pages keep their
own `idp.css` until S5.
