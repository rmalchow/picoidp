## Why

The archived change `login-theming` (A1 of the shaping proposal `docs/proposals/login-theming/`) made the
server-rendered sign-in pages themeable. A **theme** is six optional fields that change how `/login`,
`/login/mfa`, `/logout`, `/password/…` and the notice pages look:

| Field | What it changes on the sign-in page | Example |
|---|---|---|
| `wordmark` | the name "PicoIDP" in the page header and in every tab title | `ACME` → tab "Sign in · ACME" |
| `heading` | the heading "Sign in" of `/login` | `Sign in to Sales CRM` |
| `message` | a short text under the heading (new; empty by default) | `Use your company account.` |
| `accent` | the colour of buttons, links and the focus ring | `#c2410c` (orange) |
| `logo` | replaces the PicoIDP mark and the wordmark in the header | `crm.png` |
| `background` | an image behind the sign-in card | a photo |

There is one **default theme**, and each OIDC client (an application such as `crm` or `wiki` whose
users sign in through the idp) may have **its own theme** that overrides the default **field by field**:
an empty field in crm's theme means "use the default's value", and an empty field in the default means
"use the built-in look", which is the page as it was before theming: "PicoIDP", "Sign in", no message,
the blue `#0b5cad`, the keyhole mark, no background.

A1 stopped at the admin API. Today an administrator who wants the ACME logo on the sign-in page has to
call it by hand:

```sh
curl -X PUT -H 'Content-Type: image/png' --data-binary @acme.png \
     -b "$COOKIE" https://www.idp.acmealias.org/api/theme/logo
curl -X PATCH -H 'Content-Type: application/json' -d '{"wordmark":"ACME","accent":"#0b5cad"}' \
     -b "$COOKIE" https://www.idp.acmealias.org/api/theme
```

and has no way to see what the result looks like short of opening `/login` in another tab. The
shaping proposal's goal 3 says where themes are to be edited: "in the admin app: a new Settings page
under Administration for the default, a Theming tab on each client." This change (A2, the last part of
that proposal) specifies those two places, and a preview that shows the merged result before anyone
signs in.

## What Changes

Only the admin app (`frontend/projects/admin/`) changes. No backend code, no migration, no new endpoint:
the UI uses exactly the API A1 built (checked against `backend/internal/web/admin_theme.go`, see
design.md "Context").

### A Settings page, for whoever may change the default theme

- A new route `/admin/settings`, titled "Settings · Administration", and a sidebar entry **Settings**
  (gear icon) under the heading **Administration**, after "Audit log".
- It is shown only to a caller holding `write` on the **root folder** (the top folder of the directory,
  shown as "Directory" in the app), because that is what `PATCH /api/theme` requires: the default theme
  is the whole idp's look. The app already knows this without asking: `GET /api/session` lists the
  caller's **roots**, the topmost objects their ACL entries reach, each with the caller's effective
  permissions on it. Anyone holding `write` on the root folder holds an entry on it (nothing lies above
  the root folder to inherit from), so the root folder is then one of their roots.

  | Caller (dev seed) | Entries | Sidebar under Administration | `/admin/settings` |
  |---|---|---|---|
  | `e2e-admin` (member of `admins`) | `admin` on the root folder | Audit log, Settings | the Settings page |
  | a caller holding only `write` on the root folder | `write` on the root folder | Settings | the Settings page |
  | `walter` (auditor) | `read` on the root folder | nothing, no heading | the Overview |
  | `bob` | entries on `staff/engineering` only | nothing, no heading | the Overview |

- The page has one section today, **Theming**, editing the default theme. The page is built as a stack
  of sections so that the "Sign-in" section of the coming `sign-in-policy` change (require MFA, require
  passkey, …) drops in above Theming without a layout change. That section is not built here.

### A Theming tab on every client

- Client pages get a fourth tab, in the order **Attributes · Access · Theming · Audit**, at
  `/admin/objects/{id}/theming`. A user, group or folder has no such tab; the existing rule sends its
  `/theming` path to Attributes. The coming "Sign-in" tab of `sign-in-policy` will sit after Theming.
- The tab is offered to everyone who can read the client (that is what `GET /api/clients/{id}/theme`
  requires); without `write` on the client it is read-only.
