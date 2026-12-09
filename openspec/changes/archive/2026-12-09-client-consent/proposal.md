## Why

Today picoidp never asks a user whether an application may have their data. `oidc` › Authorization
request says so in one sentence: "There SHALL be no consent step." Once alice is signed in for an
application and its **client gate** (the client's list under "Who may sign in": users, groups,
folders) admits her, the application gets a code for whatever it asked for, and alice never sees what
was handed over.

That is fine for the applications the owner runs for himself (GitLab, Harbor and Matrix on
id.rand0m.me). It is wrong for anything the user did not pick: a third-party tool, a demo, a client
set up for somebody else. The shaping proposal `docs/proposals/sign-in-redesign` names the answer in
§5 and splits it out as change **S6** (`changes.html`):

> Consent per client and user, with the client switch "implicit consent", comes after the upgrade and
> before the code. It is reshaped from client-consent, keeping its review fixes: effective scopes,
> checked at use, the session-bound form.

Flow 8 of `flows.html` draws the decision, flow 9 the check on the token side, and the wireframe
"Consent" of `pages.html` the page: the application's band, an arrow, the user's card, one icon row per
thing the application gets, then Deny and Allow.

This change has the same name as the withdrawn `client-consent` (git: `008d3d7^`), which was reviewed
twice and then withdrawn when the sign-in redesign changed the ground under it. Its reviewed decisions
are carried over unchanged where the ground did not move (what is remembered, effective scopes, the
check at use, the sealed form, the migration), and reshaped where it did: the page now follows the
"situation says it" rule (S4) instead of sentences per scope, it has no "Not you?" link, and it sits in
a flow that now has per-application sign-ins (S2), a remembered sign-in (S3) and an account choice with
its choice mark (S5).

### Words used below

- **Scope.** The word list an application sends in its authorization request, `scope=openid profile
  email`. It decides which facts about the user (claims) go into the ID token and userinfo (`oidc` ›
  Claims by scope): `profile` gives name, username and picture; `email` the address and whether it is
  verified; `groups` the groups the client lists, when the client sends groups; `offline_access` a
  refresh token that outlives the browser session. `openid` gives only `sub`, the user's stable id.
- **Granted scopes.** What the authorization endpoint keeps of the request today: unknown words
  dropped (`calendar`), `offline_access` dropped unless the client is allowed `refresh_token`.
- **Effective scopes.** The granted scopes minus `groups` while the client does not send groups:
  exactly what the application would actually receive. Consent is judged on these. Example: `crm` has
  "Send groups claim" off and asks for `openid email groups`; its effective scopes are `openid email`,
  because no `groups` claim would be sent.
- **Stored consent.** One row per user and client: the effective scopes the user allowed so far, and
  when that set last changed. "alice allowed `notes` `email openid profile` on 9 December."
- **Covers.** A stored consent covers a request when every effective scope of the request is in it.
- **Implicit consent.** A new switch on each client: on, its users are never asked, as every client
  behaves today. The built-in admin client `idp-admin` never asks, whatever is stored.
- **Grant** (a row of `grants`). One sign-in of one user to one client: the code, later the refresh
  token. "Revoking a grant" makes its refresh token stop working.
- **Session** (S2). The sign-in of one browser to one application; `alice@wiki in Firefox` is one
  row, `alice@profile in Firefox` another. **Remembered sign-in** (S3): the browser's "Remember me"
  entry, turned into a session for an application after the browser signs a challenge.
- **Choice mark** (S5). The parameter `idp_chosen=…` the idp adds to a request that asks for the
  account once the user has chosen one, so the request is not asked again on its way back.

## What Changes

- **New client switch `implicit_consent`** (boolean).
  - **Every client existing at the upgrade gets it on.** GitLab, Harbor, Matrix and `dev-rp` behave
    the morning after exactly as the evening before.
  - **New clients start with it off**, so they ask. Somebody creating a client today has not thought
    about consent yet; the cautious default is the visible one.
  - `idp-admin` carries none and never asks.
- **The consent step.** After everything that decides *whether* the user gets in (the account choice,
  the sign-in, the upgrade by step-up or enrolment, the client gate), and right before the code, a
  client that asks shows the **consent page** unless the user's stored consent covers the request's
  effective scopes.
- **The page** (wireframe "Consent", `pages.html`):

  ```
  ┌──────────────────────────────┐
  │ [logo] Notes                 │  the client band, as on every page of the request
  │              ↓               │
  │ ┌──────────────────────────┐ │
  │ │ (A) Alice Smith          │ │  the user's card: avatar or initial, name, username
  │ │     alice                │ │
  │ └──────────────────────────┘ │
  │  👤 Name                     │  one icon row per thing the application gets
  │  ✉  Email                    │
  │  ↻  Stay signed in           │
  │ ┌──────────┐ ┌─────────────┐ │
  │ │   Deny   │ │    Allow    │ │  one form, two buttons
  │ └──────────┘ └─────────────┘ │
  └──────────────────────────────┘
  ```

  No sentence about scopes. `openid` gets no row: the card itself is "who you are".
