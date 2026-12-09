## Why

Today a browser that signs in once is signed in to **everything**. The idp keeps one row in the
`sessions` table per browser (Go type `auth.Session`, `backend/internal/auth/model.go`), named by one
cookie, `__Host-idp_session` (`backend/internal/web/web.go`, `cookieName`). Every part of the idp finds
"the" session through that one cookie (`handler.lookup`, which fills `state.cur`):

- My profile (`/profile/…`, its API `/api/me/…`),
- every application's authorization request (`/oauth2/authorize?client_id=wiki…`), which issues a code
  without a form whenever that session meets the application's requirement,
- and the admin app, whose own admin session (`__Host-idp_admin`) is made from that same row.

So bob, who signed in to My profile to change his avatar, is silently signed in to the wiki, Grafana and
every other application that admits him, until the browser closes or he signs out of the idp, which
signs him out of all of them at once.

The owner wants the opposite default (shaping proposal `docs/proposals/sign-in-redesign`, §4 first
bullet and the sign-out bullets, §6 sessions row; carried here as change S2 of its `changes.html`):

> without remember me, a sign-in is valid "only for one app ('profile' and 'admin' are two apps)"

Staying signed in across applications becomes a deliberate choice, "Remember me", which the next change
(S3, `remember-me`) adds, bound to the browser by a WebCrypto key. This change does the first half: it
makes every sign-in belong to one application, and it makes "Sign out" in an application end only that
application's sign-in.

## What Changes

### Words used below

- **Application**: what a sign-in is for. One of: a **client** (an OIDC application registered in the
  directory, such as `wiki`, entered through `/oauth2/authorize?client_id=wiki…`), **the admin app**
  (entered through the built-in client `idp-admin`), or **My profile** (`/profile/`, `/api/me/`).
- **Session** (spec word) / **sign-in** (page word): one row of `sessions`. After this change every row
  is for exactly one application, and a browser holds at most one per application.
- **Grant**: what an application got from a session: the row in `grants` behind its authorization code,
  refresh tokens and, for the admin app, the admin session. Older spec text calls a grant "an
  application sign-in"; both words appear below.
- **Browser token**: the value of `__Host-idp_session`. Today it names one session; after this change it
  names the browser, and each of the browser's sessions is found by the token *and* its application.

### Every session is for one application

`sessions` gains a column `app`: `profile` for My profile, otherwise the object id of the client the
sign-in was for (the admin app's is the reserved id of `idp-admin`). Which application a sign-in is for
follows from where it returns to:

| Return target of `/login` | Application of the session it makes |
|---|---|
| `/oauth2/authorize?client_id=wiki&…` | the client `wiki` |
| `/oauth2/authorize?client_id=idp-admin&…` | the admin app |
| `/profile/security`, `/`, anything else | My profile |

The authorization endpoint uses only the browser's session for its client; My profile and its API use
only the session for My profile; the admin app only its own. A browser without a session for the
application is treated as signed out *there*, whatever else it holds, and goes to the sign-in page.

### One cookie, many sessions

The cookie keeps its name and its attributes (host-only, Secure, HttpOnly, SameSite=Lax, ending with
the browser). Its value becomes the browser token; each session stores the token's hash next to its
`app`, unique together. A browser signed in to My profile and the wiki has two rows with the same
`token_hash` and different `app`. Every sign-in and step-up issues a fresh token and moves the
browser's other sessions of the same user to it in the same transaction, so an old cookie value never
works again. Sessions of another user in that browser end: alice signing in on a shared PC where bob
left the wiki open does not inherit bob's wiki.

### A session keeps its id while the same user signs in again for the same application

Signing in again (after `max_age`, `prompt=login`), a step-up, and "Confirm it's you" update the
session in place instead of replacing it: same `id`, so the `sid` claim of the application's ID tokens
stays valid and its grants need not be moved. Another user signing in for that application in that
browser replaces the session.

### Sign-out ends one application's sign-in

- **"Sign out" in My profile** (`/logout`) ends the session for My profile and lands on `/login`. The
  wiki stays signed in.
- **`/logout?return=<target>`** acts on the target's application: the 403 page "You have no access to
  wiki … Sign out" now signs out of the wiki only, and comes back to the sign-in page for the wiki.
- **"Sign out" in the admin app** (`POST /admin/logout`) ends the admin session and the admin app's
  session, and lands on the sign-in page for the administration. My profile stays signed in. (Today it
  ends the shared session, My profile included.)
- **RP-initiated logout** (`/oauth2/logout?id_token_hint=…`) ends the session the hint's `sid` names,
  when this browser holds it, after the user confirms "Sign out of Harbor?" ("Sign out" or "Cancel";
  "Stay signed in" goes, since there is no idp-wide sign-in left to stay in). Without a hint, `client_id`
  names the browser's session for that client. A request naming nothing ends nothing.
- Ending a session on purpose (any of the above, or "End" in My profile) also revokes every grant made
  in it, offline ones included. A session that simply runs out (idle, maximum age) leaves its offline
  grants alone, as today.

### My profile lists sign-ins per application

Security › "Sign-ins" lists the user's sessions, each named by its application ("My profile",
"Administration", "Wiki"), with browser and system in words, those of this browser marked "This
browser". "End" on an entry signs out of that application there. `GET /api/me/sessions` gains `app`,
`app_name` and `this_browser`.

