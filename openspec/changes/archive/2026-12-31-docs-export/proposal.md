## Why

The documentation is embedded in the `idp` binary (`backend/internal/docs/dist/site`, served under `/docs/`). Other
projects in the family, and the apps site (picoapps), publish the same documentation as plain files: they need the
built site on disk, not behind a running server. Today the only way to get the files is to build the site from
source. This change adds one command that writes the embedded site to a folder and exits.

## What the command does

    idp docs export <dir>

- It copies every file of the embedded site to `<dir>`, keeping the paths exactly as they are embedded. Example:
  `index.html`, `404.html`, `passkeys/index.html`, `_astro/Page.D2kq9x1a.css`. The bytes are identical to what the
  server answers at `/docs/` (the same byte sequence, not a re-encoding).
- It creates `<dir>` (and any missing parents) when it does not exist.
- It refuses to write into a `<dir>` that already exists and holds any entry. The command exits 1 and names the
  folder; nothing is written. A folder that exists and is empty is used as it is. The user removes the old folder
  first; the command never deletes anything.
- It starts no server and reads no configuration, credentials or database. `idp docs export` runs before the
  settings are loaded, the same way `idp version` does, so it works with an empty environment.
- Exit status: 0 when every file was written; 2 for wrong arguments (no `<dir>`, an extra argument, or an unknown
  subcommand after `docs`); 1 for everything else: no built site in this binary, a non-empty `<dir>`, or a failed
  write. A message goes to standard error for 1 and 2.

## Worked example

A binary built with the site, run in an empty environment:

    $ env -i ./idp docs export /srv/docs-out
    $ find /srv/docs-out -maxdepth 1
    /srv/docs-out
    /srv/docs-out/index.html
    /srv/docs-out/404.html
    /srv/docs-out/_astro
    ...
    $ cmp /srv/docs-out/index.html <(curl -s https://idp.example.org/docs/index.html)   # same bytes

Running it again into `/srv/docs-out` exits 1 with "not empty: /srv/docs-out"; after `rm -r /srv/docs-out` it
succeeds again.

## Rejected

- **Replace an existing folder.** Writing over a folder that holds other files would delete or overwrite the
  user's data, and the command cannot tell which files are its own. Refusing keeps it safe; the cost is one `rm`.
- **Merge into a non-empty folder.** The same risk as replacing: a stale file from an older build would sit next
  to the new ones and be served as if it belonged to the site.
- **A subcommand framework.** One command with one argument does not need one. The existing `version` check in
  `main` is extended by a `docs` branch that rejects everything it does not know.
- **Export without a built site, as an empty folder.** The command would exit 0 with nothing written. It exits 1
  instead, the same answer the server gives with 503 when the site is missing.
