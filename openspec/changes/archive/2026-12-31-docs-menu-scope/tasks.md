Paths are relative to the repository root.

## 1. Spec

- [x] 1.1 The requirement "Documentation content" restated in full in `specs/platform/spec.md`, with "every other Markdown file of the folder"; the rest of it unchanged (the checker already excludes `README.md`: `docs/site/check.mjs`, `checkSources`)
- [x] 1.2 `npx openspec validate docs-menu-scope --strict`, then archive, which syncs the delta into `openspec/specs/platform/spec.md`
