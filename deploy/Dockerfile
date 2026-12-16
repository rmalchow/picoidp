# syntax=docker/dockerfile:1
#
# The production image: one static binary with the web apps and the documentation embedded, on
# distroless (no shell, no package manager). deploy/build.sh builds it; CI calls that script.
#
#   docker build -f deploy/Dockerfile --build-arg VERSION=dev -t idp .
#
# Build context: the repository root, narrowed to backend/, frontend/ and docs/site, docs/users,
# docs/admin (without node_modules, caches and any local build) by Dockerfile.dockerignore next to
# this file.
#
# At run time:
#   /data    the SQLite database (IDP_DATABASE_URL defaults to sqlite:/data/idp.db); a volume
#   /config  settings file and theme images (IDP_SETTINGS_FILE=/config/settings.yaml), read-only
# Both belong to the distroless nonroot user (uid/gid 65532). The image has no HEALTHCHECK: there is
# no shell to run one. Probe GET /livez and /readyz on :8080 from the orchestrator or the proxy.

# The web apps. ng build writes ../backend/internal/spa/dist/<app>; an app that does not build
# fails the image.
FROM --platform=$BUILDPLATFORM node:24-alpine AS uibuild
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
# The shared UI (shared-ui/, openspec shared-ui-foundation): beside frontend/, where the relative paths expect it.
COPY shared-ui/ /src/shared-ui/
COPY frontend/ ./
RUN node_modules/.bin/ng build profile && node_modules/.bin/ng build admin

# The documentation site (docs/site, content from docs/users and docs/admin). astro build writes
# ../../backend/internal/docs/dist/site; a content error (schema, file name, broken link) fails the
# image.
FROM --platform=$BUILDPLATFORM node:24-alpine AS docsbuild
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/docs/site
COPY docs/site/package.json docs/site/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY docs/ /src/docs/
RUN node_modules/.bin/astro build

# The binary, cross-compiled on the build platform for the target's. No cgo: SQLite is pure Go,
# so the binary is static and serves all three databases.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS gobuild
# TARGETOS and TARGETARCH come from BuildKit, per platform. They must not carry a default: a default
# here replaces BuildKit's value, and every platform got an amd64 binary (v0.6.1's arm64 image).
ARG VERSION=dev
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false GOTOOLCHAIN=local
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod go mod download
COPY backend/ ./
# After backend/: the fresh app builds are the only ones in the binary.
COPY --from=uibuild /src/backend/internal/spa/dist ./internal/spa/dist
COPY --from=docsbuild /src/backend/internal/docs/dist ./internal/docs/dist
RUN --mount=type=cache,target=/root/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	GOOS=$TARGETOS GOARCH=$TARGETARCH go build -tags release -trimpath -ldflags="-s -w -X main.version=$VERSION" -o /out/idp ./cmd/idp
# The run-time directories, created here because distroless has no mkdir.
RUN mkdir -p /out/data /out/config

# The demo relying party image (target rp, TARGET=rp deploy/build.sh): backend/cmd/rp as the
# entrypoint and backend/scripts/seed as /seed, for demo stacks that share the idp's SQLite volume.
# Never part of the release image; needs neither the web apps nor the documentation.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS rpbuild
ARG TARGETOS TARGETARCH
ENV CGO_ENABLED=0 GOFLAGS=-buildvcs=false GOTOOLCHAIN=local
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,target=/root/go/pkg/mod go mod download
COPY backend/ ./
RUN --mount=type=cache,target=/root/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
	GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/rp ./cmd/rp && \
	GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/seed ./scripts/seed
RUN mkdir -p /out/data

FROM gcr.io/distroless/static-debian12:nonroot AS rp
COPY --from=rpbuild /out/rp /rp
COPY --from=rpbuild /out/seed /seed
COPY --from=rpbuild --chown=65532:65532 /out/data /data
ENV RP_LISTEN_ADDR=:8080 IDP_DATABASE_URL=sqlite:/data/idp.db
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/rp"]

# Assembly: the binary and two empty directories. Ownership is set on copy, so a fresh named
# volume on /data inherits it and SQLite can create its file. The last stage, so the default
# target.
FROM gcr.io/distroless/static-debian12:nonroot AS idp
COPY --from=gobuild /out/idp /idp
COPY --from=gobuild --chown=65532:65532 /out/data /data
COPY --from=gobuild --chown=65532:65532 /out/config /config
ENV IDP_LISTEN_ADDR=:8080 IDP_DATABASE_URL=sqlite:/data/idp.db
VOLUME /data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/idp"]
