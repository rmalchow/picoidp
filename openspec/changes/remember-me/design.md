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
- **Credential changes** go through `endOthers(tx, userID, keep)` (`auth/signin.go`), called by every
  credential path (`finish`, the enrolment's `before` callbacks, `recovery.go`, `RemoveTOTP`,
  `RemovePasskey`, the administrator's removals); it ends the user's other sessions, offline grants and
  mail codes; the caller mails "sign-in settings changed". Disabling a user calls
  `directory.Service.UserInactive` subscribers in the same transaction; switching `passkey_first_factor`
  off calls `PasswordlessOff` subscribers. `auth.Requester` carries the client address and user agent to
  every flow step.
- **Cookies on completion**: the session cookie is set by `continueFlow` (`web/pages.go`), by the
  step-up's success (`web/mfa.go`) and on the recovery codes page after a first factor (`web/enrol.go`).
  The passkey sign-in continues its flow through `carried()` (`auth/flow.go`).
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
only by the browser holding its key; silent resume, once per application, decided by the sign-in page; the card and its ×;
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
| `expires_at` | `2026-12-12T10:02:11Z` (made or last resumed + 7 days) |
| `ip`, `user_agent` | `192.0.2.10`, `Mozilla/5.0 (X11; Linux x86_64; rv:161.0) … Firefox/161.0` |

Why not a session row with `app = 'remembered'`: every query on `sessions` assumes a row *is* a
sign-in for an application (`Session(ctx, cookie, app)`, `Sessions` in My profile, `endOthers`, the
purge's idle rule, `grants.session_id`). A remembered sign-in has no idle timeout, no grants, no browser
token (it outlives the browser-session cookie) and a public key. Folding it in would put a special case
into each of those. A table of its own keeps `sessions` exactly what S2 made it.

Why `amr` and `proved_at` besides `factors` and `auth_time`: a resume must make a complete session, and a
session needs its methods (for the `amr` claim of ID tokens). `proved_at` is the time the sign-in that
made the row proved its factor; nothing moves it afterwards (Decision 10). It is kept for the record
(My profile, the audit's reading of a row) but never copied into a session: a resumed session holds no
recent proof, so "Confirm it's you" and the removals in My profile always ask after a resume (review
L2). A sign-in that used a recovery code is remembered with the kind `recovery` it proved
(`password recovery`), which keeps counting as the second factor it was at that sign-in; the code
itself stays spent, and nothing else of the recovery codes is kept in the row (review I3).

**At most 20 per user.** Each browser holds at most one, but a user may be remembered in many. Making
the 21st ends the least recently used (`last_used_at`), in the same transaction. It bounds a table that
otherwise only the purge trims, and 20 browsers within 7 days is more than any real person uses.

**Constants, no settings**: 7 days (`RememberTTL`), challenge 2 minutes (`ChallengeTTL`), 5 open
challenges per remembered sign-in, 20 remembered sign-ins per user, 60 signature checks a minute per
client address. Rejected: `IDP_REMEMBER_DURATION`. The owner named 7 days; a setting needs a reason a
reviewer would accept, and "some deployment may want 30" is not one yet (AGENTS.md: compactness).

### Decision 2: the remembered cookie names it, sealed; it opens nothing

`__Host-idp_remember`: host-only, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`, `Max-Age=604800` (7
days). The value is the remembered sign-in's id sealed with AES-256-GCM under a key derived from the key
encryption key for this purpose (the same `kek` sealing the flow cookie uses, its own purpose label).
It is sealed **once**, when the row is made; every resume sends **the same value again** with a fresh
`Max-Age`, so cookie and row expire together and nothing derived from the value goes stale.

- **Why persistent**: it must survive the browser closing; that is the point. `SameSite=Lax` because the
  first request of a day is a top-level navigation from an application to `/oauth2/authorize` and on to
  `/login`, which `Strict` would strip.
- **Why sealed, when the cookie opens nothing anyway**: the id is not a secret (the resume page prints
  it for the script), but a *forged* cookie would be a nuisance and a leak. With an unsealed id, anyone
  who learned alice's entry id could put it in their own browser, see "Continue as alice" (her display
  name and avatar), and post a wrong signature, which ends alice's remembered sign-in (Decision 5).
- **Rejected: a random token stored as a hash**, as the session cookie is. It would protect against a
  stolen *database* making cookies; but a cookie made from a stolen database still cannot sign the
  challenge. Sealing gives the same unforgeability without one more column, and the cookie does not
  need to rotate, because it carries no authority.

**The card's form tokens** (Continue and ×, Decision 8) are an HMAC of the remembered sign-in's **id**
under a key derived from the key encryption key (own label per form), not of the cookie value. alice
opens the sign-in page in two tabs; the first resumes and renews the cookie; the × in the second tab
still works, because the id did not change. Binding to the browser token (as the sign-out form does)
was not possible: after a browser restart there may be no browser token at all.

**A cookie alone signs in nobody.** That sentence is the requirement that makes the whole design, and
the spec states it as such.

### Decision 3: the browser key and `remember.js`

One small static script, `backend/internal/web/static/remember.js`, embedded like `passkey.js`, served
at `/static/remember.js` with `no-cache`. Its whole job, in the browser:

```
window.idpRemember = { ready: Promise }        // passkey.js awaits it before posting (below)

on a page with the box (input[name=remember], rendered hidden):
  can = window.crypto?.subtle && window.indexedDB && an IndexedDB open of "idp-remember" succeeds
  if not can: leave the box hidden, resolve ready; done
  show the box
  if the box is ticked (the flow held the choice) or becomes ticked:
    ready = (async () => {
      pair = IndexedDB "idp-remember" / store "keys" / key "browser"
      if none: pair = await crypto.subtle.generateKey({name: "ECDSA", namedCurve: "P-256"},
                                                      false /* not extractable */, ["sign"])
               store pair (CryptoKey objects are stored as they are; the private one stays opaque)
      spki = await crypto.subtle.exportKey("spki", pair.publicKey)   // the public half is exportable
      put base64url(spki) (91 bytes → 122 characters) into remember_key of EVERY form of the page
      and the box's state into each form's "remember"
    })()
  a form submitted before ready settles waits for it (preventDefault, await, submit)

on the resume page (form data-resume: challenge, return, signature; data-id; data-manual after a stale
challenge):
  start = async () => {
    hide the "Continue" button
    pair = IndexedDB …/"browser"
    if none: signature = "nokey"; submit                 // Decision 5: ends the remembered sign-in
    sig = await crypto.subtle.sign({name: "ECDSA", hash: "SHA-256"}, pair.privateKey,
                                   new TextEncoder().encode(challenge + ":" + id.toLowerCase()))
    signature = base64url(sig)                           // 64 bytes: r ‖ s
    submit
  }
  data-manual ? run start when "Continue" is pressed : run start at once
```

- **Non-extractable** (`extractable: false`): `exportKey` on the private key throws; IndexedDB stores
  it as an opaque handle. A script can *use* it, so the protection is against *copying*, not against
  code running in the page (threat model).
- **One key per browser**, not per remembered sign-in: whoever ticks the box next in that browser
  reuses it. Making a new key per sign-in buys nothing, since anyone using the browser can use every
  key it holds. The script creates a key only on a page with the box, while it is ticked; never on the
  resume page, where a new key could only produce a wrong signature.
- **The key reaches every form** as soon as it is ready, because the form that completes the step may be
  another one than the box's: on `/login` the passkey sign-in is its own form. `passkey.js` gets one
  change: before it posts a passkey answer it awaits `window.idpRemember?.ready` (resolved at once on a
  page without the box or a browser without the APIs). The server keeps the flow's key when a ticked post
  arrives without one (Decision 4), so a race on a later page cannot lose a key posted earlier.
- **Signature format.** WebCrypto's ECDSA signature is the raw 64-byte `r ‖ s` form (IEEE P1363), not
  the ASN.1 DER form Go's `ecdsa.VerifyASN1` expects. The server splits the 64 bytes into two 32-byte
  big-endian integers and calls `ecdsa.Verify(pub, sha256(msg), r, s)`. A signature of any other length
  is refused. The message is the UTF-8 bytes of `challenge + ":" + id`, `challenge` being the
  43-character base64url string the page carries and `id` the UUID in its canonical **lowercase** text
  on both sides (Go's `uuid.UUID.String()` is lowercase; the script lowercases what it reads), the same
  construction as the reference design's (`RememberKey`), written afresh.
- **The visible "Continue"** (review M2): the resume page renders a real button posting the form. The
  script hides it when it starts; without JavaScript it is what the user presses (Decision 5, "no
  signature"). A `<noscript>` meta refresh was the other option; a button is honest about what happens
  and needs no special case in the CSP review.
- **No `fetch`.** The script only fills hidden fields and submits forms, so the CSP needs no
  `connect-src`; WebCrypto and IndexedDB are not governed by CSP at all.
- **No box without the APIs** (review L1). The server renders the box `hidden`; the script shows it. A
  browser that cannot hold a key sees no box and no sentence about one: "This browser cannot remember
  you" was dropped as a sentence explaining an absence, against S4's wording rule.
- **Key lost** (site data cleared, a browser profile reset): the next tick of the box creates a new
  key; the old remembered sign-in, if its cookie survived, posts `nokey` at its next resume and ends
  (Decision 5). There is no key rotation otherwise.
- **Bounded waits** (review M2). Opening IndexedDB races a 2-second timer: a store that never answers
  (blocked by another tab's upgrade, a broken profile) counts as no store, so no box and, on the
  resume page, the visible "Continue". A form submit is held only while the box is ticked and its key
  is still being got or made; `passkey.js` waits for `idpRemember.ready` 2 seconds at most. Nothing
  the script does can keep a sign-in from posting.
- **Two tabs making the key at once** (review L3). The pair is stored with `add`, not `put`: the tab
  that loses gets a `ConstraintError` and uses the pair the other tab stored, so one browser never
  posts two keys.

### Decision 4: where the box is, and how the choice travels

The box is on the pages where a first factor is given: `/login` (with the passkey sign-in),
`/login/password`, and `/login/password-new` (carl's first sign-in after a sign-in code, nina's after
her sign-up link, which lands there). The owner said "on every sign-in"; read as "whichever page ends
the sign-in, the user had a chance to tick it", this is the smallest set that reaches every sign-in:
the second-factor, code and enrolment pages come *after* one of these three and carry the choice on.
Showing the box on every page that can complete a sign-in (`/login/mfa`, `/login/code`, the enrolment
pages) was rejected: the same question five times in one sign-in, against "one question per page".

The pending flow gains `Remember bool` and `RememberKey []byte`. Each of the three pages posts `remember`
and `remember_key`, and so does the passkey sign-in (`PasskeyLogin`'s `carried()` copies both into the
flow it continues, as it copies the return target). Rules on a post:

| Post | Flow afterwards |
|---|---|
| `remember` unticked | `Remember = false`, key dropped |
| ticked, valid key | `Remember = true`, that key |
| ticked, no key (script not ready yet) | `Remember = true`, the key the flow already holds (none: none) |
| ticked, key not valid | as "ticked, no key" |

**A posted key is checked before it enters the flow cookie** (review L3): base64url decoding to at most
91 bytes (an uncompressed P-256 SPKI is exactly 91), parsed by `x509.ParsePKIXPublicKey` to an
`*ecdsa.PublicKey` whose curve is `elliptic.P256()` (which also rejects points off the curve). Anything
else is dropped, never sealed into the cookie: a 4 000-byte "key" cannot grow the flow cookie past the
browser's limit. The flow cookie grows by about 130 characters with a key, the same for every name,
which keeps "same answer for every name" intact. The curve is checked again when the row is written and
when a signature is verified.

Not on enrolment links (`/login?enrol=…`): they act for a user who is signed in, and "Change your
password" is not the moment to decide about this browser. What they add reaches an existing remembered
sign-in anyway (Decision 10).

Completing a sign-in with `Remember` and a key, in the transaction that makes the session:

1. end the remembered sign-in the request's remembered cookie names, if any, **whoever's**;
2. insert a new row from the session just made: same user, `amr` and `factors` **without `mail`**,
   `auth_time`, `proved_at`, the key, `expires_at = now + 7 days`;
3. end the user's least recently used rows beyond 20;
4. record `remember.create`; set the remembered cookie.

The remembered cookie reaches the response wherever a flow completes today: `continueFlow`
(`web/pages.go`), the step-up's success (`web/mfa.go`), and the recovery codes page after a first factor
(`web/enrol.go`); the auth layer returns the cookie value in its outcome beside the session cookie.

**Why `mail` is left out.** carl, holding no second factor, signs in for GitLab (requires one) with
"Remember me" and passes with "Email me a code instead" (S1's mail fallback): his GitLab session is
`password mail`, his remembered sign-in `password` (methods `pwd`). The owner: a mail-fallback pass "is
for that app only". A recent mail code counted as `mail` is the same kind and is left out the same way.

### Decision 5: the resume, and where the challenge lives

Three ways in, one way through:

| Entry | Started by | Conditions applied (Decision 7) |
|---|---|---|
| `GET /login?return=…` → 303 `GET /login/resume?return=…` | the page itself | all |
| `GET /login/resume?return=…` (also direct, or after a stale challenge) | a redirect | all; a failing one → `/login?…&noresume=1` |
| `POST /login/continue` (the card's Continue, token of Decision 2) | the user's press | all but "another user's session", "admin app", "count exhausted" |

Wherever a resume is *started*, three outcomes are decided before any challenge exists:

- the browser holds a valid session **of the remembered user for the target's application** → 303
  `/login/mfa?return=<target>`. The step-up forwards to the target when that session already meets the
  requirement and asks a factor otherwise. Never straight to the target: the target could be My profile
  with a session short of the floor, and "straight back" is how loops start (review H2).
- the remembered sign-in is valid but **not resumable** (its user's email is not verified, review M4),
  or the target is **My profile and its factor kinds do not meet the server's sign-in setting** → a
  pending sign-in flow for the username, 303 `/login/password` (the password page with the name as its
  chip; the code step follows for an unverified address as for any sign-in).
- the remembered sign-in, as a session for the target, **would force a sign-in** (the target request's
  `max_age` already exceeded by its `auth_time`; `passkey_alone` where the target refuses a passkey
  alone) → 303 `/login?prompt=login&return=<target>`.

Otherwise a challenge is issued and `resume.html` rendered: the client band (as every page of the
flow), the remembered account's card without its forms, and a form `data-resume` posting `challenge`,
`return` and an empty `signature`, with a visible "Continue" button.

`POST /login/resume` (`challenge`, `signature`, `return`) takes `return` under the return target rules
**first** (review L4): every `Location` it may send carries the accepted value or `/profile/`. Then the
throttle count (Decision 14). Then:

| Case | What happens |
|---|---|
| challenge unknown, expired, already used, of another remembered sign-in, or for another target | nothing changes; 303 `GET /login/resume?return=…&retry=1` (a fresh challenge on a page that waits for "Continue", review M8) |
| remembered sign-in no longer valid | 303 `/login?return=…&noresume=1`, cookie cleared |
| valid challenge, **no** `signature` field value (no JavaScript, the button pressed) | challenge used up; remembered sign-in **kept**, nothing recorded; flow for the username; 303 `/login/password` |
| valid challenge, `signature=nokey` or a signature that does not verify | challenge used up; remembered sign-in **ends**, cookie cleared; `remember.forget` `via: signature`; statistics `resume`/`failure`; flow for the username; 303 `/login/password` |
| valid challenge, signature verifies, a valid session of the remembered user for the target's app exists (another tab got there first) | challenge used up; that session **left unchanged**; 303 `/login/mfa?return=…` (review M9) |
| valid challenge, signature verifies | challenge used up; session made (Decision 9); remembered sign-in slides; cookie renewed with the same value; `remember.resume`; statistics `resume`/`success`; 303 to the target |

The challenge is used up by a conditional delete (`DELETE … WHERE challenge_hash = ? AND remembered_id
= ? AND return_hash = ? AND expires_at > now`, one row affected) **before** the signature is looked at,
so two posts of the same challenge cannot both pass, whatever their signatures.

**Three kinds of "no proof", three answers** (review a):

- *Stale challenge*: ordinary (a second tab, the back button, a page left open). Retry, nothing ends.
  After one automatic retry the page waits for the button, so two tabs can never bounce each other's
  challenges for ever.
- *No signature at all*: the script never ran (scripts off, blocked, failed to load). Nothing suggests
  the cookie is in the wrong browser; ending the remembered sign-in would punish a flaky network. The
  user signs in with the password this time, and the next resume may succeed.
- *`nokey` or a bad signature*: the script ran and this browser does not hold the key the remembered
  sign-in was made with. The cookie was copied elsewhere, or the key was lost. The remembered sign-in is
  unusable here; ending it also stops a copied cookie from being tried again, and the audit event tells
  the user and the root administrator. A copier who posts *no* signature instead gets only the password
  page for a name the card already showed.

**Why the password page with the name, not the sign-in page.** The browser knows who it was; making
alice type her name again after her key was lost adds nothing.

**The challenge is stored server-side, in a table.** `remember_challenges`: `challenge_hash` (hex
SHA-256 of the 32 random bytes, primary key), `remembered_id` (foreign key, `ON DELETE CASCADE`),
`return_hash` (hex SHA-256 of the accepted return target), `created_at`, `expires_at`. At most five per
remembered sign-in: issuing a sixth deletes the oldest. Rejected alternatives:

- **In memory**, as the throttle is. The statistics requirement already has several instances share one
  database ("add up across all instances"), and the migrations take a lock for replicas starting at
  once. A challenge issued by one instance and posted to another would always be stale behind a load
  balancer without sticky sessions.
- **Columns on the remembered row** (`challenge_hash`, `challenge_expires_at`): one open challenge per
  remembered sign-in. A browser restoring three tabs at start issues three challenges at once; each
  overwrites the previous, two posts are stale, those tabs ask again and overwrite each other again.
- **Stateless**, the challenge sealed into the page (entry id, target, time, nonce) like the flow
  cookie. Single use is the property that stops a replayed signature, and single use needs state.

**Binding to the return target** is defence in depth: a signed pair captured for the wiki cannot be
redeemed for My profile. The signed message does not contain the target; the challenge row does, and
the challenge is in the signed message.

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
- **(b) Only a sign-in with "Remember me" replaces it; nothing automatic switches the browser's user.**
  At 10:00 bob stays remembered. At 10:05 the wiki sends alice to `/login`; the browser carries bob's
  remembered cookie, **but it holds a valid session of another user (alice's for My profile)**, so the
  page does **not** resume: it shows the wiki's sign-in page with bob's card. alice signs in as herself
  (and may press × on bob's card). Had she pressed "Continue as bob", that explicit resume would make
  bob's session for the wiki and, by S2's rule, end alice's session for My profile.
- **(c) (b) without the suspension.** At 10:05 bob is resumed silently: alice lands in the wiki as bob,
  and S2's rule ends her own session for My profile. That is the confusion S2's rule was written to
  prevent.

**Chosen: (b).** It keeps the owner's "just one remembered account" and the account choice S5 builds
on, and it keeps S2's guarantee that nobody lands silently in another user's account. The condition is
enforced in **both** places that could start a resume without a press: `/login` and `GET /login/resume`
(review H1: a direct link to `/login/resume` must not bypass it). Only the card's Continue, a POST with
its token, is a deliberate choice that may switch the user. No flag is stored for it; the condition is
computed from the rows the page reads anyway (`BrowserUsers(cookie)`: the distinct users of the
browser's valid sessions).

### Decision 7: the sign-in page starts the resume, and only when nothing speaks against it

S2 left one seam: every "no session for this application" ends at `/login?return=<target>` (the
authorization endpoint, the profile gate, the profile app after a 401, the admin entry through the
authorization endpoint, `/login/mfa` without a session). Those all **stay as they are**. The decision
moves to the one page they share: `GET /login` redirects to `/login/resume` with its return target,
instead of rendering, when **every** condition holds:

| # | Condition | Why |
|---|---|---|
| 1 | a return target is present, and the URL carries neither `prompt=login`, nor `enrol` (an enrolment link, locked or not), nor `noresume=1` | a forced sign-in, an enrolment link and a sign-out landing want the page |
| 2 | the remembered cookie names a **resumable** remembered sign-in (valid, user's email verified) | M4 |
| 3 | the target's application is **not the admin app** | its entry asks "Confirm it's you" after any resume (the remembered proof is never recent, Decision 10), which is a full sign-in; a silent resume would only put "Confirm it's you" where the user expected the sign-in page, also right after the admin app's sign-out |
| 4 | the browser holds **no valid session of another user** | Decision 6 |
| 5 | the browser holds **no valid session for the target's application**, whoever's | a session that exists but falls short (the profile spec's "Short of the setting", a client's requirement) is the step-up's or the card's business; resuming over it would loop: profile app 401 → `/login` → resume → gate accepts → 401 → … |
| 6 | as a session for the target, the remembered sign-in would **not force a sign-in** (`max_age` in the target request against its `auth_time`; `passkey_alone` refused by the target's requirement) and, for **My profile**, its factor kinds **meet the server's sign-in setting** | a resume that the next hop throws away is a wasted redirect, and for My profile a loop |
| 7 | the client address's resume count is **not exhausted** | review M6: a 429 must not bounce between `/login` and `/login/resume` |

When a condition fails, the page renders as usual, with the card (unless condition 1 failed on
`prompt=login` or `enrol`, which show no card).

**`noresume=1`** is the sign-out marker. It is put on every landing that follows an explicit end:

- `/logout` (My profile's and every application's "Sign out", the 403 page's sign-out) → `/login?return=…&noresume=1`;
- RP-initiated logout without a post-logout URI, and "Nothing named" → `/login?noresume=1`;
- My profile after ending its own current session ("End" on "This browser"'s My profile entry), and
  after "Forget this browser" → the app goes to `/login?noresume=1`;
- `/login/forget` → `/login?return=…&noresume=1`;
- the pending flow's links back to `/login` (the chip) carry it, so going back from the password page
  never resumes behind the user's back;
- every fallback of `GET /login/resume` and `POST /login/resume` to `/login`.

The admin app's sign-out needs no marker: it lands on the admin entry, the authorization request, and
`/login` with the admin app's request, where condition 3 already holds the resume back. That avoids
threading a marker through a separate admin host and an authorization request.

**One limit, recorded** (review L6): an application whose own logout sends the browser to the idp's
`/oauth2/logout` *with* a post-logout URI, or not at all, and then straight back to
`/oauth2/authorize`, gets a silent resume for a remembered user; the application's sign-out then looks
ineffective. That is what "remembered" means; × (or "Forget this browser") is the real exit, and the
docs say so.

**Another account while a remembered user resumes silently.** bob wants the wiki in a browser where
alice is remembered and nobody is signed in: the wiki's `/login` resumes alice. bob signs out of the wiki
(card and name field, `noresume=1`) and signs in, or presses × first. The account choice (S5) is the
proper answer for applications where this is common.

### Decision 8: the card, the ×, and what "forget" ends

`login.html` gains, between the heading (theme heading and message, unchanged) and the name form, when
the remembered cookie names a valid remembered sign-in and the page is neither an enrolment link nor
`prompt=login`:

```html
<div class="remembered">
  <form method="post" action="/login/continue">
    <input type="hidden" name="return" value="…"><input type="hidden" name="csrf" value="…">
    <button type="submit" class="who" aria-label="Continue as alice">
      <img src="/avatars/…" alt=""> or <span class="initial">A</span>
      <span class="name">Alice Smith</span> <span class="username">alice</span> ›
    </button>
  </form>
  <form method="post" action="/login/forget">
    <input type="hidden" name="return" value="…"><input type="hidden" name="csrf" value="…">
    <button type="submit" class="icon" aria-label="Forget alice on this browser">×</button>
  </form>
</div>
```

The card reuses S4's `.who` card (the account card of the sign-up confirmation and the 403 page); the ×
is an icon with an accessible name, as S4's wording rule demands of every icon. No heading or sentence
is added. The name field below is "another account".

**Continue is a POST with a token** (review H1). A link (`GET /login/resume`) would let any site start a
resume in the user's browser; with Continue a POST, the only GET entry is the automatic one, which keeps
all conditions. Continue itself may bypass three of them (Decision 5) because it is the user's choice.

**Forget ends the user's sessions in this browser too.** `POST /login/forget` (and the same action from
My profile for this browser) ends the remembered sign-in **and every session of its user that this
browser holds**, revoking the grants made in them as every explicit end does (S2 Decision 9), clears the
remembered cookie and, when nothing remains, the session cookie, and redirects to
`/login?return=…&noresume=1`. The alternative, forgetting only the row, leaves the sessions alice resumed
this morning (wiki, Grafana) open until the browser closes or they idle out (8 h). On a shared computer
the × is the only exit a user can see; "Forget alice on this browser" that leaves alice signed in to the
wiki there would be a lie. Forgetting another browser's remembered sign-in from My profile ends only
that row: the idp cannot tell which sessions belong to that other browser (their browser token is not
linked to the remembered sign-in, by design).

### Decision 9: the session a resume makes

A resume makes the browser's session for the target's application through the same path as a completed
sign-in (`completeLogin`'s session write, factored out so that a resume can call it without a flow): new
browser token, the browser's other sessions of the same user moved to it, those of other users ended
(reachable only by an explicit Continue, Decision 6). A valid session of the remembered user for that
application is never overwritten (Decision 5); a session of another user for it ends, as a sign-in ends
it. The new session carries the remembered `amr`, `factors` and `auth_time`, and no `proved_at`
(Decision 10: recent proofs stay per application).

A resume is **not a sign-in** for audit and statistics (review M9): it records `remember.resume`, counts
as step `resume`, and records no `signin.success`. The admin app's "successful sign-ins" keep meaning
"somebody proved a factor".

**The maximum age is counted from the resume.** `expires_at = now + IDP_SESSION_MAX_AGE` is what the code
already does at creation; the Sessions requirement, however, says "since authentication". alice's
remembered authentication time is Saturday 10:02; a fortnight later a resumed session would be born dead
(more than 168 h after its authentication time). The requirement is reworded: for a session made by a
resume, the maximum age runs from the resume. The `auth_time` claim stays the remembered one;
applications that care about age use `max_age` (Decision 12) or read `auth_time`.

The idle window (8 h) and everything else about the session is S2's. The resumed session is an ordinary
session from then on: it can be stepped up, signed out of, ended in My profile.

**Several tabs at once.** A browser restoring three tabs (wiki, Grafana, My profile) at start sends three
resumes at once. Each `GET` gets its own challenge (up to five open), each `POST` makes its own
application's session. All three issue a new browser token; with no session cookie yet, each starts its
own, and the cookie set last wins. The two other sessions are orphaned (they idle out), and their tabs'
next request finds no session and resumes once more, now moving the existing session along: two extra
silent redirects in the worst case. That is S2's documented two-tab race (its Decision 3), more likely
here; a lock across requests is not worth it.

**A late resume and the remembered cookie** (review L6). A resume posted after its remembered sign-in
ended (another tab's ×, a credential change in another browser, the row's 7 days run out between the
page and the post) makes nothing and clears the remembered cookie: the cookie names a row that is gone.
It never clears a newer one: if another tab meanwhile made a new remembered sign-in, the browser sends
the new cookie with the late post, the challenge (bound to the old row) no longer matches, and the
post is only stale. So a late post can at worst clear a cookie that already named nothing.

### Decision 10: upgrades reach the remembered sign-in, proofs do not

In the transaction that completes a **step-up**, a **sign-in that adds a factor** (enrolment step,
enrolment link) or **"Confirm it's you"**, when the request's remembered cookie names a valid remembered
sign-in **of the same user**:

```
factors   = remembered.factors ∪ (kinds the session gained) − {mail}
amr       = methods of that union, in the usual order (pwd otp hwk mail mfa, mail never)
proved_at, auth_time, expires_at: unchanged
```

alice, remembered with `password`, resumes into GitLab (requires a second factor), holds a TOTP secret
→ step-up asks her code → GitLab's session `password totp`, and the remembered sign-in becomes
`password totp`, `pwd otp mfa`. Opening crm (also strict) the next day resumes straight into a code.

**Why `proved_at` stays** (review L5). A recent proof is what "Confirm it's you" for the admin app and
the removals in My profile rely on: "this person proved a factor *here*, within 5 minutes". Writing the
proof time back would carry a proof given for the admin app into a My profile session resumed a minute
later, letting it remove a passkey without being asked. Recent proofs stay per application.

What is **not** written back besides: a mail-fallback pass and a recent mail code counted as `mail`
(Decision 4); an ordinary sign-in without "Remember me" by the same user (not an upgrade); `auth_time`
(a step-up keeps it too, S2 Decision 4; only a new remembered sign-in moves it). A sign-in with "Remember
me" ticked replaces the row anyway.

The auth layer learns of the browser's remembered sign-in through a new field `Remembered` on
`auth.Requester` (the struct already carrying address and user agent to every flow step): the web layer
opens the remembered cookie once per request and passes the id. That one field reaches every path that
needs it, the upgrades here and the credential changes of Decision 11.

### Decision 11: what ends a remembered sign-in

| Event | Ends | How |
|---|---|---|
| 7 days without resume | that row | `expires_at`; the purge deletes it |
| user disabled, awaiting approval | all of the user's | `UserInactive` subscriber |
| user's expiry passes | all of the user's | judged on use (validity checks it as sessions do); the purge deletes them |
| user deleted | all of the user's | `ON DELETE CASCADE` |
| password set, factor added/replaced/removed, recovery codes issued (by the user) | all of the user's **but the one of the browser making the change** | `endOthers(tx, user, keep, keepRemembered)` |
| administrator deletes the password or removes second factors | all of the user's | `endOthers` keeping none |
| `passkey_first_factor` switched off | those whose factors are `passkey_alone` | `PasswordlessOff` subscriber, in the setting's transaction, as for sessions |
| × on the sign-in page, "Forget this browser" | this browser's (and the user's sessions here) | Decision 8 |
| "Forget" on another browser's entry in My profile | that row | Decision 13 |
| a resume posting `nokey` or a bad signature | that row | Decision 5 |
| a sign-in with "Remember me" in that browser | the browser's previous row, whoever's | Decision 4 |
| the user's 21st remembered sign-in | the least recently used | Decision 1 |
| the user's email becomes unverified | nothing ends; not resumable until verified | Decision 5 |

`endOthers` (`auth/signin.go`) is the one function every credential path already calls: `finish`, the
`before` callbacks of the enrolment, `recovery.go`, `RemoveTOTP` and `RemovePasskey`, the
administrator's removals. It gains the deletion of remembered rows and takes the row to keep from
`Requester.Remembered` when that row is the user's.

The credential-change rule mirrors sessions: "the session making the change stays". alice removes her
old passkey in My profile on her laptop: her phone's remembered sign-in ends, her laptop's stays (with
its factor kinds as they were, exactly as the laptop's session keeps its kinds). The point of ending
the others is the case "my laptop may be compromised, I change my password from my phone".

A remembered sign-in that ended never becomes valid again (re-enabling alice does not revive it).

### Decision 12: the authorization endpoint's `prompt` and `max_age`

- **No session for the client**: `/login?return=<request>`, as in S2. The sign-in page decides
  (Decision 7). The authorization endpoint never sends a browser to `/login/resume` itself.
- **`prompt=none`** ("check silently, show no page"): `login_required` whenever the browser holds no
  valid session for the client, remembered sign-in or not. A resume is a page with a script, and its
  fallback without a script is the password page; both are pages. Silent renewals in an iframe could
  not run it either: the pages forbid framing (`frame-ancestors 'none'`). An application doing a silent
  check at load gets `login_required`, then makes its normal redirect, which resumes silently. Rejected:
  resuming under `prompt=none` as a "page without interaction". The page renders and runs code; calling
  that "no UI" bends the protocol, and the no-script and bad-key cases would answer `login_required`
  only *after* showing it.
- **`prompt=login`** ("make the user authenticate now"): today the endpoint strips `prompt=login` from
  the return target (the sign-in satisfies it), so `/login` cannot tell a forced sign-in from any other.
  It now redirects to `/login?prompt=login&return=<request without prompt=login>`: no card, no resume.
  The pending flow remembers the flag, and the flow's links back to `/login` carry it with `noresume=1`.
  The same forced redirect serves `max_age` exceeded by an existing session and a passkey-alone session
  the client refuses.
- **`max_age` without a session for the client**: the request goes to `/login?return=<request>` with its
  `max_age` (only forced sign-ins strip it).
  **Its cost** (review L4): a fresh sign-in slower than `max_age` (a `max_age=60` and a user who takes two
  minutes with the code mail) returns to a request its own new session no longer meets, which then
  forces a second sign-in, with `prompt=login`, stripped of `max_age`. Applications with a short
  `max_age` see this; `max_age=0` is forced from the start and never pays it. Rejected: stripping
  `max_age` from every return target, which would let a resume through for any `max_age`. `/login` compares it with the remembered `auth_time`
  (condition 6): too old, no resume; the card's Continue then leads to `/login?prompt=login` (Decision
  5). A resumed session's `auth_time` is the remembered one, so a resume that passes is within
  `max_age`.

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
included, so the app goes to `/login?noresume=1` right away. Ending My profile's own current session
under "Sign-ins" also sends the app to `/login?noresume=1` (Decision 7); otherwise its next 401 would
land on `/login` and resume, undoing the "End".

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

- **Audit**, each in the transaction that makes the change, actor the user (anonymous after a signature
  failure, where nobody proved who acts), target the user, detail without key, challenge or cookie:
  - `remember.create` `{"app":"wiki"}` (the application of the sign-in that made it; `"replaced":true`
    when it replaced the browser's previous one);
  - `remember.resume` `{"app":"grafana"}`;
  - `remember.forget` `{"via":"page"}` (the ×), `{"via":"profile"}` (My profile, either browser),
    `{"via":"signature"}` (`nokey` or a bad signature).
  Ending by credential change, disabling, deletion, expiry, `passkey_first_factor`, the cap or
  replacement records nothing of its own, as for sessions; neither does a resume posted without a
  signature, which ends nothing.
- **Statistics**: a resume counts in the hourly counts as step `resume`, outcome `success` or `failure`
  (`nokey`, bad signature). It is not a completed sign-in. The statistics view lists every counted step;
  the admin app needs a label "Resumed".
- **Throttle** (review M6): only `POST /login/resume`, the request that checks a signature, is counted,
  per client address on a count of its own, 60 a minute, then 429 with `Retry-After`. That is generous on
  purpose: an office behind one NAT address restoring browsers at 09:00 must not hit it, and guessing is
  pointless (one bad signature ends the remembered sign-in). `GET /login/resume` issues challenges but is
  bounded by the five-per-row cap; it and `/login` read the count without adding to it and, while it is
  exhausted, do not start a resume: the card is shown instead of a 429 bouncing between pages.
- **Purge**: `PurgeExpired` deletes remembered sign-ins past `expires_at` or of inactive or expired
  users, and challenges past `expires_at` (most are deleted when used).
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
  indexes `remembered_sign_ins_user (user_id, last_used_at)` (the per-user listing and the cap) and
  `remembered_sign_ins_expiry (expires_at)`; `CREATE TABLE remember_challenges (challenge_hash TEXT
  PRIMARY KEY, remembered_id TEXT NOT NULL, return_hash TEXT NOT NULL, created_at DATETIME NOT NULL,
  expires_at DATETIME NOT NULL, CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY
  (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE)`, indexes on
  `(remembered_id, created_at)` (the five-per-row cap) and `expires_at`.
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
  context given a minimal `document` (forms with the data attributes), an in-memory `indexedDB` stub,
  Node's `crypto.webcrypto` as `crypto`, and Node's `TextEncoder`, `btoa` and `atob` (a `vm` context has
  none of a page's globals unless given), and checks: the box stays hidden without either API and is
  shown with both; ticking fills `remember_key` in every form with a base64url SPKI that
  `crypto.subtle.importKey` reads as P-256; a form submitted before the key is ready waits for it; one
  key created and reused; the private key is not extractable; `idpRemember.ready` settles; the resume
  form gets a 64-byte signature verifying over `challenge:id` with the id lowercased; without a key it
  posts `nokey` and creates none; `data-manual` waits for the button; the button is hidden when the
  script starts.
- Go: the cross-implementation fixture, made once with Node's WebCrypto (`testdata/remember/`: SPKI,
  challenge, id, signature) and verified by the server's code, plus negative cases (DER signature, 63
  bytes, P-384 key, a point off the curve, a signature over `challenge:otherid`, the id uppercased).
- A manual check on the local stack in Firefox and Chromium (task 9.4), since the stub is not a browser.

## Threat model

What the remembered sign-in must withstand, and what it does not try to.

| Threat | Outcome | Why |
|---|---|---|
| **Remembered cookie copied to another machine** (backup, synced profile, malware that reads cookies but not IndexedDB handles, a support session) | worthless; a scripted try ends the remembered sign-in, an unscripted one gets the password page | the other browser has no key: its script posts `nokey` (or a wrong signature), which ends the row and is audited `remember.forget` `via: signature`; posting no signature reveals only the name the card shows anyway (Decision 5) |
| **Remembered cookie forged** | refused | sealed under the key encryption key (Decision 2) |
| **Database stolen** | no remembered sign-in usable | the table holds public keys only; challenges are stored as hashes; the cookie needs the key encryption key and still opens nothing without the browser key |
| **XSS in the idp's origin** (a script running on the base host, the profile app included) | the attacker can resume, and so get sessions, while the script runs | non-extractable stops copying the key, not using it. The defence is the CSP (no inline script, scripts only from `'self'`, no framing) on the sign-in pages and the profile app, the admin app on its own origin where `IDP_ADMIN_URL` is set, and Angular's escaping. The same XSS could ride the browser-session cookie today |
| **Local malware** on the user's machine | out of scope | it can drive the browser (and so the key), read the screen, log keystrokes. Mitigations: "Forget" from another device in My profile, a password change from another device (ends the others) |
| **A stolen challenge** (shoulder, log, proxy) | useless | it is signed by the key, bound to one remembered sign-in and one return target, valid 2 minutes, usable once; the page and the POST are on the idp's own TLS origin |
| **Replay of a signed pair** | refused, nothing ends | the challenge is used up before the signature is looked at; a stale challenge restarts the resume once, then waits for a press (Decision 5) |
| **Key lost** (site data cleared, profile reset) | the remembered sign-in ends at its next resume (`nokey`); password page with the name | Decision 5; usually the cookie went with it and it is a plain sign-in |
| **Key rotation** | none needed | the private key never leaves the browser; a new tick of the box makes a new key if there is none |
| **Clock skew** | no effect | the browser's clock is not used: no time is signed; all times are the server's (instances share the database's notion of `now` within their own clock sync, as mail codes already require) |
| **Several tabs resuming at once** | each resumes; at worst two extra silent redirects; never a ping-pong | Decision 9; a second stale challenge waits for a press |
| **Remembered user disabled** | the remembered sign-in ends at once; not revived by re-enabling | `UserInactive`, Decision 11 |
| **Credentials changed** (compromise suspected) | the other browsers' remembered sign-ins end | Decision 11 |
| **Another person at a shared browser** | can press Continue | by alice's choice to be remembered there; the × exits completely (Decision 8); no automatic switch while someone else is signed in, not even through a direct link to `/login/resume` (Decision 6) |
| **Login CSRF through a resume** (a site sending the browser to `/login?return=X` or `/login/resume?return=X`) | at most, the user is signed in as themselves to X, as an application's own authorization request would do | the return target rules keep X on the idp's origin; all conditions hold on both GET entries; Continue and the signature post refuse cross-origin posts, Continue also needs its token |
| **Forced forget** (a site making the browser forget) | refused | cross-origin posts refused; the forget form carries a token bound to the remembered sign-in's id |
| **An application's sign-out followed by its own redirect to `/oauth2/authorize`** | silent resume for a remembered user | by design (Decision 7, "one limit"); × and "Forget this browser" are the exit |
| **Remembered sign-in kept alive forever** | possible, by design (no maximum) | owner's decision; credential changes, × and My profile end it; `auth_time` in tokens stays the original, and `max_age` forces a fresh factor |

## Risks / Trade-offs

- **No absolute maximum.** A browser used at least once a week stays remembered indefinitely, with a
  fixed old `auth_time`. Owner's decision; recorded in `docs/admin/security.md` with `max_age` as the
  application's lever.
- **No JavaScript, no remembering** (owner accepted): no box, and a resume leads to the password page.
- **Shared PCs.** A user who ticks "Remember me" on a shared PC is remembered there until 7 days of
  disuse, the ×, or a credential change. The box is off by default; the card makes the state visible
  to the next user, who can ×.
- **Another account in a remembered browser** needs a sign-out or × first where nobody is signed in
  (Decision 7); S5's account choice is the remedy for applications that need it.
- **Two extra silent redirects** when several tabs resume at once (Decision 9), and one redirect more
  per resume than an entry point deciding itself would cost (authorize → `/login` → `/login/resume`).
  The price of keeping S2's entry points untouched and every condition in one place.
- **One more script** on the sign-in pages, a small change to `passkey.js`, and the first JavaScript
  test (Decision 17).

## Migration Plan

1. Back up `data/` (the database).
2. Upgrade; `00006_remembered_sign_ins` runs at start before the listener opens. It creates two empty
   tables.
3. Nothing is remembered until a user ticks the box. Nobody is signed out.
4. Rollback: restore the backup and run the previous image (migrations are up only). Remembered cookies
   left in browsers are ignored by the old image (it does not know the name); a `noresume=1` on a URL
   is an unknown parameter it ignores.

## Open Questions

None for the owner that block the change. Points a reviewer may want to weigh:

- Decision 6 (b) keeps another user's remembered sign-in through a sign-in without "Remember me". (a) is
  the stricter choice for shared PCs, at the cost of the account choice the proposal promises.
- Decision 8 makes × end the user's sessions in this browser as well, beyond "ends the remembered
  sign-in". It is the reading that makes × useful on a shared computer.
- Decision 4 places the box on the three first-factor pages and carries the choice, rather than on
  literally every page that can complete a sign-in.
- Decision 7 condition 3 keeps the admin app out of the automatic resume, so the admin app's sign-out
  needs no marker; Continue still resumes it.
