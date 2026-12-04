---
title: "Self sign-up and approval"
description: "Letting people create their own accounts: the flow, the sign-up folder, approval, and what new users can reach."
order: 8
---

## Overview

Self sign-up lets people create their own account from the sign-in page, instead of waiting for an
administrator. It is **off** unless you switch it on. It is configured with three fields of the
[sign-in policy](/docs/users/sign-in-policy/), on the default (Settings › Sign-in) or per client
(the client's Sign-in tab):

| Field | Meaning |
|---|---|
| Allow sign-up | Whether the sign-in page offers "No account? Create one". |
| Sign-up folder | The folder new accounts are created in. Required: without an existing folder, sign-up stays closed. |
| Require approval | Whether a new account must be approved by an administrator before it can sign in. |

Like the other policy fields, each can be set on the default, overridden by a client if the default
allows it, or locked by the default.

Sign-up is **open** for a page exactly when the effective **Allow sign-up** is on and the effective
**sign-up folder** exists.

## Which settings apply

The sign-in page knows which application sent the user (from the return address). If it is a
client, that client's effective settings apply; otherwise (someone signing in to My profile, or to
the admin app) the default's.

Example: the default lets clients override all sign-up fields and leaves sign-up off. The client
`crm` sets Allow sign-up on and its own folder `crm-signups`.

| User arrives from | Sign-up offered? | Account created in |
|---|---|---|
| crm | yes | `crm-signups` |
| the wiki (no own setting) | no | — |
| My profile | no | — |

Setting a sign-up folder needs `create` on that folder, besides `write` on the policy's object.

## The flow, step by step

```text
  /login ── "Create one" ──▶ /signup form ──▶ "Check your email" page
                                                    │
                                    email with a link, valid 24 hours
                                                    ▼
                                    /signup/verify: confirm with your password
                                                    │
                      ┌─────────────────────────────┴───────────────────────────┐
              approval not required                                    approval required
                      │                                                         │
       account created, signed in,                         account created, "awaits approval";
       back to the application                             approvers emailed
                                                                                 │
                                                            an administrator approves
                                                                                 │
                                                            user emailed: "you may sign in"
```

1. **The form** asks for a username, an email address, an optional display name (defaults to the
   username) and the password twice. The usual rules apply: unique username, valid email, password
   of at least 6 characters.
2. **Nothing is stored yet.** The idp emails a link to the address and shows a page saying so. It says
   the same thing whether or not the address already belongs to someone, so the form cannot be used to
   find out who has an account. The email contains nothing the visitor typed except inside the link.
3. **The link** is valid for **24 hours**. Opening it shows a confirmation form that asks for the
   password chosen in step 1. Merely opening the link creates nothing (mail scanners that follow links
   do no harm), and someone who intercepts the link cannot use it without the password.
4. **Confirming creates the account**, enabled, in the sign-up folder that applies **at that moment**.
   - Without approval: the user is signed in and sent back to the application.
   - With approval: the page says the account awaits approval; no session is created.

If something changed in between, the confirmation says so: the username was taken meanwhile (the form
comes back to choose another), the account was already created ("account exists, sign in"), or sign-up
was switched off ("sign-up is not offered").

## Approval

A user awaiting approval is **not active**: signing in with the correct password shows "your account
awaits approval" instead of signing in. A wrong password gets the usual failure.

**Who is asked.** When an account is created awaiting approval, every active user holding `write` on
the new user is emailed its name, email, folder and a link to it in the admin app. In practice: the
people with a **recursive** `write` (or `admin`) on the sign-up folder or a folder above it, such as
members of `admins`. Each approver receives at most one such email per hour; further sign-ups within
the hour do not trigger more mail, so check the list. If nobody holds `write`, the idp logs a warning
and nobody is told.

**Approving.** In the admin app, open Users and choose the filter **Awaiting approval**
(`/admin/users?awaiting=1`), open the user and choose **Approve…** (needs `write`). The user is emailed
that they may sign in. If you had disabled the user, approving does not send that email; enable them
too when you are ready.

**Rejecting** is deleting the user.

> **Caveat:** Deleting a rejected user frees the username and email: the same person can sign up again
> at once with a new request (the old link stays dead). To keep someone out, **disable** the account
> instead of deleting it: a disabled account keeps the username and email taken, cannot sign in, and
> does not show up in the default Users list.

## What a new user can reach

Sign-up adds **no** group memberships and **no** access entries. The new user has exactly what any
user sitting in the sign-up folder would have:

- **Applications** that list the sign-up folder, or a folder above it, under Who may sign in (and,
  therefore, every client that lists the root folder).
- **Access entries** whose principal is the sign-up folder or a folder above it, the root folder
  included.

The Sign-in sections help: they name the clients that admit users of the effective sign-up folder,
warn on a client whose own list does not admit them ("users who sign up cannot sign in to …"), and
warn when sign-up is on but the folder is missing or deleted.

Example with the folder layout `/people/signups` as the default's sign-up folder:

| Client's Who may sign in | Does a new sign-up get in? |
|---|---|
| folder `/people` | yes, `/people/signups` is below it |
| folder `/staff`, group `wiki-editors` | no, until someone adds them to `wiki-editors` or moves them |
| root folder | yes |

To give a newcomer more, an administrator adds them to groups or moves them to another folder after
approval.

> **Caveat:** Put the sign-up folder where nothing generous applies. A folder like `/staff/signups`
> would let anyone on the internet who signs up reach every application that admits `staff`, and
> receive every access entry granted to the folder `staff`. Use a top-level folder such as `/signups`.

## Deleted or missing sign-up folder

If the sign-up folder is deleted, sign-up closes for every scope that uses it, and the Sign-in section
shows the folder as deleted and warns that nobody can sign up. It does **not** fall back to the
default's folder or anyone else's. Pick a new folder to reopen it.

## Abuse limits

- Sign-up requests are throttled per email address and per network address, like sign-in.
- The idp sends at most 30 sign-up emails per minute in total; beyond that, requests are answered as
  usual but no email goes out.
- The confirmation's password check is throttled per link.
