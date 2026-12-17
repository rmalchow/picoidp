---
title: Preconfigured settings
description: Pin theme, sign-in and sign-up settings from a YAML file or IDP_SETTING_* variables, so they are part of the deployment instead of the database.
order: 4
---

## What it is for

Theme (wordmark, accent, logo, background, which theme fields clients may
override), sign-in (whether a second factor is required, which methods count, the mail fallback, whether a
passkey signs in alone, and the admin app's own requirement) and sign-up (allow sign-up, require
approval, sign-up folder) are normally set by administrators in the admin app (Settings, and each
client's Theming tab) and stored in the `settings` table. Only the theme has per-client fields here: a
client's own sign-in requirement (which can only tighten the server's) is edited in the client editor
and is never configured. What these settings mean for users is in the
[user documentation](/docs/users/sign-in-policy/).

An operator can instead **fix** any of these fields by configuration:

- `IDP_SETTINGS_FILE`: a YAML file with the default's fields and per-client theme fields.
- `IDP_SETTING_<KEY>`: one variable per key of the **default** (not per client), its value read as YAML.

Use it when the deployment should decide, not the administrators: a security baseline
(`second_factor_methods: [passkey]`) that no administrator can weaken, branding kept in the same repository as
the compose file, or an immutable, reproducible setup.

## The rules in one place

