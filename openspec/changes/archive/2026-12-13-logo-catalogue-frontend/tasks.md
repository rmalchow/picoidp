## 1. Catalogue in the admin app

- [x] 1.1 Move the manifest, licence texts, hand-drawn marks and notice to `frontend/projects/admin/src/app/app-logos/`; add the final simplified logos as `svg/<name>.svg` (Open WebUI traced, no longer unaltered)
- [x] 1.2 Rewrite `frontend/scripts/app-logos.mjs` as the intake script: licence checks over every entry; draws, flattens and simplifies only entries without a file; writes `catalogue.ts` (names, titles, sprite) and `public/app-logo-credits.html`
- [x] 1.3 Logo card: lazy-load the catalogue, show data-URL images, pick = draw on a canvas and upload a 256×256 PNG; link the credits
- [x] 1.4 Admin build copies `public/`; remove `app-logos.ts`; texts in all languages

## 2. Backend

- [x] 2.1 Remove `internal/applogos`, `GET /static/app-logos/{file}`, `/attributions/licenses/{file}` and the logo table; `/attributions` links the credits page where the admin app is served
- [x] 2.2 `Client.Logo`: "" or an upload; a name refused with 422; a stored name counts as no logo (no URL, `logo: ""`)

## 3. Docs and checks

- [x] 3.1 Docs (client logos, attributions), CHANGELOG
- [x] 3.2 Suites (run at the end of the series)
