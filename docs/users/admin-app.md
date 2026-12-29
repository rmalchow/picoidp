---
title: "The admin app"
description: "A tour of the admin app: navigation, object pages, creating and changing objects, members and access."
order: 4
---

## Getting there

Open `/admin/` on your idp (for example `https://www.idp.acmealias.org/admin/`), or choose
**Administration** in the menu under your picture and name in My profile, which appears once you hold
at least one access entry. If your operator runs the admin app on its own address (for example
`https://admin.idp.acmealias.org/admin/`), the link takes you there.

The admin app is an application of its own: entering it asks you to **sign in for the
administration**, even while My profile is open in that browser (the sign-in page names it). That
sign-in is your recent proof, so you go straight in. Later, entering again needs a factor proved
within the last 5 minutes: you are asked for your authenticator code or passkey once more ("Confirm
it's you"), or your password if you have no second factor. The admin session ends after an hour
without activity, 8 hours after you entered, when you sign out of it, and whenever a password or
second factor of yours changes.
If it ends while you are editing, the page keeps what you typed and offers to enter again in a new
tab; come back and save again.

The admin app **always requires a second factor**, even when the server's
[sign-in setting](/docs/users/sign-in-policy/) does not, and can be made stricter still in
**Settings › Sign-in › Admin app** (see [The admin app](/docs/users/sign-in-policy/#the-admin-app)).
If your current sign-in does not meet that, you are asked for a factor that counts ("Confirm it's
you"), or, if you have not set one up yet, shown a page with a link that runs the sign-in for your
account and adds it. Only the operator can switch the requirement off, with
`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`, the way back in when every administrator lost their
factor.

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
- **Approvals** (below Overview, for everyone who may approve anything, with the number waiting) opens
  **Pending approvals**: sign-ups awaiting approval on users you hold `write` on (**Approve**; **Reject**, which deletes
  the account, where you hold `delete`), and group requests from My profile ("asks to join", "asks to
  extend") for groups you hold `members` on, from users you can read. **Approve…** opens an expiry
  right below the request: empty for a join (no end date unless you pick one; a join also takes a
  note), and for an extension prefilled with the current end date plus the membership's last term (a
  membership added on 1 December until 1 January is suggested until 1 February). **Decline** asks for
  confirmation. The requester is emailed the outcome. The Overview shows the number waiting with a
  link here.
- **Users, Groups, Clients, Folders**: paged lists of the objects of that kind you can read, with a
  search field and a "New …" button when you hold `create` on some folder. The Users list hides
  inactive users (disabled, expired, awaiting approval) unless you include them, and has an
  **Awaiting approval** filter. Each user's row shows its second factors as "TOTP" and "Passkey" (or
  "Passkey ×2"), and **Unverified** when the user's email address is not confirmed. Search text and filters are part of the address, so you can bookmark
  `/admin/users?awaiting=1`.
- **Administration › Audit log**: the whole directory's history; only for `admin` on the root folder.
- **Administration › Settings**: the server's sign-in setting, the admin app's own requirement and
  sign-up, and the default theme; only for `write` on the root folder. **Sign-in** shows two rows of
  switches: **First factor** (Password, always on; **Passkey alone**) and **Second factor**
  (**Required**, Authenticator app, Passkey, **Passkeys only with PIN or biometric**, **Email a code
  to users without one**), a table "Signing in with" listing each way of signing in and whether it
  gets in where an application adds nothing, and, while editing, how many users would need to add
  another factor. **Admin app** shows **Required** on and not editable (off, with a lock pill, only
  when the operator turned it off by configuration), the methods that count for the admin app (none
  on: the server's), **Passkeys only with PIN or biometric**, **Refuse passkey alone** and **Refuse
  code by mail**; a switch the server already enforces or does not offer is disabled, with the reason
  on pointing. While Sign-in or Admin app is edited, the note "Only a setting your own sign-in meets.
  Way back: `IDP_SETTING_SECOND_FACTOR_METHODS`, `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS`." stands
  below it. A configured field shows a lock pill. Then the sign-up settings
  ([Sign-in policy](/docs/users/sign-in-policy/), [Self sign-up](/docs/users/self-sign-up/)). Each section is laid out in bands: the explanation in
  the left third, the rows it explains in the right two thirds (stacked, explanation first, when the
  panel is narrow), and each has its own Edit. The same controls show in reading (greyed) and
  editing, so nothing moves when you click Edit. The default theme's **Theming** panel has a
  "Clients may override" column, one toggle for each of its six fields, images included; a client's
  Theming tab shows its own values, empty fields following the default (its value in grey), a reset
  button on an own value and a lock on a field the default does not let clients override
  ([Theming](/docs/users/theming/#editing-a-theme)). Clients have no sign-up settings of their own;
  their sign-in requirement is in the client editor (below).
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
factor, mail code, password reset, sign-up) and outcome for the period. 24 hours
and 7 days are shown per hour in your local time; 30 days and 13 months per day, and those days are
**UTC days**.

The counts include every refusal by the throttle, also those the audit log only counts; they carry
no names or addresses. They are gathered by every instance and may be up to a minute behind. Nobody
else sees the card, and `/admin/statistics` leads them to the Overview.

## Object pages

Every object has a page at `/admin/objects/{id}/…` with these tabs, as far as your permissions allow:

| Tab | Folder | User | Group | Client | Needs |
|---|---|---|---|---|---|
| Attributes | name; its contents | identity, account, sign-in (email, password, second factors), memberships | name, description, members | settings, logo, who may sign in, secret | `read` |
| Access | ✓ | ✓ | ✓ | ✓ | `acl` on the object (Incoming), or on anything (Outgoing) |
| Theming | | | | ✓ | `read` (`write` to change) |
| Audit | ✓ | ✓ | ✓ | ✓ | `admin` |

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
| User | email, username, display name, given name, family name, and whether to send the sign-in mail |
| Group | name, description |
| Client | client id, display name, public or confidential |

For a new user, the username, display name, given name and family name are guessed from the email
while you type: `dave.miller@acmealias.org` fills `dave.miller`, `dave.miller`, `dave` and `miller`.
A field you type into yourself stops following the email.

A new user has **no password**. Leave the mail switched on and the user receives the sign-in mail
("Welcome to …: your account is ready"): where to sign in, no link with a secret. At their first sign-in the idp mails
them a code, then they choose a password; their address may receive such codes for 7 days. Sending
it needs `credentials` on the new user; if you lack it, the app says so and someone else has to send
it (**Send sign-in**).

A new **confidential** client's secret is shown once, on the create page, until you press Continue.
Copy it then; it cannot be shown again (only replaced, see [Applications](/docs/users/applications/#secrets)).

If you may create in a folder but cannot read its contents (a non-recursive `create`), the new object
is created but you cannot open it; the app tells you so.

## Changing objects

Attributes are shown in the same layout whether you are viewing or editing; choose Edit, change, Save.
Only the fields you changed are sent. A refusal (an email already taken, a username with `@`) is shown
at the field.

Users:

- **Email**: changing another user's email needs `credentials` on the user as well as `write`;
  without it the field is shown but not edited. Your own needs `write` alone. The old address gets a
  mail saying the address was changed, without naming the new one.
- **Disable / Enable** (actions menu, needs `write`): disabling ends the user's sessions and
  application sign-ins at once.
- **Expires**: a date; the account stops working at the end of that day in your browser's time zone. Clear it for "never".
- **Unverified** (beside the name and beside Email): the address has not been confirmed since it was
  last set. Every user created in the admin app starts so, and changing an address makes it so. The
  user confirms it at their next sign-in (a code mailed to it). There is no way to mark an address verified by hand: that would let whoever may change an
  address also make the idp vouch for it.
- **Sign-in** section: one row each for the email (unverified, and until when it may receive sign-in
  codes), the password (set or none), the second factors and Send sign-in. You never see the factors
  themselves, the passkeys' names, the recovery codes, a code or the password; there is no way to set
  a user's password directly. With `credentials` on the user:
  - **Delete password…**: for a password that leaked. The user's sessions and application sign-ins
    end, they are mailed "Your sign-in settings changed", and their address may receive sign-in codes
    for 7 days (verified or not). Without a passkey that may sign in alone, their next sign-in is
    "Check your email", then they choose a new password. Never your own password.
  - **Remove…** (second factors): the authenticator app, all passkeys and the recovery codes at once,
    for a user who lost their phone. Their sessions and application sign-ins end and they are mailed.
  - **Sign-ins** (a group under the credentials): every sign-in of the user at an application, browser or
    device, with when it was allowed, last used and when it ends. **End** on one row ends that sign-in;
    ending a browser application's sign-in stops its refreshing, and the browser stays signed in. **End all
    device sign-ins…** ends every device sign-in of the user at once and names the number per application before
    it asks; their browser sessions and other sign-ins stay. Both mail the user that their sign-in settings changed.
  - **Send sign-in**: mails the user where to sign in (no code, no link with a secret) and lets an
    unverified address receive sign-in codes for another 7 days. It helps a user who has no password
    yet; a user who forgot theirs uses "Forgot your password?", which needs a verified address.
    Refused for an inactive user.
- **Remove picture** (needs `write`).
- **Approve** (needs `write`), for self-registered users; see [Self sign-up](/docs/users/self-sign-up/).

Clients:

- **Account choice**, the third row of Protocol after Grant types and Groups claim: one toggle, **Ask
  every time**, in the same place viewed and edited (saved with the rest under Edit/Save). On, every
  sign-in to the client asks which account to use; see
  [Applications](/docs/users/applications/#asking-which-account).
- **Sign-in requirement**, a group of the client's settings after Protocol (edited
  with the rest under Edit/Save), one row per setting with its label on the left: **Defaults** (Use
  the server's), **Second factor** (Require), **Methods** (Authenticator app, Passkey), **Passkeys**
  (Only with PIN or biometric), **Passkey alone** (Refuse) and **Code by mail** (Refuse). While **Use
  the server's** is on, the client stores none of them and the rows show the server's setting, faded;
  switching it off makes them the client's own, starting from the server's, and switching it on again
  clears them. Each only tightens the server's setting. A toggle the server
  already enforces is shown on and disabled ("Required by the server"); a method or refusal the server
  does not offer is shown off and disabled ("Not offered by the server", "Passkeys do not sign in alone
  on this server"); the reason shows on pointing and is part of the toggle's accessible name. A stored
  method the server no longer offers is marked **No longer counts**. See
  [Applications](/docs/users/applications/#sign-in-requirement).
- **App icon** card (needs `write` to change): **Change…** opens, beside the icon, a box for
  **Upload image…** that also takes a dropped PNG, JPEG or WebP, and below it a searchable grid of "None" and the
  logo catalogue (a pick is uploaded as an image). Each choice applies at once, without Edit/Save, and
  closes the choice; see [Applications](/docs/users/applications/#logo).

## Members and memberships

A group's Attributes list its members; a user's Attributes list the groups they are in. Both lists
show the newest entry first, are searchable, can be filtered to entries with an expiry, and end with a
row for adding. A member you can read shows its second factors ("TOTP", "Passkey ×2") and, when its
address is not confirmed, **Unverified**. An entry whose user or group you cannot read is shown by its
kind alone, marked **not readable**, without a name; you can still remove it where you may remove
members, but not renew it. The search matches only entries you can read. The same holds for a
client's **Who may sign in** list.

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
> Moving `alice` from `staff/sales` to `staff/engineering` removes alice from the CRM if the CRM admits
> the folder `staff/sales`, and the next token refresh there fails.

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
carries over to My profile), and **Sign out**. Sign out ends the administration only and shows the
sign-in page; My profile and your other applications stay signed in. Entering the admin app again is
a new sign-in.

Beside it, the language menu shows the app's language in its own name (**English**, **Deutsch**).
The admin app starts in this browser's language: its pick, else its settings, else the default.
Choosing another switches it at once, keeps it as this browser's pick (unless it is the language the
browser gets anyway) and makes it your language, which your emails then use. Protocol terms
(client, scope, claim, redirect URI) and the permission names (`read`, `write`, …) stay English in
German; the audit log's details show field names and values as recorded.
