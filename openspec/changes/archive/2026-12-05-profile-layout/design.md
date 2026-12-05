## Context

### The Profile tab today

**My profile** is the Angular app at `/profile/` that every signed-in user reaches (capability
`profile`, project `frontend/projects/profile`). It has three tabs: My apps, Profile and Security. The
**Profile** tab (`/profile/profile`) is the component `ProfileSection` in
`frontend/projects/profile/src/app/profile.ts`. It renders two `kit-section` cards (`kit-section` is
the shared card style of the kit, `frontend/projects/kit/src/styles/_base.scss`: a white box with a
border, padding and shadow; `kit-section-head` is its header row, title on the left, actions on the
right):

1. **Picture**: the avatar (the uploaded image, or the user's initials on a tinted circle when there
   is none), a `<label class="button">` "Choose a picture" wrapping a hidden
   `<input type="file" accept="image/png,image/jpeg,image/webp">`, and a "Remove" button when there
   is a picture. Picking a file runs `pick()`: the browser decodes the file, centre-crops it to a
   square and draws it into a 256 × 256 canvas (`squareJpeg()`), exports a JPEG (which drops any
   metadata such as GPS position) and sends it at once with `MeApi.setAvatar()` →
   `PUT /api/me/avatar`. "Remove" calls `MeApi.removeAvatar()` → `DELETE /api/me/avatar` at once.
   Both reload the profile afterwards (`MeApi` keeps it in the signal `profile`).
2. **Names**: the five fields `display_name`, `given_name`, `family_name`, `username`, `email` in a
   grid (`.fields`, `repeat(auto-fill, minmax(15rem, 1fr))`). The section header carries **Edit**;
   in *edit mode* (the signal `editing`) each field the server lists in `editable` becomes an input,
   and the header shows **Save** (a submit button bound to `<form id="names">`) and **Cancel**. Save
   sends only the changed editable fields (`changes()`) with `PATCH /api/me`. The Edit button is shown
   only when `editable` is not empty (`anyEditable()`). The email is never editable here (archived
   change `2026-12-05-email-admin-only`): it is text with "Only an administrator can change this."
   and a Verified / Not verified mark.

So the tab has two ways of changing things: the names wait for Save, the picture changes the moment a
file is chosen. The owner wants one card and one way.

### What the owner decided (2026-12-05)

- One section with the avatar on the left and the names form on the right.
- The avatar is editable only in edit mode, through the section's single Edit button. In edit mode a
  drop zone under the image (drag and drop, or click to choose) replaces "Choose a picture"; remove
  is also only in edit mode. Save and Cancel cover both. Upload on Save or at once: open, Save
  preferred.
- Stacks on narrow screens.
- Headline "Profile"; Edit, and in edit mode Save / Cancel, top right in the section header, the
  pattern of the admin app's section headers (the Sign-in panel's Edit button in
  `frontend/projects/admin/src/app/policy-editor.ts`).
- `profile.spec.ts` and the user docs follow.

The self-service API stays as it is: `PATCH /api/me` for names, `PUT` / `DELETE /api/me/avatar` for
the picture, each its own request.

## Goals / Non-Goals

**Goals**

- One card headed "Profile", avatar beside the names, stacked when narrow.
- One edit mode for picture and names, with one Save and one Cancel.
- Nothing is sent before Save; Cancel sends nothing.

**Non-Goals**

- No API change: no combined "names and picture" request, no new endpoint.
- No change to what the picture becomes (the in-browser 256 × 256 JPEG) or to the server's avatar
  rules (`backend/internal/directory/avatar.go`: at most 256 KiB, at most 512 × 512 pixels,
  re-encoded).
- No change to the Security or My apps tabs, or to the email rules.
- No image cropping UI (choose the square yourself); the centre crop stays.

## Decisions

### Decision 1: One `kit-section`, a two-column body

`ProfileSection` renders one `<section class="kit-section">`:

```
┌───────────────────────────────────────────────────────────────────────────┐
│ Profile                                                        [ ✎ Edit ] │
│                                                                           │
│   ┌──────┐    Display name        Given name          Family name         │
│   │  AS  │    Alice Smith         Alice               Smith               │
│   └──────┘    Username            Email                                   │
│               alice               alice@example.org  [Verified]           │
│               Only an admin…      Only an administrator can change this.  │
└───────────────────────────────────────────────────────────────────────────┘
```

In edit mode:

