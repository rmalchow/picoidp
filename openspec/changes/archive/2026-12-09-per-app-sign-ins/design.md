## Context

This is change S2 of the shaping proposal `docs/proposals/sign-in-redesign` (`changes.html`). It carries
the first half of the proposal's Goal bullet 4, §4's first bullet ("every sign-in is for one
application") and its sign-out bullets, the §6 row for existing sessions, and flows 1 (the box "a
sign-in for THIS app"), 10 (lifetime of a sign-in) and 11 (sign-out and RP-initiated logout) of its
`flows.html`. It builds on S1 (`2026-12-09-sign-in-requirement`, archived), whose effective requirement
per application it does not change. "Remember me" (S3) is the next change; this one leaves it a seam
and specifies nothing of it.

### What exists today, in the words of the code

- **One session per browser.** `auth.Session` (`backend/internal/auth/model.go`) is a row of `sessions`:
  `id`, `token_hash` (SHA-256 of the cookie value, `UNIQUE`), `user_id`, `auth_time`, `amr`, `factors`,
  `proved_at`, `last_seen_at`, `expires_at`, `ip`, `user_agent`. The cookie is `__Host-idp_session`
  (`web.go`, `cookieName`), a browser-session cookie (no `Max-Age`), SameSite=Lax.
- **One lookup for everything.** `handler.lookup` (`web.go`) reads the cookie, calls
  `auth.Service.Session(ctx, cookie)` and puts the result in `state.cur`. Every page handler, the profile
  gate (`handler.gate`), the self-service API (`me.go`), the authorization endpoint (`web/oidc.go`
  `authorize`, which passes `&st.cur.Session` to `oidc.Service.Authorize`), the step-up (`mfa.go`), the
  enrolment links and `/logout` read `st.cur`. Whatever the request is for, it gets the same session.
- **Signing in replaces the browser's session.** `auth.Service.completeLogin` deletes the session of the
  cookie the request carried (`prevCookie`) and creates a new row with a new token. When the user is the
  same, the `SessionRotated` hook (installed by `oidc.New`) moves that session's grants to the new id, so
  that the wiki's online refresh token survives the user signing in again for Grafana. A step-up
  (`auth/stepup.go`) does the same: new row, grants moved.
- **The admin app already has a session of its own, but anchored on the shared one.** The admin entry
  (`web/adminhost.go`) runs an authorization-code flow of the built-in client `idp-admin` against the base
  host; `oidc.Service.AdminSignIn` (`oidc/admin.go`) redeems the code into an *admin session*: a grant of
  `idp-admin` whose refresh-token-shaped value is the cookie `__Host-idp_admin` (SameSite=Strict, 1 h
  idle, 8 h maximum). Its validity also requires `auth.UseSession(g.SessionID)`: the browser's shared
  session must still be valid. `AdminSignOut` ends the admin grant **and** the shared session, and on one
  host also clears `__Host-idp_session`: signing out of the admin app signs the browser out of My profile
  and every application. (The current admin-ui spec, scenario "One-click sign-out", says "the idp
  session stays"; the admin-api spec and the code say it ends. This change settles it: see Decision 8.)
- **RP-initiated logout** (`web/oidc.go` `rpLogout`) asks "Also sign out of PicoIDP?": *Sign out* ends
  the shared session and every grant made in it; *Stay signed in* revokes only the named client's grants.
  `oidc.Service.LogoutHint` returns only the hint's audience; the hint's `sid` (the session id, set in
  every ID token by `token.go`) is not used.
- **My profile's "Sessions"** (`GET /api/me/sessions`, `security.ts`) lists the user's rows with browser,
  address and times; "End" deletes the row.

### The owner's decision

> without remember me, a sign-in is valid "only for one app ('profile' and 'admin' are two apps)"

and from the proposal's §4: "Another application never uses it: bob, signed in to My profile without
'Remember me', is asked to sign in when he opens the wiki." "'Sign out' in an application ends that
application's sign-in (and its grants) and lands on the sign-in page."

## Goals / Non-Goals

**Goals**: every session belongs to one application; each application (every client, the admin app, My
profile) uses only its own; sign-out ends one application's session and its grants; RP-initiated logout
ends the session its hint names; step-up, enrolment and "Confirm it's you" act on the session of the
application being used; existing sessions migrate without signing anybody out; audit events name the
application.

**Non-goals**: "Remember me", the remembered sign-in, `/login/resume`, the browser key (S3). Account
choice (S5), consent (S6). Rewording the sign-in pages (S4) beyond the sign-out confirmation, whose old
text ("This ends your session in this browser", "Also sign out of PicoIDP?") would be false after this
change. No new setting, no new table, no new endpoint, no new cookie.

## Decisions

### Decision 1: `sessions.app`: `profile`, or the client's object id

One new column, `app`, `NOT NULL`:

| Application | `app` value | Shown to people as |
|---|---|---|
| My profile | `profile` | "My profile" |
| the admin app | `00000000-0000-0000-0000-000000000002` (the reserved row of `idp-admin`, `directory.AdminClientID`) | "Administration" (the row's display name) |
| a client, e.g. `wiki` | the client's object id, e.g. `0193f2c4-…` | the client's display name, "Wiki" |

Three rows of a real browser after alice used My profile, the wiki and the admin app:

| id | token_hash | app | user | factors |
|---|---|---|---|---|
| `0193…a1` | `9f2c…` | `profile` | alice | `password totp` |
| `0193…b7` | `9f2c…` | `0193f2c4-…` (wiki) | alice | `password totp` |
| `0193…c3` | `9f2c…` | `00000000-…-0002` (admin app) | alice | `password totp` |

**Why the admin app is stored as its client id, not as the word `admin`.** The admin app is entered
through an authorization request of `idp-admin`, exactly like a client. Storing its object id makes the
rule uniform: the authorization endpoint looks up the browser's session for `c.ID`, whatever the client.
The word `admin` appears where people and the API read it: the audit detail and `GET /api/me/sessions`
render the reserved id as `admin` (Decision 13).

**Why the object id and not the `client_id` text (`wiki`).** The `client_id` (`Client.Slug`) cannot be
changed, but it can be reused: delete `wiki`, create a new client `wiki`, and sessions keyed by the text
would carry over to an application nobody signed in to. Object ids are never reused.

**Rejected: a nullable `client_id` column with a foreign key to `clients`** (`NULL` meaning My profile),
which would let the database delete a client's sessions on its own. `NULL`s are distinct in a `UNIQUE`
index on all three databases, so "at most one My profile session per browser" could not be a constraint.
**Rejected: a reserved `clients` row for My profile**, as the admin app has. It would be one more
directory object that every listing, search and ACL query has to leave out (they already special-case
`AdminClientID` in six places), for no gain over one text value.

Deleting a client ends its sessions in the deletion's transaction, the way its grants already go by
`ON DELETE CASCADE`: a new subscriber list `directory.Service.ClientRemoved` (the pattern of
`UserInactive`), to which `auth.New` subscribes `DELETE FROM sessions WHERE app = ?`. Until then a
session for a deleted client would be unusable anyway (the authorization endpoint refuses an unknown
client), but it would still show in My profile as an entry without a name.

### Decision 2: one cookie, the browser token, keyed together with `app`

The cookie stays `__Host-idp_session`, with the same attributes; only what its value means changes. It
is the **browser token**: 256 random bits, stored as `token_hash` on **each** of the browser's sessions.
`token_hash` loses its `UNIQUE`; `UNIQUE (token_hash, app)` takes its place and also serves the lookup.

```
cookie __Host-idp_session = T            (one per browser, ends with the browser)

GET /profile/security        → sessions WHERE token_hash = H(T) AND app = 'profile'
GET /oauth2/authorize?client_id=wiki…
                             → sessions WHERE token_hash = H(T) AND app = '<wiki's id>'
GET /api/me/sessions         → sessions WHERE user_id = alice;  this_browser = (token_hash = H(T))
```

`auth.Service.Session(ctx, cookie)` becomes `Session(ctx, cookie, app)`; `handler.lookup(w, r)` becomes
`lookup(w, r, app)`. `lookup` never clears the cookie (review L2): a value naming no valid session is
harmless (it opens nothing, and the CSRF token bound to it guards nothing of value), and the next sign-in
overwrites it. Clearing it would need to know that the value names nothing for *any* application, one
more query on a path that gains nothing. Only an explicit end (sign-out, "End", RP-initiated logout)
clears the cookie, and only when the browser then holds no valid session.

The sign-out forms' CSRF token (`csrfOK(r, st.cookie)`) stays derived from the cookie value, so it is
bound to the browser token and shared by every application's form in that browser. Because every
sign-in issues a new token (Decision 3), a sign-out form loaded before a sign-in in another tab is stale
afterwards and is refused as an expired form ("This form has expired"); reloading it works. That is the
same as today, when any sign-in replaced the session the token was bound to.

Rejected alternatives:

- **One cookie per application** (`__Host-idp_s_<client>`). A user of twenty applications carries twenty
  cookies on every request to the idp, the names reveal which applications this browser uses, and every
  sign-out has to find and clear the right one. The withdrawn changes `client-consent` and
  `client-ask-every-time` collected cookies this way and were dropped partly for it (proposal §7).
- **One sealed cookie holding a map `{app → session token}`** (sealed with the key encryption key, as the
  admin flow cookie is). It grows by about 80 bytes per application and hits the 4 KB a browser keeps at
  some forty applications; it must be rewritten on every sign-in and sign-out, and two tabs signing in at
  once overwrite each other's map. It buys nothing over a single token: whoever copies it holds every
  entry anyway.
- **A per-session token derived from the browser token** (`token_hash = H(T ‖ app)`). Keeps the old
  `UNIQUE`, but existing cookies would stop working (the stored hashes cannot be re-derived), and "this
  browser's sessions" would still need a second column.

**Trade-off, recorded.** The proposal's §4 says "a copied per-app cookie opens one application". With one
browser token, a copied cookie opens every application *that browser is signed in to*, as a copied
cookie opens everything today. Per-application sessions narrow what a **sign-in** is for (the user's
intent, the reach of a forgotten tab on a shared machine), not what a stolen cookie is worth; the cookie
stays HttpOnly, host-only and dies with the browser. The long-lived cookie, where theft matters most, is
S3's remembered sign-in, which is bound to a browser key.

### Decision 3: every sign-in and step-up issues a new browser token

`completeLogin` and the step-up generate a new token T′ and, in the same transaction, move the browser's
other sessions **of the same user** to it (`UPDATE sessions SET token_hash = H(T′) WHERE token_hash =
H(T) AND user_id = ?`), delete the browser's sessions of **any other user** (`DELETE … WHERE token_hash =
H(T) AND user_id <> ?`, nothing else revoked: their online grants die with them, their offline grants stay
as on any expiry), then set the cookie to T′. The old value names nothing afterwards. This keeps today's guarantee against session
fixation (a value planted in a browser before a sign-in is worthless after it), which the scenario
"Session rotated" already demands.

**Why other users' sessions end (review H1).** A shared PC: bob signed in to the wiki at 09:00 and walked
away without signing out. At 10:00 alice signs in to My profile in the same browser. Had bob's wiki session
moved to the new token, alice could open the wiki *as bob* without a form. So her sign-in ends it: alice
opening the wiki gets the sign-in page. One browser therefore holds the sessions of one user at a time.
What this does not cover: bob leaving his wiki session and nobody signing in after him; it lives until it
idles out (8 h) or the browser closes, as today's shared session did. S3's remembered sign-in and its ×
("Forget alice on this browser") come later; a user on a shared machine closes the browser.

Two tabs signing in to two applications at the same moment: tab A moves the rows to T₁, tab B, still
carrying T, finds no rows to move and starts T₂; the cookie set last wins and the other tab's new session
is orphaned (it idles out). Today the same race orphans one of two sessions. It needs two sign-ins
completed within the same instant in one browser, and costs one more sign-in; not worth a lock.

### Decision 4: a session keeps its id while the same user signs in again for the same application

Today a re-sign-in or step-up creates a new row and `SessionRotated` moves the grants to it. After this
change the row is **updated in place** when the browser already holds a **valid** session of the same
user for the same application. A session that is no longer valid (idled out, past its maximum age, its
user inactive, made without a password while passkeys may no longer sign in alone) is deleted and a new
row made (review L3): an ended session never becomes valid again, whatever signs in after it.

| Event in browser T for app wiki | Today | After this change |
|---|---|---|
| alice signs in again (`prompt=login`, `max_age`) | new row, grants moved | same row: new `auth_time`, `amr`, `factors`, `proved_at`, `expires_at`, `last_seen_at`; new token |
| alice steps up (`/login/mfa`) | new row, old `auth_time`, grants moved | same row: methods and factors added, `auth_time` kept; new token |
| alice "Confirm it's you" (`/login?enrol=proof`) | new row | same row, updated as a sign-in (below); new token |
| alice signs in for wiki after her wiki session idled out | new row | the ended row deleted, new row |
| bob signs in for wiki | alice's row deleted, new row | every row of alice in this browser deleted, new row for bob (Decision 3) |

**"Confirm it's you" is a sign-in, not a step-up** (review L5). The current Enrolment links requirement
already says its form starts a sign-in (first factor and one held factor) that then makes the session "as
a sign-in does", so it is the first row of the table: same id, `auth_time` the time of its last factor,
`amr` and `factors` those of this sign-in, `proved_at` set. Keeping the old `auth_time` with a union of
factors, as a step-up does, would understate a full re-authentication (an application's `max_age` would
see an older time than the user just proved) and would need the enrolment flow to know it is "only"
proving. The step-up stays the one path that keeps `auth_time`.

What it buys: the `sid` in the wiki's ID tokens (the session id) stays the same through step-ups and
re-sign-ins, so RP-initiated logout can find the session by `sid` (Decision 9) without a chain of
"replaced by" links; the grants need not be moved, and `SessionRotated` goes. A different user gets a
new id: the previous user's online grants for that application die with their session, as today.

Rejected: **keep replacing rows and also store `replaced_by`** so that an old `sid` can be followed. More
state and a loop to follow, for the same result.

### Decision 5: which application a request is for

One function in the web layer, `appOf(ctx, ret) (string, error)`, next to S1's `requirementOf` in
`web/policy.go`, and the same rules:

| Request | Application |
|---|---|
| `/oauth2/authorize?client_id=X…` | client X (the admin app for `idp-admin`), looked up after `Identify` |
| `/login…`, `/login/mfa`, `/login/code`, `/login/password-new`, `/login/enrol…`, `/signup…` | the application of the `return` target (without one, in a flow: the flow's `R`) |
| `/logout` | the application of the `return` target; **My profile without one**, never the flow's `R` |
| `/`, `/profile/…`, `/api/me/…` | My profile |
| `/admin/…`, `/api/…` (admin API) | none: these read only the admin session cookie (unchanged) |

The `return` target is read where the page's handler reads it: from the posted form on a POST, from the
query string otherwise. A POST to `/logout?return=<wiki's request>` whose form carries no `return` acts
on My profile, as its handler does; a query string cannot make the lookup pick another session than the
one the handler then ends.

Why `/logout` never falls back to the flow: alice is signed in to My profile; in another tab she has
started signing in to the wiki and stopped at the second-factor page, so the browser holds a flow
cookie whose `R` is the wiki's request. She chooses **Sign out** in My profile's menu, a bare
`/logout`. Were the flow consulted, the page would look up her session for the wiki (she has none),
find nothing, send her to `/login` and leave My profile signed in, without a word. The spec says
"My profile's without one"; the flow decides only what the sign-in pages show in their top bar, and
the menu's **Sign out** there carries that application's request as `return` explicitly (as do the
authorization endpoint's own pages and the RP-initiated logout page, which show a client's session).

The application of a return target: an authorization request naming a **known** client → that client;
naming `idp-admin` → the admin app; anything else, including an authorization request naming an unknown
client → My profile. The last case cannot arise from a real application (the authorization endpoint
refuses an unknown client before it ever redirects to `/login`); a crafted link gets the most modest
session there is.

`auth.Service` gets `App func(ctx, ret) (string, error)` set by the web layer beside S1's `Requirement`,
so that `completeLogin`, `finish` and the step-up know which row to write without parsing return targets
themselves. Unset (auth's own tests), everything is My profile.

`oidc.Service.Authorize(ctx, q, sess)` becomes `Authorize(ctx, q, sessionFor)`, where
`sessionFor(app string) (*auth.Session, error)` is the web layer's lookup bound to the request: the
endpoint identifies the client first (it already does, step 1) and only then asks for that client's
session. This keeps "which cookie" in the web layer and "which client" in oidc.

### Decision 6: the SSO consequence, on purpose

bob, no "Remember me" (it does not exist yet), one browser, one morning:

| Time | bob does | Browser holds | What he sees |
|---|---|---|---|
| 09:00 | opens `https://idp…/profile/` | nothing | sign-in page (no band); password; My profile |
| 09:05 | clicks "Wiki" in My apps → `/oauth2/authorize?client_id=wiki…` | session for My profile | **sign-in page with Wiki's band**; password (+ TOTP if he holds one); the wiki |
| 09:30 | wiki refreshes its tokens | sessions for My profile, wiki | nothing; online grant valid while wiki's session is |
| 10:00 | Grafana link in the wiki | sessions for My profile, wiki | sign-in page with Grafana's band |
| 11:00 | wiki's "Log out" → `/oauth2/logout?id_token_hint=…` | three sessions | "Sign out of Wiki?" → Sign out; My profile and Grafana stay |
| 12:00 | closes the browser | — | everything ends with the cookie |

Today he would have typed his password once at 09:00. After this change he types it three times. That is
the decision, not a regression: until S3, signing in to one application must not open another. The
admin app has always felt like this in part (its entry asks "Confirm it's you" when the last proof is
older than 5 minutes); now it asks for a full sign-in when the browser has no session for it, and that
fresh sign-in is its recent proof, so no second question follows.

**Rejected (owner, 2026-12-09): a browser-wide sign-in without "Remember me"**, i.e. keep today's
behaviour and only add "Remember me" for persistence. The owner wants a sign-in without it to serve one
application only, so that "I signed in to change my avatar" never means "and to everything else".

**Rejected: My profile and the admin app share a session** ("the idp's own apps"). The owner named them
as two apps. The admin app also has its stricter requirement (S1) and its own proof window; sharing would
give My profile a session that meets the admin requirement.

### Decision 7: My profile

The profile gate (`handler.gate`), every `/api/me/…` endpoint and `/` look up `app = 'profile'`. A
browser holding only a session for the wiki gets the sign-in page at `/profile/` and 401 at `/api/me`,
after which the app sends it to `/login?return=<path>` as today. Nothing else changes in My profile's
judgement (S1: the server's floor).

### Decision 8: the admin app keeps its admin session; only the anchor moves

The admin app is already per-application in one sense: its admin session is its own cookie, its own
lifetimes (1 h idle, 8 h), and the admin API never reads `__Host-idp_session`. That model stays as it is.
What changes is the session it hangs on: `AdminSignIn` redeems a code issued to **the browser's session
for the admin app** (because `Authorize` for `idp-admin` now uses only that one), so `g.SessionID` of
every admin grant is an admin-app session. Everything else follows without new code:

- `AdminSession` → `UseSession(g.SessionID)` keeps the admin app's session alive while the admin app is
  used, and only that one; My profile can idle out meanwhile.
- `AdminSignOut` ends the admin grant and `g.SessionID`, which is now the admin app's session only. It
  **stops clearing** `__Host-idp_session` on one host (that would end My profile and every client too).
- `POST /admin/logout` redirects to the admin entry (`/admin/login`) instead of rendering "You are signed
  out": the entry runs the authorization request, which finds no admin-app session and sends the browser
  to `/login` with that request as return target. That is the owner's "lands on the sign-in page", and on a
  separate admin host it is the only way to get there (the return target of `/login` must be a path of
  the base host; the entry builds the authorization request with its PKCE state).
- This settles today's contradiction between admin-ui ("the idp session stays") and admin-api ("a
  complete sign-out"): the admin app's session ends, My profile's stays.

carol, worked through: signed in to My profile at 08:00. 08:10, "Administration" in the user menu →
`/admin/` → `/admin/login` → `/oauth2/authorize?client_id=idp-admin…` → no admin-app session → `/login`
(no band: the built-in admin client shows none) → password + TOTP → session for the admin app, proved
08:10 → back to authorize → recent proof → code → admin session. 09:30, the admin session is still valid
(used every few minutes). 10:00, "Sign out" → admin session and admin-app session end → `/admin/login` →
sign-in page. My profile, in the other tab, keeps working.

Rejected: **turn the admin session into the admin app's session** (drop the grant, use the `sessions` row
directly). It would remove the SameSite=Strict cookie on the admin host and the separate-host layout's
whole entry, for a model that already works and is already per-application.

### Decision 9: sign-out and RP-initiated logout act on one session

**`/logout`** acts on the browser's session for the application of its `return` target (My profile
without one). `GET` asks "Sign out of My profile?" (or "Sign out of Wiki?"): the application's name, no
sentence, "Sign out" and "Cancel" (owner rule: the situation says it). `POST` ends that session, revokes
its grants, and redirects to `/login?return=<target>`. The sign-in pages' account menu links to
`/logout?return=<the page's target>`, so the menu on the wiki's sign-in pages signs out of the wiki. The
403 page ("You have no access to Wiki. If you are signed in with the wrong account, sign out and try
again.") links to `/logout?return=<the request>`: bob signs out of the wiki only and is back at the
wiki's sign-in page, where he can use the right account.

**RP-initiated logout** names a session:

| Request | Session named |
|---|---|
| `id_token_hint` (valid signature) | the browser's session for the hint's `aud` whose id is the hint's `sid` |
| no hint, `client_id=wiki` | the browser's session for wiki |
| neither | none |

When the browser holds the named session: "Sign out of Harbor?" with **Sign out** (the session and every
grant made in it end; redirect to the post-logout URI with `state`, or `/login`) and **Cancel** (nothing
ends; redirect to the post-logout URI with `state`, or `/profile/`). When it does not (a hint from another
browser, a session that already ended, another user signed in since): nothing ends, redirect to the
post-logout URI or `/login` without a form. The other applications' sessions are never touched.
`LogoutHint` returns the audience and the `sid`.

Thanks to Decision 4, a hint issued before a step-up still names the session. Thanks to the per-session
check, a leaked ID token of alice's cannot end bob's session in another browser.

**The confirmation stays; "Stay signed in" becomes "Cancel"** (settled here, review M3). The question
itself stays, as `rp-logout-asks` decided: without it any site could sign a user out of an application
with a crafted link (`/oauth2/logout?client_id=wiki`), and with a hint it would only take a leaked ID token.
"Stay signed in" meant "leave Harbor but stay signed in to the idp for the other applications". After this
change there is no "signed in to the idp" beyond Harbor's own session, so the only remaining choice is to
not sign out: Cancel ends nothing, and goes to Harbor's post-logout URI when one is given ("back to the
app", flow 11), else to `/profile/` as today. Rejected: keep "Stay signed in" as "revoke Harbor's tokens
but keep its session"; two buttons that both look like leaving, distinguished by a subtlety users cannot
see.

Rejected: **a request without hint and `client_id` signs the browser out of everything.** It would be a
browser-wide sign-out reachable by any site's link (behind one confirmation), the only place left with
browser-wide reach; with nothing named there is nothing of the request's to end.

**Ending on purpose revokes grants; running out does not.** One rule for every explicit end (sign-out,
RP-initiated logout's Sign out, "End" in My profile, admin sign-out): the session and every grant made in
it end, offline ones included. A session that idles out or reaches its maximum age ends its online
grants (they depend on it) and leaves its offline grants, as today. Today `/logout` and "End" left offline
grants alive while RP-initiated logout revoked them; with one application per session, signing out of the
wiki and keeping the wiki's offline refresh token would contradict "Sign out".

Limit, recorded (review L6): "the grants made in it" are those whose `session_id` is the ended session. An
offline grant of the same application made in an *earlier* session of that browser (before the browser
was closed, or before the session idled out and a new one was made) is anchored to that earlier id and
survives "Sign out"; it ends as offline grants do (30 days idle, 90 days, a credential change, "My
applications"). Revoking every grant of the user for the application on sign-out was rejected: it would
also sign out the same application on the user's other devices.

### Decision 10: step-up, enrolment and "Confirm it's you" act on the target's session

They already carry a return target; `appOf(ret)` names the session:

- `/login/mfa?return=<wiki's request>` steps up the browser's session for wiki, in place; without one it
  redirects to `/login` with the target (today it would step up whatever session the browser had). The
  passkey challenge stays bound to that session's id (`assertState.Session`), which no longer changes.
- `/login?enrol=password&return=/profile/security` shows "alice · Cancel" only when the browser holds a
  session for My profile, and only alice can complete it; a session for the wiki neither locks the flow
  nor is touched by it.
- The admin entry's "Confirm it's you" (`/login?enrol=proof&return=<idp-admin request>`) proves the
  admin-app session.

### Decision 11: credential changes end the browser's other applications too

`endOthers(tx, user, keep)` deletes every session of the user but `keep`, unchanged in code; what changes
is that "every other" now includes the same browser's sessions for other applications. alice removes a
passkey in My profile: her sessions on other devices end (as today), and so do her wiki and admin-app
sessions in this browser, and with the latter her admin session. Today the admin-api spec carves out "a
change in My profile keeps the admin sessions made from the idp session making it"; that carve-out goes,
because the admin session is no longer made from My profile's session.

Rejected: **keep the browser's other sessions on a credential change.** It would make the browser token
a privilege across applications ("whatever this browser holds survives"), the opposite of this change,
and needs the change to know which sessions share its browser. A credential change is rare; signing in
to the admin app once more after removing a passkey is the cost.

### Decision 12: My profile's "Sign-ins" list

There is no "Sign out everywhere" today; the list with "End" per entry is the whole surface. It becomes a
list of sessions per application:

```
Sign-ins
  My profile        Firefox 161 on Linux · 192.0.2.10 · …   [This browser]   [× End]
  Administration    Firefox 161 on Linux · 192.0.2.10 · …   [This browser]   [× End]
  Wiki              Firefox 161 on Linux · 192.0.2.10 · …   [This browser]   [× End]
  Wiki              Safari 19 on iOS     · 198.51.100.7 · …                  [× End]
```

`GET /api/me/sessions` entries gain `app` (`profile`, `admin`, or the client's `client_id`), `app_name`
(the display name) and `this_browser`; `current` stays (My profile's session of this browser). "End" is
the application's sign-out (Decision 9: grants included). Ending the current entry clears the cookie only
when nothing else of the browser remains; the app then goes to `/login` on its next 401, as today.

Rejected: **group by browser** ("Firefox on Linux: My profile, Administration, Wiki"). The user agent and
address are recorded per session, and sessions of one browser can differ in both (an address change
between two sign-ins); grouping would need the browser token, which must never leave the server. The
"This browser" mark is computed server-side from the request's token. Rejected: **a "Sign out
everywhere" button**: not asked for, and a credential change (or ending each entry) already does it.

### Decision 13: audit, limits, purge, throttle

- **Audit.** `signin.success` detail gains `app`: `profile`, `admin`, or the client's `client_id` (the
  readable id, as other client events use `client_id`), e.g. `{"amr":"pwd otp mfa","factors":"password
  totp","app":"wiki"}`. A step-up's event too. No new event for sign-out (there is none today).
- **Limits.** There is no cap on sessions per user today, and none is added: a browser holds at most one
  per application, and the purge removes ended ones. A user of ten applications on three devices has at
  most thirty rows.
- **Purge.** `PurgeExpired` deletes by `expires_at`/`last_seen_at` per row, unchanged; each session idles
  on its own clock. One visible consequence: an application's online grant (8 h at most) now dies when
  *that application's* session idles out, where My profile's activity used to keep the shared session
  alive.
- **Throttle.** Keyed on the account and the address, never on the session: unchanged. More sign-ins per
  user are successful ones, which the throttle does not count against anyone.

### Decision 14: migration `00005_per_app_sessions`, kept sessions, one rule

Is "the application that last used a session" knowable? Partly. `grants.updated_at` moves on every code
exchange and refresh, and for the admin app with every admin API request (the admin session's idle
window); `grants.session_id` says which session a grant was made in. My profile leaves no trace: its use
moves only `sessions.last_seen_at`, which every use moves. So the rule is:

> a session becomes the session for the client of the grant made in it with the latest `updated_at`
> (the admin app for `idp-admin`'s grants); a session that made no grant becomes My profile's.

Worked rows:

| Session | Grants made in it | Becomes |
|---|---|---|
| s1 | none | My profile |
| s2 | wiki (updated 09:10), grafana (09:40) | grafana |
| s3 | idp-admin (10:02), wiki (09:00) | the admin app |

The rule is safe whatever it picks: a session can only become narrower, never reach further; the worst
outcome is one more sign-in for My profile (s2's user, who also used My profile at 10:00, is asked to sign
in there once). Grants of other clients made in a migrated session (s2's wiki grant) keep depending on
it by id, as today, until they or it end; online ones last at most 8 h. Nothing is remembered: there is
nothing to remember before S3.

The file, per dialect (goose, `-- +goose Up` only, identical names):

- **sqlite** rebuilds the table, since the inline `UNIQUE` on `token_hash` is an automatic index SQLite
  cannot drop: `CREATE TABLE sessions_new (… app TEXT NOT NULL DEFAULT 'profile', …, UNIQUE (token_hash,
  app), CONSTRAINT sessions_user_id_fk …)`, `INSERT INTO sessions_new SELECT …, COALESCE((SELECT
  g.client_id FROM grants g WHERE g.session_id = sessions.id ORDER BY g.updated_at DESC, g.id DESC LIMIT
  1), 'profile') FROM sessions`, `DROP TABLE sessions`, `ALTER TABLE sessions_new RENAME TO sessions`,
  then `sessions_user` and `sessions_expiry` again. No table has a foreign key to `sessions`
  (`grants.session_id` deliberately has none), so the drop is safe with `foreign_keys(1)`, inside goose's
  transaction.
- **postgres**: `ADD COLUMN IF NOT EXISTS app TEXT NOT NULL DEFAULT 'profile'`; the same `UPDATE` with
  `g.client_id::text`; `DROP CONSTRAINT IF EXISTS sessions_token_hash_key`; `CREATE UNIQUE INDEX IF NOT
  EXISTS sessions_browser_app ON sessions (token_hash, app)`.
- **mysql** (MariaDB): `ADD COLUMN IF NOT EXISTS app VARCHAR(36) NOT NULL DEFAULT 'profile'`; the
  `UPDATE` (a scalar subquery with `LIMIT 1`, which MariaDB accepts outside `IN`); `DROP INDEX IF EXISTS
  token_hash` (MariaDB names an inline `UNIQUE` after its column); `CREATE UNIQUE INDEX IF NOT EXISTS
  sessions_browser_app ON sessions (token_hash, app)`. **Re-run safe** (`backend/migrations/README.md`):
  every DDL is `IF [NOT] EXISTS`, and the `UPDATE` reads only `grants`, which nothing writes before the
  migration completes (it runs before the listener opens), so a re-run from any point gives the same
  rows.

One consequence for up to 8 hours (review L4): a migrated session that served several applications keeps
the other applications' online grants (s2's wiki grant, now anchored to grafana's session) until they end,
so signing out of grafana there also ends the wiki's online grant, and RP-initiated logout from the wiki
with that grant's ID token names a session the browser holds only for grafana and therefore ends nothing.
Online grants last at most 8 h, so the edge disappears on its own.

The SQLite rebuild copies the table exactly, `CHECK (factors <> '')` and the foreign key included; only
`app` and the unique key differ.

The `DEFAULT 'profile'` stays on the column; Go always writes `app`. Existing cookies keep working: their
hash is the `token_hash` the row already has, now read together with its `app`.

### Decision 15: the seam for S3

Every way of finding "no session for this application" ends at the same place, `/login?return=<target>`:
the authorization endpoint's `SignIn` outcome, the profile gate, the profile app on a 401, the admin entry
(through the authorization endpoint), `/login/mfa` without a session, and every sign-out's landing. S3
puts "resume the remembered sign-in for this application" in front of that page (flow 1's box "or the
remembered one + its browser key", flow 14), and decides there whether a sign-out landing offers
"Continue as alice" instead of resuming silently. This change specifies none of it and adds nothing for
it beyond keeping that one entry point.

## Risks / Trade-offs

- **More password prompts.** Decision 6. Users who open several applications in one browser type their
  password once per application until S3 ships. The CHANGELOG says so plainly, and `docs/users/
  signing-in.md` explains why.
- **One cookie opens what the browser is signed in to** (Decision 2), as today.
- **Admin users re-sign in after a credential change in My profile** (Decision 11).
- **Migration picks one application per session** (Decision 14); the misjudged ones cost one sign-in.
- **Online grants idle with their own session** (Decision 13); an application left alone for 8 h needs a
  sign-in, which its online refresh token's own 8 h maximum already required.
- **Two concurrent sign-ins in one browser** can orphan one (Decision 3), as today.
- **A session left behind on a shared browser** lives until idle or browser close unless someone signs in
  after it (Decision 3).

## Migration Plan

1. Back up `data/` (the database).
2. Upgrade; `00005_per_app_sessions` runs at start before the listener opens.
3. Nobody is signed out. Each browser's existing session now serves one application (Decision 14); other
   applications ask for a sign-in on their next authorization request.
4. Rollback: restore the backup and run the previous image (migrations are up only).

## Open Questions

None for the owner. One point a reviewer may want to weigh:

- My profile's "Sign-ins" shows one entry per application and browser; with many applications the list
  grows. A collapse per application can follow if it proves long in practice.
