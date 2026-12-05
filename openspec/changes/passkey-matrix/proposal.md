## Why

Today one environment variable decides what a passkey may do, for the whole server and every
application at once: `IDP_PASSKEY_LEVEL` (`none` | `second-factor` | `sign-in`, archived change
`2026-12-04-passkey-levels`). It looks at one thing only, whether the authenticator's answer carried
**user verification** — "UV": the authenticator checked *who* is touching it, by a PIN typed into the
browser's dialog, a fingerprint, Face ID or Windows Hello, and says so in a flag of the signed answer.
It cannot tell apart the two very different things people call "a passkey":

- a **security key**: a USB/NFC token (a YubiKey, say) whose private key never leaves the device. If
  it is lost, the passkey is gone; if it is stolen, the thief has the only copy.
- a **synced passkey**: a passkey kept by iCloud Keychain, Google Password Manager, 1Password or
  Bitwarden and copied to every device of that account. Convenient and hard to lose, but whoever takes
  over that cloud account has the passkey too.

WebAuthn tells the two apart with the **backup-eligible flag** ("BE"), another flag in the
authenticator's signed data: 1 means "this credential may be copied to other devices" (synced),
0 means "it is bound to this authenticator" (a security key, or a platform passkey that is not
synced). The idp already stores that flag per passkey (`passkeys.backup_eligible`, since
`migrations/*/00006_mfa.sql`), but nothing reads it.

The owner wants an administrator to decide, per kind of passkey and per application, what that
passkey may do — e.g. "the HR application accepts security keys alone, but a synced passkey only as
second factor after the password" — in the admin app, like "Require MFA" and "Require passkey"
already are, instead of in an environment variable that needs a restart and applies everywhere.

At the same time the admin app's **Sign-in** panel, where the sign-in policy is edited, has grown
messy. The two screenshots the owner took on 2026-12-05 (a client page and the Settings page) show:

- two toggles per row on a client page: "Own" (does the client set its own value?) and then the value
  itself, so "Require passkey: [on] Own [on] On" has to be read as a sentence;
- chips scattered over the rows: "Default", "Built-in", "Implied by passkey";
- a "Clients may override" header floating above a column of toggles on the Settings page, not
  aligned with anything;
- three lines of prose above the rows;
- sign-in strength (MFA, passkey) and sign-up (allow, approval, folder) mixed in one list;
- toggles shown **disabled** as a way to display a value outside editing, which reads as "you may not
  change this" rather than "this is the value".

A passkey table would make that panel worse still, so this change reworks it in the same go.

## What Changes

### The passkey table ("matrix")

The sign-in policy gains four fields, one per **kind** of passkey answer, each holding a **use**:

| field (API and settings file) | kind of answer | built-in use |
|---|---|---|
| `passkey_key_uv` | security key (BE 0), with user verification (PIN or biometrics) | `sign-in` |
| `passkey_key` | security key (BE 0), without user verification (touch only) | `second-factor` |
| `passkey_synced_uv` | synced passkey (BE 1), with user verification | `sign-in` |
| `passkey_synced` | synced passkey (BE 1), without user verification | `second-factor` |

The three uses, from strongest to weakest:

- `sign-in`: the passkey alone signs in ("Sign in with a passkey" on `/login`, no username, no
  password), and it also serves as second factor;
- `second-factor`: only after the password, on the second-factor page `/login/mfa`;
- `none`: not accepted at all.

The built-in values are exactly what `IDP_PASSKEY_LEVEL=second-factor`, today's default, does: a key
with PIN signs in alone, a key without PIN is a second factor. **Nothing changes for anybody until an
administrator edits the table.**

The four fields behave like every other sign-in policy field (archived change `sign-in-policy`): the
default policy (one row in the `settings` table, id the nil UUID) holds a value or nothing ("unset",
then the built-in value applies); a client holds its own value or follows the default; the default's
list `overridable` says which fields clients may set at all. Settings provisioning (archived change
`settings-provisioning`: the YAML file `IDP_SETTINGS_FILE` and the variables `IDP_SETTING_<FIELD>`)
picks the four fields up like any other: `IDP_SETTING_PASSKEY_SYNCED=none` is valid.

