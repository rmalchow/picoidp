---
title: Configuration reference
description: Every IDP_* environment variable with its default, validation rules and meaning, and which of them are secrets.
order: 3
---

## How configuration works

- The binary reads **environment variables prefixed `IDP_`** and, optionally, the YAML file that
  `IDP_SETTINGS_FILE` names. There are no flags and no other configuration file.
- Everything is validated **before** the database is opened. An invalid configuration stops the
  start with exit status 2 and one message listing every problem, one per line:

  ```text
  idp: invalid configuration:
    IDP_BASE_URL: plain http is only allowed for localhost (got "http://idp.example.com")
    IDP_SMTP_URL: required
    IDP_KEY_ENCRYPTION_KEY: must be base64 of exactly 32 bytes
  ```

- Messages never echo values that can carry a credential (`IDP_DATABASE_URL`, `IDP_SMTP_URL`, the
  pepper, the key).
- An **unknown `IDP_*` variable** is logged as a warning by name (`unknown setting, ignored`) and
  otherwise ignored; this catches typos such as `IDP_LISTEN_ADRR`. Exception: an unknown
  `IDP_SETTING_*` variable with a non-empty value **stops the start**, because a typo there
  (`IDP_SETTING_SIGNIN=passkey`) would silently leave a security switch at its built-in value.
- An empty variable counts as unset: its default applies.
- Configuration is read once. Every change needs a restart.
- Durations are Go durations: `90s`, `15m`, `8h`, `168h` (there is no `d` unit).

## Core

| Variable | Default | Required | Meaning |
|---|---|---|---|
| `IDP_BASE_URL` | none | **yes** | The issuer and the base of every absolute URL, e.g. `https://idp.example.com`. Scheme and host (optional port) only: no path, query, fragment, user info or trailing slash. `https`, except `http` for `localhost` or a loopback address. Formerly `IDP_PUBLIC_URL`: with only the old name set, the start stops and says it was renamed. |
| `IDP_ADMIN_URL` | none | no | A separate host for the admin app and admin API, e.g. `https://admin.idp.example.com`. Same rules as `IDP_BASE_URL`; its host name must differ from the base URL's (a different port is not enough, since cookies are not isolated by port). Unset: the admin app lives at `<base>/admin/`. |
| `IDP_DATABASE_URL` | none | **yes** | `sqlite:/path/to/idp.db`, `postgres://user:pass@host:5432/db?sslmode=require` (or `postgresql://`), or `mysql://user:pass@host:3306/db` (MariaDB 10.11+). `sqlite:` takes no query parameters and no in-memory database; a PostgreSQL URL takes no time zone parameter (`TimeZone`), as idp works in UTC; a `mysql://` URL sets no character set or collation variable (`character_set_*`, `collation_*`), as idp uses `utf8mb4`. **Secret** when it carries a password. |
| `IDP_LISTEN_ADDR` | `:8080` | no | The main HTTP listener (everything but metrics), `host:port` or `:port`. The image's healthcheck probes `127.0.0.1:8080`. |
| `IDP_DEFAULT_LANGUAGE` | `en` | no | The language of the sign-in pages and mails where nothing else decides one: `en` (English) or `de` (German). A visitor's own pick, the application's `ui_locales`, a signed-in user's language and the browser's `Accept-Language` all come first, so this matters only for a browser asking for a language the idp does not offer, and for mails to users who never picked one. Any other value refuses the start. The apps (My profile, admin) stay English. |
| `IDP_SHUTDOWN_GRACE` | `10s` | no | After SIGTERM/SIGINT, how long requests in flight may finish. Positive duration. If requests are still running when it ends, they are cut off and the process exits 1 instead of 0. |

## Logging

