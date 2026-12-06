---
title: "Sign-in policy"
description: "The one sign-in setting for the whole server: which second factors count, whether a passkey signs in alone, and what applications can still ask for."
order: 7
---

## One setting for the whole server

How users must sign in is **one setting**, the same for every application, My profile and the admin
app. It is edited on **Settings › Sign-in** (needs `write` on the root folder). Clients have no
sign-in setting of their own.

The setting is two rows of switches:

| Row | Switch | Built-in | What it does |
|---|---|---|---|
| **First factor** | **Password** | always on | Cannot be switched off. |
| | **Passkey alone** | off | A passkey used with its PIN, fingerprint or face signs in on its own, without a password. |
| **Second factor** | **Authenticator app** | on | A six-digit code from an app (TOTP); recovery codes count with it. |
| | **Passkey** | on | Any passkey, after the password. |
| | **Code by mail** | off | A six-digit code mailed after the password, for users who hold no other factor. |

While **any** second factor is on, every sign-in needs one of them: there is no separate "required"
switch and no optional second factor. With all three off, a password alone gets in. To require a
passkey, switch on only **Passkey**.

### What gets in

Below the switches, a table shows what each way of signing in gets under the setting. With the
built-in setting:

| Signing in with | Gets in |
|---|---|
| Password | ✗ then adds a second factor |
| Password + authenticator code (or recovery code) | ✓ |
| Password + passkey | ✓ |
| Password + code by mail | — off |
| Passkey with PIN, alone | — off |

While you edit, a line says how many users would need to add another factor under the new setting
("3 users would need to add another factor"): enabled users who hold none of the methods you leave on.

### Passkey alone

- **Off**: the sign-in pages show no "Sign in with a passkey". Every passkey, with PIN or not, counts
  only after the password, as a second factor (while **Passkey** is on in the second row).
- **On**: a passkey used with PIN, fingerprint or face (user verification) signs in alone and counts
  as **both factors**: it gets in whatever the second row says. A passkey you only touch (a security
  key without a PIN) never signs in alone; it still works after the password.

Whether a passkey is a security key or synced to a cloud account (iCloud Keychain, Google Password
Manager) makes no difference.

Switching **Passkey alone** off ends every session and application sign-in made without a password:
those users sign in with their password next time.

### Code by mail

With **Code by mail** on, a user who holds **no** authenticator app and **no** passkey sees **Email
me a code instead** under "Add an authenticator app" and "Add a passkey" after the password. A
six-digit code goes to their address; typing it finishes the sign-in. It is never offered instead of
a factor the user holds. At most one code a minute and ten a day per user.

> **Caveat:** Code by mail is the weakest second factor: whoever reads the user's mailbox can also
> reset the password, and then has both. The editor says so under the switches. Use it where a second
> factor on a device is not realistic, not as the only protection for administrators.

## How a sign-in is judged

Each sign-in records **what it proved**: `password`, `totp` (authenticator code), `recovery`
(recovery code), `passkey` (after the password), `passkey_alone`, or `mail` (code by mail). Those
kinds are stored with the session and with every application sign-in made from it.

Nothing is decided once and kept: whenever an application signs someone in, exchanges a code,
refreshes its tokens or checks a token, and on every request of the admin app, the stored kinds are
compared with the switches **as they are now**. Switching a method off makes its factors stop counting
at once; switching it back on makes them count again.

### A worked example

The setting is the built-in: Authenticator app and Passkey on, Code by mail off.

1. `alice` signs in to the wiki with her password and her authenticator code. Her session and the
   wiki's sign-in store `password` and `totp`. She also has a passkey.
2. An administrator switches **Authenticator app** off, leaving only Passkey.
3. Half an hour later the wiki refreshes its tokens. `totp` no longer counts, so the refresh is
   refused (`invalid_grant`) and the wiki sends her to sign in. Her sign-in is not deleted: had the
   administrator switched the app back on first, the refresh would have worked again.
