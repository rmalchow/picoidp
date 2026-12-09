## Context

### The authorization today, in the order of the code

`GET /oauth2/authorize` is handled by `backend/internal/web/oidc.go` (`authorize`), which hands every
decision to `oidc.Service.Authorize` (`backend/internal/oidc/authorize.go`). Its numbered steps today:

1. **Identify** the client and the redirect URI. Until both are known good, never redirect.
2. **Validate** the rest (PKCE, `openid` in the scope, `prompt=none` alone, …), keep the granted
   scopes, compute the client's effective sign-in requirement (S1) and refuse an unmeetable one.
3. **Sign-in needed?** The browser's session *for this client* (S2) is looked up. A request that asks
   for the account (S5) is answered from it only with a valid choice mark. Then: no session or a
   forced sign-in → `/login`; session short of the requirement → step-up or enrolment (S1).
4. **Client gate**: not admitted → the 403 page.
5. **Built-in admin client**: no proof in the last 5 minutes → "Confirm it's you".
6. **The code**: a new row in `grants`, redirect with `code`, `state`, `iss`.

Consent becomes the new step 6, the code moves to step 7. That is what flow 8 of
`docs/proposals/sign-in-redesign/flows.html` draws: after "account choice, sign-in, upgrade, gate,
proof", before "code".

### A walk through the whole thing

alice uses **Notes** (`notes`), a client the owner just created, so `implicit_consent` is off.

1. **Monday, laptop.** Notes sends alice to `/oauth2/authorize?client_id=notes&scope=openid profile
   email&…`. She signs in (password and authenticator code). The gate admits her. Her stored consent
   for Notes: none. The response is the **consent page**: Notes's band, ↓, her card, the rows "Name"
   and "Email", Deny and Allow. She presses **Allow**. The idp stores `alice · notes · "email openid
   profile" · Mon 09:14`, records `consent.grant`, and redirects to Notes with a code.
2. **Tuesday, phone**, without "Remember me". A new session for Notes on the phone (S2: a session is
   per browser and application). The stored consent covers `openid profile email`: **no page**, a code.
3. **Wednesday.** Notes ships "offline mode" and now asks `openid profile email offline_access`
   (Notes is allowed `refresh_token`). The stored consent lacks `offline_access`: the page again,
   rows "Name", "Email", "Stay signed in". Allow stores `email offline_access openid profile`.
4. **Thursday.** Notes's single-page front end renews silently with `prompt=none`. Covered: a code,
   no page. (Had alice never allowed Notes, the answer would be `error=consent_required`.)
5. **Friday.** alice opens My profile › Security › "Allowed apps", sees Notes with its three icons,
   and presses **Revoke**, then confirms. Her consent is gone, and so is every grant she holds at
   Notes: Notes's next refresh gets `invalid_grant`, its next userinfo call 401. Her session for
   Notes in the laptop browser stays; the next time Notes sends her to the idp, she sees the consent
   page again.

GitLab, meanwhile, existed before the upgrade, so it is implicit: nobody using it ever sees any of
this.

## Goals / Non-Goals

**Goals**

- A user sees, once per application, what it gets, and agrees or refuses.
- The answer is remembered per user and application, and asked again only when the application wants
  more.
- The user can take it back in My profile, and taking it back stops the application.
- Nothing changes for existing deployments until an administrator decides it should.

**Non-goals**

- **Per-scope choices** ("Allow email but not name"). The application asked for a set and either
  gets it or is denied. Partial grants confuse most relying parties more than a clean
  `access_denied`; OIDC leaves them optional.
- **Administrators listing or resetting users' consents.** The audit trail shows `consent.grant` and
  `consent.revoke`, findable from the user and from the client. A list can come later if anyone asks.
- **Consent for `client_credentials`**: there is no user to ask.
- **Consent wording per theme or per language.** The rows are fixed, like the other sign-in pages.

## Decisions

### 1. Remember a set of effective scopes per user and client

The table (`00008_consent`):

