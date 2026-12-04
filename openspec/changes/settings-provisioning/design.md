## Context

### Where things stand after `self-signup` (B2)

All settings live in one table, `settings`, one row per **scope**. A scope is the **default** (the row
whose `id` is the nil UUID `00000000-0000-0000-0000-000000000000`, `directory.DefaultSettingsID`) or
**one client** (the row whose `id` is the client object's UUID). A row has two groups of columns:

| Group | Columns | Introduced by |
|---|---|---|
| theme | `wordmark`, `heading`, `message`, `accent`, `logo` + `logo_type` + `logo_digest`, `background` + `background_type` + `background_digest` | `login-theming` |
| policy | `require_mfa`, `require_passkey`, `allow_signup`, `require_approval` (nullable booleans), `signup_folder_id` (nullable UUID, no foreign key), `overridable` (text, the default's only) | `sign-in-policy`, `self-signup` |

"Empty" (`""` for a text, `NULL` for a boolean or the folder) means **inherit**: on a client, take the
default's value; on the default, take the built-in value (the `PicoIDP` look, a policy switch off, no
sign-up folder). `overridable` is the default's list of policy fields clients may set for themselves,
stored space-separated in canonical order, e.g. `require_mfa allow_signup signup_folder_id`; a policy
field not in it is **locked**: a client's own value for it is kept but has no effect
(`directory.Effective`, `directory.Locked` in `backend/internal/directory/policy.go`).

Every read of the settings goes through **one function**, `readSettings` in
`backend/internal/directory/settings.go`. It returns the default's row and one client's row (by object
id or by `client_id`), never the image bytes. Every public read wraps it:

| Public read | Used by |
|---|---|
| `Settings(id)` | `GET /api/theme`, `GET /api/clients/{id}/theme`, `ThemeImageDigest` (the 304 of `/theme/{key}/logo`) |
| `SettingsPair(id)` | `/theme/{key}.css`, `/theme/{key}/…` (the 404 decision), `GET /api/policy`, `GET /api/clients/{id}/policy` |
| `PageSettings(slug)` | every server-rendered page's theme |
| `PolicyFor(id)` | `Authorize`, the token grants (`grantAlive`), the admin session and the one-host admin gate |
| `PolicyBySlug(slug)` | `POST /login` (is the pending sign-in passkey-only?) |
| `SignUpFor(slug)` | `/login`'s "Create one" link, `/signup`, the sign-up link pages |

The image bytes have their own one read, `readThemeImage`, used by `ThemeImage` (the 200 of
`/theme/{key}/logo`) and inside `SetThemeImage` (the old image's size for the audit trail).

**Writes never go through `readSettings`.** `UpdateTheme`, `SetThemeImage` and `UpdatePolicy` lock the
scope (`lockScope`), read the raw row with `takeSettings` inside their transaction, change only the
columns that changed, and record one `theme.update` or `policy.update` audit event with old and new
values. The one exception: `UpdatePolicy` on a client reads the default's row, unlocked, to know which
fields are locked (sign-in-policy design.md Decision 10: "the check is a courtesy, `Effective` is the
enforcement").

The earlier changes left this change three notes, which this design follows:

- `login-theming` design.md Decision 15: "`settings-provisioning` … only has to wrap `readSettings` (and
  `readThemeImage`, for images configured as files) and refuse writes to configured fields; no caller
  changes."
- `sign-in-policy` design.md Decision 16: "B3 wraps `readSettings` (and refuses writes to configured
  fields with 409) … the editor's lock cell is where a 'set by configuration' mark goes."
- `self-signup` design.md Decision 19: "B3's YAML names the folder by path (`signup_folder:
  /people/signups`). The store keeps ids. B3 adds `directory.FolderByPath(ctx, path string) (Folder,
  error)` in `folders.go`: split on `/`, walk from the root by `name_key`…"

### How configuration is read today

`backend/internal/config/config.go`, `Load(environ)`, reads every `IDP_` variable from a fixed table
`known` (name → default), validates all of them, and returns **one** error listing every offending
variable (`config.Error`, one `NAME: problem` per line). `cmd/idp/main.go` prints it and exits with
status 2, before any log handler or database exists. An `IDP_` variable that is not in `known` is
returned separately and logged as a warning ("unknown setting, ignored", by name only: its value might
be a secret pasted into the wrong variable). An empty value counts as unset (`get` falls back to the
default), so `IDP_MAIL_FROM: ${IDP_MAIL_FROM:-}` in a compose file means "not set".

`config` already imports `directory` (for `ValidateUsername` and `ValidateEmail` of the bootstrap
administrator), so validating theme texts and normalising images from `config` adds no import cycle.

The variables are documented in `deployment/README.md` (the table under "Run"),
`deployment/docker-compose.example.yml` (comments), `development/.env.example` and
`docs/development.md`.

## Goals / Non-Goals

**Goals:**

- Every setting, theme and policy, default and per client, can be fixed by a YAML file named by
  `IDP_SETTINGS_FILE`; the default's scalar fields also by `IDP_SETTING_<FIELD>` variables.
- A configured value is **authoritative**: it wins at every read, the admin API refuses to change it, the
  admin app shows it locked with its source.
- Read once at start; every mistake that can be found without the database stops the start naming the
  key; what needs the database (client ids, folder paths) warns.
- No caller of the settings changes: the overlay sits under `readSettings` and `readThemeImage`.

**Non-Goals:**

- Provisioning clients, users, folders, groups, memberships or ACLs.
- Reloading the configuration without a restart (no `SIGHUP`, no file watching).
- Configuring settings of the built-in admin client `idp-admin` (it has none of its own today).
- Any migration, table, column or endpoint.

## Decisions

Decisions marked **(decided 2026-12-04 while the owner was away, revisit if wrong)** were not settled
by the proposal § 7; everything else restates § 7 and its Rejected and Decided lists.

### 1. Two phases: validate everything at config time, resolve names after the bootstrap

Reading the configuration splits along what needs the database:

```
config.Load(environ)                        no log, no database; errors → exit 2, one message
 ├─ IDP_SETTINGS_FILE: read, YAML-decode strictly (Decision 2)
 ├─ IDP_SETTING_*: parse (Decision 4), laid over the file's default
 ├─ every value validated by the admin API's own rules (Decision 3)
 └─ every image read and normalised (Decision 5)
      ↓  cfg.Settings: *directory.Configured, client ids and folder paths still as text
main: log → database → migrations → … → dir.Bootstrap → dir.FillSearchKeys
      ↓
dir.Configure(ctx, cfg.Settings)            needs the database; problems → warnings
 ├─ client ids → object ids (Decision 7)
 ├─ folder paths → folder ids, FolderByPath (Decision 6)
 └─ installs the overlay; one info line "settings configured"
      ↓
listener opens
```

- Errors from the first phase join the existing `config.Error`, so a bad accent and a missing
  `IDP_SMTP_URL` are reported **together** in one message, as every configuration error is today. The
  key is named with its source: `IDP_SETTINGS_FILE: default.accent: …`, `IDP_SETTING_REQUIRE_MFA: must
  be true or false (got "yes")`.
- The second phase runs **after** `dir.Bootstrap` (which creates the root folder's first content on an
  empty database) and `FillSearchKeys` (which fills `name_key` on rows written before migration 00012;
  `FolderByPath` matches by it), and **before** the listener opens, so no request ever sees the settings
  without the overlay.
- The YAML parser is imported only by `internal/config`; `directory` sees a plain Go struct.

Rejected: reading the file in `directory` at `dir.Configure` time. Its errors would then come after
the database is open and migrated, one at a time, through the logger, instead of in the one message
that lists every bad variable. A typo in an accent should not migrate a database first.

### 2. The file: strict YAML

```yaml
default:            # optional
  <field>: <value>
clients:            # optional
  <client_id>:
    <field>: <value>
```

- **Unknown keys are errors**, at every level, naming the path: `colour` under `default` →
  `IDP_SETTINGS_FILE: default.colour: unknown setting`; `overridable` under a client →
  `clients.crm.overridable: only the default has overridable fields`. The parser's
  `Decoder.KnownFields(true)` refuses unknown struct fields; the client map is checked by hand. A
  misspelt `requre_mfa: true` that were silently ignored would leave the idp **without** the MFA
  requirement its operator believes in: of all mistakes, the most dangerous one to forgive.
- **Duplicate keys are errors** (the parser refuses them in a mapping).
- **One document.** A second document (`---` followed by more) is refused: it would otherwise be
  silently ignored. An empty file, or one holding only comments, configures nothing and is accepted.
- **`null` is refused** wherever a value is expected (`require_mfa:` with nothing after it, `heading:
  ~`), naming the key: "omit the key to leave it unconfigured". `null` in the admin API means "unset,
  inherit"; in the file that is what leaving the key out means, and two spellings of one thing invite
  the question which one wins. **(decided 2026-12-04 while the owner was away, revisit if wrong)**
  `default:` or `crm:` with nothing under it is an empty mapping, not a value, and is accepted.
- **Booleans are `true` or `false`.** YAML 1.1 also reads `yes`, `no`, `on`, `off` as booleans, and the
  parser accepts them in a boolean field for compatibility; the field type here refuses everything but
  the two YAML 1.2 spellings (a small `UnmarshalYAML` on a `strictBool`). `require_mfa: "true"` (a
  quoted string) is refused too.
- **Texts are YAML strings.** `message: |` keeps line breaks; a number or boolean where a text is
  expected (`wordmark: 2026`) is refused rather than turned into `"2026"`. An empty string `""` is a
  value: on a client, "inherit the default's, and nobody may change that"; on the default, "the built-in
  value, fixed".
- **Messages quote no file content** beyond the offending value of a setting, which is never a secret
  (Decision 15).

Example of a refused file and its message (exit status 2, nothing opened):

```yaml
default:
  accent: "#f59e0b"
  requre_mfa: true
clients:
  crm:
    overridable: [require_mfa]
```

```
idp: invalid configuration:
  IDP_SETTINGS_FILE: default.accent: white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed
  IDP_SETTINGS_FILE: default.requre_mfa: unknown setting
  IDP_SETTINGS_FILE: clients.crm.overridable: only the default has overridable fields
```

(A YAML syntax error stops decoding at the first one; the parser reports its line.)

### 3. Field names, and values checked by the API's own rules

| Configuration (file key, `IDP_SETTING_` suffix) | API field | Value | Checked by |
|---|---|---|---|
| `wordmark` / `WORDMARK` | `wordmark` | text, ≤ 40, one line | `normalizeText` (`theme.go`) |
| `heading` / `HEADING` | `heading` | text, ≤ 80, one line | `normalizeText` |
| `message` / `MESSAGE` | `message` | text, ≤ 500, line breaks kept | `normalizeText` |
| `accent` / `ACCENT` | `accent` | `#rrggbb`, contrast ≥ 4.5:1, stored lower-case | `normalizeAccent` |
| `logo` / `LOGO` | `logo` | absolute path to an image file | `NormalizeLogo` (Decision 5) |
| `background` / `BACKGROUND` | `background` | absolute path to an image file | `NormalizeBackground` |
| `require_mfa`, `require_passkey`, `allow_signup`, `require_approval` / upper-cased | same | `true` / `false` | — |
| `signup_folder` / `SIGNUP_FOLDER` | `signup_folder_id` | folder path (Decision 6) | syntax at start, `FolderByPath` after |
| `overridable` / `OVERRIDABLE` (default only) | `overridable` | list of policy field names | as `canonicalOverridable` |

- The configuration's name for the folder is `signup_folder`, because its value is a path, not an id.
  Inside `overridable`, the configuration uses its own name too: `overridable: [signup_folder]`; it maps
  to `signup_folder_id` in the stored and served list. `signup_folder_id` in the file is an unknown key.
  The admin API keeps its names; the `configured` map (Decision 11) uses the **API's** names, since it
  annotates API fields.
- `directory` exports two small validators, `NormalizeThemeText(field, v string)` and
  `NormalizeAccent(v string)`, wrapping the unexported ones the API's `ThemePatch.normalize` uses, so the
  file and the API cannot drift. The messages are the API's, prefixed with the key.
- `overridable` naming a theming field (`overridable: [accent]`) is refused: theming fields are always
  overridable and are not in `PolicyFields`.

### 4. The variables: `IDP_SETTING_<FIELD>`

- One variable per scalar field of the **default**: `IDP_SETTING_WORDMARK`, `…_HEADING`, `…_MESSAGE`,
  `…_ACCENT`, `…_LOGO`, `…_BACKGROUND`, `…_REQUIRE_MFA`, `…_REQUIRE_PASSKEY`, `…_ALLOW_SIGNUP`,
  `…_REQUIRE_APPROVAL`, `…_SIGNUP_FOLDER`, `…_OVERRIDABLE`. The images are included although § 7 speaks
  of "scalar fields": their value is a path, one string, read exactly as the file's.
  **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- **A variable wins over the file** for the same field, and its source is the variable's name.
- **An empty value means unset**, as for every other `IDP_` variable: `IDP_SETTING_ACCENT=` configures
  nothing, and the file's `accent` (if any) applies. Compose files routinely write `IDP_SETTING_ACCENT:
  ${ACCENT:-}`; reading that as "accent fixed to the built-in value" would lock a field nobody meant to
  lock. To fix a text as empty, use the file (`wordmark: ""`). **(decided 2026-12-04 while the owner was
  away, revisit if wrong)**
- **Booleans**: exactly `true` or `false`, lower case. `1`, `yes`, `on`, `TRUE` are refused naming the
  variable: Go's `strconv.ParseBool` would take `1`, `t` and `TRUE`, and the file does not (Decision 2);
  one spelling in both places.
- **`IDP_SETTING_OVERRIDABLE`**: names separated by commas, white space around each trimmed:
  `require_mfa, allow_signup,signup_folder`. An empty item (`require_mfa,,allow_signup`, a trailing
  comma) is refused. The empty list ("clients may override nothing, fixed") cannot be written as a
  variable, since an empty variable is unset; it is `overridable: []` in the file. No keyword `none`:
  one more spelling for one rare case.
- **A message keeps its line breaks**: a variable can carry a newline (`$'Line one\nLine two'` in a
  shell, a YAML block scalar in compose); it is normalised like the API's message.
- **An `IDP_SETTING_` variable that names no field stops the start**, naming it:
  `IDP_SETTING_REQUIRE_MFAA: unknown setting`. Elsewhere an unknown `IDP_` variable is only a warning
  (platform "Configuration from the environment"), because a typo there usually falls back to a
  harmless default. Here the prefix says the operator meant to fix a setting, and the likely typo is in
  a security switch: `IDP_SETTING_REQUIRE_MFAA=true` warned about and ignored would leave MFA
  unrequired and the field editable. **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- `IDP_SETTINGS_FILE` joins the `known` table (default empty). It does not start with `IDP_SETTING_`
  (the `S` precedes the underscore), so the two never collide.
- **Per-client values have no variables** (proposal, Rejected): `IDP_SETTING_CRM_REQUIRE_MFA` could be
  the field `require_mfa` of `crm` or the field `mfa` of `crm_require`.

### 5. Configured images: read at start, normalised like an upload, held in memory

- The value is an **absolute path**; a relative one is refused (`default.logo: must be an absolute
  path`). Relative to what would be a question with two plausible answers (the working directory, which
  in the image is `/`; the settings file's directory, which does not exist for a variable), so neither.
  **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- The file is read once, at start, with the **upload's limits and code**: at most 2 MiB
  (`MaxThemeImageBytes`; a larger file is not read past 2 MiB + 1 byte), PNG, JPEG or WebP recognised by
  decoding, at most 8192 pixels a side and 12 582 912 in all checked from the header before the pixels
  are decoded, then `NormalizeLogo` / `NormalizeBackground`: scaled down to fit 512×128 or 2560×1600,
  re-encoded from the pixels (a logo as JPEG when given as JPEG and as PNG otherwise, a background
  always as JPEG), metadata dropped, at most 4 MiB after encoding. Any refusal stops the start naming
  the key: `IDP_SETTINGS_FILE: clients.crm.logo: must be at most 2 MiB` / `IDP_SETTING_BACKGROUND: must
  be a PNG, JPEG or WebP image`. A file that cannot be opened is refused naming the key and the OS
  error's text (`no such file or directory`), not its contents.
- The same limits as an upload, although the operator is trusted: the limits are not only a defence,
  they bound the **decode's memory** (some 180 MiB at the peak for a 4096×3072 source), and "normalised
  like an upload" is what § 7 decided. One rule is easier to document than two.
- Images are normalised **one after another** (the existing one-at-a-time semaphore `normalizing`), so
  the peak at start is one decode, as for uploads.
- The normalised bytes stay **in memory** for the life of the process, in the overlay, with their
  content type, SHA-256 digest (the theme files' version and ETag, as for a stored image) and pixel
  size. Each is at most 4 MiB by the stored-size rule; in practice a 512×128 PNG is tens of KiB and a
  2560×1600 JPEG at quality 85 well under 1 MiB. There is no total cap: the number of images is two per
  scope the operator wrote into the file. **(decided 2026-12-04 while the owner was away, revisit if
  wrong)**
- Rejected: reading the file at every request (the image could change or vanish under a running
  binary, against "read once"; every request would decode or at least stat it); writing the normalised
  image into the database at start (that is a seed: Decision 10, and it would rewrite and audit rows at
  every start).

### 6. `signup_folder`: a path from the root, resolved once

- **Syntax**, checked at config time: starts with `/`; `/` alone is the root folder; otherwise segments
  separated by single `/`, none empty, no trailing `/`. `people/signups`, `/people//signups` and
  `/people/signups/` are refused naming the key. Folder names cannot contain `/` (`validateName`), so a
  segment is always exactly one folder name.
- **Matching** by `name_key`, `db.Key` of the segment (NFC, case-folded), the column that already makes
  folder names unique per parent (`UNIQUE (parent_id, name_key)`): `/People/SignUps` finds
  `/people/signups`, exactly as the admin app's uniqueness check would call them the same name.
- **`directory.FolderByPath(ctx, path) (Folder, error)`** in `folders.go`, as `self-signup` Decision 19
  planned: starting at `RootID`, one query per segment (`parent_id = ? AND name_key = ?`),
  `ErrNotFound` at the first missing one. Paths are a few segments deep and the function runs once per
  configured path, at start.
- **A path that names no folder** is logged as a warning (`settings: folder not found`, with the key and
  the path) and the field stays **configured, as a folder that does not exist**: sign-up is closed for
  every scope whose effective folder it is, exactly as for a deleted folder today (signup "Sign-up
  settings"), and the field stays locked in the admin app. § 7 says such a path is "skipped"; skipping
  it outright would let the **stored** `signup_folder_id`, which nobody may see under the configuration
  and which may be stale, take its place, and with `allow_signup: true` configured, open sign-up into a
  folder the operator did not name. Closed is the safe reading of "skipped".
  **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- **Resolved once.** The id found at start is what applies until the next start: moving or renaming the
  folder later keeps it (an id follows the folder); deleting it closes sign-up as for any deleted folder.
  After a restart the path is looked up again, and a renamed folder is then not found (warning).
- The API serves a configured folder that was found as its id, with its reference in `refs`, like a
  stored one; one that was not found as `signup_folder_id: null` with `configured.signup_folder_id`
  set. The admin app's existing warning "sign-up is on without an existing sign-up folder" then
  explains the effect.

### 7. `clients:`, by client id, resolved to object ids once

- Keys are **client ids** (`client_id`, e.g. `crm`), not object UUIDs: they are what an operator knows
  and writes into the client application's own configuration, and they never change after creation
  (directory "Clients").
- **Syntax** at config time: a key that is not a valid client id (`CRM`, `crm portal`) is refused
  naming it. `idp-admin` is refused: the built-in admin client follows the default and has no settings
  of its own (oidc "Sign-in policy"), so its values could never apply.
- **After the bootstrap**, each key is looked up (`ClientBySlug`). One that names no client is logged
  as a warning (`settings: client not found`, the key) and **skipped**: there is nothing to apply it to.
  It applies after a restart once the client exists (§ 7).
- The overlay keys a client's configured values by the **object id found at start**. A client deleted
  after start takes its values with it; one created later under the same client id is a new object and
  gets the configured values only at the next start. This keeps the rule "read once" literal: what
  applies is decided at start.
- `readSettings` by `client_id` (the pages' path) needs the object id to find the configured values when
  the client has no stored row: today that query returns no client row at all then. The overlay holds
  the `client_id → object id` pairs resolved at start; for a `client_id` it knows, it checks the stored
  row's id when a row came back, and otherwise asks `SELECT id FROM clients WHERE slug = ?` (one more
  query, only for a configured client without a stored row; client ids are unique, so a match with
  another id means the client was recreated and gets nothing).

### 8. The overlay

```go
// directory/configured.go
type Configured struct {
	Default ConfiguredScope
	Clients map[string]ConfiguredScope // by client_id, from the file
}
type ConfiguredScope struct {
	Settings     Settings          // values of the configured fields; the rest zero
	Logo, Background *ThemeImage   // normalised at start
	SignupFolder string            // the path, resolved by Configure
	Source       map[string]string // API field name → "IDP_SETTINGS_FILE" | "IDP_SETTING_…"
}
```

`Configure` turns this into the installed overlay: `Default`, and `byID map[uuid.UUID]ConfiguredScope`
plus `bySlug map[string]uuid.UUID`. Then:

- **`readSettings`** reads the rows as today, then for the default and for the client lays each
  configured field over the row's value: `def.Theme.Accent = "#0b5cad"`, `own.Policy.RequireMFA = &f`,
  `def.Policy.Overridable = "require_mfa allow_signup"`, `def.Policy.SignupFolderID = &id` (or a pointer
  to the nil UUID for a folder not found, which no folder has, so every existing "does the folder
  exist" check says no). A configured image sets `LogoType` and `LogoDigest` from the in-memory image.
  A client with configured values but no stored row reports `found` as true: callers use `found` to mean
  "this client has settings" (`/theme/{key}.css` answers 404 for a client without; `SignUpFor` looks the
  client up only when not found).
- **`readThemeImage`** returns the in-memory image for a configured logo or background, without a
  query.
- **`Effective`, `Locked` and every caller are unchanged.** They compute from what `readSettings`
  returns, so the configured overridable list governs the locks, the configured `require_mfa` governs
  every authorization, and the theme files' version follows the configured content.
- **Writes**: `takeSettings` stays raw (the audit trail's old values are stored values). The two places
  a write needs the overlay are the refusal (Decision 10) and `UpdatePolicy`'s lock check on a client,
  which reads the default's row: it lays the default's configured `overridable` over it, so the 409
  `locked` answer and `Effective` agree.
- **No overlay installed** (no file, no variables): `readSettings` behaves byte for byte as today. The
  overlay is a field of `Service` set once before the listener opens and never written again, so it
  needs no lock.

### 9. Configured fields and the override rules

The sign-in policy's override rule (oidc "Sign-in policy") is unchanged; configuration only fixes the
inputs it computes from. What that gives, worked through:

| Configured | Stored | Effective for crm | In the admin app |
|---|---|---|---|
| default `overridable: [require_mfa]` | default's stored list `require_mfa require_passkey` | crm may override `require_mfa` only | the "Clients may override" switches all locked, showing the configured list |
| default `require_mfa: true`, overridable not configured, stored list without `require_mfa` | crm `require_mfa = false` | on (locked by the default) | default's Require MFA locked by configuration; crm's row "Locked by the default", kept value off with Clear |
| `clients.crm.allow_signup: true`, default `overridable` configured **without** `allow_signup` | — | — | **start refused**: `IDP_SETTINGS_FILE: clients.crm.allow_signup: the default does not let clients override allow_signup` |
| `clients.crm.allow_signup: true`, default `overridable` **not** configured, stored list without `allow_signup` | — | off (the default's) | crm's row "Locked by the default", its value "Set by the settings file", no Clear; it takes effect once an administrator lets clients override `allow_signup` |
| default `accent: "#0b5cad"` | crm `accent = #c2410c` | `#c2410c` | default's accent locked; crm's own accent editable |

- **A configured client value under a configured lock is a contradiction in the configuration
  itself**, found at config time, and refused: the operator wrote two lines that cannot both hold.
  **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- **A configured client value under a stored lock** is not a contradiction: the lock is the
  administrators' to lift. It behaves like a kept own value today (no effect, shown as kept), except
  that Clear is not offered: the value is not stored and cannot be cleared.
- **Configuring a default theme field does not lock clients.** Theming has no "clients may override"
  (every client may replace every theme field), and configuration does not add one: `default.accent`
  fixes the default's accent, which is what a client inherits when it sets none. To fix crm's accent,
  configure `clients.crm.accent`. Adding a lock for theming would be a new feature, not a configuration
  of an existing one.

### 10. Writes to configured fields: 409 `configured`

- `PATCH /api/theme`, `PATCH /api/clients/{id}/theme`, `PATCH /api/policy`, `PATCH
  /api/clients/{id}/policy`: a body field naming a configured field with a value **other than the
  configured one** is refused with **409**, error code `configured`, the field named, message "set by
  configuration"; **nothing** in the body is applied (one transaction, as for `locked`). The same value
  is accepted and changes nothing, mirroring the existing rule for locked client fields ("to a value
  other than its current one"): a script that reads a policy, flips one switch and sends the whole
  object back keeps working. `null` (or `""` for a theme text) is a value other than the configured
  one: unsetting a configured field is refused too, unlike a locked one, because the stored value is
  not what applies anyway. **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- Order: the body is decoded and validated first (400, 422), then the configured check (409), then the
  `locked` check (409 `locked`): a field both configured and locked answers `configured`, the more
  permanent reason.
- `PUT` or `DELETE` of `…/logo` or `…/background` on a configured image is refused with 409 naming
  the image, **after** the permission check and **before** the body is read: the 2 MiB is never
  received, as today's permission rule already demands for a refused caller.
- Rejected: refusing any write that **names** a configured field, whatever its value. It would break
  the read-modify-write scripts above for no gain; the locked rule already set the precedent.
- Rejected: silently ignoring writes to configured fields. The caller would see 200 and a value that
  did not change.

### 11. What the API reports: a `configured` map

Every theme and policy answer gains `configured`: an object mapping each configured field of **that
scope** to its source, `{}` when nothing is configured. Field names are the API's; sources are
`"IDP_SETTINGS_FILE"` or the variable's name.

```json
GET /api/policy
{
  "require_mfa": true, "require_passkey": null, "allow_signup": false, "require_approval": true,
  "signup_folder_id": "0193…", "overridable": ["require_mfa", "allow_signup", "signup_folder_id"],
  "configured": {"require_mfa": "IDP_SETTING_REQUIRE_MFA", "allow_signup": "IDP_SETTINGS_FILE",
                 "signup_folder_id": "IDP_SETTINGS_FILE", "overridable": "IDP_SETTINGS_FILE"},
  "signup_clients": [], "refs": {"0193…": {"kind": "folder", "name": "signups", …}}
}
```

- The values beside it are the **configured** values (what applies), not the stored ones.
- A client's answer reports the client's configured fields only. Its `locked` list keeps its meaning
  (fields the default does not let clients override), now computed from the configured `overridable`
  when that is configured; the admin app reads the default's own answer when it needs to say why.
- The source names the variable or the file, **not the file's path**. The path says nothing an
  administrator can act on in the app (they cannot edit the file from there), and the operator knows
  where they put it. **(decided 2026-12-04 while the owner was away, revisit if wrong)**
- Rejected: extending `locked` with configured fields. `locked` means "the default decides" and is
  computed per client; a configured field is fixed for a different reason, with a source, and exists on
  the default too.
- Rejected: a separate endpoint `GET /api/settings/configured`. One more endpoint and one more request
  per page for something every answer can carry in a few bytes.

### 12. Stored values under a configured field: kept, ignored, not shown

- Nothing is written to the database at start, and nothing is deleted: the stored value of a configured
  field stays as it was. Reads do not see it; writes cannot reach it (Decision 10).
- The API does **not** show it. Showing a value that has no effect would need its own place in every
  answer and every editor row, for the rare case of a field that was edited before it was configured.
- Consequence: **removing a field from the configuration brings its stored value back** (at the next
  start). This is the same as withdrawing a lock today brings a client's kept value back (the proposal's
  "Taking the override right away does not erase client values"). Deployment docs say so (Risks).
  **(decided 2026-12-04 while the owner was away, revisit if wrong)**

### 13. Where the rule lives in the specs

- `platform` gets the configuration sources (MODIFIED "Configuration from the environment"; ADDED
  "Settings configuration") and the overlay (ADDED "Configured settings"): one requirement says that a
  configured value takes the place of the stored one wherever a setting is read, that writes to it are
  refused, and that nothing about it is audited.
- `theming`, `oidc` and `signup` speak of "the default's value", "a client's own value", "a stored
  image" and "a client without a stored theme". With "Configured settings" saying that a configured
  value counts as stored, those texts hold unchanged; copying six requirements to add "or configured"
  in each would be the enumeration the specs' register forbids. `changes.html` B3 listed
  `theming/settings` as modified; this is the leaner reading of the same intent.
- `admin-api` (MODIFIED "Theme administration", "Sign-in policy administration") and `admin-ui`
  (MODIFIED "Theme editing", "Sign-in policy editing") change in their text, since the answers and the
  editors visibly change.

### 14. The admin app

`frontend/projects/admin/src/app/`:

- `admin-api.ts`: `configured: Partial<Record<string, string>>` on `Theme`, `DefaultPolicy`,
  `ClientPolicy`.
- A configured row in `theme-editor.ts` and `policy-editor.ts` shows its value as in view mode, the lock
  icon already used for "Locked by the default", and the tag **"Set by configuration
  (IDP_SETTING_ACCENT)"** for a variable or **"Set by the settings file"** for the file; while editing
  it offers neither the own/inherit toggle, nor the value control, nor (images) upload or remove. The
  default's "Clients may override" switches are all fixed when `overridable` is configured, with the
  same tag once, under the column head. `patchOf` never sends a configured field. A section in which
  every field is configured offers no Edit.
- A client's policy row that is both locked by the default and configured for the client shows "Locked
  by the default" and the kept value as "Set by the settings file", without Clear (Decision 9).
- A 409 `configured` (another administrator's restart under a new configuration between load and save)
  is shown at the field, as `locked` is.
- The preview is unchanged: it draws from the values the answers carry, which are the configured ones.

### 15. Audit and logging

- **Nothing is audited.** The audit trail records what an actor did through the idp; a configuration
  is not an action through the idp, it is the deployment. A change of configuration shows up as a
  restart, which the operator's own tooling (git history of the file, the compose file) records. No
  `theme.update` or `policy.update` event is written at start, configured fields never take part in a
  stored change, so no event ever mentions them.
- **Reads are not logged**, as no read of settings is today.
- **At start**, after `Configure`: one info line `settings configured` with the file's path (or none)
  and the configured keys by scope, names only (`default: accent require_mfa overridable; crm:
  heading allow_signup`); one warning per client id or folder path not found. Values are not logged:
  none is a secret, but the message alone can be 500 characters, and the names are what an operator
  looks for. Nothing is logged when nothing is configured.

### 16. The dependency: `go.yaml.in/yaml/v3`

- **Chosen**: `go.yaml.in/yaml/v3`, the continuation of `gopkg.in/yaml.v3` maintained by the YAML
  organisation since the original was archived in 2025; same API (`yaml.NewDecoder`,
  `Decoder.KnownFields(true)`, `yaml.Node`, `Unmarshaler`), no dependencies of its own, pure Go. It is
  already in `backend/go.sum` at v3.0.6, required by `pressly/goose/v3` (v3.0.6) and `go-webauthn`
  (v3.0.5): adding it as a direct requirement pins a module the build already resolves.
- Rejected: `gopkg.in/yaml.v3` (archived, unmaintained); `github.com/goccy/go-yaml` (maintained and
  strict, but a module the graph does not have, with a larger surface); `sigs.k8s.io/yaml` (converts
  YAML to JSON through yaml.v2/v3 and decodes with `encoding/json`; its strict mode exists, but it adds
  a module for a conversion step that only obscures line numbers); `go.yaml.in/yaml/v4` (a newer major
  version of the same project; v3 is what the graph already carries, and nothing here needs v4).
- Rejected (proposal): JSON or TOML instead of YAML, which the owner asked for by name.

### 17. Tests

- `internal/config` (no database): the file's strictness (unknown key at each level, duplicate key,
  second document, `null`, `yes`, quoted `"true"`, a number as a text, `overridable` on a client or
  naming `accent`, `idp-admin` as a key, a malformed client id, a malformed folder path, a relative image
  path); values refused by the API's rules with the API's message prefixed by the key; every error of a
  bad file **and** a bad unrelated variable in one `config.Error`; the variables (each field; empty
  unset; `TRUE` and `1` refused; `IDP_SETTING_OVERRIDABLE` with spaces, with an empty item; an unknown
  `IDP_SETTING_` name refused; a variable over the file with its source); images (a 2000×400 PNG becomes
  a 512×102 PNG; a 3 MiB file refused without being read past the limit; a pixel bomb refused without
  decoding; a missing file named by key); an empty file configures nothing.
- `internal/directory`, **on SQLite, PostgreSQL and MariaDB** (`dbtest`, `development/dev test`):
  `FolderByPath` (`/`, a nested path, case-folded match, missing segment); `Configure` (client found by
  id and by slug, client not found skipped with a warning, folder not found configured as missing, a
  client created after `Configure` gets nothing, a recreated client id gets nothing); the overlay over
  each public read of the table in Context (texts, accent, image digest and bytes, each policy field,
  `overridable` changing `Locked` and `Effective`, `found` true for a configured client without a row);
  writes (`UpdateTheme`, `SetThemeImage`, `UpdatePolicy`) refusing a different value with the
  configured error and writing and recording nothing, accepting the same value as a no-op, and the lock
  check using the configured `overridable`; the stored row untouched throughout; no overlay → the
  existing tests unchanged.
- `internal/web`: `configured` in the four answers (`{}` without configuration); 409 `configured` for
  `PATCH` and for an image `PUT` whose body is not read (a reader that fails the test when read) and
  `DELETE`; the sign-in page, `/theme/{key}.css` and `/theme/{key}/logo` serving configured values; an
  authorization of crm demanding a second factor under a configured `require_mfa`; `TestGoldenPages`
  unchanged without configuration.
- `cmd/idp`: `run` with a bad settings file exits 2 before opening the database; with a client id not
  found it starts and logs the warning.
- Admin app: `theme-editor.spec.ts` and `policy-editor.spec.ts` (the tag with each source, no toggle,
  no upload, no Edit when all configured, `patchOf` without configured fields, the overridable column
  fixed, the locked-and-configured client row without Clear, 409 `configured` at the field).

No migration, so no migration test; the store tests run on all three databases because `FolderByPath`
and the overlay's slug lookup are queries.

### 18. Docs, example file, dev stack, seed

- `deployment/settings.example.yaml`, new: every key, commented, with the dev-seed-like values of the
  worked example below and the image lines commented out (the repository ships no example images).
- `deployment/README.md`: two rows in the "Run" table (`IDP_SETTINGS_FILE`, `IDP_SETTING_<FIELD>`) and
  a "Preconfigured settings" bullet: authoritative, read once, what stops the start and what warns,
  stored values kept and back when the configuration drops a field, nothing audited, a configured
  default policy applies to the administration at once (Risks).
- `deployment/docker-compose.example.yml`: commented lines mounting `./settings.yaml` at
  `/etc/idp/settings.yaml` and setting `IDP_SETTINGS_FILE`, and one `IDP_SETTING_REQUIRE_MFA` example.
- Dev stack: `development/docker-compose.yml` passes `IDP_SETTINGS_FILE: ${IDP_SETTINGS_FILE:-}`
  (empty: nothing configured, the seed works as today); `development/.env.example` shows
  `IDP_SETTINGS_FILE=/app/deployment/settings.example.yaml` commented out (the repository is mounted at
  `/app`); `docs/development.md` says how to try it and that the seed (`backend/scripts/seed`) then gets
  409 `configured` for the fields the file fixes.
- The seed is not changed: it writes settings through the admin API on a dev stack that, by default,
  configures nothing. Teaching it to skip configured fields would serve only the "try it" case.

## Worked example

`development/.env` sets `IDP_SETTINGS_FILE=/app/deployment/settings.example.yaml` and
`IDP_SETTING_REQUIRE_MFA=true`. The file:

```yaml
default:
  wordmark: ACME
  accent: "#0b5cad"
  require_mfa: false             # the variable wins
  allow_signup: true
  signup_folder: /signups        # the dev seed's folder
  overridable: [require_mfa, allow_signup, signup_folder]
clients:
  crm:
    heading: Sign in to Sales CRM
  billing:                       # no such client in the dev seed
    accent: "#c2410c"
```

Start (log, text format):

```
level=WARN msg="settings: client not found" key=clients.billing
level=INFO msg="settings configured" file=/app/deployment/settings.example.yaml default="wordmark accent require_mfa allow_signup signup_folder overridable" crm=heading
```

What applies:

| Read | Answer |
|---|---|
| `/login?return=/oauth2/authorize?client_id=crm…` | `Sign in to Sales CRM`, title `Sign in · ACME`, accent `#0b5cad` |
| crm's effective `require_mfa` | the default's `true` (crm sets none), from `IDP_SETTING_REQUIRE_MFA` |
| `GET /api/policy` | `require_mfa: true`, `configured.require_mfa: "IDP_SETTING_REQUIRE_MFA"`, `configured.allow_signup`, `configured.signup_folder_id`, `configured.overridable`: `"IDP_SETTINGS_FILE"` |
| `GET /api/clients/{crm}/theme` | `heading: "Sign in to Sales CRM"`, `configured: {"heading": "IDP_SETTINGS_FILE"}` |
| `GET /api/clients/{wiki}/theme` | wiki's stored theme, `configured: {}` |

tess, holding `write` on the root folder, tries to relax the default:

```
PATCH /api/policy  {"require_mfa": false}
→ 409 {"error": "configured", "message": "set by configuration", "field": "require_mfa"}
PATCH /api/policy  {"require_mfa": true, "require_passkey": true}
→ 200; require_passkey stored (one policy.update event: require_passkey null → true); require_mfa untouched
```

The seed's earlier `PATCH /api/policy {"overridable": [all five]}` would now answer 409 naming
`overridable`. Removing `IDP_SETTING_REQUIRE_MFA` and restarting: the file's `require_mfa: false` applies,
source `IDP_SETTINGS_FILE`. Removing `require_mfa` from the file too: the stored value applies again
and the row is editable.

## Risks / Trade-offs

- **A configured default policy applies to the administration at once.** `IDP_SETTING_REQUIRE_PASSKEY=true`
  on a deployment whose administrators have no passkey locks them out of the admin app at the next start
  (the admin session must meet the default's policy, admin-api "Caller"), and no one can switch it off
  in the app. The ways back are the ones `sign-in-policy` documented (enrol a passkey in My profile,
  which is exempt) plus, here, removing the setting and restarting. Documented in
  `deployment/README.md`.
- **Removing a field from the configuration brings back a stale stored value** (Decision 12), possibly
  one set years ago. Mitigation: documented; the start's info line lists what is configured, so a diff
  of two start logs shows which fields were released.
- **Configuration and database can disagree silently for a client not found at start** (warning only).
  An operator who misses the warning sees the client's settings editable. Accepted by § 7: refusing the
  start would make a file shared by several deployments, or written before the client is created,
  unusable.
- **A start-time decode per configured image** costs up to ~180 MiB of transient memory and some
  hundreds of milliseconds each; sequential. Accepted: images are few, and the cost is paid once.
- **The overlay is invisible in the database.** A database dump does not show what applies; the
  configuration does. That is the point of "authoritative", and why the API reports `configured`.

## Migration Plan

None: no schema change. Deploying the binary changes nothing until `IDP_SETTINGS_FILE` or an
`IDP_SETTING_*` variable is set. Rolling back to the previous binary with those variables still set
makes it warn about unknown `IDP_` variables (the old binary's rule) and use the stored values, which
were never touched.

## Rejected alternatives

From the proposal (§ 7, Rejected):

- **Configuration as a one-time seed.** The database drifts from the file and nobody knows which one is
  true; authoritative configuration is what "preconfigured" is for.
- **JSON or TOML instead of YAML.** The owner asked for YAML; it costs one dependency, accepted.
- **Env vars for per-client values.** Client ids and field names both contain underscores; per-client
  values go in the file only.
- **Provisioning clients, users and folders.** Not settings; a different feature.

From this change:

- **Reading the file in `directory`, after the database is open** (Decision 1): errors one at a time,
  after a migration.
- **Lenient YAML** (unknown keys warned, `yes` as a boolean): a misspelt security switch would be
  ignored (Decision 2).
- **`null` in the file meaning "unset"** (Decision 2): two spellings for "not configured".
- **An empty variable fixing a field as empty** (Decision 4): compose interpolation produces empty
  variables nobody meant.
- **A keyword `none` for an empty `IDP_SETTING_OVERRIDABLE`** (Decision 4): the file covers it.
- **Relative image paths** (Decision 5): relative to what is ambiguous.
- **Images read per request, or written to the database at start** (Decision 5).
- **A folder path not found falling back to the stored folder** (Decision 6): could open sign-up into a
  folder nobody named.
- **Configured client values by client id at every read** (so a client created later picks them up
  without a restart) (Decision 7): § 7 decided "restart to apply"; resolving once keeps one rule.
- **Refusing every write that names a configured field; silently ignoring such writes** (Decision 10).
- **Reporting configured fields through `locked`, or a separate endpoint** (Decision 11).
- **Showing the stored value under a configured field** (Decision 12).
- **A lock for configured default theme fields over clients** (Decision 9): a new feature.
- **Auditing configuration, e.g. a `settings.configure` event at each start** (Decision 15): the audit
  trail records actions through the idp; the configuration's history is the deployment's.
- **Reloading on `SIGHUP`**: "read once at start" (§ 7); reload would need the overlay to be swapped
  under running requests and the images to be normalised while serving.
- **Copying the theming, oidc and signup requirements to add "or configured"** (Decision 13).

## Open Questions

None blocking. Every decision above marked "decided 2026-12-04 while the owner was away" is open to
revision by the owner; the ones most likely to be revisited are the folder not found staying configured
as missing (Decision 6), the unknown `IDP_SETTING_` name stopping the start (Decision 4), and the
configured-under-configured-lock start error (Decision 9).
