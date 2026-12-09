## Context

The pieces this change touches:

- **Session.** The browser holds one session, in the cookie `__Host-idp_session`, set by `setCookie` in
  `backend/internal/web/web.go`. A row in `sessions` records the user, the authentication time and the
  factor kinds. A sign-in today always *replaces* the session. The sign-in flow gets the old cookie value
  (`prevCookie`, read from the request in `web/pages.go` and `web/code.go`), and `completeLogin` deletes
  that session when it creates the new one.
- **Grant.** A sign-in to an application is a row in `grants`, with a `session_id`. An online grant (no
  `offline_access`) lives only while its session is valid (`oidc` grants check `SessionValid`). An
  offline grant outlives it. ID tokens carry the session id as `sid`.
- **Flow.** The sign-in flow keeps its progress in the encrypted cookie `__Host-idp_signin`. A new flow is
  built at `POST /login`, and "Not you?" restarts it. Several paths complete a sign-in:
  - `finish`
  - `EnrolTOTP`, `EnrolPasskey`, `SkipEnrolment`
  - the passkey sign-in

  The web layer turns the outcome into a cookie in `continueFlow` and its enrolment counterpart.

## Goals / Non-Goals

**Goals**

- One switch per client that makes a signed-in user confirm the account, or use another one.
- Using another account leaves the browser's session alone: it is offered again next time, as a
  "remember me" identity is in the owner's reference SSO (`mcg-automation-sso`, `ChoseIdentityComponent`).
  There, a temporary sign-in does not replace the remembered one.
- The user can make the other account the remembered one instead, with "Remember me in this browser".

**Non-goals**

- Several remembered accounts listed side by side, as the reference SSO and Google do. That needs a
  browser identity holding many users, with per-user browser keys. One remembered session plus "a
  different account" covers the cases the owner named, and "Remember me" switches which one is
  remembered.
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

It must come before the gate, so that alice, whom Harbor does not admit, gets "Use a different account"
rather than a 403. It must also come before the step-up and consent, so that she is not asked for her own
second factor or her own consent when she meant to switch accounts.

### 2. Swap and restore: keep alice's session aside, run a normal sign-in, then put alice back

The first draft created a "detached" session for the other account and passed it to the authorize
endpoint through a ticket, while the browser kept alice's cookie. The review showed why that fails.
Every page after the sign-in (step-up, enrolment, recovery codes, consent, the 403 page) reads the
browser's session, which would be alice's. The detached flag would also have had to survive every flow
restart and every completion path. The redesign turns it around.

**"Use a different account"** (`POST /oauth2/choose`):

1. Seal alice's session cookie value, together with a digest of the canonical request, under the key
   encryption key. Put it in a cookie `__Host-idp_aside`: Path=/, as every `__Host-` cookie must have,
   Secure, HttpOnly, SameSite=Lax, valid for 1 hour.
2. Redirect to `/login?return=<request>`.

**The sign-in** runs exactly as today, with every step, enrolment and passkey. There is one difference.
The web layer reads the previous session cookie in two places: `checkPassword` in `web/pages.go` (the
password post) and `sessionOf` in `web/code.go` (every other completion: code, new password, second
factor, passkey, enrolment). `checkPassword` is routed through `sessionOf`, so there is one read, and
that read returns empty when **both** of these hold:

- a valid aside cookie holds the request's session cookie
- the flow's return target is the aside cookie's request

Nothing ends alice's session. A sign-in with any other return target (alice gave up and opened
`/login?return=/profile/` to sign in as bob) drops the aside cookie and replaces the session as always.
The sign-in sets the new session cookie for `deploy-bot` as usual. From then on every page acts on
`deploy-bot` without special cases: the step-up (which never looks at the aside cookie), the gate's 403
page, consent, and the recovery codes, however long they take.

