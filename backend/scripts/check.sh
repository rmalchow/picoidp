#!/bin/sh
# The structural checks, exactly as CI runs them. Locally: development/dev check.
set -eu
cd "$(dirname -- "$0")/.."
# gofmt -l exits 0 either way; what it prints is the failure.
unformatted=$(gofmt -l .)
if [ -n "$unformatted" ]; then
	echo "gofmt: these files need formatting:"; echo "$unformatted"; exit 1
fi
go vet ./...
# The test suites' cheap password hashing never reaches the binary: only _test.go files may lower
# the Argon2id cost.
# find, not grep --include: the tools image's grep is BusyBox's.
if find . -name '*.go' ! -name '*_test.go' ! -path './internal/auth/password.go' -exec grep -Hn 'UseTestHashCost()' {} + | grep .; then
	echo "auth.UseTestHashCost: only test files may call it"; exit 1
fi
# The release build has no cgo: SQLite is pure Go (modernc), so one static binary serves all
# three databases. A cgo dependency sneaking in fails here.
CGO_ENABLED=0 go build -tags release -o /dev/null ./cmd/idp
# Migration parity: the three dialect directories must hold the same file names. Needs no
# database, so a migration forgotten in one dialect fails before any test server is involved.
go test -count=1 ./migrations/
# The catalog check: every language holds the English keys, placeholders and plural forms, no markup,
# no unused or unknown key, the same mail templates (i18n-sign-in design.md Decision 13).
go test -count=1 ./internal/i18n/
# The sign-in pages' stylesheet uses logical properties only, so a right-to-left page mirrors
# (i18n-sign-in design.md Decision 14).
if grep -nE '(^|[^-])(left|right)[[:space:]]*:|(margin|padding|border)-(left|right)|text-align:[[:space:]]*(left|right)|float:[[:space:]]*(left|right)' internal/web/static/idp.css; then
	echo "idp.css: use logical properties (inline-start/end) instead of left/right"; exit 1
fi
go mod tidy -diff
# The Go licence texts the binary carries (internal/notices/go-modules.txt) must match the modules
# it compiles: a dependency change without `go generate ./internal/notices` fails here, as does a
# module whose licence is not recognised (third-party-notices design.md Decision 6).
go run ./internal/notices/gen -check
# The built-in logo is inlined in three places (the apps' copy is the kit's BrandMark); each must
# hold docs/brand/builtin-logo.svg's shape lines verbatim (builtin-logo design.md Decision 1a). The
# favicon is served from one copy of docs/brand/favicon.svg.
grep -E '^<(path|rect) ' ../docs/brand/builtin-logo.svg | while IFS= read -r shape; do
	for f in internal/web/templates/layout.html ../frontend/projects/admin/src/app/brand-mark.ts ../docs/site/src/layouts/Page.astro; do
		grep -qF -- "$shape" "$f" || { echo "built-in logo: $f differs from docs/brand/builtin-logo.svg"; exit 1; }
	done
