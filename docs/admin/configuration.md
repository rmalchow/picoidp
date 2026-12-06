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
| `IDP_LISTEN_ADDR` | `:8080` | no | The one HTTP listener, `host:port` or `:port`. The image's healthcheck probes `127.0.0.1:8080`. |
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
admin app, or `IDP_SETTING_SECOND_FACTORS` and `IDP_SETTING_PASSKEY_SIGN_IN` below (or
`second_factors` and `passkey_sign_in` in the [settings file](/docs/admin/preconfigured-settings/)).
It is one setting for the whole server: every application, My profile and the admin app are judged
by the same switches.

| Switch | Value | Built-in | Meaning |
|---|---|---|---|
| Password | none | always on | The first factor; cannot be switched off. |
| Passkey alone | `passkey_sign_in` | `false` | A passkey with PIN, fingerprint or face signs in alone and counts as both factors. |
| Authenticator app | `totp` in `second_factors` | on | A TOTP code after the password; recovery codes count only while this is on. |
| Passkey | `passkey` in `second_factors` | on | Any passkey after the password. |
| Code by mail | `mail` in `second_factors` | off | A six-digit code mailed after the password, offered only to users holding no TOTP secret or passkey of a method switched on; at most 1 a minute and 10 a day per user. |

While **any** second factor is on, every sign-in needs one of them; with none on
(`IDP_SETTING_SECOND_FACTORS=none`, `second_factors: []`), a password alone gets in. Requiring a
passkey means only `passkey`. Code by mail is the weakest: whoever reads the mailbox can also reset
the password.

`passkey_sign_in` ("Passkey alone"):

- `false`: the sign-in pages show no "Sign in with a passkey"; every passkey, with PIN or not, counts
  only after the password.
- `true`: a passkey answering with user verification (PIN, fingerprint, face) signs in alone and gets
  in whatever `second_factors` says. A passkey only touched (a security key without PIN) never signs
  in alone. Whether a passkey is a security key or synced to a cloud account plays no part.
- Switching it from `true` to `false` ends every session and sign-in made without a password; those
  users sign in with their password next time.
- The idp asks the browser for user verification as follows: **required** for a passkey sign-in
  without a password, **discouraged** at the second-factor step (a touch is enough there),
  **preferred** when a passkey is registered. Registering a passkey in My profile does not depend on
  either setting.

Each sign-in stores the **kinds of factor** it proved (`password`, `totp`, `recovery`, `passkey`,
`passkey_alone`, `mail`) on the session and on every application sign-in made from it.
Authorization, code exchange, refresh, introspection and every admin request compare those kinds
with the switches **as they are now**. Switching a method off makes its factors stop counting at
once: a refresh resting on them is refused with `invalid_grant` (the grant is kept, and works again if
the method is switched back on). A session that does not meet the setting still opens My profile; for
an application or the admin app it is sent to the second step (`/login/mfa`), which offers the user's
factors of switched-on methods (or, holding none of those, every factor they hold) and then asks them
to add an enabled one, keeping the session's sign-in time.

Applications have no setting of their own. One may ask for a second factor with `acr_values=mfa`,
which matters only while every second factor is off; with every second factor and `passkey_sign_in`
off, such a request is answered `error=access_denied`. The ID token's `acr` is `mfa` when the sign-in
used a second factor that counts now, or a passkey alone, else `pwd`; while Code by mail is on, `mfa`
may rest on a mailbox, so an application that needs a device factor checks `amr` for `otp` or `hwk`.
See [Applications](/docs/users/applications/#what-the-application-learns-about-a-user).

> **Warning:** Saving second factors in the admin app is refused while your own sign-in would not
> meet them ("sign in with what that setting accepts first"), so you cannot lock yourself out from
> the page. If administrators are locked out anyway (for example by a configured value), set
> `IDP_SETTING_SECOND_FACTORS` to methods they hold (or `none`) and restart; see
> [Troubleshooting](/docs/admin/troubleshooting/).

**Upgrading:** `IDP_SETTING_SIGN_IN` and the settings-file key `sign_in` (the former bar
`password` · `second-factor` · `passkey`) are gone; with a value they stop the start (`unknown
setting`). Replace them with `IDP_SETTING_SECOND_FACTORS` / `second_factors`. There is no upgrade
path: migration 00028 ends every session and application sign-in, so everyone signs in again, and
the stored setting starts from the built-in. The older `require_mfa`, `require_passkey`, the four
passkey kinds (`passkey_key_uv` … `passkey_synced`) and per-client sign-in and sign-up settings were
removed earlier and stop the start too; `IDP_PASSKEY_LEVEL` is an unknown variable and only warns.
Set the sign-in setting again in the admin app or in the configuration.

Passkeys are bound to the **host name of `IDP_BASE_URL`** (the WebAuthn relying-party id, without
port). Changing that host makes every registered passkey unusable.

## Network

| Variable | Default | Meaning |
|---|---|---|
| `IDP_TRUSTED_PROXIES` | empty | Comma-separated IP addresses and CIDR prefixes of the reverse proxies whose `X-Forwarded-For` the idp believes, e.g. `172.16.0.0/12` or `127.0.0.1, 10.0.4.0/24`. **Required behind a proxy.** The client address is then the rightmost `X-Forwarded-For` entry that is not itself a trusted proxy. It is used for throttling, the session overview, the access log and the audit trail (in the form `IDP_AUDIT_CLIENT_ADDRESS` chooses for the last two), never to build URLs. |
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
| `IDP_SETTING_LOGO`, `IDP_SETTING_BACKGROUND` | none | Absolute paths of image files (PNG, JPEG or WebP, at most 2 MiB). |
| `IDP_SETTING_SECOND_FACTORS` | none | The second factors that count: a comma list of `totp`, `passkey`, `mail`, or `none` for none ([how strongly users sign in](#how-strongly-users-sign-in)). Also the way back when administrators are locked out. |
| `IDP_SETTING_PASSKEY_SIGN_IN`, `IDP_SETTING_ALLOW_SIGNUP`, `IDP_SETTING_REQUIRE_APPROVAL` | none | Exactly `true` or `false`. |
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
| Mail code (sign-in, forgotten password, email verification) | 6 digits, 10 minutes, single use |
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
