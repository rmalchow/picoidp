#!/bin/sh
# What CI runs for the frontend: build and test every app, and build the documentation site
# (docs/site). Locally: development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/ng build profile
node_modules/.bin/ng build admin
node_modules/.bin/ng test profile --watch=false
node_modules/.bin/ng test admin --watch=false

# The documentation site: astro build writes ../backend/internal/docs/dist/site and fails on a
# content error or a broken /docs link. The /docs CSP allows no inline script or style
# (openspec docs-site design.md Decision 6): the built pages must carry none.
cd ../docs/site
export ASTRO_TELEMETRY_DISABLED=1
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/astro build
if grep -rlE '<script|<style|<[a-zA-Z][^>]*[[:space:]]style=' ../../backend/internal/docs/dist/site; then
	echo "docs: the pages above carry an inline script or style, which the /docs CSP blocks" >&2
	exit 1
fi
