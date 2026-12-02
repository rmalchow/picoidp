## Why

After `directory` the idp knows its users (`alice`, `admin@idp.acmealias.org`, …) but none of them can prove
who they are: the `users` table has no password column, there is no page to type one into, and nothing
remembers a browser between two requests. Everything still to come needs that. `oidc` issues tokens for
"the user signed in on this browser", `mfa` adds a second step *after* a password step, `admin-api` checks
who is calling, and the bootstrap administrator that `directory` creates on first start cannot do anything
until they can set a password and sign in.

This change makes the idp something a person can sign in to: passwords stored safely, a browser
**session** (a server-side record of "this browser belongs to alice, signed in at 09:12", found again
through a cookie), the server-rendered pages around it (`/login`, `/logout`, `/password/forgot`,
`/password/reset`, `/account`, and the root page `/`), password reset by email, and the protections those
pages need against guessing, forged form posts and open redirects.

## What Changes

- **Migration `00003_login`** in all three dialects (`backend/migrations/{sqlite,postgres,mysql}/`):
  - adds a nullable `password_hash` column to `users` (NULL: no password set yet, as for every existing
    user and for the bootstrap administrator until they use their link);
  - creates `sessions`: one row per signed-in browser, keyed by the SHA-256 hash of the cookie value, with
    the user, authentication time, authentication methods (`amr`, an OIDC term: "how did they prove it",
    here always `pwd`; `mfa` adds `otp`, `hwk`), last use, absolute expiry, client address and user agent;
  - creates `password_resets`: at most one row per user, holding the SHA-256 hash of the emailed token and
    its expiry.
- **Passwords**: Argon2id (a memory-hard password hash, the current OWASP recommendation) over
  HMAC-SHA256(pepper, password). A *pepper* is a secret mixed into every hash that lives in configuration,
  not in the database, so a stolen database dump alone cannot be brute-forced. Hashes are stored in *PHC
  format* (the self-describing `$argon2id$v=19$m=19456,t=2,p=1,…$salt$hash` string), which names the
  parameters and an id of the pepper used, so a successful sign-in can upgrade an old hash (*rehash*).
  Minimum length 12, no composition rules. New dependency `golang.org/x/crypto` (Argon2id is not in the
  standard library).
- **New settings** (all validated at start, as `platform` requires):
  - `IDP_PASSWORD_PEPPER` (required, base64 of ≥ 32 bytes) and `IDP_PASSWORD_PEPPER_PREVIOUS` (optional,
    for rotation);
  - `IDP_SESSION_IDLE_TIMEOUT` (default `8h`) and `IDP_SESSION_MAX_AGE` (default `168h`, seven days);
  - `IDP_TRUSTED_PROXIES` (default empty): which reverse proxies may tell idp the real client address
    through `X-Forwarded-For`; required in practice behind a reverse proxy, so the deployment example
    sets it and the binary warns once when it sees that header with the setting empty;
  - `IDP_SMTP_URL` (required, e.g. `smtps://idp:…@mail.example.org`) and `IDP_MAIL_FROM` (default
    `noreply@<host name of IDP_PUBLIC_URL>`, without port).
- **Server-rendered pages** (`html/template`, one layout, one embedded stylesheet, no JavaScript):
  - `GET /` redirects to `/account` when signed in, else to `/login`;
  - `/login` (username or email, and password; a safe `return` parameter), `/logout` (a confirmation page
    and a POST);
  - `/password/forgot` and `/password/reset` (the emailed link);
  - `/account`: change password, list own sessions and end any of them.
- **Protections**:
  - *CSRF* (cross-site request forgery: another site making the user's browser post a form to idp) is
    refused twice over: Go's `http.CrossOriginProtection` refuses cross-origin POSTs by the browser's
    `Sec-Fetch-Site`/`Origin` headers, and the forms that act on a session (sign-out, the account page)
    carry a token bound to that session;
  - a *sign-in throttle*: failures are counted in memory per account and per client address, and after
    five failures further attempts must wait a doubling delay (no lockout);
  - *safe return handling*: `/login?return=…` only ever goes back to a path on idp's own host, so the login
    page cannot be abused as an open redirect to a phishing site;
  - `Referrer-Policy: no-referrer`, `Cache-Control: no-store` and a strict Content-Security-Policy on every
    page (the reset token travels in a URL and must not leak through the `Referer` header).
- **Email**: an SMTP mailer on the standard library's `net/smtp`, plain-text templates embedded in the
  binary. A reset request is handled entirely in the background (lookup, token, email), so the response
  time never tells whether an address exists.
- **Bootstrap administrator**: when `directory`'s bootstrap creates the first administrator, the binary
  emails them a set-password link (a reset link by another name). The shaping proposal said "printed to the
  log"; that would put a live credential into the logs, which the project's rules forbid (design.md
  Decision 9).
- **Dev stack**: a `mailpit` service (a local mail catcher with a web inbox) behind the Traefik route
  `https://mail.idp.acmealias.org`; `development/dev up` generates a random `IDP_PASSWORD_PEPPER` into the
  untracked `development/.env` the first time; the idp service gets the new settings.

## Capabilities

### New Capabilities

- `authentication`: password storage and pepper, sign-in and the root page, sessions, the return target,
  sign-out, the account page, password reset and the bootstrap administrator's set-password email, audit of
  password writes, the sign-in throttle and client address, CSRF protection, email delivery, and the
  headers every page carries.

### Modified Capabilities

None. `platform` already covers what the new settings must obey (validated at start, credential values
never echoed, unknown names warned about, absolute URLs only from `IDP_PUBLIC_URL`, no secrets in logs).
`directory`'s requirements stay true as written: the bootstrap still creates exactly what it did, and the
audit trail requirement already covers the new password writes; what this change adds on top is stated in
`authentication`.

## Impact

- New packages: `backend/internal/auth` (passwords, sessions, resets, throttle, purge),
  `backend/internal/mail` (SMTP mailer and templates), `backend/internal/web` (pages, templates,
  stylesheet, CSRF, client address, return target).
- Changed: `internal/config` (seven settings), `internal/server` (`New` takes the routes to mount),
  `internal/directory` (one exported audit helper so `auth` records password writes in the same
  transaction), `cmd/idp` (wiring, the set-password email after bootstrap, the session purge, waiting for
  mail in flight at shutdown), `cmd/idp/main_test.go` (the new required settings).
- New migration `00003_login` in all three dialects.
- New dependency: `golang.org/x/crypto` (for `argon2` only).
- Dev stack: `mailpit` service and `mail.$BASE_DOMAIN` route, pepper generation in `development/dev`,
  `development/.env.example`, `docs/development.md`. Deployment: `deployment/README.md` and
  `deployment/docker-compose.example.yml` list the new required settings.
- What later changes build on: `mfa` inserts `/login/mfa` between password check and session creation and
  extends `amr`; `oidc` reads the session (`auth_time`, `amr`) and sends unauthenticated users to
  `/login?return=/oauth2/authorize?…`; `admin-api` calls the same "send reset email" function for
  administrators holding `credentials` and, on the base host, authenticates `/api` with the same session.
