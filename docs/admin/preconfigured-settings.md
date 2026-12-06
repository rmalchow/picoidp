---
title: Preconfigured settings
description: Pin theme, sign-in and sign-up settings from a YAML file or IDP_SETTING_* variables, so they are part of the deployment instead of the database.
order: 4
---

## What it is for

Theme (wordmark, heading, message, accent, logo, background, which theme fields clients may
override), sign-in (which second factors count, whether a passkey signs in alone) and sign-up (allow sign-up,
require approval, sign-up folder) are normally set by administrators in the admin app (Settings, and
each client's Theming tab) and stored in the `settings` table. Sign-in and sign-up are server-wide;
only the theme has per-client fields. What these settings mean for users is in the
[user documentation](/docs/users/sign-in-policy/).

An operator can instead **fix** any of these fields by configuration:

- `IDP_SETTINGS_FILE`: a YAML file with the default's fields and per-client theme fields.
- `IDP_SETTING_<FIELD>`: one variable per scalar field of the **default** (not per client).

Use it when the deployment should decide, not the administrators: a security baseline
(`second_factors: [passkey]`) that no administrator can weaken, branding kept in the same repository as
the compose file, or an immutable, reproducible setup.

## The rules in one place

| Rule | What it means |
|---|---|
| **Authoritative** | A configured value wins over the stored one wherever settings are read. The admin app shows the field locked with its source ("Set by the settings file", "Set by configuration (IDP_SETTING_ACCENT)"); the admin API refuses to change it with 409 `configured`. |
| **Variables win over the file** | `IDP_SETTING_SECOND_FACTORS=none` beats `second_factors: [passkey]` in the file. An empty variable configures nothing (the file's value, if any, applies). |
| **Read once, at start** | A changed file, image or variable applies after a restart. Images are read, validated and normalised at start and then held in memory: replacing the file on disk changes nothing until the restart. |
| **Stored values are kept** | Nothing is written to the database at start, nothing deleted. A configured field hides its stored value; remove the field from the configuration and restart, and the stored value (possibly stale) applies again. |
| **Not audited** | Configuration is the deployment, not an action through the idp. Keep its history with your deployment files (git). |
| **Names resolved at start** | Client ids and folder paths are looked up once at start. A client created or a folder renamed later is picked up at the next restart. |
| **Creates nothing** | Configuration never creates, changes or deletes clients, users, groups or folders. |

The start logs one line `settings configured`, listing the configured fields per scope, so two logs
side by side show what was added or released.

## The file

Start from `deployment/settings.example.yaml`. Every key is optional.

```yaml
default:
  # Theme of the sign-in pages.
  wordmark: ACME                     # at most 40 characters; "" fixes the built-in one
  heading: Sign in to ACME           # at most 80 characters, one line
  message: |                         # at most 500 characters; line breaks are kept
    Use your company account.
  accent: "#0b5cad"                  # QUOTED; any colour, text on it is chosen automatically
  logo: /config/logo.png            # absolute path; PNG, JPEG or WebP, at most 2 MiB
  background: /config/background.jpg

  # Sign-in, for every application, My profile and the admin app alike.
  second_factors: [totp, passkey]    # any of totp, passkey, mail; [] for none (password alone)
  passkey_sign_in: false             # passkeys with PIN, fingerprint or face may sign in alone

  # Self sign-up, server-wide.
  allow_signup: false                # self sign-up
  require_approval: true             # signed-up accounts wait for approval
  signup_folder: /signups            # folder path from the root ("/" is the root folder)

  # Theme fields clients may set for themselves; [] fixes "none". Leave it out and every theme
  # field stays overridable (unless an administrator locks some in the admin app).
  theme_overridable: [wordmark, heading, message, accent, logo]

clients:
  crm:                               # a client id (not the display name)
    heading: Sign in to Sales CRM
    accent: "#c2410c"
    logo: /config/crm-logo.png       # theme fields only; each allowed by default.theme_overridable
```

Keys:

| Key | Type | Default scope | Client scope |
|---|---|---|---|
| `wordmark`, `heading`, `message` | text | yes | yes, if overridable |
| `accent` | `"#rrggbb"` | yes | yes, if overridable |
| `logo`, `background` | absolute file path | yes | yes, if overridable |
| `theme_overridable` | list of the six theme field names | yes | **no** |
| `second_factors` | list of `totp`, `passkey`, `mail`, each once; `[]` for none ([how strongly users sign in](/docs/admin/configuration/#how-strongly-users-sign-in)) | yes | **no** |
| `passkey_sign_in`, `allow_signup`, `require_approval` | `true` / `false` | yes | **no** |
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
- an unknown key (`sign_inn`) or a duplicate key, including the removed sign-in keys (`require_mfa`,
  `require_passkey`, `passkey_key_uv`, `passkey_key`, `passkey_synced_uv`, `passkey_synced`,
  `overridable`) and any sign-in or sign-up key under a client;
- `null`, or a key with no value;
- a boolean other than `true`/`false` (`yes`, `on`, `True` are refused);
- anchors, aliases, merge keys (`<<`) and tags (`!!str`);
- any value or image the admin API would refuse (too long, a malformed accent, image too large or
  not PNG/JPEG/WebP);
- a malformed client id or folder path, or the built-in client id `idp-admin`;
- `theme_overridable` under a client, or a field in it that is not one of the six theme fields;
- a client theme field that the configured `default.theme_overridable` does not let clients override
  (the configuration contradicts itself).

> **Warning:** In YAML, `#` starts a comment. `accent: #0b5cad` is `accent:` with **no value**, and
> the start stops with `IDP_SETTINGS_FILE: line 7: default.accent: no value; omit the key to leave it
> unconfigured, and quote a value starting with "#"`. Write `accent: "#0b5cad"`. The same holds for
> compose files: `IDP_SETTING_ACCENT: "#0b5cad"`.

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

Every scalar field of the **default** has a variable, the field name upper-cased after
`IDP_SETTING_`:

```sh
IDP_SETTING_WORDMARK=ACME
IDP_SETTING_HEADING="Sign in to ACME"
IDP_SETTING_MESSAGE="Use your company account."
IDP_SETTING_ACCENT="#0b5cad"
IDP_SETTING_LOGO=/config/logo.png
IDP_SETTING_BACKGROUND=/config/background.jpg
IDP_SETTING_SECOND_FACTORS=totp,passkey
IDP_SETTING_PASSKEY_SIGN_IN=false
IDP_SETTING_ALLOW_SIGNUP=false
IDP_SETTING_REQUIRE_APPROVAL=true
IDP_SETTING_SIGNUP_FOLDER=/signups
IDP_SETTING_THEME_OVERRIDABLE="wordmark, heading, message"
```

Differences from the file:

- Variables cover the **default only**. Per-client theme fields need the file.
- An empty variable means "not configured". So a variable cannot fix an empty text (the file can:
  `wordmark: ""`), and `IDP_SETTING_THEME_OVERRIDABLE` cannot fix "no field overridable" (the file
  can: `theme_overridable: []`).
- `IDP_SETTING_THEME_OVERRIDABLE` is comma-separated; an empty item (`wordmark,,accent`) is refused.
- `IDP_SETTING_SECOND_FACTORS` is comma-separated too (`totp,passkey,mail`); since an empty variable
  configures nothing, "no second factor" is written `none`.
- Names are exact and upper-case. An unknown `IDP_SETTING_*` variable with a value stops the start
  (`IDP_SETTING_SIGNIN: unknown setting`), and so does a removed one (`IDP_SETTING_REQUIRE_MFA`,
  `IDP_SETTING_REQUIRE_PASSKEY`, `IDP_SETTING_PASSKEY_KEY_UV`, `IDP_SETTING_PASSKEY_KEY`,
  `IDP_SETTING_PASSKEY_SYNCED_UV`, `IDP_SETTING_PASSKEY_SYNCED`, `IDP_SETTING_OVERRIDABLE`,
  `IDP_SETTING_SIGN_IN`; in the file, `sign_in`).

## Caveats

**Configured second factors apply to the administrators at once.** The sign-in setting also governs
the admin app. With `IDP_SETTING_SECOND_FACTORS=passkey`, every administrator without a passkey is
stopped at the next start (the admin entry says "PicoIDP administration requires a passkey. Add
one.", or, to one who holds a passkey but did not use it, asks for it), and nobody can change it in
the app. The page's **Add a passkey** runs the sign-in for their account and adds one; otherwise change
the setting and restart. `IDP_SETTING_SECOND_FACTORS` set to methods the administrators hold (or
`none`) is also the way back when they are locked out by a setting saved in the admin app.

**Switching `passkey_sign_in` to `false` ends sessions.** Switched off here or in the admin app,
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
  second_factors: [totp, passkey]
  passkey_sign_in: false
  allow_signup: false
```

Administrators can still theme individual clients, but nobody can change the second factors, let passkeys sign
in alone or open sign-up without a change to this file and a restart.
