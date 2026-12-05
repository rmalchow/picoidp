## Context

### The panel today

The **Sign-in panel** is one Angular component, `<idp-policy-editor>`
(`frontend/projects/admin/src/app/policy-editor.ts`), placed twice: on **Administration › Settings ›
Sign-in** with `[client]="null"` (the *default* sign-in policy, which every client follows unless it
sets a value of its own and the default lets it) by `settings-page.ts`, and on a client's **Sign-in**
tab with `[client]="crm"` by `object-pane.ts`. It loads the policy once (`GET /api/policy` or
`GET /api/clients/{id}/policy`) and renders two `kit-section` cards, **Sign-in strength** and
**Sign-up**, each with its own Edit / Save / Cancel in the section head. The controls come from
`policy-controls.ts`: `<idp-step-bar>` (a bar of ordered steps, filled from the left up to the chosen
one, a radio group of native radios) and `<idp-policy-switch>` (a client's own boolean: follows the
default, off, on, or locked). All of this is the archived change `2026-12-05-passkey-matrix`, design
Decision 13 and its "Owner feedback of 2026-12-05".

Rendered today, the default's page at a wide window (each `│` is a column of the section's CSS grid,
`grid-template-columns: minmax(9rem, 16rem) minmax(0, 15rem) minmax(0, 17rem)`):

```
Sign-in strength                                                              [ Edit ]
What applications and the administration demand at sign-in. The passkey table also applies to My profile.

                                        │                          │ Clients may override
Required sign-in                        │ [███████|███████|       ] │ (o )
What a sign-in must include besides the │                          │
password. A passkey counts as a second  │                          │
factor.                                 │                          │
Which passkeys count
Security key: the authenticator says its passkey cannot be copied (not verified by the idp). Synced: kept in a
password manager or cloud account. A PIN or biometrics never makes a passkey count for less.
                                        │ Not acc. Second f. Sign-in│
Security key, PIN or biometrics         │ [███████|███████|███████] │ ( o)
Security key, touch only                │ [███████|███████|       ] │ (o )
Synced passkey, PIN or biometrics       │ [███████|███████|███████] │ ( o)
Synced passkey, no verification         │ [███████|███████|       ] │ (o )

Sign-up                                                                       [ Edit ]
Whether people can create their own account, and where it is created.
┌ Users who sign up can sign in to: wiki ┐
                                  │                          │ Clients may override
Allow sign-up                     │ (o )                     │ (o )
Shows a sign-up link on the …     │                          │
```

The first column is `minmax(9rem, 16rem)`: it grows with its longest label *and* help text, up to
16rem, separately in each section. In Sign-in strength the help text "What a sign-in must include…"
pushes it to 16rem; in Sign-up the labels are shorter, so the column is narrower and the value and
"Clients may override" columns start further left. That is the misalignment the owner saw. The
Required sign-in bar has no header row; only the passkey bars do.

The stored fields and the API do not change in this change: `require_mfa` and `require_passkey`
(booleans, `null` = unset), the four passkey uses `passkey_key_uv`, `passkey_key`,
`passkey_synced_uv`, `passkey_synced` (`none` | `second-factor` | `sign-in`), `allow_signup`,
`require_approval`, `signup_folder_id`, and the default's `overridable` list.

### Which words are on screen

| place | today | constant |
|---|---|---|
| section intro, strength | "What applications and the administration demand at sign-in. The passkey table also applies to My profile." / client: "What crm demands at sign-in." | template |
| row help, Required sign-in | "What a sign-in must include besides the password. A passkey counts as a second factor." | `LEVEL_HELP` |
| passkey heading paragraph | "Security key: the authenticator says … A PIN or biometrics never makes a passkey count for less." | template |
| section intro, sign-up | "Whether people can create their own account, and where it is created." | template |
| row help, sign-up | "Shows a sign-up link on the sign-in page." · "New accounts wait for an administrator." · "Where new accounts are created." | `HELP` |
| Required sign-in steps | Password · Second factor · Passkey | `LEVEL_STEPS` |
| passkey steps | Not accepted · Second factor · Sign-in | `USE_STEPS` |

## Goals / Non-Goals

**Goals:**

- Every band of the panel: explanation in the left third, controls in the right two thirds; stacked
  when narrow.
- One set of control columns for the whole panel, so that "Clients may override" (default page) and
  Default / This client (client page) line up across bands and sections.
