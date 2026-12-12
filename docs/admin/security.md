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
| Password hashing (Argon2id + pepper), hashed session/refresh tokens, mail codes and client secrets, encrypted TOTP secrets and signing keys | Keeping the pepper, the key encryption key and backups away from the same people and places |
| Strict CSP, `nosniff`, `no-referrer`, `no-store`, no framing | TLS and HSTS at the proxy |
| Throttling password, code, passkey, mail-code and sign-up attempts, capping code mails, per account and per client address | `IDP_TRUSTED_PROXIES`, so client addresses are real |
| Cross-origin checks on every state-changing request | Not exposing the admin app more widely than needed |
| An audit event for every directory write, in the same transaction | Shipping and keeping logs; the audit trail lives only in the database |
| No secrets in logs | Access to the host, the Docker socket and the environment |
| No user, client, address or request input in the metrics | Keeping the metrics port (`IDP_METRICS_ADDR`), which needs no credentials and shows the release and traffic volumes, on an internal network |

## What a database thief gets

Assume someone obtains a copy of the database but not the environment:

| Table | Stored as | Usable by the thief? |
|---|---|---|
| `users.password_hash` | Argon2id over HMAC with the pepper | No offline guessing without the pepper |
| `sessions`, `grants` (refresh tokens, codes) | SHA-256 of 256-bit random values | No |
| `mail_codes` | HMAC under a key derived from the key encryption key, valid 10 minutes | No |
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
| Sign-in, code, new-password, sign-up, notice pages | `default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'` |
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
| `__Host-idp_session` | base host | the browser token: names the browser and so every session it holds, one per application | each session: idle `IDP_SESSION_IDLE_TIMEOUT` (8h), at most `IDP_SESSION_MAX_AGE` (168h) |
| `__Host-idp_remember` | base host | "Remember me": names the browser's remembered sign-in, encrypted; opens nothing without the browser's key | 30 days, renewed at every use |
| `__Host-idp_signin` | base host | the pending sign-in flow (name, steps passed, credential stamp), encrypted; its mail code is the only server state | 15 minutes from its last step |
| `__Host-idp_admin` | admin host, or the base host without `IDP_ADMIN_URL` | the admin session | 1 hour without a request, at most 8 hours; ends with the admin app's session, on any password or factor change (one made in the admin app's own sign-in keeps it), at sign-out and when the browser enters again |
| `__Host-idp_admin_flow_…` | same as `__Host-idp_admin` | state of one admin entry flow, encrypted | 10 minutes |

All are host-only, `Path=/`, `Secure`, `HttpOnly`; `__Host-idp_admin` is `SameSite=Strict`, the others
`SameSite=Lax`. Cookie values are 256 random bits; the database stores only their SHA-256.

**Sessions per application.** A sign-in is for one application: My profile, the admin app (the
built-in client `idp-admin`) or one client. Each is a session of its own, stored with its application
and the hash of the browser token, and idles and ends on its own; the authorization endpoint, My
profile and the admin entry each use only the session for their application, so signing in to one
does not open another. Every sign-in, every step-up (a second factor added to a signed-in session)
and "Confirm it's you" issues a new browser token: the same
user's other sessions in that browser move to it, another user's sessions in that browser are deleted.
A sign-out ends one application's session; the cookie is cleared once the browser holds none.

**What a copied cookie opens:** every application the browser is signed in to, until each session
ends; nothing the browser has not signed in to. A cookie from before the browser's latest sign-in
opens nothing (the token was replaced). The forms' CSRF tokens are bound to the browser token, so a
form loaded before a sign-in in another tab is refused as expired.

An admin entry that outlives its flow cookie (a sign-in page left open longer than 10 minutes) is
restarted once automatically and returns to `/admin/`; nothing is redeemed without the cookie.