```
┌───────────────────────────────────────────────────────────────────────────┐
│ Profile                                              [ ✓ Save ] [Cancel ] │
│                                                                           │
│   ┌──────┐    Display name        Given name          Family name         │
│   │ (img)│    [Alice Smith    ]   [Alice          ]   [Smith          ]   │
│   └──────┘    Username            Email                                   │
│ ┌╌╌╌╌╌╌╌╌╌╌┐  alice               alice@example.org  [Verified]           │
│ ╎ ⇪ Drop a ╎  Only an admin…      Only an administrator can change this.  │
│ ╎ picture  ╎                                                              │
│ ╎ or click ╎                                                              │
│ └╌╌╌╌╌╌╌╌╌╌┘                                                              │
│ [🗑 Remove picture]                                                       │
└───────────────────────────────────────────────────────────────────────────┘
```

The body is a CSS grid, `grid-template-columns: auto minmax(0, 1fr)`: column 1 is the avatar column
(the avatar, and in edit mode the drop zone and "Remove picture" under it), column 2 the existing
`.fields` grid unchanged (its `auto-fill, minmax(15rem, 1fr)` keeps wrapping the five fields into as
many columns as fit). The avatar grows from 5rem to 6rem so it balances two rows of fields; the drop
zone is as wide as the avatar column (a fixed `9rem`), so the column does not change width between
modes and the names do not shift sideways when Edit is clicked.

The old section titles "Picture" and "Names" go; the one `<h2>` says "Profile". The picture keeps its
`alt="Your picture"`, and the drop zone its own accessible name (Decision 5), so a screen reader still
learns what the left column is.

*Rejected:* keeping two cards side by side (avatar card left, names card right). It is still two
cards with two headers, and the owner asked for one section with one Edit.

### Decision 2: The picture is applied on Save, not at once

The owner left this open with a preference for Save; this change applies it on Save.

When a file is dropped or chosen in edit mode, `squareJpeg()` runs at once, as today (the decoding
must happen while the user is there, so that "This file is not an image this browser can read." is
shown next to what they just did, not later at Save). The resulting 256 × 256 JPEG `Blob` is kept in
the component as the *pending picture* and shown in the avatar place through an object URL
(`URL.createObjectURL(blob)`, a `blob:` address that only this page can read). "Remove picture" sets
the pending state to *removed*, and the avatar place shows the initials. The state is one signal:

| pending state | shown | sent on Save |
|---|---|---|
| `null` (unchanged) | server picture or initials | nothing |
| `{ blob, url }` | the preview from `url` | `PUT /api/me/avatar` with `blob` |
| `'removed'` | initials | `DELETE /api/me/avatar` if the server has a picture, else nothing |

"Remove picture" is shown in edit mode whenever a picture is shown, the server's or a pending one; on
a pending picture over no server picture it simply returns to `null`. Every way a pending picture
stops being shown revokes its object URL (`URL.revokeObjectURL`), so the browser frees the image:
Cancel, a successful Save, leaving the component (`DestroyRef.onDestroy`), **and** replacing it,
either by another dropped or chosen file or by "Remove picture". The compact way to get all of these
right is one private setter for the pending state that revokes the old URL whenever the state
changes; the four call sites then cannot forget it. (Example: alice drops `a.jpg`, then `b.jpg`, then
clicks Remove picture: two object URLs were created, both are revoked by the time the initials show.)

**Security of the preview.** Nothing new reaches the server: the preview is a `blob:` URL made in the
page from the JPEG the canvas produced, and what is sent on Save is that same JPEG through the
existing `PUT /api/me/avatar`, which still re-checks and re-encodes it under the directory's avatar
rules (requirement "Own avatar"). The profile app's Content-Security-Policy already allows
`img-src 'self' data: blob:` (`backend/internal/spa/spa.go`, requirement "Profile app responses"),
because `squareJpeg()` already loads the chosen file through a `blob:` URL today, so no CSP change is
needed. Angular's URL sanitizer lets `blob:` URLs through a plain `[src]` binding, so the template
binds the preview with `[src]` and never with `bypassSecurityTrustUrl` (which would turn off the
check for every value that binding ever gets). A dropped SVG is harmless for the same reason as a
chosen one is today: an image loaded through `<img>` runs no script, and the canvas only copies its
pixels.

*Rejected: show the original dropped file as the preview (`createObjectURL(file)`).* It would show
the uncropped image, not the square that will be stored, and would keep the full-size file (possibly
megabytes) in memory until Save.

Worked example: alice has no picture. She clicks Edit, drops `holiday.heic` (a format Chrome cannot
decode): the error shows at once and the state stays `null`. She drops `me.jpg` (4000 × 3000, 3 MB):
the browser crops it to 3000 × 3000 from the middle, scales it to 256 × 256, the preview shows it,
nothing has gone over the network. She changes her display name to "Alice S." and clicks Save:
`PATCH /api/me {"display_name":"Alice S."}`, then `PUT /api/me/avatar` with the ~20 KB JPEG. Had she
clicked Cancel instead, no request would have gone out and the initials would be back.

