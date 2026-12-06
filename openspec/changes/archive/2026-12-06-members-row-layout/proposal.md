## Why

Owner tweak (2026-12-06), UI only. In a group's member list (`admin/src/app/relations.ts`) the right
column mixed two kinds of thing. One was the membership's own data, its expiry and note. The other was
the member's: its TOTP and passkey pills and "Unverified". So erin's "Passkey" sat beside "until
2027-03-31", far from erin. The note came first and wrapped, with the pills on a second line under it.

## What Changes

- The member's TOTP and passkey pills and its "Unverified" mark go on the member's chip, through the
  chip's projected content. They now sit after its state marks ("Disabled", "Expires …"), where they
  sit in the object list too.
- The right column holds only the entry: the "until …" pill first, the note on the line below,
  right-aligned (left-aligned in the narrow layout, where the column drops below the chip).

Nothing else changes. A user's list of groups shows no such pills, because a group has no factors.
