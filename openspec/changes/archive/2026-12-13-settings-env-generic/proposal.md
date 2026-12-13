## Why

Every field of the default's settings can be fixed in two places: the settings file
(`IDP_SETTINGS_FILE`, YAML) and a variable `IDP_SETTING_<FIELD>`. The variables are the documented way
out of an admin lock-out (`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`) and the handy way to pin one
switch from a compose `environment:` block, so they stay. But up to 0.7 they had a **syntax of their own**
beside the file's: lists as comma lists (`totp,passkey`), the word `none` for the empty methods list, an
exact upper-case name, and a parser (`readVars` in `backend/internal/config/settings.go`) with its own
checks and messages for each of those. The admin app also printed the variable's name on every field it
fixed ("Set by configuration (IDP_SETTING_ACCENT)") next to a different text for the file.

## What Changes

- `IDP_SETTING_<KEY>` sets the default's key `<key>`, the suffix lower-cased. Its value is read **as
  YAML, exactly as the file's value** for that key, through the same parser and checks.
- **BREAKING** for list values: `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` becomes
  `IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]`, `none` becomes `[]`, and
  `IDP_SETTING_THEME_OVERRIDABLE=wordmark, heading` becomes `[wordmark, heading]`. The old forms stop the
  start with `must be a list of …`. A value starting with `#` (an accent) is quoted inside the
  variable, as in the file: `IDP_SETTING_ACCENT='"#0b5cad"'`.
- Unchanged: a variable wins over the file; an empty variable configures nothing; an unknown
  `IDP_SETTING_*` with a value stops the start; booleans, texts and paths read as before.
- The admin app's lock on a configured field says "Set by configuration", whichever variable or file set
  it. The admin API still names the source; the start's messages still name the variable.

## Capabilities

### Modified Capabilities

- `platform`: "Settings configuration" (the variable paragraph and its scenarios; on top of
  drop-former-settings' text).
- `admin-api`: "Theme administration", "Sign-in policy administration" (scenario values in YAML form).
- `admin-ui`: "Theme editing", "Sign-in policy editing" (one lock text), "Admin app accent" (scenario
  value).

## Impact

`backend/internal/config/settings.go` (`readVars` over a shared `value`), its tests; the admin app's
`policy-editor.ts` and `theme-editor.ts` and their specs; `settings.by_file` / `settings.by_config`
become `settings.configured` in seven languages; `deployment/README.md`, `settings.example.yaml`, the
compose files, `compliance/compose.yml`, `development/.env.example` and `docker-compose.yml`, and the
admin docs.
