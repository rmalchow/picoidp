#!/bin/sh
# What CI runs for the frontend: build and test every app, and build the documentation site
# (docs/site). Locally: development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
# The stylesheets of frontend/projects (picorules ci-ux.md section 7): no literal colour, rgb()/hsl() or px
# font size outside the kit's token file (node_modules/@pico/pico-uikit/styles/tokens.css), and every var(--name) is defined somewhere.
# Needs no package.
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node scripts/check-css.mjs
# The fonts the binary serves (backend/internal/web/static/fonts) are generated from the font
# packages and committed (theme-fonts design Decision 4): a package bump without npm run fonts, or a
# hand edit, fails here.
fonts=$(mktemp -d)
trap 'rm -rf "$fonts"' EXIT
node scripts/fonts.mjs "$fonts/out" >/dev/null
diff -r "$fonts/out" ../backend/internal/web/static/fonts >/dev/null || { echo "fonts: backend/internal/web/static/fonts is stale: run npm run fonts in frontend/" >&2; exit 1; }
# The browser key script of "Remember me" (backend/internal/web/static/remember.js): Node's own
# test runner, WebCrypto and a vm context, no dependency (remember-me design.md Decision 17).
node --test scripts/remember.test.mjs
# The code boxes' script (backend/internal/web/static/code.js), with the mail and the device alphabet.
node --test scripts/code.test.mjs
# Each production build carries Angular's package licence list, which /attributions links
# (third-party-notices design.md Decision 7): a build without it fails, naming the app.
for app in profile admin; do
	node_modules/.bin/ng build "$app"
	[ -f "../backend/internal/spa/dist/$app/3rdpartylicenses.txt" ] || { echo "$app: 3rdpartylicenses.txt missing from the build"; exit 1; }
done
node_modules/.bin/ng test profile --watch=false
node_modules/.bin/ng test admin --watch=false

# The documentation site: astro build writes ../backend/internal/docs/dist/site and fails on a
# content error or a broken /docs link. The /docs CSP allows no inline script or style
# (openspec docs-site design.md Decision 6): the built pages must carry none. A script is allowed only as a file
# of the site, `<script src=…>` (the search, openspec docs-search).
cd ../docs/site
export ASTRO_TELEMETRY_DISABLED=1
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/astro build
if grep -rlP '<script(?![^>]*\ssrc=)|<style|<[a-zA-Z][^>]*\sstyle=' ../../backend/internal/docs/dist/site; then
	echo "docs: the pages above carry an inline script or style, which the /docs CSP blocks" >&2
	exit 1
fi
