#!/bin/sh
# What CI runs for the frontend: build and test every app. Locally: development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/ng build profile
node_modules/.bin/ng build admin
node_modules/.bin/ng test profile --watch=false
node_modules/.bin/ng test admin --watch=false