| Variable | Default | Meaning |
|---|---|---|
| `IDP_LOG_FORMAT` | `json` | `json` (one JSON object per line, for log shippers) or `text` (logfmt-like, for humans). Logs go to stderr, timestamps in UTC (`TZ` has no effect). |
| `IDP_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. At `debug` every SQL statement is logged with placeholders only, never parameter values; statements slower than 200 ms are logged as warnings at any level. |

## First administrator

| Variable | Default | Meaning |
|---|---|---|
| `IDP_BOOTSTRAP_ADMIN_USERNAME` | none | Username of the first administrator, created only when the directory has no users. Must pass the directory's username rules. |
| `IDP_BOOTSTRAP_ADMIN_EMAIL` | none | Their email address; the welcome mail and their first sign-in code go there. Both variables or neither. |

See [Installation](/docs/admin/installation/#first-start-and-the-first-administrator).

## Secrets and sessions

| Variable | Default | Required | Meaning |
|---|---|---|---|
| `IDP_PASSWORD_PEPPER` | none | **yes** | **Secret.** Base64 (standard or URL-safe, padded or not) of at least 32 random bytes: `openssl rand -base64 32`. Mixed into every password hash. |
| `IDP_PASSWORD_PEPPER_PREVIOUS` | none | no | **Secret.** The old pepper during a rotation; same format, must differ from the current one. Hashes made with it still verify and are re-hashed with the current pepper at the user's next sign-in. |
| `IDP_KEY_ENCRYPTION_KEY` | none | **yes** | **Secret.** Base64 of **exactly** 32 random bytes: `openssl rand -base64 32`. Encrypts TOTP secrets, signing keys, keys the recovery-code hashes, and seals short-lived tokens (pending second-factor step, passkey and admin sign-in state). |
| `IDP_SESSION_IDLE_TIMEOUT` | `8h` | no | A browser session unused this long ends. Must not exceed `IDP_SESSION_MAX_AGE`. |
| `IDP_SESSION_MAX_AGE` | `168h` | no | A browser session ends this long after sign-in, used or not. |

What each secret protects and how to rotate it: [Keys and secrets](/docs/admin/keys-and-secrets/).

### How strongly users sign in

How users must sign in is a setting, not a variable of its own: **Settings › Sign-in** in the
admin app, or the `IDP_SETTING_…` variables below (or the same field names in the
[settings file](/docs/admin/preconfigured-settings/)). The server's setting is the **floor**: every
application, My profile and the admin app start from it. Each client can only **tighten** it, in its
own sign-in requirement in the admin app (never by configuration); the admin app always requires a
second factor and has fields of its own. Users' view of the same:
[Sign-in policy](/docs/users/sign-in-policy/).

| Switch | Field | Built-in | Meaning |
|---|---|---|---|
| Password | none | always on | The first factor; cannot be switched off. |
| Passkey alone | `passkey_first_factor` | `false` | A passkey with PIN, fingerprint or face signs in alone and counts as both factors. |
| Required | `second_factor_required` | `true` | Every sign-in needs a second factor. |
| Authenticator app, Passkey | `second_factor_methods` | `totp,passkey` | The methods users may enrol and that count as second factor; recovery codes count with `totp`. `none` (file: `[]`): nobody can enrol one. |
| Passkeys only with PIN or biometric | `second_factor_user_verification` | `false` | A passkey counts as second factor only when it answered with user verification. |
| Email a code to users without one | `mail_fallback` | `false` | A user holding **no factor that counts** for the target may pass a second-factor requirement with a code mailed after the password; at most 1 per 30 seconds and 30 a day per user. |

The admin app's fields (Settings › Sign-in › Admin app) only tighten, for the admin app alone:

| Field | Built-in | Meaning |
|---|---|---|
| `admin_second_factor_methods` | empty: the server's | Only these of the server's methods count for the admin app. |
| `admin_require_user_verification` | `false` | A passkey counts for the admin app only with user verification. |
| `admin_refuse_passkey_alone` | `false` | A passkey-alone session signs in again with the password before entering the admin app. |
| `admin_refuse_mail_fallback` | `false` | The mail code does not count for the admin app. |
| `admin_require_second_factor` | `true` | **Configuration only** (break-glass): the admin app requires a second factor. Never stored; the admin API refuses writing it with 409. Set it to `false` only to get back in, see [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app). |

**Required** and the methods are separate: with `second_factor_required=false` and both methods on, a
password alone gets in for a user without a second factor, while a user who enrolled one is still
asked for it at every sign-in. Code by mail is the weakest: whoever reads the mailbox can also reset
the password; it is offered only to users holding nothing that counts, never instead of a factor
they hold.

`passkey_first_factor` ("Passkey alone"):

- `false`: the sign-in pages show no "Sign in with a passkey"; every passkey, with PIN or not, counts
  only after the password.
- `true`: a passkey answering with user verification (PIN, fingerprint, face) signs in alone and gets
  in wherever the target accepts a passkey alone (a client or the admin app can refuse it). A passkey
  only touched (a security key without PIN) never signs in alone. Whether a passkey is a security key
  or synced to a cloud account plays no part.
- Switching it from `true` to `false` ends every session and sign-in made without a password; those
  users sign in with their password next time.
- The idp asks the browser for user verification as follows: **required** for a passkey sign-in
  without a password; **preferred** at the second-factor step (a touch is still accepted there as the
  user's held factor; an answer with verification is recorded as `passkey_uv`); **required** at
  registration and step-up where the target requires verification, **preferred** otherwise.

Each sign-in stores the **kinds of factor** it proved (`password`, `totp`, `recovery`, `passkey`,
`passkey_uv` besides `passkey` when the passkey verified, `passkey_alone`, `mail`) on the session and
on every application sign-in made from it. Authorization, code exchange, refresh, introspection, every
admin request and every My profile request compare those kinds with the **effective requirement** of
their target **as it is now**: the server's fields tightened by the client's (or the admin app's).
Switching a method off, or tightening a client, makes factors stop counting at once: a refresh resting
on them is refused with `invalid_grant` (the grant is kept, and works again if the change is undone).
A session that does not meet the requirement is sent to the second step (`/login/mfa`) for an
application or the admin app, which offers the user's factors of the methods that count (or, holding
none of those, every factor they hold) and then asks them to add one that counts, keeping the
session's sign-in time; My profile answers 401 and the profile app sends the browser to sign in. A
sign-in that cannot meet its target and has nothing to offer ends on "Can't sign in to …"
(`/login/unavailable`) without a session. A client whose own methods share none with the server's is
unmeetable: its authorizations are answered `error=access_denied` ("no second factor is enabled for
this application").

An application may also prefer a second factor in one request with `acr_values=mfa`: asked of users who
hold one, ignored for users who hold none and where nothing could satisfy it. The ID token's `acr` is computed per client,
under that client's requirement when the token is issued (refreshes included): `mfa` when the sign-in
used a second factor that counts there, or a passkey alone accepted there, else `pwd`. The mail code
gives `mfa` only where the mail fallback applies, so an application that needs a device factor refuses
the code by mail or checks `amr` for `otp` or `hwk`. See
[Applications](/docs/users/applications/#what-the-application-learns-about-a-user).

**A configured setting nobody could meet refuses the start.** If the configured values, laid over the
stored ones, leave the server's or the admin app's requirement unmeetable (a second factor required,
but no method, no passkey alone and no mail fallback; or admin app methods none of the server's), the
idp logs `cannot start` with `the sign-in setting leaves … requirement unmeetable …; configured: …`
naming the configured variables, and exits with status 1. Through the admin app that state cannot be
reached.

> **Warning:** Saving a sign-in change in the admin app is refused while your own admin session would
> not meet the admin app's requirement afterwards ("sign in with what that setting accepts first"), so
> you cannot lock yourself out from the page. If administrators are locked out anyway (for example by
> a configured value, or because they lost their factors), set
> `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (plus `IDP_SETTING_SECOND_FACTOR_METHODS` /
> `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` where the methods are the problem), restart, repair the
> setting in the admin app, remove the variables and restart again; see
> [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).

