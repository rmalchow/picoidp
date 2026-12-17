## 1. Component

- [x] 1.1 `combobox.ts`: `(focus)="show()"` on the field; the doc comment says focus opens the list
- [x] 1.2 `shared-ui/angular/combobox.spec` (or the admin spec that uses it): focus on an empty field runs the search once

## 2. Verify and archive

- [x] 2.1 `ng test admin` and `ng test profile` pass; `ng build admin` and `ng build profile` pass; `development/dev check` passes
- [x] 2.2 `npx openspec validate --all --strict`
- [x] 2.3 sync the delta into `openspec/specs/shared-ui/spec.md` and archive (`openspec archive focus-opens-combobox -y`)