```
consents
  user_id     FK users   ON DELETE CASCADE
  client_id   FK clients ON DELETE CASCADE
  scope       space-separated, sorted: "email offline_access openid"
  granted_at  when the set last grew
  PRIMARY KEY (user_id, client_id), index on client_id (for the cascade and the audit look-ups)
```

alice and Notes (allowed `refresh_token`, sends no groups):

| Request scope | Stored before | Asked? | Stored after Allow |
|---|---|---|---|
| `openid email` | nothing | yes | `email openid` |
| `openid email` | `email openid` | no | unchanged |
| `openid profile` | `email openid` | yes, rows Name *and* Email | `email openid profile` |
| `openid email offline_access` | `email openid profile` | yes | `email offline_access openid profile` |
| `openid email groups` | `email openid profile` | no: `groups` is not effective (Decision 2) | unchanged |
| `openid calendar` | `email openid profile` | no: `calendar` is unknown and dropped today | unchanged |

**The page lists every effective scope of the request, not only the new ones.** A user deciding about
an application should see the whole picture; "Notes now also wants: Stay signed in" reads oddly
without context. Allow stores the union, so a request for less never takes anything away.

Rejected:

- **A boolean "consented".** The application could widen its request silently after the first yes.
- **One row per scope.** The union becomes an "insert if missing" per scope, which this codebase
  avoids (no upserts across three dialects, `backend/migrations/README.md`), and the profile list
  would need a grouping query. One string, read and rewritten under a row lock, is simpler (Decision 15).
- **Consent per session** (ask once per browser). A consent is a statement by the user about an
  application, not about a browser. Decision 13 walks through why S2's per-application sessions do
  not change this.

### 2. Effective scopes: what the application would actually get

`groups` is a known scope (`backend/internal/oidc/claims.go`) and is granted whether or not the
client sends groups; `oidc` › Claims by scope then simply omits the claim. Judging consent on the
granted scopes would open a hole that the second review of the withdrawn change found:

1. `crm` has "Send groups claim" off and asks `openid groups`.
2. The page shows no "Groups" row (nothing would be sent), alice allows, and the idp stores `groups
   openid`.
3. An administrator switches "Send groups claim" on. alice's group memberships now flow to `crm`, and
   she was never shown a "Groups" row.

So comparison, display *and* storage use the **effective scopes**: the granted scopes minus `groups`
while the client does not send groups. In step 2 the idp stores `openid`; after step 3 her next
sign-in shows the page with "Groups", and the check at use (Decision 9) refuses `crm`'s refresh of
the old grant, whose effective scopes now include `groups`.

`offline_access` is already dropped from the granted scopes when the client is not allowed
`refresh_token`, so it never needs a rule of its own.

### 3. Where the step sits: last before the code

Order, with the `prompt=none` answer of each step:

| Step | Shown to the browser | With `prompt=none` |
|---|---|---|
| unmeetable requirement | – | `access_denied` |
| account choice (S5), no valid mark | `/login`, account choice | `login_required` or `account_selection_required` |
| no session for the client, forced sign-in | `/login` | `login_required` |
| upgrade: step-up or enrolment (S1) | `/login/mfa`, the enrolment page | `login_required` |
| client gate | 403 page | `access_denied` |
| `idp-admin` proof | "Confirm it's you" | `login_required` |
| **consent** | **consent page** | **`consent_required`** |
| code | redirect with `code` | redirect with `code` |

Why last:

- **After the gate.** Asking bob for consent to `wiki`, then refusing him with the 403 page, would be
  a question whose answer does not matter. It would also tell him, before the refusal, what `wiki`
  would have received.
- **After the upgrade.** The page names the user and is answered by them; it should be answered by a
  session that already meets the application's requirement. Otherwise a user could Allow on a
  password-only session and then fail the step-up, leaving a consent stored for a sign-in that never
  happened.
- **After the account choice.** The page shows the card of the chosen account; choosing comes first.

### 4. Existing clients become implicit; new clients ask

The migration turns the switch **on for every client that exists at upgrade time**, and new clients
get it **off**.

On id.rand0m.me this means GitLab, Harbor and Matrix keep signing in without a new page the morning
after the upgrade, and their users' existing refresh tokens keep working (the check at use applies only
to clients that ask). The owner then switches a client off on purpose.

