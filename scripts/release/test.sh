#!/bin/sh
# Offline tests for stage.sh and promote.sh: curl and docker are stubbed, git runs for real in a throwaway repo.
#   sh scripts/release/test.sh
set -eu
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
stubs="$work/stubs"; mkdir -p "$stubs"

# curl stub: logs its arguments; any GET fails, so nothing is read from a registry.
cat > "$stubs/curl" <<'STUB'
#!/bin/sh
echo "curl $*" >> "$WORK/curl.log"
case "$*" in
  *"-X PUT"*) exit 0 ;;
  *) exit 22 ;;
esac
STUB
# docker stub: imagetools inspect returns a fixed digest.
cat > "$stubs/docker" <<'STUB'
#!/bin/sh
echo "docker $*" >> "$WORK/docker.log"
echo '"sha256:feedface"'
STUB
chmod +x "$stubs"/*
export WORK="$work" PATH="$stubs:$PATH"
export GITHUB_SHA=2a054eb6f00d1234567890abcdef1234567890ab REG_USER=bot REG_TOKEN=t RELEASE_TOKEN=r

fail() { echo "FAIL: $*" >&2; exit 1; }

# 1. stage.sh writes a manifest with the file checksums and image digests, and uploads it last.
dist="$work/dist"; mkdir "$dist"
printf 'alpha' > "$dist/picoidp-linux-amd64.tar.gz"
printf 'beta'  > "$dist/SHA256SUMS"
sh "$here/stage.sh" picoidp "$dist" git.rand0m.me/share/picoidp:2a054eb6 > "$work/stage.out"
m="$dist/manifest.json"
[ "$(jq -r .sha "$m")" = "$GITHUB_SHA" ] || fail "manifest sha"
[ "$(jq -r '.images[0].name' "$m")" = git.rand0m.me/share/picoidp ] || fail "image name"
[ "$(jq -r '.images[0].digest' "$m")" = sha256:feedface ] || fail "image digest"
[ "$(jq -r '.files | length' "$m")" = 2 ] || fail "two files"
[ "$(jq -r '.files[] | select(.name=="picoidp-linux-amd64.tar.gz") | .sha256' "$m")" = \
  "$(printf alpha | sha256sum | cut -d' ' -f1)" ] || fail "file checksum"
tail -1 "$work/curl.log" | grep -q 'generic/picoidp/2a054eb6/manifest.json' || fail "manifest uploaded last under sha8"
echo "ok  stage writes the manifest, manifest last"

# 2. promote.sh refuses a pre-release tag before touching the network.
: > "$work/curl.log"
if sh "$here/promote.sh" picoidp v0.36.0-rc1 > "$work/p1.out" 2>&1; then fail "rc tag accepted"; fi
grep -q 'not promoted' "$work/p1.out" || fail "rc message"
[ ! -s "$work/curl.log" ] || fail "rc tag reached the network"
echo "ok  pre-release tag refused, no network"

# 3. promote.sh refuses a tag whose commit is not on main.
repo="$work/repo"; mkdir "$repo"; cd "$repo"
git init -q -b main; git -c user.name=t -c user.email=t@t commit -q --allow-empty -m base
git remote add origin "$repo"
git checkout -q -b side; git -c user.name=t -c user.email=t@t commit -q --allow-empty -m side
git tag -a v9.9.9 -m v9.9.9
git checkout -q main
if sh "$here/promote.sh" picoidp v9.9.9 > "$work/p2.out" 2>&1; then fail "off-main tag accepted"; fi
grep -q 'not on main' "$work/p2.out" || fail "off-main message: $(cat "$work/p2.out")"
echo "ok  tag off main refused"
# 4. promote.sh end to end, offline: the release is created as a draft, its files are attached, then it is
# published; latest moves only for the highest published version. Registry, Forgejo and Harbor are stubs.
pr="$work/promote"; mkdir "$pr"; cd "$pr"
git init -q -b main; git -c user.name=t -c user.email=t@t commit -q --allow-empty -m base
git remote add origin "$pr"; git tag -a v0.9.6 -m v0.9.6; git tag -a v0.11.0 -m v0.11.0
alpha=$(printf alpha | sha256sum | cut -d' ' -f1)
jq -n --arg sha "$alpha" '{sha:"x", files:[{name:"picoidp-linux-amd64.tar.gz", sha256:$sha}], images:[{name:"git.rand0m.me/share/picoidp", digest:"sha256:feedface"}]}' > "$work/manifest.json"
stubs2="$work/stubs2"; mkdir "$stubs2"
cat > "$stubs2/curl" <<'STUB'
#!/bin/sh
echo "curl $*" >> "$WORK/curl2.log"
out=""; prev=""
for a in "$@"; do [ "$prev" = "-o" ] && out=$a; prev=$a; done
url=$(printf '%s\n' "$@" | tail -1)
case "$*" in
  *"-X PATCH"*|*"-X PUT"*|*assets*) exit 0 ;;
  *"-X POST"*) echo '{"id":7}'; exit 0 ;;
esac
case "$url" in
  *manifest.json) cp "$WORK/manifest.json" "$out"; exit 0 ;;
  *picoidp-linux-amd64.tar.gz) printf alpha > "$out"; exit 0 ;;
  */commits/*) echo '{"statuses":[{"context":"ci / ci","status":"success"}]}'; exit 0 ;;
  */releases/tags/*) echo 404; exit 0 ;;
  */releases\?limit=*) cat "$WORK/releases.json"; exit 0 ;;
