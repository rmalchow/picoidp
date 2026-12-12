## Context

### What exists

PicoIDP's OpenID Connect provider is its own code, no library (`backend/internal/oidc`). The parts this change
touches:

- **Machine endpoints.** `Service.Mount` (`oidc/endpoints.go`) registers `/.well-known/openid-configuration`,
  `/oauth2/jwks`, `/oauth2/token`, `/oauth2/userinfo`, `/oauth2/revoke` and `/oauth2/introspect`: no session
  cookie, CORS for any origin without credentials, form bodies of at most 64 KiB (`form()`), JSON answers with
  `Cache-Control: no-store`, errors as `{"error": …, "error_description": …}` (`answer()`, `protoError`). The
  discovery document is a hard-coded map built once (`discoveryDocument`).
- **The token endpoint.** `handleToken` parses the form, `authenticate()` identifies the client (a confidential
  client by secret, by Basic or by form; a public one by `client_id` alone), and `token()` checks the grant type
  against the package's `grantTypes` slice (`authorization_code`, `refresh_token`, `client_credentials`), then
  `c.Allows(gt)` (the client's space-separated `grant_types` column contains it), then switches to
  `exchangeCode`, `refresh` or `clientCredentials`. A refusal is logged by `refused()` with the grant type only
  when it is one in `grantTypes`.
- **Grants.** One row of `grants` (`oidc.go`, struct `grant`) is one *sign-in* of one user to one client: it holds
  the authorization code's hash while fresh (`code_hash`, `code_used_at`), then the hash of the current refresh
  token (`refresh_hash`), the scope, the `nonce`, and what the session that made it knew: `session_id`,
  `auth_time`, `amr` (the methods, `pwd otp mfa`) and `factors` (the factor kinds, `password totp`). A grant
  without `offline_access` in its scope is *online*: `grantAlive()` (`grants.go`) refuses it once its session is
  no longer valid; one with `offline_access` is *offline* and outlives the session. `EndSession`, the
  `UserInactive`, `PasswordlessOff` and `CredentialChanged` hooks (`oidc.go` `New`) delete grants by session, by
  user or by factor.
- **The authorization endpoint** (`oidc/authorize.go` `authorize()`, called from `web/oidc.go`) decides a request
  in steps: identify the client and redirect URI; validate parameters; compute the client's *effective
  requirement* (`requirementFor`: the server's sign-in setting tightened by the client, e.g. "a second factor,
  passkey only"); decide whether a sign-in is needed, forced, a *step-up* (the session lacks a second factor the
  user holds: `/login/mfa`) or an enrolment (the user holds none: a page linking to `/login?enrol=…`); the
  *client gate* (`Admitted`, `gate.go`: the client admits the users, groups and folders listed on it); the admin
  proof; consent (`consent.go`); then `codeWithConsent` stores the consent and the code in one transaction.
- **Per-application sessions.** A browser holds one session per application: My profile, the admin app, or a
  client (spec `authentication`, Session per application). The application of a sign-in is read from its
  *return target*, the `return` parameter of `/login` (`web/policy.go` `appOf`): the client named by `client_id`
  when the target is `/oauth2/authorize?…` of a known client, My profile otherwise. `requirementOf` reads the
  requirement the same way; `web/theme.go` reads the client for the theme (`pageClient`) and for the band naming
  the client on the sign-in card (`pageRequest`, `clientBand`). All four go through `authorizeQuery(ret)`,
  which accepts only the path `/oauth2/authorize`.
- **Codes the user types.** The mail code (`auth/codes.go`) is eight characters `kp7m-x2ae`, taken in two boxes
  of four on `/login/code` (`web/templates/code.html`), spread over both boxes by `static/code.js`, whose alphabet
  is hard-coded (`[^23456789abcdefghjkmnpqrstuvwxyz]`).
- **The throttle** (`auth/throttle.go`) is in memory, per replica. `Attempt(account, addr)` counts failures per
  account key and per address key: five free, then a delay of 1 s doubling up to a cap (15 minutes for an
  address), forgotten 15 minutes after the delay ran out; `Succeeded` takes an attempt back. `Rate(key, limit,
  per)` is a fixed window (30 names a minute per address for the first sign-in page, `NameRate`).
- **The grant type in the admin app** already exists as a disabled toggle "Device flow" whose value is
  `urn:ietf:params:oauth:grant-type:device_code` (`frontend/projects/admin/src/app/fields.ts`), and the
  `admin-ui` spec says it is shown as not supported.

### The agreed shape (roadmap proposal, item C)

The shaping proposal `docs/proposals/roadmap/` fixed: `POST /oauth2/device_authorization`; a device code of 32
random bytes stored hashed; a user code of 8 letters without vowels or look-alikes, `XXXX-XXXX`, 10 minutes,
stored hashed; interval 5 s with `slow_down`; a `/device` page with the code (also from
`verification_uri_complete`), the normal sign-in with the client gate and the client's MFA requirement, then a
confirmation that is **always** shown, naming the application with its logo, with a phishing warning; a wrong
code reveals nothing; guesses throttled per IP; the grant type opt-in per client; public clients allowed; the
result a normal `grants` row. This design keeps all of that and settles what the shaping left open. Where it
departs, the section says so (collected under "Deviations").

## Goals / Non-Goals

**Goals:** a CLI or TV signs in through a code typed on another device, under exactly the rules a browser
sign-in to the same client is under (requirement, gate, consent, lifetimes, revocation); the person confirming
cannot be rushed past the question "did you start this?"; nothing new to configure.

**Non-Goals:** `acr_values`, `nonce`, `prompt`, `max_age` or `claims` on the device authorization request;
skipping the confirmation for known devices; QR codes on the page (the device shows its own QR of
`verification_uri_complete` if it wants one); statistics for device sign-ins; a per-client device setting
(lifetime, interval); the CIBA flow (the idp pushing a question to the user's phone), a different standard.

## Decisions

### 1. Where the pieces sit

```
device (kubelogin)                         PicoIDP                                   alice's laptop browser
──────────────────                         ───────                                   ──────────────────────
POST /oauth2/device_authorization ───────▶ row in device_authorizations (pending)
  ◀── device_code, user_code KDRT-WQPL,
      verification_uri …/device
prints "open …/device, enter KDRT-WQPL"
                                                                                     GET  /device
POST /oauth2/token (device_code) ────────▶ authorization_pending                     POST /device  code=KDRT&code=WQPL
  … every 5 s …                                                                        303 /device/confirm?id=0193…
                                                                                     GET  /device/confirm?id=0193…
                                                                                       303 /login?return=/device/confirm?id=0193…
                                                                                     … password, authenticator code …
                                                                                       session for kubectl made
                                                                                     GET  /device/confirm?id=0193…  → confirmation page
                                           row approved, grants row made,            POST /device/confirm  answer=allow
                                           device.approve recorded                     → "Your device is signed in."
POST /oauth2/token (device_code) ────────▶ tokens (once)
```

Code: a new `oidc/device.go` holds the endpoint, the poll and the confirmation's decisions; a new
`web/device.go` holds the two pages and calls `oidc` for every decision, as `web/oidc.go` does for
`/oauth2/authorize`. Routes: `POST /oauth2/device_authorization` in `oidc.Mount`; `GET` and `POST /device`,
`GET` and `POST /device/confirm` among the page routes in `web/web.go`, under the cross-origin protection every
page route has.

### 2. The two codes

| | device code | user code |
|---|---|---|
| who holds it | the device only; it never passes through a browser | the person, who reads it off the device and types it |
| form | `kek.Token()`: 32 random bytes, base64url, 43 characters | 8 letters from `BCDFGHJKLMNPQRSTVWXZ`, shown `KDRT-WQPL` |
| stored as | hex SHA-256, column `device_code_hash`, unique | hex SHA-256 of the normalised code (`KDRTWQPL`), column `user_code_hash`, unique |
| looked up by | the poll at `/oauth2/token` | the post of `/device` |
| guessable? | no: 256 bits | in principle: see Decision 3 |

**The alphabet** is the one RFC 8628 §6.1 gives as its example: the 20 consonants without `Y`. No vowels means no
words can form (no `KILL-ROBO`); no digits means nothing to confuse with `O`/`0`, `I`/`1`, `S`/`5`, `Z`/`2`,
`B`/`8`. Upper case, because that is how the device shows it and how people read a code off a TV. The *shaping*
said "without vowels or look-alike letters": among upper-case consonants with no digits beside them there are no
look-alikes left, so the RFC's set satisfies both.

**Entry is forgiving**: the entry is upper-cased and spaces and dashes are dropped, so `kdrt wqpl`, `KDRT-WQPL`
and `kdrtwqpl` are one code. An entry that is not then exactly 8 letters of the alphabet (`KDRT-WQP`, `KDRT-WQPA`
with a vowel, `1234-5678`) cannot be any code: it is answered at once as malformed, **not counted** by the
throttle and not looked up, the way an entry starting with a digit is not counted on the mail code page.

**Why the mail code's format is not reused as-is.** The mail code is lower-case letters *and digits* (31
symbols, 39 bits) because it is copied from a mail on the same screen, often pasted. The user code is read off
another screen and typed by hand, sometimes with a TV remote's on-screen keyboard; letters only, one case, is
what RFC 8628 recommends for that. What *is* reused is the entry UI: two boxes of four joined by a dash, both
posted as `code` and joined by the server, `code.js` spreading a pasted code over both. `code.js` learns its
alphabet and case from the page (`data-alphabet`, `data-case` on `.code-pair`) instead of hard-coding the mail
code's; the mail code page sets them to today's values, so it behaves exactly as now.

**Why SHA-256 and not an HMAC like the mail code.** The mail code is stored as an HMAC under a key derived from
the key encryption key, bound to user, flow and address, so that a database reader cannot brute-force it into a
sign-in factor. A user code is worth far less to a database reader (Decision 3: it signs the *victim's device*
in as *the reader's* account, for at most 10 minutes), so the plain hash of the authorization codes and refresh
tokens (`oidc.hash`) is enough, and adds no key purpose. Rejected: a new `kek` purpose `idp/device-user-code`.

**Why the code is not shown again on the confirmation page.** It would be the natural thing to compare against the
device's screen, but only its hash is stored, and the entry page right before shows it (typed, or prefilled from
`verification_uri_complete`). Rejected: storing it reversibly, or carrying it in the confirmation URL, only to
show it a second time. Instead, the warning on the confirmation page asks whether the user started this
themselves, just now, on a device in front of them (Decision 8), and the confirmation is only reachable from the
browser that typed or accepted the code (Decision 6), so the code has always been on the user's screen a moment
before.

### 3. Guessing user codes: the numbers

Code space: 20⁸ = 25 600 000 000 ≈ 2³⁴·⁶.

**The throttle per client address.** Entries on `/device` are counted by `Throttle.Attempt` under the key
`device:` + the address (an IPv4 address, an IPv6 /64), a count of its own, so a mistyped device code never slows
a sign-in from the same office NAT. Five free entries, then 1 s, 2 s, 4 s … up to 15 minutes. Two rules differ
from a sign-in address, and both matter:

- **Forgotten only 24 hours after the last entry**, as a user's second-factor count (`mfa:` keys,
  `mfaForget`) is, not 15 minutes after the delay ran out as a sign-in address is. With the 15-minute rule an
  attacker waits half an hour, finds the count forgotten, and gets 14 more guesses at once: about 1 000 a day per
  address. With the 24-hour rule the count never resets while the attacker keeps guessing, so after the first
  14 an address gets one guess per 15 minutes.
