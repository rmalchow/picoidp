## Context

This is change S4 of the shaping proposal `docs/proposals/sign-in-redesign` (`changes.html`). It carries
§5a "Pages: the situation says it" and the rule of `pages.html`. It depends on S1
(`sign-in-requirement`, archived), which added the mail-fallback link to the enrolment page, and it
runs after S2 (`per-app-sign-ins`, archived), whose sign-out wording ("Sign out of Wiki?", no further
sentence) already follows the rule and stays as it is.

### What exists today, in the words of the code

- **Templates.** `backend/internal/web/templates/` holds one file per page plus `layout.html`, which
  draws the top bar, opens the card (`<main class="card">`), draws the client band (the application a
  sign-in is for, `view.Client`) and defines shared pieces: `messages` (the page's error and notice),
  `invalid` (an input's `aria-invalid`/`aria-describedby` when the error is about it), `login-href`
  and `cancel-href` (the ways back). Each page template is parsed together with `layout.html`
  (`web.go`, `pages`); there is no `FuncMap` yet.
- **The view.** Every template gets a `view` (`web.go`). Fields that matter here: `Login` (the name on
  the password and new-password pages), `Flow *auth.FlowPage` (code, new-password and enrolment pages:
  return target, code purpose, `Reset`, `Name`, `Locked`), `MFA *auth.Pending` (second-factor page),
  `Enrol`, `EnrolWish`, `Locked`, `Notice`, `Error`, `Field`, `Link`/`LinkText` (the notice page's way
  on), `Requires` (who requires a factor at the step-up), `Signup`.
- **The lede.** `.lede` in `idp.css` is the grey paragraph under `h1`. Ten templates use it.
- **Messages in Go.** Errors and notices are constants or literals in `web/pages.go`, `web/code.go`,
  `web/enrol.go`, `web/signup.go`, `web/oidc.go` and `web/web.go`, rendered by `messages` or by the
  notice page (`notice.html`, one sentence and one button).
- **Icons.** The pages already draw four Lucide 1.70.0 icons inline (`plug` for an application without
  a logo, `copy`, and `chevron-down`/`user`/`log-out` in the account menu), credited on `/attributions`
  (`attributions.html`, "UI icons"). Inline SVG needs no script and no change to the
  Content-Security-Policy (`img-src 'self'` does not govern inline `<svg>`).
- **Golden files.** `web/golden_test.go` renders 22 fixed views (`goldenViews`) and compares them byte
  for byte with `testdata/golden/*.html`; `go test ./internal/web -run TestGoldenPages -update`
  rewrites them.

### The owner's rule

> do not rely too much on explanations and words. make sure it is clear from the situation what is
> asked / shown

> you CAN add explanations, but adding more usually doesnt make it clearer. 'Check your mail' is clear

`pages.html` turns this into five points: one question per page; show the thing, not a sentence about
it (the account is a card, the application its band, a code a field, a factor its icon); few words,
short headings stay, detail only when something went wrong; icons carry accessible names; the primary
action is the full-width button under the input, and going back is the chip at the top.

## Goals / Non-Goals

**Goals**: every sentence on the sign-in, sign-up and notice pages either is the page's question
(heading, label, button), or says what the page cannot show, or is gone (dropped, or moved into the
error or an accessible name). The user's name is shown as a chip that is also the way back. Factors
and pages carry icons. Accessibility stays: every input keeps a visible label, errors stay associated
with their fields, focus order is unchanged, icons are hidden or named.

**Non-goals**: "Remember me" and the remembered-account card (S3); the account chooser and its "+
Another account" card (S5); consent (S6); the Angular apps; mail templates; the attributions page. No
behaviour change: same forms, same fields, same endpoints, same status codes, same ways back, no new
JavaScript, no CSP change. The visual of a code as six separate boxes (see Decision 4).

## Decisions

### Decision 1: one table, every sentence decided

Every text on the pages in scope that is not a plain label or button word was put in one of five
buckets:

- **keep**: it is the heading, label or button, or says what the page cannot show;
- **shorten**: same meaning, fewer words;
- **error**: moved into the error (or notice) state, where it is about what went wrong;
- **a11y**: moved into an accessible name (`aria-label`, visually hidden text), because a screen reader
  needs it and the eye does not;
- **drop**: the layout (chip, band, icon, the next control) already says it.

| # | Page (template / Go) | Before | After | Bucket |
|---|---|---|---|---|
| 1 | layout: client band | "Signing in to" / "Creating an account for" (visually hidden) + name | unchanged | keep |
| 2 | layout: top bar | brand, account menu "My profile", "Sign out" | unchanged | keep |
| 3 | `login.html` | heading: theme heading ("Sign in") | unchanged | keep |
| 4 | `login.html` | theme message (the operator's own text) | unchanged | keep |
| 5 | `login.html` enrolment link | heading "Change your password", "Add an authenticator app", "Add a passkey", "Set up two-step sign-in", "Confirm it's you" | unchanged | keep |
| 6 | `login.html` enrolment link | lede "First confirm it's you." | — (the chip says who, the password page that follows asks) | drop |
| 7 | `login.html` enrolment link, signed in | lede "alice · Cancel" | chip `‹ (A) alice` → return target or `/profile/`, read "Cancel, alice" | a11y |
| 8 | `login.html` | label "Username or email" | unchanged | keep |
| 9 | `passkey-signin.html` | "or", "Sign in with a passkey" | unchanged, key icon on the button | keep |
| 10 | `passkey-signin.html` | passkey hint (shown only when no passkey answered) | unchanged (already an error state) | keep |
| 11 | `login.html` | "No account? Create one" | "Create account" | shorten |
| 12 | `login-password.html` | heading "Enter your password" | unchanged | keep |
| 13 | `login-password.html` | lede "alice · Not you?" (or "alice · Cancel" when locked) | chip `‹ (A) alice`, read "Not alice?" (locked: "Cancel, alice") | a11y |
| 14 | `login-password.html` | label "Password", button "Sign in", "Forgot your password?" | unchanged | keep |
| 15 | `code.html` | heading "Check your email" | unchanged, envelope mark above it | keep |
| 16 | `code.html` | "To reset your password, enter the code we sent." | — | drop |
| 17 | `code.html` | "You have no password yet. Enter the code we sent." | — | drop |
| 18 | `code.html` | "To make sure it's you, enter the code we sent." | — | drop |
| 19 | `code.html` | "For your second step, enter the code we sent." | — | drop |
| 20 | `code.html` | "Valid for 10 minutes." | wrong-code error: "That code was not accepted. A code is valid for 10 minutes." | error |
| 21 | `code.html` | placeholder "6 digits" | code-field look; label reads "Code, 6 digits" (", 6 digits" visually hidden) | a11y |
| 22 | `code.html` | full-width secondary button "Send a new code" | quiet link-button "↻ Send a new code" under the one full-width button | keep |
| 23 | `code.html` | "Cancel" (to `/login`) | chip `‹ (A) alice` (to `/login`), read "Not alice?"; "Cancel" stays when the flow holds no name | a11y |
| 24 | `code.go` notice | "If we can reach your address, a new code is on its way (at most one a minute, a few a day). Use the newest code you got, and check your spam folder." | "If we can reach your address, a new code is on its way. Use the newest one." | shorten |
| 25 | `code.go` error | "Enter the code from the mail." | unchanged | keep |
| 26 | `mfa.html` | heading "Confirm it's you" | unchanged | keep |
| 27 | `mfa.html` step-up | "This application requires two-step sign-in." / "The administration requires a passkey." | unchanged (what the page cannot show: why a signed-in user is asked again) | keep |
| 28 | `mfa.html` | "None of your second factors is accepted here. Ask an administrator." | unchanged (already an error state) | keep |
| 29 | `mfa.html` | label "Code from your authenticator app", placeholder "6 digits" | label "Code from your app" with a phone icon, read "Code from your app, 6 digits" | shorten |
| 30 | `mfa.html` | "Only a passkey is accepted here." | unchanged (says why the code field the user expects is missing) | keep |
| 31 | `mfa.html` | "or", "Use a passkey" | unchanged, key icon | keep |
| 32 | `mfa.html` | "Use a recovery code", label "Recovery code" | unchanged | keep |
| 33 | `mfa.html` | "Use your authenticator app instead" / "Use a passkey instead" | "Use your authenticator app" / "Use a passkey" | shorten |
| 34 | `mfa.html` | "Cancel" (to `/login`) | chip `‹ (A) alice`, read "Not alice?"; "Cancel" stays without a name | a11y |
| 35 | `mfa.html` step-up | "Sign in again" | unchanged (the top bar already shows the user; no chip) | keep |
| 36 | `enrol.html` | heading "Set up two-step sign-in" / "Add a passkey" | unchanged, shield mark above it | keep |
| 37 | `enrol.html` | "You used a recovery code. Set up your new phone or key now, or skip it." | — ("Skip, sign me in" says it is optional) | drop |
| 38 | `enrol.html` | "A passkey is required." | — (heading "Add a passkey", the only button) | drop |
| 39 | `enrol.html` | "A second step after your password is required." | — (heading, the choices) | drop |
| 40 | `enrol.html` | "Add an authenticator app", "Add a passkey", "Email me a code instead" | unchanged, phone and key icons | keep |
| 41 | `enrol.html` | "Skip, sign me in", "Stop signing in", "Cancel" | unchanged | keep |
| 42 | `enrol-totp.html` | heading "Add an authenticator app" | unchanged | keep |
| 43 | `enrol-totp.html` | "Scan this with an authenticator app on your phone (such as Google or Microsoft Authenticator), then enter the code it shows." | — (the QR code, then the field "Code from your app") | drop |
| 44 | `enrol-totp.html` | label "Code", placeholder "6 digits" | "Code from your app", read "Code from your app, 6 digits" | shorten |
| 45 | `enrol-totp.html` | QR alt "QR code of the authenticator key", "Can't scan? Show the key", "Back" | unchanged | keep |
| 46 | `enrol.go` errors | "That code was not accepted. The QR code is the same: …", "This set-up has expired, so here is a new QR code. …", "The set-up has expired. Start again.", "This passkey could not be added.", "The name must be 1 to 64 characters.", "You have the most passkeys allowed. …" | unchanged (error states) | keep |
| 47 | `enrol-passkey.html` | heading, label "Name", placeholder "YubiKey 5", button, "Adding a passkey needs JavaScript.", "Back" | unchanged | keep |
| 48 | `recovery.html` | heading "Save your recovery codes" / "Passkey added" | unchanged | keep |
| 49 | `recovery.html` | "Each works once, in place of your phone or key if you lose it." | — | drop |
| 50 | `recovery.html` | "Added as a second factor. To sign in with this key alone, give it a PIN." | unchanged (a notice the user can act on) | keep |
| 51 | `recovery.html` | "Copy", "Yes, I stored these safely", "I saved them", "Continue" | unchanged | keep |
| 52 | `password-new.html` | heading "Choose a password" | unchanged | keep |
| 53 | `password-new.html` | "Your username is alice." | chip `‹ (A) alice`, read "Not alice?" | a11y |
| 54 | `password-new.html` | "At least 8 characters. Not your name or email." (lede) | same words as a hint under "New password", the field's `aria-describedby` | keep |
| 55 | `password-new.html` | labels "New password", "Repeat"; "Cancel" | labels unchanged; "Cancel" → the chip | a11y |
| 56 | `pages.go` errors | "Wrong username or password.", "The passwords don't match.", "That code or passkey was not accepted.", "This passkey could not be used to sign in." + hint | unchanged | keep |
| 57 | notice | "This form has expired. Reload the page and try again." | unchanged (error) | keep |
| 58 | notice | "This link is invalid or has expired." | unchanged (error) | keep |
| 59 | notice | "This sign-in link is invalid." / "This sign-out link is invalid." / "This sign-in link is too long. Go back to the application and start again." | unchanged (errors) | keep |
| 60 | notice | "Too many attempts. Try again in 30 seconds." | unchanged (error) | keep |
| 61 | notice | "Something went wrong. Please try again later. Reference: …" | unchanged (error) | keep |
| 62 | notice (sign-up sent) | "Check your email. We sent a link to nina@example.org; it works for 24 hours." | "Check your email: nina@example.org" (the link's own page says when it expired) | shorten |
| 63 | notice | "Your account awaits approval. You will get an email once it has been approved." | "Your account awaits approval. We will email you." | shorten |
| 64 | notice | "Your account has been created and awaits approval. You will get an email once it has been approved." | "Your account was created and awaits approval. We will email you." | shorten |
| 65 | notice | "Creating an account is not offered here.", "… no longer offered here. Nothing was created.", "Your account has been created already." | unchanged | keep |
| 66 | notice (403, no second factor) | "Wiki requires two-step sign-in. Add an authenticator app or a passkey, or use a code by mail." | "Wiki requires two-step sign-in." (the ways are the next page) | drop |
| 67 | notice (403, passkey) | "Wiki requires a passkey. Add one." | "Wiki requires a passkey." (the button says "Add a passkey") | drop |
| 68 | notice (403, gate) | "You have no access to Wiki. If you are signed in with the wrong account, sign out and try again." | no-entry mark, the user's card (avatar or initials, display name, username), "No access to Wiki", "Sign out" | drop |
| 69 | `unavailable.html` | "Can't sign in to Team wiki", "Back to sign-in" | unchanged, no-entry mark | keep |
| 70 | `logout.html` | "Sign out of Wiki?", "Sign out", "Cancel" | unchanged | keep |
| 71 | `signup.html` | heading "Create an account" | unchanged | keep |
| 72 | `signup.html` | "We email you a link. It leads you to choose a password." | — | drop |
| 73 | `signup.html` | labels, "Display name (optional)", field errors, "Create account", "Back to sign in" | unchanged | keep |
| 74 | `signup-confirm.html` | "Create the account **nina** (nina@example.org)? Next you choose its password." | the account as a card: `(N) nina` / `nina@example.org`; button "Create account" | drop |

**Counts** (74 rows): keep 43, shorten 8, error 1, a11y 7, drop 15. Every one of the ten ledes is
gone from under its heading: dropped (rows 6, 16 to 19, 37 to 39, 43, 49, 72, 74), turned into the
chip (rows 7, 13, 53), moved into the error (row 20) or under its field (row 54). The kept rows are
almost all headings, labels, buttons and error states. The notable cases are rows 16 to 20
(the code step's "why" lines, which the spec required), row 20 (validity into the error), rows 7, 13,
23, 34, 53 (the chip), row 54 (the rule is the one sentence that stays visible on purpose, because
the spec requires it before typing and it is what the server will refuse), row 68 (the 403 page, which
shows instead of telling) and rows 27 and 30 (two sentences kept because the page cannot show them).

### Decision 2: the chip, with the initial of the entered name

The chip is `<a class="chip" href="…" aria-label="Not alice?">` holding a chevron (`chevron-left`), a
disc with the initial and the name. Rendered for the password page of `alice` with the return target
`/profile/`:

```html
<a class="chip" href="/login?return=%2fprofile%2f" aria-label="Not alice?"><svg …chevron-left… aria-hidden="true"></svg><span class="avatar" aria-hidden="true">A</span><span class="chip-name">alice</span></a>
```

- **Where it leads**: where the replaced link led on that page: password page `login-href`, code page
  `/login` with the flow's target, second-factor page `/login`, new-password page `login-href` of the
  flow's target. In an enrolment link of a signed-in user (a *locked* flow, `flowState.X` set), every
  chip leads to `cancel-href`, the return target, as the password page's "Cancel" already did; the code
  and second-factor pages used to send such a flow to `/login` instead, which this change aligns
  (review finding). `FlowPage.Locked` and `Pending.Locked` carry it.
- **Without a name** (a name over its maximum is held as empty), the chip shows "Back" and no disc.
- **Accessible name**: "Not alice?" where the old link said "Not you?" or "Cancel" to `/login`; "Cancel,
  alice" where the old link said "Cancel" to the return target (an enrolment link for the signed-in
  user, on every page of its flow). Both contain the visible name, so speech input ("click alice") still finds it (WCAG 2.5.3,
  label in name).
- **Initial, not avatar**: the password page must be the same for every name but the name itself
  (the "Sign-in" requirement: the same answer for `alice` and `nobody`). An avatar would tell that the
  account exists. So the chip shows the first letter of the name as entered, upper-cased; `nobody` gets
  `N`. The same on every chip, for one look. The user's avatar appears only where the user is signed
  in: the top bar and the 403 page's card.
- **Which name**: the name as typed on the first page (`flowState.name()`), which may be an email
  address; the second-factor and code pages fall back to the username when the flow has no typed name
  (a flow begun by a passkey alone), and the code page shows "Cancel" when it has neither. The
  new-password page keeps showing the username, which is the point of row 53 (bea, who typed her email,
  learns `bea.tanaka133`).
- **Code needed**: `auth.FlowPage` gains nothing (it has `Name`), but `CodePage` now fills it;
  `auth.Pending` gains `Name`, filled by `PendingSignIn`. A template function `initial` (the first rune,
  upper-cased) is added to the page templates' `FuncMap`.

*Rejected*: the chip on the step-up page (row 35). The step-up user is signed in, the top bar already
shows them with their avatar, and the way out there is "Sign in again", not "not you". *Rejected*: the
chip on the enrolment pages after the second factor (choice, authenticator, passkey). Their ways out
are three different things the spec labels apart ("Back", "Skip, sign me in", "Stop signing in"), and
one chip cannot stand for all three.

### Decision 3: icons, decorative beside words

Seven more Lucide 1.70.0 icons, verbatim, inline: `chevron-left` (chip), `mail` (code page mark),
`smartphone` (authenticator choice and code labels), `key-round` (passkey buttons), `rotate-cw` (send a
new code), `shield-check` (enrolment choice mark), `ban` (403 and "can't sign in" marks). Every one
sits beside words that say the same, so every one is `aria-hidden="true" focusable="false"`. None is
the only content of a control. They are defined once in `layout.html` (`{{define "icon-mail"}}` …) and
the "UI icons" paragraph on `/attributions` names them.

*Rejected*: icon-only controls as drawn in `pages.html` (a bare ↻ for "Send a new code", a bare 🔑 for
the passkey sign-in). The wireframe's ↻ turns into ✓ after a send, which needs script; without it a
bare icon gives no sign that anything happened, and a bare key beside the name field reads as
decoration. Icon plus short words is clearer and still lighter than today's full-width secondary
buttons.

### Decision 4: one code field, not six boxes

The code is typed into one `<input inputmode="numeric" autocomplete="one-time-code">` as today, drawn as
a code field: monospaced, large, letter-spaced and centred, without a placeholder. The "6 digits" hint
moves into the label as visually hidden text, so the accessible name is "Code, 6 digits".

*Rejected*: six `<input maxlength="1">` boxes. Without script, typing does not advance to the next box
and pasting a code from the mail fills only the first; `autocomplete="one-time-code"` from the phone's
keyboard fills one field. All of that would need JavaScript, which these pages may not add. *Rejected*:
a placeholder of six dots: screen readers read placeholders, "dot dot dot dot dot dot" is noise.

### Decision 5: what stays visible on purpose

- **"Check your email"** stays as is. The owner's quote says "Check your mail"; both are clear, and
  "email" is what the page title, the mail and the docs already say. Renaming would churn every
  reference and add nothing.
- **"At least 8 characters. Not your name or email."** stays, under the new password field. The
  "Password storage" requirement wants the rule stated before typing; it is also what the server will
  refuse. As a field hint linked by `aria-describedby`, a screen reader reads it with the field.
- **"Only a passkey is accepted here."** stays. The user holds an authenticator app and expects its code
  field; the page cannot show an absence.
- **The step-up's "This application requires two-step sign-in."** stays. A signed-in user is suddenly
  asked again; on the admin entry there is no band to say which application.
- **"Forgot your password?"** stays in full. The wireframe's "Forgot?" is shorter but ambiguous, and the
  phrase is quoted by a dozen scenarios.
- **The enrolment buttons** keep "Add an authenticator app" / "Add a passkey". The wireframe's tiles say
  "App" / "Passkey"; the scenarios of "Confirm code before enrolment" and "Recent mail code counts"
  quote the long labels, and the verb tells that pressing it starts something.

### Decision 6: the 403 page shows who is refused

The gate's 403 page (`web/oidc.go`, `oidc.Denied`) now renders: the band (the application), a red
no-entry mark, the user's card (avatar or initials, display name, username: the account that was
refused), "No access to Wiki" and the button "Sign out" (to `/logout?return=<request>`, unchanged).
The old second sentence ("If you are signed in with the wrong account, sign out and try again.") is
what the card and the button together show. The notice page gets one flag, `view.Denied`, which picks
the mark and adds the card; the card reuses the top bar's `Avatar` and `Initials`.

*Rejected*: "+ Another account" (the wireframe's way out). It belongs to the account chooser (S5);
until then, "Sign out" is the truthful label of what the button does.

### Decision 7: deltas only in `authentication`

`changes.html` lists `authentication` and `theming` as modified. Reading every requirement of `theming`,
`signup` and `oidc` for page sentences: `theming` names the theme's heading and message (unchanged) and
quotes no page sentence; `signup` and `oidc` describe their pages abstractly ("a page saying so", "a
page saying that the application needs a second factor", "a page offering to sign out"), which stays
true. So only `authentication` carries deltas: "Sign-in", "Code step", "New password step",
"Enrolment step" (one scenario), "Enrolment links", and the rule itself as the ADDED "Sign-in page
wording", so that later pages (S3's card, S5's chooser, S6's consent) are held to it too.

## Risks / Trade-offs

- **[A user does not know why a code was mailed]** (bob, unverified, gets "Check your email" right after
  his password). → He just signed in and the mail itself says what the code is for; the error says how
  long it lasts. The owner accepted the trade.
- **[Fewer words for screen readers]** → Every dropped sentence was redundant for them too; what they
  need beyond the eye (the chip's "Not alice?", ", 6 digits") is in accessible names; every input keeps
  its visible label and its error association.
- **[Docs quoting old text]** → `docs/users/` pages that quote page sentences are updated in the same
  change.

## Migration Plan

None: templates and messages only. No setting, table, endpoint or cookie changes.
