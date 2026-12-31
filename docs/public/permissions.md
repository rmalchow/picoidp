# Permissions

## The idea in one sentence

An **access entry** (an "ACL entry") says: *principal P holds permission X on target T*, either on T
alone or, when T is a folder, on T **and everything below it**. Nothing else gives anyone any right
in the admin app, apart from two kinds of `read`: on the folders above what you can see
([Read reaches upwards](#read-reaches-upwards)) and on the groups you are in
([Members read their groups](#members-read-their-groups)).

| Principal | Permission | Target | Recursive? |
|---|---|---|---|
| group eng-admins | write | staff/engineering | and below |
| user uma | write | staff | and below |
| user ivan | members | group engineering | (an object: never recursive) |
| user walter | read | / (root folder) | and below |

Each of these rows is one entry. You manage them in the **Access** section of the target (the
"Incoming" view) or of the principal (the "Outgoing" view); see
[The admin app](admin-app.md#the-access-section).

Some ground rules:

- **Entries only allow.** There are no deny entries. Without an entry, nobody holds anything but those
  two kinds of `read`; not even on their own user account (see [Self-service](#self-service-is-not-a-permission)).
- **A principal is a user, a group or a folder.** Never a client.
- **A target is any object**: folder, user, group or client.
- **Recursive entries exist only on folders.** "And below" on a user or group is refused.
- **One entry per target, principal and permission.** Granting the same permission again, now
  recursively, turns the existing entry recursive rather than adding a second one.
- **Changes to entries take effect at once.** Changes to memberships or to the tree (moving a user,
  a group membership expiring) take effect within about 5 seconds.

## The eight permissions

| Permission | Lets you | Also gives you |
|---|---|---|
| `read` | See the object; on a folder, see what is in it. On a user: which second factors it has (TOTP, number of passkeys). | — |
| `write` | Change the object's attributes. On a user: disable/enable, set expiry, approve a sign-up, remove the picture. On a client: its settings, who may sign in, its theme. On the root folder: the Settings page (the sign-in and sign-up settings and the default theme). | `read` |
| `members` | Add, renew and remove members of a group. | `read` |
| `create` | Create folders, users, groups and clients inside a folder; be the destination of a move; choose a folder as a sign-up folder. | `read` |
| `delete` | Delete the object. | `write`, `read` |
| `credentials` | On a user: send sign-in mails, delete the user's password, remove the user's second factors, and, together with `write`, change the user's email. On a client: rotate its secret. | `read` |
| `acl` | See the object's access entries; grant and revoke entries on it, but only for permissions you hold there yourself. | `read` |
| `admin` | Everything above, plus **moving** objects and reading the object's **audit events**. On the root folder and below: the whole-directory audit log. | all others |

Read the "Also gives you" column carefully. `delete` gives `write`, but changing another user's
email needs `credentials` as well: the address is where sign-in codes go, so whoever may redirect it
may take the account over. Together, `write` and `credentials` on a user are the account: delete
the password, remove the second factors, change the email and sign in by code there. The old address
is told of each step. `members` does not give `write`, so a group's member manager cannot rename the
group. `admin` is the only way to move things.

What each permission does **on which kind of object** matters too; `members` on a folder, for example,
does nothing for the folder itself, but held recursively it covers every group in it:

| | Folder | User | Group | Client |
|---|---|---|---|---|
| `read` | see it and list its contents | see the user | see the group and its members | see settings and who may sign in |
| `write` | rename | edit, disable, set expiry, approve | rename, describe | edit settings, principals, theme |
| `members` | (via recursion: groups inside) | — | manage members | — |
| `create` | create inside; move into | — | — | — |
| `delete` | delete (only if empty) | delete | delete | delete |
| `credentials` | (via recursion: users and clients inside) | send sign-in mails, delete the password, remove second factors, change the email (with `write`) | — | rotate secret |
| `acl` | manage its entries | manage its entries | manage its entries | manage its entries |
| `admin` | all, and move | all, and move | all, and move | all, and move |

## Recursive or not

An entry on a folder is either **for that folder alone** or **for that folder and everything below**
("Also everything below" in the grant form; rows carry a "below" tag).

- `dave` holds `create` on `apps`, **not recursive**: they may create objects directly in `apps`, but not
  in `apps/tools`. They cannot even see the users they create there, because `create` on the folder gives
  `read` on the folder only, not on its contents.
- `carol` holds `credentials` on `staff/engineering`, **recursive**: they may send sign-in mails to
  `alice`, `bob` and every other user in `staff/engineering` and in any folder below it, including
  users added or moved there later.

Almost every delegation you want is recursive. A non-recursive entry on a folder is useful mainly for
"may create things here, but not manage what is already here", and for `read` on a folder so someone
can see its direct contents.

When something is moved, the entries on it and below it move with it. If `carol` holds a recursive
`credentials` on `staff/engineering` and `engineering` is moved into `apps`, carol keeps `credentials` on
`alice`, now in `apps/engineering`. Conversely, if `alice` alone is moved out of `staff/engineering`,
carol loses their rights on alice.

## Principals

When the idp decides what a user may do, the user counts as **several principals at once**:

1. the user itself;
2. every group the user is a member of (memberships that have not expired);
3. every folder on the path of the user, from the root folder down to the user's own folder;
4. every folder on the path of **each of those groups**.

So an entry whose principal is the folder `staff` applies to every user who sits anywhere below
`staff`. Example: the folder `staff` holds a recursive `read` on `apps`. `alice` sits in
`staff/engineering`, so they read `apps` and everything below it.

The fourth point is easy to overlook. `zoe` sits in `contractors`, but is a member of
`wiki-editors`, which sits in `staff`. Because that group's path goes through `staff`, zoe counts as
the folder `staff`, and so also reads `apps`.

> **Caveat:** A folder used as principal covers more than "the users in it": it also covers every
> member of every group that sits in it or below it, wherever those members sit. Put groups that
> include outsiders (contractors, partners) outside the folders you use as principals, or grant to
> groups instead.

> **Caveat:** The root folder as principal is everyone. Every user sits below the root, so an entry
> "root folder holds `read` on `staff`" lets every user in the directory, self-registered users
> included, read `staff` in the admin app. Use it only on purpose.

## Read reaches upwards

Someone who holds a permission deep in the tree needs to be able to navigate there. So: **whoever holds
`read` on an object also holds `read` on every folder above it**, and only `read`, and only on those
folders themselves.

Example: `bob`'s principals hold a recursive `write` on `staff/engineering` (through `eng-admins`).

| Object | What bob holds | Why |
|---|---|---|
| `staff/engineering` and everything in it | `write`, `read` | the entry |
| `staff` | `read` | read reaches upwards |
| root folder | `read` | read reaches upwards |
| `staff/sales`, the group `oncall` in `staff` | nothing | read on a folder above gives nothing on its other contents |

When bob lists `staff`, they see `engineering` and nothing else. The admin app's "Check a user" explains this as "read from access to objects inside staff", with
no entry to point at. When the last entry that
gave bob something below `staff` is revoked, their `read` on `staff` disappears with it.

## Members read their groups

Being in a group is the other way to hold `read` without an entry: **every member of a group holds `read`
on that group**, and so, since read reaches upwards, on the folders above it. Only `read`, and only on the
group: not on its other members, not on other groups or users in the same folders.

Example: `alice` is a member of `eng-admins` in `staff/engineering` and holds no entry.

| Object | What alice holds | Why |
|---|---|---|
| the group `eng-admins` | `read` | alice is a member |
| `staff/engineering`, `staff`, root folder | `read` | read reaches upwards |
| the group `oncall` in `staff/engineering`, `bob`, the other members of `eng-admins` | nothing | membership gives nothing beside the group |

An expired membership gives nothing, and like every membership change, adding or removing someone takes
effect within about 5 seconds. Membership is not an entry: it gives no starting point in the admin app's
tree and is not listed in the Access section; "Check a user" explains it as "read as a member of
eng-admins". Seeing a group does not include its history: its audit events, which name who was added
and removed, are only for whoever holds `admin` on the group.

## Inheritance and what an object's Access section shows

The **Incoming** view of an object lists the entries that apply to it:

- the entries targeting the object itself, and
- the recursive entries targeting a folder above it; these are marked **inherited**, name the folder
  they come from, and can only be revoked on that folder.

![The Access tab of a user in dark mode: under Incoming, the entries that apply to the user, the inherited ones from the folders above marked with the folder they come from](images/permissions-access-dark.webp)

On `alice`, you will see `admins · admin · / (root) and below`, inherited from the root folder.
Entries on objects *below* a folder are not listed on the folder, even though they give `read` on it.

The Incoming view can also answer "what may this user do here, and why?": pick a user and it shows the
user's permissions on the object and the entries that grant them.

The **Outgoing** view of a user, group or folder lists the entries it holds: those naming it directly
and those it holds through what it stands for (for a user: its groups and folders; for a group or a
folder: the folders above it), each marked "via" the group or folder. It only shows entries on
targets on which you yourself hold `acl`.

## Granting and revoking

To **grant** an entry you need, on the target, `acl` **and** the permission you are granting, and
`read` on the principal. To **revoke** one, you need `acl` and the entry's permission on its target.
In other words: you can only hand out what you hold.

- `erin` holds `acl` but not `admin` on `apps`. They cannot grant `admin` on `apps`, and they cannot
  revoke someone else's `admin` there either. The grant form does not offer it.
- To grant, revoke or change an entry **recursively**, you must hold `acl` and the permission
  recursively yourself (through a recursive entry on the target or a folder above). Someone with
  `admin` on `apps` only non-recursively cannot grant anything "and below".
- You need `read` on the principal: a delegated administrator can only grant to users, groups and
  folders they can see. Since read reaches upwards, they can always see the folders above their
  area, so `erin`, holding a recursive `admin` on `staff/engineering`, may grant `read` on
  `staff/engineering` to the folder `staff`.

Every grant and revoke is recorded in the audit log, with the principal, permission, target and
whether it was recursive.

## Self-service is not a permission

Every user may change their own display name, given name, family name and picture in My profile,
without any entry. That is all being yourself gives you. In particular:

- A user does not hold `read` or `write` on their own account. They cannot change their own username
  unless someone grants them `write` on themselves (an entry with the user as both principal and
  target). My profile never changes the email address, whatever the user holds; with `write` on
  themselves they can change it in the admin app, like any other holder of `write` on the user.
- A user cannot see their own entry in the admin app unless an entry lets them.

## What a delegated administrator sees in the admin app

The admin app shows each person their **roots**: the objects their entries target, leaving out those
already covered by a recursive entry above. The Overview lists the roots with what the person may
and may not do there.

| Person | Entries | Sees on the Overview |
|---|---|---|
| `walter` | `read` on `/`, recursive | the whole directory; "may look, may not change anything" |
| `bob` (via `eng-admins`) | `write` and `credentials` on `staff/engineering`, recursive | `engineering`; cannot create, delete, move or grant there |
| `uma` | `write` on `staff`, recursive; `write` on `signups`, recursive | `staff` and `signups`; can edit and approve users there |
| `ivan` | `members` on the groups `engineering` and `eng-admins` | those two groups |
| `admin` (via `admins`) | `admin` on `/`, recursive | everything, plus Audit log and Settings |

The sidebar's **Audit log** appears only for whoever holds `admin` on the root folder, and
**Settings** only for whoever holds `write` on the root folder.

## Recipes

| You want… | Grant |
|---|---|
| A department head to manage everything in their department | `admin` on `staff/<dept>`, recursive, to them or to a group like `<dept>-admins` |
| The helpdesk to send sign-in mails and remove second factors for all staff | `credentials` on `staff`, recursive, to the group `support` |
| A team lead to manage one group's members | `members` on that group (not recursive), and `read` on the folder holding the users they will add |
| An auditor to look at everything | `read` on the root folder, recursive (the audit log needs `admin`) |
| Someone to approve self-registered users | `write` on the sign-up folder, recursive |
| An application owner to manage their app | `write` on the client; add `credentials` if they also rotate its secret |
| Users to see their own department in the admin app | `read` on `staff/<dept>`, recursive, to the department group |

> **Caveat:** For adding members, `members` on the group is not enough: you also need `read` on each
> user you add. `ivan` holds `members` on `engineering`; they can add `frank` because the group
> `engineering` (which ivan is in) reads `staff/engineering`. They could not add `carol` from sales.
