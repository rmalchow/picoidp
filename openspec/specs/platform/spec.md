# platform Specification

## Purpose
The runtime foundation of the single idp binary: configuration, public URLs, database selection and migrations, health, logging, embedded web apps and key encryption.
## Requirements
### Requirement: Configuration from the environment
The binary SHALL read its configuration only from environment variables prefixed `IDP_` and from the
settings file `IDP_SETTINGS_FILE` names. It SHALL validate every setting before serving and, when
settings are missing or invalid, SHALL exit with a non-zero status and one message that names every
offending variable, and for the settings file every offending key. Validation messages SHALL NOT echo
the value of a setting that can carry a credential. An `IDP_` variable the binary does not know SHALL be
logged as a warning at start, except one prefixed `IDP_SETTING_` with a non-empty value, which SHALL be
refused as invalid.
Settings with a default SHALL work without being set.

#### Scenario: Missing required setting
- **WHEN** the binary starts without `IDP_DATABASE_URL`
- **THEN** it exits non-zero and the message names `IDP_DATABASE_URL`

#### Scenario: Invalid database URL with a password
- **WHEN** `IDP_DATABASE_URL` is `oracle://idp:s3cret@db/idp`
- **THEN** the message names `IDP_DATABASE_URL` and does not contain `s3cret`

#### Scenario: Misspelt setting
- **WHEN** the binary starts with `IDP_LISTEN_ADRR=:9000` set
- **THEN** it logs a warning naming `IDP_LISTEN_ADRR` and starts with the default listen address

#### Scenario: Misspelt settings variable
- **WHEN** the binary starts with `IDP_SETTING_REQUIRE_MFAA=true` set
- **THEN** it exits non-zero and the message names `IDP_SETTING_REQUIRE_MFAA`

#### Scenario: Empty unknown settings variable
- **WHEN** the binary starts with `IDP_SETTING_FOO=` set to the empty string
- **THEN** it starts

#### Scenario: Errors reported together
- **WHEN** the binary starts without `IDP_SMTP_URL` and with a settings file whose default accent is `#f59e0b`
- **THEN** it exits non-zero before opening the database, and one message names `IDP_SMTP_URL` and `default.accent`

### Requirement: Database selection
`IDP_DATABASE_URL` SHALL select the database by its scheme: `sqlite:` followed by a file path for
SQLite, `postgres://` or `postgresql://` for PostgreSQL, and `mysql://` for MariaDB. Any other scheme, an
in-memory SQLite database, query parameters on a `sqlite:` URL, a time zone parameter on a PostgreSQL
URL and a parameter on a MariaDB URL that sets a character set or collation variable of the connection
SHALL be refused at start. Every migration and every store test SHALL pass on all three databases.

#### Scenario: SQLite file
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db` and the file does not exist
- **THEN** the binary creates the database file, migrates it and starts

#### Scenario: SQLite settings overridden in the URL
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: Unsupported scheme
- **WHEN** `IDP_DATABASE_URL` is `sqlserver://db/idp`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: PostgreSQL time zone
- **WHEN** `IDP_DATABASE_URL` is `postgres://idp:secret@db/idp?TimeZone=Europe/Berlin`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: MariaDB connection character set
- **WHEN** `IDP_DATABASE_URL` is `mysql://idp:secret@db/idp?character_set_client=gbk`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

### Requirement: Schema migrations
The binary SHALL bring the database schema to its own version at start, before serving, with migrations
embedded in the binary. Every migration SHALL exist for all three databases under the same version
number and name. Each minor release N.M.0 SHALL start from one baseline per database holding the complete
schema of the last (N.M-1).x, under the version of the last migration it replaces, with the N.M series'
migrations on top. Concurrent starts against one database SHALL NOT apply a migration twice. When the
database carries a schema version newer than the binary knows, the binary SHALL refuse to start. When the
database carries a schema created by a migration series older than the binary's first migration, the
binary SHALL refuse to start and SHALL state that the database must be recreated empty. When the
database carries a schema older than the baseline's, the binary SHALL refuse to start and SHALL state
that the newest release of the previous minor version must be started on it first. In both cases the
binary SHALL refuse before any migration runs and SHALL NOT change the database.

#### Scenario: Fresh database
- **WHEN** the binary starts against an empty database
- **THEN** all migrations are applied before the first request is served

#### Scenario: Older binary against a newer schema
- **WHEN** the database's schema version is higher than the newest migration in the binary
- **THEN** the binary refuses to start and names both versions

#### Scenario: Database from an earlier migration series
- **WHEN** the binary starts against a database created by PicoIDP 0.2.1, whatever its schema version
- **THEN** the binary refuses to start, states that the database must be recreated empty, and leaves the database unchanged

#### Scenario: Upgrade from the previous minor release
- **WHEN** a binary of 0.8 starts against a database last used by 0.7.1
- **THEN** only the 0.8 series' migrations are applied

#### Scenario: Upgrade skipping a minor release
- **WHEN** a binary of 0.8 starts against a database last used by 0.6.2
- **THEN** the binary refuses to start, states that 0.7.x must be started on it first, and leaves the database unchanged

#### Scenario: Migration missing for one database
- **WHEN** a migration exists for PostgreSQL but not for SQLite
- **THEN** the structural checks (`backend/scripts/check.sh`) fail

### Requirement: Health endpoints
The binary SHALL answer `GET /livez` with 200 while the process runs, and `GET /readyz` with 200 only
while the database answers; otherwise `/readyz` SHALL answer 503. Neither endpoint SHALL require
authentication or reveal configuration.

#### Scenario: Database unreachable
- **WHEN** the database stops answering
- **THEN** `/readyz` answers 503 and `/livez` still answers 200

### Requirement: Graceful shutdown
On SIGINT or SIGTERM the binary SHALL stop accepting connections on every listener, let requests in flight
finish within `IDP_SHUTDOWN_GRACE`, then close the database and exit zero. Requests still running when the
grace period ends SHALL be cut off, and the binary SHALL then exit non-zero. When one listener stops with an
error without a signal, the binary SHALL shut down the other and exit non-zero.

#### Scenario: Request in flight
- **WHEN** SIGTERM arrives while a request is being served
- **THEN** that request completes and the process then exits zero

#### Scenario: Grace period exceeded
- **WHEN** a request is still running when `IDP_SHUTDOWN_GRACE` ends
- **THEN** its connection is closed and the process exits non-zero

#### Scenario: Both listeners stop
- **WHEN** SIGTERM arrives while `IDP_METRICS_ADDR` is set
- **THEN** neither listener accepts new connections and the process exits zero once requests in flight have finished

### Requirement: Request logging
The binary SHALL log one line per request on `IDP_LISTEN_ADDR` with method, path, status, duration, a
request id and the client address in its recorded form, and SHALL NOT log query strings. It SHALL return
the request id in `X-Request-Id`, adopting an incoming `X-Request-Id` only when it consists of 1 to 64
characters from `A-Z a-z 0-9 . _ -`, and generating one otherwise. Every line logged while serving a
request SHALL carry that request's id, and the page shown for an internal error SHALL show it. A request
whose connection closed before any response was written SHALL be logged with status 499. Requests to the
metrics listener SHALL NOT be logged.

