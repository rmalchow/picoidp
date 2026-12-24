#!/bin/sh
# Build (and optionally push) the production image (or, with TARGET=rp, the demo RP image).
# For a local build with docker. CI does not use this script: its images are built with buildah by
# scripts/release/main-build.sh (the same shape as ondaire's build).
#
#   deploy/build.sh                 # build, tag :<TAG> + :latest
#   PUSH=1 deploy/build.sh          # build + push (refused on a dirty tree)
#   DRY_RUN=1 deploy/build.sh       # print the tag and image refs, build nothing
#
# What it does, on the build machine (no compiler or npm inside the image):
#   1. the web apps (frontend: npm ci, ng build profile and admin) and the documentation (docs/site:
#      npm ci, astro build), written into backend/internal/spa/dist and backend/internal/docs/dist,
#      where go:embed reads them (both are git-ignored, so they are always built afresh here);
#   2. bin/idp-linux-<arch> (TARGET=rp: bin/rp-linux-<arch> and bin/seed-linux-<arch>), cross-compiled
#      with CGO_ENABLED=0 for each platform in PLATFORMS;
#   3. docker build with deploy/Dockerfile, whose context is bin/ alone: it copies the binary for
#      the target arch onto distroless.
#
# Knobs (env):
#   REGISTRY    image namespace       (default harbor.rand0m.me/public)
#   TAG         primary tag           (default: $CI_COMMIT_SHORT_SHA in CI, else the git short sha;
#                                      "-dirty-<UTC time>" appended when the working tree has
#                                      uncommitted or untracked changes)
#   VERSION     the version stamped into the binary, printed by `idp version` (default: the git commit,
#               8 characters, "-dirty" appended when the working tree has uncommitted changes). The
#               release version is not stamped here: a release is a tag, and promotion adds it to the image tags.
#   PUSH        1 = docker push       (default 0)
#   LATEST      1 = also tag :latest  (default 1)
#   EXTRA_TAGS  further tags, space-separated
#   ALLOW_DIRTY_PUSH  1 = push even though the working tree is dirty (or git cannot tell).
#                     Without it PUSH=1 on a dirty tree stops before building: production runs
#                     CI-built images of committed source only.
#   DRY_RUN     1 = print what would be built and pushed, then exit
#   TARGET      idp = the production image picoidp (default); rp = the demo relying party image
#               picoidp-rp (backend/cmd/rp, with the seed as /seed). CI builds both.
#   PLATFORMS   comma-separated, default this machine's (native). CI: linux/amd64,linux/arm64.
#               One platform loads into the local docker; several build one manifest list in a
#               temporary BuildKit builder and are pushed with PUSH=1 (otherwise only built).
#
# Needs git, go, node with npm, and docker with BuildKit (and buildx for several platforms).
set -eu

repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$repo_root"

TARGET=${TARGET:-idp}
case $TARGET in
idp) name=picoidp ;;
rp) name=picoidp-rp ;;
*) echo "TARGET must be idp or rp" >&2; exit 2 ;;
esac
REGISTRY=${REGISTRY:-harbor.rand0m.me/public}
PUSH=${PUSH:-0}
LATEST=${LATEST:-1}
EXTRA_TAGS=${EXTRA_TAGS:-}
DRY_RUN=${DRY_RUN:-0}
PLATFORMS=${PLATFORMS:-}

# dirty: "" when the tree matches HEAD, otherwise the porcelain status (or a note when git cannot tell).
if changes=$(git status --porcelain 2>/dev/null); then
	dirty=$changes
else
	dirty="(git status failed: cannot tell whether the tree is clean)"
fi

if [ -z "${TAG:-}" ]; then
	TAG=${CI_COMMIT_SHORT_SHA:-$(git rev-parse --short HEAD 2>/dev/null || echo latest)}
	if [ -n "$dirty" ]; then
		TAG="$TAG-dirty-$(date -u +%Y%m%d%H%M)"
	fi
fi

if [ "$PUSH" = 1 ] && [ -n "$dirty" ]; then
	if [ "${ALLOW_DIRTY_PUSH:-0}" = 1 ]; then
		echo "WARNING: pushing $TAG from a dirty working tree (ALLOW_DIRTY_PUSH=1)." >&2
	else
		{
			echo "refusing to push from a dirty working tree:"
			echo "$dirty" | head -n 20
			echo "Commit (or stash) first and let CI publish, or set ALLOW_DIRTY_PUSH=1"
			echo "for a deliberate one-off. Production deploys CI-built images only."
		} >&2
		exit 1
	fi
