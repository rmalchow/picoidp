## Why

Today the only way a person signs in to an application through PicoIDP is the *authorization code flow*: the
application sends the browser to `/oauth2/authorize`, the user signs in there, and PicoIDP redirects the browser
back to the application's registered `redirect_uri` with a one-time code. That needs a browser **on the same
device as the application**, and a URL the idp can redirect to.

Some applications have neither:

- **Command-line tools** on a server reached over SSH, such as `kubectl` with the `kubelogin` plugin, the `vault`
  CLI or a home-grown deployment script. There is no browser on that machine, and no local web server the idp
  could redirect to.
- **TVs and set-top boxes**, such as a Jellyfin app on a smart TV, where typing a password with a remote control
  is painful and a passkey is impossible.

The standard answer is the **OAuth 2.0 Device Authorization Grant** (RFC 8628, "device flow" for short). The
device asks the idp for a pair of codes, shows the user a short code and a URL, and waits; the user opens the URL
on a phone or laptop, types the short code, signs in there as usual, and confirms; the device, which has been
asking the idp every few seconds, then receives its tokens. Every larger identity provider offers it (Keycloak,
Authentik, Zitadel, Entra ID), and it is how `kubelogin`, the GitHub CLI and most TV apps sign in.

PicoIDP's admin app already shows the grant type as a toggle labelled "Device flow", always disabled and named
"Not supported by this idp" (`frontend/projects/admin/src/app/fields.ts`, `GRANTS`). This change makes it
work. It is item C of the roadmap shaping proposal (`docs/proposals/roadmap/`, change C1 in its `changes.html`).

## What Changes

A walkthrough first, with the local issuer `https://www.idp.acmealias.org` and a public client `kubectl` that an
administrator has given the grant types *Device flow* and `refresh_token`:

1. `kubelogin` posts `client_id=kubectl&scope=openid offline_access` to the new endpoint
   `POST /oauth2/device_authorization`.
2. PicoIDP answers
   `{"device_code": "Q3Jp…43 characters…", "user_code": "KDRT-WQPL", "verification_uri": "https://www.idp.acmealias.org/device", "verification_uri_complete": "https://www.idp.acmealias.org/device?user_code=KDRT-WQPL", "expires_in": 600, "interval": 5}`.
   `kubelogin` prints "Open https://www.idp.acmealias.org/device and enter KDRT-WQPL".
3. Every 5 seconds `kubelogin` posts `grant_type=urn:ietf:params:oauth:grant-type:device_code&device_code=Q3Jp…&client_id=kubectl`
   to the existing `/oauth2/token` and gets `{"error": "authorization_pending"}`.
4. On her laptop, alice opens `/device`, types `KDRT-WQPL` into two boxes of four letters (the same two boxes as
   the mail code page) and presses Continue. Her browser holds no session for `kubectl`, so she lands on the
   ordinary sign-in page (with the band "Signing in to kubectl" and kubectl's theme), signs in with her password
   and authenticator code, and comes back to a **confirmation page**: kubectl's logo and name, her account, what the
   device will get ("Stay signed in"), the warning "Only allow this if you started it yourself, just now, on a
   device in front of you.", and Deny / Allow. (The code is not shown again: only its hash is stored, and she
   typed it a moment ago in this same browser.)
5. She presses Allow. The page says her device is signed in. `kubelogin`'s next poll receives an access token,
   an ID token and a refresh token, exactly as from a code exchange.

In detail:

- **New endpoint `POST /oauth2/device_authorization`** (machine endpoint: JSON, no cookie, CORS like `/oauth2/token`).
  It authenticates the client as the token endpoint does, refuses a client not allowed the device grant
  (`unauthorized_client`) or a scope without `openid` (`invalid_scope`), and stores a new row in a new table
  `device_authorizations`. At most 30 a minute per client address.
- **Two codes per row.** The *device code* (what the device keeps and polls with) is 32 random bytes, base64url,
  stored only as its SHA-256. The *user code* (what the person types) is 8 letters from the 20-letter alphabet
  `BCDFGHJKLMNPQRSTVWXZ` (no vowels, so no words; no digits, so nothing to confuse), shown `KDRT-WQPL`, stored only
  as its SHA-256, valid 10 minutes.
- **New grant type at `/oauth2/token`:** `urn:ietf:params:oauth:grant-type:device_code`, answering
  `authorization_pending`, `slow_down` (polled sooner than 5 seconds after the last poll), `access_denied` (the
  user pressed Deny), `expired_token` (past the 10 minutes), and the tokens once, after Allow.
