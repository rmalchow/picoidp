---
title: "Sign-in policy"
description: "Requiring two-step sign-in or passkeys, for all applications or per application, and how the default, overrides and locks interact."
order: 7
---

## What a sign-in policy is

A sign-in policy says how strongly a user must have signed in before an application gets them. There
is one **default** policy, edited on **Settings** (needs `write` on the root folder), and each
client can have its **own**, on the client's **Sign-in** tab (needs `write` on the client). Both pages
show it in two sections, **Sign-in strength** and **Sign-up**, each with its own Edit, Save and
Cancel.

A policy has these fields:

In the admin app, Require MFA and Require passkey are one row, **Required sign-in**: Password
(neither), TOTP (Require MFA), Passkey (Require passkey, which implies Require MFA); "Clients may
override" on that row covers both fields. TOTP is met by more than an authenticator app's code: a
passkey used as second factor or a recovery code after the password, or a passkey with PIN or
biometrics signing in alone, satisfies it too.

| Field | Meaning |
|---|---|
| Require MFA | The user must have signed in with a second factor (authenticator app, passkey, or a recovery code). |
| Require passkey | The user must have used a passkey, either as the second step or on its own. Implies Require MFA. |
| Which passkeys count | For each of four kinds of passkey (security key or synced passkey, each with or without PIN or biometrics): **Sign-in** (signs in alone, and serves as second factor), **Second factor** (only after the password), or **Not accepted**. See below. |
| Allow sign-up, Require approval, Sign-up folder | Self-registration; see [Self sign-up](/docs/users/self-sign-up/). |

Each field is **on**, **off**, or **unset**. An unset field on the default counts as off; an unset
field on a client follows the default. The passkey kinds are the exception: unset on the default, they
take the built-ins (with PIN or biometrics: Sign-in; without: Second factor).

### Which passkeys count

A passkey is a **security key** when the authenticator says its passkey cannot be copied (a YubiKey,
say), and **synced** when it is kept in a password manager or cloud account (iCloud Keychain, Google
Password Manager). The idp takes the authenticator's word for it; it does not check the device. Each
use of a passkey also either carries **user verification** (PIN, fingerprint, face) or not.

Example: the default keeps the built-ins, and `hr` sets "Synced passkey, PIN or biometrics" to
Second factor. Then a phone passkey with fingerprint signs in alone to every application except hr;
for hr, it counts only after the password. A PIN or biometrics never makes a passkey count for less
than the same kind without, whatever the table says.

The table in force when the passkey is used decides: the client's for signing in to it, the
default's for anything else, including My profile.

A passkey used alone **without** PIN or biometrics is one factor, even where its kind is Sign-in. Where
Require MFA (or Require passkey) applies, or the application asks for two-step sign-in itself
(`acr_values=mfa`), signing in with a passkey therefore asks for its PIN or biometric, and a passkey
that cannot give one (a security key without a PIN) can only be used after the password there. My
profile is not affected: a kind without PIN or biometrics at Sign-in still signs in to it alone. The
policy panel warns about this under "Which passkeys count" whenever such a kind is at Sign-in while
two-step sign-in is required (for a client, by the values that apply to it).

## Default, override and lock

For each field, the default also says whether **clients may override** it. A client's effective value
is worked out like this:

![Which value applies: if the default does not let clients override the field, the default's value ("Locked by the default"); if it does, the client's value when the client sets one, otherwise the default's value (marked "default")](./sign-in-policy-resolution.svg)

Worked examples with the default "Require MFA: off, clients may override":

| Client | Own value | Effective |
|---|---|---|
| `crm` | on | **on**: crm demands a second factor, other clients do not |
| `wiki` | (unset) | off, following the default |

Now the default is changed to "Require MFA: on" and **no longer overridable**:

| Client | Own value | Effective |
|---|---|---|
| `crm` | on | on |
| `wiki` | off (set earlier) | **on**: locked by the default. wiki's own "off" is kept but has no effect; the Sign-in tab shows it as such and offers **Clear**. |

If the default later lets clients override again, wiki's kept "off" applies once more. Clearing it
in between avoids that surprise.

A client can loosen as well as tighten: with "Require MFA: on, clients may override" on the default,
a client may set its own "off". Lock the field if that should not be possible.

## What the policy applies to

| Where | Which policy |
|---|---|
| Signing in to an application | that client's effective policy |
| The admin app | the **default** policy, always; client overrides are ignored |
| My profile | **none** of Require MFA and Require passkey; the default's passkey table |

My profile is deliberately exempt from the requirements, so that a user who has no second factor can
still sign in, open Security and set one up. Its sign-in must still count under the default's passkey
table: a passkey only a client's looser table lets sign in alone does not open My profile.

### What users see

Suppose `crm` requires a passkey.

- `alice` has a passkey and an authenticator app. After her password, the second step offers only her
  passkey and says "CRM requires a passkey".
- `bob` has only an authenticator app. He completes the second step with it, and then crm's sign-in
  shows a page saying crm needs a passkey, linking to My profile › Security. Once he adds a passkey he
  can sign in.
- `carol` signed in to the wiki earlier with password and app code. When she opens crm, she is asked
  only for the passkey ("Confirm it's you", the **step-up**), not for her password again. Her session
  keeps its original sign-in time, so an application asking for a recent sign-in (`max_age`) still
  gets a fresh password, and she does not lose her wiki sign-in.
- `dave` signed in with a passkey alone. Where the application wants more than that passkey gives,
  he is sent to the sign-in page: a session without the password cannot be topped up.

Applications can also ask for a second factor themselves (`acr_values=mfa`), independently of the
policy.

### Policies apply to running sign-ins

The policy is checked not only at sign-in but every time an application exchanges a code or refreshes
its tokens. If you switch crm to "Require passkey", users who signed in to crm with password and app
code are refused at crm's next refresh and must sign in again with a passkey. Likewise, lowering a
passkey kind refuses the sign-ins made with that kind at the next refresh. Their sign-in is not
deleted: if you relax the policy again before it expires, it works again. Sign-ins made before the
passkey table existed are judged by how they were made (password, second factor, passkey) only.

## Changing the default affects the admin app at once

Because the admin app follows the default, switching on **Require MFA** or **Require passkey** on the
default, or lowering a passkey kind, applies to every administrator, including you, at once. The app asks you to confirm this
before saving. After saving:

- administrators who have the factor are asked for it ("Confirm it's you");
- administrators without it are shown a page linking to My profile › Security; they can enrol there
  (My profile does not require it) and come back.

Nobody is locked out for good, but expect a round of "why must I sign in again?". Tell your
administrators beforehand, and make sure they have set up a factor first.

## Settings fixed by configuration

Your operator can fix any policy field in the idp's configuration (for example
`IDP_SETTING_REQUIRE_MFA=true`, or a settings file). Such a field shows its value with a lock, names
where it is set, and cannot be changed in the admin app until the operator removes it from the
configuration; the value stored in the admin app then applies again. Configured values are not
recorded in the audit log. See the [deployment documentation](/docs/admin/).

## Changes are recorded

Every change of a policy is recorded in the audit log as "Sign-in policy changed", on the client for
a client's policy and on the root folder for the default, with each field's old and new value.

> **Caveat:** "Require passkey" without a passkey at hand is a hard stop for that application. Before
> requiring passkeys for an application, check that the people who use it have registered one; the
> admin app shows a "2FA" mark on users with any second factor, but does not say which kind.
