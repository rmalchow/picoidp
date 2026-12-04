---
title: "Sign-in policy"
description: "Requiring two-step sign-in or passkeys, for all applications or per application, and how the default, overrides and locks interact."
order: 7
---

## What a sign-in policy is

A sign-in policy says how strongly a user must have signed in before an application gets them. There
is one **default** policy, edited on **Settings › Sign-in** (needs `write` on the root folder), and
each client can have its **own**, on the client's **Sign-in** tab (needs `write` on the client).

A policy has these fields:

| Field | Meaning |
|---|---|
| Require MFA | The user must have signed in with a second factor (authenticator app, passkey, or a recovery code). |
| Require passkey | The user must have used a passkey, either as the second step or on its own. Implies Require MFA. |
| Allow sign-up, Require approval, Sign-up folder | Self-registration; see [Self sign-up](/docs/users/self-sign-up/). |

Each field is **on**, **off**, or **unset**. An unset field on the default counts as off; an unset
field on a client follows the default.

## Default, override and lock

For each field, the default also says whether **clients may override** it. A client's effective value
is worked out like this:

```text
   does the default let clients override this field?
        │
        ├── no  ──▶ the default's value                  ("Locked by the default")
        │
        └── yes ──▶ does the client set its own value?
                        ├── yes ──▶ the client's value
                        └── no  ──▶ the default's value   (marked "default")
```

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
| My profile | **none**: any valid sign-in is enough |

My profile is deliberately exempt, so that a user who has no second factor can still sign in, open
Security and set one up.

### What users see

Suppose `crm` requires a passkey.

- `alice` has a passkey and an authenticator app. After her password, the second step offers only her
  passkey and says "CRM requires a passkey".
- `bob` has only an authenticator app. He completes the second step with it, and then crm's sign-in
  shows a page saying crm needs a passkey, linking to My profile › Security. Once he adds a passkey he
  can sign in.
- `carol` signed in to the wiki earlier with password and app code. When she opens crm, she is sent
  through sign-in again for the passkey; she does not lose her wiki sign-in.

Applications can also ask for a second factor themselves (`acr_values=mfa`), independently of the
policy.

### Policies apply to running sign-ins

The policy is checked not only at sign-in but every time an application exchanges a code or refreshes
its tokens. If you switch crm to "Require passkey", users who signed in to crm with password and app
code are refused at crm's next refresh and must sign in again with a passkey. Their sign-in is not
deleted: if you relax the policy again before it expires, it works again.

## Changing the default affects the admin app at once

Because the admin app follows the default, switching on **Require MFA** or **Require passkey** on the
default applies to every administrator, including you, at once. The app asks you to confirm this
before saving. After saving:

- administrators who have the factor are asked to sign in again with it;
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