Sessions end on idle timeout, maximum age, sign-out of their application, another user's sign-in in
the same browser, deletion of their client, or when the user is disabled, expires or is deleted, and
they do not come back when the user is re-enabled. Refresh tokens without `offline_access` die with
their session; with `offline_access` they survive its running out (30 days after last use, at most 90
days) but not an explicit end of that session (sign-out, RP-initiated logout, ending it in My
profile), a disabled user, nor a credential change: every password set (a mailed code
or a change in My profile) and setting up the first second factor also revoke every `offline_access` refresh token of
the user, those of the browser the change was made in included. Online refresh tokens keep depending
on their session only. Shorten `IDP_SESSION_MAX_AGE` (e.g. `24h`) if shared or
unmanaged devices are common among your users.

**Remembered sign-ins ("Remember me").** A user who ticks the box makes their browser remembered for
30 days after its last use: a sign-in to another application, or after the browser was closed, then
needs no password. The browser holds a P-256 key made with WebCrypto, **not extractable**, in its site
storage; the idp stores its public key, and the `__Host-idp_remember` cookie names the row. To be let
in, the browser signs a challenge (32 random bytes, valid 2 minutes, usable once, bound to the row and
the target) on the page `/login/resume`. The session made carries the factors and the `auth_time` of
the original sign-in, without a mailed code; one per browser, at most 20 per user (the least recently
used goes).

**Known browser.** The key is not extractable by a page, but on disk it sits in the browser profile,
which infostealer malware copies whole. Two checks, after the signature, end a remembered sign-in that
resumes from somewhere else:

- **Device.** When the box is ticked and at every resume, the page reads four properties of the
  machine (logical cores, platform, the graphics card's vendor and model from WebGL, the time zone) and
  posts only the SHA-256 of them; the row stores an HMAC of that under the key encryption key (purpose
  `idp/remember-device`), bound to the row. The values never leave the browser.
- **Network.** Every completed sign-in (not a step-up) makes the client's IPv4 /24 or IPv6 /48 known
  for the user, as an HMAC bound to the user, never the address; a resume must come from one of the
  user's known networks. A network is forgotten after 14 days unused, at a credential change (all but
  the one the change was made from), and beyond 20 per user.

A failing check ends the remembered sign-in, records `remember.mismatch` (`check`: `device`,
`network` or `both`, nothing else), mails the user once, and shows the password page. A matching check
grants nothing by itself: an attacker on the victim's machine reads the same values, so a careful one
can still replay a copied profile, from a known network, for up to 30 days; the checks stop naive
replays. Behind a proxy, `IDP_TRUSTED_PROXIES` must be right, or every user shares the proxy's network.

| Threat | Outcome |
|---|---|
| remembered cookie copied to another machine | worthless: without the key the resume page posts no valid signature, which **ends** the remembered sign-in (audited `remember.forget`, `via: signature`); without scripts it gets the password page |
| remembered cookie forged | refused: it is sealed under the key encryption key |
| database stolen | public keys, hashed challenges, and keyed hashes of device values and networks, which cannot be tried without the key encryption key |
| a script injected into the idp's origin (XSS) | can resume while it runs: non-extractable stops copying the key, not using it. The defence is the CSP (scripts only from `'self'`), as for the session cookie |
| browser profile copied by malware to another machine | the signature verifies, but the device or the network differs: the remembered sign-in **ends**, audited `remember.mismatch`, the user is mailed. A copy that also fakes the four properties and comes from a known network is not stopped |
| local malware | out of scope; "Forget" or a password change from another device |
| a stolen or replayed challenge | useless: signed by the key, single use, 2 minutes |
| a site posting to the resume or forget forms | refused: cross-site posts are refused, the card forms carry tokens bound to the row |

**No maximum age.** A browser used at least once every 30 days stays remembered indefinitely, with the
original `auth_time` in its tokens. Applications that need a recent sign-in send `prompt=login`, which a
remembered browser never satisfies, or `max_age`, which it satisfies only while the remembered
`auth_time` is within it. Never let in automatically: the
admin app (the user presses the card, and its own requirement applies), a browser where another user
is signed in, a sign-out landing.

