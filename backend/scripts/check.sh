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
CGO_ENABLED=0 go build -o /dev/null ./cmd/idp
# Migration parity: the three dialect directories must hold the same file names. Needs no
# database, so a migration forgotten in one dialect fails before any test server is involved.
go test -count=1 ./migrations/
go mod tidy -diff
