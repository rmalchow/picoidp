---
title: "Sign-in policy"
description: "How strongly users must sign in: the server's floor, what each application adds on top, the admin app's own requirement, and the mail code as a fallback."
order: 7
---

## A floor that applications can only raise

How users must sign in is decided in two places:

- **The server's setting**, on **Settings › Sign-in** (needs `write` on the root folder). It is the
  **floor**: the least every sign-in must prove, for every application, My profile and the admin app.
- **Each application** (client) can **add** to the floor in its own **Sign-in requirement** (see
  [Applications](/docs/users/applications/#sign-in-requirement)): require a second factor where the
  server does not, count only passkeys, insist on a passkey with PIN or biometric, refuse a passkey
  alone or refuse the mail code. An application can only be **stricter** than the server, never looser.

The admin app has its own section on the same page (see [The admin app](#the-admin-app)): it always
requires a second factor, whatever the floor says. My profile has nothing of its own: it follows the
floor.

What a sign-in must prove for one application, the floor plus what that application adds, is its
**effective requirement**. A worked example, a family homelab whose server does not require a second
factor:

| Application | It adds | What its users need |
|---|---|---|
| photos | nothing | a password |
| GitLab | **Require** | password + authenticator app or passkey |
| Harbor | **Require**, methods **Passkey** | password + passkey; an authenticator code does not count there |
| (admin app) | always requires | password + authenticator app or passkey |
| (My profile) | nothing, follows the floor | a password |

## The server's setting

**Settings › Sign-in** shows two rows of switches:

| Row | Switch | Built-in | What it does |
|---|---|---|---|
| **First factor** | **Password** | always on | Cannot be switched off. |
| | **Passkey alone** | off | A passkey used with its PIN, fingerprint or face signs in on its own, without a password, and counts as both factors. |
| **Second factor** | **Required** | on | Every sign-in needs a second factor. |
| | **Authenticator app** | on | A six-digit code from an app (TOTP) counts as second factor; recovery codes count with it. |
| | **Passkey** | on | A passkey after the password counts as second factor. |
| | **Passkeys only with PIN or biometric** | off | A passkey counts as second factor only when it answered with its PIN, fingerprint or face, not when it was only touched. |
| | **Email a code to users without one** | off | The mail fallback: a user holding no factor that counts may pass with a code mailed after the password (see [The mail code, only as a fallback](#the-mail-code-only-as-a-fallback)). |

**Required** and the methods are separate switches. Authenticator app and Passkey say what users may
set up and what counts; Required says whether everyone must have one. With **Required** off and both
methods on, a user without a second factor signs in with a password alone, but a user who set one up
is still asked for it at every sign-in (see
[A factor you hold is always asked](#a-factor-you-hold-is-always-asked)). With both methods off,
nobody can set one up.

The names in the API and the configuration are `passkey_first_factor`, `second_factor_required`,
`second_factor_methods` (`totp`, `passkey`), `second_factor_user_verification` and `mail_fallback`.

### What gets in

Below the switches, a table shows what each way of signing in gets where an application adds
nothing. It follows the switches while you edit. With the built-in setting:

| Signing in with | Gets in |
|---|---|
| Password | ✗ then adds a second factor |
| Password + authenticator code (or recovery code) | ✓ |
| Password + passkey | ✓ |
| Password + code by mail, holding nothing that counts | — off |
| Passkey with PIN, alone | — off |

Switch **Required** off and the first row becomes ✓. Switch **Passkeys only with PIN or biometric**
on and the third says "✓ with PIN or biometric".

While you edit, a line says how many users would need to add another factor under the new setting
("3 users would need to add another factor"): enabled users who hold none of the methods you leave on.

### Passkey alone

- **Off**: the sign-in pages show no "Sign in with a passkey". Every passkey, with PIN or not, counts
  only after the password, as a second factor (while **Passkey** is on in the second row).
- **On**: a passkey used with PIN, fingerprint or face (user verification) signs in alone and counts
  as **both factors**: it gets in wherever the application does not refuse a passkey alone. A passkey
  you only touch (a security key without a PIN) never signs in alone; it still works after the
  password.

Whether a passkey is a security key or synced to a cloud account (iCloud Keychain, Google Password
Manager) makes no difference.

Switching **Passkey alone** off ends every session and application sign-in made without a password:
those users sign in with their password next time.

### Passkeys only with PIN or biometric

A passkey answers a sign-in either with **user verification** (you unlocked it with its PIN,
fingerprint or face) or by a mere touch (a security key without a PIN). With this switch on, only
the first kind counts as second factor. The sign-in asks every passkey for verification where it
can (`preferred`), so a passkey with a PIN or fingerprint usually gives it without anyone noticing.
`dave`, whose only factor is a security key without a PIN, is still asked to touch it (a factor you
hold is always asked), and the sign-in then asks them to add a passkey that verifies, or an
authenticator app.

Sessions made before the upgrade to this version do not record whether the passkey verified, and
count as "not verified".

## The mail code, only as a fallback

With **Email a code to users without one** on, a user who holds **no factor that counts** for the
application they sign in to sees **Email me a code instead** beside "Add an authenticator app" and
"Add a passkey" after the password. A code (`kp7m-x2ae`) goes to their address; typing it finishes the
sign-in without adding anything, and the next sign-in offers the same choice again. At most one code
per 30 seconds and 30 a day per user.

"Holds no factor that counts" is judged for the application at hand. With the mail fallback on and
crm counting only passkeys:

| User | Holds | Mail code offered for crm? |
|---|---|---|
| `carl` | nothing | yes, beside "Add a passkey" |
| `bob` | an authenticator app only (does not count for crm) | yes: bob is asked for the authenticator code first, then offered "Add a passkey" and the mail code |
| `alice` | an authenticator app and a passkey | no: the passkey is asked, and it counts |

The mail code is never offered **instead of** a factor that counts. An application can refuse it for
itself (**Code by mail: Refuse**); its users without a factor must then set one up.

> **Caveat:** The mail code is the weakest second factor: whoever reads the user's mailbox can also
> reset the password, and then has both. Use it where a second factor on a device is not realistic,
> and refuse it for the applications that matter, the admin app included (**Refuse code by mail**).

## A factor you hold is always asked

After the password, a user who holds a second factor is asked for **one**, their pick, at every
sign-in, **also where nothing requires a second factor**. `alice` set up an authenticator app; even
with **Required** off and an application that adds nothing, the password alone never gets alice in.

Where the application counts only some methods, only the user's factors of those are offered. A user who
holds none of those is asked one of what they hold anyway (never let in on less than they set up),
and then asked to add one that counts. Harbor counts only passkeys:

| User | The second step offers | Then |
|---|---|---|
| `alice`: authenticator app + passkey | the passkey (and recovery codes); "Only a passkey is accepted here." | in |
| `bob`: authenticator app only | the authenticator code | "Add a passkey", then in |
| `carl`: nothing | (skipped) | "Add a passkey" (and "Email me a code instead" while the mail fallback applies) |

### When nothing can be offered

A sign-in that does not meet the application's requirement and has nothing left to offer (no method
the user may add, no mail fallback for them) does not let the user in anyway. It ends on a short page,
**Can't sign in to GitLab**, with **Back to sign-in**, and creates no session. Example: the server
offers no method and has the mail fallback on, GitLab requires a second factor and refuses the mail
code; `carl`, who holds nothing, gets this page for GitLab.

An application whose own methods share none with the server's (it counts only passkeys, and the
server no longer offers passkeys) cannot be met by anyone: its sign-ins are refused before any page,
with `error=access_denied` ("no second factor is enabled for this application"). The client editor
marks such a method "No longer counts".

## The admin app

The admin app **always requires a second factor**, even when the server's **Required** is off, and
still asks you to "Confirm it's you" when your last factor is more than 5 minutes old. Its section on
**Settings › Sign-in**, "Admin app", shows:

| Switch | Built-in | What it does |
|---|---|---|
| **Required** | on, not editable | Shown on and locked. Only the operator can turn it off, by configuration (see below). |
| **Authenticator app**, **Passkey** | none on: the server's | Only these of the server's methods count for the admin app. |
| **Passkeys only with PIN or biometric** | off | A passkey counts for the admin app only with user verification. |
| **Refuse passkey alone** | off | A passkey-alone sign-in signs in again with the password before entering the admin app. |
| **Refuse code by mail** | off | Administrators without a factor must set one up; the mail code does not count here. |

A switch the server already enforces is shown on and disabled ("required by the server"); one the
server does not offer is shown off and disabled ("not offered by the server", "passkeys do not sign in
alone on this server"). The names in the API and the configuration are `admin_second_factor_methods`,
`admin_require_user_verification`, `admin_refuse_passkey_alone` and `admin_refuse_mail_fallback`.

**Required** is the configuration-only field `admin_require_second_factor` (built-in on). It cannot
be changed in the admin app or through the API (a write is refused with 409). It exists for one case:
every administrator lost their second factor. Then the operator sets
`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` and restarts; the section shows Required off with a
lock pill, and the admin app takes what the floor takes. See
[Changing the setting affects you at once](#changing-the-setting-affects-you-at-once).

## My profile follows the floor

My profile has no requirement of its own: it takes the server's setting. With **Required** on (the
built-in), `bob`, who holds no second factor, is asked to add one when signing in to My profile; with
it off, bob gets in on the password alone.

A session made before the floor was raised (for example while **Required** was off) no longer opens
My profile: My profile sends you to the sign-in, which asks your second factor or asks you to add
one. The session itself is kept, so applications it signed you in to keep working until they are
judged themselves.

My profile itself still adds no factor: adding is a link into the sign-in, and only methods that are
on are offered.

## How a sign-in is judged

Each sign-in records **what it proved**: `password`, `totp` (authenticator code), `recovery`
(recovery code), `passkey` (after the password), `passkey_uv` besides `passkey` when the passkey
answered with PIN or biometric, `passkey_alone`, or `mail` (the mailed code). Those kinds are stored
with the session and with every application sign-in made from it.

Nothing is decided once and kept: whenever an application signs someone in, exchanges a code,
refreshes its tokens or checks a token, and on every request of the admin app and of My profile, the
stored kinds are compared with the effective requirement **as it is now**: the server's switches and
the application's own, at that moment. A kind counts as second factor:

- `totp` and `recovery` while **Authenticator app** counts for that application;
- `passkey` while **Passkey** counts, and only together with `passkey_uv` where PIN or biometric is
  required;
- `mail` while the mail fallback is on and the application does not refuse it.

`passkey_alone` gets in exactly where a passkey alone is accepted. Switching a method off, or
tightening an application, makes factors stop counting at once; undoing it makes them count again.

### A worked example

The setting is the built-in: Required, Authenticator app and Passkey on, no mail fallback.

1. `alice` signs in to the wiki with a password and an authenticator code. The session and the
   wiki's sign-in store `password` and `totp`. alice also has a passkey.
2. An administrator sets the wiki's methods to **Passkey** only.
3. Half an hour later the wiki refreshes its tokens. `totp` no longer counts for the wiki, so the
   refresh is refused (`invalid_grant`) and the wiki sends alice to sign in. The sign-in is not
   deleted: had the administrator undone the change first, the refresh would have worked again. Other
   applications are unaffected: for them `totp` still counts.
4. The idp still knows alice's password from the session; it asks only for the passkey ("Confirm it's
   you", the **step-up**), says "Only a passkey is accepted here.", and takes alice back.

Had `alice` no passkey, step 4 would ask for the authenticator code anyway (a factor you hold is
never skipped) and then ask alice to **add a passkey** before taking them on.

### What users see

Suppose the setting is the built-in.

- `bob` has only a password. After it, the sign-in asks them to add an authenticator app or a passkey
  (with a code mailed to them first), then takes them on.
- `carol` signed in with a password while **Required** was off, and the setting has changed since.
  When they open an application, they are asked only for their second factor (the step-up), not for their
  password again. Their session keeps its original sign-in time, so an application asking for a recent
  sign-in (`max_age`) still gets a fresh password.
- `dave` signed in with a passkey and its PIN alone, with **Passkey alone** on. That meets every
  requirement that accepts a passkey alone; an application refusing it sends them to sign in again
  with their password. When an administrator switches Passkey alone off, their session ends.

A user who does not meet the requirement and signs in **adds a factor during that sign-in**, after
proving everything they already hold (see
[Signing in](/docs/users/signing-in/#adding-a-factor-while-signing-in)). Only methods that count for
the application are offered.

## What the application learns

An application can also ask for a second factor in one request, by sending `acr_values=mfa`. That
is a preference: a user who holds a second factor of the methods that count there is asked for it,
a user who holds none signs in without one. No other value is honoured. If nothing could satisfy it
(no method, no passkey alone, no mail fallback), it is ignored.

The ID token says what the sign-in was:

| Signed in with | `acr` | `amr` |
|---|---|---|
| Password alone, or a code mailed instead of a password ("Check your email") | `pwd` | `["pwd"]` |
| Password + authenticator code | `mfa` | `["pwd","otp","mfa"]` |
| Password + passkey | `mfa` | `["pwd","hwk","mfa"]` |
| Password + code by mail | `mfa` | `["pwd","mail"]` |
| Passkey with PIN, alone | `mfa` | `["hwk","mfa"]` |

`acr` is worked out **per application**, under that application's requirement when the token is
issued, refreshes included: `mfa` when the sign-in used a second factor that counts there, or a
passkey alone accepted there; otherwise `pwd`. So one sign-in with password and authenticator code
gives the wiki `acr` `mfa` and Harbor, which counts only passkeys, `acr` `pwd`. The mail code gives
`mfa` only where the mail fallback applies. UserInfo is not judged again.

> **Caveat:** Prefer the application's **Require** over `acr_values=mfa`: the parameter is only a
> preference, the request travels through the browser, and a user can remove it. An application relying on the
> parameter must check `acr` in the ID token itself. And where the mail fallback applies, `mfa` may
> rest on a mailbox; an application that needs a device factor refuses the mail code, or checks `amr`
> for `otp` or `hwk`. See [Applications](/docs/users/applications/#what-the-application-learns-about-a-user).

## Changing the setting affects you at once

While you edit Sign-in or Admin app, the editor says "Only a setting your own sign-in meets. Way
back: `IDP_SETTING_SECOND_FACTOR_METHODS`, `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS`.": saving a
change after which your own current admin session would no longer meet the admin app's requirement is
refused ("sign in with what that setting accepts first"). Examples: switching off Authenticator app
(on the server or for the admin app) while you signed in with your password and authenticator code;
switching on "Passkeys only with PIN or biometric" while your passkey was only touched; switching
Passkey alone off while you signed in with a passkey alone. Sign in with what the new setting accepts
first, then change it.

Other administrators may still not meet the new setting:

- those who hold a factor that counts are asked for it ("Confirm it's you");
- those without one are shown a page whose link runs the sign-in for their account and adds the
  factor, then brings them back.

Tell your administrators beforehand, and make sure they have set up a factor first. If everyone is
locked out anyway, the operator:

1. sets `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (and, where the methods are the problem,
   `IDP_SETTING_SECOND_FACTOR_METHODS` or `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` to methods the
   administrators hold), and restarts;
2. an administrator enters the admin app and repairs the setting;
3. the operator removes the variables again and restarts.

While a variable is set, its field shows locked in the editor. See
[Troubleshooting](/docs/admin/troubleshooting/).

## Sign-up

Self sign-up (allow sign-up, require approval, the sign-up folder) is on the same page and is
server-wide: one set of settings for every application. See [Self sign-up](/docs/users/self-sign-up/).

## Settings fixed by configuration

Your operator can fix every field of the server's setting and of the Admin app section in the idp's
configuration (for example `IDP_SETTING_SECOND_FACTOR_METHODS='[passkey]'`, or a settings file). Such a
field shows a lock pill, "Set by configuration", and cannot be changed in the admin app until the
operator removes it from the configuration; the value stored in the admin app then applies again.
Configured values are not recorded in the audit log. An application's own requirement is never set by
configuration: it is edited in the client editor only. See the
[deployment documentation](/docs/admin/configuration/#how-strongly-users-sign-in).

## Changes are recorded

Every change of the server's setting, the Admin app section or sign-up is recorded in the audit log
as "Sign-in policy changed", on the root folder, with each field's old and new value. A change of an
application's requirement is recorded with the client's other changes.

> **Caveat:** Counting only passkeys (on the server, for the admin app or for an application) is a
> hard stop for anyone who cannot hold a passkey. Before narrowing methods, check that people have
> registered what stays on: the editor counts who would need to add another factor, and the admin app
> shows "TOTP" and "Passkey" marks on users with second factors.
