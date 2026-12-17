#!/bin/sh
# What CI runs for the frontend: build and test every app, and build the documentation site
# (docs/site). Locally: development/dev ui-check.
set -eu
cd "$(dirname "$0")/.."
# The translations (i18n-source): i18n/ at the repository root is checked (the same keys, plural forms
# and placeholders as English in every language) and every file generated from it must be committed
# as generated: a hand edit, or an edit of i18n/ without npm run i18n, fails here. Needs no package.
node shared-ui/i18n/i18n.mjs --check
# The stylesheets of frontend/projects (picorules ci-ux.md section 7): no literal colour, rgb()/hsl() or px
# font size outside the token file (idp-shared/src/styles/tokens.css), and every var(--name) is defined somewhere.
# Needs no package.
node scripts/check-css.mjs
# The shared UI's boundary (openspec shared-ui-foundation): no relative reach out of frontend/shared-ui/, no picoidp word beyond the
# counted baseline (scripts/shared-ui-boundary.baseline.json, lowered as names are renamed), and the check's own test.
node scripts/check-shared-ui.mjs --baseline scripts/shared-ui-boundary.baseline.json
node --test scripts/check-shared-ui.test.mjs
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
# The fonts the binary serves (backend/internal/web/static/fonts) are generated from the font
# packages and committed (theme-fonts design Decision 4): a package bump without npm run fonts, or a
# hand edit, fails here.
fonts=$(mktemp -d)
trap 'rm -rf "$fonts"' EXIT
node scripts/fonts.mjs "$fonts/out" >/dev/null
diff -r "$fonts/out" ../backend/internal/web/static/fonts >/dev/null || { echo "fonts: backend/internal/web/static/fonts is stale: run npm run fonts in frontend/" >&2; exit 1; }
# The shared stylesheets the server embeds (backend/internal/web/static/shared) are a byte-for-byte copy of
# frontend/shared-ui/styles (openspec shared-ui-go-sync): a missing, extra or changed file fails here. Needs no package.
node scripts/sync-shared-css.mjs --check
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
# The development-only reference page (frontend/projects/reference): its spec renders the page.
node_modules/.bin/ng test reference --watch=false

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
