## Context

### The two layouts, and which one has a flow to lose

The idp serves its admin app in one of two **layouts**, chosen by the setting `IDP_ADMIN_URL`:

- **One host** (`IDP_ADMIN_URL` unset): the admin app is `<base URL>/admin/`, and it is reached with
  the idp session itself — the `__Host-idp_session` cookie the base host's sign-in sets. A signed-out
  request for `/admin/folders` is redirected by `adminGateOneHost` to the base host's
  `/login?return=/admin/folders`, the ordinary sign-in form; after it the browser goes straight back
  to `/admin/folders`. There is no intermediate state kept between two requests that could expire,
  only the sign-in form's own fields.
- **Separate admin host** (`IDP_ADMIN_URL=https://admin.idp.example.com`): the admin host never sees
  the idp session cookie (cookies are per host). It signs its users in the way any application signs
  in against an OpenID Connect provider: it is a client of the base host. The client is built in, its
  id is `idp-admin` (`oidc.AdminClientSlug`), and its only redirect URI is
  `https://admin.idp.example.com/login/callback` (`oidc.AdminCallback`). The result is the admin
  session cookie `__Host-idp_admin` (admin-api requirement "Admin session").

Only the second layout has a **flow** — a sign-in that spans several requests and keeps state between
them — so only it has the bug. Its routes are mounted by `mountAdminHost` in
`backend/internal/web/adminhost.go`.

### The admin sign-in flow today, request by request

With alice signed in nowhere, opening `https://admin.idp.example.com/admin/`:

```
1  GET  admin/admin/                    adminGate: no admin session
   303  /login?return=/admin/
2  GET  admin/login?return=/admin/      adminLogin
   Set-Cookie: __Host-idp_admin_flow_Q2xhcmFi=<sealed {s: state, v: verifier, r: "/admin/"}>; Max-Age=600
   303  https://idp.example.com/oauth2/authorize?client_id=idp-admin&state=Q2xhcmFiZWxs…&code_challenge=…
3  GET  base/oauth2/authorize?…         no idp session: 303 to the base host's /login form
4  POST base/login (+ /login/mfa, /login/email …)   idp session created
   303  base/oauth2/authorize?…         now with a session: a code is issued (valid 60 s, codeTTL)
   303  https://admin.idp.example.com/login/callback?code=…&state=Q2xhcmFiZWxs…&iss=https://idp.example.com
5  GET  admin/login/callback?…          adminCallback
```

Terms used above:

- **`state`** — 32 random bytes, base64url, 43 characters (`random32()`), chosen by the admin host in
  step 2 and echoed back unchanged by the base host in step 5. It ties the response to the browser
  that started the flow: the callback only accepts a `state` that it finds in that browser's cookie.
- **PKCE code verifier** — a second random value; only its SHA-256 (the `code_challenge`) goes to the
  base host. Redeeming the code needs the verifier, so a code alone is worth nothing to whoever
  intercepts it.
- **Sealed** — encrypted and authenticated with the server key for the purpose `idp/admin-flow`, with
  an expiry inside (`h.keys.Seal(adminFlowPurpose, f, adminFlowTTL)`). `h.keys.Open` refuses it after
  10 minutes even if a browser sent it.
- **`iss`** — the issuer (`https://idp.example.com`), added by the base host to every authorization
  response (RFC 9207) so that a client can tell which provider answered.
- **Flow cookie** — `__Host-idp_admin_flow_` plus the first 8 characters of `state`: one cookie per
  flow, so that two tabs signing in at the same time do not overwrite each other's (requirement
  scenario "Two tabs").

In step 5, `adminCallback` today checks, in this order: no `error` parameter, `state` at least 8
characters, `iss` equal to the issuer; the cookie for `state[:8]` present, `Open` succeeds, its
`state` equal to the response's (`subtle.ConstantTimeCompare`). Any failure renders the `notice`
template with 400, "Signing in to the administration failed.", and a "Try again" link to
`/login?return=/admin/`. Only then is the code redeemed (`oidc.Service.AdminSignIn` in
`backend/internal/oidc/admin.go`, which checks the code, its client, its redirect URI, the verifier
and that the idp session behind it is still alive), the admin cookie set, the flow cookie cleared,
and the browser sent to the return target.

### The owner's failure as a worked example

Step 2 happened at 09:07; step 4 was submitted at 10:44, after the email verification step
(email-verification change). At 09:17 the browser had dropped `__Host-idp_admin_flow_Q2xhcmFi`
(`Max-Age=600`). Step 5 found no cookie and answered 400. But by then the base host held a perfectly
good idp session for him, so the "Try again" link went 2 → 3 (session present: a code at once,
without a form) → 5 (cookie present) → `/admin/` in a fraction of a second. The error page asked him
to do by hand something the idp could do itself.

