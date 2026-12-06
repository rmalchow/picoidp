## MODIFIED Requirements

### Requirement: Settings configuration
`IDP_SETTINGS_FILE` SHALL be optional and, when set, SHALL name a YAML file holding at most the keys
`default`, mapping fields of the default's settings to values, and `clients`, mapping client ids to the
fields of that client's settings. A field of the default SHALL be any theme field or field of the sign-in
setting, under its API name, except that the sign-up folder SHALL be `signup_folder`, given as an
absolute folder path from the root folder, `second_factors` a list of methods, `[]` for none, and
`theme_overridable`, naming the theme fields clients may override; a field of a client SHALL be a theme field. Every scalar field of the default SHALL also be
configurable by the variable `IDP_SETTING_` followed by the field's name in upper case,
`theme_overridable` and `second_factors` as a comma-separated list, `second_factors` also as `none`
for the empty list; a variable SHALL take precedence over the file, and an
empty variable SHALL configure nothing. A logo or background SHALL be given as an absolute path to an
image file. The file and the variables SHALL be read once, at start; an empty mapping SHALL configure
nothing. The binary SHALL refuse to start, naming `IDP_SETTINGS_FILE`, when the file it names does not
exist, cannot be read, is not a regular file or is larger than 64 KiB. It SHALL refuse to start, naming
the key, on a file that is not one valid YAML document, an anchor, alias, merge key or explicit tag, a key
it does not know, a duplicate key, `null` for a value, a boolean other than `true` or `false`, a text
given as another type, a value or image the theme and sign-in setting rules refuse, a malformed client id
or folder path, the built-in admin client's id, a field of the sign-in setting or `theme_overridable`
under a client, saying that it is server-wide, a field in `theme_overridable` that is not a theme field,
and a client field the default's configured `theme_overridable` does not let clients override; it SHALL
refuse to start, naming the variable, on a variable `IDP_SETTING_…` naming no field or a value those rules
refuse. Messages about the file SHALL NOT quote its content other than key paths, line numbers and the
value of a known setting being refused. A client id that names no client SHALL be logged as a warning and
its fields skipped; a folder path that names no folder SHALL be logged as a warning and configure a
folder that does not exist. Configuration SHALL NOT create, change or delete clients, users, groups or
folders.

#### Scenario: Default from the file
- **WHEN** the settings file sets `default.second_factors: [passkey]` and `default.wordmark: ACME`
- **THEN** the passkey is the only second factor on and every page's title ends in `· ACME`

#### Scenario: Variable over the file
- **WHEN** the settings file sets `default.second_factors: []` and `IDP_SETTING_SECOND_FACTORS=totp,mail` is set
- **THEN** the authenticator app and code by mail are the second factors on

#### Scenario: No second factor by variable
- **WHEN** `IDP_SETTING_SECOND_FACTORS=none` is set
- **THEN** no second factor is on and a password alone signs in

#### Scenario: Passkey sign-in by variable
- **WHEN** `IDP_SETTING_PASSKEY_SIGN_IN=true` is set
- **THEN** passkeys can sign in on their own

#### Scenario: Unknown method
- **WHEN** `IDP_SETTING_SECOND_FACTORS=sms` is set
- **THEN** the binary refuses to start and the message names `IDP_SETTING_SECOND_FACTORS`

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
- **WHEN** the settings file sets `default.theme_overridable: [heading, second_factors]`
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

#### Scenario: Sign-in decision
- **WHEN** the stored `second_factors` is empty and `IDP_SETTING_SECOND_FACTORS=totp` is set
- **THEN** an authorization from a session of `password` needs a second factor

#### Scenario: Stored value returns
- **WHEN** the default's accent was stored as `#c2410c`, then configured as `#0b5cad`, and the binary restarts without it configured
- **THEN** the default's accent is `#c2410c`

#### Scenario: Nothing audited
- **WHEN** the binary starts with the default's accent configured
- **THEN** no audit event is recorded
