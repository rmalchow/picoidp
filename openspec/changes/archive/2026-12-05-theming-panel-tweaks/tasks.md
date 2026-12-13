Paths are under `frontend/projects/admin/src/app/` unless written out. UI only.

## 1. Preview alignment

- [x] 1.1 `theme-editor.ts`: the "Preview" `<h3>` replaced by a grid row: "Preview" in the label column, `idp-theme-preview` in the value column
- [x] 1.2 `theme-preview.ts`: the figure's `max-width` removed, so the frame fills the value column; the page area keeps `aspect-ratio: 16 / 10`

## 2. Inherited look on a client

- [x] 2.1 `inherits(k)`: client only; locked, or no own value and nothing typed during this edit; `shownValue` shows the inherited value then, never written to the draft
- [x] 2.2 `.inh` (dashed, muted text, sunken background) and `aria-description` on inherited inputs, textarea and swatch; image box dashed and muted with visually hidden "Follows the default", also without a default image
- [x] 2.3 `typed` list: the first `input` makes a field own; reset, or leaving it empty (`blur`, added in review), removes it from the list; cleared on Edit/Cancel/Save
- [x] 2.4 Reset offered on any non-inherited text (an own value or a field typed into)

## 3. Read-only while saving

- [x] 3.1 `ro()` (`!editing() || busy()`) for inputs, textarea and swatch; override switches read-only while busy; the colour picker closed on Save

## 4. Style budget, specs, docs

- [x] 4.1 `label.upload` from `theme-editor.ts` and `client-logo.ts` to `styles.scss`
- [x] 4.2 `theme-editor.spec.ts`: assertions that pinned the placeholder updated, the `rows` helper skips the preview row (review); no new tests
- [x] 4.3 `docs/users/theming.md`: how a following field and a locked field look
- [x] 4.4 Spec delta `admin-ui`: "Theme editing", "Theme preview"; `npx openspec validate theming-panel-tweaks --strict`

## 5. Checks

- [x] 5.1 `development/dev ui-check` — done in the final combined checks (2026-12-05)
- [x] 5.2 By the owner, in the browser: Settings › Theming and crm's Theming tab (preview aligned with the fields; inherited vs. own fields in view and edit mode; type into an inherited field; reset; locked field; nothing editable while saving) — deferred: archived before this check (2026-12-05) — auto-checked 2026-12-12 (headless Chromium/Firefox, Playwright)
