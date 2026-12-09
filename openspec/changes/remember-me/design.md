## Context

This is change S3 of the shaping proposal `docs/proposals/sign-in-redesign` (`changes.html`). It carries
the second half of the proposal's Goal bullet 4, §4's bullets on "Remember me", the browser key, the
resume, the × and upgrades, its rejected alternatives (DBSC, the bearer cookie, a browser-wide sign-in),
the entities "remembered sign-in", `/login/resume` and the script, and flows 2 (the "Remember me" box at
the end of a sign-in), 6 (step-up written to the remembered sign-in), 7 (enrolment, likewise), 10 (the
lifetime of a remembered sign-in), 11 (sign-out lands on the card, ×, "Forget this browser") and 14
(the resume) of its `flows.html`. It builds on S1 (`2026-12-09-sign-in-requirement`), S2
(`2026-12-09-per-app-sign-ins`) and S4 (`2026-12-09-sign-in-pages-situation`), all archived; the current
specs include them.

### What exists today, in the words of the code

- **Per-application sessions (S2).** `auth.Session` (`backend/internal/auth/model.go`) has `App`
  (`profile`, a client's object id, `directory.AdminClientID` for the admin app). The cookie
  `__Host-idp_session` holds the **browser token**; `sessions.token_hash` is its SHA-256, unique
  together with `app`. `auth.Service.Session(ctx, cookie, app)` finds the browser's session for an
  application. `completeLogin` (`service.go`) makes or updates in place the session for the return
  target's application, issues a new browser token, moves the browser's other sessions of the same user
  to it and deletes those of other users. `expires_at` is set to `now + IDP_SESSION_MAX_AGE` (default
  168 h) when a session is made; `alive` checks it and the 8 h idle window.
- **The seam S2 left (its Decision 15).** Every "no session for this application" ends at
  `/login?return=<target>`: the authorization endpoint's `SignIn` outcome (`web/oidc.go`), the profile
  gate (`handler.gate`), `/`, the profile app after a 401, `/login/mfa` without a session, and every
  sign-out's landing.
- **Scripts on the pages.** `web.go` has two CSPs: `csp` (no script) and `cspScripts` (`csp +
  "; script-src 'self'"`), the latter for the templates in `scripted`: `login`, `login-password`, `mfa`,
  `enrol-passkey`, `recovery`. Two static scripts, `static/passkey.js` (52 lines, WebAuthn) and
  `static/recovery.js` (24 lines, the copy button), embedded and served from `/static/` with
  `no-cache`. Neither has a JavaScript test; Go tests check that pages reference them and that they
  are served with a JavaScript content type (`enrol_test.go`, `mfa_test.go`).
- **The pending sign-in flow** (`auth/flow.go`) is the sealed cookie `__Host-idp_signin`: the name, the
  step, the return target, the user and its credential stamp once proved, the factor kinds so far.
- **Credential changes** go through `credentialChanged(tx, userID, keep)` (`service.go`), which ends the
  user's other sessions, offline grants and mail codes and queues the "sign-in settings changed" mail.
  Disabling a user calls `directory.Service.UserInactive` subscribers in the same transaction.
- **The purge** (`auth/purge.go` `PurgeExpired`) deletes ended sessions, mail codes, pending sign-ups and
  old statistics.

### The owner's decisions (2026-12-09)

"Remember me" on every sign-in, off by default; one remembered account per browser; 7 days sliding, no
maximum; bound to the browser by a non-extractable WebCrypto key ("otherwise the cookie becomes a bearer
token"); without JavaScript the password page; each application resumes once, silently; the card with an
always-present ×; "Sign out" lands on the sign-in page; My profile offers "Forget this browser";
upgrades are written to the remembered sign-in, a mail-fallback pass is not.

## Goals / Non-Goals

**Goals**: "Remember me" on every sign-in; one remembered sign-in per browser, 7 days sliding; usable
only by the browser holding its key; silent resume, one redirect per application; the card and its ×;
"Forget this browser"; upgrades carried along; credential changes, disabling and deletion end it;
audit, statistics, throttle, purge; the authorization endpoint's `prompt` and `max_age` keep their
meaning.

**Non-goals**: the account choice ("ask every time", `prompt=select_account`: S5), consent (S6). A
setting for the 7 days. Administrators listing remembered sign-ins. DBSC. Remembering more than one
account per browser.

## Decisions

### Decision 1: the remembered sign-in is a row of its own, not a session

New table `remembered_sign_ins`. alice's row after Saturday's sign-in:

| column | value |
|---|---|
| `id` | `0193f5a0-7c1e-7b55-9a2e-3d0c4b6f1a20` |
| `user_id` | alice's id |
| `amr` | `pwd otp mfa` |
| `factors` | `password totp` |
| `auth_time` | `2026-12-05T10:02:11Z` |
| `proved_at` | `2026-12-05T10:02:11Z` |
| `public_key` | 91 bytes: `30 59 30 13 06 07 2a 86 48 ce 3d 02 01 …` (SPKI, P-256) |
| `created_at` | `2026-12-05T10:02:11Z` |
| `last_used_at` | `2026-12-05T10:02:11Z` |
| `expires_at` | `2026-12-12T10:02:11Z` (created or last resumed + 7 days) |
| `ip`, `user_agent` | `192.0.2.10`, `Mozilla/5.0 (X11; Linux x86_64; rv:161.0) … Firefox/161.0` |

Why not a session row with `app = 'remembered'`: every query on `sessions` assumes a row *is* a
sign-in for an application (`Session(ctx, cookie, app)`, `Sessions` in My profile, `endOthers`, the
purge's idle rule, `grants.session_id`). A remembered sign-in has no idle timeout, no grants, no browser
token (it outlives the browser-session cookie) and a public key. Folding it in would put a special case
into each of those. A table of its own keeps `sessions` exactly what S2 made it.

Why `amr`, `proved_at` besides `factors` and `auth_time`: a resume must make a complete session, and a
session needs its methods (for the `amr` claim of ID tokens) and its proof time ("Confirm it's you" and
My profile's removals look at it).

**Constants, no settings**: 7 days (`RememberTTL`), challenge 2 minutes (`ChallengeTTL`), 5 open
challenges per remembered sign-in, 30 resume requests a minute per client address. Rejected:
`IDP_REMEMBER_DURATION`. The owner named 7 days; a setting needs a reason a reviewer would accept, and
"some deployment may want 30" is not one yet (AGENTS.md: compactness).

### Decision 2: the remembered cookie names it, sealed; it opens nothing

`__Host-idp_remember`: host-only, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`, `Max-Age=604800` (7
days), rewritten with a fresh `Max-Age` whenever the remembered sign-in is made or resumed, so cookie
and row expire together. The value is the remembered sign-in's id sealed with AES-256-GCM under a key
derived from the key encryption key for this purpose (the same `kek` sealing the flow cookie uses, its
own purpose label), so it names its key id as every sealed value does.

- **Why persistent**: it must survive the browser closing; that is the point. `SameSite=Lax` because the
  first request of a day is a top-level navigation from an application to `/oauth2/authorize`, which
  `Strict` would strip.
- **Why sealed, when the cookie opens nothing anyway**: the id is not a secret (the resume page prints
  it for the script), but a *forged* cookie would be a nuisance and a leak. With an unsealed id, anyone
  who learned alice's entry id could put it in their own browser's cookie, see "Continue as alice" (her
  display name and avatar), and press Continue to make the signature fail, which ends alice's
  remembered sign-in (Decision 5). Sealing makes the cookie unforgeable without the key encryption key.
- **Rejected: a random token stored as a hash**, as the session cookie is. It would protect against a
  stolen *database* making cookies; but a cookie made from a stolen database still cannot sign the
  challenge. Sealing gives the same unforgeability without one more column, and the cookie does not
  need to rotate, because it carries no authority.

**A cookie alone signs in nobody.** That sentence is the requirement that makes the whole design, and
the spec states it as such.

### Decision 3: the browser key and `remember.js`

One small static script, `backend/internal/web/static/remember.js`, embedded like `passkey.js`, served
at `/static/remember.js` with `no-cache`. Its whole job, in the browser:

```
on a page with the box (form field "remember"):
  can = window.crypto?.subtle && window.indexedDB && an IndexedDB open of "idp-remember" succeeds
  if can: enable the box, hide "This browser cannot remember you"
  when the box is ticked, or a form with it is submitted ticked:
    pair = IndexedDB "idp-remember" / store "keys" / key "browser"
    if none: pair = await crypto.subtle.generateKey({name: "ECDSA", namedCurve: "P-256"},
                                                    false /* not extractable */, ["sign"])
             store pair (CryptoKey objects are stored as they are; the private one stays opaque)
    spki = await crypto.subtle.exportKey("spki", pair.publicKey)   // the public half is always exportable
    form.remember_key = base64url(spki)                             // 91 bytes → 122 characters
  every form of the page that starts or completes a sign-in (the name form, the password form,
  the passkey sign-in form) carries remember and remember_key: the script copies them in

on the resume page (form data-resume, holding challenge and entry id as data attributes):
  pair = IndexedDB …/"browser"
  if none: submit without a signature                               // Decision 5: ends the entry
  sig = await crypto.subtle.sign({name: "ECDSA", hash: "SHA-256"}, pair.privateKey,
                                 UTF-8 bytes of challenge + ":" + entryId)
  form.signature = base64url(sig)                                   // 64 bytes: r ‖ s
  form.submit()
```

- **Non-extractable** (`extractable: false`): `exportKey` on the private key throws; IndexedDB stores
  it as an opaque handle. A script can *use* it, so the protection is against *copying*, not against
  code running in the page (threat model).
- **One key per browser**, not per remembered sign-in: whoever ticks the box next in that browser
  reuses it. Making a new key per sign-in buys nothing, since anyone using the browser can use every
  key it holds.
- **Signature format.** WebCrypto's ECDSA signature is the raw 64-byte `r ‖ s` form (IEEE P1363), not
  the ASN.1 DER form Go's `ecdsa.VerifyASN1` expects. The server splits the 64 bytes into two 32-byte
  big-endian integers and calls `ecdsa.Verify(pub, sha256(msg), r, s)`. A signature of any other length
  is refused. The message is the UTF-8 bytes of `challenge + ":" + entryId`, `challenge` being the
  43-character base64url string the page carries and `entryId` the canonical UUID text, the same
  construction as the reference design's (`RememberKey`), written afresh.
- **Public keys accepted**: only an SPKI that `x509.ParsePKIXPublicKey` parses to an
  `*ecdsa.PublicKey` on `elliptic.P256()` (which also rejects points off the curve). Anything else
  makes the sign-in complete *without* remembering, rather than fail: the user proved their factors.
- **No `fetch`.** The script only fills hidden fields and submits forms, so the CSP needs no
  `connect-src`; WebCrypto and IndexedDB are not governed by CSP at all.
- **Progressive enhancement.** The server renders the box `disabled`, described by "This browser cannot
  remember you"; the script enables it and hides the line. Without JavaScript the line is simply true.
- **Key lost** (site data cleared, a browser profile reset): the next tick of the box creates a new
  key; the old remembered sign-in, if its cookie survived, fails its next resume and ends (Decision 5).
  There is no key rotation otherwise: a key lives as long as the browser keeps it.

### Decision 4: where the box is, and how the choice travels

The box is on the pages where a first factor is given: `/login` (with the passkey sign-in),
`/login/password`, and `/login/password-new` (carl's first sign-in after a sign-in code, nina's after
her sign-up link, which lands there). The owner said "on every sign-in"; read as "whichever page ends
the sign-in, the user had a chance to tick it", this is the smallest set that reaches every sign-in:
the second-factor, code and enrolment pages come *after* one of these three and carry the choice on.
Showing the box on every page that can complete a sign-in (`/login/mfa`, `/login/code`, the enrolment
pages) was rejected: the same question five times in one sign-in, against the rule "one question per
page".

The pending flow gains two fields: `Remember bool` and `RememberKey []byte` (the SPKI, at most 91
bytes, so the flow cookie grows by about 130 characters, the same for every name, which keeps "same
answer for every name" intact). Each of the three pages posts `remember` and `remember_key`; the latest
post wins, so unticking on the password page undoes a tick on the name page. The pages show the box
ticked when the flow holds the choice.

Not on enrolment links (`/login?enrol=password|totp|passkey|second-factor|proof`): they act for a user
who is signed in, and "Change your password" is not the moment to decide about this browser. What they
add is written to an existing remembered sign-in anyway (Decision 10).

Completing a sign-in with the choice and a valid key, in the transaction that makes the session:

1. end the remembered sign-in the request's remembered cookie names, if any, **whoever's**;
2. insert a new row from the session just made: same user, `amr` and `factors` **without `mail`**,
   `auth_time`, `proved_at`, the key, `expires_at = now + 7 days`;
3. record `remember.create`; set the remembered cookie.

**Why `mail` is left out.** carl, holding no second factor, signs in for GitLab (requires one) with
"Remember me" and passes with "Email me a code instead" (S1's mail fallback): his GitLab session is
`password mail`, his remembered sign-in `password` (methods `pwd`). The owner: a mail-fallback pass "is
for that app only". Resuming into another application that requires a second factor then offers carl
the enrolment again, with the fallback where that application allows it. A recent mail code counted as
`mail` (`Recent mail code counts`) is the same kind and is left out the same way.

### Decision 5: the resume, and where the challenge lives

`GET /login/resume?return=<target>`:

- the remembered cookie names no valid remembered sign-in → clear it, redirect to `/login?return=…`;
- the browser already holds a valid session of the remembered user for the target's application →
  redirect to the target (nothing to resume; a resume would overwrite a stepped-up session with the
  remembered factor kinds);
- otherwise issue a challenge and render `resume.html`: the client band (as every page of the flow),
  the remembered account's card without its links, a form `data-resume` posting `challenge`, `return`
  and the empty `signature`, and inside `<noscript>` a "Continue" button submitting it as it is.

`POST /login/resume` (`challenge`, `signature`, `return`):

| Case | What happens |
|---|---|
| challenge unknown, expired, already used, of another remembered sign-in, or for another return target | nothing changes; 303 to `GET /login/resume` with the posted return target (a fresh challenge) |
| remembered sign-in no longer valid | 303 to `/login?return=…`, cookie cleared |
| valid challenge, signature verifies | the challenge is used up; the session for the target's application is made (Decision 9); the remembered sign-in slides; `remember.resume`; 303 to the target |
| valid challenge, signature missing or not verifying | the challenge is used up; the remembered sign-in **ends**, cookie cleared; `remember.forget` with `via: signature`; a pending sign-in flow is started for the remembered user's username and the target, waiting for the password; 303 to `/login/password` (the password page with the name as its chip) |

The challenge is used up by a conditional delete (`DELETE … WHERE challenge_hash = ? AND remembered_id
= ? AND return_hash = ? AND expires_at > now`, one row affected) **before** the signature is checked,
so two posts of the same challenge cannot both pass, whatever their signatures.

**Why a stale challenge does not end the remembered sign-in, but a bad signature does.** A stale
challenge is ordinary: a second tab, a back button, a page left open for three minutes. A bad signature
on a *fresh* challenge means this browser does not hold the key the remembered sign-in was made with:
the cookie was copied elsewhere, or the key was lost. Either way the remembered sign-in is no longer
usable here; ending it also stops a copied cookie from being tried again, and the audit event tells
the user (and the root administrator) that it happened.

**Why the password page with the name, not the sign-in page.** The browser knows who it was; making
alice type her name again after her key was lost adds nothing. Starting the flow for a known name is
safe here: the card already showed the name to whoever uses this browser.

**The challenge is stored server-side, in a table.** `remember_challenges`: `challenge_hash` (hex
SHA-256 of the 32 random bytes, primary key), `remembered_id` (foreign key, `ON DELETE CASCADE`),
`return_hash` (hex SHA-256 of the return target), `created_at`, `expires_at`. At most five per
remembered sign-in: issuing a sixth deletes the oldest. Rejected alternatives:

- **In memory**, as the throttle is. The statistics requirement already has several instances share one
  database ("add up across all instances"), and the migrations take a lock for replicas starting at
  once. A challenge issued by one instance and posted to another would always be stale, and the resume
  would loop on stale challenges behind a load balancer without sticky sessions.
- **Columns on the remembered row** (`challenge_hash`, `challenge_expires_at`): one open challenge per
  remembered sign-in. A browser restoring three tabs at start issues three challenges at once; each
  overwrites the previous, two posts are stale, those tabs ask again and overwrite each other again.
  It converges, but slowly and noisily.
- **Stateless**, the challenge sealed into the page (entry id, target, time, nonce) like the flow
  cookie. Single use is the property that stops a replayed signature, and single use needs state.

**Binding to the return target** is defence in depth: a signed pair captured for the wiki cannot be
redeemed for the admin app. The signed message does not contain the target; the challenge row does,
and the challenge is in the signed message.

**Without JavaScript** the "Continue" button posts no signature: the remembered sign-in ends and the
password page follows, which is what the owner accepted ("No JavaScript: the password page"). The
remembered sign-in could never have been used in that browser anyway. A script that failed to load
on a flaky network has the same effect; the user signs in once more.

### Decision 6: another user in the same browser

S2 (its Decision 3) ends the browser's sessions of every other user when somebody signs in: "one browser
holds the sessions of one user at a time". How does the remembered sign-in of another user fare? Three
options were weighed, with this shared-PC morning:

| Time | What happens |
|---|---|
| 09:00 | bob signs in to the wiki with "Remember me" on the office's shared PC, and leaves |
| 10:00 | alice signs in to My profile there, **without** "Remember me" |
| 10:05 | alice opens the wiki |

- **(a) Every sign-in of another user ends it.** At 10:00 bob's remembered sign-in ends; at 10:05 alice
  gets the wiki's sign-in page. Simple, and it protects bob from people after alice. But it breaks the
  proposal's account choice (§5, flow 5, S5): "Use another account without 'Remember me': the sign-in
  is for this application only, and alice stays remembered and offered next time". deploy-bot signing
  in once for Harbor would make alice lose her remembered sign-in. And it protects little: alice saw
  "Continue as bob" on the sign-in page at 10:00 and could have pressed it; bob's choice to be
  remembered on a shared PC exposed him to everybody before alice as much as after.
- **(b) Only a sign-in with "Remember me" replaces it; a resume never switches the browser's user by
  itself.** At 10:00 bob stays remembered (alice did not tick the box). At 10:05 the wiki has no
  session for alice; the browser carries bob's remembered cookie, **but it holds a valid session of
  another user (alice's for My profile)**, so the idp does **not** resume automatically: it shows the
  wiki's sign-in page with bob's card. alice signs in as herself (and may press × on bob's card). Had
  she pressed "Continue as bob", that explicit resume would make bob's session for the wiki and, by
  S2's rule, end alice's session for My profile.
- **(c) (b) without the suspension.** At 10:05 the idp resumes bob silently: alice lands in the wiki as
  bob, and S2's rule ends her own session for My profile. That is the confusion S2's rule was written to
  prevent ("alice could open the wiki *as bob* without a form").

**Chosen: (b).** It keeps the owner's "just one remembered account" and the account choice S5 builds
on, and it keeps S2's guarantee that nobody lands silently in another user's account. The cost is one
more condition on the automatic resume ("the browser holds no valid session of another user"), checked
from rows the authorization endpoint reads anyway. A sign-in **with** "Remember me" by anybody replaces
the browser's remembered sign-in, whoever's: one per browser.

### Decision 7: when the idp resumes by itself, and when it does not

**Automatic resume** replaces S2's seam where the browser holds no session for the application:

| Where | Today (S2) | With a usable remembered sign-in |
|---|---|---|
| `/oauth2/authorize` (every client, the admin app's entry) | `/login?return=<request>` | `/login/resume?return=<request>` |
| profile gate (`/profile/…`) | `/login?return=<path>` | `/login/resume?return=<path>` |
| `/` | `/login` | `/login/resume?return=/profile/` |

"Usable" means: the remembered cookie names a valid remembered sign-in, the browser holds no valid
session of another user (Decision 6), and the request does not force a sign-in (`prompt=login`;
`max_age` that the remembered authentication time already exceeds; a remembered sign-in made by a
passkey alone where the requirement accepts none: Decision 12). Checking these up front means a resume
never makes a session that the same request must immediately throw away.

**Never automatic:**

- **Sign-out landings** (`/logout`, RP-initiated logout, the admin app's sign-out, "End" in My
  profile) go to `/login?return=…`, where the card offers Continue and ×. Resuming there would undo the
  sign-out a second after it, and the owner wants the sign-in page there.
- **The profile app after a 401** stays at `/login?return=<path>`. A 401 from `/api/me` also means "the
  session is short of the server's requirement" (profile spec, scenario "Short of the setting"); if the
  app went to the resume instead, a remembered sign-in short of the same requirement would resume, the
  gate would accept the session, the API would answer 401 again, and the app would loop. With `/login`,
  the card is one click away and nothing loops.
- **`/login/mfa` without a session** and **the step-up's "Sign in again"**: the user asked to sign in.
- **`/login` itself never resumes.** It shows the card; Continue is the explicit resume.

### Decision 8: the card, the ×, and what "forget" ends

`login.html` gains, between the heading (theme heading and message, unchanged) and the name form, when
the remembered cookie names a valid remembered sign-in and the page is neither an enrolment link nor
`prompt=login`:

```html
<div class="remembered">
  <a class="who" href="/login/resume?return=%2Foauth2%2Fauthorize%3F…" aria-label="Continue as alice">
    <img src="/avatars/…" alt=""> or <span class="initial">A</span>
    <span class="name">Alice Smith</span> <span class="username">alice</span> ›
  </a>
  <form method="post" action="/login/forget">
    <input type="hidden" name="return" value="…"><input type="hidden" name="csrf" value="…">
    <button type="submit" class="icon" aria-label="Forget alice on this browser">×</button>
  </form>
</div>
```

The card reuses S4's `.who` card (the account card of the sign-up confirmation and the 403 page); the ×
is an icon with an accessible name, as S4's wording rule demands of every icon. No heading or sentence
is added. The name field below is "another account".

**Forget ends the user's sessions in this browser too.** `POST /login/forget` (and the same action from
My profile for this browser) ends the remembered sign-in **and every session of its user that this
browser holds**, revoking the grants made in them as every explicit end does (S2 Decision 9), clears the
remembered cookie and, when nothing remains, the session cookie, and redirects to `/login?return=…`. The
alternative, forgetting only the remembered row, leaves the sessions alice resumed this morning (wiki,
Grafana) open until the browser closes or they idle out (8 h). On a shared computer the × is the only
exit a user can see; "Forget alice on this browser" that leaves alice signed in to the wiki on that
browser would be a lie. Forgetting another browser's remembered sign-in from My profile ends only that
row: the idp cannot tell which sessions belong to that other browser (their browser token is not
linked to the remembered sign-in, by design).

**The forget form's token.** The CSRF rule protects "the form that acts on a session" with a token bound
to the browser token. After a browser restart there may be no browser token at all, but there is a
remembered cookie: the forget form's token is bound to the remembered cookie's value (the same HMAC
construction as `csrfToken`, its own label). A cross-site post is refused before that anyway.

### Decision 9: the session a resume makes

A resume makes the browser's session for the target's application through the same path as a completed
sign-in (`completeLogin`'s session write, factored out so that a resume can call it without a flow):
new browser token, the browser's other sessions of the same user moved to it, those of other users
ended, a valid session of the same user for that application kept by id (only reachable by an explicit
Continue, since `GET /login/resume` redirects away in that case). The new row carries the remembered
`amr`, `factors`, `auth_time` and `proved_at`.

**The maximum age is counted from the resume.** `expires_at = now + IDP_SESSION_MAX_AGE` is what the code
already does at creation; the Sessions requirement, however, says "when `IDP_SESSION_MAX_AGE` has passed
since authentication". alice's remembered authentication time is Saturday 10:02; on the Monday after
next a resumed session would be born dead (more than 168 h after its authentication time). The
requirement is reworded: for a session made by a resume, the maximum age runs from the resume. The
`auth_time` claim stays the remembered one; applications that care about age use `max_age` (Decision
12) or read `auth_time`.

The idle window (8 h) and everything else about the session is S2's. The resumed session is an ordinary
session from then on: it can be stepped up, signed out of, ended in My profile.

**Several tabs at once.** A browser restoring three tabs (wiki, Grafana, My profile) at start sends three
resumes at once. Each `GET` gets its own challenge (up to five open), each `POST` makes its own
application's session. All three issue a new browser token; with no session cookie yet, each starts its
own, and the cookie set last wins. The two other sessions are orphaned (they idle out), and their tabs'
next request finds no session and resumes once more, now moving the existing session along: two extra
silent redirects in the worst case. That is S2's documented two-tab race (its Decision 3), more likely
here; a lock across requests is not worth it.

### Decision 10: upgrades reach the remembered sign-in

In the transaction that completes a **step-up**, a **sign-in that adds a factor** (enrolment step,
enrolment link) or **"Confirm it's you"**, when the request carries a remembered cookie naming a valid
remembered sign-in **of the same user**:

```
factors   = remembered.factors ∪ (kinds the session gained) − {mail}
amr       = methods of that union, in the usual order (pwd otp hwk mail mfa, mail never)
proved_at = the session's proved_at
auth_time, expires_at: unchanged
```

alice, remembered with `password`, resumes into GitLab (requires a second factor), holds a TOTP secret
→ step-up asks her code → GitLab's session `password totp`, and the remembered sign-in becomes
`password totp`, `pwd otp mfa`. Opening crm (also strict) the next day resumes straight into a code.

What is **not** written back: a mail-fallback pass and a recent mail code counted as `mail` (Decision 4);
an ordinary sign-in without "Remember me" by the same user (it is not an upgrade, and its factors are
those of the session it makes); `auth_time` (a step-up keeps it too, S2 Decision 4; only a new
remembered sign-in moves it). A sign-in with "Remember me" ticked replaces the row anyway.

### Decision 11: what ends a remembered sign-in

| Event | Ends | How |
|---|---|---|
| 7 days without resume | that row | `expires_at`; the purge deletes it |
| user disabled, expired, awaiting approval | all of the user's | `UserInactive` subscriber, purge for expiry |
| user deleted | all of the user's | `ON DELETE CASCADE` |
| password set, factor added/replaced/removed, recovery codes issued (by the user) | all of the user's **but the one of the browser making the change** | `credentialChanged(tx, user, keep, keepRemembered)` |
| administrator deletes the password or removes second factors | all of the user's | same, keeping none |
| `passkey_first_factor` switched off | those whose factors are `passkey_alone` | judged on use, as sessions are; purged |
| × on the sign-in page, "Forget this browser" | this browser's (and the user's sessions here) | Decision 8 |
| "Forget" on another browser's entry in My profile | that row | Decision 13 |
| a resume whose signature fails | that row | Decision 5 |
| a sign-in with "Remember me" in that browser | the browser's previous row, whoever's | Decision 4 |

The credential-change rule mirrors sessions: "the session making the change stays". alice removes her
old passkey in My profile on her laptop: her phone's remembered sign-in ends, her laptop's stays (with
its factor kinds as they were, exactly as the laptop's session keeps its kinds). The point of ending
the others is the case "my laptop may be compromised, I change my password from my phone".

A remembered sign-in that ended never becomes valid again (re-enabling alice does not revive it).

### Decision 12: the authorization endpoint's `prompt` and `max_age`

- **`prompt=none`** ("check silently, show no page"): `login_required` whenever the browser holds no
  valid session for the client, remembered sign-in or not. A resume is a page with a script, and its
  fallback without a script is the password page; both are pages. Silent renewals in an iframe could
  not run it either: the pages forbid framing (`frame-ancestors 'none'`). An application doing a silent
  check at load gets `login_required`, then makes its normal redirect, which resumes silently: one round
  trip more, once per application per browser session. Rejected: resuming under `prompt=none` as a
  "page without interaction". The resume page renders and runs code; calling that "no UI" bends the
  protocol, and the no-script and bad-key cases would have to answer `login_required` *after* showing
  it.
- **`prompt=login`** ("make the user authenticate now"): no automatic resume, and the sign-in page
  without the card. Today the endpoint strips `prompt=login` from the return target (the sign-in
  satisfies it), so `/login` cannot tell a forced sign-in from any other. It now redirects to
  `/login?prompt=login&return=<request without prompt=login>`; the pending flow remembers the flag, and
  the flow's links back to `/login` (the chip) carry it, so going back does not bring the card in.
- **`max_age`**: judged against the session's authentication time, which for a resumed session is the
  remembered one. When the browser holds no session for the client, the endpoint compares the remembered
  authentication time with `max_age` *before* resuming; too old means a forced sign-in
  (`/login?prompt=login`), not a resume that `max_age` would reject on the next hop.
- **A passkey alone where the client refuses it** (S1 `refuse_passkey_alone`): a remembered sign-in made
  by a passkey alone is not resumed for that client; forced sign-in instead, as a session made that way
  is already sent to `/login` today.

What the idp guarantees: an honest browser is never handed a code on a remembered authentication older
than `max_age`, or after `prompt=login`, without a fresh factor. What it does not: alice could edit
`prompt=login` out of the URL and press Continue. That only lets alice be alice with an older
`auth_time`, which the ID token states truthfully; OpenID Connect already tells applications that use
`max_age` to check `auth_time`.

### Decision 13: My profile

`GET /api/me/remembered` lists the caller's remembered sign-ins:

```json
[{"id":"0193f5a0-…","created_at":"2026-12-05T10:02:11Z","last_used_at":"2026-12-07T08:01:40Z",
  "expires_at":"2026-12-14T08:01:40Z","ip":"192.0.2.10","user_agent":"Mozilla/5.0 … Firefox/161.0",
  "this_browser":true}]
```

`DELETE /api/me/remembered/{id}` ends one (another user's id ends nothing, as for sessions). Ending
**this browser's** is the × (Decision 8): the user's sessions in this browser end too, My profile's
included, so the app goes to the sign-in page right away.

Security › "Sign-ins" gets the remembered sign-ins above the per-application sessions:

```
Sign-ins
  Remembered   Firefox 161 on Linux · 192.0.2.10 · until 14 Dec   [This browser]   [Forget this browser]
  Remembered   Safari 19 on iOS     · 198.51.100.7 · until 10 Dec                  [Forget]
  My profile   Firefox 161 on Linux · …                           [This browser]   [End]
  Wiki         Firefox 161 on Linux · …                           [This browser]   [End]
```

Rejected: a separate section "Remembered browsers". One list of "where am I signed in" is what users
look for; the word "Remembered" in place of an application's name tells the rows apart.

### Decision 14: audit, statistics, throttle, purge, administrators

- **Audit**, each in the transaction that makes the change, actor the user (anonymous for a failed
  signature, where nobody proved who acts), target the user, detail without key, challenge or cookie:
  - `remember.create` `{"app":"wiki"}` (the application of the sign-in that made it; `"replaced":true`
    when it replaced the browser's previous one);
  - `remember.resume` `{"app":"grafana"}`;
  - `remember.forget` `{"via":"page"}` (the ×), `{"via":"profile"}` (My profile, either browser),
    `{"via":"signature"}` (a failed signature).
  Ending by credential change, disabling, deletion or expiry records nothing of its own, as for
  sessions; the events that caused it are recorded already.
- **Statistics**: a resume counts in the hourly counts as step `resume`, outcome `success` or
  `failure` (failed signature). It is not a completed sign-in: the admin app's card "successful
  sign-ins" keeps counting factors proved. The statistics view lists every counted step; the admin app
  needs a label "Resumed".
- **Throttle**: `GET` and `POST /login/resume` count per client address on a count of their own, 30 a
  minute, then 429 with `Retry-After`, like the first sign-in page's count. Guessing is pointless (one
  failed signature ends the remembered sign-in), so the count only bounds challenge rows and signature
  checks.
- **Purge**: `PurgeExpired` deletes remembered sign-ins past `expires_at`, those of inactive users, and
  challenges past `expires_at` (most are deleted when used).
- **Administrators** cannot list or end a user's remembered sign-ins one by one. They have no list of
  sessions either; disabling the user, deleting the password or removing the second factors ends all of
  them, and the user has My profile. Rejected: an admin listing. A new API and a new UI section for a
  need nobody has stated.

### Decision 15: scripts and the Content-Security-Policy

`remember.js` is a static file under `'self'`; no inline script, no hash or nonce, no new source.
`scripted` gains `password-new` and `resume` (`login` and `login-password` are in it already, for
passkeys). The authentication requirement "Page responses", which allowed scripts only on the pages
offering a passkey and the recovery codes page, now also names the pages carrying "Remember me" and the
resume page; every other page keeps the policy without scripts (the code page, the step-up without
passkeys, the notices). AGENTS.md's "JavaScript only for passkeys" becomes "JavaScript only for
passkeys, the recovery codes' copy button and the browser key of Remember me".

### Decision 16: migration `00006_remembered_sign_ins`

Two new tables, nothing changed in existing ones. Per dialect (goose, `-- +goose Up` only, identical
names), the types following the baseline's (`sessions`, `passkeys`):

- **sqlite**: `CREATE TABLE remembered_sign_ins (id TEXT PRIMARY KEY, user_id TEXT NOT NULL, amr TEXT
  NOT NULL, factors TEXT NOT NULL CHECK (factors <> ''), auth_time DATETIME NOT NULL, proved_at
  DATETIME, public_key BLOB NOT NULL, created_at DATETIME NOT NULL, last_used_at DATETIME NOT NULL,
  expires_at DATETIME NOT NULL, ip TEXT NOT NULL, user_agent TEXT NOT NULL, CONSTRAINT
  remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE)`,
  indexes `remembered_sign_ins_user (user_id)`, `remembered_sign_ins_expiry (expires_at)`;
  `CREATE TABLE remember_challenges (challenge_hash TEXT PRIMARY KEY, remembered_id TEXT NOT NULL,
  return_hash TEXT NOT NULL, created_at DATETIME NOT NULL, expires_at DATETIME NOT NULL, CONSTRAINT
  remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id)
  ON DELETE CASCADE)`, indexes on `remembered_id` and `expires_at`.
- **postgres**: the same with `UUID`, `TIMESTAMPTZ`, `BYTEA`, `CHAR(64)` for the hashes; `CREATE TABLE
  IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`.
- **mysql** (MariaDB): `CHAR(36)`, `DATETIME(6)`, `BLOB`, `VARCHAR(64)` for `amr`/`factors`,
  `VARCHAR(45)`/`VARCHAR(255)` for `ip`/`user_agent`, `CHAR(64)` hashes, `KEY`s inline, `ENGINE=InnoDB
  DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`; `CREATE TABLE IF NOT EXISTS` for both. **Re-run
  safe** (`backend/migrations/README.md`): MariaDB commits each DDL statement; with every statement `IF
  NOT EXISTS` and the indexes inside the `CREATE TABLE`, a re-run after a failure between the two
  statements creates the missing table and changes nothing else.

No data moves: nothing is remembered before this change. Nobody is signed out by the upgrade.

### Decision 17: testing the script

`passkey.js` and `recovery.js` have no JavaScript test; the repository has no test path for page
scripts (the Angular apps have vitest through `ng test`). `remember.js` gets one, because its output is a
contract with Go: the SPKI encoding, the message bytes, the `r ‖ s` signature.

- `frontend/scripts/remember.test.mjs`, run by `node --test` from `frontend/scripts/check.sh` (Node's
  built-in runner, no dependency). It loads `backend/internal/web/static/remember.js` into a `vm`
  context with a minimal `document` (forms with the data attributes), an in-memory `indexedDB` stub
  and Node's `crypto.webcrypto` as `crypto`, and checks: the box is enabled only with both APIs; ticking
  fills `remember_key` with a base64url SPKI that parses as P-256; the key is created once and reused;
  the private key is not extractable; the resume form gets a 64-byte signature that verifies over
  `challenge:id`; no key → submitted without a signature; the passkey form receives the choice.
- Go: a fixture made once with Node's WebCrypto (`testdata/remember/`: SPKI, challenge, id, signature)
  verified by the server's code, plus negative cases (DER signature, 63 bytes, P-384 key, a point off the
  curve, a signature over `challenge:otherid`).
- A manual check on the local stack in Firefox and Chromium (task 9.4), since the stub is not a browser.

## Threat model

What the remembered sign-in must withstand, and what it does not try to.

| Threat | Outcome | Why |
|---|---|---|
| **Remembered cookie copied to another machine** (backup, synced profile, malware that reads cookies but not IndexedDB handles, a support session) | worthless; the first try ends the remembered sign-in | the other browser has no key; the signature fails (Decision 5); `remember.forget` `via: signature` is audited |
| **Remembered cookie forged** | refused | sealed under the key encryption key (Decision 2) |
| **Database stolen** | no remembered sign-in usable | the table holds public keys only; challenges are stored as hashes; the cookie needs the key encryption key and still opens nothing without the browser key |
| **XSS in the idp's origin** (a script running on the base host, the profile app included) | the attacker can resume, and so get sessions, while the script runs | non-extractable stops copying the key, not using it. The defence is the CSP (no inline script, scripts only from `'self'`, no framing) on the sign-in pages and the profile app, the admin app on its own origin where `IDP_ADMIN_URL` is set, and Angular's escaping. The same XSS could ride the browser-session cookie today |
| **Local malware** on the user's machine | out of scope | it can drive the browser (and so the key), read the screen, log keystrokes. Mitigations: × / "Forget" from another device in My profile, a password change from another device (ends the others) |
| **A stolen challenge** (shoulder, log, proxy) | useless | it is signed by the key, bound to one remembered sign-in and one return target, valid 2 minutes, usable once; the page and the POST are on the idp's own TLS origin |
| **Replay of a signed pair** | refused, nothing ends | the challenge is used up before the signature is checked; a stale challenge restarts the resume (Decision 5) |
| **Key lost** (site data cleared, profile reset) | the remembered sign-in ends at its next resume; password page with the name | Decision 5; usually the cookie went with it and it is a plain sign-in |
| **Key rotation** | none needed | the private key never leaves the browser; a new tick of the box makes a new key if there is none |
| **Clock skew** | no effect | the browser's clock is not used: no time is signed; all times are the server's (instances share the database's notion of `now` within their own clock sync, as mail codes already require) |
| **Several tabs resuming at once** | each resumes; at worst two extra silent redirects | Decision 9 |
| **Remembered user disabled** | the remembered sign-in ends at once; not revived by re-enabling | `UserInactive`, Decision 11 |
| **Credentials changed** (compromise suspected) | the other browsers' remembered sign-ins end | Decision 11 |
| **Another person at a shared browser** | can press Continue | by alice's choice to be remembered there; the × exits completely (Decision 8); no silent switch while someone else is signed in (Decision 6) |
| **Login CSRF through a resume** (a site sending the browser to `/login/resume?return=X`) | the user is signed in as themselves to X, as an application's own authorization request would do | the return target rules keep X on the idp's origin; `POST /login/resume` refuses cross-origin posts |
| **Forced forget** (a site making the browser forget) | refused | cross-origin posts refused; the forget form carries a token bound to the remembered cookie |
| **Remembered sign-in kept alive forever** | possible, by design (no maximum) | owner's decision; credential changes, × and My profile end it; `auth_time` in tokens stays the original, and `max_age` forces a fresh factor |

## Risks / Trade-offs

- **No absolute maximum.** A browser used at least once a week stays remembered indefinitely, with a
  fixed old `auth_time`. Owner's decision; recorded in `docs/admin/security.md` with `max_age` as the
  application's lever.
- **The profile app's 401 lands on the card, not on a silent resume** (Decision 7): one click after My
  profile's session idles out mid-use. A silent path there risks a loop.
- **No JavaScript, no remembering** (owner accepted). A script that fails to load ends the remembered
  sign-in on the next resume.
- **Shared PCs.** A user who ticks "Remember me" on a shared PC is remembered there until 7 days of
  disuse, the ×, or a credential change. The box is off by default; the card makes the state visible
  to the next user, who can ×.
- **Two extra silent redirects** when several tabs resume at once (Decision 9).
- **One more script** on the sign-in pages, and the first JavaScript test (Decision 17).

## Migration Plan

1. Back up `data/` (the database).
2. Upgrade; `00006_remembered_sign_ins` runs at start before the listener opens. It creates two empty
   tables.
3. Nothing is remembered until a user ticks the box. Nobody is signed out.
4. Rollback: restore the backup and run the previous image (migrations are up only). Remembered cookies
   left in browsers are ignored by the old image (it does not know the name).

## Open Questions

None for the owner that block the change. Points a reviewer may want to weigh:

- Decision 6 (b) keeps another user's remembered sign-in through a sign-in without "Remember me". (a) is
  the stricter choice for shared PCs, at the cost of the account choice the proposal promises.
- Decision 8 makes × end the user's sessions in this browser as well, beyond "ends the remembered
  sign-in". It is the reading that makes × useful on a shared computer.
- Decision 4 places the box on the three first-factor pages and carries the choice, rather than on
  literally every page that can complete a sign-in.
