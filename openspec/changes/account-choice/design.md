## Context

This is change S5 of the shaping proposal `docs/proposals/sign-in-redesign` (`changes.html`). It
carries §5's first half ("Account choice"), flow 5 of `flows.html` (`flows/choice.dot`) and the
wireframe "Account choice (ask every time)" of `pages.html`. It builds on S1
(`2026-12-09-sign-in-requirement`), S2 (`2026-12-09-per-app-sign-ins`), S4
(`2026-12-09-sign-in-pages-situation`) and S3 (`2026-12-09-remember-me`), all archived; the current
specs include them. It replaces the withdrawn change `client-ask-every-time` (in git history before
commit `008d3d7`), whose reviewed decisions are reused where they still apply and named below.

### What exists today, in the words of the code

- **Per-application sessions (S2).** A browser carries one cookie, `__Host-idp_session`, holding the
  *browser token*. Each of its sessions is a row of `sessions` for one application (`app`: a client's
  object id, the admin client's id, or `profile`). `auth.Service.Session(ctx, cookie, app)` finds the
  browser's session for an application. Completing a sign-in for an application ends the browser's
  sessions **of other users** (S2's "other-user rule": one person per browser at a time) and keeps
  the same user's sessions for other applications.
- **The remembered sign-in (S3).** At most one per browser, a row of `remembered_sign_ins`, named by
  the sealed cookie `__Host-idp_remember`. It signs in nobody by itself; it is *resumed* into a
  session for one application after the page's script `static/remember.js` signs a challenge with
  the browser's non-extractable WebCrypto key.
- **The sign-in page decides about resuming (S3 Decision 7).** Every "no session for this
  application" ends at `/login?return=<target>`. `loginForm` in `backend/internal/web/pages.go`
  calls `auth.Service.DecideResume(…, explicit=false)` (`backend/internal/auth/remember.go`); when
  every condition holds (no `prompt=login`, no `noresume=1`, not the admin app, no other user's
  session, no session for the target's application, …) it redirects to `/login/resume`, which
  resumes silently. Otherwise it renders `templates/login.html` with the **card**: a button posting
  to `/login/continue` ("Continue as alice", a token bound to the remembered row's id) and the **×**
  posting to `/login/forget` ("Forget alice on this browser"). `continueAs` in
  `backend/internal/web/resume.go` calls `DecideResume(…, explicit=true)`, which skips the
  conditions about another user's session, the admin app and the throttle, and goes to the step-up
  page (`/login/mfa`) when the browser already holds the remembered user's session for the target's
  application; that page redirects straight to the target when the session meets its requirement.
- **The authorization endpoint.** `oidc.Service.Authorize` (`backend/internal/oidc/authorize.go`)
  validates the request, builds `r.canonical`, the request rebuilt from a fixed list of parameters
  (`client_id`, `redirect_uri`, `response_type`, `scope`, `state`, `nonce`, `code_challenge`,
  `code_challenge_method`, `acr_values`, and `prompt` without `login`), refuses an unmeetable
  requirement, then decides: sign-in (forced or not), step-up, enrolment page, client gate, admin
  proof, code. The web handler (`backend/internal/web/oidc.go`) turns the outcome into a redirect.
  `prompt` values other than `none` and `login` are ignored today; `prompt=none` combined with
  anything is `invalid_request`. Discovery (`backend/internal/oidc/endpoints.go`) advertises `none`
  and `login`.

### A walk through the whole thing

Harbor asks every time. alice ticked "Remember me" last week. Monday morning:

```
Harbor ─▶ GET /oauth2/authorize?client_id=harbor&state=s1&code_challenge=c1…
          asks (ask_every_time), no valid idp_chosen
       ◀─ 303 /login?return=/oauth2/authorize?client_id=harbor&state=s1&…      (no mark: nobody answered)
       ─▶ GET /login?return=…                       asks: no silent resume; alice remembered
       ◀─ page: [Harbor] · alice's card (×) · "+ Another account"
```

**Case A, "Continue as alice".** The card posts to `/login/continue` (same-origin, with the card's
token). Because the target asks, the handler first adds a mark **for alice** to it:
`…&state=s1&…&idp_chosen=1765353600.Xy3kQ…`. S3 resumes her by signature for Harbor and redirects to
that target. The request now carries a valid mark for the user of its session, so it is answered as
any request: her factors are `password`, Harbor requires a second factor, so the step-up follows,
`/login/mfa?return=…&idp_chosen=…`. After her code the browser is back at the request, mark still
there: code. One choice, one step-up, no second choice.

**Case B, "+ Another account".** The dashed card links to
`/login?prompt=login&another=1&return=…`: the name page without the card, a chip "Back" at its top
leading to the choice. alice types `deploy-bot` and its password, leaves "Remember me" unticked. The
sign-in completes for Harbor; because its target asks, the completion redirects to it with a mark
**for deploy-bot**. deploy-bot's session for Harbor is made, alice's sessions in this browser (her
wiki session from earlier) end (S2's other-user rule), her **remembered** sign-in stays (S3: only a
sign-in *with* "Remember me" replaces it). The request with its mark: code for deploy-bot.

Half an hour later Harbor re-authorizes (its own session timed out). New request, new `state`, no
mark: asked again. The page now offers alice's card (remembered, with ×) and deploy-bot's card (the
browser's session for Harbor, no ×), then "+ Another account". Pressing deploy-bot's card posts to
`/login/choose`, which adds a mark for deploy-bot and redirects to the request: code.

**Case C, ×.** alice's remembered sign-in and her sessions in this browser end; the browser lands on
`/login?noresume=1&return=…`. Nothing is left to offer, so it is the plain sign-in page; the sign-in
made there adds the mark for whoever signs in.

## Goals / Non-Goals

**Goals**

- One switch per client, and the standard `prompt=select_account` per request, that make the idp
  ask which account to use before it uses any sign-in for that client.
- Using another account disturbs nothing that is remembered unless the user ticks "Remember me".
- No new cookie and no new table; one new form endpoint, the session card's `POST /login/choose`.

**Non-goals**

- Several remembered accounts side by side (the Google-style list). S3 settled "one remembered
  account" with the owner; one remembered card plus "+ Another account" covers the cases named.
- Keeping alice's sessions alive while deploy-bot works in Harbor in the same browser. That is the
  multi-user browser S2 decided against and the withdrawn change's swap machinery existed for
  (Decision 9).
- Consent. It is S6 (`client-consent`, to be proposed); it will come after the account choice.
- "+ Another account" on the 403 page (the wireframe "Not admitted" in `pages.html`): S4 settled that
  page with "Sign out", which already leads to the account choice for a request that asks (Decision
  8).

## Decisions

### 1. Which requests ask: the client switch or `prompt=select_account`

A request **asks** when its client has `ask_every_time` on, or its `prompt` includes
`select_account`. The switch is a property of the application, not of the user: Harbor, where service
accounts are used, versus the wiki, where they are not (the withdrawn change's reasoning, kept).

The built-in admin client `idp-admin` has no switch (it is not a row the admin API edits). It honours
`prompt=select_account` like every client, which costs nothing; the admin app never sends it.

Rejected:

- **A per-user preference** ("always ask me"). The owner asked for a client setting, and the cases
  named are about applications.
- **The switch inside the client's "Sign-in requirement" group.** That group's toggles are about
  factors and are greyed out where the server already enforces them; this switch has no server
  counterpart. It sits in Protocol, beside the grant types and the groups claim, because it is "act
  as if every request carried `prompt=select_account`" (Decision 12).

### 2. The choice comes before any sign-in is used

In `Authorize` the order becomes:

1. client and redirect URI (never redirect before both are known good)
2. the request's own validation
3. an unmeetable requirement → `access_denied`, as today, before anything about the user
4. **the account choice** (new): a request that asks and has no valid mark for its session's user
   goes to `/login`, forced or not, or answers `prompt=none` (Decision 7)
5. sign-in needed (no session, forced) as today
6. step-up, enrolment page
7. client gate
8. admin proof
9. code

Step 4 sits before 5–9 on purpose, the withdrawn change's Decision 1 kept: alice, whom Harbor does
not admit, gets the choice rather than a 403; and she is not asked for *her* second factor when she
meant to switch to deploy-bot. It sits after 3 because an application nobody can sign in to should
say so at once, not after a choice.

A **forced** sign-in (prompt=login, `max_age=0`, `max_age` exceeded by the session, a passkey-alone
session the client refuses) still goes to `/login?prompt=login`, the sign-in page without a card,
without a mark. The user types a name there; that is the choice, and the completed sign-in adds
the mark for that user (Decision 4). Showing the account choice
first would offer a card that the forced sign-in cannot accept anyway.

### 3. The account choice is a view of `/login`, not a page of its own

`GET /login` whose return target asks shows, instead of the name form, the passkey button, "Remember
me" and the sign-up link, the cards:

```
<h1>Sign in</h1>                                     theme heading, unchanged
<div class="remembered">                              S3's card: Continue form + × form
<form method="post" action="/login/choose">            session card (Decision 5): return, csrf
  <button class="who" aria-label="Continue as deploy-bot">…</button></form>
<a class="another" href="/login?prompt=login&another=1&return=…">+ Another account</a>
                                                     dashed card, "+" hidden from assistive technology
```

`/login` is already where S3 decides everything about the remembered sign-in: whether to resume,
whether to draw the card, how the card's tokens and forms work, how × lands. It also draws the
client band for an authorization return target. The account choice is "the same page with the name
form folded behind a card", so it is a view of that page: no new page route, no new template. The
only new route is the session card's form target, `POST /login/choose`, which reuses the browser-token
form token of the sign-out forms.

Rejected:

- **`POST /oauth2/choose` with a page `choose-account.html`** (the withdrawn change). It would
  duplicate the card, its two token-bound forms and the band, and add a third place (after `/login`
  and `/login/resume`) that has to know S3's rules.
- **`/login/choose?return=…`**: the same duplication under a different path, and one more URL that
  return targets and links back would have to know.
- **The sign-in page with the card and the name field** (today's page) as the choice. It shows a
  form asking for a name where the question is "which account?", and "another account" would be the
  name field, which the owner's wireframe deliberately replaced by a dashed card.

Heading: the page keeps the theme's heading ("Sign in" by default). The wireframe shows none; the
requirement "Sign-in page wording" asks for one heading per page, and adding "Choose an account"
would be new words where the cards already say it. (Recorded as a doubt for the owner.) The theme's
**message** (the lede sentence a theme may set under the heading, "Use your company account.") is
**not** shown in the account choice: the owner wants few words there, and the message belongs to the
page where a name is typed, which "+ Another account" opens. "Sign-in page wording" gets the
exception (no input, no full-width button, no message) and "Themed pages" (theming) the same
exception for the message.

### 4. The choice mark: an HMAC parameter in the return target, made only on the user's answer

The mark has to survive everything a request goes through after the choice: a resume
(`/login/continue` → `/login/resume` → back), a whole sign-in flow with mail codes and an enrolment,
a step-up at `/login/mfa`, "Confirm it's you", the refusal page's sign-out. All of these already
carry exactly one thing from start to end: the **return target**. So the mark rides in the return
target, as one more query parameter of the authorization request:

```
/oauth2/authorize?client_id=harbor&code_challenge=…&nonce=…&state=s1&…&idp_chosen=1765353600.Xy3kQ…
                                                                       └ expiry ┘ └ 43 chars ┘
```

- **Value**: `<expiry as Unix seconds>.<base64url of HMAC-SHA-256>`, about 56 bytes, the HMAC under a
  key derived from the key encryption key for a new purpose constant `kek.AccountChosen =
  "idp/account-chosen"` (beside `RememberContinue` and `RememberForget` in `internal/kek/kek.go`), over
  the expiry, the **chosen user's id** and `r.canonical`.
- **Bound to the user**: `Authorize` accepts a mark only when the browser's valid session for the
  client belongs to the user the mark names. A mark made for alice (she pressed her card) does not
  let deploy-bot's session in Harbor through, and the reverse.
- **Bound to the request**: `r.canonical` contains `state`, `nonce` and `code_challenge`, which a
  client makes new for every request. A mark of request s1 added to request s2 does not verify. It
  does **not** contain `max_age` or `prompt=login`, so it verifies on both the forced and the unforced
  way back.
- **Valid for one hour**, then simply absent: the user is asked again. Harmless, and long enough for
  a sign-in with a mail code and an enrolment.
- **Made only on the user's answer**, in three places, all of them same-origin posts:
  1. `POST /login/continue` (the remembered card, token-bound to the remembered row), for the
     remembered user, **before** it decides where to go, so every target it leads to carries it:
     the resume page's form (and so the resume's completion), the step-up page for an existing
     session, the password page for a remembered user who is not resumable, the forced sign-in page.
  2. `POST /login/choose` (new: the session card, token-bound to the browser token like the sign-out
     forms), for the user of the browser's valid session for the target's application.
  3. **Every completed sign-in and enrolment link** whose return target asks (`continueFlow` in
     `web/pages.go`, the enrolment completions in `web/enrol.go`), for the user who signed in. Typing a
     name and proving it is the most deliberate answer there is; it also covers the forced sign-in,
     the plain sign-in page when there was nothing to offer, and "+ Another account".

  Each replaces any mark the target already carries, so the last answer wins: alice presses her card,
  is sent to the password page (not resumable), follows the chip back and signs in as deploy-bot;
  the completion's mark names deploy-bot.
- **Carried by `Authorize`** into every URL it produces from a request answered on a valid mark
  (`stepUpURL`, `r.canonical` for the enrolment page, the proof link and the refusal page).
  `r.canonical` itself never contains it, so it is never repeated, and a mark that does not verify is
  dropped on the way to `/login`.
- **Never made by `Authorize`, never sent to the client**: the code redirect is built from
  `redirect_uri`, `code`, `state` and `iss` only.

**Two tabs.** alice opens Harbor in tab 1 (request s1) and tab 2 (request s2). Each tab's return
target gets its own mark when she answers there; finishing one does not affect the other. The
withdrawn change's single cookie could hold only one request and asked tab 1 again after tab 2.

What the mark means: "in this browser, this user was chosen for this request, by a same-origin post
or a completed sign-in". The client cannot obtain one: the authorization endpoint's own responses
never carry it, and every place that makes one is a same-origin post refused cross-site (and, for
the cards, refused without its token). A mark made in another browser names that browser's user; in
the victim's browser it verifies only against a session of that same user, which the victim's
browser does not hold.

Rejected:

- **The authorization endpoint making the mark when it sends the request to the choice** (this
  change's first draft). The client, or anybody, can fetch its own authorization request with `curl`
  from a browser profile's cookies or simply read the `Location` of the endpoint's 303 to `/login`,
  take `idp_chosen` from it and send the browser straight back to the request with it, skipping the
  administrator's switch. A mark must be the consequence of an answer, not of a question.
- **A cookie `__Host-idp_chosen`** holding the user id and a request digest (the withdrawn change,
  Decision 3). One cookie, one request (the two-tab problem above), and one more cookie on every
  request of the origin (a `__Host-` cookie must have `Path=/`, a point that change's review
  settled). Its places of setting were the same as here; the return target carries the mark to them
  for free.
- **A field in the pending sign-in flow** (`__Host-idp_signin`). The flow is created at `POST /login`
  and cleared when the sign-in completes, before the browser returns to the request; Continue as
  alice (a resume) and the session card use no flow at all. The flow never sees the request come
  back.
- **A server-side row** per choice: a table and a purge for something a signed URL parameter carries.
- **"Skip the choice for a session authenticated less than 30 seconds ago"** (the withdrawn change's
  first draft): `auth_time` is the first factor's time, not the completion's, so a sign-in that waits
  for a mail code or an enrolment would be asked again. Its review rejected it; so does this one.
- **Stripping `select_account` from the return target** instead of a mark: works for the parameter,
  not for the client switch, which is not in the request at all.
- **An unsigned marker** (`chosen=1`): the client could add it itself and defeat the switch.
- **A mark not bound to a user**: alice's answer would also let deploy-bot's session through if
  another tab switched Harbor's session meanwhile.

### 5. Which cards: the remembered account, and the session's user for this application

The account choice offers every account this browser can continue as for this application without a
password:

| Browser holds                                                  | Cards                                           |
|----------------------------------------------------------------|-------------------------------------------------|
| alice remembered, no session for Harbor                        | alice (×) · + Another account                   |
| alice remembered, alice's session for Harbor                   | alice (×) · + Another account                   |
| alice remembered, deploy-bot's session for Harbor              | alice (×) · deploy-bot · + Another account      |
| nobody remembered, bob's session for Harbor                    | bob · + Another account                         |
| nobody remembered, bob's session for My profile only           | none: the sign-in page                          |
| nobody remembered, no session                                  | none: the sign-in page                          |

- **The remembered card** is S3's card, with its Continue (resume by signature, or the existing
  session through the step-up page) and its ×. The only change is that Continue adds the mark.
- **The session card** is drawn for the user of the browser's valid session **for Harbor** when that
  user is not the remembered one. It is a button in a form posting to `/login/choose` with the return
  target and the form token bound to the browser token (the token the sign-out forms carry), so
  only a deliberate press on this page answers. It has no ×: nothing is remembered, and ending a
  session is what "Sign out" does.
- Sessions for **other** applications do not count, as nowhere since S2.

This answers the owner's open question ("no remembered sign-in, but a session for this app: the
choice with that session's user, or the sign-in page?"): **the choice with that user's card.** Why it
is safe to offer:

- The browser is signed in to Harbor as bob already; every page of the idp shows bob in its top bar
  (requirement "Page top bar"). The card shows nothing the page does not show anyway.
- Without the switch, the idp would use that session **silently** for Harbor's request. The card is
  the cautious version of the status quo: the same session, used only after a press.
- The sign-in page instead would ask for a password every time Harbor re-authorizes within the same
  browser session (Harbor's own session expires, it sends the browser back), although the browser is
  signed in to Harbor; the per-application session would be worthless for every client that asks.

Said plainly: the account choice protects against **mistakes** (continuing as alice when deploy-bot
was meant), not against **another person at the same browser**. Somebody who sits down at alice's
unlocked, signed-in browser can press her card as easily as she can. What protects against that is
"Sign out" (ends the application's session) and × (ends the remembered sign-in and her sessions in
this browser), as S2 and S3 already say.

Rejected:

- **One card only, the session's user when there is one, else the remembered one.** In case B above
  (deploy-bot signed in to Harbor without "Remember me") alice would vanish from Harbor's choice, and
  getting back to her would need "+ Another account" and her password, although she is remembered.
  The owner's model says "alice stays remembered and offered next time".
- **The remembered card only, ignoring sessions.** Then deploy-bot, signed in to Harbor ten minutes
  ago, must type his password at every re-authorization.
- **The session card as a plain link to the request** (this change's first draft). With the mark
  made only on an answer, a link cannot make one; and a GET that changes what the next request does
  is the kind of thing the idp keeps behind same-origin posts.

### 6. "+ Another account" is the name page with a way back, `/login?prompt=login&another=1`

The dashed card links to `/login?prompt=login&another=1&return=<request>`.

- `prompt=login` gives the meaning S3 already defined on `/login`: the page **without** the card and
  without any resume.
- `another=1` adds the way back. The owner's rule since S4: going back is the chip at the top of the
  card. This page begins with a chip without a name, read "Back" (the requirement "Sign-in page
  wording" already defines a nameless chip that way), leading to `/login?noresume=1&return=<request>`,
  the account choice again.
- The pending flow keeps both, as it keeps `prompt=login` today (`flow.O`, `Flags().Forced`): the chip
  on the password page ("Not deploy-bot?") leads to `/login?prompt=login&another=1&noresume=1&…`,
  the name page with its "Back" chip.

Why a parameter of its own: a forced sign-in (`prompt=login` from the authorization endpoint because
of `max_age` or `prompt=login`) must **not** get a "Back" chip to the choice. From the choice, alice's
card would resume her for a return target that, by S3's design, no longer carries `max_age` or
`prompt=login`, and the forced sign-in would be skipped by two clicks. `another=1` marks exactly the
page reached from the dashed card.

Rejected: **no way back** (the first draft); the browser's Back button works, but the owner's pages
put the way back on the page.

What the sign-in then does is S2 and S3, unchanged, plus the mark (Decision 4):

- **Without "Remember me"**: a session for Harbor only. alice's remembered sign-in stays and is
  offered next time. S2's other-user rule ends alice's *sessions* in this browser when deploy-bot's
  sign-in completes, not before: choosing the card ends nothing.
- **With "Remember me"**: deploy-bot becomes the browser's remembered sign-in, alice's ends (S3's
  "Remember me" rule). Next time Harbor shows deploy-bot's card alone.

A consequence worth stating, because users will meet it: after deploy-bot's sign-in for Harbor,
alice's wiki session has ended. When she opens the wiki, S3 does **not** resume her silently (the
browser holds another user's session, S3 Decision 6); the wiki's sign-in page shows her card, and her
Continue resumes her and in turn ends deploy-bot's sessions. One person per browser at a time, as S2
decided. The alternative, keeping both users' sessions, is the withdrawn swap (Decision 9).

### 7. `prompt=none`, `prompt=login`, `max_age`

- **`prompt=none` with the switch on**: no page may be shown, and the switch exists so that a person
  confirms the account, so no silent code. The answer is `account_selection_required` (OIDC Core
  §3.1.2.6: "the End-User is REQUIRED to select a session at the Authorization Server") when the
  browser holds a session for the client, and `login_required` when it holds none or the sign-in
  would be forced, which is what the client would get without the switch, and which it handles by an
  interactive request anyway. The withdrawn change's Decision 6 is kept; single-page applications
  that renew silently should use refresh tokens.
- **`prompt=none select_account`**: `invalid_request`, by the existing rule that `none` combines with
  nothing. OIDC Core §3.1.2.1 says only that "an error is returned"; the idp already names it.
- Rejected: **`interaction_required`** for the switch with `prompt=none`. Correct but less specific;
  a client that understands `account_selection_required` can do better with it.
- Rejected: **letting `prompt=none` skip the choice.** Clients that try silently first (the usual
  pattern) would never ask.
- **`prompt=login`, `max_age`**: forced sign-ins stay forced (Decision 2); the completed
  sign-in adds the mark for its user, so the request is not asked again.

### 8. S3's silent resume never happens for a request that asks

`DecideResume(…, explicit=false)` gains one condition: the target does not ask. It is reached through
a hook on `auth.Service` like the existing `App` (which tells the application of a return target):
`Asks(ctx, ret) (bool, error)`, true for an authorization request of a known client with
`ask_every_time` on or with `select_account` in its `prompt`, mark or not. It is wired where `App` is
wired, in `internal/web/web.go` (`d.Auth.App = h.appOf`), backed by the oidc service.

**Order matters.** Today the automatic path has one exception: `GET /login/resume` with a valid
session **of the remembered user** for the target's application goes to the step-up page
(`ResumeStepUp`), not back to `/login`. For a target that asks, that exception would use alice's
session without a choice. So the new condition sits in the `!explicit` block **before** the
`cur.User.ID == v.User.ID → ResumeStepUp` check: a target that asks gets `ResumeLogin`, that is
`/login?noresume=1`, the account choice. Continue (`explicit=true`) skips the condition, as it skips
the ones about another user's session, the admin app and the throttle: pressing the card *is* the
choice.

So `/login` never redirects to `/login/resume` for Harbor, and a direct `GET /login/resume` for
Harbor's request goes back to `/login?noresume=1`, whatever sessions the browser holds.

Where the request comes back to `/login` **after** the choice (the user pressed the browser's Back
button to the request while holding no session for Harbor), `/login` shows the account choice again
rather than resuming. Consistent: for a request that asks, `/login` is the account choice.

**The refusal page.** deploy-bot is not admitted to Harbor's request s1. The 403 page's "Sign out"
goes to `/logout?return=<s1 with mark>`, which ends deploy-bot's session for Harbor and lands on
`/login?noresume=1&return=<s1 with mark>`, the account choice again, now with alice's card; her
press replaces the mark with one for her. That is the wireframe's "way out … the same '+ Another
account' card" without changing S4's page.

### 9. What disappears from the withdrawn change, and why

`client-ask-every-time` was written when a browser held **one** session for all applications. "Use a
different account" therefore had to keep alice's single session aside so that signing in deploy-bot
would not end it, and put it back afterwards:

- `__Host-idp_aside` (alice's session cookie, sealed), `__Host-idp_chosen` (the mark),
  `__Host-idp_parked` (sessions left behind, for RP logout);
- a restore on every top-level navigation, in every page entry point, with careful exemptions
  (`Sec-Fetch-Mode: navigate` and `Sec-Fetch-Dest: document`, never for `/static/…` or `/api/…`,
  because the sign-in page's own style sheet would otherwise have restored alice mid-flow);
- a "never replace a parked session" rule for two tabs;
- RP-initiated logout acting on a parked session's `sid`;
- `POST /oauth2/consent` taking the choice as answered.

Since S2 a sign-in serves one application, and since S3 the thing worth keeping, alice's "stay
signed in", is the remembered sign-in, which another sign-in without "Remember me" does not touch.
So nothing has to be kept aside or restored: deploy-bot's session for Harbor is simply Harbor's
session; RP-initiated logout from Harbor names it by S2's rules; alice's remembered sign-in waits.
The owner's summary in §5: "Nothing is swapped or restored."

Kept from it: the choice before the gate and the step-up (Decision 2), a request-bound mark instead of
a time window (Decision 4), `account_selection_required` (Decision 7), `select_account` in discovery,
the switch defaulting to off, and `idp-admin` having no switch.

### 10. Wording

The page carries the heading it always has, the cards and two words of its own, "Another account",
beside a "+" hidden from assistive technology, and on the page behind it the nameless chip "Back"
(Decision 6). No input, no full-width button, no theme message. The remembered card keeps S3's accessible names
("Continue as alice", "Forget alice on this browser"); the session card is read "Continue as
deploy-bot". No sentence explains anything; the band says who asks. This follows "Sign-in page
wording" (S4) and the wireframe ("That is the whole page").

Rejected: the withdrawn change's wording ("Choose an account", "Continue as **Alice Smith** (alice)",
"Use a different account", the hint "Otherwise you stay signed in as Alice Smith here."). The owner's
rule since then is that the situation says it.

### 11. Nothing new in the audit trail or the statistics

Continue records `remember.resume` (S3), × records `remember.forget` (S3), a sign-in records
`signin.success`. Rejected: an event `account.choice`. It would say nothing those events and the
following authorization do not already say. Changing the switch is a `client.update` like every
client setting.

### 12. Administration

- `clients.ask_every_time`, `BOOLEAN NOT NULL DEFAULT false` (SQLite `INTEGER NOT NULL DEFAULT 0`):
  every existing client keeps today's behaviour after the upgrade.
- `directory.Client.AskEveryTime`, `ClientInput.AskEveryTime *bool`, the update input likewise, the
  audit map of `client.update` gains `ask_every_time` (`clients.go`); the client row read by the
  object listing and search carries it too (`objects.go`: the row struct, its mapping to `Client` and
  back, and the selected column list).
- Admin API: `ask_every_time` in every client answer, both where the client endpoints answer
  (`admin_objects.go`) and where object rows are rendered (`admin.go`, beside `send_groups`),
  accepted on `POST /api/clients` and `PATCH`.
- Admin app client editor: Protocol gets a third row labelled "Account choice" holding one toggle,
  "Ask every time", in the same place viewed and edited (the editor's rule for toggles since
  `client-editor-layout`).

## Risks / Trade-offs

- **Return target length.** The mark adds 66 bytes (`&idp_chosen=`, ten digits of expiry, a dot and
  43 characters of HMAC). Two limits apply to a return target:
  - every return target is bounded by 2048 bytes (`maxReturn`, `web/returnto.go`); a longer one is
    replaced by `/profile/`;
  - a pending sign-in flow stores its return target in its sealed cookie as JSON, and refuses one
    over 1024 bytes there (`auth.MaxFlowReturn`, 400 "this sign-in link is too long"). JSON escapes
    `&`, `<` and `>` as six bytes each (`\u0026`), so `/oauth2/authorize?client_id=harbor&state=xyz`
    (44 characters, one `&`) takes 46 + 5 = 51 bytes there.

  The second is always the tighter: a target that fits 1024 bytes of JSON is far below 2048
  characters. A request that asks must survive "Another account", a sign-in whose flow carries the
  marked target, so `Authorize` refuses it with `invalid_request` ("request too long") when its
  longest return target, the request with `max_age` and the mark, would exceed 1024 bytes as the flow
  stores it: about 950 characters of URL, fewer with many parameters. The client hears about it at
  once, before anybody chooses, instead of the user meeting "this sign-in link is too long" after
  the choice.

  Rejected: bounding by 2048 bytes (the first version of this change). It can never bind, since the
  flow's limit is reached first, so a request between the two passed `Authorize`, showed the choice,
  and then failed at the sign-in. Clients with very long `state` values are the only ones near the
  bound.
- **Ping-pong between two users** (Decision 6): every switch between alice and deploy-bot in one
  browser ends the other's sessions, and switching back costs one Continue (alice, remembered) or a
  password (deploy-bot, not remembered). That is S2's model; ticking "Remember me" for the account
  used more often is the lever.
- **Another person at the same browser** can press the card as the owner can (Decision 5). The
  choice is against mistakes; "Sign out" and × are against other people.
- **Back button to an old request**: a request with a mark older than an hour is asked again; one with
  a valid mark and no session shows the account choice again. Both harmless.

## Migration Plan

`00007_ask_every_time.sql`, up only, in the three dialects:

- SQLite: `ALTER TABLE clients ADD COLUMN ask_every_time INTEGER NOT NULL DEFAULT 0;` (goose runs it in
  a transaction; SQLite's DDL is transactional, so a failure leaves nothing half done).
- PostgreSQL: `ALTER TABLE clients ADD COLUMN IF NOT EXISTS ask_every_time BOOLEAN NOT NULL DEFAULT FALSE;`
- MariaDB: the same statement with `IF NOT EXISTS`. MariaDB commits each DDL statement on its own; a
  single idempotent statement makes a re-run after any failure harmless (`backend/migrations/README.md`).

No data changes. Nothing changes for any user until an administrator switches a client on, or a
client sends `prompt=select_account` (which until now was ignored: such a client starts getting the
account choice it asked for; the CHANGELOG says so).