#### Scenario: Query string with a code
- **WHEN** `GET /callback?code=abc123` is served
- **THEN** the access log line contains `/callback` and does not contain `abc123`

#### Scenario: Malformed incoming request id
- **WHEN** a request carries `X-Request-Id: evil\nlevel=ERROR`
- **THEN** the response carries a newly generated request id and the log does not contain the incoming value

#### Scenario: Client address logged
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is unset and `POST /login` arrives from `203.0.113.7`
- **THEN** its access log line names `203.0.113.7` as the client

#### Scenario: Error line carries the request id
- **WHEN** `POST /login/mfa` fails with an internal error
- **THEN** its `request failed` line carries the same request id as its access line, and the page shown names that id

#### Scenario: Abandoned request
- **WHEN** the browser closes the connection while `POST /login` is being served, and the handler returns without writing a response
- **THEN** the access log line for it has status 499

#### Scenario: Answer before the client leaves
- **WHEN** `GET /.well-known/openid-configuration` is answered with a body and the client closes the connection afterwards
- **THEN** the access log line for it has status 200

#### Scenario: Scrape not logged
- **WHEN** Prometheus scrapes `GET /metrics` on the metrics listener
- **THEN** no access log line is written for it

### Requirement: Absolute URLs from configuration
Every absolute URL the binary emits SHALL be built from `IDP_BASE_URL`, or from `IDP_ADMIN_URL` for a URL
on the admin host, never from the request's `Host` or forwarding headers.

#### Scenario: Foreign Host header
- **WHEN** a request arrives with `Host: evil.example`
- **THEN** no URL in the response refers to `evil.example`

#### Scenario: Admin URL in the profile
- **WHEN** `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org` and a user holding an ACL entry requests `GET /api/me`
- **THEN** its `admin_url` is `https://admin.idp.acmealias.org/admin/`

### Requirement: No secrets in logs
The binary SHALL NOT write passwords, tokens, keys or credentials to its logs. Logged connection URLs
SHALL have their password removed.

#### Scenario: Database URL at start
- **WHEN** the binary logs the database it connects to
- **THEN** the log line shows dialect, host and database name but not the password

### Requirement: Static build
The binary SHALL build with cgo disabled, for all three databases, into one executable. The published
images SHALL each name one multi-platform image for `linux/amd64` and `linux/arm64` under every tag.

#### Scenario: Structural check
- **WHEN** the structural checks run
- **THEN** `backend/scripts/check.sh` builds `cmd/idp` with `CGO_ENABLED=0` and fails if that build fails

#### Scenario: Both architectures
- **WHEN** a release tag `v0.6.1` is pushed after main's pipeline published its images
- **THEN** `picoidp:v0.6.1` and `picoidp-rp:v0.6.1` each pull on an amd64 and on an arm64 host

### Requirement: Embedded web apps
The binary SHALL carry the production build of every web app and of the documentation site embedded in
it and serve them without files on disk. A binary built without an app's or the site's build SHALL still
compile, and SHALL answer that build's paths with 503 and a message naming the missing build. The release
image SHALL be built with every app's build and the site's, and SHALL fail to build when one of them does
not build. The apps SHALL link the pages' icon, `/static/favicon.svg`, and carry no copy of it.

#### Scenario: Build without the frontend
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where no app has been built
- **THEN** the build succeeds, and the binary answers `GET /profile/` with 503

#### Scenario: Build without the documentation
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where the documentation site has not been built
- **THEN** the build succeeds, and the binary answers `GET /docs/` with 503

#### Scenario: Release image
- **WHEN** the release image runs and a signed-in user requests `/profile/`
- **THEN** the response is the profile app's entry page, served from the binary

#### Scenario: App icon
- **WHEN** the admin app's entry page is served at `/admin/`
- **THEN** its icon link resolves to `/static/favicon.svg`, and the admin app's build holds no `favicon.svg`

### Requirement: Key encryption key
`IDP_KEY_ENCRYPTION_KEY` SHALL be required and SHALL be base64 decoding to exactly 32 bytes. Every secret
the binary stores and must read back SHALL be encrypted with AES-256-GCM under a key derived from it for
that purpose, bound to the record it belongs to, and SHALL name, without revealing it, the key it was
encrypted under. Decrypting under another key SHALL fail with an error naming the key's identifier. The
key SHALL NOT appear in messages or logs.

#### Scenario: Missing key
- **WHEN** the binary starts without `IDP_KEY_ENCRYPTION_KEY`
- **THEN** it refuses to start and the message names `IDP_KEY_ENCRYPTION_KEY`

#### Scenario: Short key
- **WHEN** `IDP_KEY_ENCRYPTION_KEY` decodes to 16 bytes
- **THEN** the binary refuses to start, naming the variable and not its value

#### Scenario: Moved ciphertext
- **WHEN** bob's encrypted TOTP secret is copied into alice's row
- **THEN** decrypting it for alice fails

### Requirement: Base URL
`IDP_BASE_URL` SHALL be required and SHALL be an absolute URL consisting of scheme and host (with an
optional port) only: no path, query, fragment or trailing slash. Its scheme SHALL be `https`, except that
`http` SHALL be accepted when the host is `localhost` or a loopback address. It SHALL be the issuer.

#### Scenario: Plain http on a public host
- **WHEN** `IDP_BASE_URL` is `http://idp.example.com`
- **THEN** the binary refuses to start and names `IDP_BASE_URL`

#### Scenario: Base URL with a path
- **WHEN** `IDP_BASE_URL` is `https://example.com/idp`
- **THEN** the binary refuses to start and names `IDP_BASE_URL`

#### Scenario: Plain http on localhost
- **WHEN** `IDP_BASE_URL` is `http://localhost:8380`
- **THEN** the binary starts

### Requirement: Admin URL
`IDP_ADMIN_URL` SHALL be optional. When set, it SHALL obey the rules of `IDP_BASE_URL`, and its host name
SHALL differ from the host name of `IDP_BASE_URL`, ports and letter case disregarded.

#### Scenario: Same host, other port
- **WHEN** `IDP_BASE_URL` is `http://localhost:8380` and `IDP_ADMIN_URL` is `http://localhost:8381`
- **THEN** the binary refuses to start and names `IDP_ADMIN_URL`