*Rejected: upload at once, as today.* It is what the owner wanted to get away from: in edit mode,
Cancel would then not undo the picture, so Save / Cancel would cover the names only, which is the
two-ways-of-changing problem again inside one card.

*Rejected: keep the original file and crop at Save.* The error for an unreadable file would then
appear at Save, detached from the drop that caused it, and the preview would have to show the
uncropped original, not what will be stored.

### Decision 3: Save sends the names first, then the picture; a refusal stops there

There is no request that changes names and picture together, and this change adds none
(non-goal). Save therefore sends up to two requests, in this order:

1. `PATCH /api/me` with `changes()`, when there are any;
2. `PUT` or `DELETE /api/me/avatar`, when the pending state asks for it (table above).

Names go first because they are the request more likely to be refused: a username another user
holds (409), a value the directory's rules refuse (422, named by field). The picture the browser
produced is a 256 × 256 JPEG well under 256 KiB, so the server's avatar rules practically never refuse
it.

If step 1 is refused, nothing more is sent: the section stays in edit mode, the error is shown as
today (under the field it names, or above the form), and the pending picture is kept. If step 1
succeeds and step 2 is refused (for example a 413 from a proxy in front of the idp), the names are
saved (the profile reloads, so `changes()` is empty) and the section stays in edit mode with the
pending picture still shown and the error above the form; Save tries the picture again, Cancel drops
it. Only when every step succeeded does the section leave edit mode and show "Saved."

An avatar refusal names a field too: `PUT /api/me/avatar` answers an oversized image with
`{"error": "too_large", "field": "avatar", …}` (`backend/internal/web/me.go`). There is no input
called `avatar` under which it could show, so the one rule is: an error shows under a name input when
that input is on screen (edit mode, field editable), and above the form in every other case
(`topError()` in `profile.ts`). *Rejected:* the earlier rule "above the form only when the error names
no field", which silently dropped every avatar refusal once the separate `avatarError` signal was
merged into the section's one error.

The existing `effect(() => this.reset())`, which copies the profile into the form whenever
`MeApi.profile` changes, resets only the names, never the pending picture; otherwise the profile
reload after step 1 would throw the picture away before step 2.

*Rejected: picture first.* If the names were then refused, the user would see a new picture saved
while the section still says it is editing, which is the partial outcome more likely to happen.

*Rejected: a combined endpoint, or rolling the names back when the picture fails.* A new endpoint
needs a reason a reviewer accepts (AGENTS.md); a rare proxy refusal is not one. Rolling back with a
second `PATCH` can itself fail and would record two `user.update` events for nothing.

### Decision 4: Stacking by the section's own width, at 34rem

The body becomes one column, avatar column above the names, when the section is narrower than 34rem.
This is measured with a **container query**: `:host { container-type: inline-size }` makes the
component's own box the thing CSS asks about, and `@container (max-width: 34rem)` then reacts to the
width the component really gets, not the window's width (`@media`), the same technique the archived
change `2026-12-05-sign-in-panel-polish` (its Decision 6) used for the Sign-in panel. The number:
below 34rem, after the avatar column (9rem) and the gap, the names column has less than about 23rem,
one field of `15rem` minimum per row with a third of it empty; stacked, the fields get the full width
back. It is a cosmetic threshold, tuned at implementation if it looks wrong. When stacked, the
avatar column is laid out in a row (avatar, then drop zone and remove beside it) so it does not take
three screen heights on a phone.

*Rejected: `@media (max-width: …)`.* The profile app's `main` has a maximum width and padding
(`app.ts`), so the window width says little about the card's width; the container query is exact and
already the idiom in this repo.

### Decision 5: The drop zone is a label around the existing file input

