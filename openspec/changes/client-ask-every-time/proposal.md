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
  the client gate and consent all follow as usual.
- **Use a different account** runs a normal sign-in (name, password, second factor, …) for this one
  request. On completion the browser keeps alice's session cookie as it was. The other account gets the
  code, and alice stays signed in everywhere else.
- **No session, no page.** Without a session the sign-in is asked anyway, so a second question afterwards
  would be pointless.
- **`prompt=none`** together with a request that would ask answers
  `error=account_selection_required` (OIDC Core §3.1.2.6).
- **`prompt=login` / `max_age`** still force a sign-in. That sign-in replaces the session as today, and no
  choice is shown.
- **Discovery** advertises `select_account` in `prompt_values_supported`.
- **Admin app:** the client editor gets an "Ask every time" toggle in Protocol.
- `idp-admin` never asks.

## Capabilities

### Modified Capabilities

- `oidc`: Discovery, Client settings, and a new Account choice requirement.
- `admin-api`: Client administration (`ask_every_time`).
- `admin-ui`: Client editor (the toggle).

## Dependencies

This change builds on **`client-consent`**. Its deltas are written against the text that change leaves
behind (Discovery's `prompt` list, Client settings, the admin API's client fields, the editor's Protocol
rows). Implement and archive `client-consent` first.

## Impact

- Migration `00004_ask_every_time` (three dialects): the column `clients.ask_every_time`, default 0.
- `backend/internal/oidc`: the client model and the authorize path.
- `backend/internal/auth`:
  - the flow gains a flag for "sign-in for one request, keep the browser's session" (design.md
    Decision 2)
  - completing such a flow creates a session without handing out its cookie
- `backend/internal/web`: a new template `choose-account.html` and its POST handler.
- `frontend`: the admin client editor row.
- Docs: `docs/users/applications.md` and the admin docs on clients.
