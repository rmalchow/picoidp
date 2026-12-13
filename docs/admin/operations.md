---
title: Operations
description: Upgrades and migrations, backups and restores per database, health checks, metrics, logs, background jobs and routine maintenance.
order: 8
---

## Upgrades

Migrations are embedded in the binary and applied **at every start, before the port opens**. There
are **no down migrations**: the way back is restoring the backup and running the previous image. A
binary older than the database's schema refuses to start
(`migrate: database schema is at version 16, this binary knows up to 15`), so an accidental downgrade
cannot damage data.

Procedure:

1. Read the release's changes and the [upgrade notes](#upgrade-notes) below for anything between
   your version and the new one.
2. **Stop every replica.** The migration lock (PostgreSQL advisory lock, MariaDB lock table
   `goose_lock`) protects concurrent *starts* only; an old replica still running can break, or break
   the migration, once a migration changes a table it reads.
3. **Back up** the database (below), and keep the current image tag at hand.
4. Change the image tag and start **one** instance. Watch for `database schema up to date` and
   `listening` in the log.
5. Check `/readyz`, sign in, open the admin app.
6. Start the other replicas.

To roll back: stop, restore the backup taken in step 3, start the previous image. Anything written
after the upgrade is lost.

**With the Helm chart**, steps 2, 4 and 6 are one command: back up first, then

```sh
helm upgrade idp oci://harbor.rand0m.me/public/charts/picoidp --version <X.Y.Z> -f values.yaml
```

The chart's Deployment uses the `Recreate` strategy, so every old pod stops before the new one
migrates; an upgrade is a short full stop. `helm rollback` only brings back the previous image and
values, **not the schema**: after a migration, roll back by restoring the backup as above, then
`helm rollback`.

On MariaDB, DDL statements commit immediately, so a migration interrupted halfway (a crash, a
killed container) leaves part of it applied without recording its version. The migrations are written
to be re-run safely: just start again.

Applied versions are recorded in the table `goose_db_version`:

```sql
SELECT version_id, is_applied, tstamp FROM goose_db_version ORDER BY id DESC LIMIT 3;
```

### Upgrade notes

Behaviour changes an operator must act on, oldest first. **0.3.0 starts a new migration series**
(the last row): the rows above it describe upgrades between 0.x releases before it.

