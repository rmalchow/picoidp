---
title: "Concepts"
description: "The directory: folders, users, groups and clients, and how they relate to each other."
order: 2
---

## The directory at a glance

Everything the idp knows lives in one **directory**. The directory is a tree of **folders**; every
other object (a user, a group, a client) sits in exactly one folder.

| Kind | What it is | Lives in | Unique by |
|---|---|---|---|
| Folder | A node of the tree; holds other folders, users, groups and clients | its parent folder | name among its siblings |
| User | A person who signs in | a folder | username, and email address, across the whole directory |
| Group | A named set of users | a folder | name, across the whole directory |
| Client | An application that signs people in through the idp | a folder | client id, across the whole directory |

All comparisons of names are case-insensitive: you cannot have both `alice` and `Alice`, nor a group
`admins` in one folder and `Admins` in another.

## A worked example

The examples throughout this documentation use one directory, the one the development stack seeds.
It looks like this:

```text
/ (root folder)
├── admins                      group   (created at first start; holds admin on everything)
├── wiki                        client  "Company Wiki"
├── crm                         client  "CRM"
├── staff/                      folder
│   ├── oncall                  group   "On-call rotation"
│   ├── wiki-editors            group   "May edit the wiki"
│   ├── engineering/            folder
│   │   ├── alice, bob, frank, grace, heidi, ivan, judy, mallory    users
│   │   ├── engineering         group   "Everyone in engineering"
│   │   └── eng-admins          group   "Engineering administrators"
│   ├── sales/                  folder
│   │   ├── carol, dave, erin, niaj, olivia                          users
│   │   └── sales               group
│   ├── support/   (peggy, rupert, sybil, trent; group support)
│   ├── hr/        (uma, victor; group hr)
│   └── finance/   (walter, xena; group finance)
├── contractors/                folder
│   └── yusuf (expires 2027-03-31), zoe (expires 2027-06-30), quentin   users
└── signups/                    folder  (where self-registered users land)
```

Paths are written with slashes from the root: `staff/engineering` is the folder `engineering` inside
`staff`. The admin app shows the same location as a breadcrumb, `Directory › staff › engineering`.

## Folders

Folders give the directory its shape, and they are the main tool for **delegation**: an access entry
on `staff/engineering` that is marked recursive ("and below") covers everything in that folder and in
every folder below it.

- There is exactly one **root folder**. It cannot be renamed, moved or deleted.
- The tree is at most 16 levels deep, the root included.
- Folder names cannot contain `/`.
- A folder can only be deleted when it is empty: no folders, users, groups or clients left in it.
- Moving a folder takes everything below it along, and the access entries on it and below it move
  with it.

A folder is also a **principal**: you can grant a permission *to* a folder, or let a folder's users
sign in to a client. A folder as principal stands for the users below it; the exact rules differ
slightly between the two uses, see [Permissions](/docs/users/permissions/#principals) and
[Applications](/docs/users/applications/#who-may-sign-in).

## Users

A user has:

| Field | Notes |
|---|---|
| Username | Unique, case-insensitive. No `@` and no spaces. |
| Email | Unique, case-insensitive. A bare address (`alice@acmealias.org`, not `Alice <alice@…>`). |
| Display name, given name, family name | Free text; the user can change these themselves. |
| Enabled | An administrator switches this off to block the user. |
| Expires | Optional date; from the end of that day (UTC) the user can no longer sign in. |
| Approved | Set when the account is approved. Accounts created by an administrator are approved at once; self-registered accounts may wait for approval. |
| Picture (avatar) | Optional, set by the user in My profile. |
| Password, second factors | Never visible to administrators. |

A user is **active** only while all three hold: enabled, approved, and not past the expiry date.
Only active users can sign in, and the moment a user stops being active, every session and every
application sign-in of that user ends. Re-enabling the user does not bring those sessions back; the
user simply signs in again.

The admin app shows a user's state as one of: **Active**, **Disabled**, **Awaiting approval**, or
**Expired** with its date. An active user with an expiry date shows that date.

When signing in, a name that contains `@` is looked up as an email address, anything else as a
username. `Alice@Example.org` finds the user whose email is `alice@example.org`.

## Groups

A group is a flat list of users. It has a name (unique in the whole directory) and a description.

- **Members are users only.** A group cannot be a member of another group, and neither can a folder.
- **A membership can expire.** When you add `zoe` to `wiki-editors` until 2027-02-28 with the note
  "wiki migration contract", she stops being a member at the end of 2027-02-28 (UTC). Everything
  that checks membership ignores an expired membership from that moment; a daily job then deletes it
  and records that in the audit log.
- **Adding someone who is already a member renews the membership**: the new expiry and note replace
  the old ones. Adding `alice` again without an expiry makes her membership permanent.
- A group **sits in a folder**, which matters for two things: who can administer the group (access
  entries on that folder), and, subtly, which folder-wide grants its members receive (see
  [Permissions](/docs/users/permissions/#principals)).

Groups are used in three places:

1. As a **principal of an access entry**: "the group `eng-admins` may write in `staff/engineering`".
2. As a **principal of a client**: "members of `wiki-editors` may sign in to the wiki".
3. In the **`groups` claim** that a client can receive, listing the user's groups (only those the
   client lists as principals).

## Clients

A client is an application registered with the idp: the wiki, the CRM, a command-line tool, a
backup job. Each has a **client id** (`wiki`, `crm`, `backup-job`: lowercase letters, digits, `.`,
`_` and `-`), a display name, protocol settings, and a list of **who may sign in**. A new client
admits nobody until you add someone.

Clients are directory objects like any other: they sit in a folder, access entries apply to them,
and they appear in search and in the audit log. A client is never a principal: you cannot grant a
client a permission, add it to a group, or let a client "sign in to" another client.

Everything about clients is on [Applications](/docs/users/applications/).

## How the pieces relate

```text
             member of                    may sign in to
   User ─────────────────▶ Group ─────────────────────────▶ Client
    │                        │                                 ▲
    │ sits in                │ sits in                         │ may sign in to
    ▼                        ▼                                 │
  Folder ◀── sits in ── Folder ... ── Root folder ─────────────┘
    │                                                  (a folder admits
    │ access entries ("ACL entries")                    the users below it)
    ▼
  "principal P holds permission X on target T (and below)"
```

Two separate questions are answered by two separate mechanisms:

| Question | Answered by | Configured on |
|---|---|---|
| Who may **administer** an object (see it in the admin app, change it, add members, …)? | Access entries (ACL) | the Access section of the object or of a folder above it |
| Who may **sign in** to an application? | The client's principals | the client's "Who may sign in" list |

Holding `admin` on the wiki's client object does not let you sign in to the wiki, and being admitted
to the wiki gives you nothing in the admin app. Keep the two apart when planning.

## The first administrator

When the idp starts for the first time with an empty directory, it creates one user (whose name and
email the operator configured), a group `admins` in the root folder with that user as its member, and
an access entry giving `admins` the permission `admin` on the root folder and everything below. That
user receives an email with a link to set a password. Everything else is built from there in the
admin app.

> **Caveat:** The group `admins` is an ordinary group. Whoever is a member holds every permission on
> the whole directory. Delete or empty it only after granting someone else `admin` on the root
> folder, or nobody can administer the directory any more.
