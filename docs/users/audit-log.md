---
title: "Audit log"
description: "What the audit log records, sign-ins included, who can see which part of it, and how to filter and read it."
order: 10
---

## What is recorded

Every change to the directory is recorded, in the same step as the change itself: a change that fails
leaves no record, and a change that cannot be recorded does not happen. Each event has the time, the
**actor** (who did it), the **action**, the **target** (the object it concerns) and a **detail** with
the specifics, usually each changed field's old and new value. An address change by an administrator
lists `email_verified true → false` among its changes when the old address was verified.

| Area | Actions (as shown in the app) |
|---|---|
| Folders, users, groups, clients | created, changed, moved, deleted |
| Memberships | added, changed (renewed), removed, expired |
| Access | granted, revoked (with principal, permission, target, recursion) |
| Clients | who may sign in changed, secret rotated |
| Users | approved; email verified (with how: sign-up, reset, code or link; the address was proven to receive mail, nothing more); picture set or removed; password set (with how: reset, change, sign-up, …); password reset requested; authenticator app added or removed; passkey added, renamed or removed; recovery codes issued |
| Settings | sign-in policy changed, theme changed |
| Directory | set up (the first start) |
| Sign-ins | succeeded, failed, refused (too many attempts); password reset requested from the sign-in page |

Changes made by the idp itself, such as a membership expiring overnight or the first administrator
being created, name **the system** as actor. Changes users make to themselves in My profile name the
user. A self-registered account names the new user as actor of its own creation.

**Never recorded:** passwords, secrets, codes, tokens, links, keys, image data. A secret rotation
records that it happened, not the secret.

### Sign-ins

Besides changes, the log records how people get in:

| Action | When | Target | Actor | Detail |
|---|---|---|---|---|
| Sign-in succeeded | a session was created, by any method | the user | the user | the methods used, e.g. `pwd otp mfa` |
| Sign-in failed | a wrong password, passkey, second factor or email code | the user the attempt names, or none | anonymous | the step; for a password the reason (unknown name, wrong password, account disabled or expired, awaiting approval); for a second factor the factor |
| Sign-in refused (too many attempts) | the first refusal after a run of failures; later refusals in the same delay are only counted | the user the attempt names, or none | anonymous (the user, for a password change) | the step, `by` (whether the account name or the client address is cooling down) and `retry_after` in seconds |
| Password reset requested | "Forgot password" was submitted | the user the name resolves to, or none | anonymous | `via: forgot` (an administrator's request has the username instead) |

- **Anonymous** is the actor of an attempt by someone not signed in. A failed attempt "on alice" is not
  alice acting, so she is the target, not the actor. Anonymous is shown without a chip and is never
  confused with a user named `anonymous`.
- **No target:** when the entered name matches nobody, the event has no target (shown as "—") and
  the entered text is not stored: people type passwords into the name field.
- **A failure's target is a claim, not proof.** Anyone can type `alice` into the name field. A burst
  of failures targeting alice means "attempts naming alice failed", not that alice herself, or her
  credentials, were involved.
- **Client address:** events recorded while serving a request carry the client's address, in the form
  the operator chose (in full, shortened to a /24 or /48 network, or not at all). Only administrators
  holding `admin` on the root folder, recursively, see it, as the line **Client address** of the
  detail.
- Input refused before it is checked at all (an empty code, an expired sign-in page) records nothing.

> **Caveat:** Sign-outs and token refreshes are not in the log. Settings fixed by the operator's
> configuration are not recorded either.

## Who sees what

| Where | Shows | Needs |
|---|---|---|
| **Administration › Audit log** (`/admin/audit`) | every event in the directory | `admin` on the root folder, recursively |
| An object's **Audit** tab | events targeting the object or related to it | `read` on the object |

On an object's tab, each event is shown only if you hold `read` on the event's target, or `acl` for an
access event. A membership event appears on both the group and the user. If you can read `alice` but
not the folder `finance`, the event "alice granted `read` on `finance`" does not appear for you.

## Reading the log

Events are listed newest first, one row each: time, actor, action, target (left out on an object's
own tab). Actions are named in words ("Membership added", "Access granted") and marked as adding,
removing or changing.

Open a row to see its detail below it, one line per field: old and new values as a change
(`enabled true → false`), referenced objects as links, ids shortened.

The actor and target keep their names after they are deleted: a deleted target is shown with the
name the event recorded, marked **deleted**, and is not a link.

## Filtering

Both views offer a time range:

| Choice | Effect |
|---|---|
| Any time | no limit |
| Last 24 hours, Last week, Last month | reaching back from now; fills From and To and greys them out |
| Custom | From and To are whole days in your local time |

There is no filter by actor or action. To see what one person did to one object, open that object's
Audit tab; to follow one person across the directory, use the whole log and its time range.

## Retention

The idp does not prune the audit log; events are kept as long as the database keeps them, sign-in
events included. The hourly sign-in statistics behind the Overview's card are a separate, smaller
record, kept 13 months.