esac
exit 22
STUB
cat > "$stubs2/crane" <<'STUB'
#!/bin/sh
echo "crane $*" >> "$WORK/crane.log"
case "$1" in digest) echo sha256:feedface ;; esac
STUB
cat > "$stubs2/helm" <<'STUB'
#!/bin/sh
echo "helm $*" >> "$WORK/helm.log"
if [ "$1" = package ]; then
  d=""; v=""; prev=""
  for a in "$@"; do [ "$prev" = -d ] && d=$a; [ "$prev" = --version ] && v=$a; prev=$a; done
  printf chart > "$d/picoidp-$v.tgz"
fi
STUB
chmod +x "$stubs2"/*
run() { # run <tag>: promote it with the release list in $WORK/releases.json
  : > "$work/curl2.log"; : > "$work/crane.log"
  ( export WORK="$work" PATH="$stubs2:$PATH" REG_USER=bot REG_TOKEN=t RELEASE_TOKEN=r HARBOR_USER=h HARBOR_PASSWORD=p
    sh "$here/promote.sh" picoidp "$1" ) > "$work/run-$1.out" 2>&1 || { cat "$work/run-$1.out"; fail "promote $1 failed"; }
}
# An older tag: the list has v0.10.0 published, so latest stays where it is.
printf '[{"tag_name":"v0.10.0","draft":false},{"tag_name":"v0.9.9","draft":false},{"tag_name":"v0.9.6","draft":false}]' > "$work/releases.json"
run v0.9.6
grep -q 'latest stays on v0.10.0' "$work/run-v0.9.6.out" || fail "older tag moved latest"
grep -q ' latest' "$work/crane.log" && fail "crane tagged latest for an older version"
# Order: the POST that creates the draft, then the attachments, then the publish (PATCH) last.
post=$(grep -n -- '-X POST' "$work/curl2.log" | cut -d: -f1); last_asset=$(grep -n 'assets' "$work/curl2.log" | tail -1 | cut -d: -f1)
patch=$(grep -n -- '-X PATCH' "$work/curl2.log" | cut -d: -f1)
[ -n "$post" ] && [ "$post" -lt "$last_asset" ] && [ "$last_asset" -lt "$patch" ] || fail "release order: draft, files, publish"
grep -q 'name=picoidp-helm-chart.tgz' "$work/curl2.log" || fail "chart attached without its version"
grep -q 'picoidp-0.9.6.tgz' "$work/curl2.log" && fail "a versioned chart file was published" || true
echo "ok  older version: draft, files, publish; latest stays; chart named without version"
# A new highest version: the list has it published, so latest moves to it.
printf '[{"tag_name":"v0.11.0","draft":false},{"tag_name":"v0.10.0","draft":false},{"tag_name":"v0.9.9","draft":false}]' > "$work/releases.json"
run v0.11.0
grep -q 'crane tag .* v0.11.0' "$work/crane.log" || fail "version tag missing"
grep -q 'crane tag .* latest' "$work/crane.log" || fail "latest did not move for the highest version"
echo "ok  highest version moves latest"
cd "$here"
echo "all offline checks passed"