### Credential changes

A password set, a factor added or removed, or new recovery codes end **every other** session of the
user, now including the same browser's sessions for other applications (and so the admin session made
from the admin app's). Only the session making the change stays.

### Migration

Existing sessions are kept and become sessions for one application: the client of the grant made in
them that was used last (`grants.updated_at`), or My profile when they made no grant. Nothing is
remembered (there is nothing to remember yet: S3 adds that). Nobody is signed out by the upgrade; at
worst a browser is asked to sign in once more for the applications its old session is no longer for.

### Not in this change

- "Remember me", the remembered sign-in and `/login/resume` (S3). This change leaves one seam for it:
  every "no session for this application" ends at `/login?return=<target>`.
- Account choice (S5), consent (S6), page wording beyond the sign-out confirmation (S4).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: sign-in (the session for the return target's application), sessions (browser
  token, one session per application, stable id, client deletion, idle per session), root page,
  sign-out, sign-in events audited (the application in the detail), step-up, password set ends other
  sign-ins, enrolment links, page top bar; a new requirement "Session per application".
- `oidc`: sign-in for authorization (only the client's session counts), refresh tokens (online grants
  depend on their client's session; `sid` stable), RP-initiated logout (by `sid`, per application),
  built-in admin client needs a recent proof (the admin app's session), sign-in policy (one scenario
  that entered the admin app on a wiki sign-in).
- `profile`: profile app (the session for My profile; "Sign out"), self-service API, own sessions (per
  application), removal after a recent proof.
- `admin-api`: caller (wording), admin session (made from and ending with the admin app's session; no
  My profile exception), admin entry, admin sign-out (the admin app only, lands on the sign-in page).
- `platform`: host routing (scenario "One host": `/api/session` needs the admin session; an idp session
  alone is 401, as the admin-api Caller requirement says).
- `admin-ui`: admin app (entering needs a session for the admin app, not My profile's), admin app
  session handling ("Sign out" lands on the sign-in page, My profile stays).

No setting, no new cookie, no new endpoint. The `authentication` delta also modifies Cross-site request
forgery (the sign-out form's token is bound to the browser token).

## Impact

- Backend: `internal/auth` (`model.go` `Session.App`, `service.go` `completeLogin`/`Session`/`Logout`/
  `Sessions`/`EndSession`, `stepup.go`, `signin.go` `endOthers`, `enrol.go`, `purge.go`,
  `SessionRotated` removed), `internal/oidc` (`authorize.go`, `admin.go` `AdminSignOut`, `grants.go`,
  `token.go` `LogoutHint` returning `sid`, `oidc.go` hooks), `internal/web` (`web.go` `lookup`/`gate`,
  `policy.go` `appOf`, `pages.go` logout, `oidc.go` authorize and RP logout, `adminhost.go` sign-out,
  `me.go` sessions, `mfa.go`, `enrol.go`, templates `logout.html`), `internal/directory` (a hook when a
  client is removed). Migration `00005_per_app_sessions.sql` in sqlite, postgres, mysql.
- Frontend: profile `security.ts`, `me-api.ts` (the "Sign-ins" list); the admin app needs no change
  (its menu already posts to `/admin/logout`).
- Docs: `docs/users/signing-in.md`, `admin-app.md`, `applications.md`, `audit-log.md`,
  `caveats-and-faq.md`; `docs/admin/security.md`; CHANGELOG.
- Users notice: an application they have not signed in to in this browser asks them to sign in, even
  though My profile is open. This is the intended change; S3's "Remember me" is the way to stay signed
  in everywhere.
