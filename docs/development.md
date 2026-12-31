# Local development

Everything runs through one script, `development/dev`. It works from any directory.
How the backend fits together: [`docs/architecture/index.html`](architecture/index.html) (open it in a browser; a still image: [light](architecture/architecture-light.webp), [dark](architecture/architecture-dark.webp)).
How PicoIDP compares with nine other self-hosted identity providers, with sources for every cell: [`docs/comparison/index.html`](comparison/index.html).

```sh
development/dev up        # start the stack; first start builds the dev image and compiles
development/dev status    # services, health, and where to reach them
development/dev logs idp -f
development/dev db        # a shell on the current development database (sqlite3, psql or mariadb)
development/dev test      # backend/scripts/test.sh on all three databases, exactly as CI runs it; --race: with the race detector
development/dev check     # backend/scripts/check.sh (gofmt, vet, static build, migration parity, mod tidy)
development/dev ui-check  # frontend/scripts/check.sh (ng build and ng test of both apps, astro build of the docs), as CI runs it
development/dev seed      # add the sample directory (below); rerunnable
development/dev down      # stop, keep data;  reset: also delete the current database's data
```

On first `up` it copies `development/.env.example` to `development/.env` (git-ignored) and builds the
local Go dev image `idp-go-dev` (`development/go-dev/Dockerfile`: golang + air + gcc for `-race` +
the sqlite3 shell). Later `up`s append any setting new in `.env.example` to your `.env`.

## Choosing the database

`DEV_DB` in `development/.env` is `sqlite` (the default), `postgres` or `mariadb`. `dev` turns it into
a compose profile (which database service runs) and the `IDP_DATABASE_URL` the idp service gets:

| `DEV_DB` | Compose profile | `IDP_DATABASE_URL` |
|---|---|---|
| `sqlite` | none | `sqlite:/app/development/data/sqlite/idp.db` (the repository is mounted at `/app`) |
| `postgres` | `postgres` | `postgres://idp:idp@postgres:5432/idp?sslmode=disable` |
| `mariadb` | `mariadb` | `mysql://idp:idp@mariadb:3306/idp` (switched to `utf8mb4_nopad_bin` by `development/mariadb/init.sh` on first start) |

Change it, then `development/dev up`: compose recreates the idp service with the new URL. Each value is
its own data set; nothing is copied between databases. `dev reset` deletes the data of the current one
only (`development/data/sqlite/`, or the `idp_postgres` / `idp_mariadb` volume). `dev down` stops every
database, whichever `DEV_DB` started it.

**After pulling 0.3.0 (object-query):** the migrations restarted with one baseline, and a database
created by 0.2.x or earlier is refused at start ("database was created by PicoIDP 0.2.x or earlier").
Run `development/dev reset` once for each `DEV_DB` you use, then `development/dev up` and
`development/dev seed`.

SQLite is the default because it needs no extra container and is what most small deployments run.
It serialises writers, which is fine for one instance; deployments that need more run PostgreSQL.

## Services

| Service | Port (127.0.0.1) | What |
|---|---|---|
| `idp` | 8380 | `backend/cmd/idp`, hot-reloaded by air (`development/air/idp.toml`) |
| `profile-ui` | 4420 | `ng serve profile`: the profile app with hot reload, behind Traefik at `www.…/profile` |
| `admin-ui` | 4410 | `ng serve admin`: the admin app with hot reload, behind Traefik at `admin.…/admin` |
| `docs` | 4430 | `astro dev`: the documentation site with live reload, behind Traefik at `www.…/docs` (below) |
| `mailpit` | 8390 (inbox), 8392 (SMTP) | catches every email idp sends (`IDP_SMTP_URL=smtp://mailpit:1025?tls=none`) |
| `postgres` | 5462 | profile `postgres`, development database (named volume) |
| `mariadb` | 3316 | profile `mariadb`, development database (named volume) |
| `postgres-test`, `mariadb-test` | 5463, 3317 | profile `tools`, tmpfs, durability off, 500 connections; started by `dev test` only |
| `rp` | none (Traefik only) | always started: the development relying party at `https://rp.$BASE_DOMAIN` |
| `wiki` | none (Traefik only) | always started: the same RP as client `wiki` at `https://wiki.$BASE_DOMAIN` |
| `tools` | none | profile `tools`: one-off runs of `backend/scripts/*.sh` (and `sqlite3` for `dev db`) |
| `traefik` | :443, dashboard 127.0.0.1:8395 | `https://www.$BASE_DOMAIN` |

