## Why

The sign-in setting today is one **bar**: the stored field `sign_in`, one of `password`,
`second-factor` (built-in) or `passkey`, naming the weakest sign-in the server accepts. Every session
and every grant (the server-side record of an application's sign-in, behind its codes and refresh
tokens) stores a **level**, the highest bar its factors complete, and every judgement compares that
level with the bar.

The owner settled the shape of the setting in the shaping proposal `docs/proposals/rework-sign-in`
(§1, mockup C3 in its `settings-mockups.html`): not a bar but **two rows of switches**, so that an
administrator can say *which* methods count rather than *how strong* a sign-in must be:

| Row | Switches (built-in) | Meaning |
|---|---|---|
| First factor | Password (always on) · Passkey alone (`passkey_sign_in`, off) | Passkey alone: a passkey with PIN, fingerprint or face signs in on its own and counts as both factors. |
| Second factor | Authenticator app (on) · Passkey (on) · Code by mail (off) | While any of them is on, every sign-in needs one of them; all off: the password alone. |

The bar cannot express that: "only a passkey counts" and "an authenticator app or a mail code" are
not points on one scale. Nor can it express *turning a method off*: an administrator who learns that
authenticator apps are being phished wants every TOTP sign-in to stop counting **now**, not to raise
a bar that also throws out passkey users.

A fourth second factor arrives with it: **Code by mail**, a six-digit code mailed to the user's
verified address after the password. It is meant for the homelab case of family accounts that will
never set up an authenticator: switched on, such a user gets "Email me a code instead" where they
would otherwise be forced to add an app.

## What Changes

**The setting.** `sign_in` goes; `second_factors`, a list of `totp`, `passkey` and `mail`, takes its
place. `passkey_sign_in` stays as it is. Unset, the list is the built-in `[totp, passkey]`; the empty
list means "none" (password alone). Configuration: `IDP_SETTING_SECOND_FACTORS=totp,passkey,mail` or
`IDP_SETTING_SECOND_FACTORS=none`, and `second_factors: [totp, passkey]` (or `[]`) in the settings
file. `IDP_SETTING_SIGN_IN` and the file key `sign_in` become unknown settings, which refuse the
start like every other unknown key (no deployment exists that needs an upgrade path).

**Factor kinds instead of levels.** A session and a grant store the *kinds* of factor the sign-in
proved, not a level. The kinds are `password`, `totp`, `recovery` (a recovery code), `passkey` (a
passkey after the password), `passkey_alone` (a passkey with user verification signing in on its
own), and `mail` (the mail second factor). Worked example, with the built-in switches `totp,passkey`:

| alice signs in with … | stored `factors` | `amr` | meets the setting? | `acr` |
|---|---|---|---|---|
| password | `password` | `["pwd"]` | no (a second factor is required) | — |
| password + authenticator code | `password totp` | `["pwd","otp","mfa"]` | yes | `mfa` |
| password + recovery code | `password recovery` | `["pwd","otp","mfa"]` | yes | `mfa` |
| password + YubiKey touched | `password passkey` | `["pwd","hwk","mfa"]` | yes | `mfa` |
| password + mail code | `password mail` | `["pwd","mail"]` | no: `mail` is off | — |

Now the administrator switches the authenticator app **off** (`second_factors: [passkey]`). Nothing
is rewritten in the database, but every judgement reads the switches *as they are now*: alice's
`password totp` session stops meeting the setting on its next request, her refresh tokens made from
it are refused with `invalid_grant` (and kept, so they work again if the switch goes back on), and
her next sign-in asks for her passkey, or makes her add one. Recovery codes stop counting with the
authenticator app, since they are its backup.

Migration `00028_sign_in_methods` (all three dialects) drops `settings.sign_in`, adds
`settings.second_factors`, ends every session and grant, and replaces `sessions.level` and
`grants.level` with `factors`, NOT NULL with a CHECK that refuses an empty value, so that no code
path can ever write a session with no kinds.

**Where the rule is applied.** Authorization, code exchange, refresh, introspection, every admin API
request and the admin gate on one host compare the stored kinds with the switches. An authorization
request with `mfa` in `acr_values` additionally needs a counting second factor (or a passkey alone),
even while every second factor is off. If nothing could meet it — every second factor off and
Passkey alone off — the request is answered `access_denied`, "no second factor is enabled on this
server", without showing the user any page: there is no factor they could add.