Rejected:

- **Everything asks after the upgrade.** Every user of every existing application sees a page they
  did not expect, for applications the owner set up for them; and every existing grant would be
  refused at its next refresh, because no consent row stands behind it (Decision 9). That is a
  mass sign-out disguised as a feature.
- **New clients implicit by default.** Then the feature is opt-in, and the clients that most need it
  (set up quickly for somebody else) are the ones that never get it. A visible default is the
  cautious one: an administrator who finds the page unnecessary switches it off in one click.

**Switching an existing client from implicit to asking** asks every user at their next sign-in, and
refuses existing grants of users who hold no consent at their next refresh (bob's GitLab refresh token
of last month has no consent row behind it). That is deliberate: without the check, the old grant
would refresh for up to 90 days unconsented, and bob could not even revoke it, since there is no row to
list. The admin docs and the CHANGELOG say so.

**Switching a client to implicit** keeps its stored consents (they matter again if it is switched
back) and simply stops asking and checking.

The SQL, with booleans as each dialect spells `send_groups`:

```sql
-- sqlite (transactional DDL: both statements or neither)
ALTER TABLE clients ADD COLUMN implicit_consent INTEGER NOT NULL DEFAULT 0;
UPDATE clients SET implicit_consent = 1;

-- postgres (transactional DDL)
ALTER TABLE clients ADD COLUMN IF NOT EXISTS implicit_consent BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients ALTER COLUMN implicit_consent SET DEFAULT FALSE;

-- mysql (MariaDB commits every DDL statement on its own)
ALTER TABLE clients ADD COLUMN IF NOT EXISTS implicit_consent BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients ALTER COLUMN implicit_consent SET DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS consents (… CONSTRAINT consents_user_id_fk …, CONSTRAINT consents_client_id_fk …);
```

On MariaDB "add with `TRUE`, then change the default" replaces "add with `FALSE`, then `UPDATE`".
The reason is the re-run rule of `backend/migrations/README.md`: a failure after the first statement
leaves the column added and the version unrecorded, and the next start runs the file again. With the
`UPDATE` form, the re-run would turn on a client created in between by a replica still running the
old binary; with the default form, every statement is a no-op or idempotent on a re-run, and the
schema ends the same from any point. PostgreSQL uses the same two statements for symmetry. SQLite
cannot change a column default, so it uses the `UPDATE`, which is safe there because its DDL is
transactional. The Go side writes `implicit_consent` explicitly on every create, so the database
default is only a safety net.

**Development.** `dev-rp` registers itself at every start (`backend/cmd/rp`, `register`), after the
migrations. On a fresh database it would be created asking; it registers with `implicit_consent` on,
so the end-to-end runs that drive it are unchanged. The seed's clients (`backend/scripts/seed`) keep
the default and ask, so the page can be tried in the dev stack. The test fixtures that create clients
for the existing oidc and web tests create them implicit, so that every existing test keeps its
meaning; the consent tests create asking clients explicitly.

### 5. `idp-admin` never asks

The admin app is part of the idp. Asking a user to consent to the identity provider's own
administration is meaningless, and its access is governed by ACLs anyway. It keeps its own "Confirm
it's you" step and carries no `implicit_consent` field, as it carries no `ask_every_time`.

### 6. `prompt` handling

| Request | Client asks, consent covers | Client asks, consent missing | Client implicit or `idp-admin` |
|---|---|---|---|
| no `prompt` | code | page | code |
| `prompt=consent` | page | page | code |
| `prompt=none` | code | `consent_required` | code |
| `prompt=none consent` | `invalid_request` (existing rule: `none` alone) | same | same |
| `prompt=login consent` | forced sign-in, then page | forced sign-in, then page | forced sign-in, then code |

- **`prompt=consent`** is OIDC Core §3.1.2.1: "The Authorization Server SHOULD prompt the End-User for
  consent before returning information to the Client." The page shows all effective scopes; Allow
  stores the union, which usually changes nothing and then records nothing.
