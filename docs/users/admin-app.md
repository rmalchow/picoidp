---
title: "The admin app"
description: "A tour of the admin app: navigation, object pages, creating and changing objects, members and access."
order: 4
---

## Getting there

Open `/admin/` on your idp (for example `https://www.idp.acmealias.org/admin/`), or choose
**Administration** in the menu under your picture and name in My profile, which appears once you hold
at least one access entry. If your operator runs the admin app on its own address (for example
`https://admin.idp.acmealias.org/admin/`), the link takes you there; you sign in once on the idp and
the admin app picks up that sign-in.

The admin app follows the default [sign-in policy](/docs/users/sign-in-policy/). If the default
requires a second factor or a passkey and your current sign-in does not meet it, you are asked for
that factor ("Confirm it's you"), or, if you have not set one up yet, shown a page linking to
`/profile/security` to do so.

Everything the admin app shows and offers is decided by your [permissions](/docs/users/permissions/).
Buttons for things you may not do are not shown. Someone without any access entry sees "there is
nothing this account may administer" and a link back to My profile.

## Layout

![Layout of the admin app: the sidebar (Overview, Users, Groups, Clients, Folders; under Administration: Audit log, Settings) beside a user page with breadcrumb, headline, email, the tabs Attributes, Access and Audit, and the Identity and Account fields; the top bar holds search and your picture and name, for My profile, Dark mode and Sign out](./admin-app-layout.svg)

- **Overview** (the landing page): your roots, what you may and may not do on each, counts of users,
  groups, clients and folders you can see, and, for whole-directory administrators, the
  [sign-in statistics](#sign-in-statistics) card and the latest audit events; then, for everyone,
  **My applications**: your own applications as My apps lists them (left out when there are none),
  with a filter field once there are more than six.
- **Users, Groups, Clients, Folders**: paged lists of the objects of that kind you can read, with a
  search field and a "New …" button when you hold `create` on some folder. The Users list hides
  inactive users (disabled, expired, awaiting approval) unless you include them, and has an
  **Awaiting approval** filter. Each user's row shows its second factors as "TOTP" and "Passkey" (or
  "Passkey ×2"), and **Unverified** when the user's email address is not confirmed. Search text and filters are part of the address, so you can bookmark
  `/admin/users?awaiting=1`.