done
cmp -s ../docs/brand/favicon.svg internal/web/static/favicon.svg || { echo "favicon: internal/web/static/favicon.svg differs from docs/brand/favicon.svg"; exit 1; }
# The sign-in pages' generic application icon is Lucide's "plug" of the version the apps carry.
lucide=$(sed -n 's/^ *"lucide": "\([^"]*\)".*/\1/p' ../frontend/package.json)
grep -qF "Lucide $lucide \"plug\"" internal/web/templates/layout.html || { echo "app icon: layout.html's Lucide plug is not lucide $lucide (frontend/package.json)"; exit 1; }
# idp.css copies the kit's design tokens as plain values: each token of its light :root and dark
# block that _tokens.scss defines for the same colour scheme must carry the kit's value, the palette
# and the accent fallbacks resolved. Apart on purpose: the card's radius and shadow, and the text on primary fills (the inverse text colour, the same value).
tokens=../frontend/node_modules/@pico/pico-uikit/styles/tokens.css
palette=$(sed -n 's/^ *\(--\(white\|gray-[0-9]*\|blue-[0-9]*\|green-[0-9]*\|red-[0-9]*\)\): \(#[0-9a-f]*\);$/s|var(\1)|\3|g/p' "$tokens")
# The kit's tokens of one scheme. Its values are resolved as a browser
# would for that scheme: light-dark(<light>, <dark>) keeps the scheme's branch, var(--palette) takes the palette's
# value, var(--token) the token's own value, and var(--accent…, <fallback>) the fallback (the app's accent is never
# set here); nesting is allowed.
kit() {
	awk -v want="$1" '
	function trim(v) { sub(/^ +/, "", v); sub(/ +$/, "", v); return v }
	function resolve(v,   out, rest, pre, kind, s, d, i, c, n, args, cur, tail, whole, rep, fb, k) {
		out = ""; rest = v
		while (match(rest, /light-dark\(|var\(/)) {
			pre = substr(rest, 1, RSTART - 1); kind = substr(rest, RSTART, RLENGTH); s = RSTART + RLENGTH
			whole = substr(rest, RSTART)
			d = 1; cur = ""; n = 0
			for (i = s; i <= length(rest); i++) {
				c = substr(rest, i, 1)
				if (c == "(") d++
				else if (c == ")") { d--; if (d == 0) break }
				else if (c == "," && d == 1) { args[++n] = trim(cur); cur = ""; continue }
				cur = cur c
			}
			args[++n] = trim(cur)
			tail = substr(rest, i + 1)
			whole = substr(rest, RSTART, i - RSTART + 1)
			if (kind == "light-dark(") rep = resolve(args[want == "light" ? 1 : 2])
			else if (args[1] in pal) rep = pal[args[1]]
			else if (args[1] in raw) rep = resolve(raw[args[1]])
			else if (n >= 2) { fb = args[2]; for (k = 3; k <= n; k++) fb = fb ", " args[k]; rep = resolve(fb) }
			else rep = whole
			out = out pre rep
			rest = tail
		}
		return out rest
	}
	FNR == NR {
		if ($0 ~ /^ *--(white|gray-[0-9]+|blue-[0-9]+|green-[0-9]+|red-[0-9]+): #[0-9a-f]+;$/) {
			v = $0; sub(/^ */, "", v); sub(/;$/, "", v); split(v, a, ": "); pal[a[1]] = a[2]
		}
		next
	}
	/^:root\[data-theme='dark'\]/ { o = 1 }
	o && /^}/ { o = 0; next }
	/^ *--[a-z0-9-]+: .*;$/ && (!o || want == "dark") {
		v = $0; sub(/^ */, "", v); name = v; sub(/:.*/, "", name)
		val = v; sub(/^[^:]*: /, "", val); sub(/;$/, "", val)
		if (!(name in raw)) order[++m] = name
		raw[name] = val
	}
	END { for (j = 1; j <= m; j++) print order[j] ": " resolve(raw[order[j]]) ";" }
	' "$tokens" "$tokens"
}
kit_light=$(kit light)
kit_dark=$(kit dark)
awk '/^@media \(prefers-color-scheme: dark\)/ { d = 1 } d && /^}/ { exit } /^ *--[a-z0-9-]+: .*;$/ { sub(/^ */, ""); print (d ? "dark " : "light ") $0 }' internal/web/static/idp.css |
	while read -r scheme line; do
		name=${line%%:*}
		case $name in --radius-l | --shadow-card | --color-on-primary) continue ;; esac
		# A value that refers to another token (var(--x)) is the same colour as that token, which is compared itself.
		case $line in *var\(*) continue ;; esac
		if [ "$scheme" = dark ]; then kit=$kit_dark; else kit=$kit_light; fi
		printf '%s\n' "$kit" | grep -q -- "^$name:" || continue
		printf '%s\n' "$kit" | grep -qxF -- "$line" || { echo "design tokens: idp.css ($scheme) $line differs from the kit's _tokens.scss"; exit 1; }
	done
# The top bar is one written spec drawn twice, by the sign-in pages (idp.css) and the apps (the kit;
# one-top-bar): the tokens it is drawn from must be in both files, so that the comparison above holds them.
for name in --topbar-height --topbar-logo-max-height --topbar-logo-max-width --color-topbar-bg --color-border \
	--color-surface-hover --color-surface-raised --shadow-pop --radius-pill; do
	grep -q -- "^ *$name: " internal/web/static/idp.css || { echo "top bar: idp.css lacks $name"; exit 1; }
	grep -q -- "^ *$name: " ../frontend/node_modules/@pico/pico-uikit/styles/tokens.css || { echo "top bar: _tokens.scss lacks $name"; exit 1; }
done
