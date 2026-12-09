## Why

Today one server-wide list decides everything about second factors: `second_factors` on the sign-in
setting (`settings` row of the default, `backend/internal/directory/policy.go`), a set of `totp`,
`passkey` and `mail`. While the list is not empty, *every* sign-in to *every* application needs one of
them; while it is empty, a password alone gets in everywhere. A second switch, `passkey_sign_in`, says
whether a passkey with PIN or fingerprint may sign in on its own.

That cannot express what the owner wants (shaping proposal `docs/proposals/sign-in-redesign`, §1–§3
and §6, carried here as change S1 of its `changes.html`):

- **A floor that applications can only raise.** The owner's words: "ANY application can be MORE strict,
  but not LESS strict." A family homelab may let the photo viewer in on a password while GitLab and the
  admin app insist on a second factor. Today the only way to protect GitLab is to force a second factor
  on everyone, for every application.
- **The admin app always needs a second factor**, even when the server asks for none. Today, with
  `second_factors: []`, the administration is one password away.
- **A held second factor is always asked.** alice enrolled an authenticator app; she should be asked
  for its code at every sign-in, also where nothing requires it, so that her password alone never
  opens anything of hers. (This is already true of the sign-in flow today; it stays true, and becomes
  the rule the per-application requirement builds on.)
- **The mail code only as a fallback.** Today `mail` is a method next to `totp` and `passkey`. The
  owner wants it as a stand-in for users who hold nothing ("Email me a code instead"), never as one more
  method a user can pick instead of the factor they enrolled.

## What Changes

### Words used below

- **Factor kinds**: what a sign-in proved, stored with its session (the idp's browser sign-in,
  `sessions` table) and with every **grant** (one application's sign-in behind its codes and refresh
  tokens, `grants` table), as a space-separated list such as `password totp`. Type
  `directory.Factors`. Every judgement compares these stored kinds with the rules *as they are at that
  moment*, so changing a rule takes effect at the next request without rewriting rows.
- **Target**: what a sign-in is for. Either an authorization request of an application (a client,
  `/oauth2/authorize?client_id=gitlab…`), or one of the idp's own pages (My profile, `/profile/…`). The
  admin app is entered through an authorization request of the built-in client `idp-admin`.
- **Step-up**: an existing session that falls short gets one more factor added (`/login/mfa?return=…`)
  instead of a new sign-in. **Enrolment**: a sign-in adds a factor the user did not hold yet ("Set up
  two-step sign-in").

### The server setting: four fields instead of two

`second_factors` and `passkey_sign_in` go. In their place:

| Field | Type | Built-in | Meaning |
|---|---|---|---|
| `passkey_first_factor` | bool | false | A passkey with PIN or biometric signs in on its own and counts as two factors (was `passkey_sign_in`). |
| `second_factor_required` | bool | true | Every sign-in needs a second factor. |
| `second_factor_methods` | subset of `totp`, `passkey` | both | What users may enrol, and what counts as a second factor. Empty: nobody can enrol one. |
| `mail_fallback` | bool | false | A user holding **no** TOTP secret and **no** passkey may pass a second-factor requirement with a mailed code. |

They are nullable columns on the default's settings row, as today: `NULL` means "the built-in value",
so a fresh install behaves exactly as today's built-in (`second_factors` unset = `[totp, passkey]` =
required). They are configurable like every sign-in field: `IDP_SETTING_PASSKEY_FIRST_FACTOR`,
`IDP_SETTING_SECOND_FACTOR_REQUIRED`, `IDP_SETTING_SECOND_FACTOR_METHODS` (`totp,passkey` or `none`),
`IDP_SETTING_MAIL_FALLBACK`, and the same names in `IDP_SETTINGS_FILE`.

**Stored values carry over** in the migration, row by row:

