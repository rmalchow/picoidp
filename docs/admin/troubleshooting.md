---
title: Troubleshooting
description: Start errors and their fixes, sign-in and client problems, mail that does not arrive, and how to get back into a locked admin app.
order: 10
---

## The idp does not start

The exit status tells you the stage:

| Exit status | Stage | Where the message is |
|---|---|---|
| 2 | configuration | one block on stderr: `idp: invalid configuration:` followed by one line per problem |
| 1 | everything after configuration | a log line at level `ERROR` (`cannot open the database`, `cannot migrate the database`, `cannot prepare the signing keys`, `cannot start`, `cannot fill the search keys`, `cannot configure the settings`, `cannot listen`) |

### The sign-in setting nobody could meet (exit 1)

`cannot start` with `the sign-in setting leaves the server's requirement unmeetable …` (or `the admin
app's`), followed by `configured: IDP_SETTING_…`: the configured sign-in values, laid over the stored
ones, would let nobody in. Either a second factor is required (by `second_factor_required`, or always
by the admin app) while there is no method, no passkey alone and no mail fallback, or the admin app's
methods are none of the server's. Fix one of the variables it names: give
`IDP_SETTING_SECOND_FACTOR_METHODS` a method, set `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` (the
admin app still requires one, unless `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`), switch on
`IDP_SETTING_MAIL_FALLBACK`, or make `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` a subset of the
server's methods.

### Configuration errors (exit 2)