**Never replace a parked session.** If harbor is opened in a second tab while swapped and "Use a
different account" is chosen again, the handler restores alice first and then keeps her aside again for
the new request. Sealing `deploy-bot`'s cookie in her place would orphan alice and silently make
`deploy-bot` the remembered account.

**Restore.** alice's cookie is put back, and the aside cookie cleared, in these cases:

- **The authorization ends** in a redirect to the client, code or error, from `GET /oauth2/authorize`,
  `POST /oauth2/consent` or `POST /oauth2/choose`.
- **Another authorization arrives.** An authorization, consent or choice request whose request digest is
  not the aside cookie's restores first and is then answered. Otherwise a `prompt=none` renewal from the
  wiki in another tab, while `deploy-bot`'s consent page stays open, would get `deploy-bot`'s identity. On
  a shared machine that hands an application another person.
- **The user navigates elsewhere.** Restore runs only on **top-level page navigations**, recognised by
  `Sec-Fetch-Mode: navigate` and `Sec-Fetch-Dest: document`, outside the sign-in pages, `GET /logout` and
  the three endpoints. It is done in the page entry points: `h.page`, the profile gate, and the admin
  gate. Requests for files (`/static/…`, `/theme/…`, `/client-logos/…`, `/avatars/…`) and API calls
  (`/api/…`) never restore. The first draft used a mux-wide middleware with a deny list, and the review
  showed the sign-in page's own style sheet would then have restored alice mid-flow, making the
  completion end her session after all.
- **Sign-out during the swap.** The 403 page and the account menu link to `GET /logout`, which is
  exempt, so the confirmation form is drawn for `deploy-bot` with `deploy-bot`'s token. `POST /logout`
  ends `deploy-bot`'s session and then restores alice instead of clearing the cookie. In one-host mode
  it also clears the admin cookie: alice re-enters the admin app with her proof, a small cost for a rare
  path.

If alice's session is no longer valid at restore (it timed out, or a password change ended it), the
aside cookie is dropped and the browser is simply signed out. The cookie value is the same bytes alice
had, so nothing about her session changes.

At restore, `deploy-bot`'s session id is added to a sealed cookie `__Host-idp_parked`, which holds the
last 8 session ids this browser left behind, for 8 hours. `deploy-bot`'s session stays valid but is held
by no browser. Its online grant to Harbor lives until that session's idle timeout. Its offline grant
lives on its own lifetimes. It shows in `deploy-bot`'s My profile › Sessions, where it can be ended.

**"Remember me in this browser"** is a checkbox on the sign-in pages (name, password, passkey, sign-up),
shown only while an aside cookie matches the return target. When a form is posted with it ticked, the
web layer drops the aside cookie on the spot. Nothing is carried in the flow cookie, which is rebuilt at
`POST /login` and on "Not you?". The completion then reads alice's cookie as `prevCookie` as any sign-in
does, so her session ends and `deploy-bot` becomes the browser's session. An abandoned ticked sign-in
leaves alice's cookie in place. Next time Harbor asks, it offers "Continue as deploy-bot". This is the reference SSO's
"Remember me" in one checkbox.

Alternatives rejected:

- **The detached session plus ticket** (first draft): see above.
- **Two session cookies side by side.** Every page and API would need to know which one applies. The
  swap keeps "the browser has one session" true at every moment.
- **Restore only on the code redirect.** A user who stops at the 403 page and opens My profile would be
  left as the other account. The catch-all restore makes the swap end wherever the authorization is
  left.

### 3. "Shown once per request": a chosen mark instead of a time heuristic

The first draft skipped the choice for sessions authenticated less than 30 seconds ago. The review showed
that `auth_time` is the last factor's time, not the completion time. A sign-in that waits for a mail
code, or lingers on the enrolment page, would get the choice right after signing in.