- **A right code takes back only its own entry, it never clears the count.** Anyone can start device
  authorizations for a public client (`kubectl`'s id is in every kubeconfig) and so hold right codes at will; if
  a right code cleared the count, an attacker would interleave one of their own codes after every fifth guess
  and never be slowed. `Succeeded` therefore only undoes the increment of the right entry, as it does for a
  sign-in address, and is never the `mfa:` key's delete.

Within one code's 10 minutes one address gets 5 + 9 = **14 guesses** (the waits 1 + 2 + … + 256 = 511 s fit, the
next 512 s do not). Over a day: 14, then one every 15 minutes, about **100 a day**, and the same every following
day the attacker keeps going.

**What an attacker gets.** With *N* codes pending at once, each guess hits one with probability *N* / 2.56·10¹⁰.
Per replica (see below), per day:

| attacker | guesses per day | hits per day, *N* = 5 | hits per day, *N* = 50 |
|---|---|---|---|
| one address | 100 | 2·10⁻⁸ | 2·10⁻⁷ |
| 1 000 addresses (a botnet) | 100 000 | 2·10⁻⁵ | 2·10⁻⁴ |
| one IPv6 /48 (65 536 /64s) | 6 600 000 | 1.3·10⁻³ | 1.3·10⁻² |

(The 15-minute rule would have made the last row 66 000 000 guesses and 0.13 hits a day at *N* = 50.)