Remembered sign-ins end at the user's ×, at "Forget" in My profile, after 30 days unused, at a
device or network mismatch, at a
credential change (password set, factor added or removed: all but the browser making the change), when
the user is disabled, expires or is deleted (not revived), and, for those made with a passkey alone,
when passkeys may no longer sign in on their own. **Administrators** end a user's remembered sign-ins
by disabling the account or removing their second factors; `DELETE FROM remembered_sign_ins;` ends
every one.

**Sign everyone out** (after a compromise): `DELETE FROM sessions; DELETE FROM remembered_sign_ins;` ends every
session and remembered sign-in of every browser and every admin session and every online refresh token; `DELETE FROM grants;` additionally revokes every refresh
token, offline ones included. Access tokens already issued stay valid until they expire (5 minutes by
default) for an application that checks them on its own, but userinfo and introspection re-check the
user and the client at every call, and refuse an access token at once when its application sign-in
has ended.

**Ending an application sign-in ends its access tokens.** Each access token issued for a user names
its application sign-in (a keyed hash of it, claim `grant_ref`). Userinfo and introspection refuse the
token as soon as that sign-in is gone: when its code was presented a second time (a stolen code),
its refresh token was revoked or reused, the browser signed out, the user withdrew consent or changed
a credential (offline sign-ins), or the sign-in was deleted (`DELETE FROM grants;`). An application
that verifies the JWT itself only learns of it at the token's expiry. Access tokens issued before
this release carry no reference and are judged as before until they expire (at most the client's
access token lifetime: 5 minutes by default, 1 hour at most).

For a **single user**, changing their password is their own remedy after a compromise: it ends their
other sessions and every long-lived application sign-in. A change keeps the browser it is made in, so
it helps only from a browser the intruder no longer holds: if in doubt, sign out there and change the
password from another browser, or use **Forgot your password?**, which ends every earlier session.
`DELETE FROM grants;` stays the way to do it for everyone at once.

**Accepted limits.** Known and left as they are:

- The code page answers a little faster when no code exists for the flow, so timing it can hint
  whether "Forgot your password?" found an active account with a verified address. Forgot's
  throttle and the 5 tries per code slow this down.
- A captured `__Host-idp_signin` cookie can be replayed until it expires (15 minutes after its last
  step), like any stolen cookie; a password or factor change voids it at once.
- An administrator acting on **their own** account through the admin API (removing their second
  factors, changing their email) needs no fresh proof, unlike My profile: the admin session itself
  was entered with one, at most 8 hours ago.
- Introspection of an access token (a JWT) checks the user, the client and that the sign-in it came
  from still exists, not how that sign-in was made: after a sign-in setting or a client's requirement is raised, access tokens already issued stay active until they
  expire (5 minutes by default); refresh tokens are refused at once.

## Throttling and the client address

There is no account lockout: lockouts let anyone lock anyone out. Instead, after **five** failures of
a key, each further attempt is refused with 429 (without checking anything and without sending mail)
until a delay has passed, starting at one second and doubling:

| Counted per | Cap of the delay |
|---|---|
| account name as typed (sign-in), account name as typed with the client address (mail codes), sign-up email address | 1 minute |
| user's second-factor attempts (TOTP, recovery codes) | 15 minutes; forgotten only after a success or 24 hours |
| client address (sign-in, second factor, passkey, mail codes, sign-up) | 15 minutes |
| client address, device codes entered at `/device` (a count of its own) | 15 minutes; forgotten only 24 hours after the last entry, and a right code takes back only its own entry |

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

In both layouts the admin app has a session of its own, `__Host-idp_admin`, made through an
authorization-code flow with PKCE of the built-in client `idp-admin` (`/admin/login`). The admin API
reads only that cookie, never the idp session.

- Entering needs a factor the user holds, proved within the last 5 minutes (a password for users
  without a second factor), checked by the server at the authorization and again at the code
  exchange. Right after a sign-in that is the sign-in itself; later it is "Confirm it's you".
- The admin session is made from the admin app's own session (a sign-in for `idp-admin`); My
  profile's session does not enter the administration.
