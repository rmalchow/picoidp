#!/bin/sh
# The main build of one commit, run by ci.yml on main after every check passed: the two images (pushed under the
# short hash, to Harbor), the release files (the Linux binary tarballs), then stage.sh uploads them with manifest.json.
#
# Runs in the ci-go image with no docker daemon: buildah builds the images (rootless, vfs storage, chroot isolation),
# crane and the docker login read the registry credentials. linux/amd64 and linux/arm64.
#
# The web apps and the documentation are embedded by the checks, which ran before in this job: backend/internal/spa/dist
# and backend/internal/docs/dist. Nothing here knows a release version: the binaries are stamped with the commit, and the
# version is given at promotion, by the tag (promote.sh).
#
# Env: GITHUB_SHA, REG_USER, REG_TOKEN, HARBOR_USER, HARBOR_PASSWORD.
. "$(dirname "$0")/lib.sh"

sha=${GITHUB_SHA:?GITHUB_SHA is not set}
sha8=$(printf '%s' "$sha" | cut -c1-8)
root=$PWD
: "${HARBOR_USER:?HARBOR_USER is not set}"
build_date=$(date -u +%Y-%m-%d)

login_all

step "binaries: idp and rp for linux/amd64 and linux/arm64, seed for rp"
rm -rf bin && mkdir -p bin/runtime/data bin/runtime/config
: > bin/runtime/data/.keep; : > bin/runtime/config/.keep
for arch in amd64 arm64; do
  (cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=$arch \
    go build -tags release -trimpath -ldflags="-s -w -X main.version=$sha8 -X main.buildDate=$build_date" -o "../bin/idp-linux-$arch" ./cmd/idp)
  (cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "../bin/rp-linux-$arch" ./cmd/rp \
    && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "../bin/seed-linux-$arch" ./scripts/seed)
  info "bin/idp-linux-$arch, bin/rp-linux-$arch, bin/seed-linux-$arch"
done

# build_push <dockerfile> <context> <name> [build args...]: one multi-arch image (linux/amd64 and linux/arm64)
# built with buildah, pushed to Harbor as a manifest list under the short hash and main.
build_push() {
  df=$1; ctx=$2; name=$3; shift 3
  list="list-$name"
  step "image harbor.rand0m.me/public/$name:$sha8 (linux/amd64, linux/arm64)"
  buildah --storage-driver vfs manifest rm "$list" >/dev/null 2>&1 || true
  buildah --storage-driver vfs manifest create "$list" >/dev/null
  for arch in amd64 arm64; do
    buildah --storage-driver vfs bud --isolation chroot --network host --arch "$arch" \
      --build-arg TARGETARCH="$arch" \
      --manifest "$list" -f "$df" "$@" "$ctx"
  done
  for tag in "$sha8" main; do
    buildah --storage-driver vfs manifest push --all --creds "$HARBOR_USER:$HARBOR_PASSWORD" \
      "$list" "docker://harbor.rand0m.me/public/$name:$tag" >/dev/null
  done
}
build_push deploy/Dockerfile . picoidp --target idp
build_push deploy/Dockerfile . picoidp-rp --target rp

step "release files: the binary tarballs"
dist="$root/dist"
rm -rf "$dist" && mkdir "$dist"
for b in bin/idp-linux-*; do
  arch=${b#bin/idp-linux-}
  t=$(mktemp -d); cp "$b" "$t/picoidp"; chmod 755 "$t/picoidp"
  tar -C "$t" -czf "$dist/picoidp-linux-$arch.tar.gz" picoidp; rm -rf "$t"
  info "dist/picoidp-linux-$arch.tar.gz"
done

step "stage the build: files, digests, manifest.json"
sh "$root/scripts/release/stage.sh" picoidp "$dist" \
  "harbor.rand0m.me/public/picoidp:$sha8" "harbor.rand0m.me/public/picoidp-rp:$sha8"
