## Why

Every **setting** of this idp (the word used below for the one row of values per scope in the
`settings` table: the login theme and the sign-in policy) can today only be changed by an
administrator, in the admin app or over the admin API. A *scope* is either the **default**, which
applies to the whole idp, or **one client** (an OpenID Connect application such as `crm` or `wiki` in
the dev seed, `backend/scripts/seed/plan.go`), whose own values override the default's field by field.

That makes a fresh deployment come up blank: the built-in look (`PicoIDP`, the blue accent `#0b5cad`),
no second factor demanded, no sign-up. Someone has to sign in as the bootstrap administrator and click
through Settings before the idp looks and behaves as intended, and nothing stops a later administrator
from clicking it back. An operator who keeps the rest of the deployment in files (a compose file, a
Helm chart, an `.env`) has no way to say "this idp requires MFA, its accent is `#0b5cad`, and that is
not up for discussion in the admin app".

The owner asked for it on 2026-12-04: "keep an eye on how things can be preconfigured via .yaml files /
env vars". The shaping proposal `docs/proposals/sign-in-policy/index.html` settled the shape in its § 7
"Preconfiguration", its Rejected list and its Decided list; this change is **B3** of that proposal's
split (`changes.html`), the last of the series `login-theming` → `admin-theming-ui` → `sign-in-policy`
→ `self-signup` → `settings-provisioning`. It comes last because it covers every setting the earlier
changes introduced. With it, the proposal is fully carried and can be archived.

## What Changes

### A settings file: `IDP_SETTINGS_FILE`

