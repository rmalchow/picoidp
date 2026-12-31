---
title: Installation
description: Run the container image with Docker Compose or the Helm chart, bootstrap the first administrator, put a TLS reverse proxy in front and choose a database.
order: 2
---

## Prerequisites

- A host name of its own for the idp, e.g. `idp.example.com` (the idp cannot live under a path of
  another site). Optionally a second one for the admin app, e.g. `admin.idp.example.com`.
- A reverse proxy that terminates TLS for that name. The idp itself speaks plain HTTP only and
  refuses an `https`-less `IDP_BASE_URL` unless the host is `localhost` or a loopback address.
- An SMTP server the idp may send through. It is **required**: the first administrator's first sign-in
  needs a code sent by email, and so do forgotten passwords; sign-up links travel by email too. See
  [Mail](/docs/admin/mail/).
- A database: a volume for SQLite, or a PostgreSQL or MariaDB 10.11+ database.
- `openssl` (or any other source of random bytes) to generate two secrets.
- Accurate time on the host (NTP). TOTP codes, token expiry and the signing-key schedule all
  depend on the clock.

## The image

```text
harbor.rand0m.me/public/picoidp:<tag>
```

- Tags: the short commit SHA of each build of main (CI stages each build of main; a SHA tag is one build), the version
  of each release (`vX.Y.Z`), which names the same image as that release's commit, and `latest`, which names the
  highest released version. Release notes and downloads: `https://git.rand0m.me/share/picoidp/releases/latest`.
  Pin a version tag in production so an upgrade is a deliberate change of one line.
- Contents: the static `idp` binary (built with `CGO_ENABLED=0`) on distroless
  (`gcr.io/distroless/static-debian12:nonroot`: CA certificates and time zones, no shell, no package
  manager). Every tag is one image for both `linux/amd64` and `linux/arm64`; docker pulls the one
  matching the host (Raspberry Pi 4/5, Ampere or Graviton servers, Apple-silicon machines included).
  The profile and admin apps are embedded in the binary.
- Runs as the distroless `nonroot` user (uid/gid 65532). `/data` is a volume owned by that user, so a
  fresh named volume is writable for SQLite; `IDP_DATABASE_URL` defaults to `sqlite:/data/idp.db`.
  `/config` is an empty directory for the settings file and theme images, mounted read-only.
