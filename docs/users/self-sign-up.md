---
title: "Self sign-up and approval"
description: "Letting people create their own accounts: the flow, the sign-up folder, approval, and what new users can reach."
order: 8
---

## Overview

Self sign-up lets people create their own account from the sign-in page, instead of waiting for an
administrator. It is **off** unless you switch it on. It is configured with three server-wide
settings on **Settings › Sign-in**, beside the [sign-in setting](/docs/users/sign-in-policy/); they
are the same for every application:

| Field | Meaning |
|---|---|
| Allow sign-up | Whether the sign-in page offers "Create account". |
| Sign-up folder | The folder new accounts are created in. Required: without an existing folder, sign-up stays closed. |
| Require approval | Whether a new account must be approved by an administrator before it can sign in. |

Sign-up is **open** exactly when **Allow sign-up** is on and the **sign-up folder** exists. Then
every sign-in page offers it, whichever application sent the user (or none). There are no
per-client sign-up settings: an application that should not take strangers simply does not list the
sign-up folder under Who may sign in (see [What a new user can reach](#what-a-new-user-can-reach)).

Setting a sign-up folder needs `create` on that folder, besides `write` on the root folder.

## The flow, step by step

![The sign-up flow: /login, "Create account", the /signup form, the "Check your email" page; the email link (valid 24 hours) opens /signup/verify, where the user confirms the account. Without approval the account is created, the user chooses a password, adds what the sign-in setting requires and is sent back to the application; with approval the account is created and awaits approval, approvers are emailed, and once an administrator approves the user is emailed "you may sign in"](./self-sign-up-flow.svg)

1. **The form** asks for a username, an email address and an optional display name (defaults to the
   username). No password: that comes after the link (step 4). The usual rules apply: unique
   username, valid email.
2. **Nothing is stored yet.** The idp emails a link to the address and shows a page saying so. It says
   the same thing whether or not the address already belongs to someone, so the form cannot be used to
   find out who has an account. The email contains nothing the visitor typed except inside the link.
3. **The link** is valid for **24 hours**. Opening it shows the account as a card (nina,
   nina@example.org) with a **Create account** button. Merely opening the link creates nothing
   (mail scanners that follow links do no harm). The link is as good as the mailbox it went to: whoever
   reads that mailbox can use it, as with a "Forgot your password?" code.
4. **Confirming creates the account**, enabled, in the sign-up folder that applies **at that moment**,
   with its email address **verified** (the link proved it): the user is never asked to confirm it
   again at sign-in, and applications see `email_verified: true`.
   - Without approval: the sign-in continues for the new account: **Choose a password** ("At least 8
     characters. Not your name or email."), then whatever the [sign-in setting](/docs/users/sign-in-policy/)
     requires (with the built-in second factors: **Set up two-step sign-in**, an authenticator app or a
     passkey, and the recovery codes), then the user is signed in and sent back to the application.
     No further code is mailed: the link already proved the address. If the user stops halfway,
     the account exists without a password; the next sign-in mails a code and asks for one.
   - With approval: the page says the account awaits approval; no session is created, and no
     password yet.

If something changed in between, the confirmation says so: the username was taken meanwhile (the form
comes back to choose another), the account was already created ("account exists, sign in"), or sign-up
was switched off ("sign-up is not offered").

## Approval

A user awaiting approval is **not active** and has no password yet: the sign-in page gets nowhere
(no code is mailed to an inactive account). Once approved, the user is mailed that they may sign in;
their first sign-in mails a code to their (verified) address, then asks them to choose a password and
add what the sign-in setting requires.

**Who is asked.** When an account is created awaiting approval, every active user holding `write` on
the new user is emailed its name, email, folder and a link to it in the admin app. In practice: the
people with a **recursive** `write` (or `admin`) on the sign-up folder or a folder above it, such as
members of `admins`. Each approver receives at most one such email per hour, counting the emails about
group requests too; further sign-ups within the hour do not trigger more mail, so check Pending
approvals. If nobody holds `write`, the idp logs a warning
and nobody is told.

**Approving.** In the admin app, open **Pending approvals** (`/admin/approvals`) and choose **Approve**,
or open Users with the filter **Awaiting approval** (`/admin/users?awaiting=1`), open the user and choose
**Approve…** in the header of the User section (needs `write`). The user is emailed that they may sign in. If you had disabled the user, approving
does not send that email; enable them too when you are ready.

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

The Sign-up section helps: it names the clients that admit users of the sign-up folder ("Users who
sign up can sign in to: …"), and warns when sign-up is on but the folder is missing or deleted.

Example with the folder layout `/people/signups` as the sign-up folder:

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

If the sign-up folder is deleted, sign-up closes, and the Sign-up section shows the folder as deleted
and warns that nobody can sign up. It does **not** fall back to another folder. Pick a new folder to
reopen it.

## Abuse limits

- Sign-up requests are throttled per email address and per network address, like sign-in.
- The idp sends at most 30 sign-up emails per minute in total; beyond that, requests are answered as
  usual but no email goes out.