| Change | Migration | What to check |
|---|---|---|
| Client admission by principals | 00009 | A client admits exactly the users, groups and folders under "Who may sign in". Formerly open clients list the root folder `/`; restricted ones keep their groups. Groups listed on a formerly open client now also admit their members: review before removing `/`. New clients admit nobody. |
| Flat groups | 00010 (Go), 00011 | Groups no longer contain groups. Users who were members through a nested group became direct members, with the note `flattened from nested group …`, audited with actor `system`. Removing a user from a former inner group no longer removes them from the outer one: review memberships whose note starts with `flattened from`. |
| Read upwards | none | Whoever can read an object can read the folders above it (name, timestamps, own audit events). Delegates now see `/` and the path down, and may name those folders as principals. |
| "Send groups claim" | 00013 | `groups_claim` became the toggle `send_groups`, on for existing clients. Clients that had `all` now receive only the groups listed under "Who may sign in": list them before upgrading. |
| Theming | 00014 | New table `settings`; theme images are stored in the database, so backups grow. |
| Sign-in policy | 00015 | Policy fields in `settings`. The default policy also governs the admin app. Replaced by the one sign-in setting (00023). |
| Self sign-up | 00016 | `users.approved_at`; existing users are marked approved. Sign-up stays closed until configured. |
| Short sign-up links | 00017 | New table `pending_signups`; sign-up links are short random tokens. Links mailed before the upgrade stop working ("invalid or has expired"): those users sign up again. |
| Times in UTC | none | The process runs in UTC: `TZ` is ignored and log timestamps are UTC. A PostgreSQL URL with `TimeZone=` is refused at start: remove the parameter. |
| `IDP_PUBLIC_URL` renamed | none | Renamed to `IDP_BASE_URL`; with only the old name set, the start stops for the missing `IDP_BASE_URL`. |
| `IDP_KEY_ENCRYPTION_KEY` required | none | Set it before upgrading to a version that requires it. |
| Sign-in statistics | 00019 | Sign-ins (successful, failed, throttled) and self-service reset requests are now audit events, and the access log line gains `client`; both record the client address in full unless `IDP_AUDIT_CLIENT_ADDRESS` says otherwise: **set it before upgrading** if addresses must not be kept. New table `event_counts`. `audit_events.target_id` becomes nullable and gains `client_addr`: SQLite rebuilds the table, and some MariaDB versions copy it, at the first start, which takes a moment on a large trail. |
| Database connections | none | At most 16 connections per replica: check that the database's `max_connections` covers replicas × 16. A MariaDB URL with a character set or collation variable (`character_set_*`, `collation_*`) is refused at start: remove it. |
| Log correlation | none | `refresh token reused, sign-in revoked` is now `sign-in revoked` with `reason="refresh token already used"`: an alert on the old message should match `msg="sign-in revoked"` with that reason. Every line of a request now carries `request_id`; abandoned requests log status 499. |
| One sign-in setting | 00023 | One server-wide bar (`password`, `second-factor`, `passkey`) and "Passkeys can sign in on their own" replace Require MFA, Require passkey, the passkey table and every per-client sign-in and sign-up setting; there is no upgrade path. The migration drops the old columns and **ends every session and application sign-in**: everyone signs in again. Remove `IDP_SETTING_REQUIRE_MFA`, `…_REQUIRE_PASSKEY`, `…_PASSKEY_KEY_UV`, `…_PASSKEY_KEY`, `…_PASSKEY_SYNCED_UV`, `…_PASSKEY_SYNCED`, `…_OVERRIDABLE` and the matching settings-file keys (they stop the start) and `IDP_PASSKEY_LEVEL` (it warns); set the sign-in setting again. See [How strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in). |
| Sign-in by code | 00024 | Reset links, set-password links and the email verification code-and-link are retired with their tables (`password_resets`, `email_verifications`); new table `mail_codes`, `users.code_window_until`. Links mailed before the upgrade stop working, and sign-ins in progress start over: users without a password, or who forgot it, now get a six-digit code by mail at sign-in. The mail templates are now `code`, `welcome` and `signin-changed` (adjust alerts on `reset`, `set-password`, `verify-email`); the admin API `POST /api/users/{id}/password-reset` is replaced by `POST /api/users/{id}/sign-in-mail`. The wrong-code step and statistics metric `email_code` is now `code`; older events keep the old value. See [Mail](/docs/admin/mail/). |
| Enrolment in sign-in | 00025 | New column `sessions.proved_at`. Sign-ins now enrol what the sign-in setting needs and the user lacks (a second factor, a passkey) before the session; a recovery code leads to a mailed confirm code and an offer to replace the lost factor. |
| My profile shows and removes | 00026 | New column `passkeys.user_verified` (false for existing passkeys until their next use with PIN, fingerprint or face). My profile no longer adds factors or changes the password (links into the sign-in instead); removing a factor or a new set of recovery codes needs a second factor used within 5 minutes. |
| Email-only sign-up | 00027 | Drops `pending_signups.password_hash`. The sign-up form takes no password; the link creates the account and the user chooses a password in the sign-in that follows. A pending sign-up made before keeps working that way. |
| Sign-in methods | 00028 (old series) | The bar is replaced by switches: "Passkey alone" (unchanged) and the second factors that count, any of authenticator app, passkey and code by mail (`IDP_SETTING_SECOND_FACTORS=totp,passkey,mail` or `none`; settings file `second_factors: [totp, passkey]` or `[]`). Sessions and application sign-ins store the kinds of factor a sign-in proved, judged against the switches as they are now. There is no upgrade path: the migration drops `settings.sign_in`, adds `settings.second_factors` (built-in: authenticator app and passkey) and **ends every session and application sign-in**: everyone signs in again. Remove `IDP_SETTING_SIGN_IN` and the settings-file key `sign_in` (they stop the start) and set `IDP_SETTING_SECOND_FACTORS` / `second_factors` instead if the setting is configured. `/login/mfa/cancel` and "Lost your passkey?" are gone. See [How strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in). |
| New schema baseline (0.3.0) | 00001 (new series) | **A fresh database is required.** 0.3.0 restarts the migrations with one baseline (every object in one table, `directory_objects`). A database created by 0.2.x or earlier is **refused at start**, untouched (`database was created by PicoIDP 0.2.x or earlier (schema version N): … recreate the database empty`); there is no upgrade path and **no downgrade**: 0.2.x refuses a 0.3.0 database. Recreate it empty: SQLite, stop and remove the database file (and its `-wal`/`-shm`); PostgreSQL, `DROP DATABASE` and `CREATE DATABASE` owned by the idp's user; MariaDB, `DROP DATABASE` and `CREATE DATABASE … CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`. Then start 0.3.0 once and set up the directory again (the bootstrap admin is created as on a first install). Admin API changes, for scripts using it: `GET /api/folders/{id}/children` is removed (use `GET /api/search?parent={id}&inactive=1`); a client no longer carries `principals` (use `GET /api/clients/{id}/principals`); members and memberships return rows without names, newest first (resolve with `GET /api/search?id=…`); `/api/search` always pages (`{items, next, total}`), `kind` and `id` are repeatable, and its items carry the list attributes only (full attributes from `GET /api/objects/{id}`). |
| Sign-in requirement | 00003, 00004 | `second_factors` and `passkey_sign_in` are split into `second_factor_required`, `second_factor_methods` (`totp`, `passkey`), `second_factor_user_verification`, `mail_fallback` and `passkey_first_factor`, plus the admin app's `admin_…` fields; clients gain their own sign-in requirement (`require_second_factor`, `second_factor_methods`, `require_user_verification`, `refuse_passkey_alone`, `refuse_mail_fallback`), which can only tighten the server's. A **stored** setting is carried over by 00003 (an empty list as Required off with both methods; `mail` in the list as the mail fallback on); 00004 drops the old columns; 00003 is safe to re-run on MariaDB. Sessions and application sign-ins are kept. **Before upgrading:** replace `IDP_SETTING_SECOND_FACTORS` / `IDP_SETTING_PASSKEY_SIGN_IN` (and the file keys `second_factors`, `passkey_sign_in`), which now stop the start as unknown settings; make sure every administrator holds a factor that counts for the admin app, which now **requires a second factor even where the server does not**. **After:** if the server's Required is off, switch on **Require** on the clients that should keep insisting on a second factor. My profile now follows the server's setting (a session short of it signs in again there). `acr` is now computed per client. See [How strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in). |
| Sessions per application | 00005 | New column `sessions.app` (`profile`, or a client's object id; the admin app is `idp-admin`'s); `sessions.token_hash` is unique together with `app` only (SQLite rebuilds the table). **Nobody is signed out**: each existing session becomes the session of the application whose sign-in it made last (My profile when none), and other applications ask for a sign-in at their next request; an open admin session continues only when its session became the admin app's. A sign-in is for one application from now on; sign-outs end one application; the admin app's sign-out keeps My profile. Safe to re-run on MariaDB. See [Cookies and sessions](/docs/admin/security/#cookies-and-sessions). |
| Account choice | 00007 | New column `clients.ask_every_time`, off for every client: nothing changes until an administrator switches **Ask every time** on for a client. Clients that send `prompt=select_account`, which was ignored before, now get the account choice they ask for, and `prompt=none` from a client that asks answers `account_selection_required` while the user holds a session for it. Discovery lists `select_account`. One idempotent statement, safe to re-run on MariaDB. See [Asking which account](/docs/users/applications/#asking-which-account). |
| Consent | 00008 | New column `clients.implicit_consent`, **on for every client existing at the upgrade**, so nobody sees a new page and every refresh token keeps working; off for clients created afterwards, which show the consent page. New table `consents` (one row per user and client). Switching an existing client's **Implicit consent** off asks its users at their next sign-in and refuses their refresh tokens until they allow it. Safe to re-run on MariaDB (the column is added on, then its default turned off; no `UPDATE`). See [Applications › Protocol](/docs/users/applications/#protocol). |

## Backups

What to back up:

1. **The database.**
2. **`IDP_PASSWORD_PEPPER` and `IDP_KEY_ENCRYPTION_KEY`**, once, separately (they change only when
   you rotate them). Without them a restored database is of little use: see
   [Keys and secrets](/docs/admin/keys-and-secrets/).
3. Your deployment files: compose file or Helm values, settings file and its images, proxy configuration.

There is no built-in backup job and no export command; use the database's own tools. The database
holds everything else: directory, clients, sessions, signing keys, theme images, audit trail.

### SQLite

The database runs in WAL mode: `idp.db` plus `idp.db-wal` and `idp.db-shm` while running. **Do not
copy `idp.db` alone from a running instance.** Either stop the container briefly:

```sh
docker compose stop idp
docker run --rm -v idp_idp:/data -v "$PWD/backup:/backup" alpine \
  sh -c 'cp /data/idp.db* /backup/'          # all files, consistent while stopped
docker compose start idp
```

or take an online backup with the `sqlite3` tool, which the idp image does not contain. Run it from
another container that mounts the same volume:

```sh
docker run --rm -v idp_idp:/data -v "$PWD/backup:/backup" alpine \
  sh -c 'apk add --no-cache sqlite >/dev/null && sqlite3 /data/idp.db ".backup /backup/idp-$(date +%F).db"'
```

(`idp_idp` is the volume name compose gives the volume `idp` of the project `idp`; check with
`docker volume ls`.) The result is a single consistent file.

Restore: stop the idp, replace `idp.db` with the backup and delete any `idp.db-wal` and `idp.db-shm`
next to it, make sure the files belong to uid 65532, start.

### PostgreSQL

```sh
pg_dump --format=custom --no-owner --dbname="postgres://idp:…@db:5432/idp" > idp-$(date +%F).dump
```

`pg_dump` takes a consistent snapshot while the idp runs. Restore into an empty database:

```sh
createdb -O idp idp
pg_restore --no-owner --role=idp --dbname=idp idp-2026-12-04.dump
```

### On Kubernetes (Helm chart)

- **SQLite:** the database lives on the chart's PersistentVolumeClaim (kept when the release is
  uninstalled). The image has no shell, so take a consistent copy from a stopped instance: scale to
  zero (`kubectl scale deployment/<release>-picoidp --replicas=0`), back up the volume (a
  `VolumeSnapshot`, or a helper pod that mounts the claim and copies `idp.db*`), scale back to one.
- **PostgreSQL with CloudNativePG:** use the operator's own backups (object-store backups and
  scheduled backups, see the [CloudNativePG documentation](https://cloudnative-pg.io/documentation/current/backup/));
  configure them on the `Cluster` the chart creates. `pg_dump` against the cluster's `-rw` service
  works as above for an ad-hoc copy.
- **PostgreSQL elsewhere:** as above.
- The Secret with the pepper and the key encryption key is **not** a backup: keep copies outside the
  cluster (see [Keys and secrets](/docs/admin/keys-and-secrets/#backing-up-secrets)).

### MariaDB

```sh
mariadb-dump --single-transaction --routines --default-character-set=utf8mb4 \
  -h db -u idp -p idp > idp-$(date +%F).sql
```

`--single-transaction` gives a consistent snapshot of the InnoDB tables without locking the idp
out. Restore into a database created with `CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`:

```sh
mariadb -h db -u idp -p idp < idp-2026-12-04.sql
```

### After a restore

- Start the **same image version** the backup was made with, or a newer one (which migrates). An
  older one refuses to start.
- Use the pepper and key encryption key that were current when the backup was made.
- Sessions, refresh tokens and mail codes are restored as they were: sign-ins made after the backup
  are gone, older ones may come back. If the restore follows a compromise, sign everyone out
  (`DELETE FROM sessions; DELETE FROM grants;`).
- Signing keys created after the backup are gone; the idp creates what is missing at start. Clients
  re-fetch the JWKS when they meet an unknown key id.

Test a restore at least once, on a scratch host, before you need it.

## Health

| Endpoint | Answers | Use for |
|---|---|---|
| `GET /livez` | `200 ok` while the process serves | liveness |
| `GET /readyz` | `200 ok` when the database answers a ping within 2 seconds, `503 database unavailable` otherwise | readiness, load-balancer checks |

Both need no authentication, reveal no configuration, and are served on the base host and the admin
host alike. The port opens only after migrations, the signing-key check and the settings are done, so
a successful connection means the start completed.

The image is distroless and has no shell or HTTP client, so it carries no `HEALTHCHECK` and a compose
`healthcheck:` that runs a command inside the container cannot work. Probe from outside: the reverse
proxy's health check (Traefik `loadbalancer.healthcheck.path=/readyz`), a Kubernetes `httpGet` probe,
or your monitoring.

## Metrics

Set `IDP_METRICS_ADDR` (e.g. `:9090`) and the idp opens a second plain-HTTP listener that answers
`GET /metrics` in the Prometheus text format, and nothing else. It needs no credentials, so keep it on
an internal network: in compose, Prometheus on the same network scrapes `idp:9090` and the port gets no
`ports:` entry. The public and admin hosts never serve `/metrics`. Scrapes are not logged.

| Metric | Labels | What |
|---|---|---|
| `picoidp_build_info`, `go_info` | `version` | The release and the Go version; always 1 |
| `picoidp_http_requests_total` | `route`, `code` | Requests on `IDP_LISTEN_ADDR` |
| `picoidp_http_request_duration_seconds` | `route` | Histogram, buckets 5 ms … 10 s |
| `picoidp_signin_events_total` | `step`, `outcome` | The series of the statistics page, as they happen |
| `picoidp_tokens_issued_total` | `grant` | Successful token responses |
| `picoidp_refresh_reuse_total` | | Refresh tokens presented twice (the sign-in is revoked) |
| `picoidp_db_connections` | `state` (`in_use`, `idle`) | This process's pool; at most 16 |
| `picoidp_mails_total` | `outcome` (`sent`, `failed`) | Mails the idp tried to send |
| `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes`, `go_gc_cycles_total`, `process_start_time_seconds` | | Go runtime and start time |

`route` is the routing pattern that matched, such as `GET /api/objects/{id}` or `GET /admin/{path...}`,
never the path; requests no pattern matches share `route="unmatched"`. No label names a user, a client
or an address. Counters are per process and start from zero at every start: with several replicas,
scrape each and sum. The statistics page keeps the long-term, all-replica numbers; the metrics are for
live dashboards and alerts.

```yaml
scrape_configs:
  - job_name: picoidp
    static_configs:
      - targets: ["idp:9090"]
```

Some queries:

- Error rate by route: `sum by (route) (rate(picoidp_http_requests_total{code=~"5.."}[5m]))`
- Token endpoint p95: `histogram_quantile(0.95, sum by (le) (rate(picoidp_http_request_duration_seconds_bucket{route="POST /oauth2/token"}[5m])))`
- Throttled sign-ins: `sum(increase(picoidp_signin_events_total{outcome="throttled"}[15m]))`
- Restarts: `changes(process_start_time_seconds[1h])`

Whether the database answers stays the job of `/readyz`.

## Database connections

Each process holds at most 16 connections to the database (two replicas: up to 32, plus whatever
else connects); requests beyond that wait for a free one. Connections are renewed every 30 minutes.
Size the database's `max_connections` for replicas × 16.

On MariaDB the statements are sent with their values inlined (escaped by the driver), which saves
round trips; `interpolateParams=false` in `IDP_DATABASE_URL` switches that off. The driver refuses
interpolation with its unsafe multibyte collations (`gbk_chinese_ci` and the like), none of which
fits the `utf8mb4` the idp forces, so such a URL fails at start either way.

## Logs

Logs go to stderr, JSON by default (`IDP_LOG_FORMAT=text` for humans), at `IDP_LOG_LEVEL` (`info`),
with timestamps in UTC whatever `TZ` says.
Every request produces one line:

```json
{"time":"2026-12-04T09:12:03.512Z","level":"INFO","msg":"request","method":"POST","path":"/login","status":303,"duration":182400000,"client":"203.0.113.7","request_id":"3KQ4N7ZB2X6PL5TMWQ8RVD2HAY"}
```

`duration` is in nanoseconds in JSON output. `client` is the client address in the form
`IDP_AUDIT_CLIENT_ADDRESS` chooses (`203.0.113.0/24` when truncated; absent with `none`), so log
tools such as fail2ban can act on repeated `POST /login` 401s; which account was tried is in the
audit trail, not the log. The request id is returned to the browser in
`X-Request-Id` and adopted from the proxy when valid. Every line logged while serving a request
carries its `request_id`, so all lines of one request can be found together; mail sent afterwards in
the background carries none. The error page shown for an internal error ends with
"Reference: <id>", so a user's error report can be matched to its lines.

Status 499 in an access line means the connection closed before any answer was written: the client
left (closed the tab, timed out), or the shutdown grace period ended while the request was running.
Nothing was sent.

Lines worth alerting on:

| Message | Level | Meaning |
|---|---|---|
| `request` with `status` 500 | info | Something failed; look for `request failed` with the same `request_id`. |
| `request failed` | error | The error behind a 500 page, with `path`, `method` and `error`. |
| `mail not sent` | error | An email failed (template and user id given). Check SMTP. |
| `signup mail cap reached` | warn | More than 30 sign-up mails in a minute. |
| `signup not stored` | error | A pending sign-up could not be stored (database); no mail was sent. The user may try again. |
| `signup awaits approval, no approver` | warn | Nobody holds `write` on a new account awaiting approval. |
| `sign-in revoked` | warn | A code or refresh token was refused in a way that ended the sign-in; fields `reason`, `presented_by` (the client that presented it), `user_id`. The reasons `the code is invalid, expired or already used`, `the code is already used` and `refresh token already used` point at a leaked code or token, or a client bug; `no access` and `the sign-in has ended` are routine ends (the user lost access, the session ended). Admin sign-ins log `the admin sign-in was refused`. |
| `token request refused` | warn / info | The token endpoint refused a request; fields `error`, `reason`, `grant_type` and `client_id` when known. Warn for `invalid_client` (a wrong secret: a stale deploy, or guessing), info otherwise. |
| `signing key maintenance failed` | error | The hourly key job failed; the next run retries. |
| `session purge failed`, `membership purge failed` | error | A purge failed; the next run retries. |
| `statistics not stored` | error | The minute's sign-in counts could not be written; they are kept and retried with the next flush. |
| `audit event not recorded` | error | A failed sign-in, a throttle refusal or a reset request could not be audited (action and step given); the visitor's answer was unaffected and the count kept. |
| `request carries X-Forwarded-For but IDP_TRUSTED_PROXIES is empty…` | warn | Proxy not configured; throttling sees one address. |
| `unknown setting, ignored` | warn | A misspelt `IDP_*` variable. |
| `settings: client not found`, `settings: folder not found` | warn | The settings file names something that does not exist. |
| `passkey registration refused` | warn | A user's authenticator was refused (with the reason). |
| `sql` | warn | A statement took longer than 200 ms. |

## Background jobs

Four jobs run inside every process; nothing needs scheduling from outside.

| Job | Interval | Does |
|---|---|---|
| Session purge | at start, then hourly | Deletes ended sessions (expired, idle, or of a disabled, expired or unapproved user), expired mail codes, expired pending sign-ups and sign-in statistics of hours that began more than 13 months ago. |
| Statistics flush | every minute, and at shutdown | Adds the sign-in counts gathered in memory to `event_counts`. Every instance adds to the same hourly rows; a process killed without SIGTERM loses at most a minute of counts. |
| Membership purge | at start, then daily | Deletes expired group memberships, each audited as `membership.expire` with actor `system`. Until then expired memberships already count as absent. |
| Signing-key maintenance | hourly (and at start) | Creates the current and the next window's key, deletes keys past their publication, deletes ended sign-ins (`grants`). |

With several replicas each runs them; they are written to be safe concurrently.

Not purged by anything: `audit_events` (see [Security](/docs/admin/security/#audit-trail)) and
deleted-user leftovers in the audit trail (by design). The trail now grows with sign-in traffic: one
row per completed or failed sign-in, plus one per throttling episode (about 365 000 rows a year at
1 000 sign-ins a day, a few hundred bytes each). Sign-up attempts that were never confirmed
leave nothing behind once their 24 hours are over.

## Routine tasks

| Task | How |
|---|---|
| Rotate the pepper | [Keys and secrets](/docs/admin/keys-and-secrets/#rotating-the-pepper) |
| Rotate a client secret | admin app, the client's page; update the application at once |
| Sign everyone out | `DELETE FROM sessions;` (and `DELETE FROM grants;` for refresh tokens too) |
| Change a setting | edit the environment or settings file, restart |
| Find accounts awaiting approval | admin app, Users, "Awaiting approval" |
| Change `IDP_BASE_URL` | Avoid it: the issuer changes (every client must be reconfigured and tokens stop verifying) and every passkey becomes unusable (bound to the host name). If you must, announce it, update all clients, and tell users to remove and re-add their passkeys after signing in with password and their other factor. |
| Inspect the database size | SQLite: the file size; theme images and avatars are the largest rows, followed by the audit trail. |

## Shutdown

On SIGTERM or SIGINT the idp stops accepting connections, lets requests in flight finish within
`IDP_SHUTDOWN_GRACE` (10s), stores the sign-in counts not yet flushed, waits for mails being sent and
the background jobs, closes the database
and exits 0. Requests still running at the end of the grace period are cut off and the exit status is
1. Docker's default stop timeout is also 10 seconds; with a longer grace, raise `stop_grace_period`
accordingly.