A new, optional environment variable `IDP_SETTINGS_FILE` names a YAML file. YAML is the indentation-based
configuration format compose files and Kubernetes manifests are written in; the owner asked for it by
name. The file has two optional top-level keys: `default:` for the default scope and `clients:` for
clients, keyed by their **client id** (the `client_id` an application sends, e.g. `crm`, not the
object's UUID). Under each, any setting may appear:

```yaml
# IDP_SETTINGS_FILE=/etc/idp/settings.yaml
default:
  wordmark: ACME
  heading: Sign in to ACME
  message: |
    Use your ACME account.
    Trouble signing in? Call 1234.
  accent: "#0b5cad"
  logo: /etc/idp/acme.png          # read at start, normalised exactly like an upload
  background: /etc/idp/office.jpg
  require_mfa: true
  require_passkey: false
  allow_signup: false
  require_approval: true
  signup_folder: /people/signups   # a folder path from the root, not an id
  overridable: [require_mfa, allow_signup, signup_folder]
clients:
  crm:
    heading: Sign in to Sales CRM
    allow_signup: true
```

- **Theming** fields: `wordmark`, `heading`, `message`, `accent` (texts and the colour, checked by the
  same rules as in the admin app: lengths, single line, the accent's 4.5:1 contrast), `logo` and
  `background` (absolute paths to PNG, JPEG or WebP files, read once at start and scaled and re-encoded
  by the same code an upload goes through).
- **Policy** fields: `require_mfa`, `require_passkey`, `allow_signup`, `require_approval` (YAML booleans
  `true`/`false`), `signup_folder` (a folder **path** such as `/people/signups`: the database keeps
  folder ids, but an id cannot be known before the folder exists, and a path can), and, on the default
  only, `overridable`, the list of policy fields clients may override (the "Clients may override"
  switches of the Settings page).

### Environment variables for the default: `IDP_SETTING_<FIELD>`

For the common one-liner in a compose file, each scalar field of the **default** can also be set by an
environment variable named after it, upper-cased: `IDP_SETTING_REQUIRE_MFA=true`,
`IDP_SETTING_ACCENT=#0b5cad`, `IDP_SETTING_OVERRIDABLE=require_mfa,allow_signup`,
`IDP_SETTING_SIGNUP_FOLDER=/people/signups`, `IDP_SETTING_LOGO=/etc/idp/acme.png`. A variable wins over
the same field in the file. Per-client values exist only in the file: client ids and field names both
contain underscores, so a name like `IDP_SETTING_CRM_REQUIRE_MFA` could mean the field `require_mfa` of
the client `crm` or the field `mfa` (none) of a client `crm_require`, and an upper-cased name cannot say
which client id was meant (`crm` and `CRM` are not the same text, and client ids are lower case).

### Configured values are authoritative, not a seed

A value set by configuration **wins over the database at every read**: the sign-in page, the theme
stylesheet, every authorization's policy decision and the admin API all see it. The value stored in the
database for that field is kept untouched but ignored while the configuration sets the field.

- The admin API refuses to change a configured field: `409 Conflict`, error code `configured`, naming the
  field, with the message "set by configuration". Sending the configured value itself is accepted and
  changes nothing, as for a client field locked by the default today.
- The admin API's `GET` answers for themes and policies gain a `configured` object, mapping each
  configured field to its source: `"IDP_SETTINGS_FILE"` or the variable's name, e.g.
  `{"accent": "IDP_SETTING_ACCENT", "require_mfa": "IDP_SETTINGS_FILE"}`.
- The admin app shows a configured field with a lock and "Set by configuration (IDP_SETTING_ACCENT)" or
  "Set by the settings file", and offers no way to change it. Every field not configured stays editable
  exactly as before.

### Read once, at start; mistakes stop the start

The file and variables are read once, when the binary starts. Changing them takes a restart.

- `IDP_SETTINGS_FILE` naming a file that is missing, unreadable, not a regular file or over 64 KiB, a
  file that does not parse, YAML anchors, aliases, merge keys or tags, an unknown key anywhere (`colour:`, a misspelt `requre_mfa:`), a value
  the admin API would refuse (accent `#f59e0b`, too light), an unreadable or oversized image, an
  `IDP_SETTING_*` variable that names no field, or a boolean other than `true`/`false` **stops the start**
  with a message naming the key and its line, e.g. `IDP_SETTINGS_FILE: line 2: default.accent: white
  text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed`. The messages are the idp's own
  and never quote the file beyond a refused setting's value, so a variable pointed at the wrong file (a
  secrets file) does not leak it into the logs.
- A value starting with `#` must be quoted (`accent: "#0b5cad"`): unquoted, YAML reads the rest of the
  line as a comment, and the message for the resulting empty value says so.
- A client id that names no client, or a folder path that names no folder, is **logged as a warning**
  instead: the client or folder may simply not have been created yet. The client's values are skipped;
  the folder is treated as a folder that does not exist, so sign-up stays closed for that scope (a
  deviation from § 7's "skipped", awaiting the owner's confirmation; design Decision 6). A restart
  after creating it applies it.

### Only settings

Clients, users, folders, groups and ACLs are **not** provisioned this way. Creating objects from a file
would be a different, much larger feature (identity of objects across restarts, deletion, conflicts with
what administrators did since); the proposal ruled it out.

### One new dependency

A YAML parser, `go.yaml.in/yaml/v3`, the maintained continuation of `gopkg.in/yaml.v3` under the YAML
organisation. It is already in the module graph (`pressly/goose` and `go-webauthn` require it), so
`go.sum` gains no new module. The proposal accepted the dependency as the price of YAML.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: configuration comes from `IDP_` variables **and** the settings file; the settings file,
  the `IDP_SETTING_*` variables, their validation at start; configured settings laid over the stored
  ones at every read, writes to them refused, nothing about them audited.
- `admin-api`: theme and sign-in policy answers report configured fields with their source; writes to a
  configured field are refused with 409.
- `admin-ui`: the Theming and Sign-in sections show configured fields locked, naming their source.

`theming`, `oidc` and `signup` keep their text: their requirements speak of the default's and a client's
values, and the `platform` requirement "Configured settings" makes a configured value take the place of
the stored one wherever a value is read (design Decision 13).

## Impact

- **Backend**: `internal/config` (new `settings.go`: reading and validating the file and the variables,
  the images normalised; `IDP_SETTINGS_FILE` known), `internal/directory` (the overlay around
  `readSettings` and `ThemeImage`, writes refusing configured fields, `FolderByPath`, exported
  validators for the theme texts, the accent, client ids and folder names), `internal/web` (`configured` in the theme and policy
  answers and in the answers of every write, which re-read through the overlay; the 409; the image
  `PUT`/`DELETE` refused before the body is read), `cmd/idp/main.go`
  (resolving client ids and folder paths after the bootstrap, the warnings).
- **Frontend** (admin app): `admin-api.ts`, `theme-editor.ts`, `policy-editor.ts`, with specs.
- **Docs**: `deployment/README.md` (the two variables, a "Preconfigured settings" section),
  `deployment/settings.example.yaml` (new), `deployment/docker-compose.example.yml` (commented mount),
  `docs/development.md`, `development/.env.example`, `development/docker-compose.yml` (passes
  `IDP_SETTINGS_FILE` and `IDP_SETTING_REQUIRE_MFA` through, empty by default).
- **Dev seed** (`backend/scripts/seed`): unchanged. It writes through the store without the
  configuration, so it is not refused; what it writes to a configured field stays hidden.
- **No migration, no table, no column, no endpoint.** One new environment variable
  (`IDP_SETTINGS_FILE`) and one family (`IDP_SETTING_<FIELD>`), one new direct dependency.
