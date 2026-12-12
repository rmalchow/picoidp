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
| Consent | granted (`consent.grant`: the user's Allow added something; detail: the `scope` allowed after and the scopes `added`), revoked (`consent.revoke`: **Revoke** in My profile; detail: the `scope` withdrawn). Both name the user as actor and target and the application as related object, so they show on the user's and on the client's **Audit** tab. An Allow that adds nothing records nothing, and a consent that ends because its user or client is deleted records nothing of its own |
| Device sign-ins | approved (`device.approve`: the user's **Allow** on a device confirmation; detail: the `scope` granted). Names the user as actor and target and the application as related object, with the address of the browser that confirmed. A Deny or a wrong code records nothing |
| Users | approved; email verified (with how: sign-up or a mailed code; the address was proven to receive mail, nothing more); picture set or removed; password set (with how: a mailed code, change, sign-up, …); sign-in mail sent by an administrator ("Send sign-in"); password removed by an administrator; password reset requested; authenticator app added or removed; passkey added, renamed or removed; recovery codes issued |
| Settings | sign-in policy changed, theme changed |
| Directory | set up (the first start) |
| Sign-ins | succeeded, failed, refused (too many attempts); sign-in code mailed; password reset requested from the sign-in page |

Changes made by the idp itself, such as a membership expiring overnight or the first administrator
being created, name **the system** as actor. Changes users make to themselves in My profile name the
user. A self-registered account names the new user as actor of its own creation.

**Never recorded:** passwords, secrets, codes, tokens, links, keys, image data. A secret rotation
records that it happened, not the secret.

### Sign-ins

Besides changes, the log records how people get in:

| Action | When | Target | Actor | Detail |
|---|---|---|---|---|
| Sign-in succeeded | a session was created or signed in again, by any method, also "Confirm it's you" | the user | the user | how, in words: the factors (e.g. "Password + Authenticator code", "Passkey with PIN", "Password + Code by mail"), the methods (older events have only these, read the same way) and, for a passkey, "Passkey with PIN" or "Passkey, touch only"; `app`, the application signed in to: `profile` (My profile), `admin` (the admin app) or the application's client id. One sign-in per application, so a user who opens three applications records three |
| Sign-in failed | a wrong password, passkey, second factor or mailed code | the user the attempt names, or none | anonymous | the step; for a password the reason (unknown name, wrong password, account disabled or expired, awaiting approval); for a second factor the factor |
| Sign-in refused (too many attempts) | the first refusal after a run of failures; later refusals in the same delay are only counted | the user the attempt names, or none | anonymous | the step, `by` (whether the account name or the client address is cooling down) and `retry_after` in seconds |
| Sign-in code sent | a code was mailed (never the code itself) | the user | anonymous for a sign-in code; the user for a confirm code (after their password) | `purpose`: `sign-in` (asked by typing the name, or by "Forgot your password?") or `confirm` (email verification) |
| Password reset requested | "Forgot your password?" was submitted | the user the name resolves to, or none | anonymous | `via: forgot` |
| Remembered sign-in created | a sign-in with **Remember me** ticked | the user | the user | `app`, the application signed in to; `replaced: true` when the browser remembered someone (else) before |
| Remembered sign-in resumed | a remembered browser was let into an application without a password | the user | the user | `app`. A resume is **not** a "Sign-in succeeded": the sign-in it continues was recorded when it was made |
| Remembered sign-in forgotten | × on the sign-in page (`via: page`), Forget in My profile (`via: profile`), or a browser that could not prove it holds the key (`via: signature`: the remembered cookie was copied, or the browser lost its key) | the user | the user; anonymous for `via: signature` | `via` |
| Remembered sign-in mismatch | a remembered browser proved it holds the key, but the computer looked different (`check: device`), it came from none of the user's known networks (`network`), or both (`both`); the remembered sign-in ended and the user was mailed | the user | anonymous | `check`. Never the computer's properties, their hashes or the address |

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
| An object's **Audit** tab | events targeting the object or related to it | `admin` on the object |

The history of an object is for its administrators: only `admin` shows it. `read`, `write`,
`members`, `create`, `delete`, `credentials` and `acl` do not, and neither does being a member of a
group (members read their group, not its history). On an object's tab, each event is shown only if
you also hold `admin` on the event's target, access events included. A membership event appears on
both the group and the user. If you administer `alice` but not the folder `finance`, the event "alice
granted `read` on `finance`" does not appear for you.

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