- **`prompt=consent` on an implicit client is not asked.** Rejected: honouring it. For an implicit
  client the stored consent is never checked, so Allow would store a row that changes nothing, and
  Deny would refuse one request while the next request without `prompt=consent` gets a code. A
  question whose answer has no lasting effect is worse than none. The administrator who marked the
  client implicit has answered for its users; the "SHOULD" leaves room for that. The Consent
  requirement records it as a "Deviation:" so it is not mistaken for an oversight.
- **`prompt=none`** with the page due answers `consent_required` (OIDC Core §3.1.2.6) on the redirect
  URI. It comes after every other `prompt=none` error of Decision 3, so `login_required` still wins
  when there is no session.
- **Discovery** adds `consent` to `prompt_values_supported`: `none`, `login`, `select_account`,
  `consent`.

### 7. The page: the situation says it

The wireframe "Consent" of `pages.html`, under the owner's rule of 2026-12-09 ("do not rely too much on
explanations and words. make sure it is clear from the situation what is asked / shown"), which
`authentication` › Sign-in page wording already makes normative.

Top to bottom:

1. **The client band**, exactly as on every page of the request (`authentication` › Client band):
   logo or generic icon, display name, read "Signing in to Notes".
2. **↓**, decorative, hidden from assistive technology. Band, arrow, card: "this goes to that".
3. **The user's card**: avatar or initial, display name, username, as on the account choice and the
   403 page. It is not a control: there is nothing to choose here.
4. **One row per effective scope except `openid`**, in a fixed order, each an icon (hidden from
   assistive technology) beside a word or two:

   | Scope | Icon | Row |
   |---|---|---|
   | `profile` | person | Name |
   | `email` | envelope | Email |
   | `groups` (effective only while the client sends groups) | people | Groups |
   | `offline_access` | ↻ | Stay signed in |

   `openid` has no row: the card *is* the identity the application gets. A request for `openid` alone
   shows band, arrow, card and the buttons, and nothing else. The application still learns that alice
   exists and gets her stable id, so it is still asked.
5. **Deny and Allow** side by side, one form, Allow the primary (filled) button on the right. This is
   the second exception, beside the account choice, to "the primary action is the full-width button
   under the input": there is no input, and the question has two equal answers.

A **heading** read only by assistive technology, "Allow Notes?", so that a screen reader announces the
question the eye reads from the layout; the page's `<title>` is the same text, so the browser tab says
it too. `authentication` › Sign-in page wording names this as part of the consent page's exception. No theme message, no sentence. The page top bar keeps its
account menu (`authentication` › Page top bar), since the browser holds a session for Notes; its "Sign
out" is the way out for a user who sees somebody else's card.

Rejected:

- **"Not you?" under the card**, as the withdrawn change had. The wireframe has none, and the
  sign-in pages already have the chip for "not this name". On the consent page the user has just
  signed in or resumed; a wrong card means a shared browser, and the top bar's "Sign out" (then the
  sign-in page's × on the remembered card) handles that. A third way to switch accounts, on a page
  that is about something else, is one way too many.
- **Showing the values** ("Email: alice@example.org", the group names). It is the most concrete form
  of "show the thing", but group lists get long, it puts personal data on a page that may be
  screenshotted for a support ticket, and the card already shows name, username and picture.
- **A sentence per scope** ("Your name, username and profile picture"), as the withdrawn change had.
  Replaced by the icon rows under S4's rule; the accessible names carry the words a screen reader
  needs ("Name, username and picture", "Stay signed in while you are away").
- **Checkboxes per scope.** See Non-goals.

### 8. The form: `POST /oauth2/consent`, answered as the authorization would be

The page is the 200 response of `GET /oauth2/authorize`. Its one form posts to `POST /oauth2/consent`
with three fields:

- `csrf`: **the form token bound to the browser token**, the one the sign-out form and S5's session
  card carry (`authentication` › Cross-site request forgery). Every sign-in in another tab issues a
  new browser token, so the token of a consent page loaded before it no longer matches (see the
  checks below for what follows).