Every step-5 failure that comes from the flow cookie has the same remedy, because the cookie holds no
information the user produced: it holds two random values the admin host chose and a return path.

## Goals / Non-Goals

**Goals**

- An admin sign-in whose base-host part took longer than 10 minutes ends in the admin app, without
  an error page.
- A callback that cannot be matched to its flow never redeems its code — exactly as today.
- A browser that keeps no cookies does not loop between the admin host and the base host; it ends at
  the existing error page after one extra round trip.

**Non-Goals**

- A longer flow lifetime (Decision 4).
- Keeping the user's deep link across the restart (Decision 3).
- Restarting after any other failure: an `error` response, a wrong `iss`, or a code refused by
  `AdminSignIn` (Decision 5).
- Anything in the one-host layout (Context: it has no flow).
- The base host's own step lifetimes. In the owner's case the base host's part also held a
  second-factor step (the sealed `__Host-idp_mfa` cookie, `PendingTTL` = 5 minutes in
  `backend/internal/auth/pending.go`) and an email verification step (`VerifyTTL` = 30 minutes in
  `backend/internal/auth/verify.go`). Each of those starts when the previous step is submitted, not
  when the page is opened, so a form left open for hours is not affected by them; a user who idles
  *inside* one of those steps gets that step's own "start again" page on the base host, in both
  layouts. That is a different edge with a different remedy and stays out of this change.

## Decisions

### 1. Restart by redirecting to the admin host's own `/login`

When `adminCallback` finds the response well-formed (no `error`, `iss` is the issuer) but cannot find
a valid flow for it, it answers **`303 /login?restart=1`** and does nothing else: the code is not
looked at, no cookie is set or cleared, nothing is written to the database.

"Cannot find a valid flow" is the existing cookie check, unchanged, now with a different answer:

| what the callback sees | today | after |
|---|---|---|
| `error=access_denied&state=…&iss=<issuer>` | 400 error page | 400 error page |
| `iss` missing or another issuer | 400 error page | 400 error page |
| `state` missing or shorter than 8 characters | 400 error page | `303 /login?restart=1` |
| no cookie for `state[:8]` (expired, never set, blocked) | 400 error page | `303 /login?restart=1` |
| cookie present, `Open` fails (sealed with an old key, tampered, past its 10 minutes) | 400 error page | `303 /login?restart=1` |
| cookie present and readable, but its `state` differs | 400 error page | `303 /login?restart=1` |
| any of the four rows above, `state` ends in `.r` (Decision 2) | 400 error page | 400 error page |
| valid flow, `AdminSignIn` refuses the code | 400 error page | 400 error page |
| valid flow, code redeemed | 303 to the return target | unchanged |

`GET /login?restart=1` is `adminLogin` as today — a new random `state` and verifier, a new flow cookie,
303 to the base host's `/oauth2/authorize` — so in the owner's case the restart is:

```
5   GET  admin/login/callback?code=c1&state=Q2xhcmFi…&iss=…   no cookie
    303  /login?restart=1
2'  GET  admin/login?restart=1      Set-Cookie: __Host-idp_admin_flow_bmV3c3Rh=…   state=bmV3c3Rh….r
    303  base/oauth2/authorize?…&state=bmV3c3Rh….r
3'  GET  base/oauth2/authorize      idp session present (created at 10:44): code c2 at once
    303  admin/login/callback?code=c2&state=bmV3c3Rh….r&iss=…
5'  GET  admin/login/callback?…     cookie found, c2 redeemed, admin session set
    303  /admin/
```

The code `c1` is never redeemed; it is a grant row that expires 60 seconds after it was issued
(`codeTTL` in `backend/internal/oidc/oidc.go`), as any code a client never fetches.

**Why this is safe.** The restart answer depends on nothing in the response except `error`, `iss` and
the marker, and it does nothing an attacker could not already make a browser do: a link to
`https://admin.idp.example.com/login` starts the same flow today. The flow it starts signs the browser
in with *its own* idp session, through a fresh `state` and verifier only that browser's cookie
knows; the code an attacker put into a forged callback (a **login-CSRF** attempt: making the victim's
browser redeem the attacker's code, so the victim ends up working in the attacker's account) is
dropped unread, as today. In the example above, `c1` could have been anybody's code: it would have
been ignored the same way.

The `state`-mismatch row is the one case where a readable cookie is present. Restarting there is what
the owner's decision lists, and it is as harmless: the old flow's cookie stays until its own 10
minutes end (one cookie per flow, so it disturbs nothing), and the new flow gets its own.

Rejected:

- **Redirect to `/admin/` instead of `/login`.** `adminGate` would then redirect to `/login` itself, so
  it would work, but it carries no marker through (Decision 2), and it costs one more round trip.
- **Restart inside the callback (set a new flow cookie and redirect straight to `/oauth2/authorize`).**
  Saves one round trip, but duplicates `adminLogin` in `adminCallback`; one redirect to the existing
  route is shorter code and the round trip is invisible.
- **An automatic retry from the error page** (a `<meta http-equiv="refresh">` or a script). The pages'
  CSP forbids inline script, a meta refresh is still a loop when cookies are blocked, and the page
  would flash. A redirect is the plain way.

### 2. The one-shot marker lives in `state`

A browser that blocks cookies (or a privacy extension that strips `__Host-` cookies on redirects) never
returns the flow cookie, so every callback fails the cookie check. Without a marker, 5 → 2 → 3 → 5 → 2 …
would loop until the browser gives up with "too many redirects". The marker must therefore be carried
by something that survives *without* cookies and passes through the base host unchanged. The only such
value in the protocol is `state`: the base host's `/oauth2/authorize` returns it as it was sent (it
only bounds its length, 512 bytes, `MaxState` in `backend/internal/oidc/authorize.go`), and the
redirect URI is fixed, so no query parameter of our own can ride along.

So:

- `adminLogin` reads `restart` from its query. When it is `1`, the flow's `state` is
  `random32() + ".r"` — 45 characters; `.` is not in the base64url alphabet, so a normal `state`
  never ends in `.r`. The flow cookie is named by `state[:8]` as before, all random.
- `adminCallback`, on a flow-cookie failure, answers the error page when `state` ends in `.r`, and
  `303 /login?restart=1` otherwise.

The restarted flow is otherwise a normal flow: if its cookie *does* arrive, it signs in like any
other. The marker only decides what happens when the cookie is missing a second time.

With cookies blocked: 5 (unmarked, no cookie) → `303 /login?restart=1` → 2' (marked) → 3' → 5' (marked,
no cookie) → 400 error page. One extra round trip, then the page the user sees today.

Rejected:

- **A marker cookie** (e.g. `__Host-idp_admin_restart`, set on the restart, checked on the next
  failure). It cannot work in exactly the case it is for: a browser that blocks cookies blocks it too,
  and loops.
- **Putting the marker inside the sealed flow cookie.** Same problem: it is read only when the
  cookie arrives, and then no restart is needed.
- **Counting restarts on the server** (a table or an in-memory map keyed by client address). A new
  piece of state for one redirect, wrong behind shared addresses; the protocol already carries a
  value for it.
- **A random marker or a signed one.** The marker needs no secrecy: forging it on a callback only
  turns a would-be restart into the error page, and stripping it from a callback only turns the
  error page into one more restart, after which the base host's own echo of the marked `state` ends
  it. A fixed suffix is enough.

The `restart` parameter of `/login` is equally harmless when forged: a link to `/login?restart=1`
starts a normal flow whose only difference is that a missing cookie at its end shows the error page
instead of restarting — today's behaviour.

### 3. The restarted flow returns to `/admin/`

The return target (`f.Return`) is stored only in the flow cookie. In every row where the restart
happens, that cookie is gone (expired, never set), unreadable, or belongs to another flow, so the
original deep link cannot be recovered from it safely. `GET /login?restart=1` carries no `return`, and
`adminLogin` falls back to the existing default, `/admin/` (`adminDefault`).

In the owner's case nothing is lost: he had opened `/admin/`. Someone who followed a deep link such as
`/admin/objects/{id}/access` 90 minutes earlier lands on the Overview instead, signed in, and follows
the link again.

Rejected:

