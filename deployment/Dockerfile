# syntax=docker/dockerfile:1
#
# The production image: one static binary on alpine, with the web apps embedded. deployment/build.sh
# builds it; CI calls that script.
#
#   docker build -f deployment/Dockerfile --build-arg VERSION=dev -t idp .
#
# Build context: the repository root, narrowed to backend/, frontend/ and docs/site, docs/users,
# docs/admin (without node_modules, caches and any local build) by Dockerfile.dockerignore next to
# this file.

# The web apps. ng build writes ../backend/internal/spa/dist/<app>; an app that does not build
# fails the image.
FROM node:24-alpine AS uibuild
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY frontend/ ./
RUN node_modules/.bin/ng build profile && node_modules/.bin/ng build admin

# The documentation site (docs/site, content from docs/users and docs/admin). astro build writes
# ../../backend/internal/docs/dist/site; a content error (schema, file name, broken link) fails the
# image. COPY docs/ takes whichever content directories exist.
FROM node:24-alpine AS docsbuild
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/docs/site
COPY docs/site/package.json docs/site/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY docs/ /src/docs/
RUN node_modules/.bin/astro build

FROM golang:1.26-alpine AS gobuild
ARG VERSION=dev
# No cgo: SQLite is pure Go, so the binary is static and serves all three databases.
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false GOTOOLCHAIN=local
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod go mod download
COPY backend/ ./
# After backend/: the fresh app builds are the only ones in the binary.
COPY --from=uibuild /src/backend/internal/spa/dist ./internal/spa/dist
COPY --from=docsbuild /src/backend/internal/docs/dist ./internal/docs/dist
RUN --mount=type=cache,target=/root/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/idp ./cmd/idp

FROM alpine:3.22 AS idp
# tzdata: TZ works for the log timestamps (stored times are UTC regardless).
# /var/lib/idp is created and owned by uid 1000 before the VOLUME line: a fresh named volume
# copies that ownership, otherwise it is root-owned and SQLite cannot create its file.
RUN apk add --no-cache ca-certificates tzdata \
 && adduser -D -u 1000 idp \
 && mkdir -p /var/lib/idp \
 && chown idp:idp /var/lib/idp
COPY --from=gobuild /out/idp /usr/local/bin/idp
VOLUME /var/lib/idp
# The healthcheck below uses this address; changing it means overriding the healthcheck too.
ENV IDP_LISTEN_ADDR=:8080
USER idp
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s CMD wget -qO- http://127.0.0.1:8080/livez >/dev/null || exit 1
ENTRYPOINT ["/usr/local/bin/idp"]