- A legend over the Required sign-in bar, its steps named Password · TOTP · Passkey.
- Keep everything the current spec promises: same controls in viewing and editing, nothing moves on
  Edit, no inner scrolling, accessible names, confirmations, locks, configured pins.

**Non-Goals:**

- Any change to the policy, its storage, its API or its semantics. "TOTP" is a label; the stored
  `require_mfa` still means "a session of level `mfa` is required", reached by an authenticator code,
  a passkey used as second factor, or a recovery code after the password, or by a passkey with PIN or
  biometrics alone (capability `authentication`).
- The Theming tab, other sections of the client page, or the kit's `kit-section` look.
- New tests for the layout (test policy of 2026-12-05: no tests for UI cosmetics).

## Decisions

### Decision 1: A band is a two-column grid; the first band of a section is titled by the section

Each band is one element `<div class="band">` inside the section's form, a grid of two columns:

```
.band { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 2fr); gap: var(--space-5); }
```

The left cell (`.expl`) holds the explanation, the right cell (`.ctl`) the band's rows. The panel's
bands:

| section | band | title shown |
|---|---|---|
| Sign-in strength | Required sign-in | none of its own: the section's `<h2>` "Sign-in strength" above it is its title |
| Sign-in strength | Which passkeys count | `<h3>` "Which passkeys count" at the top of the left cell |
| Sign-up | Sign-up | none of its own: the section's `<h2>` "Sign-up" |

The owner named the first band "Sign-in strength", which is also the name of the section it sits in.
Writing that heading twice, an `<h2>` in the section head and an `<h3>` right under it, says nothing
new, so the first band of each section is titled by the section's heading and only the second band
of Sign-in strength gets its own `<h3>`. Rejected: **an `<h3>` "Sign-in strength" under the `<h2>`
"Sign-in strength"** (the same words twice, one line apart); **an `<h3>` "Required sign-in"** (repeats
the row label "Required sign-in" in the right cell, one column apart); **splitting Sign-in strength
into two sections** (two Edit buttons where the owner's decision keeps one section, and a Required
sign-in raise and a passkey use lowered would no longer be confirmed together).

The section head (heading, Edit / Save / Cancel in its fixed-size box) is unchanged and spans the
full width. The separate intro line under it disappears: its words move into the first band's
explanation (Decision 2).

### Decision 2: All prose goes into the band explanations; rows carry only label and controls

Today prose sits in three places (section intro, per-row help, passkey heading paragraph). After
this change it sits in one: the left cell of its band. A row in the right cell carries only its
label (`adm-label`), its controls, a configured field's lock pill, its field error and a locked
client row's "kept value" line. The constants `LEVEL_HELP` and `HELP` are removed.

The texts (default page / client page; `crm` stands for the client's `client_id`):

**Sign-in strength band.** Default: "What applications and the administration demand at sign-in.
Password: any sign-in is enough. TOTP: a second factor, the code of an authenticator app after the
password; a passkey used as second factor or a recovery code counts as well, and so does a passkey
with PIN or biometrics that signs in alone. Passkey: a passkey, after the password or, with PIN or
biometrics, alone." Client: the first sentence is "What crm demands at sign-in.", the rest the same.

The TOTP and Passkey sentences follow what the server actually checks (capability `authentication`,
"Authentication methods"): a session reaches level `mfa` with the methods `pwd otp mfa` (password and
TOTP or recovery code), `pwd hwk mfa` (password and passkey) or `hwk mfa` (a passkey alone whose
answer carried user verification, i.e. PIN or biometrics); a touch-only passkey alone gives `hwk`,
level `pwd`, and is asked for a second factor. So a sentence saying only "a passkey used as second
factor counts" (the owner's minimum) would be true but would leave an administrator thinking that
a fingerprint passkey signing in alone falls short of TOTP, which it does not. Rejected: **"Password:
the password alone is enough"** (the proposer's first draft; a passkey whose use is Sign-in also signs
in at that level, so "the password alone" reads as if only passwords were allowed); **"Passkey: a
passkey, alone or after the password"** (true for the passkey, but silent that a touch-only passkey
alone does not reach the level, since Require passkey implies Require MFA).

**Which passkeys count band.** "Security key: the authenticator says its passkey cannot be copied
(not verified by the idp). Synced: kept in a password manager or cloud account. Sign-in: the passkey
signs in alone. Second factor: only after the password. A PIN or biometrics never makes a passkey
count for less." On the default page, followed by "This table also applies to My profile."

**Sign-up band.** "Whether people can create their own account, and where it is created. Allow
sign-up shows a sign-up link on the sign-in page; with Require approval, new accounts wait for an
administrator; the sign-up folder is where they are created."

