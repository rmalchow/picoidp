Paths are under `frontend/projects/profile/src/app/` unless written out. UI only: no backend, API or
schema change.

## 1. One section (design Decisions 1, 4, 7)

- [x] 1.1 `profile.ts` template: one `kit-section`, `<h2>Profile</h2>` in `kit-section-head`; the header's actions box always holds Edit, or Save (submit for `form="names"`) and Cancel (`ghost`) while editing; the body a grid of the avatar column and the existing `<form id="names" class="fields">`; the "Picture" / "Names" sections and their titles removed
- [x] 1.2 Styles: body `grid-template-columns: auto minmax(0, 1fr)`; avatar 6rem; avatar column 9rem wide in both modes; header actions box with fixed `min-width` / `min-height` as `policy-editor.ts`'s `.actions`; `:host { container-type: inline-size }` and `@container (max-width: 34rem)`: one column, avatar column laid out as a row; remove the `label.button` rules no longer used

## 2. Picture in edit mode (Decisions 2, 3, 5, 6)

- [x] 2.1 Pending picture state (`null` | `{ blob, url }` | `'removed'`); the avatar place shows the preview URL, the initials when removed, else the server's picture; set through one setter that revokes the previous object URL on every change (replacement by another file, Remove picture, Cancel, successful Save) and on destroy; the preview bound with plain `[src]`, no `bypassSecurityTrust*`
- [x] 2.2 Drop zone (edit mode only, under the avatar): the `<label>` around the hidden file input, text "Drop a picture here or click to choose"; `dragover` / `dragleave` / `drop` handlers (`preventDefault`, highlight; the label's children `pointer-events: none`; a drop without a file ignored); `busy` while `squareJpeg()` runs, the drop zone, Remove picture, Save and Cancel disabled while busy; chosen and dropped files both go through `squareJpeg()` into the pending state; an unreadable file shows "This file is not an image this browser can read." at once and leaves the state unchanged
- [x] 2.3 "Remove picture" (edit mode only, when a picture is shown): sets `'removed'`, or back to `null` over a pending picture with no server picture
- [x] 2.4 Edit always offered (drop `anyEditable`); `dirty()` true when names changed or a picture is pending
- [x] 2.5 Save: `PATCH /api/me` with the changed names if any, then `setAvatar` / `removeAvatar` as the pending state asks; on a refusal stop, stay in edit mode, keep what was not applied pending, show the error (field errors under the field, others above the form); leave edit mode and show "Saved." only when all succeeded; the profile `effect` resets the names only, never the pending picture; one error signal replaces `avatarError`

## 3. Tests (Decision 8, owner's no-test mode)

- [x] 3.1 `profile.spec.ts`: adapt the three existing tests where the new structure breaks them (Edit now always present; cells still `form > div`); no new tests

## 4. Docs

- [x] 4.1 `docs/users/signing-in.md`, "Profile": one section; Edit for names and picture; in edit mode the drop zone (drag a picture onto it or click to choose) and Remove picture; nothing changes until Save, Cancel discards; correct the picture text: any picture the browser can read (PNG, JPEG, WebP are offered in the dialog) is centre-cropped to a square and scaled to 256 × 256 in the browser before it is sent, so a large photo is fine (today's "at most 256 KiB and at most 512 × 512 pixels" reads as a limit on the file the user picks, which it is not); keep the re-encoding note and the caveat. No screenshot shows this tab (`docs/screenshots/` has `profile-security.webp` only), so none is retaken

## 5. Checks

- [x] 5.1 `npx openspec validate profile-layout --strict` passes
- [x] 5.2 `development/dev ui-check`, `check` and `test`: not run in this change (owner's no-test mode); covered by the combined run at the end of the series
- [ ] 5.3 Owner hand check on the dev stack: Profile tab wide and narrow, viewing and editing; drop, choose, remove, Save, Cancel (deferred: archived before this check (2026-12-05))