fi

# Every tag the image gets: TAG first, then latest, then EXTRA_TAGS.
all_tags=$TAG
if [ "$LATEST" = 1 ]; then all_tags="$all_tags latest"; fi
for t in $EXTRA_TAGS; do all_tags="$all_tags $t"; done

img="$REGISTRY/$name"
if [ "$DRY_RUN" = 1 ]; then
	echo "dry run: TAG=$TAG push=$PUSH platforms=${PLATFORMS:-native} dirty=$([ -n "$dirty" ] && echo yes || echo no)"
	for tag in $all_tags; do echo "  $img:$tag"; done
	exit 0
fi

# The platforms to build, and the Go arch of each (linux/amd64 -> amd64).
if [ -z "$PLATFORMS" ]; then
	case $(uname -m) in
	x86_64) PLATFORMS=linux/amd64 ;;
	aarch64) PLATFORMS=linux/arm64 ;;
	*) echo "unknown machine $(uname -m): set PLATFORMS" >&2; exit 2 ;;
	esac
fi
arches=$(echo "$PLATFORMS" | tr ',' '\n' | sed 's|^linux/||')

BUILD_DATE=$(date -u +%Y-%m-%d)
if [ -z "${VERSION:-}" ]; then
	VERSION=$(git rev-parse --short=8 HEAD 2>/dev/null || echo dev)
	if [ -n "$dirty" ]; then VERSION="$VERSION-dirty"; fi
fi

# 1. The web apps and the documentation, built afresh (the dist folders are git-ignored).
echo "==> web apps"
(cd frontend && npm ci --no-audit --no-fund && node_modules/.bin/ng build profile && node_modules/.bin/ng build admin)
echo "==> documentation"
(cd docs/site && npm ci --no-audit --no-fund && node_modules/.bin/astro build)

# 2. The binaries, one per arch, in bin/ (the only thing the image's build context holds).
rm -rf bin
mkdir -p bin/runtime/data bin/runtime/config
: > bin/runtime/data/.keep
: > bin/runtime/config/.keep
for arch in $arches; do
	case $TARGET in
	idp)
		echo "==> bin/idp-linux-$arch ($VERSION)"
		(cd backend && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
			go build -tags release -trimpath -ldflags="-s -w -X main.version=$VERSION -X main.buildDate=$BUILD_DATE" -o "../bin/idp-linux-$arch" ./cmd/idp)
		;;
	rp)
		echo "==> bin/rp-linux-$arch and seed-linux-$arch"
		(cd backend && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
			go build -trimpath -ldflags="-s -w" -o "../bin/rp-linux-$arch" ./cmd/rp &&
			CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
			go build -trimpath -ldflags="-s -w" -o "../bin/seed-linux-$arch" ./scripts/seed)
		;;
	esac
done

# 3. The image.
tags=""
for tag in $all_tags; do tags="$tags -t $img:$tag"; done
case $PLATFORMS in
*,*)
	# Several platforms: one manifest list, built in a builder of its own (removed on exit) and
	# pushed in one go, so every tag names all platforms at once.
	echo "==> $img:$TAG ($PLATFORMS)"
	builder="idp-build-${CI_JOB_ID:-$$}"
	docker buildx create --name "$builder" --driver docker-container >/dev/null
	trap 'docker buildx rm "$builder" >/dev/null 2>&1 || true' EXIT
	if [ "$PUSH" = 1 ]; then output=--push; else output=; fi
	# shellcheck disable=SC2086 # tags and output are intentional word lists
	docker buildx build --builder "$builder" --pull --platform "$PLATFORMS" -f deploy/Dockerfile \
		--target "$TARGET" $tags $output .
	;;
*)
	echo "==> $img:$TAG ($PLATFORMS)"
	# shellcheck disable=SC2086 # tags is an intentional word list
	DOCKER_BUILDKIT=1 docker build --pull --platform "$PLATFORMS" -f deploy/Dockerfile \
		--target "$TARGET" $tags .
	if [ "$PUSH" = 1 ]; then
		for tag in $all_tags; do docker push "$img:$tag"; done
	fi
	;;
esac

echo "done: $img @ $all_tags (push=$PUSH, platforms=$PLATFORMS, version=$VERSION)"