- `IDP_LISTEN_ADDR=:8080` is set in the image. There is no `HEALTHCHECK` (nothing in the image could
  run one): probe `/livez` and `/readyz` from the proxy or orchestrator
  (see [Operations](/docs/admin/operations/#health)).
- The image contains no shell and **no `sqlite3`**; backups are taken from
  outside the container (see [Operations](/docs/admin/operations/#backups)).

To build an image yourself from a checkout: `deploy/build.sh` (`DRY_RUN=1` prints what it would
build, `PUSH=1` pushes to `$REGISTRY`, default `harbor.rand0m.me/public`).

## Generate the secrets

Two secrets are required. Generate each once and store them where your other deployment secrets
live (an untracked `.env` file next to the compose file, a secret store, …):

```sh
openssl rand -base64 32   # IDP_PASSWORD_PEPPER (at least 32 bytes)
openssl rand -base64 32   # IDP_KEY_ENCRYPTION_KEY (exactly 32 bytes)
```

> **Warning:** Back both up **together with the database**, but not in the same place. A database
> backup without them is only half a backup: without the pepper no password verifies, without the
> key encryption key no TOTP secret, recovery code or signing key decrypts. Details in
> [Keys and secrets](/docs/admin/keys-and-secrets/).

## Docker Compose walk-through

The repository ships three ready-made Compose deployments, each a `compose.yml` with a
`.env.example` beside it:

- `deploy/compose/sqlite`: the smallest real deployment, SQLite in a named volume;
- `deploy/compose/postgres`: the idp and PostgreSQL 17, started once the database reports healthy;
- `deploy/compose/mariadb`: the idp and MariaDB 11, the database created with the collation the
  schema needs.

Copy one directory, `cp .env.example .env` and fill it in: the shipped files take the URL, the
secrets and the bootstrap administrator from `.env`, so `compose.yml` stays as shipped. They also
run the idp with a read-only root file system. The SQLite variant, written out by hand and annotated:

```yaml
name: idp

services:
  idp:
    image: harbor.rand0m.me/public/picoidp:${TAG:-latest}   # pin a SHA tag in production
    restart: unless-stopped
    environment:
      IDP_BASE_URL: https://idp.example.com              # the issuer; no path, no trailing slash
      # IDP_ADMIN_URL: https://admin.idp.example.com     # optional separate admin host
      IDP_DATABASE_URL: sqlite:/data/idp.db
      IDP_LOG_LEVEL: info
      IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?set in .env}
      IDP_KEY_ENCRYPTION_KEY: ${IDP_KEY_ENCRYPTION_KEY:?set in .env}
      IDP_SMTP_URL: ${IDP_SMTP_URL:?set in .env, e.g. smtps://idp:password@mail.example.com}
      # The proxy's connections arrive from docker's bridge gateway in this range.
      IDP_TRUSTED_PROXIES: 172.16.0.0/12
      # Only for the very first start against an empty database:
      IDP_BOOTSTRAP_ADMIN_USERNAME: admin
      IDP_BOOTSTRAP_ADMIN_EMAIL: admin@example.com
    volumes:
      - idp:/data
    # Only the reverse proxy should reach it: loopback or an internal network.
    ports:
      - "127.0.0.1:8080:8080"

volumes:
  idp:
```

The `.env` next to it (never commit it, `chmod 600`):

```sh
IDP_PASSWORD_PEPPER=Zm9v...   # openssl rand -base64 32
IDP_KEY_ENCRYPTION_KEY=YmFy... # openssl rand -base64 32
IDP_SMTP_URL=smtps://idp:mail-password@mail.example.com
```

Start it and follow the log:

```sh
docker compose up -d
docker compose logs -f idp
```

## First start and the first administrator

On the very first start against an empty database, the log shows, in order (JSON by default,
abbreviated here):

```text
starting            version=… base_url=https://idp.example.com admin_url=
database            dialect=sqlite name=/data/idp.db
database schema up to date
mail                server=mail.example.com:465 tls=implicit
welcome email queued   username=admin
listening           addr=[::]:8080
```

What happens:

1. Migrations create the schema.
2. A signing key for the current 30-day window is generated and stored encrypted.
3. Because the directory has **no users**, the bootstrap runs in one transaction: it creates the
   user `IDP_BOOTSTRAP_ADMIN_USERNAME` with `IDP_BOOTSTRAP_ADMIN_EMAIL` in the root folder, a group
   `admins` in the root folder, makes the user a member, and grants `admins` the permission `admin`
   recursively on the root folder. The event `directory.bootstrap` is recorded with the actor
   `system`.
4. The new administrator is mailed a welcome ("Welcome to `<issuer>`: your account is ready") saying where to sign
   in. It carries no link with a secret and nothing expires.

Then open `https://idp.example.com/admin/` (or the admin host) and sign in with the username or
address: as the account has no password, the idp shows "Check your email" and mails a code such as `kp7m-x2ae`
(valid 10 minutes, only in this browser). Enter it, choose a password, and you are signed in; the
code also verifies the address. Until a password is set, the bootstrap address receives sign-in
codes every time, so a missed or expired code is fixed by simply signing in again. Continue in the
admin app; the [user documentation](/docs/users/) explains folders, permissions and clients.

Good to know about the bootstrap:

- Both variables or neither: setting only one stops the start.
- Once the directory has any user, the variables are ignored. You may leave them set or remove
  them; removing them after the first start is tidier.
- With an empty directory and no bootstrap variables, the idp logs
  `the directory has no users; set IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL` and
  starts anyway, with nobody able to administer it. Set the variables and restart.
- A group called `admins` somewhere other than the root folder makes the bootstrap fail and the
  start stop.
- There is no command-line way to set a password: the first administrator **depends on mail**. If
  your real SMTP server is not ready yet, point `IDP_SMTP_URL` at a mail catcher for the first start
  (for example Mailpit with `smtp://mailpit:1025?tls=none`), sign in with the code from there and
  choose a password, then switch.

## Reverse proxy and TLS

The idp expects to sit behind a proxy that:

1. **Terminates TLS** for `IDP_BASE_URL`'s host (and `IDP_ADMIN_URL`'s, if set).
2. **Passes the original `Host` header.** With a separate admin host, the idp tells the two hosts
   apart by `Host` alone. A proxy that rewrites `Host` to the upstream address sends admin traffic to
   the base host's routes, where the admin API is 404 and `/admin` redirects to itself.
3. **Appends the client address to `X-Forwarded-For`**, and is listed in `IDP_TRUSTED_PROXIES`.
   The idp takes the rightmost `X-Forwarded-For` entry that is not a trusted proxy as the client
   address. Without the setting, every client looks like the proxy and the sign-in throttle slows
   down everyone for one guesser; the idp logs a one-time warning when it sees `X-Forwarded-For`
   with `IDP_TRUSTED_PROXIES` empty.
4. Optionally **adds `Strict-Transport-Security`**. The idp sets CSP, `nosniff`,
   `Referrer-Policy` and `Cache-Control` itself, but not HSTS, since it never sees TLS.

The idp ignores `X-Forwarded-Proto` and `X-Forwarded-Host`: URLs come from configuration only.
`X-Request-Id` from the proxy is adopted when it consists of 1 to 64 characters from
`A-Z a-z 0-9 . _ -` (Traefik's ids pass), so proxy and idp logs share a request id.

### Traefik (docker labels)

```yaml
services:
  idp:
    image: harbor.rand0m.me/public/picoidp:<sha>
    environment:
      IDP_BASE_URL: https://idp.example.com
      IDP_ADMIN_URL: https://admin.idp.example.com
      IDP_TRUSTED_PROXIES: 172.16.0.0/12   # the compose network's range; narrow it if you can
      # … the rest as above
    networks: [proxy]
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.idp.rule=Host(`idp.example.com`) || Host(`admin.idp.example.com`)"
      - "traefik.http.routers.idp.entrypoints=websecure"
      - "traefik.http.routers.idp.tls.certresolver=letsencrypt"
      - "traefik.http.routers.idp.middlewares=idp-hsts"
      - "traefik.http.middlewares.idp-hsts.headers.stsSeconds=31536000"
      - "traefik.http.services.idp.loadbalancer.server.port=8080"
```

Traefik keeps the `Host` header and appends `X-Forwarded-For` by default. No port needs publishing
on the idp container: Traefik reaches it on the shared network.

### nginx

```text
server {
    listen 443 ssl;
    server_name idp.example.com admin.idp.example.com;
    # ssl_certificate …; ssl_certificate_key …;
    add_header Strict-Transport-Security "max-age=31536000" always;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;                                   # required
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;   # required
        proxy_set_header X-Request-Id $request_id;
    }
}
```

With nginx on the same host and the port bound to `127.0.0.1`, set `IDP_TRUSTED_PROXIES=127.0.0.1`.

## Choosing a database

| | SQLite | PostgreSQL | MariaDB |
|---|---|---|---|
| Extra service to run | none | yes | yes |
| Replicas | **one** instance only | several | several |
| Concurrent migration lock | not needed (one host) | advisory lock | lock table `goose_lock` |
| Backup | file copy while stopped, or `sqlite3 .backup` | `pg_dump` | `mariadb-dump --single-transaction` |
| Sweet spot | small team, a few thousand users | existing PG operations, HA | existing MariaDB operations |

**SQLite.** `sqlite:/data/idp.db` (also `sqlite:///data/idp.db`). The file is created
on first start. The idp forces its own options (WAL journal, foreign keys on, a 5-second busy
timeout, immediate write transactions, temporary data in memory, so a read-only root file system
needs no writable `/tmp`), so the URL takes **no query parameters**, and in-memory
databases are refused. SQLite serialises writers: fine for one instance and thousands of users,
wrong for several replicas. Keep the file on a local disk, not a network file system.

- Upside: nothing to operate; backups are a file.
- Downside: no second replica; a WAL database must not be copied while running (three files:
  `idp.db`, `idp.db-wal`, `idp.db-shm`).

**PostgreSQL.** `postgres://user:password@host:5432/idp?sslmode=require` (or `postgresql://`). The
URL goes to the driver as it is, so the usual parameters (`sslmode`, `sslrootcert`, …) work. Create
an empty database owned by the idp's user; the idp creates its tables.

- Upside: several replicas; mature backup and replication tooling.
- Downside: one more service to run, patch and back up.

**MariaDB 10.11+.** `mysql://user:password@host:3306/idp`. Create the database with the binary
collation the schema depends on:

```sql
CREATE DATABASE idp CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin;
CREATE USER 'idp'@'%' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON idp.* TO 'idp'@'%';
```

The idp sets `parseTime`, UTC and `utf8mb4` itself, and `interpolateParams=true` unless the URL
says otherwise; other driver parameters can be given in the query string, except a character set or
collation variable (`character_set_client=…` and the like), which is refused at start.

- Upside: as PostgreSQL.
- Downside: MariaDB commits DDL immediately, so a migration interrupted halfway is re-run at the next
  start (the migrations are written to survive that); MySQL proper is not a tested target.

Switching databases later means moving data yourself: there is no export/import tool.

## Kubernetes with Helm

The Helm chart (Helm 3 or 4) is published with every release:

```sh
helm show values oci://harbor.rand0m.me/public/charts/picoidp --version <X.Y.Z>
```

Its version is the release without the `v` (`X.Y.Z` for `vX.Y.Z`), and it runs that release's
image unless `image.tag` says otherwise. The release's files carry no version: the chart is attached as
`picoidp-helm-chart.tgz`, the binaries as `picoidp-linux-<arch>.tar.gz`, with `SHA256SUMS` beside them. The repository's `deploy/helm/picoidp/examples/` holds
a values file per database mode.

1. Put the secrets in a Secret whose keys are the variables, and name it in
   `secret.existingSecret`:

   ```sh
   kubectl create secret generic picoidp-secrets \
     --from-literal=IDP_PASSWORD_PEPPER="$(openssl rand -base64 32)" \
     --from-literal=IDP_KEY_ENCRYPTION_KEY="$(openssl rand -base64 32)" \
     --from-literal=IDP_SMTP_URL='smtps://user:password@mail.example.com'
   ```

   (Back the two keys up outside the cluster too.) Alternatively the chart creates the Secret from
   `secret.values`; there are no defaults.
2. Choose the database (`database.type`):
   - `sqlite` (default): `/data` on a PersistentVolumeClaim, one replica. The claim is kept when the
     release is uninstalled.
   - `postgres` with **CloudNativePG** (recommended for PostgreSQL): install the
     [CloudNativePG operator](https://cloudnative-pg.io/documentation/current/installation_upgrade/)
     first, then set `database.postgres.cnpg.enabled: true`. The chart creates a `Cluster` with the
     database and owner `idp`, and the idp reads its URL from the Secret the operator generates. The
     chart refuses to render when the operator's API is missing.
   - `postgres` on an existing server: put the URL
     (`postgres://idp:…@db.example.com:5432/idp?sslmode=require`) in a Secret and name it in
     `database.postgres.existingSecret` (key `uri`, or `secretKey`).
3. Set `baseURL` (and `adminURL`), the bootstrap administrator under `env`
   (`IDP_BOOTSTRAP_ADMIN_USERNAME`, `IDP_BOOTSTRAP_ADMIN_EMAIL`), and `IDP_TRUSTED_PROXIES` under
   `env` to the ingress controller's pod range. `ingress.enabled` adds an Ingress for both hosts;
   the controller must keep the `Host` header (ingress-nginx and Traefik do).
4. `helm install idp oci://harbor.rand0m.me/public/charts/picoidp --version <X.Y.Z> -f values.yaml`.

The pod runs as uid 65532 with a read-only root file system, no capabilities and the
`RuntimeDefault` seccomp profile; startup and liveness probes use `/livez`, readiness `/readyz`.
The settings file goes under `settings` (as YAML), metrics under `metrics.enabled` (on the Service
only, with an optional `ServiceMonitor`).

**Replicas.** The Deployment's strategy is always `Recreate`: an old replica must not run while a
new one migrates the schema, so an upgrade is a short full stop. On SQLite the chart refuses more
than one replica. On PostgreSQL several are fine (see [Several replicas](/docs/admin/security/#several-replicas)),
with the sign-in throttles counting per replica.

## Next steps

- Read the [Configuration reference](/docs/admin/configuration/) once end to end.
- Work through the [hardening checklist](/docs/admin/security/#hardening-checklist).
- Set up [backups](/docs/admin/operations/#backups) before you onboard users.