#### Scenario: Separate host
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org` and `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org`
- **THEN** the binary starts

### Requirement: Host routing
Without `IDP_ADMIN_URL`, every path SHALL be served under every host name the binary is reached by, the
admin app under `/admin/` and the admin API under `/api/` included. With `IDP_ADMIN_URL`, a request SHALL
be an admin-host request exactly when its `Host`, port and letter case disregarded, is the admin URL's host
name. The admin host SHALL serve only the admin app, the admin API, the admin sign-in and sign-out, a
redirect from `/` to `/admin/`, avatars, client logo files, the theme files, the static files of the pages,
the attributions page and its licence files, and the health endpoints, and SHALL answer 404 to every other path, `/api/me/…` included. Every other host SHALL serve
everything else, SHALL answer the admin API with 404, and SHALL redirect `/admin` and every path below it
to the same path on the admin URL. The profile app and the self-service API SHALL be served on the base
host in both layouts.

#### Scenario: Admin API on the base host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /api/session` arrives on the base host with a valid idp session
- **THEN** the response is 404

#### Scenario: Self-service API on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /api/me` arrives on the admin host
- **THEN** the response is 404

#### Scenario: Old admin link
- **WHEN** `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org` and `GET /admin/folders` arrives on the base host
- **THEN** the response redirects to `https://admin.idp.acmealias.org/admin/folders`

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /api/session` arrives with a valid admin session
- **THEN** the response names the admin session's user

#### Scenario: One host, idp session alone
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /api/session` arrives with only a valid idp session cookie, whichever applications' sessions it names
- **THEN** it is answered with 401

#### Scenario: Health on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /readyz` arrives on the admin host while the database answers
- **THEN** the response is 200

#### Scenario: Theme files on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /theme/default.css` arrives on the admin host
- **THEN** the response is the default theme's stylesheet

#### Scenario: Client logos on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /client-logos/{jellyfin}` arrives on the admin host for `jellyfin`'s uploaded logo
- **THEN** the response is that logo

#### Scenario: Attributions on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /attributions` arrives on the admin host
- **THEN** the response is the attributions page

### Requirement: Settings configuration
`IDP_SETTINGS_FILE` SHALL be optional and, when set, SHALL name a YAML file holding at most the keys
`default`, mapping fields of the default's settings to values, and `clients`, mapping client ids to the
fields of that client's settings. A field of a client SHALL be a theme field. A field of the default SHALL
be any theme field or field of the sign-in setting, under its API name, or `theme_overridable`, naming the
theme fields clients may override. The sign-up folder SHALL be `signup_folder`, given as an absolute
folder path from the root folder; `second_factor_methods` and `admin_second_factor_methods` SHALL be lists
of methods, `[]` meaning none or, for the admin app, the server's. A logo or background SHALL be given as
an absolute path to an image file.

Every field of the default SHALL also be configurable by the variable `IDP_SETTING_` followed by the
field's name, the variable's suffix read in lower case. A variable's value SHALL be read as YAML and held to
the rules of the file's value for that field. A variable SHALL take precedence over the file, and an empty variable SHALL configure nothing. The file and the variables SHALL
be read once, at start; an empty mapping SHALL configure nothing. The field `admin_require_second_factor`
SHALL be configurable only, never stored or written through the binary.

The binary SHALL refuse to start, naming `IDP_SETTINGS_FILE`, when the file it names does not exist,
cannot be read, is not a regular file or is larger than 64 KiB. It SHALL refuse to start, naming the key,
on:
- a file that is not one valid YAML document, and an anchor, alias, merge key or explicit tag;
- a key it does not know, a duplicate key, `null` for a value, a boolean other than `true` or `false`, and
  a text given as another type;
- a value or image the theme and sign-in setting rules refuse, a malformed client id or folder path, and
  the built-in admin client's id;
- a field of the sign-in setting or `theme_overridable` under a client, saying that it is server-wide;
- a field in `theme_overridable` that is not a theme field, and a client field the default's configured
  `theme_overridable` does not let clients override.

It SHALL refuse to start, naming the variable, on a variable `IDP_SETTING_…` naming no field or a value
those rules refuse. The binary SHALL refuse to start, naming the configured
sign-in fields, when the setting that applies, configured values laid over the stored ones, makes the
server's or the admin app's requirement unmeetable. Messages about the file SHALL NOT quote its content
other than key paths, line numbers and the value of a known setting being refused.

A client id that names no client SHALL be logged as a warning and its fields skipped; a folder path that
names no folder SHALL be logged as a warning and configure a folder that does not exist. Configuration
SHALL NOT create, change or delete clients, users, groups or folders.

#### Scenario: Default from the file
- **WHEN** the settings file sets `default.second_factor_methods: [passkey]` and `default.wordmark: ACME`
- **THEN** the passkey is the only second-factor method and every page's title ends in `· ACME`

#### Scenario: Variable over the file
- **WHEN** the settings file sets `default.second_factor_methods: []` and `IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]` is set
- **THEN** the authenticator app and the passkey are the second-factor methods

#### Scenario: No second factor by variable
- **WHEN** `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` is set
- **THEN** no second factor is required by the server, and a user holding none signs in to wiki with a password alone

#### Scenario: Mail fallback by variable
- **WHEN** `IDP_SETTING_MAIL_FALLBACK=true` is set
- **THEN** a user holding no factor that counts for the target may pass a second-factor requirement with a mailed code

#### Scenario: User verification by variable
- **WHEN** `IDP_SETTING_SECOND_FACTOR_USER_VERIFICATION=true` is set
- **THEN** a passkey counts as second factor only when it answered with PIN or biometric

#### Scenario: Break-glass for the admin app
- **WHEN** `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` is set and `second_factor_required` is off
- **THEN** the admin app accepts a password alone, and the admin API refuses any write of `admin_require_second_factor`

#### Scenario: Unmeetable floor refused
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[]` is set while `second_factor_required` is on and neither `passkey_first_factor` nor `mail_fallback` is on
- **THEN** the binary refuses to start, naming `IDP_SETTING_SECOND_FACTOR_METHODS`

#### Scenario: Unmeetable admin app refused
- **WHEN** the settings file sets `default.admin_second_factor_methods: [passkey]` and `IDP_SETTING_SECOND_FACTOR_METHODS=[totp]` is set
- **THEN** the binary refuses to start, naming both

#### Scenario: Passkey sign-in by variable
- **WHEN** `IDP_SETTING_PASSKEY_FIRST_FACTOR=true` is set
- **THEN** passkeys can sign in on their own

#### Scenario: Admin app by variable
- **WHEN** `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS=[passkey]` is set
- **THEN** only a passkey counts as second factor for the admin app

#### Scenario: Unknown method
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[sms]` or `IDP_SETTING_SECOND_FACTOR_METHODS=[mail]` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_SECOND_FACTOR_METHODS`

#### Scenario: Comma list by variable
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` or `IDP_SETTING_SECOND_FACTOR_METHODS=none` is set
- **THEN** the binary refuses to start, and the message names `IDP_SETTING_SECOND_FACTOR_METHODS` and says that it must be a list

#### Scenario: Removed setting by variable
- **WHEN** `IDP_SETTING_SIGN_IN=passkey` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_SIGN_IN`

#### Scenario: Former field by variable
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_REQUIRE_MFA`

