## Context

Written after the fact, like `admin-ui-lists-and-forms` before it: the code is on `main` (commits
`9319e06`, `b33b519`, `615b86d`, `a02dc91`, `402629b`), and this document explains the decisions so the
spec delta can be read with its reasons. Paths are under `frontend/projects/admin/src/app/` unless given.

Some vocabulary used throughout:

- **Create page**: the page under `/admin/{users,groups,clients,folders}/new` that creates a directory
  object of that kind (`create-page.ts`). `?folder={id}` in its URL names the folder to create in.
- **Actions menu**: the "⋯" button in an object's page head (`object-actions.ts`), offering Disable/Enable
  and Approve for a user, Move and Delete, each only with the permission the API requires.
- **Picker**: the searchable field for choosing a second object for an operation (`picker.ts`); for
  folders it has a "Browse" button showing the folder tree, in which folders the caller may not use are
  shown greyed out.
- **Effective permissions**: the permissions the admin API returns with each object for the caller; the
  app offers an action only when they contain what the API will check. A user created in a folder where
  the caller holds `create` but not a recursive `read` is invisible to its creator, which matters below.

## Goals / Non-Goals

**Goals**

- Record the create flow, the folder's "New" menu, inline delete confirmation, the floating Browse tree
  and the Settings tabs in `admin-ui`.
- Record in `oidc` that a client allowed `authorization_code` may have no redirect URI.

**Non-Goals**

- No new endpoint, field or setting. The create page uses the existing
  `POST /api/folders/{id}/{users,groups,clients,folders}`.
- Pure layout gets no spec text: the sign-in settings' override column now sits right after the values
  (`402629b`), the theme editor got room under its Images note, the create page is one card. These are
  visible in a browser and would only make the requirement longer.

## Decisions

### 1. Create one object, then open its page

Before, `/admin/users/new` showed a table: one row per new user, with every create-time field
(email, username, display name, given name, family name, enabled, expiry…), an empty row kept last to
start another, and one Create that posted the filled rows in turn. Created rows left the table and were
listed as chips; a refused row stayed with its error.

Now the page takes one object, in this order:

1. **Folder**, a picker over the folders where the caller holds `create`. `?folder=` preselects it (the
   folder's "New" menu sets it, Decision 2). Until a folder is picked the fields below are shown but
   disabled, and Create is disabled, so the page does not jump when the folder arrives.
2. **Only the fields the object is created with**, meaning what it cannot exist without, plus what can
   never change afterwards. Per kind (`CREATE_FIELDS` in `create-page.ts`):

   | Kind   | Fields, in order                                                   | Required        |
   |--------|--------------------------------------------------------------------|-----------------|
   | user   | Email, Username, Display name, Given name, Family name             | Email, Username |
   | group  | Name, Description                                                  | Name            |
   | folder | Name                                                               | Name            |
   | client | Client id, Display name, Confidential (toggle)                     | Client id       |

   A user additionally gets the toggle "Email the new user a link to set a password" (on by default), as
   before. A client is created with the grant types `authorization_code` and `refresh_token`; its URLs,
   lifetimes, principals and groups claim are set on its page afterwards. Confidentiality is on the
   create page because it cannot be changed later: a confidential client gets a secret at creation.

3. **Create** posts the object and opens its page, `/admin/objects/{id}/attributes`. Two exceptions:
   - A **confidential client** answers with its secret, which exists only in that response. The page
     replaces the form with "Client wiki created", the secret, the warning that it cannot be shown again,
     and a **Continue** button that opens the client's page. The secret stays in the component's memory
     only, as before: not in the URL, storage or navigation state.
   - An object the creator **cannot read**: a user created by frank in `contractors`, where he holds a
     non-recursive `create` and `read` on the folder but nothing on its new child. Opening its page would
     show "does not exist or is not visible". Instead the app carries a notice "Created eve. You cannot see
     it: ask an administrator of contractors for access." and shows the Users list.

   A **refusal** (an email another user has, a taken client id) keeps the form as typed and marks the
   named field, e.g. the conflict at Email.

Cancel goes back to the folder named in `?folder=`, else to the list of the kind.

**Rejected: keep the rows.** The table answered a need nobody had: bulk creation happens through
provisioning, not by typing rows. It also had to carry each kind's whole create-time body, which for a
client meant redirect URIs, grant types and lifetimes in a table row, and it had to keep state for
created, refused and pending rows. After creating, the administrator always went on to the object's page
anyway, to add members, grant access or register URLs.

**Rejected: open the page in "edit" mode instead of a create page.** There is no object to edit before
it exists, and the folder must be chosen before the API is called.

### 2. User fields guessed from the email

An administrator types the email first; the four fields after it follow the email's local part (what is
before the `@`), split at the first dot, as long as the administrator has not typed into them
(`guessFromEmail`):

