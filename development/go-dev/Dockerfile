# The development image every Go run happens in (the idp service, `dev test`, `dev check`): Go
# with air baked in, so the service starts by compiling itself and nobody's toolchain drifts.
# gcc and musl-dev are for `go test -race`, which needs cgo (the release build does not).
# sqlite is the sqlite3 shell behind `development/dev db` when DEV_DB=sqlite.
# Built locally by development/dev (tag in IDP_GO_DEV_IMAGE there); bump the tag when this file
# changes so the next `dev up` rebuilds it.
FROM golang:1.26-alpine
RUN apk add --no-cache gcc musl-dev sqlite \
 && GOBIN=/usr/local/bin go install github.com/air-verse/air@v1.67.4 \
 && rm -rf /root/go /root/.cache