- **Carrying the return target in `state`** (e.g. `state = random + "." + base64(return)`). `state` is
  then partly attacker-chosen; the target would have to be re-validated with `safeReturnOr` (it would
  be, so no open redirect), but the `state` grows by up to 2 KB (the return limit is 2048 bytes, the
  base host's `state` limit 512 bytes, so long deep links would break the flow outright), and the
  whole thing exists for a convenience on a path that is already the exception.
- **Recovering the return target from the `Referer` header.** The owner's decision allows the original
  target "if it can be recovered safely". There is no safe source: the callback is reached by a
  redirect from the base host, so a `Referer` (if any) names the base host's page, not the deep link;
  and every page of the idp sends `Referrer-Policy: no-referrer` (`plain` in `adminhost.go`), so the
  admin host's own page never leaks it either.
- **Special-casing `return` on `GET /login?restart=1`** (ignoring it). The restart redirect never
  sends one, so the default applies without code; a hand-made `/login?restart=1&return=/admin/folders`
  is validated by `safeReturnOr` exactly like any other return target and is harmless. One fewer
  branch.
- **Reading the return target from an expired cookie.** The browser has deleted it (`Max-Age=600`)
  before the seal's own expiry matters; keeping it longer in the browser would mean a second,
  longer-lived cookie per flow (see Decision 4).

### 4. The 10-minute lifetime stays

`adminFlowTTL` stays 10 minutes, and the cookie table in `docs/admin/security.md` keeps its row.

Rejected:

- **A longer lifetime (an hour, a day).** It only moves the edge: the owner's tab was open 97 minutes;
  someone else's will be open overnight. And every abandoned flow leaves one cookie in the browser
  for that long — a user who opens and abandons the admin sign-in in many tabs sends all of them with
  every request to the admin host, growing the `Cookie` header towards the proxy's limit. The flow
  cookie exists for the seconds between steps 2 and 5; the restart makes its lifetime irrelevant to
  the user.

### 5. Only flow-cookie failures restart

- A response with **`error`** is the base host saying no: the user cancelled, is disabled, or does not
  meet the sign-in policy (`access_denied`). A restart would run into the same answer again. The
  owner's decision excludes it.
- A **wrong `iss`** means the response is not from this idp at all (a misconfigured proxy or a mix-up
  attempt). It is checked before the cookie, as today, and stays an error.
- A code **refused by `AdminSignIn`** (already used, expired, wrong verifier, the idp session ended
  since) arrives *with* a valid flow — nothing was lost on the admin host's side. Restarting could
  turn a revoked or ended session into a silent re-sign-in loop through the base host's form; the
  error page and its "Try again" link remain the answer.

- Rejected: **restarting only when the cookie is missing**, and keeping the error page for an
  unreadable cookie or a `state` mismatch. An unreadable cookie is the same situation one step
  later (a seal past its 10 minutes on a browser whose clock let the cookie live, or a seal under a
  key that was since replaced, see `docs/admin/keys-and-secrets.md`); a mismatch is a callback that
  belongs to no flow of this browser, which is precisely the forged-callback case the restart
  already treats safely. Splitting the rows would add a branch and leave users on an error page
  they can do nothing about.

### 6. The one-host layout needs nothing

The owner asked to apply the fix "equally to the same-host layout if it has an analogous flow". It has
none: `adminGateOneHost` sends a signed-out request to the base host's `/login?return=/admin/…`, and the
sign-in form keeps everything it needs in its own fields (the return target, and for an authorization
request the request itself). A sign-in page left open for hours submits and lands in the admin app
today. No spec or code change there.

## Risks / Trade-offs

- **[Nothing logged, audited or counted]** The restart writes no log line, no audit event and no
  statistics count, like today's callback failures. Secrets stay out of the log by construction: the
  callback's `code` and `state` are never logged, and the idp does not log request URLs. Statistics
  (the `statistics` capability) count base-host sign-in steps in `backend/internal/auth`; the
  restarted `/oauth2/authorize` reuses the existing idp session and runs no counted step, so the
  owner's sign-in is counted once, at 10:44. Rejected: an info log line "admin sign-in restarted" —
  it would fire on every slow sign-in and on every forged callback, and tells an operator nothing
  the browser does not already show; the blocked-cookie case still ends at the error page, which
  `docs/admin/troubleshooting.md` explains.
- **[Forged callbacks as a cookie flood]** Each forged unmarked callback makes the browser start one
  flow and so store one more flow cookie for 10 minutes. A plain link to `/login` does the same
  today, so this is no new capability; the restart answers at most once per base-host round trip.

- **[A loop through a second cause]** If the restarted flow's cookie is lost for a reason other than
  blocked cookies — e.g. the user again leaves the base host's sign-in form open for more than 10
  minutes during the restarted flow — the marked callback shows the error page. That cannot happen
  in practice when the idp session exists (step 3' needs no form), and when it does happen the user
  sees today's page. → Accepted.
- **[Restart reveals nothing]** The redirect is the same for every cookie failure, carries nothing
  from the response, and the error page for the marked case is the existing one. → No new oracle.
- **[An admin who signed out on the base host in between]** If the idp session ended between step 4
  and the restart, step 3' shows the base host's sign-in form again — the correct outcome, not a
  failure.
- **[Tests that expect 400 for a wrong state]** `TestAdminHost` ("A wrong state (same cookie prefix)
  sets nothing") expects 400; it changes to expect `303 /login?restart=1` with no admin cookie, and a
  marked wrong state keeps the 400.

## Migration Plan

None: no stored data, no setting. A flow started by the old binary and finished by the new one is an
ordinary unmarked flow; a flow started by the new binary with `restart=1` and finished by the old one
(a rollback mid-flow) is accepted by the old binary like any other, since the old callback only
compares `state` with its cookie.
