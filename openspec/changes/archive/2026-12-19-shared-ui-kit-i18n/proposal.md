# Replace the shared-ui requirements with the kit i18n rule

## Why

`shared-ui` described the copy of the Angular components that the two apps shared, and the generator that
turned the translation files into TypeScript modules for them. The apps now use pico-uikit directly, and the
translations follow the kit's own mechanism (`pico-uikit-i18n`, USAGE.md section 25), so the capability
describes nothing that still exists.

## What changes

- The eleven `shared-ui` requirements are REMOVED. One new requirement stays in the capability: interface texts come
  from the kit's message tool. The capability is kept because an archived spec may not be empty.
- Nothing else changes in this change. The migration of the apps' texts to the kit's mechanism is a separate
  change, so each step is reviewable on its own.

## Rejected

- Keeping the eleven requirements and only editing their text: the requirements would still describe a copy of components and
  a generator that the repository no longer has, so the spec would be wrong in every line.