**Upgrading:** `IDP_SETTING_SECOND_FACTORS` and `IDP_SETTING_PASSKEY_SIGN_IN` (settings file:
`default.second_factors`, `default.passkey_sign_in`) are gone. With a value they stop the start, and
the message spells out the replacement of the value given:

| Former | Set instead |
|---|---|
| `IDP_SETTING_SECOND_FACTORS=none` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` |
| `IDP_SETTING_SECOND_FACTORS=totp,passkey` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` and `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` |
| `IDP_SETTING_SECOND_FACTORS=totp,mail` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=totp` and `IDP_SETTING_MAIL_FALLBACK=true` |
| `IDP_SETTING_SECOND_FACTORS=mail` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=none` and `IDP_SETTING_MAIL_FALLBACK=true` |
| `IDP_SETTING_PASSKEY_SIGN_IN=x` | `IDP_SETTING_PASSKEY_FIRST_FACTOR=x` |

A setting **stored** in the admin app is carried over by the upgrade's migration, nothing to do: an
empty `second_factors` becomes Required off with both methods; any other list becomes Required on,
its methods without `mail`, and the mail fallback on exactly where it named `mail`;
`passkey_sign_in` becomes `passkey_first_factor`. Sessions and application sign-ins are kept. Before
upgrading, make sure every administrator holds a factor that counts for the admin app, which now
requires one even where the server does not; after it, switch on **Require** on the clients that
should keep insisting on a second factor if the server's floor is off.