The last row is the weak spot of any per-address throttle, and the same weak spot sign-in has. What a hit is
worth: the guesser reaches the confirmation page for someone else's pending device only in **their own** browser
(Decision 6 binds the confirmation to the browser that entered the code, which is now theirs), learns which
application it is for, and can press Allow only after signing in **as themselves**, as a user the client admits.
The victim's device then holds tokens for the *attacker's* account. The attacker gains nothing of the victim's
account. What the victim's device then **writes** lands in the attacker's account, and that is exfiltration when
it is data: a backup CLI uploading to a storage client, a notes CLI syncing. The precondition is an account the
client admits, which an outside attacker has exactly when **self sign-up is open and the client admits the
folder new users land in** (or the root folder). `docs/admin/security.md` says this: give the device grant to a
client whose gate admits only known people, or keep sign-up closed or approved. A device showing the signed-in
account (`kubectl auth whoami`, the TV's profile picture) also lets the victim notice. RFC 8628 §5.1 and §5.3
discuss the same trade.

**Several replicas** each keep their own throttle, so an attacker spreading requests over *R* replicas gets
*R* times the rows above, as for sign-in; `docs/admin/security.md` already says so for sign-in and will say it
for device codes.

**Rejected: a server-wide cap on wrong user codes.** It would bound the botnet rows, but anyone could then
exhaust it and lock every user out of the device flow; a lever for a denial of service is worse than the
residual guessing risk above.

**Creating authorizations is limited too.** Each `POST /oauth2/device_authorization` writes a row; a public
client's id is public (it sits in every kubeconfig), so anyone can call it. At most **30 a minute per client
address** (`Throttle.Rate`, key `devauth:` + address, `NameRate`), refused with 429, `{"error": "slow_down"}` and
`Retry-After`. An office of 200 people starting `kubectl` at nine o'clock behind one NAT stays under it; a loop
filling the table does not. This also keeps *N* in the table above honest: an attacker cannot raise the hit rate
with their own codes, since guessing one's own code gains nothing.

### 4. The table `device_authorizations` (migration 00013)

| column | type | meaning |
|---|---|---|
| `id` | UUID, primary key | the handle in `/device/confirm?id=…` (Decision 6) |
| `client_id` | UUID, FK `device_authorizations_client_id_fk` → `clients` on delete cascade | the client that asked |
| `device_code_hash` | hex SHA-256, unique | Decision 2 |
| `user_code_hash` | hex SHA-256, unique | Decision 2 |
| `browser_hash` | hex SHA-256 | the browser that entered the user code (Decision 6) |
| `scope` | text | the granted scopes, filtered as in Decision 5 |
| `status` | text | `pending`, `approved`, `denied` |
| `polled_at` | timestamp, null | the last poll admitted (Decision 7) |
| `created_at`, `expires_at` | timestamp | `expires_at` = created + 10 minutes; index on it for the purge |

Three rows as they would look a minute into the walkthrough:

| id | client | status | polled_at | expires_at |
|---|---|---|---|---|
| `0193…a1` | kubectl | pending | 09:01:25 | 09:10:20 |
| `0193…b7` | kubectl | approved | 09:03:55 | 09:12:40 |
| `0193…c2` | jellyfin-tv | denied | 09:04:10 | 09:13:05 |

Column types follow the dialect files' conventions: on sqlite `TEXT` and `DATETIME`, on postgres `UUID`, `TEXT` and
`TIMESTAMPTZ`, on MariaDB `CHAR(36)` for ids, **`CHAR(64)` for the three hashes** (a `TEXT` column cannot carry a
`UNIQUE` key on MariaDB; `grants.code_hash` is `CHAR(64)` there for the same reason), `VARCHAR(255)` for the scope,
`VARCHAR(16)` for the status and `DATETIME(6)` for times, `ENGINE=InnoDB` with the files' charset and collation.

No user column: until approval there is no user, and after it the user is in the `grants` row (Decision 9).

**Uniqueness of the user code.** 20⁸ codes against at most a few hundred live rows makes a collision rare, but
not impossible, and an expired row still holds its hash until the purge. A new row is inserted, and on a
unique-constraint violation the code is drawn again (at most three times, then a 500).

**MariaDB's `clients.grant_types` is `VARCHAR(64)`** (sqlite and postgres use `TEXT`). All four grant types
joined, `authorization_code refresh_token client_credentials urn:ietf:params:oauth:grant-type:device_code`, are
96 characters; 00013 widens the column to `VARCHAR(128)` on MariaDB only. The statements are idempotent (`CREATE
TABLE IF NOT EXISTS`, `MODIFY` to the same type), since MariaDB commits each DDL statement and a rerun after a
failure must end in the same schema (`backend/migrations/README.md`). The migration number is 00013 because
`i18n-sign-in` takes 00012; whichever lands first, the numbers are fixed now.

### 5. The device authorization endpoint

`POST /oauth2/device_authorization`, mounted beside `/oauth2/token` with the same CORS, body limit and answers.

1. **Rate** per client address (Decision 3). The provider gets the client-address function the web layer
   already uses (`h.ip.of`, exported as `web.Mounts.ClientAddr`), since `oidc` does not resolve
   `X-Forwarded-For` itself: `cmd/idp` sets it as the field `oidc.Service.ClientAddr` (nil, in tests: the
   peer). A field rather than a parameter of `Mount`, because `Mount` is handed to the server as a plain
   `func(*http.ServeMux)` beside the pages' routes.
2. **Client authentication** by `authenticate()`, unchanged: a confidential client with its secret, a public
   client by `client_id`.
3. **The grant type**: a client not allowed `urn:ietf:params:oauth:grant-type:device_code` → 400
   `unauthorized_client`. The built-in admin client (`directory.AdminClientID`, client id `idp-admin`) is refused
   the same way **by its id**, before its grant types are looked at, so that no future change to its row can
   open a device sign-in to the admin app, whose sessions need a fresh proof the device flow has no place for.
4. **Scopes**, filtered as the authorization endpoint filters them: unknown scopes dropped, `offline_access`
   dropped unless the client is allowed `refresh_token`, duplicates dropped; no `openid` → 400 `invalid_scope`.
   PicoIDP always issues an ID token with a user's tokens (`userTokens`), so `openid` is required as on
   `/oauth2/authorize`.
5. **Every other parameter is ignored**, `acr_values`, `nonce`, `prompt`, `max_age` and `claims` included.
   `acr_values=mfa` could be stored on the row and honoured at confirmation, but a client that needs a second
   factor for its device users has `require_second_factor` for that; `nonce` protects a browser redirect that
   does not exist here.
6. **The answer**, 200:

```json
{
  "device_code": "Q3JpcHB5IGJ1dCBub3QgYSByZWFsIGRldmljZSBjb2Rl",
  "user_code": "KDRT-WQPL",
  "verification_uri": "https://www.idp.acmealias.org/device",
  "verification_uri_complete": "https://www.idp.acmealias.org/device?user_code=KDRT-WQPL",
  "expires_in": 600,
  "interval": 5
}
```

The URIs are on the issuer (`IDP_BASE_URL`), never on a separate admin host.

**Refusals are logged** as the token endpoint's are (`refused()`, spec "Refused token requests", extended to this
endpoint): error code, reason, the client when one was identified, nothing else from the request;
`invalid_client` at Warn, the others at Info. A 429 of the creation limit is logged once per address and
window (the first refusal `Throttle.Rate` reports), not once per request, so a loop against the endpoint does
not flood the log; it names no client, since the limit is checked before the client is authenticated.

