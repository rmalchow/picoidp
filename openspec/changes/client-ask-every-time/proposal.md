## Why

Today a valid idp session is used without a word. If alice is signed in at the idp and Harbor sends her to
`/oauth2/authorize`, she is back in Harbor as alice a moment later. That is the point of single sign-on,
but it is wrong for applications where the person regularly needs a *different* identity than the one the
browser happens to be signed in as. Typical cases:

- the owner's admin account versus a service account, such as `deploy-bot` in Harbor
- a shared machine
- testing what another user sees

The only way out today is to sign out of the idp, which ends the session every other application relies
on, sign in as the other user, and later sign back in. The owner asked for:

> an "ask every time" switch on each client. this means that even if there is a valid session active, the
> idp will ask "login as <....>" and offer to use a different account (not touching the active session).

OpenID Connect has a standard request parameter for exactly this page: `prompt=select_account` (OIDC Core
§3.1.2.1, "the Authorization Server SHOULD prompt the End-User to select a user account"). The client switch
makes the idp behave as if the application always sent it.

## What Changes

- **New client setting `ask_every_time`** (boolean). It defaults to false, and existing clients get false,
  so nothing changes on upgrade.
- **The "Continue as" page.** When the switch is on, or the request carries `prompt=select_account`, and
  the browser holds a valid session, the authorization first shows:
  - the client band
  - "Continue as Alice Smith (alice)"
  - **Continue** and **Use a different account**
- **Continue** goes on with the existing session, exactly as without the switch. The second-factor need,
  the client gate and consent follow as usual.
- **Use a different account** keeps alice's session aside and runs a normal sign-in for this one request.
  Every page after it (second factor, consent, refusal) is for the other account. When the authorization
  ends, or the user goes anywhere else on the idp, alice's session is put back exactly as it was. The
  next time, "Continue as alice" is offered again. This is how the owner's reference SSO treats a
  sign-in without "remember me".
- **"Remember me in this browser"**, unticked by default, on that sign-in page. Ticked, the other account
  replaces alice's session like any sign-in does, and becomes the one offered next time.
- **No session, no page.** Without a session the sign-in is asked anyway. A request is never asked twice
  in one browser, including after a step-up.
- **`prompt=none`** with a request that would ask answers `error=account_selection_required` (OIDC Core
  §3.1.2.6).
- **RP-initiated logout** from the other account's application signs out that account's session, not
  alice's.
- **Discovery** advertises `select_account`.
- **Admin app:** the client editor gets an "Ask every time" toggle in Protocol.
- `idp-admin` never asks.

## Capabilities

### Modified Capabilities

- `oidc`:
  - Discovery and Client settings
  - Sign-in for authorization (`select_account` is not ignored)
  - Consent (the post takes the choice as answered)
  - RP-initiated logout (acts on the hint's session)
  - a new Account choice requirement
- `authentication`:
  - Sign-in: a sign-in does not end a session kept aside
  - Sign-out: restores a session kept aside
- `admin-api`: Client administration (`ask_every_time`).
- `admin-ui`: Client editor (the toggle).

## Dependencies

This change builds on **`client-consent`**. Its deltas are written against the text that change leaves
behind (Discovery's `prompt` list, Client settings, the admin API's client fields, the editor's Protocol
rows). Implement and archive `client-consent` first.

## Impact

- Migration `00004_ask_every_time` (three dialects, up only): the column `clients.ask_every_time`.
- `backend/internal/oidc`: the client model, the authorize path, and logout by the hint's `sid`.
- `backend/internal/web`:
  - `choose-account.html` and `POST /oauth2/choose`
  - three short sealed cookies: `__Host-idp_aside` (alice's session kept aside), `__Host-idp_chosen`
    (the mark that a request was answered) and `__Host-idp_parked` (sessions this browser left behind,
    for RP-initiated logout)
  - restore in the page entry points, for top-level navigations only
  - the previous-session read, unified in `sessionOf`
  - the "Remember me in this browser" checkbox on the sign-in page
- `frontend`: the admin client editor row.
- Docs: `docs/users/applications.md`, `docs/users/signing-in.md` and the admin docs on clients.
