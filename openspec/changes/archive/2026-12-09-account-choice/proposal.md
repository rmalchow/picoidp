## Why

Since `remember-me` (S3, archived 2026-12-09) a browser can hold one **remembered sign-in**: alice
ticked "Remember me" once, and from then on every application she opens in that browser signs her in
**silently**. The sign-in page redirects to `/login/resume`, a small script signs a challenge with the
browser's key, and a moment later she is in Harbor as alice, without a single click.

That is right for the wiki. It is wrong for an application where the person regularly needs a
*different* identity than the one the browser remembers. The owner's examples:

- Harbor, where alice normally works as herself but sometimes has to push as the service account
  `deploy-bot`;
- a shared machine, where the remembered account is somebody else's;
- testing what another user sees.

Today the only way out is the × beside alice's card on the sign-in page, which *forgets* alice (and
ends all her sessions in this browser), after which she has to type her password again everywhere.
The shaping proposal `docs/proposals/sign-in-redesign` (§5, carried here as change S5 of its
`changes.html`, flow 5 of `flows.html`, the wireframe "Account choice (ask every time)" of
`pages.html`) names the answer:

> "Ask every time" (per client, or `prompt=select_account`) offers "Continue as alice" with its × (the
> remembered sign-in, resumed by signature) and "Use another account". Without a remembered sign-in,
> there is no choice: the sign-in page. … Nothing is swapped or restored.

`prompt=select_account` is the standard OpenID Connect request parameter for exactly this page (OIDC
Core §3.1.2.1: "The Authorization Server SHOULD prompt the End-User to select a user account"). The
client switch makes the idp behave as if the application always sent it.

