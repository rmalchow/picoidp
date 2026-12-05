## Why

**My profile** is the Angular app every signed-in user reaches at `/profile/` (capability `profile`).
Its **Profile** tab (`/profile/profile`, component `ProfileSection` in
`frontend/projects/profile/src/app/profile.ts`) shows the user's own picture and names. Today it is
two separate cards, one under the other:

```
┌ Picture ───────────────────────────────────────────────────────┐
│ (AS)   [⇪ Choose a picture]  [🗑 Remove]                         │
└────────────────────────────────────────────────────────────────┘
┌ Names ───────────────────────────────────────────── [ ✎ Edit ] ┐
│ Display name        Given name         Family name             │
│ Alice Smith         Alice              Smith                   │
│ Username            Email                                      │
│ alice               alice@example.org  [Verified]              │
│ Only an administrator can change this. (under both)            │
└────────────────────────────────────────────────────────────────┘
```

The two cards behave differently. The **Names** card has an *edit mode*: its fields are text until
the user clicks **Edit** in the card's header, then the fields the server lets the user change become
inputs, and **Save** / **Cancel** replace the Edit button. The **Picture** card has no such mode: a
click on "Choose a picture" opens the file dialog and the picture is uploaded the moment a file is
chosen (`PUT /api/me/avatar`), and "Remove" deletes it at once (`DELETE /api/me/avatar`). One tab,
two ways of changing things, and the picture sits apart from the names it belongs to.

The owner's decisions of 2026-12-05 (UI only):

- The Profile tab becomes **one section** (one card): the avatar on the left, the names form on the
  right (display name, given name, family name, and the read-only email and username as the archived
  change `2026-12-05-email-admin-only` left them).
- The avatar is editable **only in edit mode**, through the section's single **Edit** button, like the
  names. In edit mode a **drop zone** appears under the image: an area the user can drag a picture
  file onto, or click to open the file dialog. It replaces today's separate "Choose a picture"
  button. "Remove picture" also shows only in edit mode. Save and Cancel cover both the names and the
  picture. Whether a chosen picture is uploaded on Save or at once was left open with a preference
  for Save; this change uploads on Save (design Decision 2).
- **Responsive**: avatar and form stack on narrow screens.
- The section is headed **"Profile"**; the Edit button, and in edit mode Save / Cancel, sit in the
  section header at the top right, the pattern of the admin app's section headers (for example the
  **Sign-in strength** section of the Sign-in panel, `frontend/projects/admin/src/app/policy-editor.ts`).
- `profile.spec.ts` and the user documentation follow.

## What Changes

- **One section.** `profile.ts` renders one `kit-section` headed "Profile". Its body is a two-column
  grid: the avatar column on the left, the existing names grid on the right. Where the section is
  narrower than 34rem the avatar stands above the names (Decision 4).
- **One edit mode for everything.** The header's Edit button is offered to every user (the avatar
  needs no ACL entry, so there is always something to edit). While editing, a drop zone under the
  avatar takes a dropped or chosen PNG, JPEG or WebP; "Remove picture" removes the shown one. Both
  only change what the section shows: the picture is cropped and re-encoded in the browser at once,
  as today, and shown as a preview, but nothing is sent until **Save** (Decision 2).
- **Save sends names first, then the picture.** Save sends `PATCH /api/me` with the changed names
  when there are any, then `PUT` or `DELETE /api/me/avatar` when the picture changed. A refusal stops
  there and keeps the section in edit mode with what was not applied still pending (Decision 3).
  **Cancel** discards the pending picture and names without sending anything.
- **Header actions in a fixed box**, as in the admin app: Edit and Save / Cancel occupy one box of
  fixed size at the right of the header, so switching modes moves nothing.
- A new requirement "Profile section" in capability `profile` describes the layout and the edit mode;
  the self-service API is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `profile`: new requirement "Profile section" (one section headed "Profile", avatar beside the
  names and above them when narrow, one Edit / Save / Cancel in the header, the avatar changed only
  in edit mode through a drop zone or removal, applied on Save, discarded on Cancel).

## Impact

- `frontend/projects/profile/src/app/profile.ts`: template (one section, avatar column, drop zone),
  styles (grid, container query, drop zone), state for the pending picture, save order.
- `frontend/projects/profile/src/app/profile.spec.ts`: the three existing tests follow the new
  structure (the Edit button is now always there; the field cells stay `form > div`). No new test:
  the owner's no-test mode of 2026-12-05 applies to this series, and the checks run once at its end
  (design Decision 8).
- `docs/users/signing-in.md` ("Profile"): describes the one section, Edit, the drop zone and Save,
  and corrects the picture text: today it says "a PNG, JPEG or WebP of at most 256 KiB and at most
  512 × 512 pixels", which reads as a limit on the file the user picks, while the browser crops and
  scales any picture it can read to 256 × 256 before sending it, so a 3 MB photo is fine.
  No screenshot shows the Profile tab today (`docs/screenshots/` has `profile-security.webp` only), so
  none is retaken.
- No backend, API, schema, setting or dependency change. `MeApi` (`me-api.ts`) keeps its methods.
