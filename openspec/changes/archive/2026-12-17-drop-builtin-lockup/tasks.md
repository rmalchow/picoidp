## 1. Specs

- [x] 1.1 MODIFIED *Themed pages* (theming): the top bar's logo and text rule, and the scenarios that named the lockup
- [x] 1.2 MODIFIED *Theme texts in every language* (theming): the built-in name scenario
- [x] 1.3 MODIFIED *Theme preview* and *Admin app accent* (admin-ui)
- [x] 1.4 `npx openspec validate drop-builtin-lockup --strict`

## 2. Code

- [x] 2.1 Remove the lockup component and its `BUILTIN_BRAND` slot from the apps and the shared kit; remove the
      `.bar-accent kit-brand-lockup` rule from `frontend/shared-ui/styles/`
- [x] 2.2 Remove the built-in lockup section of `backend/scripts/check.sh`
- [x] 2.3 Replace the lockup in `docs/site/src/layouts/Page.astro` with the built-in logo and the text `PicoIDP`;
      remove `.brand-mark.lockup` from `docs/site/src/styles/docs.css`
- [x] 2.4 Delete `docs/brand/builtin-lockup.svg`; update `docs/brand/README.md` and `docs/brand/guidelines.html`
- [x] 2.5 Update `docs/users/theming.md`
- [x] 2.6 Run `development/dev ui-check` and `development/dev check`

## 3. Archive

- [x] 3.1 Sync the deltas into `openspec/specs/` and archive the change (`/opsx:archive`)