| Rule | What it means |
|---|---|
| **Authoritative** | A configured value wins over the stored one wherever settings are read. The admin app shows the field locked, "Set by configuration"; the admin API refuses to change it with 409 `configured`. |
| **Variables win over the file** | `IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]` beats `second_factor_methods: [passkey]` in the file. An empty variable configures nothing (the file's value, if any, applies). |
| **Read once, at start** | A changed file, image or variable applies after a restart. Images are read, validated and normalised at start and then held in memory: replacing the file on disk changes nothing until the restart. |
| **Stored values are kept** | Nothing is written to the database at start, nothing deleted. A configured field hides its stored value; remove the field from the configuration and restart, and the stored value (possibly stale) applies again. |
| **Not audited** | Configuration is the deployment, not an action through the idp. Keep its history with your deployment files (git). |
| **Names resolved at start** | Client ids and folder paths are looked up once at start. A client created or a folder renamed later is picked up at the next restart. |
| **Creates nothing** | Configuration never creates, changes or deletes clients, users, groups or folders. |

The start logs one line `settings configured`, listing the configured fields per scope, so two logs
side by side show what was added or released.

## The file

Start from `deploy/settings.example.yaml`. Every key is optional.

```yaml
default:
  # Theme of the sign-in pages.
  wordmark: ACME                     # at most 40 characters; "" fixes the built-in one
  accent: "#0b5cad"                  # QUOTED; any colour, text on it is chosen automatically
  logo: /config/logo.png            # absolute path; PNG, JPEG or WebP, at most 2 MiB
  background: /config/background.jpg

  # Sign-in: the server's floor, for every application, My profile and the admin app.
  second_factor_required: true       # every sign-in needs a second factor
  second_factor_methods: [totp, passkey]  # what users may enrol and what counts; [] for none
  second_factor_user_verification: false  # a passkey counts only with PIN or biometric
  mail_fallback: false               # a mailed code for users holding nothing that counts
  passkey_first_factor: false        # passkeys with PIN, fingerprint or face may sign in alone

  # The admin app: always requires a second factor; these only tighten it.
  # admin_second_factor_methods: [passkey]   # [] (built-in): the server's methods
  # admin_require_user_verification: true
  # admin_refuse_passkey_alone: true
  # admin_refuse_mail_fallback: true
  # admin_require_second_factor: false       # break-glass only, see Troubleshooting

  # Self sign-up, server-wide.
  allow_signup: false                # self sign-up
  require_approval: true             # signed-up accounts wait for approval
  signup_folder: /signups            # folder path from the root ("/" is the root folder)

  # Theme fields clients may set for themselves; [] fixes "none". Leave it out and every theme
  # field stays overridable (unless an administrator locks some in the admin app).
  theme_overridable: [wordmark, accent, logo, background]

clients:
  crm:                               # a client id (not the display name)
    accent: "#c2410c"
    logo: /config/crm-logo.png       # theme fields only; each allowed by default.theme_overridable
```

Keys:

| Key | Type | Default scope | Client scope |
|---|---|---|---|
| `wordmark` | text | yes | yes, if overridable |
| `accent` | `"#rrggbb"` | yes | yes, if overridable |
| `logo`, `background` | absolute file path | yes | yes, if overridable |
| `theme_overridable` | list of the four theme field names | yes | **no** |
| `second_factor_methods` | list of `totp`, `passkey`, each once; `[]` for none ([how strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in)) | yes | **no** |
| `admin_second_factor_methods` | list of `totp`, `passkey`, each once; `[]` for the server's | yes | **no** |
| `second_factor_required`, `second_factor_user_verification`, `mail_fallback`, `passkey_first_factor` | `true` / `false` | yes | **no** |
| `admin_require_user_verification`, `admin_refuse_passkey_alone`, `admin_refuse_mail_fallback` | `true` / `false` | yes | **no** |
| `admin_require_second_factor` | `true` / `false`; configuration only, never stored (the break-glass) | yes | **no** |
| `allow_signup`, `require_approval` | `true` / `false` | yes | **no** |
| `signup_folder` | folder path such as `/people/signups` | yes | **no** |

Images are normalised as uploads are: a logo is scaled down to fit 512×128 pixels, a background to
fit 2560×1600, and re-encoded by the idp. They are served from `/theme/…` on the idp itself, so the
Content-Security-Policy stays strict.

The file and any image it names must be readable by the container user (uid 65532). Mount them
read-only:

```yaml
    environment:
      IDP_SETTINGS_FILE: /config/settings.yaml
    volumes:
      - ./settings.yaml:/config/settings.yaml:ro
      - ./branding:/config/branding:ro
```

### Strict YAML

The parser is deliberately strict, because a misread security switch is worse than a refused start.
Each of these **stops the start**, naming the key and its line:

- a file that is missing, unreadable, not a regular file, or larger than 64 KiB;
- invalid YAML, or more than one document (`---`);
- a removed theme key (`heading`, `message`, `font`, `corners`, `shadow`, `logo_plate`);
- an unknown key (`sign_inn`) or a duplicate key, including the removed sign-in keys (`require_mfa`,
  `require_passkey`, `passkey_key_uv`, `passkey_key`, `passkey_synced_uv`, `passkey_synced`,
  `overridable`) and any sign-in or sign-up key under a client;
- the former `second_factors` and `passkey_sign_in`, with the replacement of the value given spelled
  out (`default.second_factors: replaced: set default.second_factor_required: true,
  default.second_factor_methods: [totp] and default.mail_fallback: true instead`);
- `null`, or a key with no value;
- a boolean other than `true`/`false` (`yes`, `on`, `True` are refused);
- anchors, aliases, merge keys (`<<`) and tags (`!!str`);
- any value or image the admin API would refuse (too long, a malformed accent, image too large or
  not PNG/JPEG/WebP);
- a malformed client id or folder path, or the built-in client id `idp-admin`;
- `theme_overridable` under a client, or a field in it that is not one of the four theme fields;
- a client theme field that the configured `default.theme_overridable` does not let clients override
  (the configuration contradicts itself).

> **Warning:** In YAML, `#` starts a comment. `accent: #0b5cad` is `accent:` with **no value**, and
> the start stops with `IDP_SETTINGS_FILE: line 7: default.accent: no value; omit the key to leave it
> unconfigured, and quote a value starting with "#"`. Write `accent: "#0b5cad"`. The same holds for
> the variables, whose values are YAML too: `IDP_SETTING_ACCENT='"#0b5cad"'` in a shell,
> `IDP_SETTING_ACCENT: "'#0b5cad'"` in a compose file.

Messages quote key paths, line numbers and the refused value of a known setting, never other
content of the file. A file named by mistake (a secrets file, say) is reported as unknown keys
without its values.

### What only warns

Two problems are logged as warnings and the start continues:

| Warning | Effect |
|---|---|
| `settings: client not found` with `key=clients.billing` | The entry is skipped. Create the client, then restart. |
| `settings: folder not found` with `key=default.signup_folder` | The sign-up folder is configured as a folder that does not exist: **sign-up is closed**. The stored folder does **not** take its place. Create the folder (or fix the path), then restart. |

## The variables

Every key of the file's `default:` can also be set by an environment variable, without a settings
file. This is handy for one or two values in a compose file, and it is the quickest way out of a
lock-out (see [Configuration](/docs/admin/configuration/#how-strongly-users-sign-in)).

**The name** is `IDP_SETTING_` followed by the key, conventionally in capitals:
`second_factor_methods` becomes `IDP_SETTING_SECOND_FACTOR_METHODS`. The suffix is lower-cased
before it is looked up, so any case works.

**The value** is read as YAML, exactly as the text after `second_factor_methods:` in the file would
be, and goes through the same checks. One rule covers every kind of value: write what you would
write in the file, then quote it for wherever the variable is set (shell, compose file, Kubernetes
manifest), so that this text reaches the idp unchanged.

**Precedence.** A variable wins over the file for its key; the other keys still come from the file.
An empty variable counts as not set, so the file's value (if any) applies. The admin app shows a
configured field as **Set by configuration**, whichever of the two set it.

### Writing values

| Kind | In the file | Shell or `docker run -e` | compose `environment:` (map form) | Kubernetes `env:` / Helm `env:` |
|---|---|---|---|---|
| Text | `wordmark: ACME` | `IDP_SETTING_WORDMARK=ACME` | `IDP_SETTING_WORDMARK: ACME` | `value: "ACME"` |
| Text with spaces | `wordmark: Example Corp` | `IDP_SETTING_WORDMARK="Example Corp"` | `IDP_SETTING_WORDMARK: Example Corp` | `value: "Example Corp"` |
| Yes/no | `allow_signup: false` | `IDP_SETTING_ALLOW_SIGNUP=false` | `IDP_SETTING_ALLOW_SIGNUP: "false"` | `value: "false"` |
| Colour (starts with `#`) | `accent: "#0b5cad"` | `IDP_SETTING_ACCENT='"#0b5cad"'` | `IDP_SETTING_ACCENT: "'#0b5cad'"` | `value: "'#0b5cad'"` |
| Path or folder | `signup_folder: /signups` | `IDP_SETTING_SIGNUP_FOLDER=/signups` | `IDP_SETTING_SIGNUP_FOLDER: /signups` | `value: "/signups"` |
| List | `second_factor_methods: [totp, passkey]` | `IDP_SETTING_SECOND_FACTOR_METHODS='[totp, passkey]'` | `IDP_SETTING_SECOND_FACTOR_METHODS: "[totp, passkey]"` | `value: "[totp, passkey]"` |
| Empty list | `theme_overridable: []` | `IDP_SETTING_THEME_OVERRIDABLE='[]'` | `IDP_SETTING_THEME_OVERRIDABLE: "[]"` | `value: "[]"` |
| Empty text | `wordmark: ""` | `IDP_SETTING_WORDMARK='""'` | `IDP_SETTING_WORDMARK: "''"` | `value: "''"` |

Why the colour takes two pairs of quotes: in YAML an unquoted `#` starts a comment, so the idp must
receive `"#0b5cad"` *with* its quotes, and the outer pair is only for the shell or the compose file.

### Multi-valued settings (lists)

Three settings hold a list: `second_factor_methods`, `admin_second_factor_methods` and
`theme_overridable`. Write the list in brackets, items separated by commas:

```sh
IDP_SETTING_SECOND_FACTOR_METHODS='[totp, passkey]'   # two items
IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS='[passkey]'   # one item: still in brackets
IDP_SETTING_THEME_OVERRIDABLE='[]'                    # no item
```

- **Always the brackets**, even for one item. `passkey` alone, or the comma list `totp,passkey`
  that versions up to 0.7 accepted, stops the start with `must be a list of …`.
- **Quote the whole value** where it is set. In a shell, `[…]` unquoted is a file-name pattern. In a
  compose file or a Kubernetes manifest, an unquoted `[totp, passkey]` is read as a list by *that*
  file, not passed on as text, and compose or Kubernetes refuses it (a variable's value must be a
  string there):

  ```yaml
  # compose.yml, map form
  environment:
    IDP_SETTING_SECOND_FACTOR_METHODS: "[totp, passkey]"
  # compose.yml, list form: the whole line is one string, no extra quotes needed
  environment:
    - IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]
  # Kubernetes container, or the chart's env: map
  env:
    - name: IDP_SETTING_SECOND_FACTOR_METHODS
      value: "[totp, passkey]"
  ```

- **In an env file** (`env_file:` in compose, `docker run --env-file`), write the value bare:
  `IDP_SETTING_SECOND_FACTOR_METHODS=[totp, passkey]`. `docker run --env-file` keeps quotes as part
  of the value, so quoting there would break it.
- YAML's other list form, one `- item` per line, is accepted too, but needs line breaks inside the
  variable; the brackets are simpler everywhere.

### Differences from the file

- Variables cover the **default only**. Per-client theme fields need the file.
- An unknown `IDP_SETTING_*` variable with a value stops the start
  (`IDP_SETTING_SIGNIN: unknown setting`), and so does a removed one (`IDP_SETTING_REQUIRE_MFA`,
  `IDP_SETTING_REQUIRE_PASSKEY`, `IDP_SETTING_PASSKEY_KEY_UV`, `IDP_SETTING_PASSKEY_KEY`,
  `IDP_SETTING_PASSKEY_SYNCED_UV`, `IDP_SETTING_PASSKEY_SYNCED`, `IDP_SETTING_OVERRIDABLE`,
  `IDP_SETTING_SIGN_IN`, `IDP_SETTING_SECOND_FACTORS`, `IDP_SETTING_PASSKEY_SIGN_IN`; in the file,
  `sign_in`, `second_factors`, `passkey_sign_in`); see
  [Upgrading](/docs/admin/configuration/#how-strongly-users-sign-in). A typo must not silently leave
  a security switch at its built-in value.
- A value that is not valid YAML stops the start with `IDP_SETTING_…: not valid YAML`.

### All keys at a glance

```sh
IDP_SETTING_WORDMARK=ACME
IDP_SETTING_ACCENT='"#0b5cad"'
IDP_SETTING_LOGO=/config/logo.png
IDP_SETTING_BACKGROUND=/config/background.jpg
IDP_SETTING_SECOND_FACTOR_REQUIRED=true
IDP_SETTING_SECOND_FACTOR_METHODS='[totp, passkey]'
IDP_SETTING_SECOND_FACTOR_USER_VERIFICATION=false
IDP_SETTING_MAIL_FALLBACK=false
IDP_SETTING_PASSKEY_FIRST_FACTOR=false
IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS='[passkey]'
IDP_SETTING_ADMIN_REFUSE_MAIL_FALLBACK=true
IDP_SETTING_ALLOW_SIGNUP=false
IDP_SETTING_REQUIRE_APPROVAL=true
IDP_SETTING_SIGNUP_FOLDER=/signups
IDP_SETTING_THEME_OVERRIDABLE='[wordmark, accent, logo, background]'
```

**Upgrading from 0.7.** Up to 0.7 the variables had a syntax of their own. Lists were comma lists
(`totp,passkey`, now `[totp, passkey]`), `none` was the empty methods list (now `[]`), and the name
had to be upper-case. A comma list or `none` now stops the start with `must be a list of …`.

**Theme keys removed.** The keys `heading`, `message`, `font`, `corners`, `shadow` and `logo_plate`
are no longer settings, in the file and as `IDP_SETTING_*` variables. Delete them before upgrading: the start
is refused while any of them is set. `theme_overridable` names only `wordmark`, `accent`, `topbar`, `logo` and `background`.
The top bar style, `topbar`, is still a setting.

## Caveats

**Configured methods apply to the administrators at once.** The admin app requires a second factor
of the server's methods (narrowed by `admin_second_factor_methods`). With
`IDP_SETTING_SECOND_FACTOR_METHODS='[passkey]'` or `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS='[passkey]'`,
every administrator without a passkey is stopped after the next start (the admin entry says
"Administration requires a passkey.", or, to one who holds a passkey but did not
use it, asks for it), and nobody can change it in the app. The page's **Add a passkey** runs the
sign-in for their account and adds one; otherwise change the configuration and restart.

**A configuration nobody could meet refuses the start.** A second factor required (by
`second_factor_required`, or always by the admin app) with no method, no passkey alone and no mail
fallback, or admin app methods none of which the server offers, stops the start with `cannot start`
and `the sign-in setting leaves … requirement unmeetable`, naming the configured fields. Example:
`default.admin_second_factor_methods: [passkey]` in the file and
`IDP_SETTING_SECOND_FACTOR_METHODS='[totp]'`.

**The way back in.** When administrators are locked out (by a setting saved in the admin app, by
configuration, or because they lost their factors), set `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`
(plus `IDP_SETTING_SECOND_FACTOR_METHODS` / `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` to methods they
hold, such as `'[totp]'`, where the methods are the problem), restart, repair the setting in the admin app, remove the
variables and restart. See [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).

**Switching `passkey_first_factor` to `false` ends sessions.** Switched off here or in the admin app,
every session and application sign-in made with a passkey alone ends; those users sign in with
their password next time.

**Sign-up needs both a switch and a folder.** Sign-up is open exactly when `allow_signup` is on
**and** the sign-up folder exists. `allow_signup: true` with a missing
or misspelt `signup_folder` keeps sign-up closed (and warns at start). Before opening sign-up, read
[Security considerations](/docs/admin/security/#self-sign-up).

**A client's own value of a locked theme field is kept but ignored.** If the default does not let
clients override a theme field, a client's stored value for it has no effect until the field
becomes overridable again. A client value from the settings file under a lock an administrator stored
is ignored the same way.

**Configuring a field does not clean up.** Stored values stay in the database underneath; releasing
a field brings the stored value back, which may be old. Check the admin app after releasing.

## Example: a pinned baseline

```yaml
# settings.yaml: kept in git next to the compose file
default:
  wordmark: ACME
  accent: "#0b5cad"
  second_factor_required: true
  second_factor_methods: [totp, passkey]
  mail_fallback: false
  passkey_first_factor: false
  allow_signup: false
```

Administrators can still theme individual clients and tighten a client's sign-in requirement, but
nobody can drop the server's second factor, change its methods, turn on the mail fallback, let
passkeys sign in alone or open sign-up without a change to this file and a restart.