Worked example, the default's page after the change (same values as the Context render; `┃`
separates the thirds, `│` the shared control columns of Decision 3):

```
Sign-in strength                                                                [ Edit ]
What applications and the  ┃                   │                       │ Clients may override
administration demand at   ┃                   │ Password TOTP Passkey │
sign-in. Password: any     ┃ Required sign-in  │ [█████|█████|      ]  │ (o )
sign-in is enough. TOTP:   ┃                   │                       │
a second factor …          ┃                   │                       │

Which passkeys count       ┃                   │ Not acc. 2nd f. Sign-in│
Security key: the          ┃ Security key, PIN │ [█████|█████|█████]   │ ( o)
authenticator says its     ┃ Security key, …   │ [█████|█████|     ]   │ (o )
passkey cannot be copied … ┃ Synced passkey, … │ [█████|█████|█████]   │ ( o)
                           ┃ Synced passkey, … │ [█████|█████|     ]   │ (o )

Sign-up                                                                         [ Edit ]
Whether people can create  ┃ ┌ Users who sign up can sign in to: wiki ┐
their own account, and     ┃                   │                       │ Clients may override
where it is created. …     ┃ Allow sign-up     │ (o )                  │ (o )
                           ┃ Require approval  │ ( o)                  │ (o )
                           ┃ Sign-up folder    │ [ signups        × ]  │ (o )
```

Rejected: **keeping each row's help under its label** (prose in two places again, and in a label
column that is now a third narrower the help would wrap to three or four lines and give rows of
uneven height, so the bars lose their even rhythm); **a help icon with a tooltip per row** (hides
text the owner wants read, and a tooltip is not reachable on touch).

### Decision 3: One column template for every band's controls

The right cell of every band (`.ctl`) is itself a grid with one shared template, set once on the
component's host:

```
:host { --bar-max: 16rem; --follow: calc(1.5rem + var(--space-2));
        --bar-cols: minmax(0, var(--bar-max)) minmax(var(--follow), calc(var(--bar-max) + var(--follow)));
        --policy-cols: minmax(10rem, 1fr) var(--bar-cols); }
.ctl  { display: grid; grid-template-columns: var(--policy-cols); gap: var(--space-3) var(--space-4); align-content: start; }
```

(The values are those after the owner's late feedback, Decision 8; the first version had
`--bar-max: 13rem` and a label column of `minmax(7rem, 1fr)`.)

| column | default page | client page |
|---|---|---|
| 1 | row label | row label |
| 2 | the default's value (bar, toggle, folder field) | **Default**: the default's effective value, always disabled |
| 3 | **Clients may override** toggle | **This client**: own bar (+ "use default" outline), own switch, own folder field |

The columns line up across bands *and* sections without one DOM grid spanning them, because every
`.ctl` gets the same width: every section is a full-width `kit-section` of the same `kit-stack`,
every band in it has the same `1fr 2fr` split, and the template's tracks are computed from that width
alone (no track sizes to its content: the label column is `minmax(10rem, 1fr)`, not `auto` or
`minmax(9rem, 16rem)` as today, so a long label wraps instead of pushing the other columns). Content
that does not fit wraps (labels) or shrinks (bars, down to the 1.5rem minimum per step that
`<idp-step-bar>` already has), never widens a track.

The bar maximum drops from 15rem to 13rem so that label, Default bar and own bar fit in two thirds of
the client page's pane; the third column is 2rem wider than a bar, room for the client bar's "use
default" outline. On the default page the third column holds only a toggle and its header; it keeps
the same width so that one template serves both pages.

Every band's right cell starts with one header row (`aria-hidden`, as today): on the default page an
empty cell, the step names over the bar column (for a band of bars, Decision 4) and "Clients may
override"; on a client page an empty cell, then "Default" and "This client", each with the step names
under it. Everything in the row sits on its bottom line (Decision 8). The header row is repeated in
each band so that a band reads on its own when the panel is stacked and scrolled.

The configured-`overridable` pill ("Set by configuration (IDP_SETTINGS_FILE)", shown when the
settings file fixes the default's `overridable` list) stays **once per section**, in the header row
of the section's first band, as today (the existing test "fixes every 'Clients may override' toggle
under a configured overridable list, tagged once" pins exactly one `.colhead .pill` in Sign-in
strength). Rejected: **the pill in every band's header** (three identical pills on one page, one of
them a band below another, for one fact).

