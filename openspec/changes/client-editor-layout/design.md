## Context

### How the client card is built

A client's **Attributes** tab holds `<idp-client-editor>` (`frontend/projects/admin/src/app/client-editor.ts`),
whose first card is `<idp-attr-form title="Identity and protocol" [fields]="CLIENT_FIELDS">`. The
attribute form (`attr-form.ts`) is generic: it takes a list of `Field` objects and draws each as a
*cell* (a `<div>` holding an `.adm-label` and an `.adm-ctl`). A field with `group: 'URLs'` starts a new
*group*: an `<h3 class="adm-group">` heading and a fresh `.adm-fields` grid of two columns. A *split*
cell (lists, multis, links, paired toggles) spans both columns and puts its label in a left column of
11rem with the control beside it (`styles.scss`, `.adm-fields > .split`).

The attribute form promises (spec `admin-ui`, requirement **Attribute display**) one layout in both
modes: reading draws every value in a faint box, editing swaps the box's content for a control, and
nothing moves. A boolean is an `<idp-toggle>` in both modes, `[readonly]="true"` while reading, which
the kit (`frontend/projects/kit/src/toggle.ts`) draws in its disabled look while still telling on from
off (a muted primary track with the knob right).

The grant types are `type: 'multi'` with three options (`fields.ts`, `GRANTS`):

```ts
const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'authorization_code' },
  { value: 'refresh_token', label: 'refresh_token' },
  { value: 'client_credentials', label: 'client_credentials', hide: (f) => f['confidential'] === false },
];
```

The multi is drawn as `.adm-checks`, a flex *column*, one `.adm-box` with one `<idp-toggle>` per option,
skipping an option whose `hide` holds. Reading: `[readonly]="true"`; editing: enabled, `(changed)`
adds or removes the value from the form's list.

### What the owner asked for (2026-12-05)

A headline "Grant types"; all grant types in one row, side by side, the same toggle style as the
Sign-in panel (disabled while reading, enabled while editing, nothing shifts); "Device flow" in that
row, always disabled, hinted as not supported; no backend change; the Groups claim toggle unchanged.

"The same toggle style as the Sign-in panel" is already what the multi uses: the Sign-in panel's
booleans are `<idp-toggle>` with `[readonly]="!editable"`, the same component and the same disabled
look. So the style needs no change; what changes is the arrangement and the extra, always-disabled
option.

## Goals / Non-Goals

**Goals:** the grant types under their own heading, one row of switches in both modes, Device flow
visibly unsupported, every grant type the idp knows shown on every client.

**Non-Goals:** implementing the device authorization grant; changing which grant types a client may
have, their validation (`backend/internal/directory/clients.go`) or OIDC discovery; the Groups claim
field; the create page (it asks only for client id, display name and confidentiality, and sets
`authorization_code` + `refresh_token` by default, `create-page.ts` `DEFAULTS`).

## Decisions

### Decision 1: "Grant types" becomes a group heading; Protocol keeps the Groups claim

The rendered card after the change, confidential client `wiki` while reading:

```
Identity
Client id   wiki                    Display name  Wiki
Client type [Confidential]
───────────────────────────────────────────────────────────────────────────────
URLs
Launch URL                 https://wiki.idp.acmealias.org/ ↗
Redirect URIs              https://wiki.idp.acmealias.org/callback
Post-logout redirect URIs  —
───────────────────────────────────────────────────────────────────────────────
Grant types
(●  ) authorization_code   (●  ) refresh_token   (  ●) client_credentials   (  ●) Device flow
───────────────────────────────────────────────────────────────────────────────
Protocol
Groups claim               (●  ) Send   [ Name      ▾]
───────────────────────────────────────────────────────────────────────────────
Lifetimes
Access token (s)  default           Online session (s)  default
…
```

The public client `spa` shows the same row, `client_credentials` disabled and off.

In `fields.ts`, `grant_types` gets `group: 'Grant types'` (instead of `'Protocol'`), `wide: true`
and a new flag `headed: true`; `send_groups` gets `group: 'Protocol'`. The groups are therefore
Identity, URLs, Grant types, Protocol, Lifetimes.