- Each text field and the accent carry a switch **Own**. Off, the row shows the value that applies
  instead and where it comes from; on, the row holds the client's own value. Worked example with the dev
  seed (default: wordmark `ACME`, heading `Sign in to ACME`, message `Use your company account.`, accent
  `#0b5cad`, a logo; crm: heading `Sign in to Sales CRM`, accent `#c2410c`, a logo):

  ```
  crm · Attributes  Access  [Theming]  Audit
  ┌ Theming ────────────────────────────────────────────────────────── [Edit] ┐
  │ TEXTS                                                                     │
  │ Wordmark     ( ○ Own )  ACME                                   Default    │
  │ Heading      ( ● Own )  Sign in to Sales CRM                              │
  │ Message      ( ○ Own )  Use your company account.              Default    │
  ├───────────────────────────────────────────────────────────────────────────┤
  │ ACCENT                                                                    │
  │ Accent       ( ● Own )  ■ #c2410c                                         │
  ├───────────────────────────────────────────────────────────────────────────┤
  │ IMAGES   Uploading or removing an image saves it at once.                 │
  │ Logo                    [crm logo]                     [Upload] [Remove]  │
  │ Background              None                Built-in            [Upload]  │
  ├───────────────────────────────────────────────────────────────────────────┤
  │ PREVIEW                                                                   │
  │   ┌ Sign in · ACME ─────────────────────────────┐                         │
  │   │ [crm logo]                                  │                         │
  │   │        ┌──────────────────────────┐         │                         │
  │   │        │ Sign in to Sales CRM     │         │                         │
  │   │        │ Use your company account.│         │                         │
  │   │        │ [ Sign in ] (orange)     │         │                         │
  │   │        └──────────────────────────┘         │                         │
  │   └─────────────────────────────────────────────┘                         │
  └───────────────────────────────────────────────────────────────────────────┘
  ```

  Switching "Own" off and saving sends `""` for that field, which the API stores as "inherit". Switching
  it on fills the field with the value that applied so far (for the wordmark: `ACME`), so that the
  administrator edits from there instead of retyping.

### The same editor on both pages

- **Texts and accent go through Edit / Save / Cancel**, like every attribute section of the app, and a
  save sends only the fields that changed: changing crm's heading sends
  `PATCH /api/clients/{crm}/theme` with `{"heading": "Sign in to Sales CRM"}` and nothing else.
- **Message** is a multi-line field (line breaks are kept on the sign-in page).
- **Accent** is a colour picker (the browser's `<input type="color">`) beside a hex field (`#c2410c`);
  both edit the same value. Emptying the hex field on the Settings page returns to the built-in blue.
- **Logo and background save immediately**, as the avatar does in the profile app: choosing a file
  uploads it (`PUT …/logo` with the file as the body), and "Remove"
  deletes it after a confirmation (on a client, the default's image then applies again). These buttons work whether or not the texts are being edited, and
  never touch the texts' unsaved changes. Each image row shows a thumbnail.
- **Errors are shown where they belong.** The API names the refused field; the message appears under
  it. For the accent, that message already carries the contrast ratio the server computed:

  ```
  Accent   ■ #f59e0b
           white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed
  ```

  An image error (too large, not decodable, too many pixels) appears under that image's row.
- **A preview** below the fields shows the merged result in the light colour scheme: the logo, or the
  keyhole mark and the wordmark; the heading; the message; a "Sign in" button in the accent; the
  background; and the browser tab's title. It is drawn by Angular from the values, not an embedded
  `/login`, and follows the form as it is typed, before saving.

## Rejected alternatives

- **An `<iframe>` of the real `/login` as preview.** The sign-in pages send `frame-ancestors 'none'`
  (they must not be framed, against clickjacking); a preview would need an exception for the admin app,
  and could only show saved values, never what is being typed. The proposal's Decided list already
  ruled it out.
- **Reusing the attribute form (`attr-form.ts`) as is.** It saves through `PATCH /api/objects/{id}` and
  answers with a directory object; the theme has its own endpoint and answer, needs a per-field "Own"
  switch that is no API field, a multi-line field and a colour field it does not have, images saved
  outside its Edit/Save cycle, and its draft exposed to the preview. Adding all of that to the form every
  object uses, for one caller, would make it harder to read than a theme editor of its own that reuses
  the form's layout classes. Details in design.md Decision 5.
- **Choosing "Default" or "Own" with radio buttons**, as the shaping sketch drew it. The house rule
  (admin-ui "Attribute display") shows an editable boolean as a toggle; "inherits or not" is a boolean.
- **Staging uploads until Save.** The API stores an image when it is put; staging would need a second
  save path and in-browser previews of unsent files, for a gain nobody asked for.
- **Checking the accent's contrast in the browser.** It would be a second implementation of the WCAG
  rule that could disagree with the server's at the 4.5 edge; the server's message already says why.
- **Tabs on the Settings page** (Theming | Sign-in). The page will hold two short sections; one page to
  scan beats a click per section, and the sign-in-policy sketch stacks them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-ui`: the sidebar and the client's sections (Directory browser), confirmations (Permission-driven
  actions), and three new requirements: Settings page, Theme editing, Theme preview.

## Impact

- **Code:** `frontend/projects/admin/src/app/`: new `settings-page.ts`, `theme-editor.ts`,
  `theme-preview.ts`, `login-theme.ts` (pure helpers: built-in values, merge); changed `admin-api.ts`
  (four methods, one type), `app.routes.ts`, `sidebar.ts`, `app.ts`, `rules.ts`, `object-pane.ts`. Unit
  tests beside them.
- **Backend:** none. **Migrations:** none. **Dependencies:** none. **Settings:** none.
- **Docs:** `deployment/README.md`'s Theming bullet names the Settings page and the Theming tab instead
  of "the admin app after `admin-theming-ui`".
- **Shaping:** with this change, `docs/proposals/login-theming/` is fully carried by changes; it moves
  to `docs/proposals/archive/` when this change is archived, and `docs/proposals/index.html` drops it.
- **Depends on:** `login-theming` (archived 2026-12-04).
