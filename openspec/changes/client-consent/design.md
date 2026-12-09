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

### 3. The page posts to `/oauth2/consent`; the post answers as the authorization would

The consent page is the response to `GET /oauth2/authorize`. It is status 200, served with the pages'
usual headers, including the Content-Security-Policy that forbids framing, so it cannot be clickjacked.
Its form posts to `POST /oauth2/consent` with:

- **The CSRF token bound to the session**, the one the sign-out form uses: an HMAC of the session cookie.
  `authentication` › Cross-site request forgery lists the consent form beside sign-out. This is what
  stops the two-tab case: alice's consent page is open, she signs in as bob in another tab, and Allow in
  the first tab is refused with 403 because the token was made for alice's session.
- **The authorization request, sealed** under the key encryption key and bound to the session id. A
  plain hidden field would need its own length bound under the form request limits, and could be
  edited. A sealed one needs only the body limit, and cannot be swapped for another request.

The handler answers **as `GET /oauth2/authorize` would answer the same request right now, with the
consent question taken as answered**. It reuses the same authorize function with a flag, so every check
runs again: client, redirect URI, session, `max_age`, need, gate and proof.

- If that answer is a code:
  - **Allow** stores the consent and its event in one transaction, then issues the code.
  - **Deny** redirects with `error=access_denied`.
- If the answer is anything else (the session ended meanwhile, so `/login`; a step-up; the gate now
  refuses), that answer is given as is and nothing is stored.

Rejected: Allow redirects back to `GET /oauth2/authorize`, which would then find the consent. That
loops with `prompt=consent`, because every GET asks again (the canonical request keeps `consent` and
strips only `login`).

### 3a. Consent is checked at use, like the client gate

The client gate is not only checked at the authorization. It is checked again at every code exchange,
refresh, userinfo request and introspection (`oidc` › Client gate). Consent gets the same treatment for
clients that are not implicit. This settles two cases that a check at authorization time alone leaves
open:

- **A client switched from implicit to asking.** bob's `offline_access` sign-in to GitLab made last
  month has no consent row behind it. With a check at use, GitLab's next refresh for bob is refused with
  `invalid_grant` and his next sign-in asks him. Without it, the old sign-in would refresh for up to 90
  days, and bob could not withdraw it, because there is no consent row to list in My profile.
- **Withdrawal and unexpired access tokens.** Withdrawal deletes the grants, so refresh stops. An access
  token the application still holds keeps working for its lifetime (300 s by default), unless userinfo
  and introspection check consent too. With the check, they answer 401 or `{"active": false}` at once.

The cost is one indexed lookup in `consents` (primary key: user, client) on those paths, and only for
clients that are not implicit.

### 3b. Effective scopes: `groups` only while the client sends groups

`groups` is a known scope (`backend/internal/oidc/claims.go`) and is granted whether or not the client
sends groups. The consent page does not list it while the client does not send groups, because nothing
would be sent. So it must not be stored either. Otherwise, with `crm` not sending groups, alice "allows"
`openid groups` having seen only the `openid` line. An administrator later switches groups on, and her
memberships flow to `crm` without her ever being asked. Comparison and storage therefore use the
**effective scopes**: the granted ones minus `groups` while the client does not send groups.

### 4. Existing clients become implicit

Up-only migration (`backend/migrations/README.md`: no down sections), with booleans as each dialect
spells `send_groups`:

```sql
-- sqlite
ALTER TABLE clients ADD COLUMN implicit_consent INTEGER NOT NULL DEFAULT 0;
UPDATE clients SET implicit_consent = 1;
-- postgres, mysql
ALTER TABLE clients ADD COLUMN implicit_consent BOOLEAN NOT NULL DEFAULT false;
UPDATE clients SET implicit_consent = true;
```

On id.rand0m.me this means GitLab, Harbor and Matrix keep signing in without a new page the morning after
the upgrade. The owner can then switch a client off on purpose. New clients default to asking, because
someone creating a client today has not thought about consent yet, and the cautious default is the visible
one.

Development: `dev-rp` registers itself at every start (`backend/cmd/rp`, `register`), after the
migrations have run, so on a fresh database it would ask. It registers with `implicit_consent` true, so
the end-to-end runs that drive it are unchanged. The seed's `wiki` stays asking, so the page can be tried
in the dev stack.

Rejected: everything asks after the upgrade. Every existing user of every existing client would see a
surprise page they cannot judge.

Rejected: new clients implicit by default. Then the feature is opt-in, and the clients that most need it
(set up quickly for someone else) are the ones that never get it.

### 5. `idp-admin` never asks

The admin app is part of the idp itself, and asking a user for consent to the identity provider's own
administration is meaningless. It keeps its own "Confirm it's you" step.

### 6. Withdrawing also revokes sign-ins

Withdrawing consent while the application keeps a working refresh token would be a lie: the application
would go on reading the claims. `DELETE /api/me/consents/{client}` (`{client}` is the client's object id,
as `GET /api/me/consents` lists it and as the admin API uses it) deletes the consent and every `grants`
row of that user and client in one transaction, with the `consent.revoke` event. Unexpired access tokens
stop at once through the check at use (Decision 3a).

### 6a. Audit

`consent.grant` is recorded only when the stored scopes change. An Allow under `prompt=consent` that
adds nothing records nothing, so the trail shows decisions and not page views. The event targets the
user and names the client as the related object, so the admin audit listing finds it from either side.
`consent.revoke` is the same.

### 6b. "Not you?"

It leads to `/login` with the authorization request as the return target. The sign-in completed there
replaces the session as any sign-in does, and the request then comes back to the consent page for the
new user.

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

1. Migration `00003_consent` in all three dialects: the column, the `UPDATE` and the table. Up only.
2. The deploy needs nothing else, and behaviour is unchanged for existing clients.
3. Rollback, as for every migration here: restore the backup and run the previous image.