`headed` (on `Field`): the field is named by the heading of the group it opens, so its cell draws no
`.adm-label` and is not split; the switch row starts at the left edge of the card under the heading.
The `role="group"` around the switches keeps `aria-label="Grant types"`, so a screen reader still
names the row.

Rejected:

- **Keep "Protocol" and make "Grant types" a sub-heading inside it.** A heading level the form does
  not have (it knows one level of `h3`); a second level for one field is more machinery than a group.
- **Keep the label "Grant types" in the left column and only lay the switches out in a row.** Not what
  the owner asked ("a headline"), and the label column takes 11rem of a row that needs the width for
  four switches.
- **Rename Protocol to "Claims" now that it holds only the Groups claim.** Not asked for; the owner
  said the Groups claim stays as it is. A one-field group is fine; a later change adding claims
  settings can rename it.
- **Hide the label when it equals the group name** instead of a `headed` flag. Implicit; a reader of
  `fields.ts` would not see why the label vanished.

### Decision 2: one row, in both modes

`.adm-checks` becomes `display: flex; flex-direction: row; flex-wrap: wrap; gap: var(--space-2)
var(--space-5)`. Reading and editing draw the same `.adm-box` per option with the same
`<idp-toggle>`, only `readonly`/`disabled` differ, so nothing moves between modes (Attribute display,
"Nothing moves on edit"). Four switches with their labels (about 12rem each at the longest,
`client_credentials`) fit in one row of the card at any width the admin app is used at on a desktop;
on a narrow screen they wrap rather than scroll.

The `.adm-box` around each switch keeps its height (the row is as tall as one input) but loses its
inline padding (`.adm-checks > .adm-box { padding-inline: 0; }`). The padding exists to inset text
inside an outlined box; a switch has no outline, and with the grant types headed rather than labelled
(Decision 1) the inset would push the first switch `var(--space-3)` (0.75rem) right of the "GRANT
TYPES" heading above it and of the labels in the other groups, which all start at the card's content
edge. Rejected: keeping the padding (the row reads as indented under its own heading), and a negative
margin on `.adm-checks` (it would also shift every wrapped line and fight the gap).

The multi field has one user (grant types), so the row is the multi's layout, not an option of it.

Rejected:

- **A row option on `Field` (`layout: 'row'`).** One user; a switch for a layout nobody else asks for.
- **`flex-wrap: nowrap` with horizontal scroll.** The admin app avoids inner scrolling (owner
  feedback on the Sign-in panel, `2026-12-05-sign-in-panel-polish`); wrapping is the lesser evil on a
  phone.
- **The Sign-in panel's own `<idp-policy-switch>`.** That control has a third state (follows the
  default) a grant type does not have; `<idp-toggle>` is what the panel uses for plain booleans.

### Decision 3: an option that cannot be chosen is shown disabled with its reason

A multi option's `hide?: (form) => boolean` becomes `off?: (form) => string | null`: the reason the
option cannot be chosen, or null when it can. An option with a reason is drawn as a disabled
`<idp-toggle>` (`[disabled]="true"`) in both modes, its switch showing whether the value is in the list
(so a stored value would still be told apart). Clicking it does nothing, so the form never adds its
value. The reason is given twice:

- as the `.adm-box`'s `title`, the tooltip a mouse user sees on pointing at the switch or its text;
- in the switch's accessible name, through the kit toggle's existing `label` input (it sets the
  checkbox's `aria-label`): `[label]="o.label + ': ' + reason"`, so a screen reader announces
  "Device flow: Not supported by this idp, switch, off, dimmed". A tooltip alone would not reach a
  keyboard or screen-reader user: a disabled checkbox is skipped by Tab, and `title` on a `<div>` is
  not announced. The Sign-in panel's `<idp-policy-switch>` does the same (`aria-label` "label: state"
  plus a `title`), so this is the app's existing pattern, not a new one.

"Never sent" in the narrow sense: the multi is saved as the whole list (`toApi` passes it through)
whenever any grant type changed, so an off value *already stored* would be sent back unchanged. That
cannot happen for the two off options: the backend (`backend/internal/directory/clients.go`) refuses
an unknown grant type, which the device-flow URN is to it, and refuses `client_credentials` on a public
client, so neither is ever in a stored list.

