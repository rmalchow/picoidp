## MODIFIED Requirements

### Requirement: Settings configuration
`IDP_SETTINGS_FILE` SHALL be optional and, when set, SHALL name a YAML file holding at most the keys
`default`, mapping fields of the default's settings to values, and `clients`, mapping client ids to the
fields of that client's settings. A field of a client SHALL be a theme field. A field of the default SHALL
be any theme field or field of the sign-in setting, under its API name, or `theme_overridable`, naming the
theme fields clients may override. The sign-up folder SHALL be `signup_folder`, given as an absolute
folder path from the root folder; `second_factor_methods` and `admin_second_factor_methods` SHALL be lists
of methods, `[]` meaning none or, for the admin app, the server's. A logo or background SHALL be given as
an absolute path to an image file.

Every scalar field of the default SHALL also be configurable by the variable `IDP_SETTING_` followed by the
field's name in upper case; `theme_overridable`, `second_factor_methods` and `admin_second_factor_methods`
as a comma-separated list, `second_factor_methods` also as `none` for the empty list. A variable SHALL take
precedence over the file, and an empty variable SHALL configure nothing. The file and the variables SHALL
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
those rules refuse. The former fields `second_factors` and `passkey_sign_in`, in the file and as
variables, SHALL refuse the start like any unknown field, the message spelling out the replacement of the
value given: `none` or `[]` as `second_factor_required` false; a list as `second_factor_required` true and
`second_factor_methods` the list without `mail`, with `mail_fallback` true where it named `mail`;
`passkey_sign_in` as `passkey_first_factor`. The binary SHALL refuse to start, naming the configured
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
- **WHEN** the settings file sets `default.second_factor_methods: []` and `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` is set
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
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=none` is set while `second_factor_required` is on and neither `passkey_first_factor` nor `mail_fallback` is on
- **THEN** the binary refuses to start, naming `IDP_SETTING_SECOND_FACTOR_METHODS`

#### Scenario: Unmeetable admin app refused
- **WHEN** the settings file sets `default.admin_second_factor_methods: [passkey]` and `IDP_SETTING_SECOND_FACTOR_METHODS=totp` is set
- **THEN** the binary refuses to start, naming both

#### Scenario: Passkey sign-in by variable
- **WHEN** `IDP_SETTING_PASSKEY_FIRST_FACTOR=true` is set
- **THEN** passkeys can sign in on their own

#### Scenario: Admin app by variable
- **WHEN** `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS=passkey` is set
- **THEN** only a passkey counts as second factor for the admin app

#### Scenario: Unknown method
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=sms` or `IDP_SETTING_SECOND_FACTOR_METHODS=mail` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_SECOND_FACTOR_METHODS`

#### Scenario: Former field by variable after the upgrade
- **WHEN** `IDP_SETTING_SECOND_FACTORS=totp,passkey` is set
- **THEN** the binary refuses to start, and the message says to set `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` and `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` instead

#### Scenario: No second factor by the former variable
- **WHEN** `IDP_SETTING_SECOND_FACTORS=none` is set
- **THEN** the binary refuses to start, and the message says to set `IDP_SETTING_SECOND_FACTOR_REQUIRED=false` instead

#### Scenario: Former field in the file after the upgrade
- **WHEN** the settings file sets `default.passkey_sign_in: true`
- **THEN** the binary refuses to start, and the message says to set `default.passkey_first_factor: true` instead

#### Scenario: Removed setting by variable
- **WHEN** `IDP_SETTING_SIGN_IN=passkey` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_SIGN_IN`

#### Scenario: Former field by variable
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_REQUIRE_MFA`

#### Scenario: Empty variable
- **WHEN** the settings file sets `default.accent: "#0b5cad"` and `IDP_SETTING_ACCENT` is set to the empty string
- **THEN** the default's accent is `#0b5cad`

#### Scenario: Theme overrides from the file
- **WHEN** the settings file sets `default.theme_overridable: [wordmark, heading]`
- **THEN** clients may override exactly the wordmark and the heading of the theme

#### Scenario: Theme overrides by variable
- **WHEN** `IDP_SETTING_THEME_OVERRIDABLE=heading, message` is set
- **THEN** clients may override exactly the heading and the message of the theme

#### Scenario: Sign-in field in the theme list
- **WHEN** the settings file sets `default.theme_overridable: [heading, second_factor_methods]`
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
- **WHEN** `IDP_SETTING_ACCENT=#f59e0b` is set
- **THEN** the binary starts and the default accent is `#f59e0b`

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
- **WHEN** the settings file sets `clients.crm.theme_overridable: [heading]`
- **THEN** the binary refuses to start and the message names `clients.crm.theme_overridable`

#### Scenario: Client theme value under a configured lock
- **WHEN** the settings file sets `default.theme_overridable: [heading]` and `clients.crm.logo`
- **THEN** the binary refuses to start and the message names `clients.crm.logo`

#### Scenario: Client not found
- **WHEN** the settings file sets `clients.billing.heading` and no client `billing` exists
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

### Requirement: Attributions page
The idp SHALL serve at `GET /attributions`, without authentication, one server-rendered page crediting
every third-party work the binary carries:
- each built-in application logo with its title, licence and source and, where its licence requires, its
  credit, a note of the change made and its licence text; a logo under its owner's own terms as used under
  them, with a link to them, and a logo drawn unaltered as such;
- the fonts and the UI icons, each with its licence text, or a link to it for one dedicated to the public
  domain;
- the web apps' bundled packages, by linking each app's own package licence list on that host, for every
  app the binary carries and the host serves;
- the Go standard library and every Go module compiled into the binary, each with its version, licence and
  a link to its source.

The licence texts of the Go code SHALL be served as plain text at `GET /attributions/go-modules.txt`, and
the full texts of the licences that require a logo to be accompanied by them as plain text under
`/attributions/licenses/`. The page SHALL state the idp's own licence and that its favicon and built-in
logo are its own, and SHALL say that the marks are their owners' trademarks. It SHALL be the same for every
visitor, signed in or not, and SHALL carry the headers of the sign-in flow's pages and no script.

#### Scenario: Logo credit
- **WHEN** `GET /attributions` arrives without a session
- **THEN** the page lists the built-in logo `forgejo` with the licence `CC-BY-SA-4.0`, its author, its source, the change made and that the rendering is under the same licence

#### Scenario: Owner's own terms and unaltered logos
- **WHEN** the attributions page is served
- **THEN** it lists `harbor` as used under its owner's own terms, linking them, and `openwebui` as shown unaltered

#### Scenario: Copyleft logo licence text
- **WHEN** the page lists `hedgedoc` under `AGPL-3.0-or-later`
- **THEN** it links that licence's full text served under `/attributions/licenses/` as `text/plain`, and names the logo file as its own source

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
