---
title: "Caveats and FAQ"
description: "The pitfalls gathered in one place, and answers to the questions administrators and users ask most."
order: 12
---

## Caveats

### Access entries

- **No deny.** Access is only ever granted. To take something away from one member of a group, you
  must restructure (a different group, a different folder); you cannot "grant to the group, except
  alice".
- **A folder principal is bigger than it looks.** An entry granted to a folder applies to every user
  below it **and** to every member of every group that sits below it, wherever that member sits.
  Groups containing outsiders inherit folder-wide grants. See
  [Permissions](/docs/users/permissions/#principals).
- **The root folder as principal means everyone**, including self-registered users.
- **`delete` includes `write`.** Whoever may delete a user may change their email address, which is
  where sign-in codes go.
- **Only `admin` moves.** Neither `write` nor `create` + `delete` let you move an object.
- **`members` is not enough to add someone**: you also need `read` on the user you add.
- **Users hold nothing on themselves.** Changing their own username needs an explicit `write` on
  themselves. Their email address is never changed in My profile, only in the admin app, by someone
  holding `write` on the user (with `write` on themselves, that includes the user).
- **You cannot grant more than you hold**, and recursive grants need recursive rights.
- **Membership and tree changes take up to about 5 seconds** to affect permission decisions; changes to
  entries apply at once.

### Signing in to applications

- **New clients admit nobody.** Add principals under Who may sign in.
- **Folders admit the users sitting in them**, not members of groups that sit in them. This differs
  from folders as principals of access entries.
- **The groups claim only lists groups the client admits.** You cannot send a group to an application
  without letting its members sign in.
- **Redirect URIs match exactly**, no wildcards, `https` only except on localhost.
- **Client id and public/confidential never change.** A mistake means a new client.
- **Secret rotation is immediate**, with no grace period.
- **Anyone with `write` on a client decides who may sign in to it**, including adding the root folder.
- **`email_verified` is `false` until the user confirmed the address** (at sign-up, or by a code
  mailed at sign-in), also right after an administrator
  changed it, and for every user once after the upgrade to email verification. Applications that
  refuse unverified addresses refuse those users until their next sign-in.
- **No per-client claim mapping, no SAML.** A consent page exists, but clients that existed before
  its upgrade never show it until an administrator switches their **Implicit consent** off
  ([Applications](/docs/users/applications/#protocol)).

### Users and sessions

- **Disabling is immediate and final for current sessions**: re-enabling does not restore them, the
  user signs in again. The same holds when an account expires.
- **A sign-in is for one application.** My profile, the admin app and every client ask their own
  sign-in in a browser; signing in to one does not open another (there is no "Remember me" yet).
- **Administrators cannot end a single session of another user.** Disabling the user ends all of
  them; disable and re-enable to "sign someone out everywhere".
- **Administrators cannot set a password.** They can only send a sign-in mail (**Send sign-in**),
  which lets a user who has no password yet choose one by a mailed code. A user who forgot their
  password uses "Forgot your password?", which mails a code only to a confirmed address; a working
  mail setup is required either way.
- **Setting a password ends your other sessions and long-lived application sign-ins**
  (`offline_access`), whether changed in My profile or chosen after a mailed code, including
  application sign-ins made in the browser you set it in, and so does setting up your first second
  factor: mobile apps and sync clients must be signed in again afterwards.
- **Pictures, theme images and stylesheets are public**: fetchable without signing in by anyone who
  knows the address.
- **Expiry dates are your browser's days.** A picked date ends at 23:59:59 in your browser's time
  zone; an administrator elsewhere sees the same moment, which may fall on another date for them.
- **The audit log records changes, not sign-ins.**

### Sign-in setting and sign-up

- **The server's setting is a floor; applications can only tighten it.** A client can require a
  second factor, count only passkeys, insist on PIN or biometric, refuse a passkey alone or refuse
  the mail code, never loosen what the server asks. "The photo viewer on a password, GitLab with a
  second factor" works; "everyone needs a second factor except the photo viewer" does not: switch
  **Required** off on the server and on **Require** for each application that needs it.
- **The admin app always requires a second factor**, even when the server does not. Only the
  operator can switch that off (`IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false`), as the way back in.
- **My profile follows the server's setting.** With **Required** on, a user without a second factor
  adds one when signing in to My profile, and a session made before the setting was raised is sent to
  sign in again there.
- **A factor you hold is always asked**, also where nothing requires one: a user who set up an
  authenticator app never gets in on the password alone.
- **`mfa` can rest on a mailbox.** Where the mail fallback applies, a code mailed after the password
  counts as a second factor for users holding nothing that counts, and whoever reads that mailbox can
  also reset the password. An application that needs a factor on a device refuses the code by mail,
  or checks `amr` for `otp` or `hwk`.
- **`acr_values=mfa` is a preference.** It asks a second factor only of users who hold one, and a
  user can strip it anyway. An application relying on it rather than on its own **Require** must
  check `acr` in the ID token itself.
- **Switching a method off counts at once**, and so does tightening an application. Sessions and
  application sign-ins that rested on a factor that no longer counts are refused at their next
  refresh until the user signs in again with one that counts, the admin app included. Every
  administrator without a factor that counts for the admin app is asked to add one. Check their
  pages beforehand: "TOTP" and "Passkey" marks show who has what, and the editor counts the users who
  would need another factor. Your own change is refused unless your sign-in already meets the new
  setting; if administrators are locked out anyway, the operator sets
  `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` and restarts (see
  [Troubleshooting](/docs/admin/troubleshooting/)).
- **An application no method can meet is closed.** If a client counts only passkeys and the server
  stops offering passkeys, nobody can sign in to it (`access_denied`) until its methods are edited.
- **Passkeys:** a security key without a PIN never signs in alone. With "Passkey alone" off (the
  built-in), every passkey is a second factor after the password. Whether a
  passkey is a security key or synced to a cloud account no longer matters.
- **Switching "Passkey alone" off ends sessions**: every session and application
  sign-in made without a password ends at once.
- **Sign-up needs an existing folder.** If the folder is deleted, sign-up closes; it does not fall
  back to another folder.
- **New sign-ups get whatever the sign-up folder and the folders above it get**: applications that
  admit those folders, and entries granted to them.
- **Rejecting a sign-up is deleting the account**, which lets the person sign up again. Disable to
  block.
- **Approvers are emailed at most once an hour each.** Check the Awaiting approval filter rather than
  relying on one email per sign-up.
- **Sign-up is server-wide.** There is no per-application sign-up; keep an application away from
  new sign-ups by not listing the sign-up folder (or a folder above it) under its Who may sign in.
- **Settings fixed by the operator's configuration cannot be changed in the admin app**, and are not
  in the audit log.

## FAQ

### For administrators

**Someone lost their phone and cannot sign in. What do I do?**
If they have recovery codes, they use one at the second step. Otherwise, someone with `credentials`
on the user opens the user, chooses **Remove second factors**, and the user signs in with the password;
the sign-in asks them to add a new factor where the server or the application requires one (otherwise they
add one the next time a sign-in asks for it). Administrators always add one, since the admin app requires it. If they also forgot the password, they then use "Forgot your password?" (it
needs a confirmed address).

**How do I sign someone out of everything right now?**
Disable the user (actions menu › Disable…). All their sessions and application sign-ins end at once.
If they should keep their account, enable them again; they will have to sign in again.

**Why can't I see a user I know exists?**
You hold no `read` on them. The admin app treats "does not exist" and "you may not see it" the same
way, on purpose.

**Why can bob see the folder `staff` but nothing in it except `engineering`?**
Read reaches upwards: holding something inside `staff/engineering` gives `read` on the folders above,
so bob can navigate, but nothing else. Use **Check a user** in the Access section to see this
explained.

**Why can alice open the group `eng-admins` although no entry gives them anything?**
alice is a member of it: members read their groups and the folders above them, nothing else (see
[Members read their groups](/docs/users/permissions/#members-read-their-groups)).

**Why does the grant form not offer `admin`?**
You can only grant permissions you hold on the target yourself, and you need `acl` there.

**Why is "Also everything below" refused?**
Granting recursively needs `acl` and the permission held recursively yourself, through an entry on the
target or a folder above it, marked recursive.

**Why is the Audit log or Settings missing from my sidebar?**
Audit log needs `admin` on the root folder (recursive); Settings needs `write` on the root folder.
Delegated administrators holding `admin` see their objects' own Audit tabs instead.

**Someone is in the group, so why can't they sign in to the application?**
Check, in order: is the group listed under the client's Who may sign in; has the membership expired
(the members list shows expiries); is the user active (not disabled, expired or awaiting approval);
does the server's setting or the client's sign-in requirement require a factor the user lacks (they see a page saying so, or **Can't sign in to …** when nothing
they could add would count there).

**A user was moved and lost access to an application. Why?**
The application admitted the folder they used to sit in. Admission follows the user's current folder.

**How do I give a group to an application without letting its members sign in?**
You cannot; the groups claim only lists groups the client admits.

**Can I approve sign-ups in bulk, or automatically for one email domain?**
No. Either require approval and approve one at a time, or do not require it.

**Can a group contain another group?**
No. Members are users only. Use a folder if you want "everyone below".

**I deleted a group by mistake. Can I undo it?**
No. Deleted objects are removed, not marked. Its memberships, its access entries and its place in
clients' Who may sign in lists are gone; the audit log records what was there, so you can rebuild it.

### For users

**Do I need two-step sign-in?**
Unless your administrators switched **Required** off, yes; and even then an application may require
it, and once you have set one up you are asked for it at every sign-in. You will be told when: the sign-in asks you to add one, and that is the only place to add
one (My profile lists and removes them).

**I have a passkey. Do I still need my password?**
Usually yes: unless your administrators let passkeys sign in on their own, a passkey is the second
step after your password. Where they do, "Sign in with a passkey" with its PIN, fingerprint or face
needs no password. Keep the password anyway: it is the way back if your passkeys are lost, and a
security key without a PIN only ever works as a second step.

**My security key works in Firefox but Chrome says "Your device can't be used with this site".**
Chrome and other Chromium browsers only look up a passkey stored on a security key when the key has
a PIN; without one, "Sign in with a passkey" finds nothing. Sign in with your password and use the
key as the second step, which works in every browser, or set a PIN on the key (in Chrome: Settings ›
Privacy and security › Security › Manage security keys). With a PIN the key also signs in alone,
where passkeys may sign in on their own, and then counts as both steps.

**Why is my key's PIN not asked after my password?**
As the second step after your password, a touch is enough: the idp asks the browser not to bother
with the PIN, fingerprint or face. Only where an application insists on them ("Only with PIN or
biometric") are they asked for, and the browser then asks for your PIN there.

**Why does the wiki open without asking, but the admin app shows my card?**
Remember me lets applications in without a page in between, but never the admin app: there you press
your card, and the admin app then asks for a second factor if your sign-in had none. The card also
appears after you signed out, and when someone else is signed in in this browser (see
[Remember me](/docs/users/signing-in/#remember-me)).

**Why was I asked for my password although I ticked Remember me?**
The browser no longer holds what it needs, or the idp stopped trusting it: you cleared the browser's
site data, or its key is gone; JavaScript is off; it is another browser or another browser profile;
more than 30 days passed without use; the computer or the network looked different (you then also
get an email); your password was changed or a factor added or removed in another browser; your email
address is not confirmed yet. Tick the box again when you sign in.

**I got an email that a browser no longer remembers me.**
A remembered browser tried to continue, but the computer looked different (processor cores, operating
system, graphics card or time zone) or it came from a network you had not signed in from in the last
14 days. After a trip, on a new computer, at a new café or office, that is expected: sign in again,
and the network is known from then on. If none of that applies, someone may hold a copy of your
browser: change your password, or, if you sign in with a passkey only, ask your administrator to end
your sign-ins.

**I signed out of an application and it signed me straight back in.**
Some applications send you to the idp right after their own sign-out, and a remembered browser then
continues by itself. Press × on the sign-in page, or **Forget this browser** in My profile ›
Security, to make the browser forget you.

**I used another account in Harbor, and the wiki then showed my card instead of opening.**
One person is signed in per browser at a time. When the other account's sign-in in Harbor completed,
your own sessions in this browser ended, and the browser does not let you back in by itself while
someone else is signed in there. Press your card in the wiki: you continue as yourself, and the other
account's sessions end in turn. Your browser still remembers you unless you ticked **Remember me** for
the other account (see [Applications that ask which account](/docs/users/signing-in/#applications-that-ask-which-account)).

**I lost my recovery codes but still have my phone.**
Sign in with your second factor, open My profile › Security and press **New set** on the recovery
codes line. The old codes stop working.

**Why must I confirm it's me to remove a factor?**
Removing a factor or issuing new recovery codes needs your second factor used within the last 5
minutes, so that someone at an unlocked computer cannot quietly remove yours. Adding one always runs
through the sign-in, which asks your password and second factor first.

**What does "Can't sign in to …" mean?**
That application asks for a second factor that your account cannot give and cannot add there (for
example the application refuses the code by mail and the server lets nobody set up an authenticator
app or a passkey). Nothing you can do in the sign-in changes that; ask an administrator. **Back to
sign-in** starts over, for example for another application.

**Why am I asked to sign in again for each application?**
A sign-in is for one application: signing in to My profile does not sign you in to the wiki, and the
admin app asks its own sign-in too. That way signing in to change your picture never opens everything
else. Each application remembers you in that browser until you sign out of it, close the browser or
leave it unused for some hours. See [Sessions](/docs/users/signing-in/#sessions).

**Why don't I see an application in My apps?**
It is listed only if it has a start address configured and you are allowed to sign in to it.

**Can I change my email address or username?**
Your email address: not in My profile. An administrator changes it in the admin app. Your username:
in My profile only if you were given `write` on your own account; otherwise an administrator changes
it.

**Why am I asked to confirm my address?**
Your email address has not been confirmed since it was last set: an administrator created your
account or changed your address, or the idp was upgraded. "Forgot your password?" mails a code only to
confirmed addresses, and the idp tells applications whether yours is. Enter the code from the
message once; see [Confirming your email address](/docs/users/signing-in/#confirming-your-email-address).

**Can I delete my account?**
Not yourself. Ask an administrator.

**I didn't get the code.**
Check your spam folder. At most one code is sent per minute, a few a day, and only the newest one
works, in the browser that asked for it. The page does not say whether the account exists, so also
check that you typed the right username or address. "Forgot your password?" sends nothing to an
address that was never confirmed; a new account's unconfirmed address gets codes only for 7 days
after an administrator set it: ask an administrator to use **Send sign-in**.
