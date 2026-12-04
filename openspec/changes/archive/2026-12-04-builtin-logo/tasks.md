## 1. Sign-in pages

- [x] 1.0 Add `docs/brand/builtin-logo.svg` (design Decisions 1 and 1a: `viewBox="0 0 220 100"`, `fill="currentColor"`, no other colour, the four shape elements in the pinned byte form); in `docs/brand/README.md` add its row with the recolouring one-liner, and correct the line saying the apps inline the PicoIDP mark
- [x] 1.1 In `backend/internal/web/templates/layout.html`, replace the `{{else}}` branch (mark SVG followed by `{{.Theme.Wordmark}}`) with the built-in logo SVG (`class="brand-logo builtin"`, `aria-hidden`, no wordmark text), with a `{{/* … */}}` comment naming the master
- [x] 1.2 In `backend/internal/web/static/idp.css`, remove `.brand-mark` and its comment, and add `.brand-logo.builtin { color: var(--color-link); height: 2rem; width: auto; aspect-ratio: 220 / 100; flex: none; }`
- [x] 1.3 Update `backend/internal/web/theme_test.go`: the logo case checks for no `builtin` (not `brand-mark`, which no longer exists); the logout check asserts `<img class="brand-logo"`; "Without a logo" expects the built-in SVG, `</svg></a>` (no wordmark text) and `aria-label="&lt;b&gt;ACME&lt;/b&gt; home"`; a page under crm's theme carries the built-in SVG, the `accent` body class and crm's theme stylesheet
- [x] 1.4 Regenerate the golden pages (`go test ./internal/web -run Golden -update`), and check that the diff touches only the header

## 2. Admin preview

- [x] 2.1 In `frontend/projects/admin/src/app/theme-preview.ts`, replace `.brand`/`.mark`/`.word` with the built-in SVG (`color: var(--accent)`, `height: 1.4rem; width: auto; aspect-ratio: 220 / 100; flex: none`)
- [x] 2.2 Update `theme-preview.spec.ts`: without a logo, `.top` holds the built-in SVG and not the wordmark text, and the title still names the wordmark; with a logo, no built-in SVG

## 3. Top bars

- [x] 3.1 In `frontend/projects/kit/src/top-bar.ts` and the drawer head of `frontend/projects/admin/src/app/sidebar.ts`, replace the mark's SVG with the built-in logo; keep `.brand-mark`'s size rule, add `color: var(--color-primary)`, and update the comments; update any test that looks for the mark

## 4. Docs and checks

- [x] 4.0 In `backend/scripts/check.sh`, take the four shape lines from `docs/brand/builtin-logo.svg` and fail when `layout.html`, `theme-preview.ts`, `top-bar.ts` or `sidebar.ts` lacks any of them (`grep -qF`; design Decision 1a)
- [x] 4.1 `docs/users/theming.md`: rewrite "Without any theme, the pages show … the mark and the name PicoIDP"; the wordmark row (title and text alternative, not shown in the header); the logo row (replaces the built-in logo); the example table's header column; a note that a wordmark without a logo no longer shows as text (the BREAKING point)
- [x] 4.2 `development/dev test`, `development/dev check`, `development/dev ui-check` pass; `npx openspec validate --strict` passes
- [x] 4.3 By hand in the dev stack, light and dark: `/login` with the default's logo temporarily removed, `/login?return=/oauth2/authorize?client_id=crm` (orange in light, lighter orange in dark), the Settings preview, the profile and admin top bars, and the admin drawer at a narrow width