```ts
const GRANTS: Field['options'] = [
  { value: 'authorization_code', label: 'authorization_code' },
  { value: 'refresh_token', label: 'refresh_token' },
  { value: 'client_credentials', label: 'client_credentials', off: (f) => (f['confidential'] === false ? 'Confidential clients only' : null) },
  { value: 'urn:ietf:params:oauth:grant-type:device_code', label: 'Device flow', off: () => 'Not supported by this idp' },
];
```

- **Device flow** is always off. Its value is the grant type's registered URN (RFC 8628 §3.4), so
  that, should the idp ever support it, the option already names it as the API would; until then it
  is never in a client's `grant_types` and never sent. Its label is the owner's "Device flow" rather
  than the URN, which nobody would read.
- **`client_credentials` on a public client** was hidden; it is now shown disabled with
  "Confidential clients only". The owner asked for *all* grant types in one row, and a switch that is
  there but greyed says more than one that is absent (the backend refuses the combination with
  `client_credentials needs a confidential client`). A client's type never changes after creation,
  so the reason never flips while the page is open.

While reading, every switch is in the kit's disabled look anyway (`readonly` and `disabled` draw the
same, `toggle.ts`), so the four switches look alike; the tooltip and the accessible name tell why Device
flow and a public client's `client_credentials` would stay so when editing. While editing, the faded
look of a disabled control (Attribute display) sets those two apart from the operable ones at a glance.

Rejected:

- **Tooltip only** (`title`, as the first draft had it). Unreachable without a mouse, see above; the
  spec's "stating why" would hold for some administrators only.
- **`aria-describedby` pointing at a visually hidden reason.** Correct too, but one more element and a
  generated id per option, where the toggle's `label` input already exists and the Sign-in panel
  already folds its state into the name.
- **Keep `hide` and add a separate `disabled` reason.** Two properties where one does: after this
  change nothing hides an option.
- **A hint line under the row ("Device flow is not supported")** instead of a tooltip. The owner
  allowed "tooltip/hint"; a tooltip costs no line and the row stays one row. The Attribute display
  rule that a disabled control is faded tells it apart at a glance while editing, and the accessible
  name carries the reason without a mouse.
- **Label "device_code"** to match the raw labels of the other three. The owner named it "Device
  flow"; the other labels are the values clients send and the docs table uses, which this one is not.

### Decision 4: tests and docs

Test policy of 2026-12-05: no tests for UI cosmetics. The existing test in `attr-form.spec.ts` "groups
a client as Identity, URLs, Protocol, Lifetimes; …" asserts the heading list and reads each group's
first `.adm-label`; it is updated to the new headings (Identity, URLs, Grant types, Protocol,
Lifetimes) and skips the headed group when reading first labels, or it would fail on a `null`. The same
test finds the Groups claim cell with `[...cells].find((d) => d.querySelector('.adm-label')!.textContent…)`;
it walks the cells in order and reaches the headed grant-types cell (no `.adm-label`) first, so that
finder needs `?.` as well. The other `CLIENT_FIELDS` tests look only at `.pill`s or at `.split` cells
(the headed cell is not split) and are unaffected. No new
test: Device flow's switch is disabled by the same `off` path that a reviewer reads in one line.

`docs/users/applications.md`: the grouping sentence (line 48) names Grant types as its own heading,
and the grant types table moves out of "### Protocol" into a new "### Grant types" section before it,
so the page follows the card; one sentence under the table says the admin app also shows Device flow,
always disabled, because the idp does not support the device authorization grant, and that a public
client shows `client_credentials` disabled.

## Risks / Trade-offs

- **[A grant-type value unknown to the form]** A client whose stored list held a value no option
  names would show no switch for it (as today). The backend rejects unknown grant types, so this
  cannot happen through the API.
- **[Wrapping]** On a narrow window the row wraps to two lines. Accepted: the alternative is inner
  scrolling, which the app avoids.
- **[Spec wording: label]** Attribute display says every field keeps "its place, its label" in both
  modes. A headed field's label is its group heading, which is there in both modes, so the rule holds;
  the field simply has no second, left-hand copy of it.
- **[Spec wording: lists]** Attribute display says "a list of values SHALL be shown one value per row beside
  its label". That rule is about lists such as redirect URIs (type `lines`), not the set of grant-type
  switches, which the Client editor requirement now describes itself; Attribute display is left as is.