This replaces the withdrawn change `client-ask-every-time`, whose "swap and restore" model (keep
alice's session aside in a cookie, sign in somebody else, put alice back afterwards) needed three extra
cookies, a restore hook in every page entry point and a special case in RP-initiated logout. Since
`per-app-sign-ins` (S2) and S3 that machinery is no longer needed: a sign-in without "Remember me"
already serves **one application only** and leaves the remembered sign-in alone.

## What Changes

### Words used below

- **Application**, **session**, **remembered sign-in**, **resume**, **card**, **×**: as S2 and S3
  define them. A session is one row of `sessions`, the sign-in of one browser to one application (a
  client such as `harbor`, the admin app, or My profile). The remembered sign-in is the browser's one
  "Remember me" entry; resuming it turns it into a session for an application after the browser
  signed a challenge with its key. The card is the remembered account drawn on the sign-in page
  (avatar, display name, username), a button meaning "Continue as alice"; the × beside it forgets
  alice in this browser.
- **A request that asks** (for the account): an authorization request (`/oauth2/authorize?…`) whose
  client has the new switch `ask_every_time` on, or whose `prompt` parameter includes
  `select_account`.
- **Account choice**: the page shown for a request that asks. It is the sign-in page `/login` in a
  different view: the application's band, the account cards, and a dashed card "+ Another account",
  nothing else.
- **Choice mark**: a short value `idp_chosen=…` that the idp adds to the request's return target
  **when the user answers** the choice: pressing a card (a same-origin, token-bound form post), or
  completing a sign-in for that request (typing a name is the choice). It says "in this browser,
  *this user* was chosen for *this very request*", so that the request is not asked again when it
  comes back after a resume, a step-up or an enrolment. Only the idp can make one (an HMAC under a
  key derived from the key encryption key); it is bound to the chosen user's id and to the request's
  `state`, `nonce` and code challenge, and it is valid for one hour. The authorization endpoint never
  makes one: a client fetching its own request with `curl` finds no mark to copy.

### The page

alice is remembered. Harbor asks every time. She opens Harbor:

```
┌──────────────────────────────────────┐
│ [logo] Harbor                        │   client band: who is asking
│ Sign in                              │   the page's usual heading (the theme's)
│ ┌──────────────────────────────┐ (×) │   card: "Continue as alice"
│ │ (A)  Alice Smith           › │     │   × : "Forget alice on this browser"
│ │      alice                   │     │
│ └──────────────────────────────┘     │
│ ┌ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─┐     │
│   +  Another account                 │   dashed card: a link to the name page
│ └ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─ ─┘     │
└──────────────────────────────────────┘
```

No name field, no passkey button, no "Remember me", no theme message, no sentence. The band already says which
application asks; the cards say what can be chosen (the owner's rule "clear from the situation, few
words", which S4 wrote into the requirement "Sign-in page wording").

- **Continue as alice** (the card): S3's Continue, unchanged. It resumes alice's remembered sign-in
  for Harbor by signature; if the browser already holds alice's valid session for Harbor, it uses that
  session instead (through the step-up page, which passes straight on when nothing is missing).
- **+ Another account**: the sign-in page for this request without the card
  (`/login?prompt=login&another=1`), with a chip "Back" at the top leading to the choice again (the
  owner's rule: the way back is the chip at the top). Without "Remember me" the new sign-in is for Harbor only, and alice stays remembered and is offered
  again next time. With "Remember me" ticked, the other account becomes the browser's remembered one
  and alice's ends (S3's rule).
- **×**: S3's forget, unchanged: alice's remembered sign-in and her sessions in this browser end, and
  the sign-in page follows.

Whichever is chosen, the request then goes on as usual (the effective requirement, a step-up, an
enrolment, the client gate, "Confirm it's you") and is **not asked again** within the same request.
A **new** authorization request from Harbor asks again.

### When there is no remembered sign-in

- The browser holds a valid **session for Harbor** (somebody signed in to Harbor earlier in this
  browser session, without "Remember me"): the account choice shows **that user's card** (no ×: there
  is nothing remembered to forget; the card posts a token-bound form, like the remembered card) and
  "+ Another account". The top bar already shows that user; without the switch the idp would use the
  session silently, so offering it as a card is the cautious version of today, not a new exposure.
- Nothing at all to offer: **the sign-in page**, as for any other request. Typing a name *is* the
  choice.

When both exist and are different users (alice remembered; `deploy-bot` signed in to Harbor a moment
ago without "Remember me"), both cards are shown: alice's with its ×, then deploy-bot's.

### What the authorization endpoint does

- A request that asks is answered from the browser's session for the client **only** when it carries
  a valid choice mark **for that session's user**. Otherwise, after the request's own checks, it
  redirects to `/login` with the request (no mark) as return target. `/login` then shows the account
  choice, or the sign-in page when there is nothing to offer.
- A request answered on a valid mark is answered exactly as a request that does not ask, and every
  page it sends the browser to (step-up, enrolment link, "Confirm it's you", the refusal page's
  sign-out) keeps the mark in its return target.
- **Forced sign-ins** (`prompt=login`, `max_age` exceeded, `max_age=0`, a passkey alone the client
  refuses) go to `/login?prompt=login` as today; the user types a name there, which is the choice, and
  the completed sign-in adds the mark for that user.
- A request that asks and whose return target, with `max_age` and a mark, would not fit the pending
  sign-in's limit on its return target (1024 bytes as the sign-in flow stores it, JSON with each `&`
  taking six bytes: about 950 characters of URL) is refused at once with `invalid_request` ("request
  too long"): otherwise the user would choose "Another account" and then meet "this sign-in link is
  too long".
- **`prompt=none`** (the silent check, no page allowed): a request that asks answers
  `account_selection_required` when the browser holds a session for the client, `login_required` when
  it holds none (remembered or not). `prompt=none select_account` together stays `invalid_request`, as
  every combination with `none` already is.
- **Discovery** lists `select_account` among `prompt_values_supported`.

### What S3's silent resume does

The sign-in page **never resumes by itself** for a request that asks, neither on `/login` nor on a
direct visit of `/login/resume`. The account choice takes the place of the silent resume for that
request. The card's Continue (a deliberate press) resumes as before.

### Administration

- New column `clients.ask_every_time` (false for every existing and new client; migration
  `00007_ask_every_time` in the three dialects).
- Admin API: the client field `ask_every_time`, settable on creation and by update, recorded in
  `client.update` like every other setting.
- Admin app: the client editor's Protocol group gets a third row, "Account choice", with the toggle
  "Ask every time".
- The built-in admin client (`idp-admin`) has no switch; it asks only when a request carries
  `prompt=select_account`, which the admin app never sends.

### Rejected

- **Swap and restore** (the withdrawn `client-ask-every-time`): see design.md Decision 9.
- **A separate page** `/oauth2/choose` or `/login/choose`: it would duplicate the card, its token-bound
  forms, the band and S3's decisions about remembered sign-ins, which already live in `/login`
  (design.md Decision 3).
- **The authorization endpoint making the mark** (this change's first draft): the client could read
  it from the endpoint's own redirect and skip the choice. A cookie for the mark (`__Host-idp_chosen`
  in the withdrawn change), a field in the pending sign-in flow, a server table, a time window:
  design.md Decision 4.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: added "Account choice for authorization" (which requests ask, the choice mark, `prompt=none`
  answers); modified "Discovery" (`select_account`), "Client settings" (the switch), "Sign-in for
  authorization" (the choice comes before the session is used; `select_account` honoured).
- `authentication`: added "Account choice on the sign-in page" (the view of `/login`); modified
  "Sign-in" (the name form is not shown in the account choice), "Resuming a remembered sign-in" (no
  automatic resume for a request that asks, also before the "own session → step-up" exception;
  Continue unaffected), "Remembered account on the sign-in page" (the card is also the first card of
  the account choice), "Cross-site request forgery" (the session card's token), "Pending sign-in flow"
  (`another=1` kept on the links back), "Sign-in page wording" (the account choice has no input, no
  full-width button, no theme message).
- `theming`: modified "Themed pages" (no theme message in the account choice).
- `directory`: added "Client account choice" (the column, its default, its audit).
- `admin-api`: modified "Client administration" (`ask_every_time`).
- `admin-ui`: modified "Client editor" (the Protocol row "Ask every time").

## Impact

- Migration `00007_ask_every_time.sql` in `backend/migrations/{sqlite,postgres,mysql}/`: one column.
- `backend/internal/directory` (`clients.go`, `objects.go`: the field, input, update, audit, the
  listing columns), `backend/internal/kek` (the purpose `idp/account-chosen`), `backend/internal/oidc`
  (`authorize.go`: the decision, verifying the mark, the length bound; `endpoints.go`: discovery; a
  helper telling whether a return target asks and one making a mark), `backend/internal/auth`
  (`remember.go` `DecideResume`: one more automatic condition, through a hook `Asks` wired in
  `internal/web/web.go` beside `App`), `backend/internal/web` (`pages.go`: the account choice view,
  the "Back" chip, the mark on sign-in completion; `resume.go`: the mark in `POST /login/continue`;
  new `POST /login/choose`; `enrol.go`: the mark on an enrolment link's completion; `admin.go`,
  `admin_objects.go`: the API field; `templates/login.html`, `login-password.html` and
  `static/idp.css`).
- Frontend admin app: `admin-api.ts`, `fields.ts`, `client-editor.ts` (the toggle), their specs.
- Docs: `docs/users/signing-in.md`, `docs/users/applications.md`, `docs/users/caveats-and-faq.md`,
  `docs/users/admin-app.md`, `docs/admin/operations.md` (upgrade notes), `deployment/README.md`
  (upgrade notes); CHANGELOG.
- Users notice: applications set to "Ask every time" (none after the upgrade) show the account choice
  instead of signing in silently.
