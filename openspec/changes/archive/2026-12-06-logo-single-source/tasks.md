## 1. Favicon

- [x] 1.1 `frontend/projects/{admin,profile}/src/index.html` link `../static/favicon.svg`; delete both `public/favicon.svg` and their `angular.json` asset entries
- [x] 1.2 `docs/brand/README.md`: the favicon is copied to `backend/internal/web/static/` only

## 2. One mark in the apps

- [x] 2.1 Add `kit/src/brand-mark.ts` (`BrandMark`, exported from the kit), replacing the inline SVG in `kit/src/top-bar.ts`, `admin/src/app/sidebar.ts` and `admin/src/app/theme-preview.ts`; `theme-preview.spec.ts` looks for `idp-brand-mark.builtin`
- [x] 2.2 `docs/brand/README.md`: the list of inline copies

## 3. Checks

- [x] 3.1 `backend/scripts/check.sh`: the logo loop over `layout.html`, `brand-mark.ts`, `Page.astro`; `cmp` of the two favicons; the plug icon's Lucide version against `frontend/package.json`
- [x] 3.2 `development/dev ui-check` passes; `npx openspec validate logo-single-source --strict` passes