#### Scenario: Removed theme field in the file
- **WHEN** the settings file sets `default.font: noto-sans`
- **THEN** the binary refuses to start and the message names `default.font` as an unknown key

#### Scenario: Removed theme field by variable
- **WHEN** `IDP_SETTING_TOPBAR=dark` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_TOPBAR` as an unknown setting

#### Scenario: Empty variable
- **WHEN** the settings file sets `default.accent: "#0b5cad"` and `IDP_SETTING_ACCENT` is set to the empty string
- **THEN** the default's accent is `#0b5cad`

#### Scenario: Theme overrides from the file
- **WHEN** the settings file sets `default.theme_overridable: [wordmark, accent]`
- **THEN** clients may override exactly the wordmark and the accent of the theme

#### Scenario: Theme overrides by variable
- **WHEN** `IDP_SETTING_THEME_OVERRIDABLE=[accent, logo]` is set
- **THEN** clients may override exactly the accent and the logo of the theme

#### Scenario: Sign-in field in the theme list
- **WHEN** the settings file sets `default.theme_overridable: [wordmark, second_factor_methods]`
- **THEN** the binary refuses to start and the message names `default.theme_overridable`

#### Scenario: Settings file missing
- **WHEN** `IDP_SETTINGS_FILE=/etc/idp/settings.yaml` is set and no such file exists
- **THEN** the binary refuses to start and the message names `IDP_SETTINGS_FILE`

#### Scenario: Wrong file
- **WHEN** `IDP_SETTINGS_FILE` names a file holding the line `database_password: s3cret`
- **THEN** the binary refuses to start, and the message names `database_password` and does not contain `s3cret`

#### Scenario: Alias
- **WHEN** the settings file defines `default: &d {accent: "#0b5cad"}` and sets `clients.crm: *d`
- **THEN** the binary refuses to start and the message names the alias's line

#### Scenario: Unquoted colour
- **WHEN** the settings file holds the line `accent: #0b5cad` under `default`
- **THEN** the binary refuses to start and the message names `default.accent`

#### Scenario: Empty client entry
- **WHEN** the settings file holds `clients:` with the key `crm:` and nothing under it
- **THEN** the binary starts and nothing is configured for crm

#### Scenario: Unknown key
- **WHEN** the settings file sets `default.require_mfa: true`
- **THEN** the binary refuses to start and the message names `default.require_mfa`

#### Scenario: Boolean spelt yes
- **WHEN** the settings file sets `default.allow_signup: yes`
- **THEN** the binary refuses to start and the message names `default.allow_signup`

#### Scenario: Light accent configured
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#f59e0b"`, quotes included
- **THEN** the binary starts and the default accent is `#f59e0b`

#### Scenario: Unquoted colour by variable
- **WHEN** `IDP_SETTING_ACCENT=#f59e0b` is set
- **THEN** the binary refuses to start, and the message names `IDP_SETTING_ACCENT` and says to quote a value starting with `#`

#### Scenario: Malformed accent
- **WHEN** `IDP_SETTING_ACCENT=orange` is set
- **THEN** the binary refuses to start, and the message names `IDP_SETTING_ACCENT`

#### Scenario: Oversized logo
- **WHEN** the settings file sets `default.logo` to a 3 MiB JPEG
- **THEN** the binary refuses to start and the message names `default.logo`

#### Scenario: Logo normalised
- **WHEN** the settings file sets `default.logo` to a 2000×400 PNG
- **THEN** `/theme/default/logo` serves a PNG of 512×102 pixels

#### Scenario: Sign-in field on a client
- **WHEN** the settings file sets `clients.crm.allow_signup: true`
- **THEN** the binary refuses to start, and the message names `clients.crm.allow_signup` and says that it is server-wide

#### Scenario: Theme overrides on a client
- **WHEN** the settings file sets `clients.crm.theme_overridable: [wordmark]`
- **THEN** the binary refuses to start and the message names `clients.crm.theme_overridable`

#### Scenario: Client theme value under a configured lock
- **WHEN** the settings file sets `default.theme_overridable: [wordmark]` and `clients.crm.logo`
- **THEN** the binary refuses to start and the message names `clients.crm.logo`

#### Scenario: Client not found
- **WHEN** the settings file sets `clients.billing.wordmark` and no client `billing` exists
- **THEN** the binary starts, logs a warning naming `clients.billing`, and configures nothing for any client `billing`

#### Scenario: Client created after the start
- **WHEN** the client `billing` of the case above is created while the binary runs
- **THEN** `billing` has no configured settings until the binary is restarted

#### Scenario: Folder by path
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and that folder exists
- **THEN** the sign-up folder is that folder

#### Scenario: Folder not found
- **WHEN** the settings file sets `default.allow_signup: true` and `default.signup_folder: /people/signups`, no such folder exists, and the stored default names the folder `signups`
- **THEN** the binary starts, logs a warning naming `default.signup_folder`, and sign-up is closed

#### Scenario: Image read once
- **WHEN** the file named by `default.logo` is replaced while the binary runs
- **THEN** `/theme/default/logo` serves the logo read at start

#### Scenario: Former field
- **WHEN** `IDP_SETTING_SECOND_FACTORS=totp,passkey` is set
- **THEN** the binary refuses to start, and the message names `IDP_SETTING_SECOND_FACTORS` as an unknown setting

### Requirement: Configured settings
A configured value SHALL take the place of the stored value of its field wherever settings are read,
counting as stored, and a client with configured fields SHALL count as having settings while it exists.
The binary SHALL keep the stored value unchanged, and the stored value SHALL apply again once the field
is no longer configured. A write through the binary that gives a configured field another value than the
configured one SHALL be refused and SHALL change nothing, and every write SHALL answer with the values
that apply. Configured values SHALL NOT be recorded in the audit trail.

#### Scenario: Configuration over the database
- **WHEN** the stored default theme has the accent `#c2410c` and the settings file sets `default.accent: "#0b5cad"`
- **THEN** `/theme/default.css` sets `#0b5cad`

#### Scenario: Configured client without a stored row
- **WHEN** crm has no stored settings and the settings file sets `clients.crm.wordmark: Sales CRM`
- **THEN** crm's sign-in page title ends in `· Sales CRM` and links `/theme/{crm}.css`, which is served

#### Scenario: Configured logo of a client without a stored row
- **WHEN** crm has no stored settings, the settings file sets `clients.crm.logo`, and crm's sign-in page is served
- **THEN** the page shows crm's configured logo from `/theme/{crm}/logo`, not the default's

#### Scenario: Configured client deleted
- **WHEN** the settings file sets `clients.crm.wordmark`, and crm is deleted while the binary runs
- **THEN** `/theme/{crm}.css` answers 404

#### Scenario: Sign-in decision
- **WHEN** the stored `second_factor_required` is false and `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` is set
- **THEN** an authorization from a session of `password` needs a second factor