- The admin session ends after 1 hour without a request, 8 hours after entry, with the admin app's
  session, when the user becomes inactive, and on any password or factor change of the user.
- Every admin request checks its factor kinds against the admin app's requirement in force.
- The cookie is `SameSite=Strict`: no other site can make the browser send it, not even with a link.
- The admin app's **Sign out** ends the admin session and the admin app's session, and shows the
  sign-in page; My profile and the browser's other applications stay signed in. Signing out in My
  profile does not end the administration.

**One host** (`IDP_BASE_URL` only): simple, but a script running on the base host's origin (an XSS)
still reaches both cookies' requests, and the admin app is reachable wherever the sign-in pages are.

**Separate admin host** (`IDP_ADMIN_URL` set), recommended for anything beyond a trial:

- The admin app and admin API exist only on the admin host; the base host answers the admin API with
  404. The idp session cookie is never read or set on the admin host.
- State-changing admin API requests are refused when the browser marks them as cross-origin **or
  same-site**, so pages on the base host or other subdomains cannot drive the admin API.
- You can restrict the admin host at the proxy (VPN, office addresses, client certificates) without
  affecting sign-in for applications. Leave the base host reachable for everyone who signs in.

Use a separate host name (`admin.idp.example.com`), not another port: cookies are not isolated by
port, and the idp refuses an admin URL on the base URL's host.

### MFA for administrators

The admin app **always requires a second factor**, in both layouts, even when the server's floor
(`second_factor_required`) is off. Its own fields on Settings › Sign-in › Admin app can only tighten
that: `admin_second_factor_methods`, `admin_require_user_verification`, `admin_refuse_passkey_alone`,
`admin_refuse_mail_fallback`. A session that does not meet it is not an admin caller (the admin API
answers 401) but is not ended, so the user can still be led through a sign-in that adds a factor.

- The requirement can be switched off only by configuration, with the break-glass
  `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`; the admin API refuses writing
  `admin_require_second_factor` (409), so no admin session can loosen the administration. Remove the
  variable once you are back in.
- Counting only Passkey for the admin app (`admin_second_factor_methods: [passkey]`), with passkeys
  not signing in alone or refused alone, means password plus passkey: phishing-resistant for the
  second step, and still two factors. `admin_require_user_verification` additionally refuses a
  security key that is only touched.
- The mail code is the weakest second factor: whoever reads the mailbox can also reset the password.
  Leave `mail_fallback` off unless users cannot hold anything better, and refuse it for the admin app
  (`admin_refuse_mail_fallback`) where it is on.