| Stored today | After the upgrade |
|---|---|
| `second_factors` NULL | all three new fields NULL (built-in: required, `[totp, passkey]`, no fallback) |
| `second_factors` `''` (none) | `second_factor_required` false, `second_factor_methods` `totp,passkey`, `mail_fallback` false |
| `second_factors` `totp,passkey` | required true, methods `totp,passkey`, fallback false |
| `second_factors` `totp,mail` | required true, methods `totp`, fallback **true** |
| `second_factors` `mail` | required true, methods `''`, fallback true |
| `passkey_sign_in` x | `passkey_first_factor` x |

One behaviour changes for `mail` users: a user who holds TOTP or a passkey can no longer pass with a
mail code. That is the point of "fallback". The old variables `IDP_SETTING_SECOND_FACTORS` and
`IDP_SETTING_PASSKEY_SIGN_IN` (and the file keys) refuse the start, naming their replacements, the way
the earlier removed sign-in variables do (`deployment/README.md`).

### Each application can tighten, never loosen

Five new columns on `clients` (`backend/internal/directory/clients.go`):

| Column | Default | Tightens how |
|---|---|---|
| `require_second_factor` | false | needs a second factor even when the server does not |
| `second_factor_methods` | `''` = the server's | only these of the server's methods count here |
| `require_user_verification` | false | a passkey counts only if it answered with PIN or biometric |
| `refuse_passkey_alone` | false | a passkey-alone sign-in must sign in again with the password here |
| `refuse_mail_fallback` | false | users holding nothing must enrol a real factor here |

None of these can loosen anything by construction: a boolean can only add a demand, and the method
list is intersected with the server's. Saving a client that names a method the server does not offer is
refused with 422 naming `second_factor_methods`.

The **effective requirement** of a target is computed every time a sign-in is judged, from the server
setting and the client's columns:

| Server | GitLab's columns | Effective for GitLab |
|---|---|---|
| required: no; methods totp, passkey | (nothing) | no second factor needed |
| required: no; methods totp, passkey | `require_second_factor` | totp or passkey required |
| required: yes; methods totp, passkey | `second_factor_methods: [passkey]` | passkey required; TOTP no longer counts here |
| required: yes; methods totp, passkey | passkey + `require_user_verification` | passkey with PIN/biometric required |
| required: yes; methods totp | `second_factor_methods: [passkey]` | refused when saving |
| `passkey_first_factor` on | `refuse_passkey_alone` | a passkey-alone session signs in again with the password |
| required: yes; bob holds nothing; `mail_fallback` on | (nothing) | bob may pass with a mail code until he enrols |
| same | `refuse_mail_fallback` | bob must enrol TOTP or a passkey |

It is judged where today's rule is judged: at the authorization, at every code exchange and refresh
(and introspection), and for every admin API request. Tightening GitLab therefore ends its weaker
sign-ins at their next refresh, with `invalid_grant`, as switching a method off does today.

`acr_values=mfa` on an authorization request stays what it is: one more tightening, for that request,
on top of the client's requirement.

### The two built-in applications

- **The admin app** always requires a second factor, whatever the server says, and keeps "Confirm it's
  you" within 5 minutes. An administrator can make it stricter, not looser, through four new fields of
  the sign-in setting: `admin_second_factor_methods`, `admin_require_user_verification`,
  `admin_refuse_passkey_alone`, `admin_refuse_mail_fallback` (the same meaning as the client columns).
  They live on the settings page, are configurable by `IDP_SETTING_ADMIN_…`, and the existing rule "a
  change the caller's own admin session would not meet is refused with 403" now covers them too.
- **My profile** has no requirement of its own: it takes the server setting. With
  `second_factor_required` off, bob without a factor reaches My profile on a password; with it on, he
  enrols first. (Today My profile accepts any session at all, even one short of the setting.)

### One held factor, the user's pick