- **Administration › Audit log**: the whole directory's history; only for `admin` on the root folder.
- **Administration › Settings**: the default sign-in policy, in two sections (**Sign-in strength**:
  Required sign-in and which passkeys count; **Sign-up**), each with its own Edit, and the default
  theme; only for `write` on the root folder. Each section is laid out in bands: the explanation in
  the left third, the rows it explains in the right two thirds (stacked, explanation first, when the
  panel is narrow). Sign-in strength has two bands, Required sign-in and **Which passkeys count**;
  Sign-up has one, its notes and warnings above its rows. The same toggles and bars show in reading
  (greyed) and editing, so nothing moves when you click Edit. **Required sign-in** is one bar,
  Password → TOTP → Passkey (Require MFA and Require passkey of the policy); each passkey kind is a
  bar, Not accepted → Second factor → Sign-in, filled up to the chosen step; every bar has its step
  names above it. All rows of the panel share one set of columns, so the "Clients may override"
  column of toggles, which says which rows clients may set, lines up across bands and sections. The
  default theme's **Theming** panel has the same column, one toggle for each of its six fields, images
  included; a client's Theming tab shows its own values, empty fields following the default (its value
  in grey), a reset button on an own value and a lock on a field the default does not let clients
  override ([Theming](/docs/users/theming/#editing-a-theme)). A
  client's Sign-in tab has the same two sections with two underlined column groups, **Default** (the
  default's value, greyed) and **This client**, their bars of equal width: there an empty outline
  means "use the default" (a click on a toggle cycles use default → off → on; a bar has a small
  outline after it for "use default"), and an outline with a lock means the default does not let
  clients set that row.
- **Search** in the top bar finds folders, users, groups and clients by name, username, display name,
  description, client id, or by the start of an email address. Type at least two characters. Press
  <kbd>/</kbd> anywhere (outside a text field, an open menu or a dialog) to jump to it.

Lists come in pages of 10, 25 (default), 50 or 100.

### Sign-in statistics

Administrators holding `admin` on the root folder, recursively, see a card on the Overview: the number
of **successful** sign-ins, **failed** sign-ins (wrong password or passkey), **second factor failed**
and **refused (429)** (attempts the throttle turned away) in the last 24 hours, with a small chart per
hour. **Details** opens `/admin/statistics`, with a choice of 24 hours, 7 days, 30 days or 13 months,
a larger chart and a table with the totals of every counted step (sign-in, password, passkey, second
factor, email code, password reset, sign-up, password change) and outcome for the period. 24 hours
and 7 days are shown per hour in your local time; 30 days and 13 months per day, and those days are
**UTC days**.

The counts include every refusal by the throttle, also those the audit log only counts; they carry
no names or addresses. They are gathered by every instance and may be up to a minute behind. Nobody
else sees the card, and `/admin/statistics` leads them to the Overview.

## Object pages

Every object has a page at `/admin/objects/{id}/…` with these tabs, as far as your permissions allow:

| Tab | Folder | User | Group | Client | Needs |
|---|---|---|---|---|---|
| Attributes | name; its contents | identity, account, second factor, memberships | name, description, members | settings, logo, who may sign in, secret | `read` |
| Access | ✓ | ✓ | ✓ | ✓ | `acl` on the object (Incoming), or on anything (Outgoing) |
| Theming | | | | ✓ | `read` (`write` to change) |
| Sign-in | | | | ✓ | `read` (`write` to change) |
| Audit | ✓ | ✓ | ✓ | ✓ | `read` |

The **actions menu** in the page head holds Move, Delete and Disable/Enable (users). A user awaiting
approval has an **Approve…** button in the header of their User section, left of Edit. Delete is
confirmed inside the menu itself, which states what goes with the object (for a group: its
memberships and its access entries). Other actions are confirmed in a dialog. A dialog (and the
delete confirmation) takes the keyboard focus when it opens; Escape closes it and puts the focus back
where it was.

Locations are shown from the root down, as far as you can read: someone whose entries are on
`staff/engineering` sees `Directory › staff › engineering`. An object you cannot read appears by
name only, without a link, email or location. An object that does not exist and one you may not see
look the same: "does not exist or is not visible".

## Creating objects

Use **New …** on a list, or the **New** menu at the end of a folder's contents (which preselects that
folder). The create page:

1. first asks for the folder, offering only folders where you hold `create`;
2. then the fields the object needs or can never change later:

| Kind | Asked for at creation |
|---|---|
| Folder | name |
| User | email, username, display name, given name, family name, and whether to send a set-password email |
| Group | name, description |
| Client | client id, display name, public or confidential |

For a new user, the username, display name, given name and family name are guessed from the email
while you type: `dave.miller@acmealias.org` fills `dave.miller`, `dave.miller`, `dave` and `miller`.
A field you type into yourself stops following the email.

A new user has **no password**. Tick the set-password email and the user receives a link to choose one
(valid 30 minutes; they can always request a new one with "Forgot your password?"). Sending it needs
`credentials` on the new user; if you lack it, the app says so and someone else has to send it.

A new **confidential** client's secret is shown once, on the create page, until you press Continue.
Copy it then; it cannot be shown again (only replaced, see [Applications](/docs/users/applications/#secrets)).

If you may create in a folder but cannot read its contents (a non-recursive `create`), the new object
is created but you cannot open it; the app tells you so.

## Changing objects

Attributes are shown in the same layout whether you are viewing or editing; choose Edit, change, Save.
Only the fields you changed are sent. A refusal (an email already taken, a username with `@`) is shown
at the field.

Users:

- **Disable / Enable** (actions menu, needs `write`): disabling ends the user's sessions and
  application sign-ins at once.
- **Expires**: a date; the account stops working at the end of that day in your browser's time zone. Clear it for "never".
- **Second factor** section: shows whether the user has enrolled one, and which: "TOTP" for an
  authenticator app, "Passkey ×2" for two passkeys (the same marks sit beside the name). You never see
  the factors themselves, the passkeys' names or the recovery codes. With `credentials`, you can
  **remove second factors** (authenticator app, all passkeys and recovery codes at once), for a user
  who lost their phone.
- **Unverified** (beside the name and beside Email): the address has not been confirmed since it was
  last set. Every user created in the admin app starts so, and changing an address makes it so. The
  user confirms it at their next sign-in (a code or link mailed to it), or by using a password reset
  link. There is no way to mark an address verified by hand: that would let whoever may change an
  address also make the idp vouch for it.
- **Send password reset** (needs `credentials`): emails the user a link, whether or not the address
  is verified, and using the link verifies it. You never see the link or the password; there is no way
  to set a user's password directly. Refused for an inactive user.
- **Remove picture** (needs `write`).
- **Approve** (needs `write`), for self-registered users; see [Self sign-up](/docs/users/self-sign-up/).

Clients:

- **Logo** card (needs `write` to change): **Change…** opens a searchable grid of "None" and the
  built-in logos, and **Upload image…** takes a PNG, JPEG or WebP. Each choice applies at once, without
  Edit/Save; see [Applications](/docs/users/applications/#logo).

## Members and memberships

A group's Attributes list its members; a user's Attributes list the groups they are in. Both lists are
searchable, can be filtered to entries with an expiry, and end with a row for adding. A member you can
read shows its second factors ("TOTP", "Passkey ×2") and, when its address is not confirmed,
**Unverified**.

- On a group: pick one or more users (only users are offered), optionally set an **expiry date** and a
  **note** for all of them, and Add. Needs `members` on the group and `read` on each user.
- On a user: pick one or more groups among those you hold `members` on, with one expiry and note for
  all.
- Adding someone who is already a member **renews** the membership with the new expiry and note.
- **Renew** on a row opens its expiry and note right below that row; Escape or Cancel closes it.
- Removing asks for confirmation.

## Moving

Move (actions menu) re-parents an object to another folder, chosen by search or from the folder tree.
You need `admin` on the object (held recursively for a folder) and `create` on the destination. A
folder takes its whole subtree along, and access entries follow.

> **Caveat:** Moving a user changes what they may do and where they may sign in, within seconds.
> Moving `alice` from `staff/sales` to `staff/engineering` removes her from the CRM if the CRM admits
> the folder `staff/sales`, and her next token refresh there fails.

## The Access section

The Access section has two views:

- **Incoming** (needs `acl` on the object): the entries that apply to this object, its own and the
  inherited ones. Each row shows principal, permissions and target; entries of one principal on one
  target that agree are shown in one row, each permission revocable on its own. An inherited entry
  links to the folder it comes from instead of offering revocation. The last row grants: pick a
  principal, tick one or more permissions, tick "Also everything below" on a folder for recursion, Grant. Each
  permission's checkbox explains what it allows and implies. **Check a user** ("What may a user do
  here, and why?") shows which permissions a chosen user holds here, and through which entries.
- **Outgoing** (users, groups and folders; needs `acl` on something): the entries this principal holds,
  directly and "via" its groups and folders. The grant row fixes the principal and lets you pick the
  target.

The grant form only offers permissions you hold on the target, and only targets on which you hold
`acl`.

## Your own account in the admin app

The top bar shows your picture and name. Its menu offers **My profile**, a light/dark switch (which
carries over to My profile), and **Sign out**. On a separate admin address, Sign out ends your idp
session at once; otherwise it leads to the sign-out confirmation page.
