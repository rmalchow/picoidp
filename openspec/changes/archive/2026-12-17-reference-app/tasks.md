# Tasks

- [x] Add the `reference` project (`frontend/projects/reference/`, `angular.json`, `tsconfig.json` references).
- [x] Render the shared components with fixed data in one page component, with one spec.
- [x] Remove the two static reference HTML files and point the screenshot check at `ng serve reference`.
- [x] Run `npx ng test reference --watch=false`, `npx ng build reference` and `npx ng build admin` from `frontend/`.
- [x] Screenshot check against the running reference app. The baseline was rewritten on purpose: the reference page was redesigned.
- [x] Validate with `npx openspec validate --all --strict`. Archived after `shared-ui-in-workspace`.