| Email                       | Username      | Display name  | Given name | Family name |
|-----------------------------|---------------|---------------|------------|-------------|
| `a.b@foo`                   | `a.b`         | `a.b`         | `a`        | `b`         |
| `aa@foo`                    | `aa`          | `aa`          | `aa`       | (empty)     |
| `dave.miller@acmealias.org` | `dave.miller` | `dave.miller` | `dave`     | `miller`    |

Once a field has been typed into, later changes to the email leave it alone: typing the username `dm`
and then correcting the email keeps `dm`.

**Rejected: capitalising the names** (`Dave Miller`). The local part is often not a name at all
(`ops`, `j.doe2`); a guessed capital is one more thing to correct. The guess is a start, not a claim.

**Rejected: guessing in the backend.** The API would need an "unset means guess" rule for four fields,
and the administrator would not see the values before creating.

### 3. The folder's "New" menu

A folder's Attributes list its children; for a caller holding `create` on the folder the list ended in
four links. Now it ends in one "New ▾" button opening a menu with Folder, User, Group and Client, each with
its kind's icon, each leading to `/admin/{kind}s/new?folder={this folder}`. The menu closes on a click
outside, on Escape, and when an entry is chosen.

**Rejected: keep four buttons.** They wrapped on narrow windows and looked like actions on the folder.

**Rejected: one "New" button with a kind select on the create page.** The create page is per kind (its
route, title "New user", breadcrumb `Users › New`), as the list headlines' "New user" already lead there.

### 4. Delete confirmed inline in the actions menu

Before: "Delete…" in the "⋯" menu opened a dialog box beside the menu with "Delete the folder old? It must
be empty." and the buttons. Now "Delete" (no ellipsis: nothing opens) turns the bottom of the menu into:

```
⋯ menu
  Move…
  ─────────────────────────────
  It must be empty.
            [Confirm delete] [Cancel]
```

The consequence line depends on the kind: a folder "It must be empty.", a user "Their sessions and
sign-ins end.", a group "Its members and access entries go with it.", a client "Applications using it can
no longer sign in." A refusal (a folder that is not empty) is shown in the same place. Disable, Enable,
Approve and Move keep their dialog: they need more text (Move needs a destination picker).

**Rejected: a dialog for Delete as well.** A dialog opened from a menu is two floating layers for one
yes/no choice. The confirmation requirement in *Permission-driven actions* is kept; only its place changes.

### 5. The Browse tree floats

The picker's results already float over the page (an absolutely positioned list under the field). The
tree behind "Browse" did not: it was inserted into the page, pushing the create page's fields down. Now it
floats in the same way and closes as the results do (Escape, focus leaving, a click outside).

Where the picker is opened *with the tree already shown* (`[browse]="true"`: the Move dialog in the
actions menu, the sign-up folder in the sign-in policy editor) the tree is the content of that box and
stays inline; floating it there would put an overlay on an overlay.

### 6. Settings in tabs

`/admin/settings` showed two sections, one under the other: the default sign-in policy, then the default
theme with its live preview. Now:

| Path                       | Shows                                      |
|----------------------------|--------------------------------------------|
| `/admin/settings`          | redirects to `/admin/settings/sign-in`     |
| `/admin/settings/sign-in`  | Sign-in tab: the default sign-in policy    |
| `/admin/settings/theming`  | Theming tab: the default theme and preview |
| `/admin/settings/other`    | the Sign-in tab                            |

The tabs sit in the page head's tab row, the same row a client's page uses for Attributes, Access,
Theming, Sign-in and Audit, so the two places that edit the same settings look the same. The guard is
unchanged: a caller who does not hold `write` on the root folder is sent to the Overview from any of
these paths.

**Rejected: keep the stack.** The theme preview made the page very tall, and the sign-in section was
scrolled away while editing the theme.

### 7. A client may have no redirect URI

`validateClient` in `backend/internal/directory/clients.go` refused a client allowed `authorization_code`
without a redirect URI ("authorization_code needs at least one redirect URI"). Every client from the new
create page has that grant type and no URLs yet, so every creation would fail. The check is removed.

What happens to such a client: `GET /oauth2/authorize?client_id=notes&redirect_uri=…` compares the
`redirect_uri` with the client's registered URIs as exact strings (*Authorization request*). With none
registered nothing matches, so the answer is the error page, never a redirect. The client cannot complete
an authorization until an administrator adds a redirect URI on its page. No other check depends on the
rule; the store test (`store_test.go`, `TestClients`) now creates such a client.

**Rejected: create clients with grant type `client_credentials` only, then switch.** That needs a
confidential client, which a public client cannot be, and would silently change grant types later.

**Rejected: ask for a redirect URI on the create page.** It is the one URL field that would be required,
and many clients are registered before their URL is known.

## Risks / Trade-offs

- A client without redirect URIs looks complete in lists but cannot sign anyone in. The client editor
  shows the empty Redirect URIs field; the first sign-in attempt shows the error page. Acceptable for an
  administrator-only state.
- Creating several objects now means several visits to the create page. Bulk creation is provisioning's
  job, not the UI's.

## Migration Plan

None: the code is deployed with `main`; existing clients all have redirect URIs.

## Open Questions

None.
