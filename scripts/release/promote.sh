#!/bin/sh
# Promote the staged build of a tagged commit to a release. Never builds the images or the binaries.
#
#   promote.sh <project> <tag>        e.g. promote.sh picoidp v0.9.0
#
# The tag is the release version. The staged build (built on main) carries the commit, not the version; the
# version comes from the tag here: the images are retagged, and the Helm chart is packaged from the tagged checkout.
# Run from a checkout at the tag, with full history (fetch-depth 0).
# Env: REG_USER, REG_TOKEN (package write), RELEASE_TOKEN (repo write: the release),
#      HARBOR_USER, HARBOR_PASSWORD (Harbor, where the images and the chart are), plus the lib.sh settings.
. "$(dirname "$0")/lib.sh"

[ $# -eq 2 ] || die "usage: promote.sh <project> <tag>"
project=$1; tag=$2
api="$FORGEJO/api/v1/repos/$OWNER/$project"
auth_api="Authorization: token ${RELEASE_TOKEN:?RELEASE_TOKEN is not set}"
ver=${tag#v}

step "1/7 tag: plain vX.Y.Z (the release version)"
printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || die "$tag is not vX.Y.Z; pre-releases are not promoted"
info "$tag"

step "2/7 commit: built on main"
commit=$(git rev-parse "$tag^{commit}")
sha8=$(printf '%s' "$commit" | cut -c1-8)
git fetch --quiet origin main
git merge-base --is-ancestor "$commit" origin/main || die "$tag points at $sha8, which is not on main"
info "$tag -> $sha8 (on main)"
tmp=$(mktemp -d)
curl -fsS -u "$REG_USER:$REG_TOKEN" -o "$tmp/manifest.json" "$(pkg_url "$project" "$sha8" manifest.json)" \
  || die "no staging build for $sha8: it was not built on main, or it has expired. Push a commit to main and tag that."
info "manifest found: $(jq -r '.files | length' "$tmp/manifest.json") files, $(jq -r '.images | length' "$tmp/manifest.json") images"

step "3/7 status: main's checks passed for this commit"
# Only the CI contexts count: this job's own status (release / ...) is pending while it runs.
statuses=$(curl -fsS -H "$auth_api" "$api/commits/$commit/status" | jq -c '[.statuses[] | select(.context | startswith("release /") | not)]')
ci_total=$(printf '%s' "$statuses" | jq 'length')
ci_bad=$(printf '%s' "$statuses" | jq '[.[] | select(.status != "success")] | length')
[ "$ci_total" -gt 0 ] && [ "$ci_bad" -eq 0 ] || die "CI statuses for $commit: $ci_total checks, $ci_bad not success"
info "CI: $ci_total checks, all success"

login_all

step "4/7 verify: every staged file and image is there and matches"
jq -r '.files[] | "\(.name) \(.sha256)"' "$tmp/manifest.json" | while read -r name want; do
  curl -fsS -u "$REG_USER:$REG_TOKEN" -o "$tmp/$name" "$(pkg_url "$project" "$sha8" "$name")" \
    || { info "MISSING file $name"; exit 1; }
  got=$(sha256sum "$tmp/$name" | cut -d' ' -f1)
  [ "$got" = "$want" ] || { info "CHECKSUM differs: $name"; exit 1; }
  info "ok  $name"
done || die "file check failed"
jq -r '.images[] | "\(.name) \(.digest)"' "$tmp/manifest.json" | while read -r name want; do
  got=$(image_digest "$name:$sha8") || { info "MISSING image $name:$sha8"; exit 1; }
  [ "$got" = "$want" ] || { info "DIGEST differs: $name:$sha8"; exit 1; }
  info "ok  $name:$sha8"
done || die "image check failed"

step "5/7 release: $tag does not exist yet"
code=$(curl -s -o /dev/null -w '%{http_code}' -H "$auth_api" "$api/releases/tags/$tag")
[ "$code" = 404 ] || die "release $tag already exists (HTTP $code): versions are never overwritten"
info "free"

step "6/7 binary: the picoidp image reports its commit"
got=$(docker run --rm --pull always "harbor.rand0m.me/public/picoidp:$sha8" version)
[ "$got" = "picoidp $sha8" ] || die "version: got '$got', want 'picoidp $sha8'"
info "$got"

step "7/7 promote: images, the chart from the tag, the files and checksums, then the release last"
jq -r '.images[].name' "$tmp/manifest.json" | while read -r name; do
  docker buildx imagetools create -t "$name:$tag" -t "$name:latest" "$name:$sha8" >/dev/null
  info "image $name:$tag (and latest)"
done
helm package "$PWD/deploy/helm/picoidp" --version "$ver" --app-version "$tag" -d "$tmp" >/dev/null
chart="$project-$ver.tgz"
echo "$HARBOR_PASSWORD" | helm registry login harbor.rand0m.me -u "$HARBOR_USER" --password-stdin >/dev/null
helm push "$tmp/$chart" oci://harbor.rand0m.me/public/charts
info "chart oci://harbor.rand0m.me/public/charts/$project:$ver"
(cd "$tmp" && sha256sum $(jq -r '.files[].name' manifest.json) "$chart" > SHA256SUMS)
for name in $(jq -r '.files[].name' "$tmp/manifest.json") "$chart" SHA256SUMS; do
  pkg_put "$project" "$tag" "$tmp/$name"
  info "package $project/$tag/$name"
done

prev=$(git tag --list 'v*' --sort=-v:refname | grep -vx "$tag" | head -1 || true)
if [ -n "$prev" ]; then log=$(git log --no-merges --format='- %s' "$prev..$tag")
else log=$(git log --no-merges --format='- %s' "$tag"); fi
body=$(jq -n --arg tag "$tag" --arg name "$project $tag" --arg sha "$sha8" --arg log "$log" \
  '{tag_name:$tag, name:$name, body:("## " + $tag + "\n\nBuilt from commit " + $sha + " (main).\n\nChanges:\n" + $log + "\n\nVerify with SHA256SUMS."), draft:false, prerelease:false}')
resp=$(curl -fsS -X POST -H "$auth_api" -H 'Content-Type: application/json' -d "$body" "$api/releases")
id=$(printf '%s' "$resp" | jq -er .id)
for name in $(jq -r '.files[].name' "$tmp/manifest.json") "$chart" SHA256SUMS; do
  curl -fsS -H "$auth_api" -F "attachment=@$tmp/$name" "$api/releases/$id/assets?name=$name" >/dev/null
  info "attached $name"
done
info "release $tag created: $FORGEJO/$OWNER/$project/releases/tag/$tag"
rm -rf "$tmp"