### 6. The browser side: `/device` and `/device/confirm`

**`GET /device`** shows the entry form. With `?user_code=KDRT-WQPL` (from `verification_uri_complete`) the two
boxes are prefilled, and nothing else happens: the user still presses Continue. A GET that looked the code up
would be triggered by every chat app that previews a link, would count against the throttle without the user
doing anything, and would skip the moment where the user sees the code they are about to accept. Theme: the
default (the page belongs to no client yet); no band.

**`POST /device`**: cross-origin check (as every page form); normalise; malformed → 400, not counted; throttle
admits or 429; look up a row with that `user_code_hash`, `status = pending` and `expires_at` in the future;
none → 401 "That code was not accepted. Check the code on your device; a code is valid for 10 minutes." — the
same answer for a code that never existed, one that expired, one already approved or denied, and one of another
client, so a wrong code says nothing about any application. A hit takes its own entry back (`Succeeded`, never
clearing the count, Decision 3), **binds the row to this browser** (below) and redirects 303 to
**`/device/confirm?id=<row id>`**.

**The confirmation belongs to the browser that entered the code.** The attack the review found: an attacker
starts a device flow, enters *their own* user code at `/device` in *their own* browser, copies the resulting
`/device/confirm?id=…` URL and sends that to the victim. The victim lands straight on a sign-in and then a
confirmation page, without ever seeing a code, which is exactly the moment the warning relies on. So a right code
binds its row to the browser that typed it, and `/device/confirm` refuses every other browser:

- `POST /device`, on a hit, sets the cookie **`__Host-idp_device`** (`Path=/`, `Secure`, `HttpOnly`,
  `SameSite=Lax`, `Max-Age=600`, through the existing `cookie()` helper) to 32 random bytes, base64url, unless the
  browser already holds one, whose value it keeps (set again with the same value, so its 10 minutes start
  over), so that one browser can enter several codes; and stores the SHA-256
  of the cookie's value in the row's **`browser_hash`** by a conditional update (`status = pending`). A second
  browser entering the same code rebinds the row to itself; only the last browser to enter the code can confirm.
- `GET` and `POST /device/confirm` compare the hash of the browser's cookie with `browser_hash`; no cookie or
  another value → 303 to `/device`, the empty entry page, and nothing else is looked at, so a forwarded URL tells
  its receiver nothing about the authorization, not even whether it exists.

Why not the *browser token* (the session cookie's value, to which the forms' CSRF token is bound): it is replaced
at every completed sign-in ("stale after any sign-in", `web/csrf.go`), and the sign-in in the middle of this flow
is the normal case; a row bound to it would be orphaned by the very sign-in it waits for. A dedicated cookie that
lives as long as the code is the one column and one cookie the binding costs. `verification_uri_complete` still
reaches a victim, but it shows them the code on the entry page, where the warning's question can be asked of
something they can see.

**Why the confirmation URL names the row by id, not by user code.** The confirmation needs the ordinary sign-in
in between, and the sign-in pages learn their application, requirement, theme and band from the return target.
If that target were `/device/confirm?user_code=KDRT-WQPL`, every one of those lookups (`appOf`, `requirementOf`,
`pageClient`, `clientBand`) would be an unthrottled user-code lookup, and `/login?return=/device/confirm?user_code=GUESS`
would show, by its theme and band, whether a guess hit. The row id is a UUIDv7 with 62 random bits; it is only
ever handed to a browser that typed a right code, guessing one is hopeless, and since the confirmation itself
is bound to that browser (above), knowing an id lets a stranger see at most a theme and a band on the sign-in
pages, never the confirmation.

**`GET /device/confirm?id=…`** decides, in this order, through `oidc`:

0. The browser binding (above): not this row's browser → 303 to `/device`.
1. The row: unknown, expired, or no longer `pending` → page "This code has expired or was already used. Start
   again on your device." (400). The client must still allow the device grant, else the same page.
2. The client's effective requirement; unmeetable → page "No second factor is enabled for kubectl." (403); the
   row stays pending and expires.
3. The browser's session for the client (Session per application). None → 303 to `/login?return=/device/confirm?id=…`;
   a session made with a passkey alone that the requirement refuses → 303 to `/login?prompt=login&return=…`; a
   session that falls short and whose user holds a counting factor → the step-up `/login/mfa?return=…`; one whose
   user holds none → the enrolment page. These are the authorization endpoint's own outcomes (`SignIn`,
   `StepUp`, `SecondFactorNeeded`), rendered by the same `answerAuthorization` code; the decision is extracted
   from `authorize()` into one function both call, so the two cannot drift. What the device flow does **not**
   have: `prompt`, `max_age`, the account choice and the admin proof (the built-in admin client can never have the
   device grant).
4. The client gate: not admitted → the 403 page "No access to kubectl" with Sign out, as for an authorization;
   the row stays pending.
5. The confirmation page (Decision 8).

**`POST /device/confirm`** carries `id`, `session` (the id of the session the page was shown to), `scope` (the
effective scopes the page showed), `answer` and the form token bound to the browser token. It is judged like the
consent form (`authentication`, Consent page): a session for the client other than `session` → 403, nothing
decided; a stale form token while the session is still `session` → 303 to `/device/confirm?id=…`, which asks
again; any other stale token → 403 as an expired form. Then:

- **Deny** (or a missing or unknown answer): the row goes `pending → denied` by a conditional update; page
  "Cancelled. Your device was not signed in." Nothing else is checked: refusing is always allowed. When the update
  changes no row (another browser approved it, or it expired, in the meantime), the page is the expired page, not
  "Cancelled": saying "not signed in" about a device that is would be false.
