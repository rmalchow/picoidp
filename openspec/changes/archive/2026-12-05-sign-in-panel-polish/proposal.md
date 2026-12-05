## Why

The **Sign-in panel** is what the admin app shows under **Administration › Settings › Sign-in** (the
default sign-in policy, which every application follows unless it sets its own value) and on a client's
**Sign-in** tab (that client's own policy). It was reworked the same day by the archived change
`2026-12-05-passkey-matrix`: two sections, **Sign-in strength** and **Sign-up**, each with its own
Edit / Save / Cancel; a row **Required sign-in** drawn as a bar of three steps (Password → Second
factor → Passkey, standing for the two stored fields `require_mfa` and `require_passkey`); below it a
small heading **Which passkeys count** and four bars, one per kind of passkey (a security key or a
synced passkey, each with or without PIN or biometrics), each Not accepted → Second factor → Sign-in.

Looking at the result on 2026-12-05, the owner asked for a layout pass. What bothers him today, in
`frontend/projects/admin/src/app/policy-editor.ts`:

- **Prose is scattered.** Each section has a one-line intro under its heading ("What applications and
  the administration demand at sign-in. The passkey table also applies to My profile."), each row has
  muted help under its label ("What a sign-in must include besides the password. A passkey counts as a
  second factor."), and the passkey heading has a paragraph of its own. The eye jumps between three
  kinds of text and the controls.
- **The Required sign-in bar has no legend.** The passkey bars have a header row naming their steps
  (Not accepted · Second factor · Sign-in); the Required sign-in bar has none, so its three segments
  are unnamed unless one hovers over them.
- **"Second factor" means two things.** It is the middle step of Required sign-in ("a second factor
  is required") *and* the middle step of every passkey bar ("this passkey may serve as a second
  factor"). Two different meanings, one label, on one screen.
- **The "Clients may override" column does not line up.** Each section is its own CSS grid whose
  first column is `minmax(9rem, 16rem)`, so the value and toggle columns start wherever the labels of
  that section push them; Sign-in strength and Sign-up end up with their toggle columns at different
  positions.

The owner's decisions of 2026-12-05 (UI only, a follow-up to `passkey-matrix`):

- The Sign-in strength section shows two **bands**, one under the other: (1) "Sign-in strength", the
  Required sign-in bar; (2) "Which passkeys count", the four passkey bars. A *band* here is a
  horizontal strip of the panel: a block of explanation and the controls it explains, side by side.
- In every band, the explanation sits in the **left third** and the controls in the **right two
  thirds**; on narrow screens the two stack. No inner scrolling, nothing shifts between viewing and
  editing (both already promised by the current spec, and kept).
- The Required sign-in bar gets a legend naming its steps **Password · TOTP · Passkey**. The middle
  step keeps its meaning (a second factor is required); TOTP is the name the owner wants on it, and
  the band's explanation says that a passkey used as second factor satisfies it too. (*TOTP*, "time-
  based one-time password", is the six-digit code from an authenticator app.) The passkey bars keep
  their column headers.
- Client pages get the same treatment: the **Default** column and the **This client** column both
  live in the right two thirds.
- On the default's page the **"Clients may override"** column lines up across every band and both
  sections: one column grid for the whole panel.
- The same left-third / right-two-thirds layout applies to **every** band, Sign-up included.

## What Changes

- **Bands with a left-third explanation.** `policy-editor.ts` lays out each section as bands. The
  Sign-in strength section has two (Required sign-in; Which passkeys count), Sign-up one. Each band is
  a two-column grid, explanation `1fr`, controls `2fr`. The section's one-line intro, each row's muted
  help and the passkey heading's paragraph are merged into the band explanations; rows in the right
  two thirds carry only their label and their controls (design Decision 2).
- **One column grid for the controls.** The right two thirds of every band use the same column
  template: row label · value (default page) or Default (client page) · "Clients may override" (default
  page) or This client (client page). Every section of the panel has the same width, so the columns
  line up across bands and sections without sharing one DOM grid (Decision 3).
- **Legend on the Required sign-in bar.** A header row above the bar names its steps Password · TOTP ·
  Passkey, styled like the passkey bars' headers. The step `mfa` is labelled "TOTP" everywhere it is
  named: the bar's legend, its radio's accessible name, and the "own value … has no effect" line of a
  locked client row (Decision 4). Stored values and the API are unchanged.
- **Sign-up's boxes in the controls column.** The info box ("Users who sign up can sign in to: …") and
  the two warnings show in the right two thirds, above the rows; the save error of a section shows
  there too (Decision 5).
- **Stacking by the panel's own width.** The bands stack (explanation above controls) when the panel
  itself is narrower than 52rem, measured with a CSS container query on the editor, so the client
  page, which sits beside the directory tree, stacks earlier than the Settings page (Decision 6).
- The spec requirement "Sign-in policy editing" (capability `admin-ui`) is rewritten to describe the
  bands, the shared column grid, the legend and the step names.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`: "Sign-in policy editing" — bands with the explanation in the left third and the
  controls in the right two thirds; one column grid for the whole panel; the Required sign-in steps
  named Password, TOTP and Passkey and shown as a legend; per-row help replaced by band explanations;
  Sign-up's info box and warnings in the controls column.

## Impact

- `frontend/projects/admin/src/app/policy-editor.ts`: template and styles (bands, shared column
  template, container query), texts (band explanations), `LEVEL_HELP` and `HELP` folded into the band
  texts.
- `frontend/projects/admin/src/app/policy-controls.ts`: `LEVEL_STEPS`' middle label becomes "TOTP".
- `frontend/projects/admin/src/app/policy-editor.spec.ts`: the existing tests that name the middle
  Required sign-in step say "TOTP", and the selectors that named removed classes (`.grid`, `.intro`)
  follow the new ones, so that no assertion passes on an empty list; no new tests (layout is
  cosmetic, test policy of 2026-12-05).
- Docs: `docs/users/admin-app.md` and `docs/users/sign-in-policy.md` (the bands, the TOTP step and
  what satisfies it); the embedded documentation is built by `dev ui-check` and not committed.
- No backend, API, schema, setting or dependency change.