A worked example. The default keeps the built-in values and lets clients override `passkey_synced_uv`;
the client `hr` sets `passkey_synced_uv: second-factor`:

| | alice's YubiKey with PIN (`key-uv`) | alice's iPhone passkey, Face ID (`synced-uv`) |
|---|---|---|
| `/login?return=/oauth2/authorize?client_id=wiki…`, "Sign in with a passkey" | signs in | signs in |
| `/login?return=/oauth2/authorize?client_id=hr…`, "Sign in with a passkey" | signs in | refused, as for an unknown passkey |
| `/login?return=…client_id=hr…`, password, then `/login/mfa` | offered, accepted | offered, accepted |
| alice already signed in to wiki with the iPhone passkey alone, then opens hr | — | hr does not count that sign-in: `/login`, password, then her passkey as second factor |

### What the session remembers

A session today records its methods (`sessions.amr`: `pwd`, `pwd otp mfa`, `pwd hwk mfa`,
`hwk mfa`, `hwk`; "amr" is the OpenID Connect claim *authentication methods references*, RFC 8176).
`hwk` says "a passkey", not which kind. Since one session is used for many applications with different
tables, it now also records the **kind of each passkey answer** it was signed in with
(`sessions.passkeys`, e.g. `synced-uv`), and every sign-in an application holds (`grants.passkeys`)
copies it, like `amr`. Whether a session satisfies an application is decided from those, with that
application's table, at authorization, at code exchange and at every refresh — so tightening `hr`'s
table also stops `hr`'s refresh tokens from sessions that no longer count (they are refused, not
revoked, exactly as tightening "Require MFA" does today).

The tokens do not change: `amr` stays `hwk` for every passkey and `acr` stays `mfa` or `pwd`. They
describe the session; a client that needs its own table enforced demands a second factor (Require MFA,
or `acr_values=mfa`).

One consequence of per-client tables: a client may let a passkey sign in that the default would not.
Such a session must not reach My profile, where factors are added and removed, so My profile now
accepts a session only when its first factor counts under the **default's** passkey uses (it stays
exempt from Require MFA / Require passkey, so users can still enrol their first factor).

### Step-up instead of starting over

Today, when alice is signed in with her password alone and opens an application that requires a
second factor, `/oauth2/authorize` sends her to `/login`: she types her password again, then her code.
Now it asks only for what is missing, inside the session she has (a **step-up**): `/login/mfa` offers
the factors that would satisfy that application — her authenticator app code, her recovery codes, and
only those passkeys whose kind the application's table accepts — and on success her session carries
both (`pwd otp mfa`). The admin app on the same host does the same. Only when she has no qualifying
factor at all does she get today's page "crm requires two-step sign-in. Set up … in your profile."

### Every ceremony follows the table

- `/login` offers "Sign in with a passkey" only where the governing table lets some kind sign in.
- `/login/mfa` offers only the passkeys whose kind may serve as second factor there, and asks the
  authenticator for UV only as far as needed (`required`, `preferred` or `discouraged`, as today).
- Registering a passkey in My profile follows the default's table: a PIN-less key is refused where
  the default accepts no security key without UV; the UV request follows the same rule.

### `IDP_PASSKEY_LEVEL` goes away

It is removed. At the first start with it still set, its value is written into the default's table
once (when the default sets none of the four fields yet), audited as a `policy.update` by the system;
at that and every later start the binary logs a warning naming `IDP_PASSKEY_LEVEL` and saying it is no
longer used. An invalid value still refuses the start, as today.

### The reworked Sign-in panel

Two sections instead of one list:

- **Sign-in strength**: Require MFA, Require passkey, the passkey table.
- **Sign-up**: Allow sign-up, Require approval, Sign-up folder, with the "Users who sign up can sign
  in to …" box and the "not admitted" warning, which today float above unrelated rows.

