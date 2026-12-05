---
title: Security considerations
description: The idp's security model from the operator's side, the settings and deployment choices that strengthen or weaken it, and a hardening checklist.
order: 7
---

## What the idp defends, and what it leaves to you

An identity provider is the key to every application that trusts it. The idp is built to keep its
own surface small (one binary, server-rendered sign-in pages without scripts except for passkeys, no
plugin system) and to store nothing that is directly usable when stolen. What remains for the
operator:

| The idp takes care of | You take care of |
|---|---|
| Password hashing (Argon2id + pepper), hashed session/refresh/reset tokens and client secrets, encrypted TOTP secrets and signing keys | Keeping the pepper, the key encryption key and backups away from the same people and places |
| Strict CSP, `nosniff`, `no-referrer`, `no-store`, no framing | TLS and HSTS at the proxy |
| Throttling password, code, passkey, reset and sign-up attempts per account and per client address | `IDP_TRUSTED_PROXIES`, so client addresses are real |
| Cross-origin checks on every state-changing request | Not exposing the admin app more widely than needed |
| An audit event for every directory write, in the same transaction | Shipping and keeping logs; the audit trail lives only in the database |
| No secrets in logs | Access to the host, the Docker socket and the environment |

## What a database thief gets

Assume someone obtains a copy of the database but not the environment:

| Table | Stored as | Usable by the thief? |
|---|---|---|
| `users.password_hash` | Argon2id over HMAC with the pepper | No offline guessing without the pepper |
| `sessions`, `grants` (refresh tokens, codes), `password_resets` | SHA-256 of 256-bit random values | No |
| `clients.secret_hash` | SHA-256 of a 256-bit secret | No |
| `totp_secrets`, `signing_keys` | AES-256-GCM under the key encryption key | No, without the key |
| `recovery_codes` | HMAC under a key derived from the key encryption key | No |
| `passkeys` | public keys only | No |
| `users`, `folders`, `memberships`, `acl_entries`, `audit_events`, `sessions` (IP address and user agent) | plain | **Yes**: the whole directory, email addresses, who has which rights, and the audit history are personal data |

