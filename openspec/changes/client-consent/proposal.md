## Why

Today picoidp has no consent step at all. `oidc` › Authorization request says so outright: "There SHALL be
no consent step." Once a user is signed in and the client gate admits them (the gate is the per-client list
of users, groups and folders under "Who may sign in"), every application gets a code for whatever scopes it
asks for, and the user never sees what was handed over.

That suits applications the owner runs for themselves (GitLab, Harbor and Matrix on id.rand0m.me). It is
wrong for anything a user did not pick themselves, such as a third-party tool, a demo application, or a
client set up for someone else. The owner asked for:

> a consent screen per client and user, with an "implicit consent" switch on each client.

"Per client and user" means the answer is remembered: alice says yes to the wiki once, and the wiki does not
ask her again. Bob still gets asked the first time. "Implicit consent" is the switch that turns the step off
for one client. Its users are treated as having agreed already, which is how every client behaves today.

A **scope** is the word list an application sends in its authorization request (`scope=openid profile
email`). It decides which claims, the facts about the user, end up in the ID token and in userinfo:
`profile` gives the name and username, `email` gives the address, and so on (`oidc` › Claims by scope).
Consent is about scopes, because the scopes say what the application learns.

## What Changes

- **New client setting `implicit_consent`** (boolean).
  - New clients start with `false`, so they ask.
  - The migration sets every existing client to `true`, so GitLab, Harbor, Matrix and the dev clients keep
    behaving exactly as before until an administrator switches them.
  - The built-in admin client `idp-admin` never asks, whatever the setting says.
- **A consent page** in the authorization flow. It comes after sign-in, the client gate and any second
  factor the request needs, and before the code is issued. It shows:
  - the client band (the application's logo and name, as on the sign-in pages)
  - "Signed in as alice" with a "Not you?" link
  - one plain line for each granted scope
  - **Allow** and **Deny**
- **Remembered per user and client** as a set of scopes. Allow stores the union of what was allowed before
  and what is asked now. The page comes back only when an application asks for a scope the user has not
  allowed yet, for example when the wiki starts asking for `offline_access`.
- **Standard `prompt` values:**
  - `prompt=consent` asks even when the stored consent already covers the request. Discovery now
    advertises `none`, `login` and `consent`.
  - `prompt=none` with consent missing answers `error=consent_required` (OIDC Core §3.1.2.6) instead of
    showing the page.
- **Deny** redirects back with `error=access_denied` and stores nothing, so the next attempt asks again.
- **Withdrawal in My profile.** Security gets a list "Applications you allowed", with "Remove access" on
  each entry. Removing access deletes the stored consent and revokes that user's sign-ins to that
  application: its refresh token stops working.
  - New self-service endpoints: `GET /api/me/consents` and `DELETE /api/me/consents/{client}`.
- **Checked at use, like the client gate.** For a client that asks, code exchange, refresh, userinfo and
  introspection succeed only while a consent covers the grant. A client switched from implicit to asking
  therefore asks its existing users at their next sign-in, instead of letting old sign-ins refresh
  unconsented.
- **`groups` counts only while the client sends groups**, so a later switch to sending groups asks again.
- **Audit events** `consent.grant` and `consent.revoke`.
- **Admin app:** the client editor's Protocol group gets a third row with an "Implicit consent" toggle.

## Capabilities

### Modified Capabilities

- `oidc`:
  - Discovery (`prompt` values)
  - Client settings (the new setting)
  - Authorization request (the "no consent step" sentence goes)
  - Sign-in for authorization (`consent` is not an ignored `prompt` value; a code only once consent is
    satisfied)
  - Protocol responses (the consent endpoint answers like the pages)
  - a new Consent requirement
- `authentication`: Cross-site request forgery (the consent form carries the session-bound token).
- `admin-api`: Client administration (`implicit_consent`).
- `admin-ui`: Client editor (the toggle).
- `profile`: a new Own consents requirement.

## Impact

- Migrations, one per dialect (`backend/migrations/{sqlite,postgres,mysql}/00003_consent.sql`):
  - a column `clients.implicit_consent`, with existing rows set to true (up only)
  - a new table `consents`
- `backend/internal/oidc`: the client model, the authorize path and a consent store. The client JSON in
  the admin API.
- `backend/internal/web`:
  - a new template `consent.html` and the `POST /oauth2/consent` handler
  - the `/api/me/consents` routes
- `frontend`: the admin client editor row, and the profile Security list.
- Docs: `docs/users/applications.md` and the admin documentation of clients.
- Deployments: no change of behaviour on upgrade, because existing clients become implicit. New clients
  ask by default.