The older `IDP_SETTING_SIGN_IN` / `sign_in`, `require_mfa`, `require_passkey`, the four passkey kinds
(`passkey_key_uv` … `passkey_synced`) and per-client sign-in and sign-up settings in the settings file
were removed earlier and stop the start too (`unknown setting`); `IDP_PASSKEY_LEVEL` is an unknown
variable and only warns.

Passkeys are bound to the **host name of `IDP_BASE_URL`** (the WebAuthn relying-party id, without
port). Changing that host makes every registered passkey unusable.

## Network

| Variable | Default | Meaning |
|---|---|---|
| `IDP_TRUSTED_PROXIES` | empty | Comma-separated IP addresses and CIDR prefixes of the reverse proxies whose `X-Forwarded-For` the idp believes, e.g. `172.16.0.0/12` or `127.0.0.1, 10.0.4.0/24`. **Required behind a proxy.** The client address is then the rightmost `X-Forwarded-For` entry that is not itself a trusted proxy. It is used for throttling, the session overview, the access log and the audit trail (in the form `IDP_AUDIT_CLIENT_ADDRESS` chooses for the last two), never to build URLs. |
| `IDP_METRICS_ADDR` | none | A second listener, `host:port` or `:port` (e.g. `:9090`), serving only `GET /metrics` in the Prometheus text format, without authentication. Unset, there is none. Keep it on an internal network: never publish it. An invalid value, or an address that cannot be bound, refuses the start. See [Operations](/docs/admin/operations/#metrics). |
| `IDP_AUDIT_CLIENT_ADDRESS` | `full` | How the client address is **recorded** in the access log (`client`) and on audit events: `full` (`203.0.113.7`), `truncated` (the IPv4 /24 or IPv6 /48 prefix: `203.0.113.0/24`, `2001:db8:1::/48`) or `none` (not at all). Any other value refuses the start. It does not change the address the throttle counts or the one a user sees in their own session overview. Events recorded before a change keep the form they were recorded in. See [Security](/docs/admin/security/#client-addresses). |

## Mail

| Variable | Default | Required | Meaning |
|---|---|---|---|
| `IDP_SMTP_URL` | none | **yes** | `smtps://user:pass@mail.example.org` (implicit TLS, default port 465), `smtp://user:pass@mail.example.org:587` (STARTTLS, required; default port 587), or `smtp://relay.internal:25?tls=none` (plain text; credentials are refused with it). No path; `tls=none` is the only query parameter. **Secret** when it carries a password. |
| `IDP_MAIL_FROM` | `noreply@<host of IDP_BASE_URL>` | no | Sender address, with or without display name: `idp <noreply@example.org>`. |

Details: [Mail](/docs/admin/mail/).

## Preconfigured settings

| Variable | Default | Meaning |
|---|---|---|
| `IDP_SETTINGS_FILE` | none | Path of a YAML file fixing the sign-in and sign-up settings and the default theme, and theme fields per client. At most 64 KiB, read once at start. |
| `IDP_SETTING_WORDMARK`, `IDP_SETTING_HEADING`, `IDP_SETTING_MESSAGE` | none | Texts of the default theme. |
| `IDP_SETTING_ACCENT` | none | The default accent colour, `#rrggbb` (quote it in YAML/compose files). |
| `IDP_SETTING_FONT` | none | The default font: `roboto-condensed` or `noto-sans`. |
| `IDP_SETTING_CORNERS` | none | The default corners: `square`, `small`, `medium`, `large` or `round`. |
| `IDP_SETTING_SHADOW` | none | The default card shadow: `none`, `soft` or `strong`. |
| `IDP_SETTING_BACKGROUND_PRESET` | none | The default included background: `plain`, `aurora`, `gradient`, `dots`, `grid`, `spectrum` or `deep`. Not together with `IDP_SETTING_BACKGROUND`. |
| `IDP_SETTING_LOGO`, `IDP_SETTING_BACKGROUND` | none | Absolute paths of image files (PNG, JPEG or WebP, at most 2 MiB). |
| `IDP_SETTING_SECOND_FACTOR_METHODS` | none | The second-factor methods users may enrol and that count: a comma list of `totp`, `passkey`, or `none` for none ([how strongly users sign in](#how-strongly-users-sign-in)). |
| `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` | none | The methods that count for the admin app, a comma list of `totp`, `passkey`; unset, the server's. One the server does not offer does not count. |
| `IDP_SETTING_SECOND_FACTOR_REQUIRED`, `IDP_SETTING_SECOND_FACTOR_USER_VERIFICATION`, `IDP_SETTING_MAIL_FALLBACK`, `IDP_SETTING_PASSKEY_FIRST_FACTOR` | none | Exactly `true` or `false`. |
| `IDP_SETTING_ADMIN_REQUIRE_USER_VERIFICATION`, `IDP_SETTING_ADMIN_REFUSE_PASSKEY_ALONE`, `IDP_SETTING_ADMIN_REFUSE_MAIL_FALLBACK` | none | Exactly `true` or `false`; they only tighten the admin app. |
| `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR` | none (`true`) | Break-glass, configuration only: `false` lets the admin app accept what the server's floor accepts. The way back when administrators are locked out; remove it once repaired. |
| `IDP_SETTING_ALLOW_SIGNUP`, `IDP_SETTING_REQUIRE_APPROVAL` | none | Exactly `true` or `false`. |
| `IDP_SETTING_SIGNUP_FOLDER` | none | A folder path from the root, e.g. `/signups`. |
| `IDP_SETTING_THEME_OVERRIDABLE` | none | Comma-separated theme fields clients may override, e.g. `wordmark, heading, message`; unset, every theme field is overridable unless an administrator locks it. |

A variable wins over the file; an empty variable configures nothing. Semantics, errors and caveats:
[Preconfigured settings](/docs/admin/preconfigured-settings/).

## Not configurable

These are fixed in the binary; they are listed so you don't look for a variable:

| What | Value |
|---|---|
| Access and ID token lifetime | 5 minutes, unless a client sets its own in the admin app |
| Authorization code | 60 seconds, single use |
| Refresh token without `offline_access` | while the idp session lives, at most 8 hours |
| Refresh token with `offline_access` | 30 days after last use, at most 90 days |
| Admin session | 1 hour without a request, at most 8 hours; ends with the idp session and on any password or factor change; entry needs a factor proved within 5 minutes |
| Mail code (sign-in, forgotten password, email verification) | 8 letters and digits as `xxxx-xxxx`, a letter first, without `0 1 i l o`; 10 minutes, single use |
| Unverified address set by an administrator may receive sign-in codes | 7 days from setting it (or **Send sign-in**) |
| Sign-up link | 24 hours |
| Pending sign-in (name, second factor, code, new password) | 15 minutes from its last step |
| Proof of a held factor for removing one in My profile | 5 minutes |
| Signing keys | RSA-2048, RS256, a new key every 30 days |
| Password hashing | Argon2id m=19456 KiB, t=2, p=1 over HMAC-SHA256 with the pepper |
| New passwords | 8 to 1024 characters, not the username, the email or its local part; no composition rules, no blocklist; older shorter passwords keep working |
| Sign-up mail cap | 30 verification mails per minute (per process) |
| Database connections | at most 16 per process |

## Secrets: environment only

Secrets are passed as environment variables; there are no `*_FILE` variants. Keep them out of the
compose file itself: interpolate from an untracked `.env` (`chmod 600`) or inject them from your
secret store. The secret values are:

- `IDP_PASSWORD_PEPPER`, `IDP_PASSWORD_PEPPER_PREVIOUS`
- `IDP_KEY_ENCRYPTION_KEY`
- the password inside `IDP_DATABASE_URL`
- the password inside `IDP_SMTP_URL`

Anyone who can run `docker inspect` on the container or read `/proc/<pid>/environ` on the host can
read them: restrict access to the Docker socket and the host accordingly.