Rejected: **one grid for the whole panel with CSS `subgrid`** (the sections are separate cards with
their own heads, Edit boxes and forms; making them rows of one outer grid would put the Edit box and
the confirmation inside a grid they do not belong to, for an alignment that equal widths already
give); **measuring label widths in script and setting a common width** (a resize observer for what
CSS gives for free); **fixed rem widths for every track** (breaks the "no inner scrolling" promise on
a narrow pane); **a narrower third column on the default page** (a second template, and the panel's
two pages would then differ where they need not).

### Decision 4: The Required sign-in legend, and "TOTP" as the middle step's name

`LEVEL_STEPS` in `policy-controls.ts` becomes:

| value (unchanged) | label before | label after | stored |
|---|---|---|---|
| `password` | Password | Password | `require_mfa` false, `require_passkey` false |
| `mfa` | Second factor | **TOTP** | `require_mfa` true, `require_passkey` false |
| `passkey` | Passkey | Passkey | both true |

The label is used in three places, all following from the constant: the legend header row above the
Required sign-in bar (the same `.scale` row the passkey bars have, over column 2 and, on a client,
over column 3 too), the accessible name of the step's radio (`aria-label="TOTP"`), and the text of a
locked client row's "kept value" line ("crm's own value TOTP has no effect"), which reads
`STEP_TEXT`. The confirmation logic compares the values, not the labels, and is unchanged.

