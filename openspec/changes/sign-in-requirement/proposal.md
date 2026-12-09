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

### The server setting: five fields instead of two

`second_factors` and `passkey_sign_in` go. In their place:

| Field | Type | Built-in | Meaning |
|---|---|---|---|
| `passkey_first_factor` | bool | false | A passkey with PIN or biometric signs in on its own and counts as two factors (was `passkey_sign_in`). |
| `second_factor_required` | bool | true | Every sign-in needs a second factor. |
| `second_factor_methods` | subset of `totp`, `passkey` | both | What users may enrol, and what counts as a second factor. Empty: nobody can enrol one. |
| `second_factor_user_verification` | bool | false | A passkey counts as second factor only when it answered with PIN or biometric. |
| `mail_fallback` | bool | false | A user holding **no factor that counts** for the target may pass a second-factor requirement with a mailed code ("only if nothing else is available"). |

They are nullable columns on the default's settings row, as today: `NULL` means "the built-in value",
so a fresh install behaves exactly as today's built-in (`second_factors` unset = `[totp, passkey]` =
required). They are configurable like every sign-in field: `IDP_SETTING_PASSKEY_FIRST_FACTOR`,
`IDP_SETTING_SECOND_FACTOR_REQUIRED`, `IDP_SETTING_SECOND_FACTOR_METHODS` (`totp,passkey` or `none`),
`IDP_SETTING_SECOND_FACTOR_USER_VERIFICATION`, `IDP_SETTING_MAIL_FALLBACK`, and the same names in
`IDP_SETTINGS_FILE`. A configuration that would leave the server's or the admin app's requirement
unmeetable (a second factor required, but no method, no passkey alone and no mail fallback) refuses
the start rather than locking everybody out.

**Stored values carry over** in the migration, row by row:

| Stored today | After the upgrade |
|---|---|
| `second_factors` NULL | the new fields NULL (built-in: required, `[totp, passkey]`, no fallback) |
| `second_factors` `''` (none) | `second_factor_required` false, `second_factor_methods` `totp,passkey`, `mail_fallback` false |
| `second_factors` `totp,passkey` | required true, methods `totp,passkey`, fallback false |
| `second_factors` `totp,mail` | required true, methods `totp`, fallback **true** |
| `second_factors` `mail` | required true, methods `''`, fallback true |
| `passkey_sign_in` x | `passkey_first_factor` x |
| (nothing) | `second_factor_user_verification` NULL (built-in: off) |

Nobody loses a way in: on a stored `mail` setting, bob, who holds only a TOTP secret that no longer
counts (no method is on), is asked his code and then offered the mail code, the admin app included. The
migration is split in two (`00003` adds and fills, `00004` drops the old columns) and is safe to re-run
on MariaDB. The old variables `IDP_SETTING_SECOND_FACTORS` and `IDP_SETTING_PASSKEY_SIGN_IN` (and the
file keys) refuse the start, the way the earlier removed sign-in variables do (`deployment/README.md`),
with the replacement spelled out: `IDP_SETTING_SECOND_FACTORS=none` → set
`IDP_SETTING_SECOND_FACTOR_REQUIRED=false`; `=totp,mail` → `…_REQUIRED=true`, `…_METHODS=totp`,
`IDP_SETTING_MAIL_FALLBACK=true`; and so on.

### Each application can tighten, never loosen

Five new columns on `clients` (`backend/internal/directory/clients.go`):

| Column | Default | Tightens how |
|---|---|---|
| `require_second_factor` | false | needs a second factor even when the server does not |
| `second_factor_methods` | `''` = the server's | only these of the server's methods count here |
| `require_user_verification` | false | a passkey counts only if it answered with PIN or biometric (where the server does not already ask it) |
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

- **The admin app** requires a second factor, whatever the server says, and keeps "Confirm it's you"
  within 5 minutes. The only way to switch that off is the break-glass field
  `admin_require_second_factor`, built-in true and settable **only by configuration**
  (`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`), never through the API or the app: the documented
  way back in when every administrator has lost their factor. An administrator can make it stricter, not looser, through four new fields of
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

Harbor narrowing its methods **without** requiring a second factor still asks alice her passkey, not her
TOTP code; bob, holding nothing, gets in on his password. A Harbor whose own method list shares nothing
with the server's (it says `[passkey]`, the server now offers only `totp`) is unmeetable: its
authorization answers `access_denied`, rather than quietly accepting less. And a sign-in that cannot
meet its target and has nothing left to offer ends on a short page saying this account cannot sign in
there, with no session.