The drop zone is the existing `<label>` with the hidden `<input type="file"
accept="image/png,image/jpeg,image/webp">` inside (the kit's `.visually-hidden` class), restyled as
a dashed box with the upload icon and the text "Drop a picture here or click to choose". A click
anywhere on it opens the file dialog because that is what a label does for its input, and keyboard
users reach it by Tab to the input, Enter / Space opening the dialog; the focus ring is shown on the
label (`:has(input:focus-visible)`), as today. On top of that the label handles three drag events:

- `dragover`: `preventDefault()` (without it the browser does not allow a drop) and a `dragging`
  signal for a highlighted border;
- `dragleave`: clears `dragging`;
- `drop`: `preventDefault()` (otherwise the browser navigates to the dropped file), clears
  `dragging`, takes `dataTransfer.files[0]` and hands it to the same code as a chosen file. A drop
  that carries no file (dragged text or a link) is ignored.

`dragleave` also fires when the pointer moves from the label onto one of its own children (the icon,
the text), which would make the highlight flicker; the children get `pointer-events: none`, so the
label is the only target. That is one CSS line; counting enter/leave events in code was rejected as
more code for the same result.

Decoding a large photo takes a moment. `busy` is set while `squareJpeg()` runs, as it is today in
`pick()`, and the drop zone, its input, "Remove picture", Save and Cancel are disabled while `busy`
is set, so a second drop cannot race the first and leave a stale preview or an unrevoked URL.

A dropped file that is not PNG, JPEG or WebP is not refused by its type in the browser: the `accept`
attribute only filters the dialog, and the server ignores the declared type anyway (requirement "Own
avatar", scenario "Declared type ignored"). Whatever the browser can decode is cropped and becomes a
JPEG; anything else gets the "not an image" error. Outside edit mode there is no drop zone, and a
file dropped onto the page does what the browser does by default.

*Rejected: a separate "Choose a picture" button next to the drop zone.* The owner said the drop zone
replaces it, and a click on the zone already opens the dialog.

*Rejected: a drop-zone component in the kit.* There is one drop zone in both apps; a kit component
for one user is code without a second reason (AGENTS.md: "when in doubt, leave it out").

### Decision 6: Edit is offered to everyone

Today the Edit button only exists when the server lists at least one changeable field
(`anyEditable()`). The picture needs no ACL entry (requirement "Own avatar": "Neither SHALL need an
ACL entry"), so every user can always change something, and the Edit button is always shown;
`anyEditable` goes. A user whose `editable` list is empty gets the edit mode with the picture
controls and every name as text with "Only an administrator can change this." Save is enabled when
names changed or the pending picture is not `null` (`dirty()` covers both).

*Rejected: keep Edit only for users with an editable name, and give everyone else a drop zone that is
always shown.* That is again two ways of changing things, depending on the user's ACL entries, and
the owner asked for the picture to be editable only in edit mode.

### Decision 7: The header actions sit in a box of fixed size

As in `policy-editor.ts` (`.actions { min-width: 12rem; min-height: var(--control-height);
justify-content: flex-end; align-items: center; }`), the header's `kit-form-actions` gets a fixed
minimum width and height, so the header does not change height or reflow when Edit turns into
Save / Cancel. Cancel becomes a `ghost` button, as in the Sign-in panel. The rule is one line in
`profile.ts`'s styles.

The `ghost` button style (transparent border and background, a hover tint) exists only in the admin
app's global `frontend/projects/admin/src/styles.scss`, not in the kit, so the profile app does not
have it. The implementation adds the same two declarations to `profile.ts`'s component styles,
scoped to this component. *Rejected:* moving `button.ghost` into the kit's `_forms.scss`, which
would change the admin app's stylesheet as well, outside this change's scope.

*Rejected: moving the rule into the kit as a `.kit-section-head` modifier.* It would touch the admin
app's Sign-in panel too, a change outside this one's scope, for one line of CSS in two places.

### Decision 8: Tests and checks

The owner's no-test mode (2026-12-05, about 15:55) applies to this series: no new tests, and no
`development/dev test`, `check` or `ui-check` per change; one combined run of all checks happens at
the end of the series. The three tests in `profile.spec.ts` keep working with small changes: their
`field()` helper finds cells as `form > div`, which stays; `edit()` clicks the Edit button, which is
now always present. Implementation reads them and adapts what the new structure breaks; nothing is
added.

*Rejected: a test that the picture is sent only on Save.* It would be the core behaviour of this
change, and the regular test policy would allow it, but the no-test mode says no new tests; the
end-of-series run and the owner's hand check cover it.

## Risks / Trade-offs

- **Two requests are not atomic.** A Save can leave names saved and the picture not (Decision 3). The
  section says so and keeps the picture pending; the user can retry or cancel.
- **A near-miss drop leaves the page.** In edit mode, a file dropped beside the drop zone instead of
  onto it does what the browser does by default: it opens the file, and pending edits are lost.
  Catching drops on the whole document was rejected: a document-level listener for a rare slip, and
  the same slip on any other page of both apps behaves the same way.
- **A pending picture is lost on navigation.** Leaving the Profile tab in edit mode discards it, as
  unsaved name edits are discarded today. No "unsaved changes" prompt, as elsewhere in both apps.
- **Behaviour change for users used to instant upload.** The picture now needs Edit and Save, two
  more clicks; that is the owner's decision.

## Migration Plan

UI only, nothing stored changes. Deploying the new binary changes the tab; rolling back restores the
old one.

## Open Questions

None.
