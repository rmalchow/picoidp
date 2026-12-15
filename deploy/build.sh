#!/bin/sh
# Build (and optionally push) the production image (or, with TARGET=rp, the demo RP
# image). One build definition: CI (.forgejo/workflows/ci.yml, job "images") calls this script,
# and so do you.
#
#   deploy/build.sh                 # build, tag :<TAG> + :latest
#   PUSH=1 deploy/build.sh          # build + push (refused on a dirty tree)
#   DRY_RUN=1 deploy/build.sh       # print the tag and image refs, build nothing
#
# Knobs (env):
#   REGISTRY    image namespace       (default harbor.rand0m.me/public)
#   TAG         primary tag           (default: $CI_COMMIT_SHORT_SHA in CI, else the git
#                                      short sha; "-dirty-<UTC time>" appended when the
#                                      working tree has uncommitted or untracked changes)
#   PUSH        1 = docker push       (default 0)
#   LATEST      1 = also tag :latest  (default 1)
#   EXTRA_TAGS  further tags, space-separated (CI: the release tag, e.g. v1.2.0)
#   ALLOW_DIRTY_PUSH  1 = push even though the working tree is dirty (or git cannot
#                     tell). Without it PUSH=1 on a dirty tree stops before building:
#                     production runs CI-built images of committed source only.
#   DRY_RUN     1 = print what would be built and pushed, then exit
#   TARGET      idp = the production image picoidp (default); rp = the demo relying party
#               image picoidp-rp (backend/cmd/rp, with the seed as /seed). CI builds both.
#   PLATFORMS   the platforms to build, comma-separated (default: this machine's, loaded into
#               the local docker). CI: linux/amd64,linux/arm64, one multi-arch image per tag.
#               More than one platform builds in a temporary BuildKit builder (docker-container
#               driver) and is pushed as one manifest list with PUSH=1, or only built otherwise
#               (a multi-platform image cannot be loaded into the local docker).
#
# The compiling happens in deploy/Dockerfile's build stage, on the build machine for every
# target platform (Go cross-compiles; the final stages run nothing), so the only tools needed
# here are git (for the clean-tree check) and docker with BuildKit and buildx; no emulation.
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

# dirty: "" when the tree matches HEAD, otherwise the porcelain status (or a note
# when git cannot tell, e.g. no git or not a checkout).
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
# The version stamped into the binary: the VERSION file in the repository root, plus the tag
# (picotoot's shape: <VERSION>+<sha8> on main; a dirty local build carries its suffix too).
base=$(tr -d '[:space:]' < VERSION)
version="$base+$TAG"

all_tags=$TAG
if [ "$LATEST" = 1 ]; then all_tags="$all_tags latest"; fi
for t in $EXTRA_TAGS; do all_tags="$all_tags $t"; done

img="$REGISTRY/$name"
if [ "$DRY_RUN" = 1 ]; then
	echo "dry run: TAG=$TAG push=$PUSH platforms=${PLATFORMS:-native} dirty=$([ -n "$dirty" ] && echo yes || echo no)"
	for tag in $all_tags; do echo "  $img:$tag"; done
	exit 0
fi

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
		--target "$TARGET" --build-arg VERSION="$version" $tags $output .
	;;
*)
	echo "==> $img:$TAG${PLATFORMS:+ ($PLATFORMS)}"
	# shellcheck disable=SC2086 # tags is an intentional word list
	DOCKER_BUILDKIT=1 docker build --pull ${PLATFORMS:+--platform "$PLATFORMS"} -f deploy/Dockerfile \
		--target "$TARGET" --build-arg VERSION="$version" $tags .
	if [ "$PUSH" = 1 ]; then
		for tag in $all_tags; do docker push "$img:$tag"; done
	fi
	;;
esac

echo "done: $img @ $all_tags (push=$PUSH, platforms=${PLATFORMS:-native})"
