#!/bin/sh
# The structural checks, exactly as CI runs them. Locally: development/dev check.
set -eu
cd "$(dirname -- "$0")/.."
# gofmt -l exits 0 either way; what it prints is the failure.
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt: these files need formatting:"; echo "$unformatted"; exit 1
fi
go vet ./...
# The release build has no cgo: SQLite is pure Go (modernc), so one static binary serves all
# three databases. A cgo dependency sneaking in fails here.
CGO_ENABLED=0 go build -tags release -o /dev/null ./cmd/idp
# Migration parity: the three dialect directories must hold the same file names. Needs no
# database, so a migration forgotten in one dialect fails before any test server is involved.
go test -count=1 ./migrations/
go mod tidy -diff
# The Go licence texts the binary carries (internal/notices/go-modules.txt) must match the modules
# it compiles: a dependency change without `go generate ./internal/notices` fails here, as does a
# module whose licence is not recognised (third-party-notices design.md Decision 6).
go run ./internal/notices/gen -check
# The built-in logo is inlined in four places; each must hold docs/brand/builtin-logo.svg's
# shape lines verbatim (builtin-logo design.md Decision 1a).
grep -E '^<(path|rect) ' ../docs/brand/builtin-logo.svg | while IFS= read -r shape; do
	for f in internal/web/templates/layout.html ../frontend/projects/kit/src/top-bar.ts \
		../frontend/projects/admin/src/app/sidebar.ts ../frontend/projects/admin/src/app/theme-preview.ts; do
		grep -qF -- "$shape" "$f" || { echo "built-in logo: $f differs from docs/brand/builtin-logo.svg"; exit 1; }
	done
done