After the password, a user who holds a factor is asked for **one**, their pick, at every sign-in. Where
the target's requirement names methods, only factors of those are offered; a user who holds none of
those is still asked one of what they hold (never let in on less than they enrolled), and then the
enrolment adds one that counts. Worked example, Harbor counts only passkeys:

| User | `/login/mfa` offers | then |
|---|---|---|
| alice: TOTP + passkey | her passkey (and recovery codes) | in |
| bob: TOTP only | his TOTP code | "Add a passkey", then in |
| carl: nothing | (skipped) | "Add a passkey" (and "Email me a code instead" while the fallback applies) |

### The mail code, only as a fallback

"Email me a code instead" is offered on the enrolment page only to a user holding no TOTP secret and no
passkey, while `mail_fallback` is on and the target does not refuse it. A `sign-in` or `confirm` code
accepted in the same flow less than 5 minutes ago still stands in for it, exactly as
`2026-12-09-mail-code-carries-over` made it (one mail per flow).

### A passkey that must show user verification

To judge `require_user_verification` at a refresh, the grant has to remember whether the passkey
answered with PIN or biometric. A new factor kind `passkey_uv` is stored *besides* `passkey` when it
did: `password passkey passkey_uv`. Older sessions simply lack it and count as "not verified".

### Admin API and admin app

- `GET`/`PATCH /api/policy`: the four server fields and the four `admin_*` fields replace
  `second_factors` and `passkey_sign_in`.
- Client answers and writes: the five requirement fields, plus a read-only `server_requirement` so the
  editor can show which toggles the server already enforces.
- Settings › Sign-in: "Second factor" row becomes Required · Authenticator app · Passkey · "Email a code
  to users without one"; a new section "Admin app" with its four toggles and Required shown on and
  locked.
- Client editor: a new group "Sign-in requirement" between Protocol and Lifetimes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: the sign-in policy (new fields, `passkey_uv`, judging the effective requirement), a new
  requirement for the effective requirement itself, sign-in for authorization, token format (`acr` per
  client), the admin client's recent proof (wording).
- `directory`: a new requirement for the client's sign-in requirement columns.
- `authentication`: sign-in, sessions, second-factor step, passkey sign-in, authentication methods,
  passkeys (user verification at registration), step-up, code step, new password step, email
  verification, enrolment step, confirm code, enrolment links, recent mail code counts.
- `admin-api`: caller, admin session, client administration, sign-in policy administration.
- `admin-ui`: admin app gate, client editor, sign-in policy editing.
- `platform`: settings configuration, configured settings.
- `profile`: self-service API (judged by the server setting), second factors overview.

## Impact

- Backend: `internal/directory` (policy, settings, configured, clients), `internal/config`,
  `internal/auth` (signin, enrol, stepup, pending, passkeys, model, flow), `internal/oidc` (authorize,
  grants, admin, token), `internal/web` (policy, enrol, mfa, admin_policy, admin_objects, gate, me_mfa,
  templates `mfa.html`, `enrol.html`), migration `00003_sign_in_requirement` in sqlite, postgres, mysql.
- Frontend: admin `policy-editor.ts`, `client-editor.ts`, `admin-api.ts`; profile `me-api.ts`, `mfa.ts`.
- Docs: `docs/users/sign-in-policy.md`, `signing-in.md`, `applications.md`, `admin-app.md`,
  `caveats-and-faq.md`; `docs/admin/configuration.md`, `preconfigured-settings.md`, `troubleshooting.md`;
  `deployment/README.md`, `settings.example.yaml`, `docker-compose.example.yml`; CHANGELOG.
- Sessions and grants are **not** ended by the upgrade; they are judged against the new rules from the
  first request on.
- **Integration (id.rand0m.me)**: after the upgrade, set `require_second_factor` on the clients that
  should have it (the admin app has it built in), and replace any `IDP_SETTING_SECOND_FACTORS` /
  `IDP_SETTING_PASSKEY_SIGN_IN` in its environment before starting the new image, or it will refuse to
  start.