#### Scenario: Stored value returns
- **WHEN** the default's accent was stored as `#c2410c`, then configured as `#0b5cad`, and the binary restarts without it configured
- **THEN** the default's accent is `#c2410c`

#### Scenario: Nothing audited
- **WHEN** the binary starts with the default's accent configured
- **THEN** no audit event is recorded

### Requirement: Embedded documentation
The binary SHALL serve the documentation site under `/docs/` on the base host without authentication. On the
admin host (`IDP_ADMIN_URL` set) `/docs` and every path below `/docs/` SHALL NOT be served from the site; they
SHALL be answered 302 with the same path and query on the base host. Every response under `/docs` SHALL carry the
documentation's Content-Security-Policy: `default-src 'none'`, with scripts and workers allowed only from the
site's own origin, WebAssembly compiled only under `'wasm-unsafe-eval'`, and no inline script and no inline style.
The admin app's policy is not affected. `/docs`, and every path naming a directory of the site that holds an index
page, SHALL redirect to the same path with a trailing slash, and such a directory SHALL be answered with its index
page. Any other path SHALL be answered 404 with the site's not-found page. Files whose names carry a content hash
SHALL be cacheable for a year. Every other response under `/docs`, including the not-found page, SHALL carry
`Cache-Control: public, max-age=900`. The binary SHALL keep only the structure of the embedded site (its file and
directory names) in memory, and SHALL read a file's content from the embedded filesystem when a request needs it.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page, and its Content-Security-Policy has `default-src 'none'`, `script-src 'self' 'wasm-unsafe-eval'`, `worker-src 'self'` and `connect-src 'self'`, and no `'unsafe-inline'`

#### Scenario: Without trailing slash
- **WHEN** `GET /docs` arrives
- **THEN** the response redirects to `/docs/`

#### Scenario: Unknown page
- **WHEN** `GET /docs/no-such-page/` arrives
- **THEN** the response is 404 with the site's not-found page and `Cache-Control: public, max-age=900`

#### Scenario: Former address
- **WHEN** `GET /docs/users/signing-in/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Page cache
- **WHEN** `GET /docs/passkeys/` arrives
- **THEN** the response is 200 with `Cache-Control: public, max-age=900`

#### Scenario: Hashed asset
- **WHEN** a stylesheet under `/docs/_astro/` is requested
- **THEN** the response carries `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs/signing-in/?x=1` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs/signing-in/?x=1`

#### Scenario: Admin host without trailing slash
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs`

### Requirement: Documentation content
The documentation site SHALL be built from the Markdown files directly in `docs/public/`, one page per file
at `/docs/<name>/`, `<name>` being the file name without `.md`. A file name SHALL consist of lower-case
letters, digits and hyphens. The first line of every file SHALL be a level-one heading, which is the page's
title. A file SHALL carry no front matter. `docs/public/README.md` SHALL hold the menu: each level-two heading
is a group, each list entry below it a page with its title and its description, and every other Markdown file
of the folder SHALL be named there exactly once. The overview at `/docs/` SHALL be the text of `README.md`
with the menu. Every page SHALL show a top bar with the name of the documentation and a link back to the
application at `/`, and the menu beside the page's text, or, on a narrow screen, behind a control above it,
the page's own entry marked as current. The build SHALL fail, naming the cause, on a file that breaks these
rules, on a link to a page or heading that does not exist, and on a picture that is missing, unused or not
described. The built pages SHALL contain no inline script and no inline style.

#### Scenario: Page from a file
- **WHEN** `docs/public/passkeys.md` begins with `# Passkeys` and is listed in `README.md`, and the site is built
- **THEN** `/docs/passkeys/` shows `Passkeys` as its heading, and `/docs/` lists it in its group with its description

#### Scenario: Front matter
- **WHEN** a file in `docs/public/` begins with a block between `---` lines
- **THEN** the build fails and names the file

#### Scenario: Page not in the menu
- **WHEN** `docs/public/passkeys.md` exists and `README.md` does not name it
- **THEN** the build fails and names the file

#### Scenario: Broken link
- **WHEN** a page links to `signing-in.md#no-such-heading`
- **THEN** the build fails and names the page and the link

#### Scenario: Picture without a description
- **WHEN** a page shows a picture with empty alternative text
- **THEN** the build fails and names the page and the picture

#### Scenario: Empty folder
- **WHEN** `docs/public/` holds only `README.md` with an empty menu
- **THEN** the build succeeds and the overview says that there are no pages yet

#### Scenario: Inline style in the build
- **WHEN** a built page contains a `style` attribute
- **THEN** the frontend checks (`frontend/scripts/check.sh`) fail

### Requirement: Times in UTC
The binary SHALL store, compare, compute and serialise times only as instants in UTC, to the microsecond,
with the same results whatever the host's time zone and on all three databases. The admin and profile APIs
SHALL answer every time field as RFC 3339 in UTC with `Z`, and SHALL accept a time only as RFC 3339 with an
explicit offset, as the instant it denotes; any other value SHALL be refused with 400 naming the field.
Log timestamps SHALL be in UTC. Pages rendered by the binary SHALL NOT show dates or times. In pages and
emails a validity SHALL be stated as a duration. An email SHALL state an instant only as a date and a time
of day in UTC, written in the email's language with the month by name and marked `UTC`. Dates and local
times SHALL otherwise be formed only in the browser apps, in the browser's time zone.

#### Scenario: Offset given, UTC answered
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31T23:59:59+02:00"}`
- **THEN** the response and every later read of alice give `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Host time zone ignored
- **WHEN** the binary runs on PostgreSQL with `TZ=Europe/Berlin` and alice's expiry is the instant `2027-01-31T21:59:59Z`
- **THEN** `GET /api/objects/{alice}` gives `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Date without time refused
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31"}`
- **THEN** the response is 400 naming `expires_at`, and alice's expiry is unchanged

#### Scenario: Expiry boundary
- **WHEN** a membership expires at the instant T
- **THEN** it counts at T minus one microsecond and does not count at T, on every database

#### Scenario: Log timestamps
- **WHEN** the binary runs with `TZ=Europe/Berlin` and logs a line
- **THEN** the line's time is in UTC

#### Scenario: Microseconds on every database
- **WHEN** a membership is given the expiry `2027-01-31T21:59:59.123456789Z`
- **THEN** every later read of it gives `2027-01-31T21:59:59.123456Z`, on every database

#### Scenario: Date in a mail
- **WHEN** alice's membership request is approved with the new expiry `2027-01-31T21:59:59Z`, in an English mail and in a German one
- **THEN** the English mail states `31 January 2027, 21:59 UTC` and the German one `31. Januar 2027, 21:59 UTC`, whatever the host's time zone

