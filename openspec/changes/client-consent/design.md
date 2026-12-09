## Context

An authorization today runs through `GET /oauth2/authorize` (`backend/internal/web/oidc.go`) in this order:

1. identify the client and redirect URI
2. validate the request
3. sign-in: redirect to `/login` if there is no session, or `prompt=login`, or `max_age`
4. second-factor need: the step-up or the enrolment page
5. client gate: the 403 page if not admitted
6. built-in admin client: "Confirm it's you" if the proof is older than 5 minutes
7. issue the code

The code is a row in `grants` (one row per sign-in of one user to one client, later holding the refresh
token hash). Consent is a new step 6½. It runs after everything that decides *whether* the user may get in,
and before the code.

## Goals / Non-Goals

**Goals**

- Users see and approve, once per application, what it learns about them.
- The decision is remembered.
- The decision can be taken back in My profile.

**Non-goals**

- Per-claim choices (Allow email but not name). The application asked for the scope and either gets it or
  is denied. Partial grants confuse most relying parties more than a clean `access_denied` does.
- Administrators viewing or resetting users' consents. The audit trail already shows `consent.grant` and
  `consent.revoke`; a list view can come later if anyone needs it.
- Consent for `client_credentials`, where there is no user to ask.

## Decisions

### 1. Remember a set of scopes, not just "yes"

The table:

```
consents
  user_id     FK users   ON DELETE CASCADE
  client_id   FK clients ON DELETE CASCADE
  scope       TEXT       -- space-separated, sorted: "email offline_access openid"
  granted_at  DATETIME
  PRIMARY KEY (user_id, client_id)
```

A worked example with alice and the wiki:

| Request scopes | Stored before | Asked? | Stored after Allow |
|---|---|---|---|
| `openid email` | nothing | yes | `email openid` |
| `openid email` | `email openid` | no | unchanged |
| `openid profile` | `email openid` | yes, listing all three scopes | `email openid profile` |
| `openid email offline_access` (wiki allowed refresh) | `email openid profile` | yes | `email offline_access openid profile` |
| `openid email offline_access` (wiki *not* allowed refresh) | `email openid profile` | no: `offline_access` is dropped first (Authorization request) | unchanged |

The page lists **every** granted scope of the request, not only the new ones. A user deciding about the
application should see the whole picture. Rejected alternative: showing only the new scope ("The wiki now
also wants your name"). It is a smaller page, but it reads oddly without context, and it adds a second
wording for every scope.

Comparing *granted* scopes, after unknown scopes are ignored and `offline_access` is dropped where not
allowed, means the user is never asked about something the application will not get anyway.

Rejected: a boolean "consented". Then an application could widen its scopes silently after the first yes.

### 2. Wording per scope

The consent page and the profile list use the same lines:

| Scope | Line |
|---|---|
| `openid` | Know that it is you (an id that never changes) |
| `profile` | Your name, username and profile picture |
| `email` | Your email address |
| `groups` (only while the client sends groups) | Which of your groups it is set up for |
| `offline_access` | Keep you signed in while you are away |

`openid` always appears, because every request has it. Its line makes clear that even the minimal request
identifies the user.

### 3. The page posts to `/oauth2/consent` and issues the code there

The consent page is the response to `GET /oauth2/authorize`. It is status 200, served with the pages'
usual Content-Security-Policy and `frame-ancestors 'none'`, so it cannot be clickjacked. It carries the
canonical authorization request in a hidden field and posts to `POST /oauth2/consent` with the CSRF token
of the sign-in pages.

The POST handler runs the **whole** authorize check again on the posted request, with the current
session: client, redirect URI, sign-in, need, gate, proof. Then:

- **Allow**: store the consent and the `consent.grant` event in one transaction, then issue the code and
  redirect, the same as step 7.
- **Deny**: redirect with `error=access_denied`.

Rejected: Allow redirects back to `GET /oauth2/authorize`, which would then find the consent and issue
the code. That loops forever with `prompt=consent`, because every GET asks again. Removing `prompt` from
the return target, as `/login` does with `prompt=login`, would work too. Issuing the code in the POST is
simpler and leaves no window between storing and issuing.

### 4. Existing clients become implicit

```sql
ALTER TABLE clients ADD COLUMN implicit_consent INTEGER NOT NULL DEFAULT 0;
UPDATE clients SET implicit_consent = 1;
```

On id.rand0m.me this means GitLab, Harbor and Matrix keep signing in without a new page the morning after
the upgrade. The owner can then switch a client off on purpose. New clients default to asking, because
someone creating a client today has not thought about consent yet, and the cautious default is the visible
one.

Rejected: everything asks after the upgrade. Every existing user of every existing client would see a
surprise page they cannot judge.

Rejected: new clients implicit by default. Then the feature is opt-in, and the clients that most need it
(set up quickly for someone else) are the ones that never get it.

### 5. `idp-admin` never asks

The admin app is part of the idp itself, and asking a user for consent to the identity provider's own
administration is meaningless. It keeps its own "Confirm it's you" step.

### 6. Withdrawing also revokes sign-ins

Withdrawing consent while the application keeps a working refresh token would be a lie: the application
would go on reading the claims. `DELETE /api/me/consents/{client}` deletes the consent and every `grants`
row of that user and client in one transaction. The `consent.revoke` event goes in the same transaction.

### 7. `prompt` handling

- `prompt=consent`: always ask. Discovery adds it to `prompt_values_supported`.
- `prompt=none` with consent missing: redirect with `consent_required`.
- `prompt=none consent`: refused as `invalid_request` by the existing rule ("`prompt=none` combined with
  another value").
- `prompt=select_account` is the separate change `client-ask-every-time`.

## Risks / Trade-offs

- **A new page in the flow.** Relying parties that embed sign-in in an iframe with `prompt=none` get
  `consent_required` until the user has allowed them once interactively. That is what the standard
  intends.
- **Scope wording is fixed** and not themable. Acceptable: the theme already controls the page frame, and
  per-theme legal wording is out of scope.
- **Migration sets every existing client implicit.** An administrator who wanted consent everywhere has
  to switch each client. That is a handful of clients on every known deployment.

## Migration Plan

1. Migration `00003_consent` in all three dialects: the column, the `UPDATE` and the table.
2. The deploy needs nothing else, and behaviour is unchanged for existing clients.
3. Rollback: the down migration drops the table and the column.