- **New pages `/device` and `/device/confirm`.** `/device` takes the code (prefilled from `?user_code=`, never
  checked on GET). A wrong code says only "That code was not accepted", never which application a right one
  would belong to; entries are throttled per client address on a count of their own. A right code leads to
  `/device/confirm?id=…`, bound by a short-lived cookie to the browser that entered the code (a forwarded
  confirmation link leads any other browser back to the empty entry page), which needs the browser's session for
  the device's client, so the ordinary sign-in,
  step-up, enrolment and client gate all apply unchanged, then shows the confirmation page. The confirmation
  page is **always** shown, also for clients with implicit consent and when the stored consent already covers
  the scopes; for a client that asks for consent it is also the consent page, and Allow stores the consent.
- **The result is an ordinary `grants` row**, bound to the confirming browser's session for the client: refresh
  tokens, `offline_access`, revocation, introspection, "Consent at use" and the session list in My profile all
  work on it unchanged. A device sign-in without `offline_access` ends with that browser session, as every
  online sign-in does; all devices confirmed from one browser session end together with it.
  Allow records a new audit event `device.approve` (actor and target the user, related
  object the client, the confirming browser's address).
- **The grant type becomes choosable per client.** The admin app's "Device flow" toggle becomes operable for
  public and confidential clients; `refresh_token` now needs `authorization_code` *or* the device grant, so a
  CLI client can be `device_code refresh_token` without any redirect URI. UserInfo and introspection accept user
  tokens of a client that allows either.
- **Discovery** advertises `device_authorization_endpoint` and the new grant type, on top of the
  `ui_locales_supported` that `i18n-sign-in` adds; that change is implemented and archived first.
- **Every page text in the catalogs** of `i18n-sign-in`, English and German, and the language picker's links for
  the two new pages.
- **Metrics**: the grant label of `picoidp_tokens_issued_total` (change `metrics`) gains the URN, at zero from
  the start.
- **Throttle details**: the user-code count per address is forgotten only 24 hours after its last entry (as a
  user's second-factor count), and a right code never clears it.
- **Migration 00013** (all three dialects) creates `device_authorizations`; on MariaDB it also widens
  `clients.grant_types` from `VARCHAR(64)` to `VARCHAR(128)`, since the URN alone is 44 characters.
- **Docs**: users (`docs/users/applications.md` grant types, `docs/users/signing-in.md` a new "Signing in on a
  device"), admin (`docs/admin/security.md`: phishing, throttle), `docs/users/audit-log.md` (`device.approve`),
  README feature line, `CHANGELOG.md`.

Not in this change: `acr_values`, `nonce` or `prompt` on the device authorization request (ignored); a
"remember this device" that skips the confirmation; statistics for device sign-ins; the marketing site and the
comparison table, which live outside this repository.

## Capabilities

### New Capabilities

None: the device flow is part of the OpenID Connect provider (`oidc`) and its pages part of `authentication`.

### Modified Capabilities

- `oidc`: new requirements Device authorization request, Device confirmation, Device access token request;
  modified Discovery (endpoint and grant type), Client settings (the grant type, `refresh_token`'s
  precondition), UserInfo and Introspection (tokens of a client allowing either user grant), Refused token
  requests (four grant types; the device authorization endpoint's refusals), Effective sign-in requirement (the device confirmation as a return target).
- `authentication`: new requirements Device code page and Device confirmation page; modified Sign-in throttle
  (user code entries, forgotten after 24 hours), Cross-site request forgery (the two device forms), Page responses (script on `/device`),
  Session per application and Client band (the device confirmation as a return target).
- `theming`: modified Theme of a page (the device confirmation and the sign-in pages leading to it).
- `admin-ui`: modified Client editor (the Device flow toggle becomes operable).

## Impact

- Backend: `internal/oidc` (new `device.go`; `endpoints.go` Mount and discovery; `token.go` grant types, the
  switch in `token()`, `tokenClient`; `authorize.go` the sign-in judgement extracted for reuse; `keys.go` purge),
  `internal/directory/clients.go` (the grant type constant, validation), `internal/auth` (throttle keys for user
  code entries and device authorizations), `internal/web` (new `device.go`, templates `device.html` and
  `device-confirm.html`, return-target helpers in `policy.go` and `theme.go`, routes in `web.go`), `static/code.js`
  (alphabet and case from the page), migrations 00013 ×3.
- `internal/i18n` (catalog entries en and de, `keys.go`), `internal/metrics` (the grant label value).
- Frontend: admin `fields.ts` (the toggle), `audit-list.ts` (the event's words).
- One table, one endpoint, two pages (four routes), one cookie (`__Host-idp_device`), one grant type, one audit
  event; no setting, no dependency.