- **Allow** stores the union of what was stored and what the page showed, then issues the code.
  **Deny** answers the application `error=access_denied` and stores nothing.
- **`prompt`, the standard request parameter:**
  - `prompt=consent` asks even when the stored consent covers the request (OIDC Core §3.1.2.1). An
    implicit client is not asked, since nothing a user answers would be checked afterwards.
  - `prompt=none` where the page would be shown answers `error=consent_required` (OIDC Core §3.1.2.6).
  - Discovery adds `consent` to `prompt_values_supported`.
- **Checked at use.** For a client that asks, the code exchange, every refresh, userinfo and
  introspection succeed only while the stored consent still covers the grant's effective scopes. A
  revoked consent stops the application at its next refresh, and at once on userinfo and
  introspection.
- **The form cannot be replayed or bent.** It carries the session-bound form token the sign-out form
  uses, and the authorization request **sealed** (encrypted and authenticated by the idp) together
  with the session it was shown to and the scopes it showed. The post can change neither the client
  nor the scopes. A form that merely went stale (older than an hour, or the browser token rotated by
  the same user's sign-in elsewhere) leads back to the request instead of an error page.
- **My profile › Security › "Allowed apps"**: one entry per application the user allowed, its icons,
  the date, and **Revoke**. Revoke deletes the consent and ends every grant of that user to that
  application; the user's sessions stay, and the next sign-in to the application asks again.
  - New self-service endpoints `GET /api/me/consents` and `DELETE /api/me/consents/{id}`.
- **Audit events** `consent.grant` (only when the stored set grows) and `consent.revoke`.
- **Admin:** the client editor's Protocol group gets a fourth row, the toggle "Implicit consent"; the
  admin API carries `implicit_consent` on every client answer, settable on creation and update.
- **Interplay with S2, S3 and S5**: a consent belongs to the user and the client, not to a session.
  Signing in to Notes on the phone after allowing it on the laptop does not ask again; neither does
  a silent resume of the remembered sign-in. The choice mark of S5 travels inside the sealed request,
  so an account chosen before the consent page is not asked for again after Allow.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`:
  - ADDED Consent; ADDED Consent at use.
  - MODIFIED Discovery (`prompt` values), Client settings (the switch), Authorization request (the "no
    consent step" sentence goes), Sign-in for authorization (`consent` is a `prompt` value it honours;
    a code only once consent is settled), Protocol responses (the consent endpoint answers like the
    pages), Account choice for authorization (the mark travels through the consent form).
- `directory`: ADDED Client consent setting; ADDED Stored consents.
- `authentication`: ADDED Consent page; MODIFIED Cross-site request forgery (the consent form carries
  the browser-token form token; a stale one with the session unchanged leads back to the request),
  Sign-in page wording (the page's two buttons and screen-reader-only heading), Client band and Page
  top bar (pages answering the consent form belong to the sealed request's client).
- `theming`: MODIFIED Theme of a page (`/oauth2/consent` takes the theme of the sealed request's
  client).
- `profile`: ADDED Allowed applications.
- `admin-api`: MODIFIED Client administration (`implicit_consent`).
- `admin-ui`: MODIFIED Client editor (the fourth Protocol row).

## Impact

- **Migration** `00008_consent`, all three dialects (`backend/migrations/{sqlite,postgres,mysql}/`):
  the column `clients.implicit_consent` (on for existing rows, off for new ones) and the table
  `consents`. The MariaDB file survives a re-run after a failure between its statements.
- **Backend:**
  - `internal/directory`: the client field, the consent store and its two audit events
  - `internal/oidc`: effective scopes, the consent step in `Authorize`, the post's answer, the
    checks in the token, userinfo and introspection paths, discovery
  - `internal/kek`: one purpose for the sealed form
  - `internal/web`: the template `consent.html`, `POST /oauth2/consent`, `/api/me/consents`, the
    client field in the admin API
  - `cmd/rp`: `dev-rp` registers itself implicit
- **Frontend:** the admin client editor's row; the profile app's "Allowed apps" in Security.
- **Docs:** `docs/users/applications.md`, `docs/users/signing-in.md`, `docs/users/audit-log.md`,
  `docs/admin/operations.md`; CHANGELOG with an upgrade note.
- **Deployments:** nothing to do and no visible change on upgrade, since existing clients become
  implicit. New clients ask by default. Switching an existing client off implicit asks its users at
  their next sign-in and ends their existing grants at the next refresh (see design Decision 4).