4. The idp still knows her password from the session; it asks only for her passkey ("Confirm it's
   you", the **step-up**), says "This server accepts only a passkey here.", and takes her back.

Had `alice` no passkey, step 4 would ask for her authenticator code anyway (a factor you hold is
never skipped) and then ask her to **add a passkey** before taking her on.

### What users see

Suppose the setting is the built-in.

- `bob` has only a password. After it, the sign-in asks him to add an authenticator app or a passkey
  (with a code mailed to him first), then takes him on.
- `carol` signed in with a password while every second factor was off, and the setting has changed
  since. When she opens an application, she is asked only for her second factor (the step-up), not
  for her password again. Her session keeps its original sign-in time, so an application asking for a
  recent sign-in (`max_age`) still gets a fresh password.
- `dave` signed in with a passkey and its PIN alone, with **Passkey alone** on. That meets any
  setting. When an administrator switches Passkey alone off, his session ends; he signs in with his
  password and then the passkey.

A user who does not meet the setting and signs in to an application or the admin app **adds an
enabled factor during that sign-in**, after proving everything they already hold (see
[Signing in](/docs/users/signing-in/#adding-a-factor-while-signing-in)). Only switched-on methods are
offered. **My profile** is not held to the setting: it opens with any session, and only removes;
adding there is a link into the sign-in, and it shows only the methods that are on.

Recovery codes count only while **Authenticator app** is on.

## What an application can still ask for

An application cannot be made stricter in the idp. It can only ask for **a second factor** by
sending `acr_values=mfa`. That matters only while every second factor is off: the user is then asked
for a factor they hold, or to add one, as if a second factor were required for that sign-in. No other
value is honoured. If every second factor **and** Passkey alone are off, there is nothing to ask for:
the application gets `error=access_denied` ("no second factor is enabled on this server") without the
user seeing anything.

The ID token says what the sign-in was:

| Signed in with | `acr` | `amr` |
|---|---|---|
| Password alone, or a code mailed instead of a password ("Check your email") | `pwd` | `["pwd"]` |
| Password + authenticator code | `mfa` | `["pwd","otp","mfa"]` |
| Password + passkey | `mfa` | `["pwd","hwk","mfa"]` |
| Password + code by mail | `mfa` | `["pwd","mail"]` |
| Passkey with PIN, alone | `mfa` | `["hwk","mfa"]` |

`acr` is `mfa` exactly when the sign-in used a second factor that counts **now**, or a passkey alone;
otherwise `pwd`. UserInfo is not judged again.

> **Caveat:** An application that needs a second factor must check `acr` in the ID token itself: the
> request travels through the browser, and a user can remove `acr_values=mfa` from it. And while Code
> by mail is on, `mfa` may rest on a mailbox; an application that needs a device factor checks `amr`
> for `otp` or `hwk`. See [Applications](/docs/users/applications/#what-the-application-learns-about-a-user).

What the one setting cannot express:

- different methods for different applications ("hr needs a passkey, the wiki a password");
- stricter rules for administrators than for other users ("admins need more than users").

An application stricter than the rest asks with `acr_values=mfa` and checks `acr` (or `amr`).

## Changing the setting affects you at once

The admin app follows the same setting. The editor says "Only a setting your own sign-in meets. Way
back: `IDP_SETTING_SECOND_FACTORS`.": saving second factors your own current sign-in would not meet is
refused ("sign in with what that setting accepts first"), for example switching off Authenticator app
while you signed in with your password and authenticator code. So is switching Passkey alone off while
you signed in with a passkey alone (that would end your own session). Sign in with what the new
setting accepts first, then change it.

Other administrators may still not meet the new setting:

- those who hold an enabled factor are asked for it ("Confirm it's you");
- those without one are shown a page whose link runs the sign-in for their account and adds the
  factor, then brings them back.

Tell your administrators beforehand, and make sure they have set up a factor first. If everyone is
locked out anyway, the operator sets `IDP_SETTING_SECOND_FACTORS` to methods the administrators hold
(or `none`) and restarts; while it is set, the setting shows locked in the editor. Removing it and
restarting lets the stored value apply again.

## Sign-up

Self sign-up (allow sign-up, require approval, the sign-up folder) is on the same page and is
server-wide too: one set of settings for every application. See
[Self sign-up](/docs/users/self-sign-up/).

## Settings fixed by configuration

Your operator can fix the second factors, Passkey alone and the sign-up settings in the idp's
configuration (for example `IDP_SETTING_SECOND_FACTORS=passkey`, or a settings file). Such a setting
shows a lock pill naming where it is set, and cannot be changed in the admin app until the operator
removes it from the configuration; the value stored in the admin app then applies again. Configured
values are not recorded in the audit log. See the
[deployment documentation](/docs/admin/configuration/#how-strongly-users-sign-in).

## Changes are recorded

Every change of the sign-in or sign-up settings is recorded in the audit log as "Sign-in policy
changed", on the root folder, with each field's old and new value.

> **Caveat:** Requiring a passkey (only **Passkey** on) is a hard stop for anyone who cannot hold a
> passkey. Before switching methods off, check that people have registered what stays on: the editor
> counts who would need to add another factor, and the admin app shows "TOTP" and "Passkey" marks on
> users with second factors.
