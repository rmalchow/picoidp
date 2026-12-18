## 1. Revert to the inline row

- [x] 1.1 `access.ts`: the dialog and the header Add removed; the grant row last in the grid
- [x] 1.2 `grant-row.ts`: back to the inline row; the button reads "Add"
- [x] 1.3 `styles.css`: the grant row's grid rules restored
- [x] 1.4 remove `admin.grant.title` in all languages; `npm run i18n`

## 2. Verify and archive

- [x] 2.1 `ng test admin` and `ng build admin` pass; `check-css` passes
- [x] 2.2 `development/dev check` passes
- [x] 2.3 `npx openspec validate --all --strict`
- [ ] 2.4 sync the delta into `openspec/specs/admin-ui/spec.md` and archive (`openspec archive inline-grant-row -y`)
