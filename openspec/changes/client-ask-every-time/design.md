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

**The sign-in** runs exactly as today, with every step, enrolment and passkey. There is one difference,
in the one place where the web layer reads `prevCookie`: when a valid aside cookie holds the request's
session cookie, `prevCookie` is empty. Nothing ends alice's session. The sign-in sets the new session
cookie for `deploy-bot` as usual. From here on, every page acts on `deploy-bot` without any special
case: the step-up, the gate's 403 page, consent, and the recovery codes, however long they take.

**Restore.** alice's cookie is put back, and the aside cookie cleared, in these cases:

- the authorization ends in a redirect to the client, either with a code or an error, from
  `GET /oauth2/authorize`, `POST /oauth2/consent` or `POST /oauth2/choose`
- `POST /logout`
- any request outside the sign-in pages (`/login…`, `/signup…`) and the three authorization endpoints,
  for example `/profile/` or `/`

One middleware does it. If alice's session is no longer valid (it timed out, or a password change ended
it), the aside cookie is dropped and the browser is simply signed out of the other account too. The cookie
value is the same bytes alice had, so nothing about her session changes.

`deploy-bot`'s session stays valid but is no longer held by any browser. Its online grant to Harbor lives
until that session's idle timeout (8h by default). Its offline grant lives on its own lifetimes. It shows
in `deploy-bot`'s My profile › Sessions, where it can be ended.

**"Remember me in this browser"** is a checkbox on the sign-in page, shown only while an aside cookie
matches the return target. Ticked, the completed sign-in passes alice's cookie as `prevCookie` as any
sign-in does, so alice's session ends. The aside cookie is cleared, and `deploy-bot` becomes the
browser's session. Next time Harbor asks, it offers "Continue as deploy-bot". This is the reference SSO's
"Remember me" in one checkbox.

Alternatives rejected:

- **The detached session plus ticket** (first draft): see above.
- **Two session cookies side by side.** Every page and API would need to know which one applies. The
  swap keeps "the browser has one session" true at every moment.
- **Restore only on the code redirect.** A user who stops at the 403 page and opens My profile would be
  left as the other account. The catch-all restore makes the swap end wherever the authorization is
  left.

### 3. "Shown once per request": a chosen mark instead of a time heuristic

The first draft skipped the choice for sessions authenticated less than 30 seconds ago. Review showed
`auth_time` is the last factor's time, not the completion time: a sign-in that waits for a mail code or
lingers on the enrolment page gets the choice right after signing in. A step-up after "Continue" also
came back to the choice.

Instead, a **chosen mark**: a cookie `__Host-idp_chosen` (Path=/, Secure, HttpOnly, Lax, 15 minutes)
holding a sealed pair of the session id and a digest of the canonical request. It is set:

- when a sign-in completes with an authorization request as return target (the web layer's
  `continueFlow` and enrolment completion, where the session cookie is set)
- when "Continue" is posted

`GET /oauth2/authorize` skips the choice when the mark matches both the current session and the
request. So a step-up returning to the request, or consent posting back, does not ask again. A different
request, or a different session, is asked. The mark is not "one-time". It is bound to one session and one
request for 15 minutes, which is exactly "shown once per request in this browser".

### 4. The consent POST takes the choice as answered

`POST /oauth2/consent` is answered "as the authorization request would be answered with the consent
question taken as answered" (`client-consent`). This change extends that to "and the account choice
taken as answered". By the time a consent page exists, the choice was made (Continue, or a sign-in). The
consent page is rendered for and bound to the current session, which after a swap is `deploy-bot`'s, so
the consent and the code go to `deploy-bot`.

### 5. RP-initiated logout acts on the hint's session

Without a change here, `deploy-bot` leaving Harbor through RP-initiated logout would end alice's
session: the logout page acts on the browser's session, and "Sign out" would sign alice out everywhere,
while `deploy-bot`'s grant keeps refreshing. ID tokens carry `sid` (`backend/internal/oidc/token.go`), so
the fix is small. When the verified hint's `sid` names a valid session of the hint's subject that is not
the browser's, the question and both answers concern that session:

- "Sign out" ends `deploy-bot`'s session and its sign-ins.
- "Stay signed in" revokes only Harbor's sign-ins in it.

alice's session and cookie stay unchanged either way.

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
