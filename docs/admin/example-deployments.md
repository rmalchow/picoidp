---
title: Example deployments
description: Five complete deployment sketches, from a single SQLite host to a public sign-up setup and Kubernetes, each with its upsides and downsides.
order: 9
---

All examples use `idp.example.com`. The Compose examples (1 to 4) keep secrets in an untracked `.env` next to the compose file; the Kubernetes example (5) keeps them in a Secret:

```sh
IDP_PASSWORD_PEPPER=…        # openssl rand -base64 32
IDP_KEY_ENCRYPTION_KEY=…     # openssl rand -base64 32
IDP_SMTP_URL=smtps://idp:…@mail.example.com
```

Pin the image to a commit tag (`harbor.rand0m.me/public/picoidp:<sha>`); `<sha>` stands for it below.

## 1. Small team: one host, SQLite, Caddy or nginx in front

For a team or a household: a few applications, tens to a few thousand users, one machine.

```yaml
name: idp

services:
  idp:
    image: harbor.rand0m.me/public/picoidp:<sha>
    restart: unless-stopped
    environment:
      IDP_BASE_URL: https://idp.example.com
      IDP_DATABASE_URL: sqlite:/data/idp.db
      IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?}
      IDP_KEY_ENCRYPTION_KEY: ${IDP_KEY_ENCRYPTION_KEY:?}
      IDP_SMTP_URL: ${IDP_SMTP_URL:?}
      IDP_MAIL_FROM: "Example sign-in <noreply@example.com>"
      IDP_TRUSTED_PROXIES: 127.0.0.1           # the proxy runs on the host
      IDP_BOOTSTRAP_ADMIN_USERNAME: admin      # first start only
      IDP_BOOTSTRAP_ADMIN_EMAIL: admin@example.com
    volumes:
      - idp:/data
    ports:
      - "127.0.0.1:8080:8080"

volumes:
  idp:
```

