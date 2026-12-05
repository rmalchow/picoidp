## Why

Three owner tweaks (2026-12-05) to the Theming panels that `theming-follow-default` just reworked
(`frontend/projects/admin/src/app/theme-editor.ts`):

- **Preview alignment.** The "Preview" heading and the fixed ~36rem preview frame started at the
  card's left edge and lined up with nothing.
- **Own vs. inherited.** On a client, an inherited field was an empty input with the default's value
  as a grey placeholder: too subtle to tell apart from an own value.
- **Edits during a save.** While Save ran, inputs stayed editable and what was typed then was silently
  dropped.

## What Changes

- **Preview as a grid row.** "Preview" is a row label in the label column; the frame and its caption
  fill the value column (left and right edges flush with the fields), the "Clients may override"
  column stays empty. The frame scales with the column; its page area keeps its 16:10 proportion
  (`theme-preview.ts` loses its `max-width`); the browser-tab strip above it and the text sizes stay
  fixed, as a real browser's do, so only the page area grows. Both panels share the component, so both
  get it.
- **Inherited look (client only).** A field without an own value shows the value that applies
  instead (the default's, else the built-in one) *as its value*, in a dashed outline with muted text
  and background; the accent's swatch and an inherited image are dimmed, the image box dashed and
  muted too, also when it only names "Built-in logo" / "None". No tag: the look alone marks it. Screen
  readers get `aria-description="Follows the default"` (an image box: visually hidden text). Own values
  look like ordinary fields, with the reset button (edit mode) in the right column, which stays
  reserved for reset or lock, so nothing moves. Locked fields keep the inherited look, disabled, with
  the lock. The default's panel is unchanged: an empty field there still shows the built-in value as
  placeholder.
- **How an inherited field becomes own** (the brief left this to the implementer): on the first
  `input` event, i.e. the first keystroke, paste or colour pick. The field starts from the text shown,
  so the administrator edits the inherited value rather than retyping it. Focusing or tabbing through
  fires no `input` and changes nothing. A field emptied while typing stays own (a solid field, the
  inherited value as placeholder) only while it has the focus: leaving it empty (`blur`) brings back
  the inherited look, as the reset button does, and it saves as "follow the default" either way.
  Rejected: switching back the moment the text becomes empty, because the inherited text would then
  reappear under the caret mid-edit; and (the first cut, changed in review) keeping the emptied field
  own until Reset or Save, because that left a solid empty field with a grey placeholder, the very look
  the owner had rejected, for a field that in fact follows the default.
- **Never stored by accident.** The shown inherited value is never written to the draft, so Save
  still sends nothing for an inherited field.
- **Read-only while saving.** While a save runs, both panels' inputs are read-only, the swatch and
  the "Clients may override" switches cannot be changed, the colour picker closes, and Upload is
  disabled (as were reset, Remove and Clear already).
- `label.upload` (shared with `client-logo.ts`) moved to `styles.scss` to keep `theme-editor.ts`
  under the 6 kB component-style budget.
- Spec: `admin-ui` "Theme editing" and "Theme preview" modified.