### The mail code, only as a fallback

"Email me a code instead" is offered on the enrolment page, beside the enrolment choices, only to a user
holding no factor that counts for the target, while `mail_fallback` is on and the target does not refuse
it. bob, whose only factor is a TOTP secret where crm counts only passkeys, has nothing else available
and may use it; alice, holding a passkey, is asked her passkey and never offered it. A `sign-in` or `confirm` code
accepted in the same flow less than 5 minutes ago still stands in for it, exactly as
`2026-12-09-mail-code-carries-over` made it (one mail per flow).

### A passkey that must show user verification

To judge `require_user_verification` at a refresh, the grant has to remember whether the passkey
answered with PIN or biometric. A new factor kind `passkey_uv` is stored *besides* `passkey` when it
did: `password passkey passkey_uv`. Older sessions simply lack it and count as "not verified". The
sign-in's second-factor step asks passkeys with user verification `preferred`: a PIN-less security key
still answers by touch, and where verification is required the sign-in then offers adding a passkey
that verifies, instead of leaving the user at a browser PIN prompt. The step-up and registration ask
`required` where verification is required.

### Admin API and admin app

- `GET`/`PATCH /api/policy`: the five server fields and the four `admin_*` fields replace
  `second_factors` and `passkey_sign_in`; `admin_require_second_factor` is reported (with its configured
  source) and refused with 409 when written.
- Client answers and writes: the five requirement fields, plus a read-only `server_requirement` so the
  editor can show which toggles the server already enforces.
- Settings › Sign-in: "Second factor" row becomes Required · Authenticator app · Passkey · "Passkeys
  only with PIN or biometric" · "Email a code to users without one"; a new section "Admin app" with its four toggles and Required shown on and
  locked.
- Client editor: a new group "Sign-in requirement" between Protocol and Lifetimes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: the sign-in policy (new fields, `passkey_uv`, judging the effective requirement), a new
  requirement for the effective requirement itself, sign-in for authorization, token format (`acr` per
  client), refresh tokens (`acr` under the client's requirement at the refresh), the admin client's
  recent proof (wording).
- `directory`: a new requirement for the client's sign-in requirement columns.
- `authentication`: sign-in, sessions, second-factor step, passkey sign-in, authentication methods,
  passkeys (user verification at registration), step-up, code step, new password step, email
  verification, enrolment step, confirm code, enrolment links, recent mail code counts.
- `admin-api`: caller, admin session, client administration, sign-in policy administration.
- `admin-ui`: admin app gate, client editor, sign-in policy editing.
- `platform`: settings configuration, configured settings.
- `signup`: account creation (enrols what the return target's effective requirement asks).
- `profile`: self-service API (judged by the server setting), second factors overview.

## Impact

- Backend: `internal/directory` (policy, settings, configured, clients), `internal/config`,
  `internal/auth` (signin, enrol, stepup, pending, passkeys, model, flow), `internal/oidc` (authorize,
  grants, admin, token), `internal/web` (policy, enrol, mfa, admin_policy, admin_objects, gate, me_mfa,
  templates `mfa.html`, `enrol.html`, a short "cannot sign in here" page), migrations
  `00003_sign_in_requirement` and `00004_drop_second_factors` in sqlite, postgres, mysql.
- Frontend: admin `policy-editor.ts`, `client-editor.ts`, `admin-api.ts`; profile `me-api.ts`, `mfa.ts`.
- Docs: `docs/users/sign-in-policy.md`, `signing-in.md`, `applications.md`, `admin-app.md`,
  `caveats-and-faq.md`; `docs/admin/configuration.md`, `preconfigured-settings.md`, `troubleshooting.md`;
  `deployment/README.md`, `settings.example.yaml`, `docker-compose.example.yml`; CHANGELOG.
- Sessions and grants are **not** ended by the upgrade; they are judged against the new rules from the
  first request on.
- **Integration (id.rand0m.me)**: its sign-in setting is stored, not configured, so no environment
  renames are needed. Before the upgrade, back up `data/`; read `settings.second_factors` from the
  backup copy to know what the migration will translate; make sure the owner holds a factor that counts
  for the admin app (it now requires one). After the upgrade, set `require_second_factor` on the clients
  that should have it.
