## Why

Today the idp has a **sign-in policy** in 3 + N places: a default policy, one optional policy per
client (an OpenID Connect application such as `crm` or `wiki`), and the admin app and My profile each
judged by their own rule. Each policy has six fields that decide strength — `require_mfa`,
`require_passkey` and four "passkey uses", one per kind of passkey answer (`passkey_key_uv`,
`passkey_key`, `passkey_synced_uv`, `passkey_synced`, each `sign-in`, `second-factor` or `none`) — plus
a list of the fields clients may override. The owner of this homelab idp wants one answer for the whole
server: "one single 'sign in' config that applies to all … for N clients, the number of settings forms
goes from '3+N' to '1'" (docs/proposals/rework-sign-in, §1; §9 req. 8–10, 20, 21).

The passkey matrix is also hard to reason about: it is not monotone (a security key may count as a
second factor but not sign in, a synced passkey the other way round), it can be set to states nobody
can meet, and its "security key vs. synced passkey" split rests on what the authenticator says of
itself, unchecked.

## What Changes

**One bar.** A single server-wide setting, the *bar*, names the weakest sign-in the server accepts.
Every bar also accepts everything to its right:

| Bar (`sign_in`) | Accepted |
|---|---|
| `password` | a password |
| `second-factor` ("+ Second factor", the built-in) | a password and an authenticator code, a recovery code or any passkey |
| `passkey` | a password and any passkey, or a passkey with PIN, fingerprint or face alone (only while passkeys may sign in alone) |

**One checkbox.** `passkey_sign_in`, "Passkeys can sign in on their own", built-in **off**. Off: the
"Sign in with a passkey" button disappears from page 1 and page 2 of the sign-in; a passkey counts only
after the password; the Passkey bar therefore means password + passkey. On: a passkey whose answer
carries *user verification* (UV — the authenticator checked a PIN, fingerprint or face, not just a
touch) signs in alone at the highest level. A touch-only passkey never signs in alone.

**Stored levels.** Each sign-in gets a *level*: the highest bar its factors complete. Worked examples:

| alice signs in with … | methods (`amr`) | level | `acr` |
|---|---|---|---|
| password | `pwd` | password | `pwd` |
| password + authenticator code | `pwd otp mfa` | second-factor | `mfa` |
| password + YubiKey touched (no PIN) | `pwd hwk mfa` | passkey | `mfa` |
| MacBook passkey with Touch ID, alone (checkbox on) | `hwk mfa` | passkey | `mfa` |
| YubiKey touched, alone | — | none: no session | — |

The level is stored, NOT NULL, on the session (`sessions.level`) and copied to every grant made from it
(`grants.level`; a *grant* is one application's sign-in: its code, refresh token, admin session).
Authorization, code exchange, refresh, introspection and every admin API request compare the stored
level with the bar; no judgement reads `amr` any more. `amr` stays as the description of the methods.

**Per application: only `acr_values=mfa`.** An application that wants more than the bar puts `mfa` in
`acr_values`; the idp then needs at least + Second factor for that request. `acr` in the tokens is `mfa`
exactly at + Second factor or above. The request travels through the browser, so the application must
check `acr` itself — the relying-party docs say so.

**Changing the setting cannot lock the caller out.** `PATCH /api/policy` refuses (403, "sign in at that
level first") a bar above the level of the administrator's own sign-in, and switching passkeys off from
a sign-in made without a password (it would end that very session). The way back from any other
lock-out is `IDP_SETTING_SIGN_IN`, named on the Settings page.

**Switching passkeys off ends what they made.** Every session and grant made without a password ends,
in the same transaction as the change, and at start when configuration has it off.

**Removed, no upgrade path** (no production deployment exists): per-client policies
(`/api/clients/{id}/policy`, the client page's Sign-in tab, per-client keys in the settings file),
`require_mfa`, `require_passkey`, the four passkey uses, the policy's `overridable` list, the former
`IDP_PASSKEY_LEVEL` migration. One migration (00023, all three dialects) drops the columns and ends every
session and grant: everyone signs in again once. Removed keys become unknown settings under today's rule
(an unknown `IDP_SETTING_*` with a value, or an unknown settings-file key, refuses the start;
`IDP_PASSKEY_LEVEL` is now an unknown variable, which only warns).

**Sign-up is server-wide.** `allow_signup`, `require_approval` and the sign-up folder exist only on the
default; the sign-up scope (the client a return target names) is gone, and so is the `client_id` in the
sign-up's `user.create` event.

**Until C2** (later change `profile-show-remove`) My profile still enrols factors as today, and a
session below the bar still reaches My profile. Passkey registration no longer reads passkey uses. The
user-verification request becomes fixed per ceremony: `required` for passkey sign-in without a password,
`discouraged` at the second-factor step and the step-up, `preferred` at registration.

**Admin app.** Settings › Sign-in shows the bar, one line saying what it accepts, the checkbox, the
line "Only a bar your own sign-in meets. Way back: `IDP_SETTING_SIGN_IN`.", and the sign-up row. The
client Sign-in tab and its route are gone.

What is lost, on purpose: "hr needs a passkey, wiki a password" and "admins need more than users". An
application stricter than the rest asks with `acr_values=mfa` and checks `acr`.

## Capabilities

### Modified Capabilities
- `oidc`: the sign-in setting replaces the sign-in policy; authorization, exchange, refresh and
  introspection judge stored levels; `acr` from the level.
- `authentication`: levels, the passkey checkbox, fixed user-verification requests, sessions carry a
  level; passkey uses, the former passkey level and the "falls short" notice are removed.
- `admin-api`: `/api/policy` with the new fields and the self-lock-out refusal; client policies gone;
  callers judged by level.
- `admin-ui`: Settings › Sign-in as one bar, checkbox and sign-up; the client Sign-in tab is gone.
- `signup`: server-wide sign-up.
- `profile`: registration without passkey uses; any session reaches My profile.
- `platform`: `sign_in` and `passkey_sign_in` in the settings configuration; the per-client policy keys
  and `overridable` removed.
- `directory`: deleting a client no longer deletes a sign-in policy (it has none). Not named in the
  split; carried here so that the spec matches the code.

## Impact

- Backend: `internal/directory` (policy.go rewritten, configured.go, settings.go), `internal/auth`
  (levels on sessions, passkeys.go, pending.go, stepup.go, verify.go, signup.go), `internal/oidc`
  (authorize, grants, admin session, `acr`), `internal/web` (policy.go, admin_policy.go, admin.go,
  pages.go, mfa.go, signup.go), `internal/config` (settings keys; `IDP_PASSKEY_LEVEL` gone),
  `cmd/idp` (start-time end of password-less sign-ins), seed, migrations `00023_one_sign_in_setting.sql`.
- Frontend: admin app policy editor rewritten, client Sign-in tab removed; profile app loses the
  `passkeys_off` case.
- Docs: sign-in policy, caveats and FAQ (passkeys), applications (relying parties must check `acr`),
  configuration, preconfigured settings, security, troubleshooting, examples, deployment examples.