- Set up a second factor for the bootstrap administrator right after the first sign-in. The admin app
  refuses a sign-in change your own admin session would not meet; a configured (pinned) value is not
  checked that way, but a configuration nobody could meet stops the start. The way back is
  `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (plus `IDP_SETTING_SECOND_FACTOR_METHODS` /
  `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` where the methods are the problem) and a restart; see
  [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).
- "Passkey alone" lets a passkey with PIN, fingerprint or face sign in alone, counting as both
  factors, the admin app included unless `admin_refuse_passkey_alone` is on. A passkey only touched
  never signs in alone. Whether a passkey is a security key or synced to a cloud account is not
  considered (the idp does not verify the device; there is no attestation).

### Delegation pitfalls

Permissions can be delegated per folder. Some grants are stronger than they look; the
[user documentation](/docs/users/permissions/) explains them, in short:

- `members` on a group is as strong as the group (the holder can add themselves).
- `write` plus `credentials` on a user **is** taking that account over: see "What remains" below.
- `create` in a folder hands a new user everything that folder and its ancestors hold as principals.
- `acl` on a folder lets the holder grant rights on it to the folders above it, up to the root
  folder, which means everybody.
- `write` plus `credentials` on a user lets them change that user's email address in the admin app
  (My profile never changes it). A changed address is **unverified**: the `email_verified` claim
  says `false`, the user's next sign-in asks, after the password, for a code mailed to the new
  address, and "Forgot your password?" mails nothing there. The address change **alone** therefore
  does not take over an account with a password, and a user changing **their own** address cannot
  claim it towards applications that trust `email_verified` (applications that ignore the claim
  still believe any address).
- **What remains.** A mail code works only in the browser whose sign-in asked for it, so the
  confirm code alice's next sign-in mails to an address the delegate set is of no use to the
  delegate; alice cannot finish signing in until the address is fixed. An account **without a
  password** is different: an address an administrator set may receive sign-in codes for 7 days, so
  whoever set it can type the user's name, enter the code and choose the password. The address
  change (`user.update`), the code (`signin.code.send`) and the password (`user.password.set`,
  `"via": "code"`) are all in the audit log.
- **`write` + `credentials` on a user takes the account over**, password or not, in four steps the
  admin API allows: delete the user's password (`user.password.remove`), remove the user's second
  factors (`user.mfa.totp.remove`, `user.mfa.passkey.remove`), change the email to an address the
  delegate reads (`user.update` with the email), and sign in by code at that address within 7 days
  (`signin.code.send`, then `user.password.set` with `"via": "code"`). The user is mailed at the old
  address at each of the first three steps, but nothing stops the chain. Grant `credentials` on a
  user only to people you would trust with the account, and look into those events in that order
  by someone other than the user.

### No administrator left

Nothing in the idp prevents revoking the last `admin` entry, emptying `admins`, or disabling the
last administrator, and the bootstrap runs only on an empty directory. Keep at least two
administrators with second factors that count for the admin app. Recovery is by SQL, see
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
  approval cannot sign in or set a new password by code. Approvers are the active holders of recursive
  `write` on the new user, mailed at most once an hour each. Reject = delete the user; block = disable
  it (keeps the username and address taken).
- Sign-up does not reveal whether an address is registered, creates no account and reserves no
  username or address until the link is confirmed with the chosen password, and puts nothing typed
  into the mail. Until then the sign-up waits in `pending_signups` for at most 24 hours, the link
  carrying only a random token stored as its hash. The per-address throttle
  and the 30-mails-per-minute cap limit abuse as a mail cannon (see [Mail](/docs/admin/mail/#sign-up-and-mail-abuse)).
- There is no CAPTCHA. A determined attacker can still create accounts at the throttle's pace;
  approval is the control against that.
- Sign-up is server-wide: one switch, one folder, one approval setting for every application.

## Applications (clients)

- Authorization code with PKCE `S256` is the browser flow, also for confidential clients; redirect
  URIs are matched exactly and must be `https` (or `http` on loopback). There is no implicit flow and no
  password grant. Devices without a browser use the device flow, below.
- **Require PKCE** can be switched off for a confidential client that cannot send PKCE (never for a
  public one). What that gives up: PKCE ties a code to the browser session that asked for it, which
  stops *authorization code injection*: an attacker who got hold of someone else's code (a leaked
  redirect URL, a proxy or browser log) pastes it into their own sign-in at the application, which
  redeems it with its own valid secret and logs the attacker in as the victim. The client secret does
  not help, because the application itself does the redeeming. Without PKCE, that defence rests on the
  application checking the ID token's `nonce` against the one it sent, which OpenID Connect requires of
  it but which the idp cannot see. Switch it off only for that application, check that it sends and
  verifies `nonce`, and keep its redirect URIs on `https`. The switch is recorded in the audit trail
  (`client.update`, `require_pkce`). A request that sends a challenge anyway is still held to `S256`,
  and a code exchanged with a `code_verifier` it was not issued with is refused, so an attacker cannot
  strip PKCE from a request of a client that does send it.
- A new client admits nobody until principals are listed. Listing the root folder `/` admits every
  active user.
- A new client asks each user for consent before it gets anything; clients that existed before the
  consent upgrade, and any client with **Implicit consent** on, sign admitted users in directly.
  Consent is no access control: who may sign in is the client's list. Register only applications
  you trust, and keep **Implicit consent** for those you run yourself.
- Client secrets are shown once. Rotate them in the admin app when someone who saw them leaves.
- The server's sign-in setting is a floor; each client can only tighten it in its **Sign-in
  requirement** (require a second factor, count only some methods, require user verification, refuse
  a passkey alone, refuse the mail code). The idp enforces that at the authorization and at every code
  exchange, refresh and introspection, so a client that needs a second factor should switch on
  **Require** rather than rely on `acr_values=mfa`: that parameter is only a preference (asked of users
  holding a second factor, OpenID Connect's voluntary `acr` request), travels through the browser and a
  user can strip it, so an application relying on it **must** check that the ID token's `acr` is
  `mfa`. `acr` is computed per client under its requirement. Where the mail fallback applies, `mfa`
  may rest on a mailbox (`amr` `["pwd","mail"]`); an application that needs a factor on a device
  refuses the code by mail or checks `amr` for `otp` or `hwk`.

### The device flow

A client with **Device flow** lets a device sign a user in through another browser (RFC 8628): the
device shows a code of 8 letters, the user enters it at `/device`, signs in and allows.

- **Remote phishing.** Anyone can start a device flow for a public client and send the code to a
  victim ("please enter KDRT-WQPL to finish your VPN setup"); everything the victim sees is the
  genuine idp. The defence is the confirmation, always shown, whatever the client's consent setting:
  *Only allow this if you started it yourself, just now, on a device in front of you.* The confirmation
  opens only in the browser that entered the code (a cookie, `__Host-idp_device`, whose hash the
  authorization stores), so a forwarded confirmation link skips nothing: it leads to the empty code page.
- **Guessing codes.** There are 20⁸ ≈ 2.6·10¹⁰ codes. Entries are counted per client address apart
  from sign-in, forgotten only a day after the last one, so one address gets 14 guesses, then one per
  15 minutes: about 100 a day. A botnet of 1 000 addresses makes about 10⁵ a day; one IPv6 /48
  (65 536 /64s) about 6.6·10⁶, a hit every 75 days with 50 codes pending at once. Several replicas
  multiply this (below). There is deliberately no server-wide cap: anyone could use it up and lock
  every user out of the device flow.
- **What a guessed code is worth.** The guesser reaches the confirmation of someone else's device in
  their own browser and can allow it only signed in as themselves: the victim's device then holds
  tokens for the *guesser's* account, and whatever it writes (a backup tool uploading, a notes tool
  syncing) lands there. That takes an account the client admits, which an outsider has when self
  sign-up is open and the client admits the folder new users land in, or the root folder. Give the
  device grant only to clients that need it, and admit known groups or folders to them.
- **Creating authorizations** is limited to 30 a minute per client address (429 `slow_down`), so a
  loop cannot fill the table; an authorization expires after 10 minutes and is deleted an hour later.
- The built-in admin client can never use the device flow.

## Audit trail

Every directory write (users, groups, folders, memberships, ACL entries, clients and their secrets
and principals, theme and policy changes, password sets, sign-in mails, second-factor changes, sign-ups,
approvals) records an event in `audit_events` in the same transaction: no write without its event.
Events name the actor (a user, or `system` for the bootstrap, membership expiry and migrations), the
target and a JSON detail without secrets, and keep the actor's name after the actor is deleted.
Administrators read it in the admin app and through the admin API, limited to what they may read.

Sign-ins are audited too: every completed sign-in (`signin.success`), every failed password,
passkey, second-factor or mail-code check (`signin.failure`), the first throttle refusal of each
episode (`signin.throttled`), every code mailed (`signin.code.send`, with its purpose, never the
code) and every self-service reset request (`user.password.reset.request`).
A failure has the actor `anonymous` and targets the user the entered name resolves to; for a name
that matches nobody it has no target and the entered text is **not** stored (people type passwords
into the name field). Codes, passwords, tokens and links are never recorded. Events recorded while
serving a request carry the client address (above). Hourly counts of the same events are kept 13
months in `event_counts` for the sign-in statistics on the admin app's Overview.

Limits to know:

- **Not audited:** sign-outs and token issuance (those appear only in the request log as paths and
  statuses); preconfigured settings (they are deployment); changes made directly in SQL.
- **No retention:** events are never purged; the table only grows. Plan for it in backups, and
  delete old events in SQL yourself if a retention period applies to you.
- **Not tamper-proof:** anyone with write access to the database can change it. Ship backups or a
  replica off-host if you need evidence that survives a database compromise.

## Logging

- One access-log line per request: method, path, status, duration, request id and the client
  address as `IDP_AUDIT_CLIENT_ADDRESS` chooses. **Query strings are never logged**, because
  authorization codes and `state` travel in them.
- Refused token requests are logged without any request value except a client id that resolved to
  an existing client and a supported grant type.
- Passwords, codes, tokens, links carrying tokens, keys, cookies and the passwords inside
  `IDP_DATABASE_URL` and `IDP_SMTP_URL` are never logged. At `debug`, SQL is logged without parameter
  values.
- Logs do contain user ids, usernames (e.g. `welcome email queued`), client ids and the paths
  users visit: personal data, handle them like the database.
- Scrapes of the metrics listener are not logged. The metrics hold no personal data: routes are the
  routing patterns (`GET /api/objects/{id}`), never paths, and no label names a user, client or address.
- An unknown `IDP_*` variable is logged by **name only**, in case a secret was pasted into the wrong
  variable.

## Several replicas

On PostgreSQL or MariaDB you may run several replicas behind the proxy. Sessions and sign-ins live in
the database and every short-lived state is in encrypted cookies, so no sticky routing is needed.
But:

- every replica needs the same `IDP_BASE_URL`, `IDP_ADMIN_URL`, pepper, key encryption key and
  settings;
- throttles (device codes and device authorizations included), the sign-up mail cap and the
  approver-mail limit are **per process**, so an attacker spreading attempts across replicas gets
  proportionally more tries;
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
- [ ] A second factor required by the server (the built-in) or by every client that needs one
      (**Require**); every administrator has a second factor that counts for the admin app, and at
      least two administrators exist; `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR` not set.
- [ ] "Passkey alone" left off unless you want passwordless sign-in; the mail fallback left off unless
      users cannot hold an app or passkey, and refused for the admin app where it is on;
      `IDP_PASSKEY_LEVEL`, `IDP_SETTING_SIGN_IN`, the old `IDP_SETTING_REQUIRE_*` /
      `IDP_SETTING_PASSKEY_KEY*` variables, `IDP_SETTING_SECOND_FACTORS` and
      `IDP_SETTING_PASSKEY_SIGN_IN` removed after upgrading.
- [ ] Pepper and key encryption key generated with `openssl rand -base64 32`, stored outside the
      compose file, backed up apart from the database.
- [ ] Database backups encrypted and tested by a restore.
- [ ] SMTP over TLS with credentials, or a relay on a trusted network; SPF/DKIM/DMARC for the sender
      domain.
- [ ] Sign-up closed, or open with approval into a folder whose ancestors grant nothing unintended.
- [ ] Clients list only the principals they need; no client lists `/` by accident.
- [ ] `write` on users granted only to people you would trust with those accounts (an address they
      set receives the sign-in codes of a user without a password, see Delegation pitfalls); applications
      that link accounts by email check `email_verified`.
- [ ] Image pinned to a SHA tag; upgrades follow the [upgrade procedure](/docs/admin/operations/#upgrades).
- [ ] Logs shipped and retained according to your privacy rules.
- [ ] Privacy notice mentions "Remember me": when a user ticks it, the browser reads the number of
      processor cores, the platform, the graphics card and the time zone, and the idp stores a keyed
      hash of them and of the networks (IPv4 /24, IPv6 /48) the user signs in from, only to secure
      that sign-in, deleted with it or after 14 days unused. Whether consent is needed is your call.
- [ ] Host clock synchronised by NTP.
- [ ] Access to the Docker socket and the host's environment limited to operators.
