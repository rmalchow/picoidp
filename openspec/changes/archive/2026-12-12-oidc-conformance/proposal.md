## Why

PicoIDP was run against the OpenID Foundation's conformance suite (`compliance/`, the local dry run of
2026-12-12). The suite has one *test plan* per certification profile; each plan is a list of *modules*,
small scripted scenarios ("send an authorization request with `prompt=login`, expect a second sign-in
page") that end PASSED, WARNING, REVIEW (a human must judge a screenshot) or FAILED. Certification
allows warnings and reviewed screenshots, never a FAILED module.

The plain run of the three plans PicoIDP would apply for (Basic OP, Config OP, RP-Initiated Logout OP)
ended with 28 of 35 Basic modules and 10 of 11 logout modules FAILED. Four causes, all PicoIDP's:

1. **PKCE is mandatory for every client.** PKCE (*Proof Key for Code Exchange*, RFC 7636) is an extra
   pair of values in the code flow: the application invents a random *code verifier*, sends its SHA-256
   hash as `code_challenge` with the authorization request, and later proves it started that request by
   sending the verifier itself with the code. PicoIDP refuses every authorization request without
   `code_challenge` (`error=invalid_request`, "code_challenge required (PKCE, S256)"). OpenID Connect
   Core does not know PKCE, so the suite never sends it, and nearly every module stops at the first
   redirect. A diagnostic run through a proxy that adds PKCE (`PKCE_SHIM=1 compliance/run.sh`) showed
   what fails beyond that:
2. **No POST to the authorization endpoint.** `POST /oauth2/authorize` answers 405. OIDC Core 3.1.2.1
   says the endpoint MUST support both GET and POST (form-encoded). Module
   `oidcc-ensure-post-request-succeeds`.
3. **`acr_values` treated as a demand.** A request with `acr_values=pwd mfa` (the two values PicoIDP
   advertises) on an instance with no second factor at all is refused with `error=access_denied`. OIDC
   Core 3.1.2.1 and 5.5.1.1 make `acr_values` a *voluntary* request: the provider should try, and must
   then say what it actually did in the ID token's `acr` claim. Module
   `oidcc-ensure-request-with-acr-values-succeeds`.
4. **Sign-out with nothing that names the client.** `/oauth2/logout?state=abc` (no `id_token_hint`, no
   `client_id`) ends nothing and lands on the sign-in page. Module `oidcc-rp-initiated-logout-only-state`
   wants a screenshot of a *successful* sign-out, which a reviewer would refuse.

The owner has decided each of these; this change carries the four decisions.

## What Changes

- **PKCE per client: "Require PKCE" (`require_pkce`).** A new client setting, on for every new client and,
  by migration `00014`, for every existing one, so nobody's behaviour changes. It can be switched off only
  for a *confidential* client (one that holds a client secret and authenticates with it at the token
  endpoint); a *public* client (a browser or mobile app that cannot keep a secret) always requires PKCE and
  the setting is refused for it. With PKCE not required, an authorization request without
  `code_challenge` is accepted and its code is exchanged without `code_verifier`. A request that does send
  a challenge is held to it as today: `S256` only, and the verifier checked at the token endpoint. The
  admin API and the admin app's client editor carry the toggle; its changes are audited like every client
  setting. The built-in admin client always requires PKCE. Discovery does not change: it lists
  `code_challenge_methods_supported: ["S256"]`, which stays true.
- **`POST /oauth2/authorize`.** A form-encoded POST is answered with a `303 See Other` to
  `GET /oauth2/authorize` carrying the same parameters, which then decides as for any GET. The answer is
  the same, and the browser's session cookie reaches the decision (it would not on the cross-site POST
  itself; see design.md Decision 3).
- **`acr_values=mfa` is a preference.** It still asks a second factor of a user who has one (the sign-in
  asks for it, or a session without one steps up, as today). A user who has none is signed in without one
  instead of being sent to add one, and a client for which no second factor is possible at all gets a code
  instead of `access_denied`. The ID token's `acr` says what happened (`pwd` or `mfa`). Real requirements
  stay hard: the server's sign-in setting and the client's own sign-in requirement still refuse or send the
  user to add a factor. PicoIDP does not support the `claims` request parameter
  (`claims_parameter_supported: false`), so there is no "essential `acr`" to honour.
- **RP-initiated logout naming nothing.** A signed-in browser that arrives at `/oauth2/logout` with neither
  `id_token_hint` nor `client_id` is asked "Sign out of PicoIDP?" (the theme's wordmark, so an operator's
  own name where one is set), with a line saying that this signs out of every application in this browser.
  Confirming ends every session the browser holds, with the sign-ins made in them, as signing out of each
  would, and lands on the sign-in page, which now says "You have been signed out." A browser holding no
  session goes there straight away. `state` is passed back whenever the request redirects to a registered
  post-logout URI, as today.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `oidc`: authorization request (POST, PKCE per client), authorization code (exchange without PKCE),
  sign-in for authorization and effective sign-in requirement (`acr_values` as a preference),
  RP-initiated logout (nothing named).
- `directory`: a client's `require_pkce`.
- `admin-api`: `require_pkce` in client administration.
- `admin-ui`: the "Require PKCE" toggle in the client editor's Protocol rows.

## Impact

- `backend/migrations/{sqlite,postgres,mysql}/00014_require_pkce.sql`, `backend/internal/db` (migration test).
- `backend/internal/directory` (client model, validation, audit), `backend/internal/oidc` (authorize,
  token), `backend/internal/web` (POST route, RP logout, admin API field, sign-in page notice),
  `backend/internal/auth` (the enrolment plan under a preferred second factor).
- `frontend/projects/admin` (field, API type), `i18n/{en,de}/{signin,admin}.json`.
- Docs: `docs/users/applications.md`, `docs/admin/security.md`, `CHANGELOG.md`.
- `compliance/provision.py`: the conformance clients get `require_pkce: false`; `compliance/README.md`.