Instead, a **chosen mark**: a cookie `__Host-idp_chosen` (Path=/, Secure, HttpOnly, Lax, 15 minutes)
holding a sealed pair of **user id** and request digest. It is bound to the user and not the session,
because a step-up replaces the session with a new id (`auth/stepup.go`), and a mark bound to the old id
would bring the choice back after "Continue → step-up". It is set:

- when a sign-in completes with an authorization request as return target (`continueFlow` and the
  enrolment completion, where the session cookie is set)
- when a step-up completes for one (`web/mfa.go`)
- when "Continue" is posted

`GET /oauth2/authorize` skips the choice when the mark matches the session's user and the request. A
different request, or a different user, is asked.

### 4. The consent POST takes the choice as answered

`POST /oauth2/consent` is answered "as the authorization request would be answered with the consent
question taken as answered" (`client-consent`). This change extends that to "and the account choice
taken as answered". By the time a consent page exists, the choice was made (Continue, or a sign-in). The
consent page is rendered for and bound to the current session, which after a swap is `deploy-bot`'s, so
the consent and the code go to `deploy-bot`.

### 5. RP-initiated logout acts on a parked session

Without a change, `deploy-bot` leaving Harbor through RP-initiated logout ends alice's session: the
logout page acts on the browser's session, and "Sign out" signs alice out everywhere while
`deploy-bot`'s grant keeps refreshing. ID tokens carry `sid` (`backend/internal/oidc/token.go`).

The rule: when the verified hint's `sid` is one of the sessions this browser **parked** (listed in
`__Host-idp_parked`, Decision 2) and is still valid, the question and both answers concern that session,
and alice's stays untouched. Any other hint behaves exactly as today.

Rejected: acting on *any* hint's `sid` that differs from the browser's session. Hints are accepted even
when expired. Anyone holding an old ID token (an RP's logs, a front end) could open the logout endpoint
in their own signed-in browser and end the victim's session. It would also change today's behaviour
for an RP that logs alice out from her phone using her laptop's token: the laptop would be signed out
and the phone not. Restricting the rule to sessions this browser parked keeps the change to the swap
it exists for.

### 6. `prompt=none` → `account_selection_required`

A client set to ask every time cannot get a silent code, because the whole point is a person confirming
the account. Without a session, `prompt=none` still answers `login_required` first, since the sign-in
comes before the choice. Single-page applications that renew silently should use refresh tokens.

Rejected: letting `prompt=none` skip the choice. Any client that tries silently first, which is the
usual pattern, would defeat the switch.

### 7. Wording

- Heading: "Choose an account"
- Line: "Continue as **Alice Smith** (alice)", with the avatar if there is one
- Buttons: "Continue" (primary), "Use a different account"
- On the sign-in page after "Use a different account": the checkbox "Remember me in this browser",
  unticked, with the hint "Otherwise you stay signed in as Alice Smith here."

## Risks / Trade-offs

- **Two tabs.** Handled by restoring before any other authorization request and by never replacing a
  parked session (Decision 2). The cost: a second authorization started while swapped always runs as
  alice.
- **Abandoned swap.** A user who leaves the other account's sign-in half done and opens My profile is put
  back to alice. One who signs in somewhere else drops the aside cookie and gets a normal sign-in.

- **The aside cookie expires after an hour.** A user who starts "Use a different account" and abandons
  the browser for longer loses the way back to alice's session, and has to sign in as alice again.
- **Same user twice.** Signing in as alice again through "Use a different account" makes a second alice
  session that is not held. A password set in that sign-in ends her other sessions, the restored one
  included, which is correct for a password change. Otherwise the restore puts the first session back.
- **The audit trail** records the other account's sign-in as an ordinary `signin.success`. Rejected
  adding a mark: the event already names user, client address and time, and compactness wins.

## Migration Plan

Migration `00004_ask_every_time`, up only. sqlite gets `INTEGER NOT NULL DEFAULT 0`; postgres and mysql
get `BOOLEAN NOT NULL DEFAULT false`. No behaviour change on upgrade.