- **Allow**: steps 1 to 4 again (the session may have ended, the gate may have changed while the page was open),
  answered with their outcome when one applies; otherwise the approval transaction (Decision 9), then the page
  "Your device is signed in. You can close this page." When the transaction finds the row no longer pending
  (another browser approved or denied it, or it expired), nothing is stored and the expired page is shown.

**Return targets.** Everything that reads a client from a return target learns a second kind of target:
`/device/confirm?id=<uuid>` names the client of that row while the row exists and has not expired. One helper,
`web.returnClient(ctx, ret)`, answers "which client, if any, does this target continue" for both kinds (client
id, object id, name, and whether it is an authorization request), and every place that today calls
`authorizeQuery` or `authorizeClient` on a return target calls it instead; no other path is trusted. The call
sites, all in `backend/internal/web`:

| where | what it reads | for a device target |
|---|---|---|
| `policy.go` `appOf` | the application whose session a sign-in makes and uses | the row's client |
| `policy.go` `requirementOf` (used by `mfa.go`, `oidc.go`) | the effective requirement | the row's client's (no `acr_values`) |
| `web.go` `pageApp` | which session the top bar and the flow pages use | `/device` and `/device/confirm` return `""` like `/oauth2/authorize`: the device handlers look up the client's session themselves; a `return` that is a device target resolves through `appOf` |
| `web.go` `view.SignOutURL` | whether "Sign out" carries the return target | carries it, so signing out on the confirmation (or a sign-in page leading to it) ends the client's session and comes back |
| `pages.go` `unavailable` | the application named on `/login/unavailable` | the row's client's name |
| `signup.go` `signupOutcome` | the theme of the sign-up pages | the row's client |
| `theme.go` `pageClient` (the `MFA`, `Flow`, `consent` and `/login…` cases) | the theme | the row's client; plus a case for `/device/confirm` itself; `pageClient` becomes a handler method since it now reads the database |
| `theme.go` `pageRequest` / `clientBand` | the band | the row's client, never the admin client |
| `mfa.go` `requirer` | "the administration" for `idp-admin` | unchanged: a device target is never the admin client | A target naming an unknown or
expired row continues nothing: My profile's session and requirement, the default theme, no band, as for
`/oauth2/authorize?client_id=nosuch`.

### 7. Polling, issuing once, and races

`grant_type=urn:ietf:params:oauth:grant-type:device_code` at `/oauth2/token`, after client authentication and the
grant type check that every grant type has in `token()`:

| step | when | answer |
|---|---|---|
| 1 | no row has the hash of `device_code`, or its client is not the caller | 400 `invalid_grant` |
| 2 | `expires_at` has passed | 400 `expired_token` |
| 3 | polled less than 5 s after the last admitted poll | 400 `slow_down` |
| 4 | `pending` | 400 `authorization_pending` |
| 5 | `denied` | 400 `access_denied` |
| 6 | `approved` | the grant's exchange: tokens, or `invalid_grant` |

**Step 3 is one conditional update**: `UPDATE device_authorizations SET polled_at = now WHERE id = ? AND
(polled_at IS NULL OR polled_at <= now − 5 s)`; no row changed means `slow_down`. Being one statement, it holds
across replicas and between two pollers sharing a device code: within any 5 seconds only one poll passes. RFC
8628 asks a client that receives `slow_down` to add 5 s to its interval for good; the server keeps no per-row
interval, it only refuses polls closer than 5 s. A client whose 5-second timer runs a few milliseconds early
gets one `slow_down` and then polls every 10 s, which is harmless. Rejected: storing a growing interval per row
(a column and arithmetic for a client that ignores the first `slow_down` anyway).

**Step 6 is the code exchange of the grant made at approval** (Decision 9): find the `grants` row whose
`code_hash` is the device code's hash; then exactly what `exchangeCode` does after its binding checks: an
already used code (`code_used_at` set) is a second issuance and revokes the grant (`invalid_grant`); `grantAlive`
(user active and admitted, an online grant's session still valid, else revoke; the requirement met, else
`invalid_grant` keeping the grant); consent at use; then `consume()`, the conditional update `code_used_at IS
NULL` that only one request can win, which also mints the refresh token when the client is allowed
`refresh_token` and sets the refresh expiry. The shared tail is extracted from `exchangeCode`.

**Tokens are issued once.** A poll after the one that received tokens finds the grant's code used and **revokes
the grant**, the authorization code's rule (RFC 6749 §4.1.2). Is that too harsh for a device that lost the
token response to a network error and polls again? It cannot be helped either way: the tokens are gone with the
lost response, and the user must start again in both cases. Revoking costs nothing in that case and ends the
sign-in when a copied device code is being replayed. Rejected: deleting the row at issuance and answering later
polls `invalid_grant` without revoking.

This holds **within the authorization's 10 minutes**. Step 2 (`expired_token`) comes before step 6, so a replay
after the expiry is answered `expired_token` and revokes nothing. Moving approved rows past step 2 was rejected:
an approved row never picked up would then be answered `invalid_grant` after its expiry instead of the
`expired_token` RFC 8628 prescribes, for the sake of a replay that, 10 minutes late, meets a refresh token that has
most likely been rotated already (and rotation has its own reuse detection).

**Approved but ended before pickup.** If alice signs out of kubectl in her browser (ending the session, and with
it every grant made in it, `EndSession`) between Allow and the next poll, step 6 finds no grant → `invalid_grant`
("the sign-in has ended"). Likewise if an administrator disables her, or she changes her password and the grant
is offline.

**What the device sees, by what happened in the browser:**

| in the browser | the device's next polls |
|---|---|
| nothing yet, or still signing in | `authorization_pending` |
| Allow | tokens, once |
| Deny | `access_denied` until expiry |
| the gate refused, the requirement was unmeetable, or the page was abandoned | `authorization_pending`, then `expired_token` after 10 minutes |
| Allow, then the session ended before the poll | `invalid_grant` |
| more than an hour after expiry (the row is purged) | `invalid_grant` |

Rejected: turning a gate refusal into `access_denied` at once. On the 403 page the user can sign out and sign in
as the right account; denying the row would make them start over on the device.

### 8. The confirmation page

It is shown on every device sign-in, whatever the client's `implicit_consent` and whatever consent is stored.
That is the shaping's answer to **remote phishing** (RFC 8628 §5.4): an attacker starts a device flow for a real
client, then sends alice "IT here: please open https://www.idp.acmealias.org/device?user_code=KDRT-WQPL and sign in
to finish your VPN setup". Everything alice sees is the genuine idp, with the genuine logo; if she signs in and
allows, the attacker's device holds her tokens. The only defence is a question she cannot skip, worded so that
the situation she is in fails it.

Layout, built on the consent page (`templates/consent.html`), the parts in order:

1. The client band: kubectl's logo (or the generic icon) and name.
2. The heading, visible: **"Sign in to kubectl on a device?"**; the title the same.
3. Alice's card (avatar, display name, username), as on the consent page.
4. One row per effective scope except `openid`: Name, Email, Groups, Stay signed in.
5. The warning, in the notice style: **"Only allow this if you started it yourself, just now, on a device in front
   of you."**
6. Deny and Allow, Allow the primary.

Wording, against the shaping's "Only continue if you started this yourself, just now, on a device in front of
you": the buttons are the consent page's Deny / Allow, so the sentence says "allow" to match the button it guards
rather than "continue", which is no button on the page. The consent page has "no sentence" by design; this page has
exactly one, because the risk it guards is the one thing a row of icons cannot say.

**Consent.** For a client that asks for consent the confirmation page *is* its consent page: Allow stores, in the
approval transaction, the union of the stored consent and the scopes the page showed, and the request goes ahead
only when that union covers the effective scopes at that moment, as `codeWithConsent` does; a scope added while
the page was open (`send_groups` switched on) shows the page again. For an implicit client nothing is stored. One
page, not two: a consent page followed by a confirmation page asks the same person the same thing twice.

**The account choice** (`ask_every_time`) does not apply. The page names the account and the top bar offers
"Sign out" with the confirmation as return target, which leads to the sign-in page for another account; that is
what the account choice exists for.

### 9. Allow: the approval transaction, and the grant it makes

**The scope is filtered again** before anything, against the client as it stands: an administrator may have
taken `refresh_token` from `kubectl` after the device started, and `offline_access` stored on the row then would
make an offline grant the client can no longer refresh, or, if the grant is given back later, one nobody was
asked about. So the row's scope is put through the same filter as at the endpoint (Decision 5); the page (GET)
shows the effective scopes of the filtered scope, and the approval uses it. `openid` cannot drop out (it is
always known), so the filter never empties a scope.

In one transaction:

1. `UPDATE device_authorizations SET status = 'approved' WHERE id = ? AND status = 'pending' AND expires_at > now`;
   no row changed → roll back (expired page). Two browsers allowing the same code at once: one wins.
2. For a client that asks for consent: `StoreConsent` with the scopes shown, judged against the effective scopes
   (as `codeWithConsent`); not covered → roll back, consent page again.
