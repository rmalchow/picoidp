# Production deployment

One image, `harbor.rand0m.me/public/picoidp`: the static `idp` binary on distroless (`static-debian12:nonroot`), with the web apps (the
profile app at `/profile/`, the admin app at `/admin/` on the host its layout assigns) and the
documentation (`/docs/` on the base host, public) embedded. `build.sh` builds it; the directories
below run it.

```
deployment/
  Dockerfile, Dockerfile.dockerignore, build.sh   the image (see Build)
  compose/sqlite/      compose.yml + .env.example: the image alone, SQLite in a named volume
  compose/postgres/    compose.yml + .env.example: the image and PostgreSQL 17
  compose/mariadb/     compose.yml + .env.example: the image and MariaDB 11
  settings.example.yaml   a settings file (IDP_SETTINGS_FILE), shared by all of them
  helm/picoidp/        the Helm chart; examples/ holds a values file per database mode
```

## Which variant

- **Docker Compose, SQLite** (`compose/sqlite`): one host, one instance, a few thousand users;
  nothing else to run, backups are a file. The default choice.
- **Docker Compose, PostgreSQL or MariaDB** (`compose/postgres`, `compose/mariadb`): you already
  operate that database, want its dump tooling, or will move to several replicas later. The
  database runs beside the idp, unpublished; the idp starts once it reports healthy.
