---
title: "Audit log"
description: "What the audit log records, who can see which part of it, and how to filter and read it."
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

Changes made by the idp itself, such as a membership expiring overnight or the first administrator
being created, name **the system** as actor. Changes users make to themselves in My profile name the
user. A self-registered account names the new user as actor of its own creation.

**Never recorded:** passwords, secrets, codes, tokens, keys, image data. A secret rotation records that
it happened, not the secret.

> **Caveat:** The audit log records **changes**, not activity. Sign-ins, failed sign-ins, sign-outs
> and token refreshes are not in it. Settings fixed by the operator's configuration are not recorded
> either.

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

The idp does not prune the audit log; events are kept as long as the database keeps them.
