## Why

Row buttons with words ("Apply", "Approve…", "Decline") were too heavy (owner: "use action menus or icons
only … very faint icon suggestions, full color on row hover").

## What Changes

- My profile's Groups and the admin app's Pending approvals: their row actions are icons, named by tooltip
  and accessible name.
- Every list row's actions (kit `.row-actions`) show faintly instead of not at all until the row is hovered
  or focused; on a touch screen they are always in full colour, as before.
- Yes/no row actions are round and coloured once the row is hovered or focused (owner: "checkmark on green
  bubble / cross on red bubble"): approve and apply green, reject, decline, withdraw and every list's remove
  icon red; filled under the pointer.

## Capabilities

### Modified Capabilities

- `profile`: the Groups section's actions.

## Impact

`kit/src/styles/_lists.scss`, `profile/src/app/groups.ts`, `admin/src/app/approvals.ts` and their specs.
