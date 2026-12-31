## Decisions

**Where the command sits.** `backend/cmd/idp/main.go` answers `idp version` before anything else, so the binary
never loads its configuration for it. The `docs` branch goes in the same place. Loading the configuration first
would fail on a bad or missing `IDP_*` setting, and an export must not depend on the server's setup.

**What is written.** `backend/internal/docs` gets one function, `Export(dst string, site fs.FS) error`, which
walks the embedded site with `fs.WalkDir` and writes each regular file with `os.WriteFile` (mode 0644), creating
directories with `os.MkdirAll` (mode 0755). Contents come straight from the embedded file, so the bytes match the
server's. The function takes the `fs.FS` as an argument, so tests can pass a `fstest.MapFS`.

**Refusing a non-empty folder.** Checked before the first write: `os.ReadDir(dst)`; a missing folder is created,
an empty one is used, any entry makes the command fail with exit 1. This is one check, and it means a failed run
never leaves a half-written folder behind that looks complete.

**Exit codes.** 0 success; 1 for runtime failures; 2 for usage errors. The split follows the existing convention
in `run()`, where a bad configuration exits 2 and a runtime failure exits 1.

**No built site.** `docs.Site()` already returns `ok=false` when the site has no `index.html`. The export returns
an error naming the missing build, and exits 1.

**Tests.** `internal/docs` gets tests on a `MapFS`: the files and their bytes, the created folder, the refusal,
the missing build. `cmd/idp` gets a test for each usage error (exit 2), and a test that the command runs without
any `IDP_*` variable set and writes nothing when the folder is refused.
