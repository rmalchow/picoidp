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
  (`IDP_SETTING_REQUIRE_MFAA=true`) would silently leave a security switch off.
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
| `IDP_BOOTSTRAP_ADMIN_EMAIL` | none | Their email address; the set-password link goes there. Both variables or neither. |

See [Installation](/docs/admin/installation/#first-start-and-the-first-administrator).

## Secrets and sessions

| Variable | Default | Required | Meaning |
|---|---|---|---|
| `IDP_PASSWORD_PEPPER` | none | **yes** | **Secret.** Base64 (standard or URL-safe, padded or not) of at least 32 random bytes: `openssl rand -base64 32`. Mixed into every password hash. |
| `IDP_PASSWORD_PEPPER_PREVIOUS` | none | no | **Secret.** The old pepper during a rotation; same format, must differ from the current one. Hashes made with it still verify and are re-hashed with the current pepper at the user's next sign-in. |
| `IDP_KEY_ENCRYPTION_KEY` | none | **yes** | **Secret.** Base64 of **exactly** 32 random bytes: `openssl rand -base64 32`. Encrypts TOTP secrets, signing keys, keys the recovery-code hashes, and seals short-lived tokens (pending second-factor step, passkey and admin sign-in state). |
| `IDP_SESSION_IDLE_TIMEOUT` | `8h` | no | A browser session unused this long ends. Must not exceed `IDP_SESSION_MAX_AGE`. |
| `IDP_SESSION_MAX_AGE` | `168h` | no | A browser session ends this long after sign-in, used or not. |
| `IDP_PASSKEY_LEVEL` | none | no | **No longer used.** Carried once into the default's passkey table, then warned about at every start; remove it. See below. |

What each secret protects and how to rotate it: [Keys and secrets](/docs/admin/keys-and-secrets/).

### Which passkeys count

Which passkeys count is part of the sign-in policy, not a variable: the passkey table under
Settings → Sign-in strength in the admin app (and on a client's page where the default lets clients
override it), or the `passkey_*` fields of the [settings file](/docs/admin/preconfigured-settings/).
A passkey is one of four kinds: a **security key** or a **synced passkey**, each answering **with**
user verification (PIN, fingerprint, face) or without. Each kind may **sign in** alone (and also
serve as second factor), serve as **second factor** after the password, or **not count**.

| Kind | Field | Built-in |
|---|---|---|
| Security key, with PIN or biometrics | `passkey_key_uv` | sign-in |
| Security key | `passkey_key` | second factor |
| Synced passkey, with PIN or biometrics | `passkey_synced_uv` | sign-in |
| Synced passkey | `passkey_synced` | second factor |

- The kind is what the authenticator **says** about itself (its backup-eligible flag): the idp does
  not verify the device. A table that trusts security keys more than synced passkeys protects
  against a taken-over cloud account, not against a user who wants to cheat.
- An answer with PIN or biometrics never counts less than the same kind without: if the table says
  `passkey_key: sign-in` and `passkey_key_uv: second-factor`, a key with PIN signs in too.
- The table in force when the answer arrives decides: the client's effective table for a sign-in
  to a client, the default's for anything else. **My profile** is always judged by the default's
  table, so a session signed in with a passkey only a client's looser table accepts must sign in
  again there.
- `amr` and `acr` are unchanged and describe the session, not the client's table: a passkey alone
  with PIN gives `hwk mfa` (`acr` `mfa`), without it `hwk` (`acr` `pwd`); password plus passkey is
  `pwd hwk mfa`.
- A password session that does not meet a client's policy (or `acr_values=mfa`) is sent to the
  step-up page (`/login/mfa`) to add a second factor, keeping its sign-in time.

> **Warning:** Setting a kind to "not accepted" after users registered such passkeys locks those
> passkeys out of the second-factor step. Their owners must use a TOTP code or a recovery code; where
> they have neither, the page says "None of your second factors is accepted here" and an
> administrator removes their second factors. Where every kind is "not accepted", no passkey can be
> added.

> **Warning:** letting a kind without PIN sign in lets a stolen key of that kind sign in on its own.
> Clients that ask for `acr_values=mfa` still won't get `mfa` for it, but within the 15 minutes after
> such a sign-in the session may change the user's second factors and, for an administrator, use the
> admin app (unless the default sign-in policy requires MFA).

**Upgrading:** `IDP_PASSKEY_LEVEL` was replaced by this table. While it is set, each start logs a
warning, and when none of the default's four passkey fields is set (stored or configured), it writes
the values the level stood for, once (`none`: second factor / not accepted / second factor / not
accepted; `second-factor`: the built-ins; `sign-in`: sign-in everywhere). Remove the variable
afterwards: while it is set, resetting all four fields brings its values back at the next start.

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
| `IDP_SETTINGS_FILE` | none | Path of a YAML file fixing theme and sign-in policy fields for the default and per client. At most 64 KiB, read once at start. |
| `IDP_SETTING_WORDMARK`, `IDP_SETTING_HEADING`, `IDP_SETTING_MESSAGE` | none | Texts of the default theme. |
| `IDP_SETTING_ACCENT` | none | The default accent colour, `#rrggbb` (quote it in YAML/compose files). |
| `IDP_SETTING_LOGO`, `IDP_SETTING_BACKGROUND` | none | Absolute paths of image files (PNG, JPEG or WebP, at most 2 MiB). |
| `IDP_SETTING_REQUIRE_MFA`, `IDP_SETTING_REQUIRE_PASSKEY`, `IDP_SETTING_ALLOW_SIGNUP`, `IDP_SETTING_REQUIRE_APPROVAL` | none | Exactly `true` or `false`. |
| `IDP_SETTING_PASSKEY_KEY_UV`, `IDP_SETTING_PASSKEY_KEY`, `IDP_SETTING_PASSKEY_SYNCED_UV`, `IDP_SETTING_PASSKEY_SYNCED` | none | `sign-in`, `second-factor` or `none`: [which passkeys count](#which-passkeys-count). |
| `IDP_SETTING_SIGNUP_FOLDER` | none | A folder path from the root, e.g. `/signups`. |
| `IDP_SETTING_OVERRIDABLE` | none | Comma-separated policy fields clients may override, e.g. `require_mfa, signup_folder`. |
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
| Admin session (separate admin host) | at most 8 hours, ends with the idp session |
| Password reset / set-password link | 30 minutes |
| Sign-up link | 24 hours |
| Pending second-factor step | 5 minutes |
| Recent authentication for changing second factors | 15 minutes |
| Signing keys | RSA-2048, RS256, a new key every 30 days |
| Password hashing | Argon2id m=19456 KiB, t=2, p=1 over HMAC-SHA256 with the pepper |
| Minimum password length | 6 characters, maximum 1024, no composition rules |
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