With the database **and** the environment, an attacker can decrypt TOTP secrets and signing keys and
mint tokens that every client accepts. Treat that combination as a full compromise: rotate the key
encryption key (see [Keys and secrets](/docs/admin/keys-and-secrets/#if-the-key-is-lost-or-replaced)),
the pepper, every client secret, and sign everyone out.

## Transport and response headers

- Run the idp only behind TLS. `IDP_BASE_URL` and `IDP_ADMIN_URL` must be `https` (plain `http` only
  for `localhost`), and every cookie is `Secure` with the `__Host-` prefix, so a plain-HTTP
  deployment does not work at all.
- Add **HSTS** at the proxy; the idp does not send it.
- The idp sets on its pages:

| Response | Content-Security-Policy |
|---|---|
| Sign-in, reset, sign-up, notice pages | `default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'` |
| `/login`, `/login/mfa` (passkey script) | the above plus `script-src 'self'` |
| Profile and admin apps | `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'` |
| Avatars, theme images | `default-src 'none'; sandbox` |

  plus `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer` and, on pages and API
  responses, `Cache-Control: no-store`. Theme images and styles are served by the idp itself, so
  theming never loosens the policy.
- No scripts are needed to sign in with a password and TOTP or a recovery code; only passkeys need
  JavaScript.
- Do not let the proxy rewrite or strip these headers, and do not add a CDN cache in front of the
  idp.
- The OIDC endpoints that apps call from browsers (discovery, JWKS, token, userinfo, revoke,
  introspect) answer CORS with `*` and never use cookies.

## Cookies and sessions

| Cookie | Host | Purpose | Lifetime |
|---|---|---|---|
| `__Host-idp_session` | base host | the idp session | idle `IDP_SESSION_IDLE_TIMEOUT` (8h), at most `IDP_SESSION_MAX_AGE` (168h) |
| `__Host-idp_mfa` | base host | pending second-factor step, encrypted, no server state | 5 minutes |
| `__Host-idp_admin` | admin host | the admin session (separate admin host only) | at most 8 hours, ends with the idp session |
| `__Host-idp_admin_flow_…` | admin host | state of one admin sign-in flow, encrypted | 10 minutes |

All are host-only, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`. Cookie values are 256 random
bits; the database stores only their SHA-256.

An admin sign-in that outlives its flow cookie (a sign-in page left open longer than 10 minutes) is
restarted once automatically and returns to `/admin/`; nothing is redeemed without the cookie.

Sessions end on idle timeout, maximum age, sign-out, or when the user is disabled, expires or is
deleted, and they do not come back when the user is re-enabled. Refresh tokens without
`offline_access` die with the session; with `offline_access` they survive it (30 days after last use,
at most 90 days) but not a disabled user, nor a credential change: a password reset, a password
change and setting up the first second factor also revoke every `offline_access` refresh token of
the user, those of the browser the change was made in included. Online refresh tokens keep depending
on their session only. Shorten `IDP_SESSION_MAX_AGE` (e.g. `24h`) if shared or
unmanaged devices are common among your users.

**Sign everyone out** (after a compromise): `DELETE FROM sessions;` ends every browser and admin
session and every online refresh token; `DELETE FROM grants;` additionally revokes every refresh
token, offline ones included. Access tokens already issued stay valid until they expire (5 minutes by
default), but userinfo and introspection re-check the user and the client at every call.

For a **single user**, changing their password is their own remedy after a compromise: it ends their
other sessions and every long-lived application sign-in. A change keeps the browser it is made in, so
it helps only from a browser the intruder no longer holds: if in doubt, sign out there and change the
password from another browser, or use **Forgot your password?**, which ends every session.
`DELETE FROM grants;` stays the way to do it for everyone at once.

## Throttling and the client address

There is no account lockout: lockouts let anyone lock anyone out. Instead, after **five** failures of
a key, each further attempt is refused with 429 (without checking anything and without sending mail)
until a delay has passed, starting at one second and doubling:

| Counted per | Cap of the delay |
|---|---|
| account name as typed (sign-in), password change, sign-up email address | 1 minute |
| user's second-factor attempts (TOTP, recovery codes) | 15 minutes; forgotten only after a success or 24 hours |
| client address (sign-in, second factor, passkey, reset requests, sign-up, sign-up confirmation) | 15 minutes |

IPv6 addresses are counted per /64. Counts live in memory, per process.

The per-address counters only work when the address is the real client's:

- **Behind a proxy, set `IDP_TRUSTED_PROXIES`.** Unset, every request comes from the proxy, so one
  attacker's failures slow down all users. The idp logs once:
  `request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is empty; client addresses are the proxy's`.
- **Keep it narrow.** The idp believes `X-Forwarded-For` from any listed address. The example's
  `172.16.0.0/12` covers every default Docker network; any container on the host that can reach the
  idp directly can then claim any client address and dodge the per-address throttle. List the
  proxy's address or its network only, and do not publish the idp's port beyond loopback.
- **Never list a range that includes clients.** That lets clients forge their address.
- Exposed directly without a proxy, leave it empty: the peer address is the client.

### Client addresses

The client address is personal data. Besides throttling (in memory) and a user's own session overview,
it is **recorded** in the access log (`client`) and on audit events, in the form
`IDP_AUDIT_CLIENT_ADDRESS` chooses:

| Value | Recorded for `203.0.113.7` | for `2001:db8:1:2::7` |
|---|---|---|
| `full` (default) | `203.0.113.7` | `2001:db8:1:2::7` |
| `truncated` | `203.0.113.0/24` | `2001:db8:1::/48` (coarser than the throttle's /64) |
| `none` | nothing | nothing |

The setting decides what is stored, so `truncated` and `none` also protect backups and dumps. Events
recorded earlier keep their form. In the admin app and API, an event's address is shown only to
**instance administrators** (`admin` held recursively on `/`); a delegate reading a user's Audit
section sees the events without it. The access log keeps addresses as long as you keep logs.

## Request limits

- Every form post to the sign-in pages and every JSON body of the APIs is read up to **64 KiB** and no
  further; the OIDC token, revocation and introspection endpoints likewise. Avatar and theme image
  uploads keep their own limits (256 KiB and 2 MiB).
- Every field has a maximum: a sign-in name 254 characters (an email address), a password 1024, a
  username 64, display names 128, codes 32, link tokens 100, a `client_id` 64, a post-logout URI and
  `state` 512. Longer input is answered like any other wrong input (for sign-in: like an unknown
  name, counted per client address only), is never looked up or hashed, and is never shown back on a
  page. A JSON body over the limit is answered with 413.
- The pages read forms only as `application/x-www-form-urlencoded`. A script that posts to them with
  `curl -F` (multipart) gets an empty form; use `--data-urlencode`.
- If the proxy sets a body limit of its own, keep it at least 64 KiB on the idp's routes, and above
  the image limits on `/api/me/avatar` and the theme image routes (`…/theme/logo`, `…/theme/background`).

## The admin app

The admin app is the most valuable target. Two layouts (see [Overview](/docs/admin/overview/#base-host-and-admin-host)):

**One host** (`IDP_BASE_URL` only): the admin API accepts the ordinary idp session. Simple, but any
XSS or session theft on the base host's origin reaches the admin API, and the admin app is reachable
wherever the sign-in pages are.

**Separate admin host** (`IDP_ADMIN_URL` set), recommended for anything beyond a trial:

- The admin app and admin API exist only on the admin host; the base host answers the admin API with
  404.
- The admin host has its own session (`__Host-idp_admin`), obtained through a full authorization-code
  flow with PKCE (built-in client `idp-admin`), valid at most 8 hours and only while the idp session
  lives. The idp session cookie is never read or set on the admin host.
- State-changing admin API requests are refused when the browser marks them as cross-origin **or
  same-site**, so pages on the base host or other subdomains cannot drive the admin API.
- You can restrict the admin host at the proxy (VPN, office addresses, client certificates) without
  affecting sign-in for applications. Leave the base host reachable for everyone who signs in.

Use a separate host name (`admin.idp.example.com`), not another port: cookies are not isolated by
port, and the idp refuses an admin URL on the base URL's host.

### MFA for administrators

The admin app is governed by the **default** sign-in policy (never a client's override), in both
layouts. A session that does not meet it is not an admin caller (the admin API answers 401) but is
not ended, so the user can still reach My profile to enrol a factor.

- Set `require_mfa` on the default, in the admin app (Settings → Sign-in) or pinned by
  `IDP_SETTING_REQUIRE_MFA=true`. If some applications must not require MFA, make `require_mfa`
  overridable and switch it off on those clients.
- `require_passkey` on the default makes the admin app phishing-resistant, but also applies to every
  client that does not override it.
- Enrol a second factor for the bootstrap administrator before switching either on; a configured
  (pinned) value cannot be undone from the app. See
  [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).
- The passkey table (Settings → Sign-in strength) weakens this where it lets a kind without PIN or
  biometrics sign in: such a key alone gives a `pwd`-level session, which does not satisfy
  `require_mfa`, but without `require_mfa` it reaches the admin app. My profile and the admin app on
  the base host are judged by the default's table.
- The kind of a passkey (security key or synced) is what the authenticator says about itself: the
  idp does not verify the device (no attestation). A table that trusts security keys more than synced
  passkeys protects against a taken-over cloud account, not against a user who wants to cheat.

### Delegation pitfalls

Permissions can be delegated per folder. Some grants are stronger than they look; the
[user documentation](/docs/users/permissions/) explains them, in short:

- `members` on a group is as strong as the group (the holder can add themselves).
- `write` plus `credentials` on a user is acting as that user (change the email, send the reset).
- `create` in a folder hands a new user everything that folder and its ancestors hold as principals.
- `acl` on a folder lets the holder grant rights on it to the folders above it, up to the root
  folder, which means everybody.
- `write` on a user lets them change that user's email address in the admin app (My profile never
  changes it). A changed address is **unverified**: the `email_verified` claim says `false`, the
  user's next sign-in asks for a code or link mailed to the new address, and `/password/forgot`
  mails nothing there. So `write` alone no longer leads to a takeover through the public password
  reset, and a user with `write` on **themselves** can no longer claim an address towards
  applications that trust `email_verified` (applications that ignore the claim still believe any
  address).
- **What remains: the verification link works on any device.** A delegate holding `write` on alice
  can set alice's address to one the delegate reads, and wait. When alice next signs in (with her
  correct password and second factor, within the 30 minutes of the pending verification), the
  verification mail goes to the delegate, who confirms its link; the address is then verified and
  `/password/forgot` for alice mails the delegate. Alice sees the foreign domain on the page
  (`d***@evil.example`) and cannot finish her own sign-in; the address change (`user.update`) and the
  verification (`user.email.verified`, `"via": "link"`) are both in the audit log. Treat `write` on
  a user as close to taking that account over: grant it only to people you would trust with the
  account, and look into a `user.email.verified` by link that follows an address change by someone
  other than the user.

### No administrator left

Nothing in the idp prevents revoking the last `admin` entry, emptying `admins`, or disabling the
last administrator, and the bootstrap runs only on an empty directory. Keep at least two
administrators with second factors. Recovery is by SQL, see
[Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).

## Self sign-up

Sign-up is closed unless an administrator (or the [settings file](/docs/admin/preconfigured-settings/))
turns on `allow_signup` **and** names an existing sign-up folder. Opening it on a public base host
means anyone on the internet can create an account. Before you do:

- **A new user holds exactly what the sign-up folder and every folder above it hold as principals**:
  ACL entries granted to those folders, and admission to every client that lists one of those
  folders (or the root folder `/`) under "Who may sign in". Sign-up writes no entry and no
  membership. Put the sign-up folder somewhere whose ancestors grant nothing you would not give a
  stranger. A sign-up folder directly under a root folder that is listed on clients admits sign-ups
  to all those clients.
- The admin app shows "Users who sign up can sign in to: …" for the default, and warns on a client
  whose principals do not admit the sign-up folder. Check that list after every change to principals.
- **Require approval** (`require_approval`) unless open registration is the point. Accounts awaiting
  approval cannot sign in or reset their password. Approvers are the active holders of recursive
  `write` on the new user, mailed at most once an hour each. Reject = delete the user; block = disable
  it (keeps the username and address taken).
- Sign-up does not reveal whether an address is registered, creates no account and reserves no
  username or address until the link is confirmed with the chosen password, and puts nothing typed
  into the mail. Until then the sign-up waits in `pending_signups` for at most 24 hours, the link
  carrying only a random token stored as its hash. The per-address throttle
  and the 30-mails-per-minute cap limit abuse as a mail cannon (see [Mail](/docs/admin/mail/#sign-up-and-mail-abuse)).
- There is no CAPTCHA. A determined attacker can still create accounts at the throttle's pace;
  approval is the control against that.
- Per-client sign-up (a client's own `allow_signup` and folder) is possible only for fields the
  default makes overridable.

## Applications (clients)

- Authorization code with PKCE `S256` is the only flow, also for confidential clients; redirect URIs
  are matched exactly and must be `https` (or `http` on loopback). There is no implicit flow and no
  password grant.
- A new client admits nobody until principals are listed. Listing the root folder `/` admits every
  active user.
- There is no consent screen: admitted users are signed in to the client directly. Register only
  applications you trust.
- Client secrets are shown once. Rotate them in the admin app when someone who saw them leaves.

## Audit trail

Every directory write (users, groups, folders, memberships, ACL entries, clients and their secrets
and principals, theme and policy changes, password sets and resets, second-factor changes, sign-ups,
approvals) records an event in `audit_events` in the same transaction: no write without its event.
Events name the actor (a user, or `system` for the bootstrap, membership expiry and migrations), the
target and a JSON detail without secrets, and keep the actor's name after the actor is deleted.
Administrators read it in the admin app and through the admin API, limited to what they may read.

Sign-ins are audited too: every completed sign-in (`signin.success`), every failed password,
passkey, second-factor or email-code check (`signin.failure`), the first throttle refusal of each
episode (`signin.throttled`) and every self-service reset request (`user.password.reset.request`).
A failure has the actor `anonymous` and targets the user the entered name resolves to; for a name
that matches nobody it has no target and the entered text is **not** stored (people type passwords
into the name field). Codes, passwords, tokens and links are never recorded. Events recorded while
serving a request carry the client address (above). Hourly counts of the same events are kept 13
months in `event_counts` for the sign-in statistics on the admin app's Overview.

Limits to know:

- **Not audited:** sign-outs and token issuance (those appear only in the request log as paths and
  statuses); a wrong current password when a signed-in user changes it (its throttle refusals are);
  preconfigured settings (they are deployment); changes made directly in SQL.
- **No retention:** events are never purged; the table only grows. Plan for it in backups, and
  delete old events in SQL yourself if a retention period applies to you.
- **Not tamper-proof:** anyone with write access to the database can change it. Ship backups or a
  replica off-host if you need evidence that survives a database compromise.

## Logging

- One access-log line per request: method, path, status, duration, request id and the client
  address as `IDP_AUDIT_CLIENT_ADDRESS` chooses. **Query strings are never logged**, because
  authorization codes, `state` and reset tokens travel in them.
- Refused token requests are logged without any request value except a client id that resolved to
  an existing client and a supported grant type.
- Passwords, codes, tokens, links carrying tokens, keys, cookies and the passwords inside
  `IDP_DATABASE_URL` and `IDP_SMTP_URL` are never logged. At `debug`, SQL is logged without parameter
  values.
- Logs do contain user ids, usernames (e.g. `set-password email queued`), client ids and the paths
  users visit: personal data, handle them like the database.
- An unknown `IDP_*` variable is logged by **name only**, in case a secret was pasted into the wrong
  variable.

## Several replicas

On PostgreSQL or MariaDB you may run several replicas behind the proxy. Sessions and sign-ins live in
the database and every short-lived state is in encrypted cookies, so no sticky routing is needed.
But:

- every replica needs the same `IDP_BASE_URL`, `IDP_ADMIN_URL`, pepper, key encryption key and
  settings;
- throttles, the sign-up mail cap and the approver-mail limit are **per process**, so an attacker
  spreading attempts across replicas gets proportionally more tries;
- clocks must be synchronised (TOTP accepts only the neighbouring 30-second steps; signing keys are
  chosen by the clock);
- upgrades need all replicas stopped (see [Operations](/docs/admin/operations/#upgrades)).

## Backups contain secrets

A database backup holds the whole directory, all audit history, theme images, and every encrypted
TOTP secret and signing key. Encrypt backups, restrict who can read them, and store the pepper and
key encryption key **apart from them** (see [Keys and secrets](/docs/admin/keys-and-secrets/#backing-up-secrets)).

## Hardening checklist

- [ ] TLS at the proxy, HSTS added, `IDP_BASE_URL` is `https`.
- [ ] The idp's port is reachable only from the proxy (loopback or an internal network).
- [ ] The proxy keeps the `Host` header and appends `X-Forwarded-For`; `IDP_TRUSTED_PROXIES` lists
      exactly the proxy.
- [ ] `IDP_ADMIN_URL` set to a separate host; that host restricted at the proxy where possible.
- [ ] The default sign-in policy requires MFA (or a passkey) and every administrator has a second
      factor; at least two administrators exist.
- [ ] The default's passkey table left at the built-ins (PIN-less passkeys only as second factor)
      unless you understand the trade-off; `IDP_PASSKEY_LEVEL` removed after upgrading.
- [ ] Pepper and key encryption key generated with `openssl rand -base64 32`, stored outside the
      compose file, backed up apart from the database.
- [ ] Database backups encrypted and tested by a restore.
- [ ] SMTP over TLS with credentials, or a relay on a trusted network; SPF/DKIM/DMARC for the sender
      domain.
- [ ] Sign-up closed, or open with approval into a folder whose ancestors grant nothing unintended.
- [ ] Clients list only the principals they need; no client lists `/` by accident.
- [ ] `write` on users granted only to people you would trust with those accounts (an address they
      set can be verified through the next sign-in's link, see Delegation pitfalls); applications
      that link accounts by email check `email_verified`.
- [ ] Image pinned to a SHA tag; upgrades follow the [upgrade procedure](/docs/admin/operations/#upgrades).
- [ ] Logs shipped and retained according to your privacy rules.
- [ ] Host clock synchronised by NTP.
- [ ] Access to the Docker socket and the host's environment limited to operators.