- **Kubernetes, Helm chart** (`helm/picoidp`, published as `oci://harbor.rand0m.me/public/charts/picoidp`):
  SQLite on a volume (one replica), or PostgreSQL, preferably run by the
  [CloudNativePG](https://cloudnative-pg.io) operator. MariaDB is not offered in the chart.

Every Compose variant: `cp .env.example .env`, fill it in (never commit it, `chmod 600`), then
`docker compose up -d` in that directory. `.env` holds the secrets (pepper, key encryption key,
SMTP URL, the database password) and the per-deployment values (`IDP_BASE_URL`, `TAG`, the
bootstrap administrator); `compose.yml` stays as shipped. The idp runs with a read-only root file
system, its port bound to loopback for the reverse proxy, the metrics listener commented out. Compose
cannot health-check the idp itself (distroless: no shell, no HTTP client); probe `/readyz` from
outside. All three use the project name `idp`, so they share volume names with a former
`docker-compose.example.yml` deployment (now `compose/sqlite`).

### Helm chart

```sh
kubectl create secret generic picoidp-secrets \
  --from-literal=IDP_PASSWORD_PEPPER="$(openssl rand -base64 32)" \
  --from-literal=IDP_KEY_ENCRYPTION_KEY="$(openssl rand -base64 32)" \
  --from-literal=IDP_SMTP_URL='smtps://user:password@mail.example.com'
helm install idp oci://harbor.rand0m.me/public/charts/picoidp --version <X.Y.Z> -f my-values.yaml
```

Start `my-values.yaml` from one of `helm/picoidp/examples/` (every value is explained in
`helm/picoidp/values.yaml`). The chart version is the release without `v`; it runs the image of
that release unless `image.tag` says otherwise.

- **Secrets**: `secret.existingSecret` names a Secret whose keys are the variables
  (`IDP_PASSWORD_PEPPER`, `IDP_KEY_ENCRYPTION_KEY`, `IDP_SMTP_URL`, during a rotation
  `IDP_PASSWORD_PEPPER_PREVIOUS`); every key becomes a variable. Without it the chart creates the
  Secret from `secret.values`, which has no defaults and refuses to render without the three.
- **Database** (`database.type`): `sqlite` (default) puts `/data` on a PersistentVolumeClaim, kept
  on `helm uninstall`. `postgres` with `database.postgres.cnpg.enabled` creates a CloudNativePG
  `Cluster` (database and owner `idp`) and reads the URL from the Secret the operator generates
  (`<release>-picoidp-db-app`, key `uri`); the operator must be installed first
  ([installation](https://cloudnative-pg.io/documentation/current/installation_upgrade/)), else the
  chart refuses to render. Without it, `database.postgres.existingSecret` and `secretKey` name your
  own Secret holding the URL of an existing PostgreSQL.
- **Replicas and upgrades**: the strategy is always `Recreate`, since a replica of the old version
  must not run while the new one migrates. `replicaCount` above 1 is refused on SQLite. On
  PostgreSQL it is supported: sessions, grants, signing keys and the purge jobs live in the
  database (two replicas creating the same signing key or purging the same rows is harmless), but
  the sign-in throttles, the sign-up mail cap and the approver-mail limit are per process, so N
  replicas let an attacker try N times as often, and the metrics are per replica. A pod waiting for
  a new CloudNativePG cluster restarts a few times until the database accepts connections.
- **Pod**: uid 65532, read-only root file system, no capabilities, seccomp `RuntimeDefault`, no
  service account token, an `emptyDir` on `/tmp`. Probes: startup and liveness on `/livez`,
  readiness on `/readyz`. A changed `settings`, `env` or `secret.values` restarts the pods
  (configuration is read once at start).
- **Settings**: `settings` holds the settings file as YAML (`settings.example.yaml`), mounted at
  `/config/settings.yaml`. Theme images from files are not supported by the chart: upload them in the
  admin app.
- **Ingress** (`ingress.enabled`): one rule per host of `baseURL` and `adminURL`. Set
  `IDP_TRUSTED_PROXIES` (under `env`) to the ingress controller's pod range, and keep the `Host`
  header (ingress-nginx and Traefik do).
- **Metrics** (`metrics.enabled`): `IDP_METRICS_ADDR` on port 9090, on the Service only, never the
  Ingress; `metrics.serviceMonitor.enabled` adds a Prometheus-operator `ServiceMonitor`.

CI lints and renders the chart with each example file (job `helm:check`) and, on a release tag,
pushes it (job `chart`).

## Build

Production runs images that CI built from a pushed commit (`.gitlab-ci.yml`, job `images`); building
by hand is for trying an image locally.

```sh
deployment/build.sh                 # tagged :<TAG> and :latest
DRY_RUN=1 deployment/build.sh       # print the tag and the image refs, build nothing
PUSH=1 deployment/build.sh          # push to $REGISTRY: refused on a dirty working tree
PLATFORMS=linux/amd64,linux/arm64 PUSH=1 deployment/build.sh   # one multi-arch image, as CI builds it
```

Knobs: `REGISTRY` (default `harbor.rand0m.me/public`), `TAG` (default `CI_COMMIT_SHORT_SHA` in CI,
else the git short sha, with `-dirty-<UTC time>` appended when the working tree has uncommitted or
untracked changes), `PUSH` (default 0), `LATEST` (default 1), `EXTRA_TAGS` (further tags,
space-separated), `DRY_RUN`, `ALLOW_DIRTY_PUSH` (push from a dirty tree anyway, with a warning), `PLATFORMS` (comma-separated;
default this machine's, loaded into the local docker; with several, CI's `linux/amd64,linux/arm64`, one
manifest list is built in a temporary BuildKit builder and pushed with `PUSH=1`, or only built otherwise).
Go cross-compiles on the build machine, so no emulation is needed.

The image is built from the repository root, narrowed by `Dockerfile.dockerignore` to `backend/` and
`frontend/` (without `node_modules`, `.angular` or a local app build). A Node stage runs `npm ci` and
`ng build profile`; the Go stage copies that build into `backend/internal/spa/dist` and compiles with
`CGO_ENABLED=0`, so an app that does not build fails the image. Building needs only docker with
BuildKit and git; npm downloads the pinned packages of `frontend/package-lock.json` at build time.

## Run

Configuration is environment variables only:

| Variable | Default | Meaning |
|---|---|---|
| `IDP_BASE_URL` | required | The issuer, e.g. `https://idp.example.com`: scheme and host only, no path or trailing slash; `https` unless the host is `localhost`/loopback. Every absolute URL idp emits is built from it. Called `IDP_PUBLIC_URL` before the `admin-api` change: idp refuses to start with only the old name and says so. |
| `IDP_ADMIN_URL` | none | A separate host for the admin app and the admin API, e.g. `https://admin.idp.example.com`; same rules as `IDP_BASE_URL`, and its host name must differ from the base URL's (another port is not enough: cookies are not isolated by port). Unset, both live on the base host. |
| `IDP_DATABASE_URL` | required | `sqlite:/data/idp.db`, `postgres://user:password@host:5432/idp?sslmode=require`, or `mysql://user:password@host:3306/idp` (MariaDB 10.11+; create the database with `CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`). `sqlite:` URLs take no query parameters: idp sets the SQLite options itself. |
| `IDP_LISTEN_ADDR` | `:8080` (set in the image) | The main HTTP listener (everything but metrics). The image has no `HEALTHCHECK` (distroless, no shell): probe `/livez` and `/readyz` from outside. |
| `IDP_METRICS_ADDR` | none | A second listener (e.g. `:9090`) serving only `GET /metrics` for Prometheus, without authentication: keep it on an internal network and never publish it. Unset, there is none. See "Metrics" below. |
| `IDP_LOG_FORMAT` | `json` | `json` or `text`. |
| `IDP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `IDP_SHUTDOWN_GRACE` | `10s` | How long requests in flight get after SIGTERM; requests still running then are cut off and idp exits 1. |
| `IDP_PASSWORD_PEPPER` | required | Secret mixed into every password hash: base64 of at least 32 bytes (`openssl rand -base64 32`). **Back it up with the database**: without it no stored password can be verified (users with a verified address can set a new one with a mailed code). |
| `IDP_PASSWORD_PEPPER_PREVIOUS` | none | The old pepper during a rotation: hashes made with it still verify and are replaced at the user's next sign-in. Remove it once users have signed in; the rest set a new password with "Forgot your password?". |
| `IDP_KEY_ENCRYPTION_KEY` | required | Key under which idp encrypts the secrets it must read back (TOTP secrets, the key of the recovery-code hashes, short-lived sealed tokens): base64 of exactly 32 bytes (`openssl rand -base64 32`). **Back it up with the database**: without it every TOTP secret and recovery code stops working (passkeys and passwords keep working). Set it before upgrading to a version that requires it. |
| `IDP_SESSION_IDLE_TIMEOUT` | `8h` | A session unused this long ends. Go duration, not longer than the maximum age. |
| `IDP_SESSION_MAX_AGE` | `168h` | A session ends this long after sign-in, used or not. |
| `IDP_TRUSTED_PROXIES` | empty | Comma-separated addresses or CIDR prefixes of the reverse proxies whose `X-Forwarded-For` is believed. **Required behind a proxy**: left empty, every client looks like the proxy, and the sign-in throttle makes everyone wait for one guesser. idp warns once when it sees the header with this empty. |
| `IDP_SMTP_URL` | required | Mail server for sign-in codes and the other emails: `smtps://user:password@mail.example.org` (implicit TLS, port 465), `smtp://user:password@mail.example.org:587` (STARTTLS, required), or `smtp://relay:25?tls=none` (plain text, no credentials allowed). |
| `IDP_MAIL_FROM` | `noreply@<host of IDP_BASE_URL>` | Sender address, e.g. `idp <noreply@example.org>`. |
| `IDP_SETTINGS_FILE` | none | A YAML file of preconfigured settings: the sign-in setting (the server's floor and the admin app's fields), sign-up (server-wide) and the theme (the default's and per client); `settings.example.yaml` shows every key. Read once at start; see "Preconfigured settings" below. |
| `IDP_SETTING_<FIELD>` | none | One field of the default's settings, overriding the file: `IDP_SETTING_WORDMARK`, `…_HEADING`, `…_MESSAGE`, `…_ACCENT`, `…_LOGO`, `…_BACKGROUND` (absolute paths), `…_SECOND_FACTOR_METHODS` (comma-separated `totp`, `passkey`, or `none`), `…_ADMIN_SECOND_FACTOR_METHODS` (comma-separated `totp`, `passkey`; unset: the server's), `…_SECOND_FACTOR_REQUIRED`, `…_SECOND_FACTOR_USER_VERIFICATION`, `…_MAIL_FALLBACK`, `…_PASSKEY_FIRST_FACTOR`, `…_ADMIN_REQUIRE_USER_VERIFICATION`, `…_ADMIN_REFUSE_PASSKEY_ALONE`, `…_ADMIN_REFUSE_MAIL_FALLBACK`, `…_ADMIN_REQUIRE_SECOND_FACTOR` (break-glass, configuration only), `…_ALLOW_SIGNUP`, `…_REQUIRE_APPROVAL` (exactly `true` or `false`), `…_SIGNUP_FOLDER` (a folder path such as `/signups`), `…_THEME_OVERRIDABLE` (comma-separated theme fields). Empty means unset. |

An invalid configuration stops the start with one message naming every offending variable (and, for
the settings file, every offending key). An unknown `IDP_*` variable is logged as a warning (by name),
which catches typos; an unknown `IDP_SETTING_*` variable with a value stops the start instead, since a
typo there (`IDP_SETTING_SIGNIN=passkey`) would silently leave a security switch at its built-in
value. The removed sign-in variables (`IDP_SETTING_REQUIRE_MFA`, `…_REQUIRE_PASSKEY`,
`…_PASSKEY_KEY_UV`, `…_PASSKEY_KEY`, `…_PASSKEY_SYNCED_UV`, `…_PASSKEY_SYNCED`, `…_OVERRIDABLE`)
stop it the same way; `IDP_PASSKEY_LEVEL` is now an unknown variable and only warns. The former
`IDP_SETTING_SECOND_FACTORS` and `IDP_SETTING_PASSKEY_SIGN_IN` (file: `second_factors`,
`passkey_sign_in`) stop it too, the message spelling out the replacement of the value given:

| Former | Set instead |
|---|---|
| `IDP_SETTING_SECOND_FACTORS=none` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` |
| `IDP_SETTING_SECOND_FACTORS=totp,passkey` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` and `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` |
| `IDP_SETTING_SECOND_FACTORS=totp,mail` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=totp` and `IDP_SETTING_MAIL_FALLBACK=true` |
| `IDP_SETTING_SECOND_FACTORS=mail` | `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=none` and `IDP_SETTING_MAIL_FALLBACK=true` |
| `IDP_SETTING_PASSKEY_SIGN_IN=x` | `IDP_SETTING_PASSKEY_FIRST_FACTOR=x` |

A configured sign-in setting that would let nobody in (a second factor required, by the server or
always by the admin app, but no method, no passkey alone and no mail fallback) also stops the start,
naming the configured variables. YAML values
starting with `#` must be quoted, in the settings file and in compose files alike: `accent: #0b5cad`
is `accent:` followed by a comment; write `accent: "#0b5cad"`.

- **Migrations** run at every start, before the port opens; with PostgreSQL or MariaDB concurrent
  starts take a migration lock. A binary older than the database schema refuses to start. There are
  no down migrations: to roll back, restore the backup and run the previous image. **Before every
  upgrade, back up the database and stop every running replica**: the lock protects starts only,
  and a replica of the old version still running breaks (and may break the migration) once a
  migration changes a table it reads.
- **Upgrading to 0.3.0: a fresh database is required.** The migrations restart with one baseline;
  a database created by 0.2.x or earlier is refused at start, untouched, and 0.2.x refuses a 0.3.0
  database. Recreate it empty and set the directory up again: see the
  [upgrade notes](/docs/admin/operations/#upgrade-notes). The notes below concern upgrades between
  0.x releases before 0.3.0 (migration numbers of the old series).
- **Upgrading to client admission by principals** (migration 00009): a client now admits exactly
  the users, groups and folders listed under "Who may sign in". Clients that were open (every
  active user) list the root folder `/`, which admits the same; restricted clients keep their
  groups. New clients admit nobody until principals are added. Groups listed on a formerly open
  client (for the `groups` claim) now also admit their members: check them before removing `/`.
  (Until migration 00013, `groups_claim = all` passed every group of the user without listing any.)
- **Upgrading to flat groups** (migrations 00010 and 00011): groups no longer contain groups; a
  member of a group is a user. Every user who was in a group through a nested group becomes a
  direct member of it, expiring at the earliest expiry along the way, with the note
  `flattened from nested group …`; the group-in-group memberships are deleted. All of it is
  audited with the actor `system` and the reason "groups no longer nest". Nobody gains or loses a
  group at the upgrade, but afterwards:
  - **removing a user from a former inner group no longer removes them from the outer group**, and
    whoever may manage the inner group's members no longer controls the outer group through it.
    Review the memberships whose note starts with `flattened from`;
  - a group's member listing now shows those users to whoever may read the group;
  - a group that stood for "everyone in a folder" is better replaced by that folder as principal
    (in ACL entries and under "Who may sign in"), which follows the folder's users as they come and
    go.
- **Upgrading to read upwards** (no migration): whoever can read an object can now also read every
  folder above it, up to the root folder: its name, timestamps and own audit events, not its other
  contents. A delegate on `staff/engineering` now sees `/` and `staff` (each listing only the way
  down), and may name them as principals (see the delegation advice).
- **Upgrading to "Send groups claim"** (migration 00013): a client's `groups_claim` (`client` |
  `all`) becomes the toggle `send_groups`, on for every existing client. On, the `groups` scope
  gives the user's groups listed under "Who may sign in"; off, no `groups` claim. Clients that had
  `all` now get only their listed groups: list the groups they need before upgrading.
- **Upgrading to email verification** (migration 00018): every existing user starts with an
  **unverified** email address. Their sessions go on; their next sign-in asks for a code
  mailed to the address (so a broken SMTP setting now stops those sign-ins).
  Until then "Forgot your password?" sends them nothing, and the `email_verified` claim is `false`.
  **Sign in as an administrator once right after upgrading**: an administrator who forgets the
  password before that can only be helped by the SQL recovery in
  [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app). Reset
  links mailed before the upgrade stop working (they are bound to the address they went to, which
  old rows do not record); users ask again. Rollback: restore the backup taken before the upgrade
  and run the previous image; the previous image alone refuses schema version 18.
- **Upgrading to paged folder listings** (no migration; the endpoint is removed in 0.3.0, use
  `GET /api/search?parent={id}&inactive=1`): `GET /api/folders/{id}/children` answers
  one page, 50 children by default (`limit` up to 200), with `next` and `total`, like the other admin
  listings; children come folders first, then users, groups and clients, each by name. A script that
  read the whole folder from `items` must follow `next` (pass it back as `after`) until it is `null`.
- **Upgrading to sign-in by code** (migration 00024): no mail carries a link with a secret any more.
  A user without a password, a user who pressed "Forgot your password?" (verified addresses only)
  and a user confirming an unverified address get a six-digit code by mail (10 minutes, only in the
  browser that asked). `/password/forgot`, `/password/reset` and `/login/email` are gone, and so are
  reset and set-password links mailed before the upgrade (their tables are dropped). The admin API
  `POST /api/users/{id}/password-reset` is replaced by `POST /api/users/{id}/sign-in-mail`
  ("Send sign-in": the welcome mail, no secret); the mail templates are now `code`, `welcome` and
  `signin-changed`. Every password set ends the user's other sessions and `offline_access`
  sign-ins.
- **Upgrading to the account choice** (migration 00007): new column `clients.ask_every_time`, off
  for every existing and new client, so nothing changes until an administrator switches **Ask every
  time** on. Clients that send `prompt=select_account` (ignored until now) start getting the account
  choice; discovery lists `select_account`. The migration is one idempotent statement, safe to re-run
  on MariaDB.
- **Upgrading to consent** (migration 00008): new client field `implicit_consent` and table
  `consents`. Every client existing at the upgrade becomes implicit, so nothing changes on upgrade;
  clients created afterwards ask their users on a consent page (the admin API's `implicit_consent`
  defaults to `false`; send `true` from provisioning scripts that create clients you run yourself).
  Switching an existing client to ask refuses its users' refresh tokens until they allow it. Safe to
  re-run on MariaDB.
- **Health:** `GET /livez` (process up) and `GET /readyz` (database
  answers; 503 otherwise).
- **Metrics:** with `IDP_METRICS_ADDR=:9090`, Prometheus on the same internal network scrapes
  `idp:9090/metrics` (`scrape_configs: [{job_name: picoidp, static_configs: [{targets: ["idp:9090"]}]}]`).
  Requests by route pattern and status with a duration histogram, sign-in events (the statistics
  page's series), tokens by grant, refresh-token reuse, pool connections, mails sent or failed, Go
  runtime. Per replica, reset at restart. Useful panels: 5xx rate by `route`, p95 of
  `route="POST /oauth2/token"`, `picoidp_signin_events_total{outcome="throttled"}`. Details:
  `docs/admin/operations.md`.
- **SQLite** serialises writers: fine for one instance and a few thousand users. Run more than one
  replica only on PostgreSQL or MariaDB.
- **Reverse proxy:** idp speaks plain HTTP; terminate TLS in front of it, and list the proxy in
  `IDP_TRUSTED_PROXIES`. With `IDP_ADMIN_URL`, route both host names to idp **with the original
  `Host` header** (Traefik does; nginx needs `proxy_set_header Host $host`): idp picks the admin
  host's routes by `Host`, and a rewritten one sends admin traffic to the base host's routes, where
  the admin API is 404 and `/admin` redirects to itself.
- **First administrator:** on the first start against an empty database, `IDP_BOOTSTRAP_ADMIN_USERNAME`
  and `IDP_BOOTSTRAP_ADMIN_EMAIL` create the administrator, who receives a welcome mail (no secret).
  Their first sign-in mails a six-digit code to that address; after it they choose a password, which
  also verifies the address. Until that user has a password, the bootstrap address receives sign-in
  codes every time: a missed code is fixed by signing in again.
- **Passkeys** are bound to the host name of `IDP_BASE_URL` (the WebAuthn relying-party id).
  Changing that host makes every registered passkey unusable: users sign in with password and their
  other second factor or a recovery code, remove the dead passkeys and add new ones.
- **Passkeys signing in alone** is the setting "Passkey alone"
  (`passkey_first_factor`, built-in off). Off, every passkey counts only after the password and the
  sign-in pages offer no passkey button. On, a passkey answering with user verification (PIN,
  biometrics) signs in alone and counts as both factors, wherever the client (or the admin app) does
  not refuse a passkey alone; one without never does. Whether a passkey is a
  security key or synced plays no part. See
  [Sign-in policy](/docs/admin/configuration/#how-strongly-users-sign-in).
- **OpenID Connect.** The issuer is `IDP_BASE_URL`; clients configure themselves from
  `<issuer>/.well-known/openid-configuration`. Endpoints: `/oauth2/authorize`, `/oauth2/token`,
  `/oauth2/jwks`, `/oauth2/userinfo`, `/oauth2/revoke`, `/oauth2/introspect`, `/oauth2/logout`
  (RP-initiated logout). Authorization code with PKCE (S256) only, **for confidential clients too**:
  turn it on where an app needs telling, e.g. Grafana `use_pkce = true` in `[auth.generic_oauth]`,
  oauth2-proxy `--code-challenge-method=S256`, Spring Security a `withPkce()` request customizer.
  Redirect URIs are matched exactly.
- **Layouts.** With `IDP_BASE_URL` alone, the admin app is `<base>/admin/` and the admin API
  `<base>/api/…`, beside the sign-in pages, the profile app and `/api/me/…`. With `IDP_ADMIN_URL`
  too, the admin app and the admin API are served only on the admin host; the base host answers 404
  for the admin API and redirects `/admin…` to the admin host. The profile app and `/api/me/…`
  always stay on the base host. Cookies are host-only in both layouts; the admin host signs in
  through idp's own authorization-code flow with PKCE, using the built-in client `idp-admin`
  (not a directory object; the client id is reserved). Signing out on either host ends both.
- **The admin API** is JSON under `/api/` (except `/api/me/…`), authenticated by the browser's
  session cookie (no tokens): browse and edit folders, users, groups and clients, memberships, ACL
  entries, sign-in mails, second factors, client secrets and who may sign in (users, groups, folders), search and the audit
  trail. Every request is checked against the caller's ACL entries; an object the caller cannot
  read is answered 404, like one that does not exist; whoever can read an object can also read the
  folders above it (their attributes, not their other contents); every write is audited with the caller as
  actor. Clients are created there (the development relying party, started by `development/dev up`, registers
  itself through code).
- **Theming** (migration 00014, table `settings`). The sign-in pages can carry a wordmark, a
  heading, a message, an accent colour, a logo and a background: one default theme, and one per
  client that overrides it field by field (an empty field inherits; a page that names no client,
  such as signing in to the profile, shows the default). Set in the admin app, the default on
  Settings (`/admin/settings`, offered to whoever holds `write` on the root folder), a client's on its
  Theming tab (needs `write` on the client), each with a preview; or through the admin API,
  `/api/theme` and `/api/clients/{id}/theme`. Images (PNG, JPEG, WebP up to 2 MiB,
  re-encoded and scaled down) live in the database, so backups grow by them; the pages load them
  and a generated stylesheet from `/theme/…` on the idp itself, so the Content-Security-Policy
  stays as strict as before.
- **Sign-in setting** (the `settings` table). The server's setting is the **floor**: the first
  factor is the password (always) and, with `passkey_first_factor` (built-in off), a passkey with user
  verification alone; `second_factor_required` (built-in on) says whether every sign-in needs a second
  factor; `second_factor_methods`, any of `totp` (authenticator app; recovery codes count with it) and
  `passkey` (built-in both), what users may enrol and what counts; `second_factor_user_verification`
  (built-in off) counts a passkey only when it answered with PIN or biometric; `mail_fallback`
  (built-in off) lets a user holding **no factor that counts** for the target pass with a six-digit
  code mailed after the password (1 a minute, 10 a day per user), never instead of a factor they hold.
  A factor a user holds is asked at every sign-in, also where nothing requires one.
  - **Per client**, a sign-in requirement that can only tighten the floor: `require_second_factor`,
    `second_factor_methods` (`[]` for the server's; a method the server does not offer is refused
    when saving), `require_user_verification`, `refuse_passkey_alone`, `refuse_mail_fallback`, edited
    in the client editor ("Sign-in requirement") or through the client's API, whose answers carry the
    server's part read-only as `server_requirement`. A client whose methods share none with the
    server's cannot be met: its authorizations are answered `error=access_denied` ("no second factor
    is enabled for this application").
  - **The admin app** requires a second factor even where the floor does not, tightened by
    `admin_second_factor_methods` (empty: the server's), `admin_require_user_verification`,
    `admin_refuse_passkey_alone` and `admin_refuse_mail_fallback`. Its break-glass
    `admin_require_second_factor` (built-in true) is configuration only; the admin API refuses
    writing it with 409. **My profile** follows the floor: `/api/me` answers 401 to a session short of
    it (the session is kept) and the profile app sends the browser to sign in again.
  - Each sign-in stores the kinds of factor it proved (`password`, `totp`, `recovery`, `passkey`,
    `passkey_uv` besides `passkey` when the passkey verified, `passkey_alone`, `mail`) on the session
    and on every grant made from it; authorization, code exchange, refresh, introspection, every admin
    request and every My profile request compare them with the target's effective requirement as it is
    now, so switching a method off or tightening a client makes factors stop counting at once
    (refreshes are refused with `invalid_grant`, the grants kept, and count again if it is undone).
    A session short of it is sent to the second step (`/login/mfa`), which offers held factors of the
    methods that count (else every held factor) and then enrols one that counts; a sign-in that has
    nothing to offer ends on "Can't sign in to …" (`/login/unavailable`) without a session. The second
    step asks passkeys for user verification `preferred` (a touch is still accepted as the held
    factor); registration and step-up ask `required` where verification is required.
  - Set on Settings › Sign-in (`/admin/settings`, needs `write` on the root folder; sections Sign-in
    and Admin app) or through `PATCH /api/policy`, which refuses (403) a change after which the
    caller's own admin session would not meet the admin app's requirement ("sign in with what that
    setting accepts first"). `GET /api/policy` also returns `enrolment` (`totp_only`,
    `passkey_only`, `both`, `none`: counts of enabled users), from which the editor says how many
    users would need to add another factor. Switching `passkey_first_factor` off ends every session
    and grant made without a password.
  - **`acr`** is computed per client, under that client's requirement when the token is issued,
    refreshes included: `mfa` when the sign-in used a second factor that counts there, or a passkey
    alone accepted there, else `pwd`; the mailed code counts as `mfa` only where the mail fallback
    applies. `amr` names the methods (`["pwd","mail"]` for a mailed code, no `mfa` marker).
    `acr_values=mfa` is still honoured as a one-request tightening (answered `error=access_denied`
    when nothing could satisfy it); it passes through the browser, so a relying party relying on it
    must check `acr` itself; prefer the client's `require_second_factor`. One that needs a device
    factor refuses the mail code or checks `amr` for `otp` or `hwk`. UserInfo is not judged again.
  - **Way back in** when administrators are locked out: set
    `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (plus `IDP_SETTING_SECOND_FACTOR_METHODS` /
    `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` set to methods they hold, where the methods are the
    problem) and restart; repair the setting in the admin app; remove the variables and restart, so
    that the admin app requires a second factor again and the stored values apply.
  - **Upgrading** to the sign-in requirement (migrations 00003 and 00004): the stored
    `second_factors` and `passkey_sign_in` are carried over (an empty list as Required off with both
    methods; any other as Required on, its methods without `mail`, and `mail_fallback` on exactly
    where it named `mail`; `passkey_sign_in` as `passkey_first_factor`); sessions and grants are
    kept. Replace the former variables and file keys first (table above). Make sure every
    administrator holds a factor that counts for the admin app, which now requires one; if the floor
    is off, set `require_second_factor` on the clients that should keep requiring one.
  - **Upgrading** to the switches (migration 00028 of the old series; no upgrade path): dropped
    `settings.sign_in` and ended every session and grant.
  - **Upgrading** to the earlier one sign-in setting (migration 00023, no upgrade path): it
    dropped `require_mfa`, `require_passkey`, the four passkey uses, the override flags and every
    per-client sign-in and sign-up column, and ended every session and grant. `/api/clients/{id}/policy`
    is gone.
- **Sign-up** (migration 00016, the same `settings` table). "Allow sign-up", "Require approval" and
  "Sign-up folder" are server-wide settings beside the sign-in setting (Settings › Sign-in,
  `/api/policy`); there is no per-client sign-up. Sign-up is open exactly when "Allow sign-up" is
  on **and** the sign-up folder exists: with no folder, or a deleted one, nobody can sign up.
  Setting a folder needs `create` on it.
  - **What a new user can reach.** Sign-up writes no ACL entry and no membership: a new user holds
    exactly what the sign-up folder and the folders above it hold as principals, ACL entries and
    client admission alike. The Sign-up section shows the clients admitting them as "Users who sign
    up can sign in to: …".
  - **The link.** `/signup` mails a link valid for 24 hours; no account exists before it is used,
    and the address is never looked up at submit. Opening the link creates nothing (mail gateways
    scan links): only "Create account" with the password chosen at sign-up does. At most 30
    verification mails a minute are sent in total; beyond that the form answers as always and a
    warning is logged (without the address).
  - **Approval.** With "Require approval", the account awaits approval: it cannot sign in (its
    owner is told so after the right password) or set a new password by code. The approvers are the active
    holders of `write` on the new user (recursive `write` on the sign-up folder or above), with no
    cap on recipients, each mailed at most once an hour; when nobody holds it, a warning
    `signup awaits approval, no approver` is logged. Mail is not retried: the Users list's
    "Awaiting approval" filter is the fallback. Approve on the user's page (needs `write`); the user
    is then mailed that they may sign in. **Reject** = delete the user (the same link cannot create
    it again, but the person may sign up anew); **block** = disable the user, which keeps the
    username and email taken.
- **Preconfigured settings** (`IDP_SETTINGS_FILE`, `IDP_SETTING_*`; no migration). The sign-in and
  sign-up settings and any theme field, the default's and per client (theme only, by client id, in
  the file only), can be fixed
  by configuration. A configured value is **authoritative**: it applies wherever the setting is read,
  the admin app shows the field locked with its source ("Set by the settings file", "Set by
  configuration (IDP_SETTING_ACCENT)"), and the admin API refuses to change it (409 `configured`).
  - **Read once, at start.** A changed file, image or variable applies after a restart. Images are
    read from absolute paths and normalised like uploads (PNG, JPEG or WebP, at most 2 MiB), then
    held in memory.
  - **What stops the start**: a file that is missing, unreadable, not a regular file or over
    64 KiB; invalid YAML or more than one document; an unknown or duplicate key, `null`, a boolean
    other than `true`/`false`, anchors, aliases, merge keys or tags; any value or image the admin API
    would refuse; a malformed client id or folder path, `idp-admin`; a removed sign-in key or a sign-in or sign-up
    key under a client; the former `second_factors` / `passkey_sign_in` (with their replacement spelled
    out); a client theme field that the configured `theme_overridable` does not let
    clients override. Messages name the key and its line,
    never the file's content.
  - **What only warns**: a client id that names no client (its entry is skipped) and a folder path
    that names no folder (sign-up stays closed; the stored folder does not take its
    place). Both are resolved once at start: a client created or a folder renamed later is picked up
    at the next restart.
  - **Stored values are kept.** Nothing is written to the database at start and nothing is deleted;
    a configured field hides its stored value, which applies again once the field leaves the
    configuration (possibly a stale one). The start's log line `settings configured` lists the
    configured fields per scope, so two logs show what was released.
  - **Nothing is audited**: configuration is the deployment, not an action through idp; keep its
    history with the deployment's files.
  - **Configured second-factor methods apply to the administration at once**, as stored ones do:
    `IDP_SETTING_SECOND_FACTOR_METHODS=passkey` or `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS=passkey`
    keeps administrators without a passkey out of the admin app from the next start, and nobody can
    change it in the app. The admin app's page links into a sign-in that adds a passkey; otherwise
    change the configuration and restart. A configuration that leaves the server's or the admin
    app's requirement unmeetable (a second factor required, but no method, no passkey alone and no
    mail fallback, or admin app methods none of the server's) refuses the start, naming the
    configured variables, rather than starting with nobody able to get in.
- **Delegation advice.** The meanings of the permissions make some grants stronger than they look:
  - `members` on a group is as strong as the group: the holder can add themselves. Delegate it only
    on groups whose rights the delegate may have.
  - `write` + `credentials` on a user is taking the account over: delete its password, remove its
    second factors, change its email, then sign in by code at the new address. The old address is
    mailed at each step, but nothing stops it; watch `user.password.remove`, `user.mfa.*.remove`,
    `user.update` and `user.password.set` `{"via":"code"}`.
  - `create` in a folder (or `admin` on a user plus `create` on a destination) hands out whatever
    that folder and its ancestors hold as principals: a new user created there counts as a member
    of them. Grant folders as principals only rights that everyone who may create in them may have.
  - A non-recursive `create` lets one create objects in the folder but not read or manage them
    afterwards (a drop box); grant `create` recursively, or with other recursive rights, to whoever
    should also manage what they create.
  - Read extends to the folders above, so a delegate may name them as principals: `acl` on a folder
    lets the holder grant rights on it to the folders above it (the root folder: everybody), and
    `write` on a client lets the holder admit them under "Who may sign in" (the root folder admits
    everybody).
- **No administrator left** (the root `admin` entry revoked, `admins` emptied or deleted, the last
  administrator disabled): nothing in idp prevents it, and the bootstrap runs only on an empty
  directory. Recover in SQL by granting a known, enabled user `admin` on the root, recursively
  (`TRUE` instead of `1` on PostgreSQL):
  `INSERT INTO acl_entries (id, target_id, inherit, principal_id, permission, created_at,
  updated_at) VALUES ('<new uuid>', '00000000-0000-0000-0000-000000000001', 1, '<user id>', 'admin',
  CURRENT_TIMESTAMP, CURRENT_TIMESTAMP);`
- **Signing keys** (RSA-2048, rotated every 30 days on a schedule every replica computes from the
  clock) are stored encrypted under `IDP_KEY_ENCRYPTION_KEY`, which therefore protects them as well:
  back it up. idp refuses to start when the current key does not decrypt (the message names the key
  and the key-encryption-key id it was made under). If the key encryption key is lost: run
  `DELETE FROM signing_keys;` and start; idp makes a new key, clients fetch the new JWKS when they meet
  its unknown key id, and refresh tokens keep working (they are stored as hashes, not encrypted).
  Never delete the rows because one replica was started with a wrong key: fix that replica's setting.
- **`email_verified`** is the user's flag: true once a sign-up link or a code mailed at sign-in
  (a sign-in code, or the confirm code after the password) proved the current address receives
  mail; false after every change of the address (only administrators change it).
  A sign-in of an unverified user creates no session until the address is verified, and
  "Forgot your password?" mails only verified addresses. Nobody can set the flag by hand.
- **A user locked out of their second factor** (lost device and recovery codes): after verifying who
  they are, an administrator holding `credentials` on them removes their second factors
  (`DELETE /api/users/{id}/mfa`, audited); they then sign in with their password alone.

## Demo relying party image (not for production)

`harbor.rand0m.me/public/picoidp-rp:<tag>` and `:latest`, built by `TARGET=rp deployment/build.sh`
(same knobs and tags as above; CI builds and releases it beside picoidp): distroless static, nonroot (65532), entrypoint
`/rp` (`backend/cmd/rp`), plus the seed as `/seed` (`backend/scripts/seed`). For demo stacks that
share the idp's SQLite volume; it writes to the idp's database directly.

**`/rp`** registers itself as the client `RP_CLIENT_ID` at start (creates it if missing, admitting
the root folder; otherwise keeps who may sign in), points its redirect URI at `RP_URL/callback` and
its post-logout URI at `RP_URL/`, and rotates the client secret, kept in memory only: run one
instance per client id. Its look follows the client id: `wiki` a company wiki (groups shown as
roles), `crm` a sales pipeline, anything else (`dev-rp`) the token inspector. Each page keeps the
technical view in a "What the app received" panel. No scripts, no external assets; strict CSP.

| Variable | |
|---|---|
| `RP_ISSUER` | required: the idp's base URL (`IDP_BASE_URL`), checked against `iss` |
| `RP_URL` | required: this app's own public URL, no trailing slash |
| `RP_BACKCHANNEL_URL` | where token, JWKS, userinfo and revocation calls go, e.g. `http://idp:8080` (default `RP_ISSUER`) |
| `RP_CLIENT_ID` | default `dev-rp` |
| `RP_NAME`, `RP_ACCENT` | optional: display name; accent colour as `#rgb` or `#rrggbb` |
| `IDP_DATABASE_URL` | default `sqlite:/data/idp.db` |
| `RP_LISTEN_ADDR` | default `:8080` |

**`/seed`** adds the sample directory (25 people, groups, grants, the clients `wiki` and `crm` with
their themes). The idp must have migrated and
bootstrapped the database first. Rerunnable: what exists is left as it is.

```sh
docker run --rm --entrypoint /seed -v <volume>:/data \
  -e SEED_DOMAIN=example.org -e SEED_PASSWORD=… -e IDP_PASSWORD_PEPPER=… \
  harbor.rand0m.me/public/picoidp-rp:<tag>
```

- `IDP_DATABASE_URL`: default `sqlite:/data/idp.db`.
- `SEED_DOMAIN`: the people's email domain (`<username>@SEED_DOMAIN`).
- `SEED_PASSWORD` (optional): every seeded person and every direct member of `admins` (the bootstrap
  admin) gets this password and a verified email, so they sign in without a mail round trip. It must
  be at least 8 characters and not equal (ignoring case) any of their usernames, emails or email
  local parts; the seed refuses it otherwise, before writing anything. Unset: nobody gets a password.
  With it, the dev-only test account `e2e-admin` is not created: the bootstrap admin administers.
- `SEED_PASSWORD_<USERNAME>` (optional, needs `SEED_PASSWORD`): that user's own password instead, e.g.
  `SEED_PASSWORD_ADMIN`, `SEED_PASSWORD_ALICE` (the username upper-cased). Same rule; a variable naming
  nobody the seed sets a password on is refused.
- `IDP_PASSWORD_PEPPER`: required with `SEED_PASSWORD`, and exactly the idp's, or no password works.
  `IDP_KEY_ENCRYPTION_KEY` is not needed.