### Requirement: Recorded client address
`IDP_AUDIT_CLIENT_ADDRESS` SHALL be `full`, `truncated` or `none`, default `full`, and SHALL govern the
form in which the client address is written to the access log and to audit events: `full` the address,
`truncated` its IPv4 /24 or IPv6 /48 prefix, `none` nothing. Any other value SHALL be refused at start.
The setting SHALL NOT change the address used by the throttle or recorded on a session or a remembered
sign-in.

#### Scenario: Truncated IPv4
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `truncated` and a request arrives from `203.0.113.7`
- **THEN** its access log line and any audit event it records name `203.0.113.0/24` and not `203.0.113.7`

#### Scenario: Truncated IPv6
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `truncated` and a request arrives from `2001:db8:1:2::7`
- **THEN** the recorded form is `2001:db8:1::/48`

#### Scenario: None
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `none` and alice signs in from `203.0.113.7`
- **THEN** neither the log nor the audit trail contains `203.0.113`, and her session overview shows `203.0.113.7`

#### Scenario: Invalid value
- **WHEN** the binary starts with `IDP_AUDIT_CLIENT_ADDRESS=hashed`
- **THEN** it exits non-zero and the message names `IDP_AUDIT_CLIENT_ADDRESS`

#### Scenario: Remembered sign-in keeps the address
- **WHEN** `IDP_AUDIT_CLIENT_ADDRESS` is `none` and alice signs in from `203.0.113.7` with "Remember me"
- **THEN** her remembered sign-in in My profile shows `203.0.113.7`, and its `remember.create` event contains no `203.0.113`

### Requirement: Database connections
Each running process SHALL hold at most 16 connections to the database at a time.

#### Scenario: Burst of requests
- **WHEN** 50 requests that each query the database reach one process at the same time
- **THEN** at most 16 connections to the database are open, and the other requests wait for a free connection instead of opening more

### Requirement: Attributions page
The idp SHALL serve at `GET /attributions`, without authentication, one server-rendered page crediting
every third-party work the binary carries:
- the fonts and the UI icons, each with its licence text, or a link to it for one dedicated to the public
  domain;
- the web apps' bundled packages, by linking each app's own package licence list on that host, for every
  app the binary carries and the host serves, and the admin app's application logo catalogue by linking its
  credits page where the host serves the admin app;
- the Go standard library and every Go module compiled into the binary, each with its version, licence and
  a link to its source.

The licence texts of the Go code SHALL be served as plain text at `GET /attributions/go-modules.txt`. The
page SHALL state the idp's own licence and that its favicon and built-in logo are its own. It SHALL be the same for every
visitor, signed in or not, and SHALL carry the headers of the sign-in flow's pages and no script but the scheme switch's.

#### Scenario: Logo credits linked
- **WHEN** the page is served on a host that serves the admin app
- **THEN** it links the admin app's logo catalogue credits

#### Scenario: Signed-in visitor
- **WHEN** alice, signed in, opens `/attributions` on the base host
- **THEN** the page is the one a visitor without a session gets, and the response sets no cookie

#### Scenario: Go module with source link
- **WHEN** the attributions page is served
- **THEN** it lists `github.com/go-sql-driver/mysql` with its version, `MPL-2.0` and a link to that version's source

#### Scenario: Go licence texts
- **WHEN** `GET /attributions/go-modules.txt` arrives
- **THEN** the response is `text/plain` holding the licence files of the Go standard library and of every Go module compiled into the binary

#### Scenario: App lists per host
- **WHEN** `IDP_ADMIN_URL` is set and the page is served on the base host and on the admin host
- **THEN** the base host's page links `/profile/3rdpartylicenses.txt` and not the admin app's list, and the admin host's links `/admin/3rdpartylicenses.txt` and not the profile app's

#### Scenario: Apps not built
- **WHEN** a binary built without the web apps serves the page
- **THEN** the page says that the apps are not built into it and links no package list

#### Scenario: Icon licence without the apps
- **WHEN** a binary built without the web apps serves the page
- **THEN** the page carries the licence text of the icon set whose icon the sign-in pages draw

### Requirement: Third-party notice check
The licence files of the Go standard library and of every Go module compiled into `cmd/idp` SHALL be
generated from the module cache into a file in the repository that the binary embeds. The structural
checks SHALL fail when that file differs from a fresh generation, and when a module has no licence file
or one not recognised as MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, MPL-2.0 or ISC, naming the module.
The frontend checks SHALL fail when an app's production build carries no package licence list.

#### Scenario: Dependency bumped without regenerating
- **WHEN** a Go module is upgraded and the generated licence file is not regenerated
- **THEN** `backend/scripts/check.sh` fails saying that the file is stale

#### Scenario: Unrecognised licence
- **WHEN** a dependency update links a module whose only licence file is GPL-3.0
- **THEN** `backend/scripts/check.sh` fails naming that module

#### Scenario: Licence list missing from an app build
- **WHEN** the admin app is built without `3rdpartylicenses.txt`
- **THEN** `frontend/scripts/check.sh` fails naming the admin app

### Requirement: Metrics endpoint
`IDP_METRICS_ADDR`, when set, SHALL be `host:port` or `:port`; any other value SHALL be refused at start.
When it is set the binary SHALL serve, on a second listener at that address, `GET /metrics` in the
Prometheus text exposition format version 0.0.4, with `Content-Type: text/plain; version=0.0.4; charset=utf-8`
and `Cache-Control: no-store`; every other path on that listener SHALL answer 404. When it is unset the binary SHALL
open no listener but `IDP_LISTEN_ADDR`. `/metrics` SHALL NOT be served on `IDP_LISTEN_ADDR`, on any host. The
metrics listener SHALL require no authentication. When the metrics address cannot be bound the binary SHALL
log `cannot listen` with the address and exit non-zero before either listener serves.

#### Scenario: Off by default
- **WHEN** the binary runs without `IDP_METRICS_ADDR`
- **THEN** it listens on `IDP_LISTEN_ADDR` only

#### Scenario: Scrape
- **WHEN** `IDP_METRICS_ADDR` is `:9090` and `GET /metrics` arrives on port 9090
- **THEN** the response is 200 in the Prometheus text format

#### Scenario: Not on the public or admin host
- **WHEN** `IDP_METRICS_ADDR` is `:9090` and `GET /metrics` arrives on `IDP_LISTEN_ADDR`, on the base host or the admin host
- **THEN** the response is 404

#### Scenario: Other path on the metrics listener
- **WHEN** `GET /readyz` arrives on the metrics listener
- **THEN** the response is 404

#### Scenario: Invalid address
- **WHEN** the binary starts with `IDP_METRICS_ADDR=9090`
- **THEN** it exits non-zero and the message names `IDP_METRICS_ADDR`

#### Scenario: Address in use
- **WHEN** the binary starts with `IDP_METRICS_ADDR` naming a port another process holds
- **THEN** it logs `cannot listen` with that address and exits non-zero without serving on `IDP_LISTEN_ADDR`