**`acr` and `amr`.** `acr` is `mfa` exactly when the sign-in used a second factor that counts *now*,
or a passkey alone; otherwise `pwd`. `acr` is computed when a token is issued, so it follows the
switches too. `amr` lists the methods: `mail` for the mail second factor, which carries no `mfa`
marker (so an application that wants a hardware factor can still tell). A sign-in *by* a code (the
"Check your email" first factor for accounts without a password) stays `["pwd"]`, because the user
then chooses a password.

**Code by mail.** A third mail-code purpose, `second-factor`, next to `sign-in` and `confirm`; codes
of one purpose are never accepted for another. It is capped at 1 a minute and 10 a day per user. It
is offered only while `mail` is on, after the password, and only to a user holding **no** TOTP secret
and **no** passkey, of any method, switched on or off: it is never a way around a factor the user
holds. It appears as a link, "Email me a code instead", under the enrolment choices; with only `mail`
switched on it is the only choice. The muted line under the switch in the admin app says why it is
weaker: "whoever reads the mailbox can also reset the password." The relying-party documentation
says that `acr` `mfa` may rest on a mailbox while Code by mail is on.

**Enrolment** (adding a factor during the sign-in) offers only switched-on methods: with only
Passkey on, the choice is a passkey; a profile link "Add an authenticator app" while the app is off
adds nothing.

**Step 3**, the held-factor step (`/login/mfa`, where a user proves a factor they already hold),
offers the held factors of switched-on methods; a user holding only factors of switched-off methods
is still asked for one of them, so that nobody can skip a factor they hold, and then adds a counting
one. Recovery codes are offered while any remain.

**Admin API and editor.** `GET /api/policy` gains `enrolment: {totp_only, passkey_only, both, none}`,
the number of enabled users by the second factors they hold; the editor uses it to show, before
saving, "12 users would need to add another factor". `PATCH /api/policy` refuses with 403 a
`second_factors` the caller's own session would not meet, and a `passkey_sign_in: false` from a
session made with a passkey alone. The Sign-in section of Settings becomes mockup C3: a "First
factor" row (Password, always; Passkey alone), a "Second factor" row (Authenticator app, Passkey,
Code by mail), the muted mail line, a "Signing in with / Gets in" table, lock pills on configured
fields, Edit/Save/Cancel, and the way-back line naming `IDP_SETTING_SECOND_FACTORS`.

**My profile.** `GET /api/me/mfa` returns `second_factors` instead of the bar; the Security page
warns "Your next sign-in asks you to add one." when a removal leaves the user with no held factor of
a switched-on method while a second factor is required, and offers Add/Replace only for switched-on
methods.

**Removed.** The bar `sign_in`, the level type and every comparison of levels; the "Lost your
passkey?" way out of the passkey-only step (`GET /login/mfa/cancel`), which recovery codes on the
same page now cover.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: sign-in policy (switches, factor kinds), sign-in for authorization (`access_denied` for an
  unmeetable `mfa`), token format (`acr`, `amr`).
- `authentication`: sessions, held-factor step, passkey sign-in, authentication methods, step-up,
  mail code (third purpose), code step, new password step, enrolment step, confirm code, enrolment
  links.
- `admin-api`: caller, admin session, sign-in policy administration.
- `admin-ui`: admin app gate, sign-in policy editing.
- `platform`: settings configuration, configured settings.
- `profile`: self-service API, second factors overview.

## Impact

- Backend: `internal/directory` (policy), `internal/auth` (flows, codes, enrolment, step-up,
  model), `internal/oidc`, `internal/web`, `internal/config`, migration `00028` in sqlite, postgres
  and mysql; templates `enrol.html`, `mfa.html`.
- Frontend: admin `policy-editor.ts`, `admin-api.ts`; profile `mfa.ts`, `me-api.ts`.
- Docs: `docs/users/sign-in-policy.md` (rewritten around the switches), configuration, relying-party
  notes on `acr`, deployment examples.
- Every session and grant ends at the upgrade; users sign in again.