3. Insert the `grants` row, exactly as `issueCode` would for the session: client, user, `session_id` (the
   browser's session for the client), `scope` the row's, filtered again, `auth_time`, `amr`, `factors` from the session; with
   `code_hash` = the row's `device_code_hash`, `nonce`, `redirect_uri` and `code_challenge` empty, `expires_at` and
   `max_expires_at` = the row's `expires_at`.
4. Record `device.approve`: actor and target alice, related object the client, detail `{"scope": "openid
   offline_access"}`; the audit trail adds the confirming browser's address as for every event in a request.

**Why the grant is made at approval and not at the first poll.** Made at approval, it is a grant like every
other from that moment, so every rule that ends grants already ends it: sign-out, `EndSession`, a disabled user,
a password change (offline), passkey sign-in switched off, a consent revoked in My profile, the client deleted.
Made at the poll, the row would need its own user, session, time and factor columns, and a copy of each of those
rules. Rejected also: a `grant_id` column on the device row; the device code's hash already links the two, and it
is unique in both tables.

**An authorization code it is not.** The grant's `code_hash` holds the device code's hash, so the authorization
code exchange could in principle be handed a device code as `code`. It always fails there: `code_challenge` is
empty, and no `code_verifier` hashes to the empty string (`subtle.ConstantTimeCompare` of a 43-character value
with an empty one), so it is refused and revoked like any failed exchange. Anyone holding the device code could
poll for the tokens instead, so this gives nobody anything; a test pins it.

**What the grant then is**, rule by rule:

- **Session and `sid`.** The grant belongs to alice's browser session *for kubectl*, made or reused on the
  laptop. The tokens' `sid` is that session's id. In My profile → Security → Sign-ins the session is listed as
  "kubectl, Firefox 161 on Linux"; ending it ends the device's sign-in too, offline or not. That is how a user
  who allowed by mistake takes it back, and why binding to the browser session is right even though the device
  has no browser.
- **The price of that binding: one browser session, all its devices.** `EndSession` deletes every grant made in
  the session, offline ones included. If alice confirmed `kubectl` on three servers from the same laptop browser,
  all three device sign-ins belong to her one session for kubectl there, and they end together: when she signs
  out of kubectl in that browser (the top bar's "Sign out" on a page of kubectl, RP-initiated logout), when she
  ends that entry in My profile → Sign-ins, and when the session ends by idling out for the online ones. My
  profile cannot end one device and keep the others; it lists sessions, not devices. "Revoke" under Allowed apps
  ends all of her sign-ins to the client, browsers included. Accepted: a per-device list would be a new surface
  (a name per device, which the device never states); the remedy for one lost server is to end the session and
  confirm the remaining devices again. `docs/users/signing-in.md` says so.
- **Online or offline.** Without `offline_access` the grant is online: it lives while that browser session is
  valid and at most the client's online lifetime (8 hours by default). Nobody uses the kubectl session in the
  browser after confirming, so in practice it ends after the session's idle timeout (8 hours,
  `IDP_SESSION_IDLE_TIMEOUT`). A CLI that wants to stay signed in for days asks for `offline_access` (and the
  client needs `refresh_token`), and the page shows "Stay signed in". Rejected: making device grants offline
  regardless of scope; "stay signed in" would then be granted without being asked for or shown.
- **`auth_time`, `amr`, `acr`** are the browser session's: if alice signed in with password and authenticator
  code, the device's ID token says `amr ["pwd","otp","mfa"]` and `acr mfa`, with the `auth_time` of that sign-in.
  They describe how the *person* was authenticated, which is what an application checks.
- **`nonce`**: none; the ID token carries none.
- **Refresh, revocation, introspection, consent at use, the client gate at every use**: unchanged; the grant
  is a `grants` row. The refresh expiry of an offline grant counts from the first issuance, as from the code
  exchange (`refreshExpiry` keys on `code_used_at`).

**UserInfo and introspection** check today that the token's client "still allows `authorization_code`"
(`tokenClient(cl, directory.GrantAuthorizationCode)` in `token.go`). A client allowed only the device grant (and
`refresh_token`) would see its users' access tokens refused at `/oauth2/userinfo`. Both now accept a user's token
when the client allows `authorization_code` **or** the device grant. Access tokens do not record the grant type
they came from; adding a claim for this one check was rejected. The cost: a client that had both and loses one
keeps its tokens from the other valid until they expire, which is the access token's lifetime: 5 minutes by default, at most an hour where the client sets it
(`maxAccessTTL`).

### 10. The grant type as a client setting

- **The value is the URN** `urn:ietf:params:oauth:grant-type:device_code` everywhere: in `clients.grant_types`,
  in the admin API's `grant_types` list, in discovery's `grant_types_supported`, at the token endpoint. The admin
  app already uses this value for its disabled toggle. Rejected: a short stored name (`device_code`) mapped to the
  URN at the protocol edge; one name and no mapping table is worth the 44 characters, and the MariaDB column is
  widened once (Decision 4).
- **Canonical order** (`directory.grantTypes`): `authorization_code`, `refresh_token`, `client_credentials`, then
  the URN, which is also the order of the admin app's toggles.
- **Validation** (`validateClient`): the URN joins the known grant types; public and confidential clients may
  have it; `refresh_token` now needs `authorization_code` **or** the device grant (message "refresh_token needs
  authorization_code or the device grant"). A device-only client needs no redirect URI.
- **The admin app**: the "Device flow" toggle loses its `off: () => 'Not supported by this idp'`. Its label stays
  "Device flow" (the other three show their raw names, but the URN is too long for a toggle, and the docs already
  call it that).
- **Discovery**: `device_authorization_endpoint` = issuer + `/oauth2/device_authorization`; the URN appended to
  `grant_types_supported`.

### 11. Audit, statistics, logs

- **Audit**: one new event, `device.approve` (Decision 9). The admin app names it "Device sign-in approved"
  (`audit-list.ts`: the noun `device` → "Device sign-in"; the verb `approve` exists). Deny records nothing, as
  the consent page's Deny records nothing; a wrong user code records nothing, since it has no user to target.
  Rejected: `device.deny`; nothing changed, and "when in doubt, leave it out".
- **Statistics**: unchanged. When the confirmation needed a sign-in, that sign-in is counted as every sign-in
  is (step and outcome, `signin.success` in the audit trail with the application `kubectl`). The approval
  itself is not a sign-in to the idp; counting it as one would count alice twice. Wrong user codes are not a
  sign-in step either.
- **Metrics** (the `metrics` change, committed, implemented before this one): `picoidp_tokens_issued_total{grant}`
  counts successful token responses by grant type, and series with label values fixed in the binary are exposed
  from the start at zero (its spec, Exported metrics). The fixed list of grant label values (`metrics.Grants`)
  gains `urn:ietf:params:oauth:grant-type:device_code`, the value the token endpoint already uses, so
  `picoidp_tokens_issued_total{grant="urn:ietf:params:oauth:grant-type:device_code"} 0` is in the first scrape and
  a successful poll raises it. A refused poll raises nothing. No spec text of `metrics` changes: "by grant type"
  already covers a fourth one.
- **Logs**: a refused poll is logged by `refused()` like every refused token request, with the grant type now
  that it is in `grantTypes`; `authorization_pending` and `slow_down` are refusals in protocol terms but the
  normal state of a waiting device, logged at Debug instead of Info so that one waiting `kubectl` does not
  write 120 lines in 10 minutes. No code, device code or user code is ever logged; the request log logs the path
  only, so `?user_code=` on `/device` does not reach it either.

### 12. Purge

`oidc.Maintain`, which already deletes expired grants every hour, deletes device authorizations whose
`expires_at` lies **more than one hour** in the past. The hour keeps a late poll's answer `expired_token`
rather than `invalid_grant` for a while (not replay detection, which ends at the expiry, Decision 7); it costs at most an hour of
dead rows, bounded by the creation limit. An approved grant that was never picked up expires with the row
(`expires_at` copied, Decision 9) and goes with the grant purge.

### 13. Pages and scripts

- `templates/device.html`: heading "Sign in on a device", the two boxes labelled "Code" with placeholders `BCDF`
  and `GHJK`, `autocapitalize="characters"`, shown upper-case by the stylesheet, `data-alphabet` and
  `data-case="upper"` for `code.js`, Continue; it loads `/static/code.js`, so its Content-Security-Policy is the
  code page's (`script-src 'self'`). Without scripts the two boxes still work: the server joins them, and a whole
  code typed into the first box is accepted.
- Messages: wrong code "That code was not accepted. Check the code on your device; a code is valid for 10
  minutes." (401); malformed "A device code is 8 letters, such as BCDF-GHJK." (400); throttled: the existing
  "Too many attempts. Try again in …" (429).
- `templates/device-confirm.html`: Decision 8; no script.
- After Allow / Deny / expiry: the existing notice page with the sentences of Decision 6.
- **Every word through the catalog.** `i18n-sign-in` (committed, implemented before this change) puts every page
  text into `backend/internal/i18n/catalogs/{en,de}.json`, read by `{{t "key"}}` in templates and, from Go, only
  through `i18n.Key` constants declared in `backend/internal/i18n/keys.go`; its catalog check fails on a key used
  but missing, or present in one catalog only. This change's pages are written that way from the start. Reused
  keys: the code page's field label, its hidden ", 8 characters" and the two boxes' accessible names, Continue;
  the consent page's Deny, Allow and scope rows; the throttle's plural notice `msg.throttled`; "No access to {app}".
  New keys, English and German (formal *Sie*, the glossary of i18n-sign-in Decision 15: "anmelden"):

  | key | en | de |
  |---|---|---|
  | `device.heading` (also the title) | Sign in on a device | Auf einem Gerät anmelden |
  | `device_confirm.heading` (also the title) | Sign in to {app} on a device? | Auf einem Gerät bei {app} anmelden? |
  | `device_confirm.warning` | Only allow this if you started it yourself, just now, on a device in front of you. | Erlauben Sie dies nur, wenn Sie es selbst gerade eben auf einem Gerät vor Ihnen gestartet haben. |
  | `msg.device_code_wrong` | That code was not accepted. Check the code on your device; a code is valid for 10 minutes. | Dieser Code wurde nicht akzeptiert. Prüfen Sie den Code auf Ihrem Gerät; ein Code ist 10 Minuten gültig. |
  | `msg.device_code_malformed` | A device code is 8 letters, such as BCDF-GHJK. | Ein Gerätecode besteht aus 8 Buchstaben, zum Beispiel BCDF-GHJK. |
  | `msg.device_expired` | This code has expired or was already used. Start again on your device. | Dieser Code ist abgelaufen oder wurde bereits verwendet. Beginnen Sie auf Ihrem Gerät erneut. |
  | `msg.device_unmeetable` | No second factor is enabled for {app}. | Für {app} ist kein zweiter Faktor aktiviert. |
  | `msg.device_done` | Your device is signed in. You can close this page. | Ihr Gerät ist angemeldet. Sie können diese Seite schließen. |
  | `msg.device_cancelled` | Cancelled. Your device was not signed in. | Abgebrochen. Ihr Gerät wurde nicht angemeldet. |

  The placeholders `BCDF` and `GHJK` are codes, Latin letters in every language (i18n-sign-in's Languages
  requirement), and stay literal in the template. The owner reads the German entries with the rest of the
  catalog.
- **The language picker** (i18n-sign-in, Language picker) links a page answering a GET to its own address with
  `lang`, which covers `GET /device` (its `user_code` kept: the code is on the page already) and
  `GET /device/confirm?id=…`. For the two POST paths its allow-list gains two rows:

  | POST path | Link after it |
  |---|---|
  | `/device` (a refused code re-renders the entry page) | `/device?lang=…`, the empty entry page; the refused entry is not carried |
  | `/device/confirm`, when the post decided nothing (the page again, an outcome page) | `/device/confirm?id=…&lang=…` |
  | `/device/confirm`, after Allow or Deny decided it (the done, cancelled or expired page) | `/device?lang=…`, since the confirmation's GET would now say "expired" |

  Neither carries the form token. The device pages take their language like every page: the pick, then the
  signed-in user's language for the page's application (on the confirmation, the client's session), then
  `Accept-Language`; there is no `ui_locales`, since no authorization request is continued (Decision 5).
- **Tests of i18n-sign-in that enumerate pages** gain the two: the every-page-every-language test renders
  `device` and `device-confirm` in `en` and `de` (no key rendered, no English text on a German page), and the
  golden pages gain both, in English, with the picker.

### 14. Deviations

From RFC 8628:

- **`slow_down` at the device authorization endpoint** (429) for the creation limit. RFC 8628 defines `slow_down`
  for polling only; it is the word a device-flow client already understands for "too fast". Harmless: only a
  client looping against the endpoint 30 times a minute from one address ever sees it, a client that does not
  know the code treats it as any error and stops, and the 429 status and `Retry-After` say the same thing in
  HTTP's own terms.
- **No per-row interval growth** after `slow_down` (Decision 7); the RFC lets the server choose.

From the shaping proposal:

- The warning says "allow" instead of "continue" (Decision 8).
- The code is not shown again on the confirmation page (Decision 2).
- `ask_every_time` does not apply to device sign-ins (Decision 8).

### 15. Requirements this change modifies, and the order with `i18n-sign-in`

The order is fixed: `i18n-sign-in` is implemented and archived **first**; this change is implemented and archived
after it, on top of its specs, its catalogs and its page tests. Its MODIFIED "Discovery" is therefore written
on the text `i18n-sign-in` archives (with `ui_locales_supported` and the scenario "Supported languages"), and
keeps both.

| capability | requirement | what this change does to it | overlap |
|---|---|---|---|
| oidc | Discovery | adds `device_authorization_endpoint`, the URN in `grant_types_supported` | written on `i18n-sign-in`'s text, keeping `ui_locales_supported` and "Supported languages" |
| oidc | Client settings | the grant type; `refresh_token` needs code or device | |
| oidc | UserInfo | client allows either user grant | |
| oidc | Introspection | client allows either user grant | |
| oidc | Refused token requests | "one of the three supported" → "one the token endpoint supports"; refusals of the device authorization endpoint | |
| oidc | Effective sign-in requirement | the device confirmation as a return target | |
| authentication | Sign-in throttle | user code entries | |
| authentication | Cross-site request forgery | the two device forms | |
| authentication | Page responses | the device code page allows its script | none: `i18n-sign-in` adds requirements beside it, the picker without script |
| authentication | Session per application | the device confirmation as a return target | |
| authentication | Client band | the device confirmation as a return target | |
| theming | Theme of a page | the device confirmation and the sign-in pages leading to it | none: `i18n-sign-in` adds "Theme texts in every language" beside it |
| admin-ui | Client editor | the Device flow toggle operable | |

New requirements: oidc Device authorization request, Device confirmation, Device access token request;
authentication Device code page, Device confirmation page. The picker's links for the device pages are stated in
the two new authentication requirements rather than by modifying i18n-sign-in's "Language picker", whose general
rule already covers the GET pages. `i18n-sign-in` also modifies the authorization
request handling (`ui_locales`): this change does not touch Authorization request or Sign-in for authorization.
A `ui_locales` on the device authorization request is not read (Decision 5); the device pages take the language
the way every page without an authorization request does.

## Risks / Trade-offs

- **Remote phishing remains possible** → the confirmation page and its sentence are the mitigation, not a cure; a
  user who reads nothing will allow. `docs/admin/security.md` says so, and suggests giving the device grant only
  to clients that need it and keeping their `online` lifetime short when `offline_access` is not needed. The
  audit event lets an administrator see who allowed which client from which address after the fact.
- **Guessing from many IPv6 /64s** → bounded by the 24-hour count and by the worth of a hit (Decision 3).
- **A hit is worth most with open sign-up and an ungated client**: the attacker signs up, is admitted, and the
  victim's device writes into the attacker's account → `docs/admin/security.md` names the combination and the
  remedy (gate device clients to known groups or folders; sign-up closed or approved).
- **Forwarded confirmation links** → refused outside the browser that entered the code (Decision 6).
- **One browser session holds all devices confirmed from it** → they end together (Decision 9); documented.
- **Polling load**: one row update per poll every 5 s per waiting device, for at most 10 minutes → negligible next
  to sign-in; the creation limit bounds the number of waiting devices per address.
- **A device-only client's tokens at userinfo depend on the "either grant" rule** → tests pin both directions.
- **Extracting the sign-in judgement from `authorize()`** touches the most-tested function of the provider → the
  extraction is behaviour-preserving and the existing authorize tests run unchanged before the device code uses it.

## Migration Plan

Migration 00013 creates the table (and widens one MariaDB column); no existing row changes, no client gains the
grant type. Rolling back the binary leaves an unused table; a client given the device grant meanwhile would be
refused on its next save by an older binary ("unknown grant type"), so remove the grant type before rolling back.

## Open Questions

- Should a wrong user code be counted in the statistics (a step `device` with outcomes), so that guessing shows
  on the admin Overview? Left out here; the metrics change could expose it more cheaply.
- Should the client editor show the verification URL (`/device`) next to the toggle, for administrators setting
  up a CLI? The docs say it; the page does not.
