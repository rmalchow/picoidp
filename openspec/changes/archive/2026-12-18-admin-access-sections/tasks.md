## 1. Panel and dialog

- [x] 1.1 `access.ts`: inherited rows first, then "Granted here"; the Add control in the card head; the grant form in a dialog
- [x] 1.2 `grant-row.ts`: the form stacks in the dialog; emits `finished` on a full grant and on Cancel; `reset()` public
- [x] 1.3 `styles.css`: the grant row's grid rules removed
- [x] 1.4 texts: "Granted here" and "Grant access" in all seven languages; `npm run i18n`
- [x] 1.5 `access.spec.ts`: the section order

## 2. Verify and archive

- [x] 2.1 `ng test admin` and `ng build admin` pass; `development/dev check` passes
- [x] 2.2 `npx openspec validate --all --strict`
- [x] 2.3 sync the delta into `openspec/specs/admin-ui/spec.md` and archive (`openspec archive admin-access-sections -y`)
