## 1. Tokens

- [x] 1.1 In `frontend/projects/kit/src/styles/_tokens.scss`, derive `--color-primary`, `-hover`, `-subtle`, `--color-link` and the new `--color-primary-text` from `--accent` in both mixins, with the same intermediate names in each and today's literals as fallbacks (design Decisions 2 to 4); leave `--color-primary-selected` and `--tone-info` as they are
- [x] 1.2 Switch the eight text uses of `--color-primary` (design Context) to `--color-primary-text`

## 2. Admin app

- [x] 2.1 Link `/theme/default.css` in `frontend/projects/admin/src/index.html`
- [x] 2.2 Check that the production build keeps the link as written, and that the admin host serves it through Traefik in the dev stack (ng serve rewrites it to `/admin/theme/default.css`: a dev-only Traefik router strips `/admin` and sends it to the idp; the production build keeps it as written)

## 3. Docs and checks

- [x] 3.1 `docs/users/theming.md`: the default accent also colours the administration (at its next load), not My profile
- [x] 3.2 `development/dev ui-check`, `development/dev check`, `npx openspec validate --strict` pass
- [x] 3.3 By hand in the dev stack (default accent `#c64600`), light and dark: buttons, toggles, chips, the selected nav item, links, focus ring and the top bar's logo in the admin app; the profile app stays blue