(Owner feedback of 2026-12-05 replaced the text display and the three-choice control described next;
design.md Decision 13 records what replaced them: the same toggles and bars in both modes, Require MFA
and Require passkey as one "Required sign-in" bar, a four-state switch for a client's own boolean.)
Outside editing every value is text: `On`, `Off · from default`, `On · fixed by default`. On a client,
editing a row is one control with three choices, `Default (Off)` | `On` | `Off`, instead of "Own" plus
a value toggle. A row the default does not let clients change is shown locked as "fixed by default".
The Settings page is an aligned grid with a value column and a headed "Clients may override" column;
no "Built-in" chips. Require MFA, when implied by Require passkey, shows `On`, locked, with a one-line
hint. The passkey table is a compact table: rows are the four kinds, columns Sign-in / Second factor /
Not accepted (and Default, on a client page). One short line of prose per section; per-row help in
muted text under the label.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `authentication`: "Passkeys" loses `IDP_PASSKEY_LEVEL` and registration follows the default's table;
  "Passkey sign-in" accepts by the governing table; "Second-factor step" offers only qualifying
  passkeys, and says so when it offers none; "Authentication methods" records the passkey kinds and the
  step-up's combined methods; "Email verification step" carries the passkey kinds to the session.
  New: "Passkey use" (kinds, uses, which table governs a ceremony, the user-verification request),
  "Step-up", "Former passkey level setting".
- `oidc`: "Sign-in policy" gains the four fields, their built-in values and the rule for which proofs
  count, and judges profile sessions by the default's passkey uses; "Sign-in for authorization" sends
  to the step-up instead of `/login`, keeping `max_age`; "Token format" scenarios no longer name
  `IDP_PASSKEY_LEVEL`.
- `admin-api`: "Sign-in policy administration" gives effective values for the default too and
  validates passkey uses.
- `admin-ui`: "Sign-in policy editing" rewritten for the two sections, toggles and bars in both modes (owner feedback; originally text values and three-state
  control and passkey table); "Admin app" sends a session that can step up to the step-up.
- `profile`: "Passkey management" refuses registration options when the default accepts no passkey at
  all.

`platform` does not change: "Settings configuration" already covers "any theme or sign-in policy
field, under its API name"; the four fields' configuration is shown by a scenario in "Passkey use".
`signup` and `statistics` do not change.

## Impact

- Migration `00020_passkey_matrix.sql` in all three dialects: four nullable text columns on
  `settings`; `passkeys` (text, not null, default `''`) on `sessions` and `grants`. No backfill:
  `passkeys.backup_eligible` exists since `00006`.
- `backend/internal/directory/policy.go` (fields, `Effective`, built-ins), `configured.go`;
  `backend/internal/config/settings.go` (four fields), `config.go` (`IDP_PASSKEY_LEVEL` read only for
  the migration); `backend/cmd/idp/main.go` (the one-time write and the warning).
- `backend/internal/auth/passkeys.go` (level → table), `pending.go`, `model.go` (`Meets`,
  `HasFactor`), `service.go`, new step-up in `auth`; `backend/internal/oidc/authorize.go`,
  `grants.go`, `admin.go`; `backend/internal/web/mfa.go`, `pages.go`, `policy.go`, `oidc.go`,
  `admin_policy.go`, templates `mfa.html`, `login.html`.
- `backend/internal/auth/verify.go` (the pending email verification carries the passkey kinds),
  `backend/internal/directory/settings.go` (column list), `backend/internal/auth/authtest/softkey.go`
  (test authenticator sets BE), `backend/internal/web/me.go` and the profile app's gate (first factor
  under the default's passkey uses).
- `frontend/projects/admin/src/app/policy-editor.ts` (rewritten, both sections in one component),
  `admin-api.ts`, `object-pane.ts`, `settings-page.ts`, `policy-controls.ts` (new: the switch and the bar);
  `frontend/projects/profile/src/app/mfa.ts`.
- Docs: `docs/admin/configuration.md`, `preconfigured-settings.md`, `security.md`,
  `troubleshooting.md`, `example-deployments.md`, `docs/users/sign-in-policy.md`, `signing-in.md`,
  `admin-app.md`, `caveats-and-faq.md`, `example-setups.md`, `deployment/README.md`,
  `deployment/settings.example.yaml`, compose files, `development/.env.example`, `docs/development.md`.
- No new dependency, no new endpoint (the step-up reuses `/login/mfa`), one new API error code
  (`passkeys_off`).
