## 1. Component and styles

- [x] 1.1 `combobox.ts`: the chevron while empty; the clear control in its place while the field holds a text; the focus returns on clear
- [x] 1.2 `lists.css`: `.kit-filters > *` centres on its line
- [x] 1.3 `combobox-clear.spec.ts`: chevron when empty, clear in its place with the caller's name, clear empties and refocuses

## 2. Verify and archive

- [x] 2.1 `ng test admin` and `ng test profile` pass; `ng build admin` and `ng build profile` pass; `development/dev check` passes
- [x] 2.2 `npx openspec validate --all --strict`
- [x] 2.3 sync the delta into `openspec/specs/shared-ui/spec.md` and archive (`openspec archive filter-clear-in-field -y`)
