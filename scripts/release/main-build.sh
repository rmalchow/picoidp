#!/bin/sh
# The main build of one commit, run by the images job on main only. Nothing here knows a release version: the binary
# is stamped with the commit (8 characters, `idp version` prints "picoidp <sha8>"), and the release version is
# only given at promotion, by the tag (promote.sh). Staged: the two images under the short hash, and the Linux
# binary tarballs. stage.sh uploads them with manifest.json.
#
# Needs docker with buildx, go, node with npm, and curl and jq (the job's runner). The Harbor login is done by the job.
# Env: GITHUB_SHA, REG_USER, REG_TOKEN (the package registry), and lib.sh's settings.
. "$(dirname "$0")/lib.sh"

sha=${GITHUB_SHA:?GITHUB_SHA is not set}
sha8=$(printf '%s' "$sha" | cut -c1-8)
root=$PWD
export VERSION="$sha8" TAG="$sha8" LATEST=0 PUSH=1 REGISTRY=harbor.rand0m.me/public PLATFORMS=linux/amd64,linux/arm64

step "1/3 image picoidp:$sha8 (linux/amd64, linux/arm64), pushed"
TARGET=idp deploy/build.sh

step "2/3 release files: the Linux binary tarballs"
# Outside the repository: an untracked dist/ would make the second image build see a dirty tree and refuse to push.
dist=$(mktemp -d)
for b in bin/idp-linux-*; do
  arch=${b#bin/idp-linux-}
  t=$(mktemp -d); cp "$b" "$t/picoidp"; chmod 755 "$t/picoidp"
  tar -C "$t" -czf "$dist/picoidp-linux-$arch.tar.gz" picoidp; rm -rf "$t"
  info "$dist/picoidp-linux-$arch.tar.gz"
done

step "3/3 image picoidp-rp:$sha8 (linux/amd64, linux/arm64), pushed, then stage the build"
TARGET=rp deploy/build.sh
sh "$root/scripts/release/stage.sh" picoidp "$dist" \
  "harbor.rand0m.me/public/picoidp:$sha8" "harbor.rand0m.me/public/picoidp-rp:$sha8"