The owner wants the middle step called TOTP although a passkey used as second factor (and a recovery
code) satisfies it as well; the band's explanation (Decision 2) says so in its TOTP sentence, which
sits right beside the bar. The passkey bars' middle step stays "Second factor": that is where the
word now has a single meaning on the screen ("this passkey may serve as the step after the
password").

Other "Second factor" labels in the admin app are not this step and are not renamed: the user page's
**Second factor** section (which factors a user has), the audit log's and statistics' method
`second_factor` ("Second factor", "Second factor failed"). They name the sign-in step `/login/mfa`,
which TOTP, a passkey and a recovery code all complete, so "Second factor" is the right word there.

Rejected: **"Second factor"** (the owner's decision; and it is the label the passkey bars use with a
different meaning); **"TOTP or passkey"** (too long for a legend segment of about 4rem, and still
leaves recovery codes out); **"MFA"** (the stored field's name, but an administrator reads it as
"multi-factor", which "Passkey" alone also is).

### Decision 5: Sign-up's info box, its warnings and a section's save error sit in the controls column

The Sign-up section's info box ("Users who sign up can sign in to: wiki"), its warnings ("Sign-up is
on, but there is no sign-up folder: nobody can sign up." and, on a client, "… is not admitted under
Who may sign in …") and a section's error without a field (`generalError`) are rendered at the top of
the band's right cell, spanning its three columns (`grid-column: 1 / -1`), above the header row. The
error of the Sign-in strength section goes into its first band's right cell.

Rejected: **full width above the band** (the left third would start lower than the right, and the
explanation would no longer sit beside the rows it explains); **in the left third** (mixes the live
state of the policy into the static explanation, and a warning there is far from the folder field it
is about).

### Decision 6: The bands stack by the panel's own width, measured with a container query

`:host { container-type: inline-size; }` and `@container (max-width: 52rem)` (in place of today's
`@media (max-width: 48rem)`): each band becomes one column, the explanation above its controls; inside
the controls, as today on narrow screens, the label moves above its row
(`grid-column: 1 / -1`) and the two control columns keep the bar template `var(--bar-cols)` (so the
Default bar and the client's own bar stay the same width there too, Decision 8), headed as on a wide
panel. The "kept value" line spans both.

Where the container sits: `container-type: inline-size` makes the host's width independent of its
content, which is only safe where the parent gives it a width. Both parents do: on Settings the
editor is a child of `.kit-stack` (a flex column, children stretched to its width), on a client page
of the object pane's `.content` (a block with `min-width: 0`). The host is already `display: flex`
(block-level), so it takes the parent's width. A container query never matches the container itself,
only its descendants; the bands, `.expl` and `.ctl` are descendants of `:host`, so the query on
`:host` reaches them.

Why the panel's width and not the window's: on a client page the panel sits in the object pane beside
the directory tree, about 20rem narrower than the window. At a 1280px (80rem) window the Settings
page's panel is wide enough for thirds, the client pane's may not be; a viewport query would cut both
at the same window width and leave the client page cramped. Container size queries are supported by every
browser Angular 22's default browser list targets (widely available since 2023).

52rem: at that width two thirds are about 33rem, the least in which label (7rem), two bars at their
step minimum plus legends, the "use default" outline and the gaps fit without the legends'
"Not accepted" and "Second factor" overlapping. The value is a starting point; the owner's hand check
may move it.

Rejected: **`@media` on the viewport** (above); **never stacking, letting the thirds shrink** (the
explanation would become a column of single words at the client pane's width).

### Decision 7: Nothing else moves

Kept as they are: the two sections and their Edit / Save / Cancel; one section edited at a time; the
same controls in reading (disabled) and editing; the confirmation before saving a raised Required
sign-in or a lowered passkey use on the default; the "Clients may override" toggle of Required
sign-in naming both fields; locks, kept values and Clear; configured pins; the folder field; every
accessible name except the TOTP step's. `settings-page.ts` and `object-pane.ts` are not touched.

### Decision 8: One header row, aligned groups, underlined captions (owner feedback 15:42–15:50)

The owner looked at the first implementation on the dev stack and asked for four things, folded in
here after the review:

1. **One header row (15:42).** "Clients may override" stood on a row of its own above the step names
   (Password / TOTP / Passkey, Not accepted / Second factor / Sign-in). Now the `#head` template takes
   the band's steps and renders the legend inside the same row; each header cell is
   `align-self: end`, so title and step names share the row's bottom line. The separate `#scale` row
   is gone; `#scale` is now only the legend span used inside `#head`. A test reads the header row's
   text, e.g. `Password TOTP Passkey Clients may override` on the default page.
2. **Wider bars where there is room (15:42).** `--bar-max` goes from 13rem to 16rem and the label
   column from a 7rem to a 10rem minimum, so "Not accepted", "Second factor" and a row label like
   "Security key, PIN or biometrics" stay on one line on a wide panel. Rejected: `white-space: nowrap`
   on the legends (on a narrow panel they would overflow the bar instead of wrapping).
3. **Default and This client aligned (15:45).** Before, the client's own bar was squeezed by its
   "use default" outline (a 1.5rem circle after the bar, meaning "follow the default") and so was
   narrower than the Default bar, its legend wrapped, and "This client" sat higher than "Default".
   Now column 3 is exactly `--follow` (outline plus gap) wider than column 2 at every width
   (`minmax(var(--follow), calc(var(--bar-max) + var(--follow)))`), the own bar (`idp-step-bar.own`)
   and its legend (`.scale.own`, padded right by `--follow`) are capped at `--bar-max + --follow`, so
   both bars and their segments have the same width, and the bottom-aligned header row puts both
   captions and both legends on one line. Rejected: a fixed rem width for both bar columns (breaks
   the "no inner scrolling" promise on a narrow pane).
4. **Captions in the label font, underlined, with a gap (15:47, 15:48, final 15:50).** "Default" and
   "This client" use the row labels' `.adm-label` style (the weight-500 font of "Security key, PIN or
   biometrics") and get a thin rule under them (`border-bottom: 1px solid var(--color-border-strong)`)
   spanning their own column, as in a grouped table header. The gap between the two rules is the
   grid's column gap (`var(--space-4)`), so no extra markup is needed. Rejected: one caption style
   only (the owner chose both); a rule drawn by a pseudo-element across both columns with a cut-out
   (more CSS for the same picture); underlining "Clients may override" on the default page (it is a
   column title, not a group of columns).

## Risks / Trade-offs

- **"TOTP" undersells the middle step.** An administrator who reads only the legend may think a
  passkey user does not meet it. Mitigation: the sentence beside the bar (Decision 2) and the docs
  (`docs/users/sign-in-policy.md`) say that a passkey used as second factor and a recovery code count.
- **Explanation text in a third of the width is a tall column.** The Sign-in strength band's text is
  about five lines at a wide window, while its controls are one row; the band is taller than before.
  Accepted: the owner asked for the explanation beside the controls, and the passkey band's four rows
  roughly match its text's height.
- **Legends wrap on a narrow panel.** Bars may grow to 16rem, so on a wide panel "Not accepted" and
  "Second factor" stay on one line; at the step minimum, on a narrow panel, they wrap to two lines
  ("Not / accepted"). Accepted (the owner allows wrapping only there): the header row allows
  `line-height: 1.2` wrapping and is bottom-aligned, so a wrapped legend grows upwards.

## Migration Plan

None: a front-end layout change, shipped with the binary. No stored value, API answer or setting
changes.

## Open Questions

None. The breakpoint (Decision 6) is a starting value for the owner's hand check.
