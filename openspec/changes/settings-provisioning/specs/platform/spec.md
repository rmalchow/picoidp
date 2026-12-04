## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Settings configuration
`IDP_SETTINGS_FILE` SHALL be optional and, when set, SHALL name a YAML file holding at most the keys
`default`, mapping fields of the default's settings to values, and `clients`, mapping client ids to the
fields of that client's settings. A field SHALL be any theme or sign-in policy field, under its API name,
except that the sign-up folder SHALL be `signup_folder`, given as an absolute folder path from the root
folder, and that `overridable` SHALL be allowed on the default only, naming policy fields by these same
names. Every scalar field of the default SHALL also be configurable by the variable `IDP_SETTING_`
followed by the field's name in upper case, `overridable` as a comma-separated list; a variable SHALL
take precedence over the file, and an empty variable SHALL configure nothing. A logo or background SHALL
be given as an absolute path to an image file. The file and the variables SHALL be read once, at start; an empty mapping SHALL configure nothing.
The binary SHALL refuse to start, naming `IDP_SETTINGS_FILE`, when the file it names does not exist,
cannot be read, is not a regular file or is larger than 64 KiB. It SHALL refuse to start, naming the
key, on a file that is not one valid YAML document, an anchor, alias, merge key or explicit tag, a key it
does not know, a duplicate key, `null` for a value, a boolean other than `true` or `false`, a text given
as another type, a value or image the theme and policy rules refuse, a malformed client id or folder
path, the built-in admin client's id, and a client field the default's configured `overridable` does not
let clients override. Messages about the file SHALL NOT quote its content other than key paths, line
numbers and the value of a known setting being refused. A client id that names
no client SHALL be logged as a warning and its fields skipped; a folder path that names no folder SHALL
be logged as a warning and configure a folder that does not exist. Configuration SHALL NOT create, change
or delete clients, users, groups or folders.

#### Scenario: Default from the file
- **WHEN** the settings file sets `default.require_mfa: true` and `default.wordmark: ACME`
- **THEN** the default requires a second factor and every page's title ends in `· ACME`

#### Scenario: Variable over the file
- **WHEN** the settings file sets `default.require_mfa: false` and `IDP_SETTING_REQUIRE_MFA=true` is set
- **THEN** the default requires a second factor

#### Scenario: Empty variable
- **WHEN** the settings file sets `default.accent: "#0b5cad"` and `IDP_SETTING_ACCENT` is set to the empty string
- **THEN** the default's accent is `#0b5cad`

#### Scenario: Overridable by variable
- **WHEN** `IDP_SETTING_OVERRIDABLE=require_mfa, signup_folder` is set
- **THEN** clients may override exactly `require_mfa` and `signup_folder_id`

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
- **WHEN** the settings file sets `default.requre_mfa: true`
- **THEN** the binary refuses to start and the message names `default.requre_mfa`

#### Scenario: Boolean spelt yes
- **WHEN** the settings file sets `clients.crm.allow_signup: yes`
- **THEN** the binary refuses to start and the message names `clients.crm.allow_signup`

#### Scenario: Refused accent
- **WHEN** `IDP_SETTING_ACCENT=#f59e0b` is set
- **THEN** the binary refuses to start, and the message names `IDP_SETTING_ACCENT` and states `2.14:1`

#### Scenario: Oversized logo
- **WHEN** the settings file sets `default.logo` to a 3 MiB JPEG
- **THEN** the binary refuses to start and the message names `default.logo`

#### Scenario: Logo normalised
- **WHEN** the settings file sets `default.logo` to a 2000×400 PNG
- **THEN** `/theme/default/logo` serves a PNG of 512×102 pixels

#### Scenario: Overridable on a client
- **WHEN** the settings file sets `clients.crm.overridable: [require_mfa]`
- **THEN** the binary refuses to start and the message names `clients.crm.overridable`

#### Scenario: Client value under a configured lock
- **WHEN** the settings file sets `default.overridable: [require_mfa]` and `clients.crm.allow_signup: true`
- **THEN** the binary refuses to start and the message names `clients.crm.allow_signup`

#### Scenario: Client not found
- **WHEN** the settings file sets `clients.billing.heading` and no client `billing` exists
- **THEN** the binary starts, logs a warning naming `clients.billing`, and configures nothing for any client `billing`

#### Scenario: Client created after the start
- **WHEN** the client `billing` of the case above is created while the binary runs
- **THEN** `billing` has no configured settings until the binary is restarted

#### Scenario: Folder by path
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and that folder exists
- **THEN** the default's sign-up folder is that folder

#### Scenario: Folder not found
- **WHEN** the settings file sets `default.allow_signup: true` and `default.signup_folder: /people/signups`, no such folder exists, and the stored default names the folder `signups`
- **THEN** the binary starts, logs a warning naming `default.signup_folder`, and sign-up is closed for the default

#### Scenario: Image read once
- **WHEN** the file named by `default.logo` is replaced while the binary runs
- **THEN** `/theme/default/logo` serves the logo read at start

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
- **WHEN** crm has no stored settings and the settings file sets `clients.crm.heading: Sign in to Sales CRM`
- **THEN** crm's sign-in page shows `Sign in to Sales CRM` and links `/theme/{crm}.css`, which is served

#### Scenario: Configured logo of a client without a stored row
- **WHEN** crm has no stored settings, the settings file sets `clients.crm.logo`, and crm's sign-in page is served
- **THEN** the page shows crm's configured logo from `/theme/{crm}/logo`, not the default's

#### Scenario: Configured client deleted
- **WHEN** the settings file sets `clients.crm.heading`, and crm is deleted while the binary runs
- **THEN** `/theme/{crm}.css` answers 404

#### Scenario: Policy decision
- **WHEN** the stored default sets `require_mfa` off and `IDP_SETTING_REQUIRE_MFA=true` is set
- **THEN** an authorization for a client without an own `require_mfa` demands a second factor

#### Scenario: Configured overridable list
- **WHEN** the settings file sets `default.overridable: []`, and crm's stored own `require_mfa` is off while the stored default lets clients override it
- **THEN** crm's effective `require_mfa` is the default's

#### Scenario: Stored value returns
- **WHEN** the default's accent was stored as `#c2410c`, then configured as `#0b5cad`, and the binary restarts without it configured
- **THEN** the default's accent is `#c2410c`

#### Scenario: Nothing audited
- **WHEN** the binary starts with the default's accent configured
- **THEN** no audit event is recorded
