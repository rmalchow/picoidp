## 1. Pages

- [x] 1.1 `static/scheme.js`: read `idp.theme`, set `data-theme` before paint, show and wire the button
- [x] 1.2 `templates/layout.html`: the script in `<head>` without defer; the hidden button before the language menu; Lucide moon and sun; credits on `/attributions`
- [x] 1.3 `web/web.go`: one policy with `script-src 'self'` on every page; the `scripted` list removed; `/static/scheme.js` served
- [x] 1.4 `static/idp.css`: every dark block twice (preference and stored choice), `color-scheme` per choice, the button's styles; the brand pushes the switch and menus to the end
- [x] 1.5 `i18n/*/signin.json`: `layout.scheme_dark`, `layout.scheme_light` in all languages (the apps' texts)

- [x] 1.6 A light-only top bar shadow (`--shadow-topbar`) in `idp.css` and the kit's tokens and top bar; mirrored in the admin preview

## 2. Tests and docs

- [x] 2.1 `web/scheme_test.go`: dark rules and their twins equal; the script and button on a page; the policy
- [x] 2.2 Policy assertions in existing tests use the one policy; golden pages regenerated
- [x] 2.3 `docs/users/`: the switch on the sign-in pages; `CHANGELOG.md`
- [x] 2.4 Run `development/dev test`, `check`, `ui-check`