Ports avoid katalog's (82xx, 5452/5453, 8295). Traefik's :443 is the same as katalog's and the
owner's other stacks; the stacks are never run at the same time.

### How hot reload works

The idp service runs on the `x-go-service` anchor: as your user, repository mounted at `/app`, working
directory `/app/backend`, Go module and build caches in `~/.cache/idp/` (outside the repo, so neither
committed nor watched).

air watches `cmd`, `internal` and `migrations` (`.go` and `.sql`). A save rebuilds and restarts the
binary, which migrates on start, so a new migration file is applied on save. `stop_on_error = false`
keeps the last good build running while a save doesn't compile; `send_interrupt = true` with
`kill_delay = 6s` (above `IDP_SHUTDOWN_GRACE=5s`) lets the process drain as in production.

The healthcheck (`/readyz`) uses `start_period: 300s` with `start_interval: 2s`: the first start
compiles, and probes during that window don't count as failures.

## Signing in

`dev up` generates `IDP_PASSWORD_PEPPER` once into `development/.env` (never committed); changing it
later makes every dev password stop working. A fresh database gets the administrator `admin`
(`admin@$BASE_DOMAIN`), who has no password yet: the idp mails a welcome (no secret) on that
first start. Sign in at https://www.$BASE_DOMAIN/login as `admin`: "Check your email" asks for the
code mailed to mailpit (https://mail.$BASE_DOMAIN), then you choose a password; this also verifies
`admin`'s address. Until `admin` has a password this works every time, nothing expires. Later,
"Forgot your password?" with `admin` mails a code the same way (the address is verified by then).

`dev up` likewise generates `IDP_KEY_ENCRYPTION_KEY` once (it encrypts TOTP secrets and keys the
recovery codes; changing it makes both stop working). Second factors are added in the sign-in itself,
when it asks for one, never in the profile app (which links only `/login?enrol=password` and `…=proof`). Passkeys work only on `https://www.$BASE_DOMAIN`, the host of `IDP_BASE_URL`: WebAuthn binds
them to that host name, so the `www.idp.localhost` alias cannot create or use them.

How users sign in is one server-wide setting (admin app, Settings › Sign-in), the floor every
application starts from: `second_factor_required` (built-in on), `second_factor_methods`, any of
`totp`, `passkey` (built-in both), `second_factor_user_verification` (a passkey counts only with a
PIN or biometric, built-in off), `mail_fallback` (a mailed code for users holding nothing that
counts, built-in off) and "Passkey alone" (`passkey_first_factor`, built-in off). Off, every passkey
counts only after the password and the sign-in pages show no passkey button; on, a passkey with user
verification signs in alone and counts as both factors. A client may tighten the floor (admin app,
the client's "Sign-in requirement"), and the admin app has its own section, Settings › Admin app,
requiring a second factor whatever the floor says. Mail codes land in mailpit. Each sign-in stores
the kinds of factor it proved on the session and its grants, judged against the target's requirement
as it is now. A session that does not meet it (or has no second factor when the client sent
`acr_values=mfa` and the user holds one) is sent to `/login/mfa?return=…` (the step-up) to prove a factor it holds, or,
holding none that counts, offered `/login?enrol=second-factor&return=…` to add one; My profile
follows the floor. The tests use the
software authenticator in `backend/internal/auth/authtest`. `IDP_PASSKEY_LEVEL` and the old
`IDP_SETTING_REQUIRE_*` / `IDP_SETTING_PASSKEY_KEY*` variables and `IDP_SETTING_SIGN_IN` are gone:
remove them from an old `development/.env` (a removed `IDP_SETTING_*` with a value stops the start,
and so do `IDP_SETTING_SECOND_FACTORS` and `IDP_SETTING_PASSKEY_SIGN_IN`). Their replacements:
`deploy/README.md`.

The idp trusts `X-Forwarded-For` from the private ranges (`IDP_TRUSTED_PROXIES`), so the sign-in
throttle and the session list in the profile app see the browser's address behind Traefik. Once signed
in, `/` takes you to the profile app at https://www.$BASE_DOMAIN/profile/.

## The admin host

The dev stack runs the separate-host layout: `IDP_ADMIN_URL` is `https://admin.$BASE_DOMAIN`, where the
admin app (`/admin/`) and the admin API (`/api/…` except `/api/me/…`) live; the base host
(`www.`) answers 404 for the admin API and redirects `/admin…` there. Cookies are host-only, so
`admin.` signs in like any application: opening https://admin.$BASE_DOMAIN/admin/ goes through
`/admin/login` on `admin.`, the authorization endpoint on `www.` (with the built-in client `idp-admin`,
which is not a directory object) and back to `/admin/login/callback`, which sets `__Host-idp_admin`.
The admin app is an application of its own (sessions per application): without a session for
`idp-admin` in the browser the authorization shows the sign-in page, even when My profile is signed in;
with one proved within the last 5 minutes it is a few redirects without a form, later it asks to
confirm it's you first. "Sign out" in the admin app (`POST /admin/logout`) ends the admin session and
the admin app's session and redirects to `/admin/login`; My profile stays signed in, and signing out
of My profile leaves the administration alone.

In the dev stack `admin.$BASE_DOMAIN/admin…` is served by `admin-ui` (`ng serve admin`, live reload),
except `/admin/login…` and `/admin/logout`; those and the rest of `admin.` (`/api`, `/avatars`) are
served by the idp. `ng serve` has no session gate: signed out, the app shell flashes up, its
`GET /api/session` answers 401 and the app sends the browser to `/admin/login`. The profile app shows
"Administration" (to `https://admin.$BASE_DOMAIN/admin/`) to every user holding an ACL entry.

**Trying the one-host layout.** Comment out `IDP_ADMIN_URL` in the `idp` service of
`development/docker-compose.yml`, build the admin app (`development/dev ui-check`, or
`ng build admin` in `frontend/`) and run `development/dev up`, which recreates the idp service. https://www.$BASE_DOMAIN/admin/ is then the embedded build served by the binary, entered the same
way through `/admin/login` on `www.` (there is no `ng serve` route for `/admin` on `www.`).

## Sample directory: `dev seed`

`SEED_PLAN=duckwalking development/dev seed` seeds a sports club instead of the ACME directory below (a board,
coaches, a junior squad, adult members and volunteers); the default, `acme`, is what the tests and the dev clients use.

`development/dev seed` runs `backend/scripts/seed` (a dev-only Go program, never in the release image)
against the current development database. Start the idp once first (`dev up`): the seed neither
migrates nor bootstraps, and stops with "start the idp first (no group admins)" otherwise. It adds:

- folders `staff/{engineering, sales, support, hr, finance}` and `contractors`;
- 25 people, `<username>@$BASE_DOMAIN`: eight in engineering (alice, bob, frank, grace, heidi, ivan,
  judy, mallory), five in sales (carol, dave, erin, niaj, olivia), four in support (peggy, rupert,
  sybil, trent), uma and victor in hr, walter and xena in finance, the contractors yusuf (expires
  2027-03-31), zoe (2027-06-30) and quentin, and the test account `e2e-admin` in the root folder,
  a member of `admins`;
- one group per department with its people, `eng-admins` (bob, frank, alice until 2027-01-31),
  `oncall` and `wiki-editors` (zoe until 2027-02-28);
- ACL entries: each department group `read` on its folder; `support` `credentials` on `staff`; uma
  `write` on `staff`; ivan `members` on the groups `engineering` and `eng-admins`; walter `read` on
  the root folder; `eng-admins` `write` and `credentials` on `staff/engineering` (all recursive but
  ivan's);
- the clients `wiki` (admitting the folder `staff` and `wiki-editors`) and `crm` (`sales`,
  `finance`), whose secrets are never shown: there are no such applications in the dev stack;
- login themes: the default (ACME, "Sign in to ACME", "Use your company account.", blue, a drawn
  logo), `crm` ("Sign in to Sales CRM", orange, its own logo) and `wiki` (a gradient background).
  See them at `/login?return=/oauth2/authorize?client_id=crm` (or `wiki`), and plain `/login`;
  edit them in the admin app at `/admin/settings` (the default) and on the Theming tab of `crm` and
  `wiki`. A theme that has anything set is left as it is.
- sign-up: an empty folder `signups` at the root, the server-wide sign-up settings with "Allow
  sign-up" and "Require approval" on and `signups` as the sign-up folder (left as they are if
  anything is stored already), and uma `write` on `signups` (recursive), so uma
  approves (as do `admin` and `e2e-admin` through `admins`). Try it: open
  `/login?return=/oauth2/authorize?client_id=wiki`, follow "Create account", fill the form,
  open the verification mail in mailpit (https://mail.$BASE_DOMAIN), follow its link and choose a
  password, then
  find the approval mail to uma and approve on the user's page in the admin app (Users → "Awaiting
  approval"). wiki still refuses the new user on purpose: its "Who may sign in" (`staff`,
  `wiki-editors`) does not admit `signups` (Settings › Sign-in lists the clients that do); add
  `signups` there to let sign-ups in. The seed leaves the second factors at their built-in,
  `totp` and `passkey`; change them on `/admin/settings` or through `PATCH /api/policy`.

**Rerunning** is safe: whatever exists (looked up by username, group name, client id, folder name) is
used where it is and left unchanged, existing memberships, entries and admissions are skipped, and a
second run creates nothing. Every write is audited as `system`. The last line counts what was created
and what existed.

**Signing in.** Without `SEED_PASSWORD` (below) the seed sets no password, and its users' addresses are not verified; for 7 days
after seeding they may receive sign-in codes. Sign in as the user, take the code from mailpit
(https://mail.$BASE_DOMAIN) and choose a password; the code verifies the address too. After the 7
days, sign in as `admin`, open the user's page and use **Send sign-in** first. Accounts worth trying in the
admin app:

| Account | What it shows |
|---|---|
| `e2e-admin` | a full administrator (`admins`: `admin` on the root folder) |
| bob | a delegated administrator without `acl` (`write`, `credentials` on engineering through `eng-admins`) |
| ivan | `members` on two groups only |
| walter | an auditor: `read` on everything |
| peggy (or any support member) | `credentials` across `staff` |

**Signing in with a password.** `SEED_PASSWORD=… development/dev seed` gives every seeded person
and the admins' direct members (the bootstrap admin) that password and marks their email verified;
`dev seed` passes the idp's `IDP_PASSWORD_PEPPER` from `development/.env` along. The password must
pass the idp's rule for every one of them (not a username or email), or the seed stops before
writing anything.

## Preconfigured settings

Theme, sign-in and sign-up settings can be fixed by configuration (deploy/README.md,
"Preconfigured settings"). The idp service passes two variables from `development/.env`, both empty
by default (nothing configured): `IDP_SETTINGS_FILE`, `IDP_SETTING_SECOND_FACTOR_METHODS` and
`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR`. To try them, set them in `.env`:

```sh
IDP_SETTINGS_FILE=/app/deploy/settings.example.yaml   # the repository is mounted at /app
IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]   # YAML, as in the settings file
```

and run `development/dev up`, which recreates the idp service. The start log shows a line
`settings configured` with the configured fields per scope, and a warning per client id or folder
path that names nothing. On `/admin/settings` the configured rows show a lock and "Set by configuration"; the
admin API answers 409 `configured` to a change. Uncomment the example's `clients:` block (it uses the
seed's `crm`) to see a client's configured fields; copy the file elsewhere under the repository to
experiment without touching the example. Other `IDP_SETTING_*` variables (`IDP_SETTING_ACCENT`, …)
are tried by adding them to the idp service's `environment` in `development/docker-compose.yml` by
hand. Mind that configured methods apply to the admin app at once, and that the idp refuses to
start when the configuration leaves the server's or the admin app's requirement unmeetable. The way
back if a setting locks you out of the admin app is `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`
(with `IDP_SETTING_SECOND_FACTOR_METHODS` set to what you hold where the methods are the problem).

**The seed does not see the configuration.** It runs as its own program on the store, without the
idp's configuration, so it is never refused: what it writes to a configured field is stored and stays
hidden behind the configured value until the configuration drops that field.

## Trying OIDC: the development relying party

`development/dev up` always starts `backend/cmd/rp`, a tiny OpenID Connect client, at
https://rp.$BASE_DOMAIN (it compiles first; `dev logs rp`). At start it registers itself in the
development database as the confidential client `dev-rp` (in the root folder and admitting the root
folder, so every active user may sign in; redirect URI `https://rp.$BASE_DOMAIN/callback`, all three
grant types, launch URL `https://rp.$BASE_DOMAIN/`) and rotates its secret, which it keeps in memory only. It therefore also
appears under My apps in the profile app.

It also starts a second instance of the same program as the seed's client `wiki`
(`RP_CLIENT_ID=wiki`), at https://wiki.$BASE_DOMAIN: not a wiki, just an application behind
`wiki` so its sign-up can be tried end to end. At start it points `wiki`'s redirect, logout and
launch URLs at https://wiki.$BASE_DOMAIN and rotates its secret; `wiki`'s "Who may sign in" stays as
the seed left it.

Its page offers "Sign in" (plain, `prompt=login`, `acr_values=mfa`, `offline_access`), "Refresh",
"Revoke" and "Sign out (RP-initiated)", and shows the ID token's and access token's claims and the
userinfo answer. It checks the ID token itself (signature against the JWKS, `iss`, `aud`, `exp`,
`nonce`), independently of the provider's code. Browser redirects go to `https://www.$BASE_DOMAIN`;
the token, JWKS, userinfo and revocation calls go to `http://idp:8080` on the compose network, because
inside a container `www.$BASE_DOMAIN` resolves to the container itself. `dev down` stops it too.

The provider's endpoints: discovery at `/.well-known/openid-configuration`, the rest under `/oauth2/`.
Signing keys are created at the idp's start (encrypted under `IDP_KEY_ENCRYPTION_KEY`).

## Traefik and the certificate

`BASE_DOMAIN` in `development/.env` (default `test.acmealias.org`) is the only place the domain is
written down; `IDP_BASE_URL` is `https://www.$BASE_DOMAIN` and `IDP_ADMIN_URL` `https://admin.$BASE_DOMAIN`. Its wildcard resolves to 127.0.0.1, so
no `/etc/hosts` entries are needed. The apex has no DNS record, so there is no apex redirect.

| Host | Service |
|---|---|
| `www.$BASE_DOMAIN` | idp (everything), except `/profile…`: profile-ui (`ng serve`) |
| `admin.$BASE_DOMAIN` | idp: the admin API and the admin sign-in; `/admin…`: admin-ui (`ng serve`) |
| `mail.$BASE_DOMAIN` | mailpit's inbox |
| `www.idp.localhost` | the same as www, for browser automation (Chromium resolves `*.localhost` without DNS; Traefik's self-signed default certificate, so ignore certificate errors) |

Routing is on docker labels in `development/docker-compose.yml`: Traefik reads them through the docker
socket and reaches the containers on the compose network. Labels, not a dynamic file, because the file
provider does not interpolate `${BASE_DOMAIN}` and labels do. After a change to the compose file (a
new router, say), run `development/dev up`: it recreates the services whose definition changed, and
until then the old routes stay (a missing `idp-admin-entry` router leaves `/admin/login` to `ng serve`).

The certificate is one Let's Encrypt certificate for `$BASE_DOMAIN` plus `*.$BASE_DOMAIN`, via DNS-01
with lego's `httpreq` provider, requested once by the default TLS store on the traefik container's
labels. Routers only say `tls=true`. `_acme-challenge.$BASE_DOMAIN` is delegated to the httpreq
endpoint. The reasoning is in `development/traefik/traefik.yml`.

The credentials go in `development/traefik.env` (git-ignored; copy `traefik.env.example`). Without that
file Traefik still routes, on a self-signed certificate. The issued certificate is kept in
`development/data/traefik/acme.json`, so it is requested once, not on every start. Let's Encrypt allows
5 duplicates per identical name set per week; while iterating on the ACME config, use the staging CA
(commented line in `traefik.yml`).

## Backend tests

`development/dev test` starts `postgres-test` and `mariadb-test` and runs `backend/scripts/test.sh`
(`go test -count=1 ./...`) in the `tools` container. CI runs the same script in three parallel jobs,
one per database: `backend:test:sqlite`, `backend:test:postgres` (a `postgres:17-alpine` service) and
`backend:test:mysql` (`mariadb:11`), each with `IDP_TEST_DIALECTS` set to its database. Every job
runs every package; those without a database take seconds.

- **The race detector runs for releases.** `development/dev test --race` (`test.sh --race`) adds
  `-race`; CI runs that only in a release tag's pipeline (`backend:race`, before the images are
  named). It is several times slower, mostly because the pure-Go SQLite runs instrumented too, which
  is why merge requests and main go without it.

- **Every store test on every database.** `dbtest.Each(t, func(t *testing.T, db *gorm.DB) {…})`
  (`backend/internal/db/dbtest`) runs its function as subtests `sqlite`, `postgres` and `mysql`, so a
  failure reads `TestCreateUser/mysql`. Each gets a fresh, migrated database: a file in `t.TempDir()`,
  or `CREATE DATABASE idp_t_<random>` on the server named by `IDP_TEST_POSTGRES_URL` /
  `IDP_TEST_MYSQL_URL` (MariaDB with `utf8mb4_nopad_bin`), dropped when the test ends.
  `IDP_TEST_DIALECTS` (a comma list, e.g. `sqlite,postgres`) runs only those subtests.
- **Migrated once per package.** The migrations run once per test binary and database, not per test:
  a SQLite test gets a copy of a migrated file, a PostgreSQL test `CREATE DATABASE … TEMPLATE
  idp_tmpl_<unix time>_<random>`. MariaDB has no template databases and migrates each one (about
  40 ms). With no hook at the end of a test binary, every run drops the templates of earlier runs
  that are older than an hour.
- **Cheap password hashing.** The packages that hash call `auth.UseTestHashCost()` from a
  `hashcost_test.go` (one pass of Argon2id over 64 KiB instead of two over 19 MiB);
  `auth.TestHasher` keeps the production cost, and `check.sh` refuses any caller outside a test file.
- **`IDP_TEST_REQUIRE=postgres,mysql`** (set by `dev test` and CI) turns an unset server URL into a
  failure. A plain `go test ./...` in `backend/` without any of these variables runs every test on
  SQLite and skips the rest, which keeps quick local checks quick.
- **Connections.** Each test opens a pool of up to 4 and packages run in parallel, so both test servers
  allow 500 connections.
- **Conventions** for migrations and stores (UUIDs, UTC microsecond timestamps, `db.Key` for
  case-insensitive uniqueness, consume-once updates, identifiers) are in
  `backend/migrations/README.md`; the harness self-test (`internal/db/dbtest/dbtest_test.go`) checks
  each of them on all three databases.

## Structural checks

`development/dev check` runs `backend/scripts/check.sh`: `gofmt -l` must print nothing, `go vet`, the
release build with `CGO_ENABLED=0` (SQLite is pure Go, so one static binary serves all three
databases), the migration parity test (`go test ./migrations/`: the three dialect directories must hold
the same file names), `go mod tidy -diff` and the Go licence texts: `go run ./internal/notices/gen
-check` fails when `backend/internal/notices/go-modules.txt` no longer matches the modules `cmd/idp`
compiles, or when a module's licence is not recognised. After a Go dependency change, run
`go generate ./internal/notices` in `backend/` with an official Go distribution (the tools container,
the `golang` images; the generator reads `$(go env GOROOT)/LICENSE`, which some distribution packages,
Fedora's among them, move elsewhere, and then fails saying so) and commit `go-modules.txt`, or
`dev check` fails.

Adding a logo to the admin app's catalogue: see `frontend/projects/admin/src/app/app-logos/NOTICE.md`.

## Releasing a minor version

A minor release N.M.0 starts its migrations from one baseline per dialect: the migrations up to the
last (N.M-1).x are folded into it, and upgrading to N.M requires (N.M-1).x. Fold them before tagging,
as `backend/migrations/README.md` ("Folding the migrations at a minor release") describes, and verify
the fold with `TestBaselineFold` on all three databases.

## The frontend

`frontend/` is one Angular workspace (`angular.json`) with the apps `profile` and `admin` and a kit in
`projects/idp-shared/src` (tokens, base and form styles, tabs, theme, lucide icons, the top bar, avatar, the
401 interceptor and the API error shape),
trimmed from katalog's and compiled into each app through the `@idp/shared` path alias and the SCSS
include path; it is source, not a library.

- **Dev loop.** `dev up` starts `profile-ui` (`node:24-bookworm-slim`, `ng serve profile` on 4420)
  and `admin-ui` (`ng serve admin` on 4410). Traefik routes `https://www.$BASE_DOMAIN/profile…` to the
  first and `https://admin.$BASE_DOMAIN/admin…` to the second (priority 100) and everything else,
  `/api` and `/login` included, to the idp, so each app runs on its real origin with the real cookie.
  `ng serve` has no session gate: signed out, the app's first `/api/me` call answers 401 and the app
  sends the browser to `/login`. `node_modules` and the npm and Angular caches live in
  `development/data/ui/` (pre-created by `dev` as you), shared by both services; each runs `npm ci`
  itself when `package-lock.json` is newer than the last install, under `flock` on
  `/cache/npm/install.lock` so that only one installs (`dev ui-check` takes the same lock). After a
  lockfile change the install replaces `node_modules` under a running `ng serve`: restart
  `profile-ui` and `admin-ui` then.
- **Build and embedding.** `ng build profile` and `ng build admin` write
  `backend/internal/spa/dist/<app>/` (git-ignored except `dist/.gitkeep`), which `backend/internal/spa`
  embeds with `//go:embed all:dist`. One admin build serves both layouts. A binary built without them
  still compiles and answers `/profile/` and `/admin/` with 503, so the Go checks and tests never need
  Node. The release image is built by `deploy/build.sh`, which runs `ng build` on the build machine before compiling. Air ignores
  `internal/spa/dist`, so a local `ng build` does not restart the dev binary; it does not reload the
  embedded build either (restart the idp service to serve a new local build on port 8380).
- **Fonts.** The apps bundle no font: they link the idp's `/static/fonts/fonts.css`, as the sign-in
  pages and the docs do. `backend/internal/web/static/fonts/` is generated from the
  `@fontsource-variable/*` packages by `npm run fonts` (in `frontend/`, `scripts/fonts.mjs`) and
  committed, so a binary built without Node still has its fonts; run it after bumping a font package.
  `ui-check` fails when the directory differs from a fresh generation.
- **Translations.** Every text of the sign-in pages, the emails and both apps lives in `i18n/<language>/`
  at the repository root (`i18n/README.md`). The backend's catalogs, mail templates and `languages.go` are generated and committed, so the Go
  build needs no Node. The frontend apps' translation generator is not in the tree while the UI is rebuilt on
  pico-uikit; the apps use English texts until the catalogue is wired back in.
- **Reference page.** Not in the stack: `cd frontend && npx ng serve reference` (port 4440) serves the shared components
  with fixed sample data (`frontend/projects/reference/`). `development/dev ui-check` screenshots that running page, so
  start it first. It is never built into the apps.
- **Checks.** `development/dev ui-check` runs `frontend/scripts/check.sh` (`npm ci` when needed, the translations' and the fonts' freshness,
  `ng build` and `ng test --watch=false` (vitest) of both apps) in the profile-ui image; CI's
  `frontend:check` job runs the same script.

## The documentation site

`docs/site/` is a plain Astro project (one dependency, `astro`, pinned; its own `package-lock.json`)
that builds the documentation from the Markdown in `docs/public/`, the one folder of pages for everybody
who uses, administers or runs PicoIDP. The binary embeds the build and serves it at `/docs/` on the base
host, public, under a CSP without scripts or inline styles (openspec change `docs-users-folder`, which
replaced the two folders `docs/public` and `docs/admin`).

- **Content contract.** A page is `docs/public/<name>.md`, flat, its name lower-case letters, digits and
  hyphens; its URL `/docs/<name>/`. The first line is the title, `# Title`; there is no front matter. The
  menu is `docs/public/README.md`: its `##` headings are the groups, its list entries the pages, each as
  `- [Title](name.md): description`. Every page is named there once. Plain Markdown with GFM tables, task
  lists and fenced code. Links between pages are file links, `[Remember me](signing-in.md#remember-me)`:
  they open the file in a git server, and the build turns them into `/docs/signing-in/#remember-me`.
  Heading links name the GitHub-style slug (`## Remember me` → `#remember-me`). Pictures are WebP files in
  `docs/public/images/`, shown as `![What it shows](images/name.webp)`; the description is required.
  Every picture is listed in `docs/site/shots.json` with `shows`, and either `"drawn": true` (a diagram:
  dark mode turns it over) or `taken` (the date of a screenshot). A diagram's SVG source is in
  `docs/site/drawings/`, with the steps to convert it (its README). No raw HTML outside code, no
  `style` or script.
- **What fails the build**, all named at once: a block at the top of a file or a name outside `[a-z0-9-]`;
  a page missing from the menu, or a menu entry without a page; a picture that is missing, unused, without a
  description or not in `shots.json`; a link to a page or heading that does not exist (listed as
  `page → link`); a drawing the built pages do not show; a symbolic link in `docs/public`; more than 3 MB.
  The checks are in `docs/site/check.mjs`, tested by `npm test` in `docs/site/`. An empty menu only says
  "there are no pages yet".
- **Dev loop.** `dev up` starts `docs` (`node:24-bookworm-slim`, `astro dev` on 4430, its
  `node_modules` in `development/data/docs/`). Traefik routes `https://www.$BASE_DOMAIN/docs…` to it,
  and also Vite's own paths (`/@vite/`, `/@id/`, `/@fs/`, `/src/`, `/node_modules/`), because Astro
  runs Vite with base `/`; the live-reload socket is `/docs/__hmr`. `/static/…` (font, favicon) stays
  with the idp. Saving a Markdown file or `docs/site/src/…` reloads the page. `astro dev` sends no CSP;
  the policy only applies to the build served by the binary (port 8380, or the release image).
- **Build and embedding.** `astro build` in `docs/site/` writes `backend/internal/docs/dist/site/`
  (git-ignored except `dist/.gitkeep`), embedded by `backend/internal/docs`. Without it the binary
  answers `/docs/` with 503. `dev ui-check` builds it (in the profile-ui image, after the apps) and
  fails when a built page carries an inline script or style; air ignores the directory, so restart
  the idp service to serve a new local build. The release image is built with it by `deploy/build.sh`.
- Astro's telemetry is off everywhere (`ASTRO_TELEMETRY_DISABLED=1`).
