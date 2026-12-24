#!/bin/sh
# Shared helpers for the staging and promotion scripts. Sourced, not run.
# Config comes from the environment (set by the calling workflow):
#   FORGEJO    base URL, default https://git.rand0m.me
#   OWNER      owner of the repos and packages, default share
#   REG_USER / REG_TOKEN   package write credentials (the Forgejo package registry)
set -eu

FORGEJO=${FORGEJO:-https://git.rand0m.me}
OWNER=${OWNER:-share}

# step "1/7 title" prints a readable heading; the Forgejo log shows it as a group.
step() { printf '\n== %s\n' "$*"; }
info() { printf '   %s\n' "$*"; }
die()  { printf 'FAILED: %s\n' "$*" >&2; exit 1; }

# pkg_url <project> <version> <file>: a generic-package file on the registry.
pkg_url() { printf '%s/api/packages/%s/generic/%s/%s/%s' "$FORGEJO" "$OWNER" "$1" "$2" "$3"; }

# pkg_put <project> <version> <file>: upload a local file as a package file.
pkg_put() {
  curl -fsS -u "$REG_USER:$REG_TOKEN" -X PUT --upload-file "$3" "$(pkg_url "$1" "$2" "$(basename "$3")")" >/dev/null
}

# image_digest <ref>: the content digest of a pushed image (sha256:...).
image_digest() {
  docker buildx imagetools inspect "$1" --format '{{json .Manifest.Digest}}' | tr -d '"'
}

# login_all: the images live in Harbor, so log in there (the packages use REG_USER/REG_TOKEN over HTTP).
login_all() {
  step "log in to Harbor"
  : "${HARBOR_PASSWORD:?HARBOR_PASSWORD is not set}" "${HARBOR_USER:?HARBOR_USER is not set}"
  echo "$HARBOR_PASSWORD" | docker login harbor.rand0m.me -u "$HARBOR_USER" --password-stdin >/dev/null
}