| Message | Cause and fix |
|---|---|
| `IDP_BASE_URL: required (IDP_PUBLIC_URL was renamed to IDP_BASE_URL)` | Rename the variable. |
| `IDP_BASE_URL: plain http is only allowed for localhost (got "http://…")` | Use `https://`; TLS is terminated by the proxy, the URL still says `https`. |
| `IDP_BASE_URL: must not have a path; serve idp on its own host instead` | The idp cannot live under `https://example.com/idp`. Give it a host name. |
| `IDP_BASE_URL: must not end with "/"` | Drop the trailing slash. |
| `IDP_ADMIN_URL: must be on another host than IDP_BASE_URL` | Another port on the same host is not enough. Use e.g. `admin.idp.example.com`. |
| `IDP_DATABASE_URL: sqlite: query parameters are not allowed …` | Remove `?…`; the idp sets SQLite's options itself. |
| `IDP_DATABASE_URL: unsupported scheme "…"` / `missing scheme` | Use `sqlite:`, `postgres://` or `mysql://`. |
| `IDP_DATABASE_URL: mysql: needs a database name …` | Add `/idp` (the database) to the URL. |
| `IDP_DATABASE_URL: not a valid URL` | Usually a password with special characters: percent-encode `@ : / ? # %`. |
| `IDP_PASSWORD_PEPPER: required (generate one with: openssl rand -base64 32)` | Set it (and keep it: see [Keys and secrets](/docs/admin/keys-and-secrets/)). |
| `IDP_PASSWORD_PEPPER: must be base64 of at least 32 bytes` | Too short, or not base64 (stray quotes or a trailing newline in a secret file are common). |
| `IDP_KEY_ENCRYPTION_KEY: must be base64 of exactly 32 bytes` | `openssl rand -base64 32` gives exactly 32. A 48-byte or hex value is refused. |
| `IDP_PASSWORD_PEPPER_PREVIOUS: must differ from IDP_PASSWORD_PEPPER` | You set the same value twice during a rotation. |
| `IDP_SESSION_IDLE_TIMEOUT: must not be longer than IDP_SESSION_MAX_AGE` | Lower the idle timeout or raise the maximum age. |
| `IDP_SMTP_URL: tls=none is not allowed together with credentials` | Use `smtps://` or `smtp://…:587` with credentials, or a relay without credentials. |
| `IDP_SMTP_URL: scheme must be smtps or smtp` | `smtp://` or `smtps://` only. |
| `IDP_MAIL_FROM: must be an email address such as idp <noreply@example.org>` | Fix the address; quote it in YAML if it contains `<`. |
| `IDP_BOOTSTRAP_ADMIN_EMAIL: required when IDP_BOOTSTRAP_ADMIN_USERNAME is set` | Set both or neither. |
| `IDP_SETTING_SECOND_FACTOR_METHODS: must name totp or passkey, each once` | A comma list of these, each at most once, or `none` for none. `mail` is no longer a method: set `IDP_SETTING_MAIL_FALLBACK=true`. In the settings file the same for `default.second_factor_methods`. |
| `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS: must name totp or passkey, each once` | A comma list of these, each at most once. `none` is not accepted here: the admin app's list left empty (unset, or `[]` in the settings file) means the server's methods. |
| `IDP_SETTING_SECOND_FACTORS: replaced: set … instead` / `IDP_SETTING_PASSKEY_SIGN_IN: replaced: set … instead` | The former sign-in variables (and `default.second_factors`, `default.passkey_sign_in` in the file). Set what the message says instead, e.g. for `IDP_SETTING_SECOND_FACTORS=totp,mail`: `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=totp` and `IDP_SETTING_MAIL_FALLBACK=true`; for `none`: `IDP_SETTING_SECOND_FACTOR_REQUIRED=false`. Table: [Upgrading](/docs/admin/configuration/#how-strongly-users-sign-in). |
| `IDP_SETTING_…: unknown setting` | A misspelt `IDP_SETTING_*` variable, or one that was removed: `IDP_SETTING_REQUIRE_MFA`, `IDP_SETTING_REQUIRE_PASSKEY`, `IDP_SETTING_PASSKEY_KEY_UV`, `IDP_SETTING_PASSKEY_KEY`, `IDP_SETTING_PASSKEY_SYNCED_UV`, `IDP_SETTING_PASSKEY_SYNCED`, `IDP_SETTING_OVERRIDABLE`, `IDP_SETTING_SIGN_IN` (also `sign_in` in the settings file). Fix or remove it; the sign-in setting is now `IDP_SETTING_SECOND_FACTOR_REQUIRED`, `IDP_SETTING_SECOND_FACTOR_METHODS`, `IDP_SETTING_MAIL_FALLBACK` and their siblings ([how strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in)). |
| `IDP_SETTING_…: must be true or false` | `yes`, `1`, `True` are refused. |
| `IDP_SETTINGS_FILE: line N: <key>: …` | See [Preconfigured settings](/docs/admin/preconfigured-settings/#strict-yaml). The most common one: an unquoted `#` colour, reported as `no value`. |

A warning `unknown setting, ignored` with `name=IDP_…` does not stop the start, but almost always
means a typo: the variable you meant to set is at its default.

### Start errors (exit 1)

| Log line | Cause and fix |
|---|---|
| `cannot open the database` | Host, port, credentials, TLS (`sslmode`), or for SQLite a directory that does not exist or is not writable by uid 65532. A bind-mounted host directory must be owned by uid 65532. |
| `cannot migrate the database` with `database schema is at version N, this binary knows up to M` | You started an older image than the one that last ran. Start the newer image, or restore the backup taken before the upgrade. |
| `cannot migrate the database` with another error | Check the error; on MariaDB check the collation (`utf8mb4_nopad_bin`) and privileges. A migration interrupted on MariaDB is re-run safely at the next start. |
| `cannot prepare the signing keys` with `… encrypted under key <kid>, which is not configured` | This instance has a different `IDP_KEY_ENCRYPTION_KEY` than the one the keys were made with. Fix the variable. Only if the original key is really lost: [Keys and secrets](/docs/admin/keys-and-secrets/#if-the-key-is-lost-or-replaced). |
| `cannot start` mentioning `admins` | The bootstrap found a group `admins` outside the root folder in a directory without users. Rename or remove that group (in SQL, since nobody can sign in) or start from an empty database. |
| `cannot configure the settings` | The database could not be read while applying the preconfigured settings; see the error. |
| `cannot listen` | The port of the logged `addr` is taken, or `IDP_LISTEN_ADDR` (or `IDP_METRICS_ADDR`) names an address the container does not have. |

### Starts, but nobody can administer it

`the directory has no users; set IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL`: set
both and restart. The bootstrap runs whenever the directory has no users.

## Sign-in problems

**"Too many attempts. Try again in N seconds." (429) for everybody.** The idp sees every client as
the proxy. Set `IDP_TRUSTED_PROXIES` to the proxy's address; look for the warning
`request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is empty`. If it is set but the session
overview in My profile shows the proxy's address, the proxy connects from an address not in the list
(often the Docker bridge gateway).

**A user says they are locked out.** Open the user's page in the admin app, section Audit: the
`signin.failure` events say which step failed and why (wrong password, account disabled or expired,
awaiting approval, wrong second factor or mail code), and `signin.throttled` says the attempts are
being refused, with `by` telling whether the account name or the client address is cooling down
and `retry_after` for how many seconds. Refusals on the account name end by themselves within a
minute; on an address, within 15 minutes. A delegate who may read the user sees these events; the
client addresses only an instance administrator.

**No code arrives ("Check your email").** Check, in order:

- the mail setup: `mail sent` / `mail not sent` with template `code` in the log (see
  [Mail does not arrive](#mail-does-not-arrive));
- the send limits: `mail code not sent: send limit` means a cap was reached (sign-in codes 1 a
  minute and 5 a day per user and client address, 20 a day per user, 10 an hour per client address;
  confirm codes 1 per 30 seconds and 30 a day per user); the page answers the same, by design;
- "Forgot your password?" mails only an active user with a **verified** address;
- an unverified address receives sign-in codes only for 7 days after an administrator set it
  (creating the user, changing the email, **Send sign-in**), and only while the user has no password:
  use **Send sign-in** on the user's page to open another 7 days;
- a code works only in the browser that asked for it, for 10 minutes, and only the newest one.

**TOTP codes are refused.** Codes are accepted for the current 30-second step and one step either
side. If codes fail for everyone, the **server** clock is off: check NTP on the host
(`timedatectl`). If they fail for one user, their phone's clock is off (most authenticator apps have a "sync time"
option). Each code works once: entering the same code twice in one step is refused by design.

**"Something went wrong" at the second-factor step for TOTP users.** The log shows `request failed`
with `totp secret of user … encrypted under key …, which is not configured`: the key encryption key
changed. See [Keys and secrets](/docs/admin/keys-and-secrets/#if-the-key-is-lost-or-replaced).

**Every password is wrong after a redeploy.** `IDP_PASSWORD_PEPPER` changed. The log shows
`password hash names an unknown pepper`. Restore the old value (and use
`IDP_PASSWORD_PEPPER_PREVIOUS` if you meant to rotate).

**Passkeys stopped working for everyone.** The host name of `IDP_BASE_URL` changed (passkeys are bound
to it). Users sign in with password and TOTP or a recovery code, then remove and re-add their
passkeys; users whose only second factor was a passkey need an administrator to remove their second
factors on the user's page.

**"Sign in with a passkey" is gone from the sign-in page.** "Passkey alone"
(`passkey_first_factor`) is off, the built-in. Passkeys still work after the password. Switch it on in
Settings › Sign-in if passkeys should sign in alone.

**Everyone had to sign in again after the upgrade.** Expected: the upgrade to the sign-in switches
(0.2.1) ended every session and application sign-in. Switching "Passkey alone" off does the
same for sign-ins made with a passkey alone.

**A user cannot sign in and their account "awaits approval".** A signed-up account under
`require_approval`. Approve it on the user's page in the admin app.

**"… requires two-step sign-in" / "… requires a passkey".** The target's effective requirement (the
server's setting, the client's own sign-in requirement, the admin app's, or the app sent
`acr_values=mfa`) needs a factor and the user holds none of the methods that count there. The page's
link ("Set up two-step sign-in" or "Add a passkey") runs the sign-in for their account and adds one;
a user who holds a factor of another method proves it first (a factor one holds is never skipped).

**"Can't sign in to …" after the password.** The sign-in did not meet the application's requirement
and had nothing to offer: no method the user may add there and no mail fallback for them (the server
offers none, or the client refuses the code by mail). No session is created. Offer a method on the
server, or relax the client's **Code by mail: Refuse** or its methods, or have the user add a factor
that counts through another application first.

**`error=access_denied` with "no second factor is enabled for this application".** The client's
effective requirement cannot be met by anyone: its own methods share none with the server's (it
counts only passkeys, the server offers only the authenticator app), or a second factor is required
(by the client, the server or `acr_values=mfa`) while there is no method, no passkey alone and no mail
fallback. Edit the client's methods under **Sign-in requirement** (the editor marks a method the
server no longer offers "No longer counts"), or offer the method on the server.

**Users without a second factor are asked to add one when opening My profile.** My profile follows
the server's setting: with **Required** on (the built-in) a user needs a second factor there too. A
session made before the setting was raised is sent to sign in again by My profile. Switch
**Required** off if a password should be enough for My profile and the applications that add
nothing.

**Users with a second factor are asked for it although nothing requires one.** Intended: a factor a
user holds is asked at every sign-in, so their password alone never gets them in.

**"Signing in to the administration failed."** A sign-in
page left open too long is not the cause: that is restarted once by itself. The remaining causes: the
base host refused the sign-in (the user is disabled, or does not meet the admin app's requirement); the response came from another issuer (several instances behind one proxy configured with
different `IDP_BASE_URL`; the issuer is always taken from that setting, never from the `Host`
header); or the browser keeps no cookies for the admin app's host (a privacy setting or extension),
which the idp cannot work around.

**Users are sent to `/login` again and again after signing in with a passkey.** A session made with a
passkey alone that falls short of what is asked cannot be topped up: there is no password in it.
This should not happen with passkeys signing in on their own, because a passkey with PIN, fingerprint
or face alone counts as both factors, unless the client refuses a passkey alone (**Passkey alone:
Refuse**) or the admin app does (**Refuse passkey alone**): those send the user to `/login` once for
a password sign-in. A touch-only key never signs in alone. They type the password (the key then counts as second factor, while Passkey is on). A password session that lacks a second factor is
instead sent to the step-up page ("Confirm it's you") to add one.

## Application (client) problems

| Symptom | Cause |
|---|---|
| An error page at the idp instead of a redirect back to the app | `client_id` unknown, or `redirect_uri` not registered **exactly** (scheme, host, port, path, trailing slash and query all count). Compare the app's `redirect_uri` with the client's redirect URIs in the admin app. |
| Redirect back with `error=invalid_request` | Usually no PKCE: the idp requires `code_challenge` with `S256`, also for confidential clients. Grafana: `use_pkce = true`; oauth2-proxy: `--code-challenge-method=S256`; Spring Security: a `withPkce()` request customizer. |
| Redirect back with `error=invalid_scope` | The scope must contain `openid`. |
| Redirect back with `error=unauthorized_client` or `unsupported_response_type` | The client is not allowed `authorization_code`, or the app asked for a response type other than `code` (implicit and hybrid flows are not supported). |
| 403 page "no access" after sign-in | The user is not admitted: the client's "Who may sign in" lists neither the user, nor a group they are in, nor a folder above them. A new client admits nobody. |
| `invalid_client` at the token endpoint | Wrong secret (rotated?), both Basic auth and form credentials sent, or a public client sending a secret. |
| `invalid_grant` at the token endpoint | Code older than 60 seconds or used twice, `redirect_uri` differs from the authorization request, wrong `code_verifier`, the user was disabled or is no longer admitted, or the factors the sign-in proved no longer meet the client's effective requirement (a method was switched off, or the client's sign-in requirement tightened; the grant is kept and works again if the change is undone) |
| Refresh fails after the user signs out of the idp | Expected without `offline_access`: such refresh tokens live only as long as the idp session. Request `offline_access` (and allow `refresh_token` on the client) for long-lived sessions. |
| Token signature verification fails at the app | The app caches the JWKS and has not fetched the new key, or signing keys were deleted. Most libraries re-fetch on an unknown `kid`; otherwise restart the app. Check that the app uses `<issuer>/.well-known/openid-configuration`. |
| `iss` mismatch at the app | The app's configured issuer differs from `IDP_BASE_URL` (trailing slash, `http` vs `https`, old host name). |
| No `groups` claim | The client does not send groups, the scope lacks `groups`, or the groups are not listed on the client: only groups listed under "Who may sign in" are sent. |
| Logout redirect refused | `post_logout_redirect_uri` is not registered on the client named by `id_token_hint` or `client_id`. |

## Mail does not arrive

1. Look for `mail not sent` in the log, with the template and the server's error. No such line and
   no `mail sent`? For a code, the name may not belong to an active user, "Forgot your password?"
   was used for an address not verified yet, or a send limit swallowed it (`mail code not sent: send
   limit`); the page answers the same either way, by design. See
   [No code arrives](#sign-in-problems).
2. TLS: `smtps://` needs implicit TLS (usually port 465); `smtp://` requires STARTTLS (usually 587).
   A certificate not valid for the host name in the URL is refused.
3. Authentication: special characters in the password must be percent-encoded in the URL.
4. Delivered but in spam: SPF, DKIM and DMARC for the domain of `IDP_MAIL_FROM`. The default sender
   `noreply@<idp host>` often has none.
5. Sign-up mails only: `signup mail cap reached` means more than 30 in a minute; the form answered
   normally but sent nothing.
6. Approval mails: `signup awaits approval, no approver` means nobody holds `write` on the new user;
   each approver is mailed at most once an hour.

## Locked out of the admin app

Changes made in SQL bypass the audit trail. Stop and think before each, and record what you did.

**The first administrator never set a password.** Nothing expires: the bootstrap address
(`IDP_BOOTSTRAP_ADMIN_EMAIL`) receives sign-in codes as long as that user has no password. Sign in
with the username or address, enter the mailed code and choose a password (needs working mail).

**The first administrator forgot their password.** "Forgot your password?" mails a code only to a
verified address; a sign-in with a mailed code verifies it, so it normally is. So:

- verified: use "Forgot your password?" with the username or address (needs working mail);
- otherwise, mark the address verified in SQL, then use "Forgot your password?" (`TRUE` is `1` on
  SQLite):

  ```sql
  UPDATE directory_objects SET email_verified = TRUE WHERE kind = 1 AND name_key = 'admin';
  ```

  Do this only for an address you know is the administrator's own: whoever reads mail there can set
  the password.

**A user cannot get past "Check your email" after their password.** The confirm code goes to the
user's current address. Check `mail sent` / `mail not sent` with template `code` (purpose
`confirm`), and the send limits under [Sign-in problems](#sign-in-problems). A wrong address (a
typo) is fixed by an administrator on the user's page; the next sign-in mails the new one.

**An administrator lost their second factor.** Another administrator holding `credentials` on them
removes their second factors on the user's page (audited); they sign in with the password and enrol
again. If no other administrator exists:

```sql
-- find the user
SELECT id, name, enabled FROM directory_objects WHERE kind = 1 AND name_key = 'admin';
-- remove their second factors
DELETE FROM totp_secrets   WHERE user_id = '<user id>';
DELETE FROM passkeys       WHERE user_id = '<user id>';
DELETE FROM recovery_codes WHERE user_id = '<user id>';
```

**Locked out after changing the sign-in setting.** The admin app refuses a change your own admin
session would not meet, but other administrators, a value pinned by configuration, or the upgrade
(the admin app now requires a second factor even where the server does not) can still leave
administrators without a factor that counts for the admin app. The admin API answers 401 but the
session is kept: open the admin app again and follow "Set up two-step sign-in" (or "Add a passkey"),
which runs the sign-in for your account and adds the factor. If that is impossible (no device that
can hold a passkey, say), use the break-glass:

```sh
IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false
# where the methods are the problem, also methods the administrators hold:
IDP_SETTING_SECOND_FACTOR_METHODS=totp
IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS=totp
```

1. Set the variable(s) and restart. The admin app now accepts what the server's floor accepts (a
   password alone, if `second_factor_required` is off; otherwise a factor of the server's methods).
   Settings › Sign-in › Admin app shows Required off with a lock pill.
2. Sign in, and repair: add the missing factor, or change the stored setting. The admin API refuses
   (403, "nobody could sign in to the admin app with that setting") a change that would leave the
   admin app unmeetable once the variable is gone, for example `second_factor_required` off with no
   method left: the setting you save must work without the break-glass.
3. Remove the variables and restart: the admin app requires a second factor again, and the stored
   setting applies.

`admin_require_second_factor` can only be set by configuration; the admin API refuses writing it
(409). A factor an administrator holds is still asked at sign-in, also under the break-glass: one who
lost theirs has it removed first (above).

**No administrator left** (the root `admin` entry revoked, `admins` emptied or deleted, the last
administrator disabled). Grant a known, enabled user `admin` recursively on the root folder. Generate
a UUID for the new entry (`uuidgen`), and on PostgreSQL write `TRUE` instead of `1`:

```sql
INSERT INTO acl_entries (id, target_id, inherit, principal_id, permission, created_at, updated_at)
VALUES ('<new uuid>', '00000000-0000-0000-0000-000000000001', 1, '<user id>', 'admin',
        CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);
```

A disabled user is re-enabled with `UPDATE directory_objects SET enabled = 1 WHERE id = '<user id>';` (`TRUE` on
PostgreSQL). ACL changes take effect at once.

**The admin host redirects in a loop or answers 404 for `/api/…`.** The proxy rewrites the `Host`
header, so admin traffic lands on the base host's routes. Pass the original `Host` (nginx:
`proxy_set_header Host $host;`).

**The admin app keeps asking to sign in, or to confirm it's you.** The admin session ends after an
hour without a request, 8 hours after entry, with the idp session, and on any password or factor
change; entering again needs a factor proved within 5 minutes, so "Confirm it's you" is expected
after a while. Also check that the hosts are served over `https` (the cookies are `Secure`) and that
the browser sends `Sec-Fetch-Site` (every current browser does).

## Getting more detail

- `IDP_LOG_LEVEL=debug` logs SQL statements (without values) and more detail; return to `info`
  afterwards.
- Match a user's report to the log by the `X-Request-Id` response header (visible in the browser's
  developer tools).
- `GET /readyz` tells whether the database answers.