The proxy on the host forwards `idp.example.com` to `127.0.0.1:8080` with the original `Host` and an
appended `X-Forwarded-For` (see [Installation](/docs/admin/installation/#reverse-proxy-and-tls)).
Back up nightly with the `sqlite3 .backup` container from [Operations](/docs/admin/operations/#sqlite).

> **Note:** With the port published by Docker, the proxy's connections may reach the container from
> the Docker bridge gateway rather than `127.0.0.1`, depending on Docker's userland-proxy setting. If
> the idp warns about `IDP_TRUSTED_PROXIES`, or every session in My profile shows the same address,
> add the gateway (`docker network inspect idp_default`, field `Gateway`, e.g. `172.18.0.1`).

The admin app lives at `https://idp.example.com/admin/`.

**Upsides**

- One container, one volume, nothing else to operate.
- Backups are one file; restores are a file copy.
- Fits on the smallest VM.

**Downsides**

- One instance only: an upgrade or a host reboot is downtime (short: the start takes seconds).
- The admin app shares the origin and the session with the sign-in pages.
- SQLite on that host is the single point of failure: the backup is your HA.

## 2. PostgreSQL behind Traefik, separate admin host

For an organisation that already runs PostgreSQL and Traefik, wants the admin app isolated, and
may run two replicas.

```yaml
name: idp

services:
  idp:
    image: harbor.rand0m.me/public/picoidp:<sha>
    restart: unless-stopped
    deploy:
      replicas: 2
    environment:
      IDP_BASE_URL: https://idp.example.com
      IDP_ADMIN_URL: https://admin.idp.example.com
      IDP_DATABASE_URL: ${IDP_DATABASE_URL:?}  # postgres://idp:…@pg.internal:5432/idp?sslmode=verify-full
      IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?}
      IDP_KEY_ENCRYPTION_KEY: ${IDP_KEY_ENCRYPTION_KEY:?}
      IDP_SMTP_URL: ${IDP_SMTP_URL:?}
      IDP_MAIL_FROM: "Example sign-in <noreply@example.com>"
      IDP_TRUSTED_PROXIES: 10.20.0.0/24        # the proxy network's subnet, nothing wider
      IDP_SETTING_SECOND_FACTOR_REQUIRED: "true" # pinned: everyone needs a second factor (the admin app always does)
    networks: [proxy]
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.idp.rule=Host(`idp.example.com`)"
      - "traefik.http.routers.idp.entrypoints=websecure"
      - "traefik.http.routers.idp.tls.certresolver=letsencrypt"
      - "traefik.http.routers.idp.middlewares=idp-hsts"
      - "traefik.http.routers.idp-admin.rule=Host(`admin.idp.example.com`)"
      - "traefik.http.routers.idp-admin.entrypoints=websecure"
      - "traefik.http.routers.idp-admin.tls.certresolver=letsencrypt"
      - "traefik.http.routers.idp-admin.middlewares=idp-hsts,idp-admin-allow"
      - "traefik.http.middlewares.idp-hsts.headers.stsSeconds=31536000"
      # Admin host only from the office and the VPN.
      - "traefik.http.middlewares.idp-admin-allow.ipallowlist.sourcerange=203.0.113.0/24,10.8.0.0/16"
      - "traefik.http.services.idp.loadbalancer.server.port=8080"

networks:
  proxy:
    external: true
```

Both routers point at the same service; the idp tells the hosts apart by the `Host` header, which
Traefik passes unchanged. The admin app is `https://admin.idp.example.com/admin/`; administrators sign
in on the base host and are sent back with an admin session of at most 8 hours.

Bootstrap: add the two `IDP_BOOTSTRAP_ADMIN_*` variables for the first start, with one replica, then
remove them. Enrol a second factor for the first administrator right after setting the password:
the admin app requires one in any case, and with `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` My profile
and every application do too (the sign-in adds one before it lets anyone in).

Upgrades: scale to zero, back up with `pg_dump`, change the tag, start one replica, then scale up
([Operations](/docs/admin/operations/#upgrades)).

**Upsides**

- Two replicas: a crashed or restarting instance does not take sign-in down; all state is in
  PostgreSQL or in encrypted cookies, no sticky sessions needed.
- The admin app has its own origin, its own short session and an IP allow-list, independent of the
  public sign-in pages.
- The second factor, for administrators and everyone else, is pinned by the deployment, not a click
  away.

**Downsides**

- PostgreSQL to run, patch, back up and monitor, ideally with its own HA.
- Upgrades still need a short full stop (no rolling upgrades across schema changes).
- Throttles are per replica: with two replicas an attacker gets twice the attempts.
- Two host names and certificates to manage.

## 3. Immutable configuration: everything from a settings file

For setups where every change goes through git and review: branding and the sign-in settings live in
the repository, administrators manage only the directory and clients.

```text
deploy/
├── docker-compose.yml
├── .env                  # secrets, untracked
├── settings.yaml
└── branding/
    ├── logo.png
    ├── background.jpg
    └── wiki-logo.png
```

```yaml
# settings.yaml
default:
  wordmark: Example
  heading: Sign in to Example
  message: |
    Use your Example account. Problems? Write to it@example.com.
  accent: "#0b5cad"
  logo: /config/branding/logo.png
  background: /config/branding/background.jpg
  second_factor_required: true   # a password and a passkey, for everyone
  second_factor_methods: [passkey]
  mail_fallback: false
  passkey_first_factor: false
  allow_signup: false
  require_approval: true

clients:
  wiki:                          # per client: theme fields only
    heading: Sign in to the wiki
    logo: /config/branding/wiki-logo.png
```

```yaml
# docker-compose.yml (excerpt)
services:
  idp:
    image: harbor.rand0m.me/public/picoidp:<sha>
    environment:
      IDP_BASE_URL: https://idp.example.com
      IDP_ADMIN_URL: https://admin.idp.example.com
      IDP_DATABASE_URL: sqlite:/data/idp.db
      IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?}
      IDP_KEY_ENCRYPTION_KEY: ${IDP_KEY_ENCRYPTION_KEY:?}
      IDP_SMTP_URL: ${IDP_SMTP_URL:?}
      IDP_TRUSTED_PROXIES: 172.18.0.0/16
      IDP_SETTINGS_FILE: /config/settings.yaml
    volumes:
      - idp:/data
      - ./settings.yaml:/config/settings.yaml:ro
      - ./branding:/config/branding:ro
```

A change is a commit plus `docker compose up -d --force-recreate idp`. A broken file (a typo, an
unquoted colour, a logo over 2 MiB) stops the start with the key and its line, so validate in CI by
starting the same image against a scratch SQLite database with the same file. The start log's
`settings configured` line shows what is pinned.

The client `wiki` must exist (created in the admin app); until it does, its entry is skipped with a
warning, and a restart picks it up. The file pins the server's floor; a client can only be made
stricter, and only in the admin app (its **Sign-in requirement**), never from this file: with a floor
of "Required, authenticator app or passkey", `payroll` can still be set to count only passkeys while the
wiki takes either.

**Upsides**

- Branding and the sign-in floor are reviewed, versioned and reproducible; no administrator can
  weaken the second factors or open sign-up (they can still tighten individual clients).
- The admin app shows the pinned fields locked with their source, so nobody wonders why a change does
  not stick.
- Nothing about it lands in the database: removing a key restores what administrators had set.

**Downsides**

- Every change needs a restart (seconds of downtime with one instance).
- Configured changes are not in the idp's audit trail: git is the audit trail.
- Client ids and folder paths are resolved at start only; renaming a folder or creating a client
  needs a restart to take effect for the configuration.
- Variables configure only the default; per-client theme fields need the file.

## 4. Public service with self sign-up

For a community or customer-facing app where people create their own accounts.

Directory layout (created in the admin app before opening sign-up):

![Directory layout of the public service: the root folder (listed on no client, no ACL entries for folders) holds staff (employees; the admins group lives here) and members (the sign-up folder, listed under "Who may sign in" of the public app only)](./example-deployments-members.svg)

```yaml
# settings.yaml
default:
  allow_signup: true
  signup_folder: /members
  require_approval: false        # open registration; set true to moderate
  second_factor_required: false  # the floor: members get in on a password
  second_factor_methods: [totp, passkey]  # but may set up a second factor, then always asked
  passkey_first_factor: true     # members may sign in with a passkey alone

clients:
  forum:
    heading: Join the forum
```

```yaml
    environment:
      IDP_BASE_URL: https://login.example.com
      IDP_ADMIN_URL: https://admin.login.example.com   # restricted at the proxy
      IDP_DATABASE_URL: ${IDP_DATABASE_URL:?}            # PostgreSQL
      IDP_SMTP_URL: ${IDP_SMTP_URL:?}                    # a transactional mail provider
      IDP_MAIL_FROM: "Example <noreply@example.com>"     # SPF/DKIM/DMARC in place
      IDP_TRUSTED_PROXIES: 10.20.0.0/24
      IDP_SETTINGS_FILE: /config/settings.yaml
      # … secrets as above
```

What happens: `/login` offers "Sign up"; the form (name, email, display name) mails a link valid for
24 hours; confirming it creates the user in `/members`, who then chooses a password and adds what the
sign-in setting requires in the same sign-in. They can use every client that
lists `/members` or `/` under "Who may sign in", and hold every ACL entry granted to those folders:
here only `forum`. Staff clients list `/staff` or groups, never `/`.

The server's floor is the members' rule: a new member gets into `forum` on a password, and may set
up an authenticator app or a passkey, which is then asked at every sign-in (a passkey with PIN or
fingerprint signs them in alone). The admin app requires a second factor anyway, and every staff
client switches on **Require** in its sign-in requirement (in the admin app). `mail_fallback: true`
would let users without an app or passkey pass a required second factor with a code mailed to them,
at the cost that the mailbox then guards both the password reset and the second factor; staff clients
can refuse it (**Code by mail: Refuse**).

**Upsides**

- No account administration for ordinary users; the idp handles verification mail, forgotten passwords
  (by mailed code) and second factors.
- Sign-up neither reveals which addresses are registered nor stores anything before confirmation.
- Abuse is limited: throttling per address and per email address, 30 verification mails per minute,
  nothing user-typed in the mails.

**Downsides**

- Anyone can create accounts; there is no CAPTCHA. Turn on `require_approval` if that matters, at
  the cost of moderation work (approvers are mailed at most hourly, without retry).
- Every staff client must have **Require** switched on by hand: a new staff client forgotten that way
  takes a password alone. (Turning the floor on instead would make every member set up a second
  factor.)
- The directory fills with inactive accounts; there is no automatic clean-up of unused users.
- Mail deliverability becomes critical: sign-up, sign-in codes and forgotten passwords depend on it
  entirely.

## 5. Kubernetes with Helm and CloudNativePG

For a team that runs everything on Kubernetes and wants PostgreSQL managed by an operator.

Prerequisites: the [CloudNativePG operator](https://cloudnative-pg.io/documentation/current/installation_upgrade/)
and an ingress controller that keeps the `Host` header (ingress-nginx, Traefik).

```sh
kubectl create secret generic picoidp-secrets \
  --from-literal=IDP_PASSWORD_PEPPER="$(openssl rand -base64 32)" \
  --from-literal=IDP_KEY_ENCRYPTION_KEY="$(openssl rand -base64 32)" \
  --from-literal=IDP_SMTP_URL='smtps://idp:…@mail.example.com'
```

```yaml
# values.yaml (as deployment/helm/picoidp/examples/values-postgres-cnpg.yaml)
baseURL: https://idp.example.com
replicaCount: 2
env:
  IDP_TRUSTED_PROXIES: 10.42.0.0/16      # the ingress controller's pod range
  IDP_BOOTSTRAP_ADMIN_USERNAME: admin
  IDP_BOOTSTRAP_ADMIN_EMAIL: admin@example.com
secret:
  existingSecret: picoidp-secrets
database:
  type: postgres
  postgres:
    cnpg:
      enabled: true
      instances: 2
      storage:
        size: 5Gi
metrics:
  enabled: true
ingress:
  enabled: true
  className: nginx
  tls:
    - secretName: idp-tls
      hosts: [idp.example.com]
```

```sh
helm install idp oci://harbor.rand0m.me/public/charts/picoidp --version <X.Y.Z> -f values.yaml
```

Upsides:

- No database to run by hand: the operator creates the database, its owner and the Secret the idp
  reads, and takes care of PostgreSQL failover.
- Two idp replicas keep sign-in up while a node drains.
- The same values file, kept in Git, recreates the deployment.

Downsides:

- More moving parts: the operator and its backups need looking after
  ([Operations](/docs/admin/operations/#on-kubernetes-helm-chart)).
- Upgrades are still a short full stop (strategy `Recreate`), replicas or not.
- Sign-in throttles count per replica: two replicas allow about twice the guesses
  ([Several replicas](/docs/admin/security/#several-replicas)).
- Without CloudNativePG, use `database.postgres.existingSecret` with your own PostgreSQL, or SQLite
  (one replica).