### Requirement: Exported metrics
The metrics endpoint SHALL expose:
- `picoidp_build_info{version}` and `go_info{version}`, each 1;
- `picoidp_http_requests_total{route,code}` and the histogram `picoidp_http_request_duration_seconds{route}`
  with the bounds 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5 and 10 seconds, for every request on
  `IDP_LISTEN_ADDR`, with the status and duration its access log line records;
- `picoidp_signin_events_total{step,outcome}`, one series per series of the sign-in statistics;
- `picoidp_tokens_issued_total{grant}`, one per successful token response, by grant type;
- `picoidp_refresh_reuse_total`, one per refresh token refused because it was already used;
- `picoidp_db_connections{state}`, the process's database connections `in_use` and `idle`;
- `picoidp_mails_total{outcome}`, one per mail the binary tried to send, `sent` or `failed`;
- `go_goroutines`, `go_memstats_heap_alloc_bytes`, `go_memstats_sys_bytes` and `go_gc_cycles_total`;
- `process_start_time_seconds`, the process's start as Unix time.

`route` SHALL be the routing pattern that matched the request, or `unmatched` when none did. No label value
SHALL be taken from the request, and none SHALL identify a user, a client or an address. Series whose label
values are fixed in the binary SHALL be exposed from start, at zero. Counters SHALL count from the
process's start, per process. Requests to the metrics listener SHALL NOT be counted.

#### Scenario: Route pattern, not path
- **WHEN** an administrator reads `GET /api/objects/5f0c3a1e-8d1b-4c3e-9a7f-2b6e1d0c4a91`
- **THEN** `picoidp_http_requests_total{route="GET /api/objects/{id}",code="200"}` rises by one and no label contains `5f0c3a1e`

#### Scenario: Unknown paths and methods
- **WHEN** 1,000 requests arrive for distinct paths no routing pattern matches (such as `/wp-login.php`), some with invented methods such as `FOO1`
- **THEN** they are counted under `route="unmatched"` alone and none of their paths or methods appears in the output

#### Scenario: Unknown deep link under a wildcard
- **WHEN** `GET /admin/no-such-page` arrives
- **THEN** it is counted under `route="GET /admin/{path...}"`

#### Scenario: Failed sign-in
- **WHEN** a wrong password is posted to `/login`
- **THEN** `picoidp_http_requests_total{route="POST /login",code="401"}` and `picoidp_signin_events_total{step="password",outcome="failure"}` each rise by one

#### Scenario: Zero before the first event
- **WHEN** a process has just started
- **THEN** the scrape contains `picoidp_signin_events_total{step="code",outcome="throttled"} 0` and `picoidp_tokens_issued_total{grant="client_credentials"} 0`

#### Scenario: Refresh token reused
- **WHEN** a client presents a refresh token it has already exchanged
- **THEN** `picoidp_refresh_reuse_total` rises by one and `picoidp_tokens_issued_total{grant="refresh_token"}` does not

#### Scenario: Mail server down
- **WHEN** a sign-in code mail cannot be delivered to the mail server
- **THEN** `picoidp_mails_total{outcome="failed"}` rises by one

#### Scenario: Restart
- **WHEN** a process that counted 40 token responses restarts
- **THEN** its `picoidp_tokens_issued_total` series start again from zero

### Requirement: Languages
The server-rendered pages and the emails SHALL be offered in English (`en`), German (`de`), Spanish (`es`),
French (`fr`), Japanese (`ja`), Korean (`ko`) and Simplified Chinese (`zh-Hans`), every language but English
addressing the reader formally. Every language SHALL be written left to right. Every text they show, other than values from the directory, a theme or a
client, SHALL come from the language's catalog or the language's email templates, embedded in the binary.
A catalog entry SHALL be plain text without markup; values SHALL enter it only through named placeholders,
and the result SHALL be escaped like any other value of the page. An entry that states a count SHALL hold
one form per CLDR plural category its language uses, and the form SHALL be chosen by that language's CLDR
plural rules for whole numbers; a category a language uses only beyond whole numbers up to 1,000 SHALL fall back to
its `other` form. Codes and numbers SHALL be written with Latin letters and Western digits in every language.
Protocol terms an administrator copies (client ID, redirect URI, scope, claim, PKCE) SHALL keep their Latin
spelling in every language.
Logs, audit events and the `message` of API error responses SHALL stay in English. A page or email text
quoted in a requirement is the English catalog's; in another language the same place SHALL show that
language's entry for the same text.

#### Scenario: German page
- **WHEN** `/login/code` is rendered in German
- **THEN** its heading, field names, buttons and links are German, and the code fields' placeholders are `ab2c` and `d3ef`

#### Scenario: Plural forms
- **WHEN** the throttle refuses a sign-in for 1 second, and another for 30 seconds
- **THEN** the English notices read "Try again in 1 second." and "Try again in 30 seconds.", the German ones "in 1 Sekunde" and "in 30 Sekunden"

#### Scenario: Count without plural forms
- **WHEN** the throttle refuses a sign-in for 1 second, and another for 30 seconds, on a Japanese page
- **THEN** both notices use the one Japanese form, with `1` and `30` in Western digits

#### Scenario: French zero
- **WHEN** the throttle refuses a sign-in for 0 seconds on a French page and on a Spanish one
- **THEN** the French notice uses the singular form and the Spanish one the plural form

#### Scenario: Code in Western digits
- **WHEN** a sign-in code mail is written in Japanese, Korean or Simplified Chinese
- **THEN** its subject and body are in that language and the code reads as in English, such as `ab2c-d3ef`

#### Scenario: Placeholder value escaped
- **WHEN** the client named `<b>Wiki</b>` refuses bob and the "No access" page is rendered in German
- **THEN** the page shows the characters `<b>Wiki</b>` inside the German sentence

#### Scenario: API message stays English
- **WHEN** alice, whose language is `de`, adds a second authenticator app through `/api/me`
- **THEN** the error response's `message` is English

### Requirement: Default language
`IDP_DEFAULT_LANGUAGE` SHALL name the language used where nothing else decides one, `en` when unset. A
value that is not exactly an offered language SHALL be refused at start, naming the variable.

#### Scenario: German by default
- **WHEN** the binary runs with `IDP_DEFAULT_LANGUAGE=de` and a browser sending no `Accept-Language` opens `/login`
- **THEN** the page is German

#### Scenario: Unknown default
- **WHEN** the binary starts with `IDP_DEFAULT_LANGUAGE=pt` or `IDP_DEFAULT_LANGUAGE=de-AT`
- **THEN** it exits non-zero and the message names `IDP_DEFAULT_LANGUAGE`

### Requirement: Catalog check
Every language's catalogs, email templates and the list of offered languages SHALL be generated from one translation
source, English its reference, and committed. The structural checks SHALL fail when a generated file differs from
what the source generates; when a language's source lacks a key of the English source or holds a key it lacks; when an
entry's placeholders differ from the English entry's; when a counted entry lacks a plural category its language uses
or holds one it does not use; when an email exists in one language and not in another, lacks its subject or body, or
uses other values than the English email; when an entry of the server-rendered pages' catalog holds markup; when a key
of that catalog is used by no template or code; and when a template or code uses a key it lacks.

