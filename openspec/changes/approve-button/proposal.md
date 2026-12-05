## Why

Owner tweak (2026-12-05): the "Approve…" link among the status pills of a user's page head is far
too subtle for the one thing an administrator opens a self-registered user's page to do.

## What Changes

- The `link-btn` "Approve…" in the page head (`object-pane.ts`) is gone. Instead "Approve…" is a
  **primary** button in the header of the user's first section ("User", the one with Edit), directly
  left of Edit, under the same condition (awaiting approval, caller holds `write`). It opens the same
  confirmation (`ObjectActions.open('approve')`); dialog text and the approve API are unchanged.
- While that section is edited (Save | Cancel shown) the button is hidden: the header keeps its width
  and nothing competes with Save.
- The "Awaiting approval" pill stays in the page head.
- Spec: `admin-ui` "Object editing" modified; `docs/users/admin-app.md` and `self-sign-up.md` updated.

## Decisions a reviewer would ask about

- **How the button reaches the dialog.** `attr-form.ts` gained one generic, selector-less
  `<ng-content />` in its header, rendered left of Edit and only when not editing (it sits in the
  `@else` of the edit branch, so it is also absent without `editable`). `user-attrs.ts` projects the
  button and emits a new `approve` output; `object-pane.ts` binds it to `actions()?.open('approve')`,
  the same call the old link made. No user logic in `attr-form`.
- **Dialog anchoring: unchanged.** The confirmation stays a `.pop-menu` anchored below the page head's
  ⋯ button (right-aligned), exactly as for "Enable…". The new button is at the right end of the section
  header just below, so the dialog opens right above it, in view; moving the dialog into the section
  would mean a second dialog host for one action. Known and pre-existing (as for Enable…): Escape only
  closes it once focus is inside the dialog, since focus stays on the trigger.
- **"Enable…" not changed.** It stays the header link beside the "Disabled" pill. It could get the same
  treatment as a secondary (non-primary) button in the section header, but disabling and enabling is
  not the page's main task the way approving is, and it is already in the ⋯ menu; left for the owner
  to ask for.
- **Test.** `object-actions.spec.ts` "Approve" now renders the real `UserAttrs`/`AttrForm` (other
  sections stubbed) so it clicks the new button; the assertions are unchanged.