- `request`: **the authorization request, sealed** with `kek.Keyring.Seal` under a new purpose
  `idp/consent-form`, valid for one hour. Sealed means encrypted and authenticated: the browser
  carries it but can neither read nor change it. Inside:
  - the request the code's `stepUpURL` is built from: the canonical request **with its `max_age`**,
    plus the choice mark `idp_chosen` when the request was answered on one (Decision 13). Not the
    bare `canonicalOf()` value, which drops `max_age`: a page left open past `max_age` must lead to
    a forced sign-in, not to a code,
  - the id of the session the page was shown to (the browser's session for the client) and its user,
  - the effective scopes the page showed.
- `answer`: `allow` or `deny`, the button pressed. A missing or unknown value counts as Deny.

The handler checks, in this order:

| Check | Fails → |
|---|---|
| cross-origin (`Sec-Fetch-Site`, `Origin`) | 403 |
| the seal authenticates (`kek.Open`, or else `kek.OpenStale` to tell "expired" from "forged") | forged, altered, other key or purpose: 403 |
| the browser holds no valid session for the client other than the sealed one | 403 |
| the seal has not expired | 303 to the sealed request (with `max_age`, without `idp_chosen`) |
| `csrf` matches the browser token | while the browser's session for the client is still the sealed one: 303 as above; otherwise 403, expired form |

`oidc.Service.Answer` maps every error of `kek.Open` that `OpenStale` does not explain as expiry to
one `ErrConsentForm`, so no error text from the keyring reaches a page.

**Why a 303 for the stale cases.** A seal that still authenticates was made by the idp for this very
form; only its age or the browser token's rotation is wrong. alice who left the page open over lunch,
or signed in to the wiki in another tab as herself, did nothing wrong. Sending her back to the request
(`GET /oauth2/authorize?…`, with `max_age`, so a sign-in that is now too old is forced) re-asks the
current question with a fresh form, and stores nothing. `idp_chosen` is dropped from that redirect:
the redirect is not the user's answer to an account choice (`oidc` › Account choice for authorization:
no response of the authorization flow makes a mark except on the user's answer), and a request that
asks for the account simply asks again. Forged seals, a different session for the client, and a
token mismatch with the sealed session gone stay 403: there the form is not alice's current one.

**Deny** is answered as soon as these checks pass: redirect to the sealed redirect URI, while the client
still registers it, with `error=access_denied`, `state` and `iss`. Nothing is stored and nothing taken
away; a stored consent from earlier stays (Revoke in My profile is the way to take back). Deny does not
re-run the authorization: refusing needs no session, gate or requirement, and re-running would turn a
"no" into a sign-in page when the session ended meanwhile.

**Allow** is answered **as `GET /oauth2/authorize` would answer the sealed request right now, with the
consent question taken as answered**. `Authorize` gets a parameter for that instead of a second code
path, so every check runs again: client, redirect URI, session, `max_age`, account choice mark,
requirement, gate, proof.

- That answer is **a code**:
  - **Allow**: when stored ∪ shown covers the request's effective scopes *now*, the union is stored,
    `consent.grant` recorded if it grew, and the code issued, all in one transaction. When it does
    not (an administrator switched "Send groups claim" on while the page was open), the answer is
    the consent page again, now with "Groups". Allow never stores a scope the user was not shown.
- That answer is **anything else**: the session ended (→ `/login` with the request), `max_age` passed
  (→ `/login` with `prompt=login`), the requirement tightened (→ step-up), the gate now refuses (→ 403
  page). It is given as is, and nothing is stored.

**Pages answering the post** are pages of the sealed request's client: `pageApp` in
`backend/internal/web/web.go` gives `/oauth2/consent` no application up front (like
`/oauth2/authorize`), and the shared render sets the page's application and return target from the
sealed request, its mark included, so the client band, the theme (`theming` › Theme of a page) and the
top bar's account menu with its "Sign out" (`authentication` › Page top bar) are those of the request.

**Two tabs**, the case the session binding is for. alice's consent page for Notes is open in tab 1. In
tab 2 she signs in as bob (say, for wiki). That sign-in issued a new browser token, and ended alice's
sessions in this browser (`authentication` › Sessions: another user's sign-in ends them). She presses
Allow in tab 1: the `csrf` token was made for the old browser token and the sealed session is gone, so
the post is refused with 403, and nothing is stored for alice or for bob. Had bob signed in for Notes
itself, the browser's session for Notes would be bob's, not the sealed one: 403 as well. Had she
signed in to the wiki *as alice*, her session for Notes would still be the sealed one: a 303 back to
the request, which asks her again with a fresh form.

Rejected:

- **Allow redirects back to `GET /oauth2/authorize`**, which would then find the consent. That loops
  with `prompt=consent`, which asks on every GET, and it needs the stored consent to exist before the
  code is issued, outside the code's transaction.
- **Plain hidden fields** (`client_id`, `scope`, …). Anybody could post another scope list and have it
  stored as allowed; the form token stops other sites, but not a user's own browser extension or a
  confused deputy. The seal makes "what the page showed" the only thing Allow can store.
- **A server-side pending row per page view** (a `consent_requests` table). It would work, but a table
  and a purge for something a sealed value carries in the form is the kind of addition AGENTS.md asks
  to justify; the seal costs nothing to store.

### 9. Checked at use

The client gate is checked at the authorization *and again* at every code exchange, refresh, userinfo
request and introspection (`oidc` › Client gate); S1 does the same for the sign-in requirement (flow 9).
Consent joins them, for clients that ask:

| Use | Consent no longer covers the grant's effective scopes |
|---|---|
| code exchange | `invalid_grant` (and, as for every failed exchange, the grant ends) |
| refresh | `invalid_grant`; the grant stays |
| userinfo | 401, `WWW-Authenticate: Bearer error="invalid_token"` |
| introspection | `{"active": false}` |

**Whose consent, for which scopes.** For a code or refresh token: the grant's client and the grant's
scopes. For an access token at userinfo or introspection: the token's **audience** (`aud`, the client
it was issued to) and the token's own `scope` claim, whichever client calls. Introspection is open to
every confidential client, so judging the *caller* would be wrong: `wiki-api` (implicit) introspecting
alice's access token of Notes must see `{"active": false}` once alice revoked Notes, whatever
`wiki-api`'s own setting. "Effective at that time": those scopes minus `groups` while that client
does not send groups, as the client stands now.

**A refused refresh keeps the grant.** The refusal says "not now", not "never": bob's GitLab grant
refused because GitLab was switched to asking works again once bob allows GitLab at his next sign-in.
Ending the grant on refusal would gain nothing (the refusal repeats until consent covers it) and would
make the order of "refresh, then sign in" matter. A refused *code exchange* still ends its grant, as
every failed exchange does (`oidc` › Authorization code); a code lives 60 seconds anyway. Revoke ends
grants explicitly (Decision 10).

Three cases this settles:

- **Revoked.** Revoke ends the grants (Decision 10), so refresh stops anyway; the check makes
  userinfo and introspection stop *at once* for an access token Notes still holds, instead of after
  its 5 minutes.
- **Switched from implicit.** bob's GitLab grant made last month has no consent behind it. GitLab's
  next refresh is refused, and his next sign-in asks him (Decision 4). Once he allows, the old refresh
  token works again.
- **Groups switched on.** `crm`'s grant of `openid groups` was effectively `openid`; now it is
  effectively `openid groups`, which alice never allowed: refused until she is asked.

What the check cannot stop: an access token (a JWT) that a resource server validates on its own,
without calling userinfo or introspection, stays valid until it expires (5 minutes by default). That
is the same limit the gate has today.

The cost is one primary-key lookup in `consents` on those paths, and only for clients that ask.

### 10. Revoke: the consent and the grants go, the sessions stay

`DELETE /api/me/consents/{id}` (`{id}` the client's object id, as the list gives it and as the admin
API names clients) deletes the consent and revokes **every grant of that user at that client**, online
and offline, in every browser, in one transaction with `consent.revoke`.

- **Grants go**, because withdrawing consent while the application keeps a working refresh token
  would be a lie: it would go on reading the claims for up to 90 days.
- **Sessions stay.** A session is the user's sign-in at the idp for that application, not something
  the application holds. With the consent gone, the next authorization from that session reaches the
  consent step and asks; nothing slips through. Ending the sessions too would sign the user out of
  the idp for that application in every browser, which is what "Sign-ins" in the same Security section
  is for, and it would turn a privacy decision into an unexpected sign-out. Rejected for that reason.
- **No recent proof** ("Confirm it's you") is needed, unlike removing a factor (`profile` › Removal
  after a recent proof): revoking only takes access away, and an attacker holding the session could
  at worst make the user see the consent page once more.
- **Only clients that ask are listed or revocable.** A consent stored for a client later switched to
  implicit stays in the table (it counts again if the client is switched back) but is not listed, and
  `DELETE` answers 404 for it. Rejected: listing it. Its Revoke would end the grants, but the very
  next sign-in would get a code without asking, since the client never asks. A button that looks like
  it withdraws consent and does not, is the lie Decision 6 avoids too.

### 11. My profile: Security › "Allowed apps"

The list goes into **Security**, under its own heading "Allowed apps", after "Sign-ins":

```
Allowed apps
  [logo] Notes        👤 ✉ ↻    since 9 Dec 2026     Revoke
  [logo] Team wiki    👤 ✉      since 2 Dec 2026     Revoke
```

Each entry: the logo or the generic application icon, the name, one icon per consented scope except
`openid` (the consent page's icons, each named to assistive technology by its row's words), when the
set last grew, and **Revoke**, which asks for confirmation ("Revoke Notes?", Revoke / Cancel). With
none, the section says so in one line.

Rejected: **My apps**, the launcher. Its tiles show only clients with a launch URL that the gate
admits; an allowed application may have neither, and a launcher tile with a destructive action on it
mixes "open" with "take back". Security already holds the things a user ends: sign-ins, remembered
browsers, factors.

### 12. Audit

- `consent.grant`: recorded only when the stored set grows. An Allow under `prompt=consent` that adds
  nothing records nothing, so the trail shows decisions, not page views. Detail: the scopes after and
  the scopes added.
- `consent.revoke`: on Revoke. Detail: the scopes withdrawn.
- Both name the user as actor and as target and the client as related object, so the admin audit
  listing finds them from the user and from the client (`admin-api` › Audit listing already lists
  events "targeting or related to" an object).
- A consent that ends because its user or client is deleted records nothing of its own; the deletion
  is the event.

### 13. Interplay with S2, S3 and S5

- **S2, a session per application.** A consent belongs to user and client, not to a session. Walk:
  alice allowed Notes on her laptop; on her phone a new session for Notes is made; the consent covers
  the request: no page. Signing out of Notes (RP logout, or ending its entry under "Sign-ins") leaves
  the consent alone; the next sign-in to Notes gets a code without the page.
- **S3, remembered sign-in.** A resume turns the remembered sign-in into a session for the requesting
  application; consent is judged after it, on the user, exactly as after a typed sign-in. Walk: alice
  is remembered; Notes, never allowed, sends her to the idp; `/login` resumes her silently; the
  request comes back and shows the consent page. Once allowed, the next resume for Notes leads
  straight to a code: "no page to click" (flow 1's first case) holds again.
- **S5, account choice and its mark.** The sealed request carries the request with its `max_age` and
  its `idp_chosen`, and Allow re-judges it, so a mark made when alice pressed her card is still
  honoured after Allow and the account choice is not shown a second time. Walk: Harbor asks every time
  and asks for consent; alice presses her card; the request returns with her mark; the consent page
  shows her card; Allow; the re-judged request is answered on the mark: a code. The mark and the seal
  each last one hour but start at different moments: the mark when she pressed her card, the seal
  when the consent page was served, a little later. So:
  - Allow within the hour of both: a code.
  - Allow after the mark expired but within the seal's hour: the re-judged request has no valid mark,
    so the answer is the account choice (`/login` with the request), a "something else" answer;
    nothing stored. She presses her card again, and the consent page comes back.
  - Allow after the seal expired (the mark has too, being older): a 303 to Harbor's request without
    `idp_chosen` (Decision 8), which starts with the account choice again; nothing stored.

  The mark never reaches the client (`oidc` › Account choice for authorization).
- **S1, the upgrade.** Comes before the consent step (Decision 3). A step-up answered while the
  consent page's post re-judges the request (the requirement tightened meanwhile) is a "something
  else" answer of Decision 8: given as is, nothing stored, and the request asks for consent again
  after the step-up.

### 14. Administration

- The client editor's Protocol group gets a fourth row: **"Implicit consent"**, one toggle, labelled
  beside it like "Ask every time", in the same place whether viewed or edited. Off by default on the
  create page.
- The admin API carries `implicit_consent` on every client answer, `false` unless created with `true`,
  settable on creation and update, recorded in `client.create`'s detail and in `client.update` like
  the other settings.
- No admin view of users' consents (Non-goals).

### 15. Storing under concurrency

Two tabs of alice allow Notes at the same moment, one for `openid email`, one for `openid profile`.
The store first **locks the user's row**: `SELECT id FROM directory_objects WHERE id = <alice's id>
AND kind = <user> FOR UPDATE` (`lockUserRow` in `backend/internal/directory/consents.go`; every user
has exactly one row in `directory_objects`, the table that holds every folder, user, group and client;
SQLite's immediate transaction already holds the write lock, so the clause is dropped there). It then
reads the consent row, computes the union in Go, and inserts or updates it. The second
transaction waits on the user's row, then finds the first one's result. Result: `email openid
profile`, two `consent.grant` events, nothing lost, and no primary-key race on the first insert, since
the lock is on a row that always exists. Revoke takes the same lock before deleting the consent and
the grants, so a Revoke and an Allow of the same user never interleave. No upsert, per the
conventions table.

**Lock order.** Every transaction that touches consents takes the user's `directory_objects` row
first, then the `consents` row, then (a revoke, or a code issued together with its consent) rows of
`grants`. One order everywhere means two such transactions never wait on each other in a cycle.

**The union is judged again inside the transaction.** The authorization reads the stored consent
before its transaction, to decide whether to show the page. Between that read and the lock, a Revoke
in another tab can delete it: alice had `openid groups` stored, the client has since switched "Send
groups claim" on, her sealed page showed `openid profile`, and stored ∪ shown covered `openid profile
groups` when read. If the Revoke lands first, the union under the lock is `openid profile` alone. So
`StoreConsent` returns the stored set after the union and the authorization checks it covers the
effective scopes inside the transaction; when it does not, the transaction rolls back (no consent, no
code) and the consent page is shown again.

## Risks / Trade-offs

- **A new page in the flow** for new clients. Relying parties that renew silently in an iframe with
  `prompt=none` get `consent_required` until the user has allowed them once interactively. That is
  what the standard intends; their libraries handle it by falling back to a full redirect.
- **Switching a client from implicit to asking ends grants** without consent at their next refresh.
  Intended (Decision 4); documented in the admin docs and the CHANGELOG, since an administrator may
  expect only "a page from now on".
- **Access tokens validated locally** outlive a revocation by up to their lifetime (Decision 9).
- **Rows are fixed and English**, like every other sign-in page.
- **Every existing client becomes implicit**, including one an administrator would have wanted to
  ask. Switching it is one click per client, on a handful of clients on every known deployment.

## Migration Plan

1. Migration `00008_consent` in all three dialects: the column (on for existing rows, off as the
   default), the table. Up only.
2. The deploy needs nothing else; behaviour is unchanged for existing clients.
3. Rollback, as for every migration here: restore the backup and run the previous image. The previous
   binary refuses a database at version 8, by the "newer schema refused" rule.

## Open Questions

None for the owner. Points a reviewer may want to weigh, with the choice made:

- `prompt=consent` on implicit clients is not asked (Decision 6).
- Revoke keeps sessions (Decision 10).
- The seal lasts one hour like the choice mark, but they start at different moments; Decision 13
  walks through each order of expiry.
- Stale forms whose seal still authenticates get a 303 back to the request rather than a 403
  (Decision 8).