#### Scenario: Missing German key
- **WHEN** a key is added to the English source only
- **THEN** `development/dev ui-check` fails naming the key and the German source file

#### Scenario: Placeholder dropped
- **WHEN** the German entry for "No access to {app}" omits `{app}`
- **THEN** the check fails naming the key

#### Scenario: Unused key
- **WHEN** the last template using a key stops using it and the key stays in the catalogs
- **THEN** the check fails naming the key

#### Scenario: Markup in a catalog
- **WHEN** an entry's text contains `<b>`
- **THEN** the check fails naming the key

#### Scenario: Generated file edited
- **WHEN** a generated German catalog is edited by hand and the source is not
- **THEN** `development/dev ui-check` fails naming the file

### Requirement: App languages
My profile and the admin app SHALL be offered in the languages of the server-rendered pages, every language but English
addressing the reader formally. Every text either shows, other than values from the directory, a theme or a client, SHALL come from
catalogs compiled into that app, one per language; an entry that states a count SHALL be chosen by the
language's CLDR plural rules. Each app SHALL run in the language decided for the browser on the host that serves it, by
the first of these sources that names an offered language: the browser's pick, being the request's `lang`
parameter (which is kept as on a page), else the language cookie; the `Accept-Language` header;
`IDP_DEFAULT_LANGUAGE`. The signed-in user's language SHALL NOT decide it. The entry page's root element SHALL
carry that language and its writing direction, and the API's description of the caller SHALL name it as
`language`; an app whose entry page named another SHALL switch to it when it first loads the caller. When more than one language is offered, the app's top bar
SHALL show a language menu: a button naming the current language in that language, with an accessible name
stating that it chooses the language, opening a menu of every offered language, each named in its own
language and marked with it, the current one marked as chosen, operable by keyboard. Choosing a language
SHALL switch the app's texts without reloading the page and SHALL store the choice as stated by the app.
Dates and numbers SHALL be written in the app's language, except dates an app writes in the ISO form
(2027-03-31). An API error SHALL be shown in the app's language
when the catalog has an entry for its code or, for a code that carries several messages, for its message,
and as the server sent it otherwise. The frontend build SHALL fail when a translation lacks a key of the
English catalog or holds a key it lacks, or when a template names a key its catalog lacks.

#### Scenario: Start in the picked language
- **WHEN** a browser that picked Deutsch on `/login` and sends `Accept-Language: en` opens `/profile/`
- **THEN** the entry page's root element carries `lang="de"` and `dir="ltr"`, and the app is German

#### Scenario: Menu of every language
- **WHEN** alice opens the language menu of My profile
- **THEN** it lists English, Deutsch, Español, Français, 日本語, 한국어 and 简体中文, in this order

#### Scenario: User's language decides no app
- **WHEN** alice, whose language is `de`, opens `/profile/` in a browser without a pick sending `Accept-Language: en`
- **THEN** the entry page's root element carries `lang="en"` and the app is English

#### Scenario: Entry page served without the language
- **WHEN** the entry page of My profile is served with `lang="en"` by a development server, and `GET /api/me` names `language` `de`
- **THEN** the app switches to German when it has loaded the profile

#### Scenario: German dates
- **WHEN** alice reads her allowed apps in German and wiki was allowed on 1 December 2026
- **THEN** the date reads `01.12.2026`

#### Scenario: Error by code
- **WHEN** My profile is German and the API refuses a group request with `requested`
- **THEN** the row says "Für diese Gruppe ist bereits eine Anfrage offen."

#### Scenario: Missing German key
- **WHEN** a key is added to My profile's English catalog only
- **THEN** `development/dev ui-check` fails naming the key

#### Scenario: Admin app on its own host
- **WHEN** `IDP_ADMIN_URL` is set, alice, whose language is `de`, enters the administration in a browser that holds no pick on the admin host and sends `Accept-Language: en`
- **THEN** the admin app's entry page carries `lang="en"` and the app is English

#### Scenario: Audit step in German
- **WHEN** the admin app is German and the audit log lists a failed sign-in at the step `password`
- **THEN** the step reads "Passwort", and the event's action reads in German

### Requirement: Documentation export
The binary SHALL write its embedded documentation site to a folder with the command `idp docs export <dir>`, and
exit. The command SHALL read no configuration, credentials or database, and SHALL NOT start the server. It SHALL
write every file of the site under its embedded path, with the same bytes the server serves under `/docs/`. It
SHALL create `<dir>` when it does not exist, and SHALL refuse, without writing anything, a `<dir>` that holds any
entry. It SHALL exit 0 when every file is written, 2 on wrong arguments, and 1 otherwise, including a binary
built without the site.

#### Scenario: Export
- **WHEN** `idp docs export /tmp/out` runs on a binary with the site built, with no `IDP_*` variable set
- **THEN** `/tmp/out/index.html` exists with the bytes the server answers at `/docs/`, and the command exits 0

#### Scenario: Folder not empty
- **WHEN** `idp docs export /tmp/out` runs and `/tmp/out` holds a file
- **THEN** the command exits 1 naming `/tmp/out`, and writes nothing

#### Scenario: Wrong arguments
- **WHEN** `idp docs` or `idp docs export` without a folder, or with an extra argument, runs
- **THEN** the command exits 2 with a usage line on standard error

#### Scenario: No built site
- **WHEN** the binary has no built site
- **THEN** `idp docs export <dir>` exits 1 naming the missing build, and writes nothing

### Requirement: Documentation search
The documentation site SHALL be searchable without any server-side search: the build SHALL write a search index into
the site, under `pagefind/`, covering the text of every page and not the top bar, the menu, or the not-found page.
The `pagefind/` files SHALL be served under `/docs/` like every other file of the site, and `idp docs export` SHALL
write them. A page SHALL show a search box in its top bar only when its script runs; without script the box is
absent and the page is the same as before. Typing a word SHALL list the matching pages, each with its title, a
short excerpt and a link to the page. The search SHALL run in the reader's browser with no request for anything but
the site's own files.

#### Scenario: Search index in the build
- **WHEN** the documentation site is built
- **THEN** `pagefind/pagefind.js` exists in the site, and the index covers `/docs/passkeys/` but not `/docs/404.html`

#### Scenario: Search from a page
- **WHEN** a reader types `passkey` in the search box on `/docs/`
- **THEN** the list shows the page "Passkeys" with an excerpt and a link to `/docs/passkeys/`

#### Scenario: Without script
- **WHEN** a page is read with script disabled
- **THEN** no search box is shown, and the page's text and menu are the same as before

#### Scenario: Export
- **WHEN** `idp docs export <dir>` runs
- **THEN** `<dir>/pagefind/pagefind.js` is written with the bytes the server answers at `/docs/pagefind/pagefind.js`

