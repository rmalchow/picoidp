## 1. Form

- [x] 1.1 `grant-row.ts`: the button reads "Add" (`admin.common.add`)
- [x] 1.2 remove the unused `admin.grant.grant` in all languages; `npm run i18n`
- [x] 1.3 `grant-row.spec.ts`: the buttons appear with one choice, Add disabled with the note

## 2. Verify and archive

- [x] 2.1 `ng test admin` and `ng build admin` pass; `development/dev check` passes
- [x] 2.2 `npx openspec validate --all --strict`
- [x] 2.3 sync the delta into `openspec/specs/admin-ui/spec.md` and archive (`openspec archive grant-add-button -y`)
