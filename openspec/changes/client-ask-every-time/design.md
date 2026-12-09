## Context

The pieces this change touches:

- **Session.** The browser holds one session, in the cookie `__Host-idp_session`. A row in `sessions`
  records the user, the authentication time and the factor kinds. A sign-in today always *replaces* the
  session: the new session is created, the old one is ended, and the cookie is overwritten
  (`authentication` › Sign-in, "end the session the request carried").
- **Grant.** A sign-in to an application is a row in `grants`. Its `session_id` column has no foreign key
  ("the session may end first"). Ending a session deletes its online grants, the ones without
  `offline_access` (`oidc.EndSessionGrants`, `backend/internal/oidc/grants.go`). An `offline_access`
  grant outlives the session.
- **Flow.** The sign-in flow keeps its progress in the encrypted cookie `__Host-idp_signin`
  (`flowState` in `backend/internal/auth/flow.go`). It holds the name, the step, the return target, the
  enrolment wish `E` and the user an enrolment link is locked to, `X`.

## Goals / Non-Goals

**Goals**

- One switch per client that makes a signed-in user confirm the account, or pick another one.
- Picking another account leaves the browser's session completely alone.

**Non-goals**

- A list of several remembered accounts to choose from, as Google's account chooser does. That needs
  several session cookies and a multi-session model. One session plus "a different account" covers the
  cases the owner named.
- A per-user preference. This is a property of the application: Harbor, where service accounts are used,
  versus the wiki, where they are not.

## Decisions

### 1. The choice comes right after "is there a session", before everything about the user

The authorize order becomes:

1. client and redirect URI
2. validation
3. sign-in (no session, `prompt=login`, `max_age`)
4. **account choice** (new)
5. second-factor need
6. gate
7. proof
8. consent
9. code

The choice must come before the gate. Otherwise alice, whom Harbor does not admit, would get the 403 page
and never reach "Use a different account", which is exactly what she needs (scenario "Before the gate").
It must also come before the step-up and consent, so that she is not asked for her own second factor or
her own consent when she meant to switch accounts.

### 2. "Use a different account" signs in without touching the browser's session

The choice page posts to `POST /oauth2/choose` (CSRF token, canonical request in a hidden field).

- **Continue**: the handler runs the authorize path from step 5 on with the current session, and issues
  the code or shows the next page (step-up, 403, consent). The choice is not shown again, because the POST
  handler skips step 4. Nothing round-trips through `GET /oauth2/authorize`, so nothing can loop.
- **Use a different account**: the handler starts a sign-in flow, as `POST /login` with no name would,
  with the return target set to the request and a new flow field `D` ("detached") set. The browser goes to
  `/login`, where "Not you?" and the name field work as usual. The flow is **not** locked to alice (`X`
  stays empty), unlike an enrolment link.
- **Completing a flow with `D` set** (in `finish`, `backend/internal/auth`):
  - it creates a session row for the new user as usual, with the factors, the authentication time and the
    client address
  - it does **not** end the session the request carried, and does **not** set `__Host-idp_session`
  - it hands the new session's id to the authorize path through a one-time **ticket**, then redirects to
    the return target

The ticket is a sealed value under the key encryption key. It holds the detached session id and a digest
of the canonical request, and it is valid for 60 seconds. It travels in a short cookie
`__Host-idp_choose` (host-only, Secure, HttpOnly, SameSite=Lax, Path=/oauth2/). `GET /oauth2/authorize`
with a ticket matching the request:

- uses that session instead of the cookie's
- skips step 4
- clears the cookie
- otherwise runs as usual: the gate, the step-up and consent apply to `deploy-bot`

Alternatives rejected:

- **Issue the code directly in the flow's completion.** The auth package would then need the whole OIDC
  authorize logic (gate, need, consent), which today lives behind the web layer's hook `Need`.
  Duplicating it would invite the two to drift apart.
- **Replace the browser's session, and give the old one back afterwards.** Restoring a session needs its
  cookie value, which the server does not keep (only its hash is stored). That cannot be done.
- **No session at all for the other account.** A grant needs a `session_id`, and online grants are
  defined as "living as long as the session". A detached session keeps that model intact. It also shows
  up in the other user's My profile › Sessions, where they can end it, which is a feature.
- **A query parameter instead of the ticket cookie.** It would leak into Referer headers and logs, and
  bind less tightly to the browser.

### 3. What the detached session means afterwards

`deploy-bot`'s detached session is held by no browser, so nothing ever uses it again. It ends by the idle
timeout (`IDP_SESSION_IDLE_TIMEOUT`, 8h by default):

- **Online grant (no `offline_access`):** the application's sign-in for `deploy-bot` lasts at most the
  idle timeout after the choice. Then its refresh is refused, as for any ended session.
- **Offline grant:** it lives on its own lifetimes, as today.

RP-initiated logout from that application acts on the browser's session, which is alice's. "Stay signed
in" revokes the named client's sign-ins *made in alice's session*, so `deploy-bot`'s grant is not revoked
there. It ends with its detached session. This is a known limitation, recorded here rather than solved,
because solving it needs the logout endpoint to find sessions by the ID token's `sid`, which picoidp does
not put in ID tokens today.

### 4. `prompt=none` → `account_selection_required`

A client set to ask every time cannot get a silent code: the whole point of the setting is a person
confirming the account. Single-page applications that renew silently with `prompt=none` in an iframe
should use refresh tokens instead.

Rejected: letting `prompt=none` skip the choice. Then the switch would be defeated by any client that
asks silently first, which is the usual pattern.

### 5. Shown once per request, never after a sign-in of that request

- No session: `/login` runs first, and its completion replaces the session as today. The request then
  returns to `GET /oauth2/authorize` with a session the user *just* chose by typing their name, so asking
  "Continue as …?" would be absurd. The sign-in's own return target cannot carry a marker safely (it is
  a URL the user could replay). Instead the rule is: the choice is skipped when the session was
  authenticated less than 30 seconds ago, measured from the session's `auth_time`. A user who signed in
  that recently has chosen.
  - Rejected: a marker in the return target, such as `&chosen=1`. It is replayable, and an application
    could set it itself.
- After "Continue" or a detached sign-in, steps 5 onwards run from the POST or the ticket, so the choice
  is skipped by construction.

### 6. Wording

- Heading: "Choose an account"
- Line: "Continue as **Alice Smith** (alice)", with the avatar if there is one
- Buttons: "Continue" (primary) and "Use a different account"

No "Sign out" button: the page is about this one application, and leaving alice's session alone is the
point.

## Risks / Trade-offs

- **The 30-second rule is a heuristic.** A user who signed in at `/profile` and opens Harbor within 30
  seconds is not asked. That is harmless: they chose that account seconds ago.
- **Detached sessions pile up** if the switch is used a lot. Each one ends after the idle timeout and
  is purged by the existing periodic purge.
- **The second change in the series touching the authorize path.** It is ordered after
  `client-consent` so the authorize order is settled once.

## Migration Plan

Migration `00004_ask_every_time`: `ALTER TABLE clients ADD COLUMN ask_every_time INTEGER NOT NULL DEFAULT
0`, in all three dialects, with a down migration. No behaviour change on upgrade.
