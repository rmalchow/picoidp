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
  where password-reset links go.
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
- **`email_verified` is `false` until the user confirmed the address** (at sign-up, by a password
  reset link, or by the code or link at their next sign-in), also right after an administrator
  changed it, and for every user once after the upgrade to email verification. Applications that
  refuse unverified addresses refuse those users until their next sign-in.
- **No consent screen, no per-client claim mapping, no SAML.**

### Users and sessions

- **Disabling is immediate and final for current sessions**: re-enabling does not restore them, the
  user signs in again. The same holds when an account expires.
- **Administrators cannot end a single session of another user.** Disabling the user ends all of
  them; disable and re-enable to "sign someone out everywhere".
- **Administrators cannot set a password.** They can only send a reset email, so a working mail
  setup is required; a user with no reachable email cannot be helped except by changing the email
  (`write`) and sending a reset.
- **Changing or resetting your password ends long-lived application sign-ins** (`offline_access`),
  including those made in the browser you changed it in, and so does setting up your first second
  factor: mobile apps and sync clients must be signed in again afterwards.
- **Pictures, theme images and stylesheets are public**: fetchable without signing in by anyone who
  knows the address.
- **Expiry dates are your browser's days.** A picked date ends at 23:59:59 in your browser's time
  zone; an administrator elsewhere sees the same moment, which may fall on another date for them.
- **The audit log records changes, not sign-ins.**

### Policies and sign-up

- **The default sign-in policy also governs the admin app, at once.** Switching on Require MFA or
  Require passkey there, or lowering a passkey kind, sends every administrator without that factor
  to My profile first. Check
  their pages first: a "Passkey" mark beside the name shows who has one.
- **A locked field keeps the client's own value.** It springs back into effect if the lock is lifted.
  Use **Clear** to remove it.
- **Sign-up needs an existing folder.** If the folder is deleted, sign-up closes; it does not fall
  back to another folder.
- **New sign-ups get whatever the sign-up folder and the folders above it get**: applications that
  admit those folders, and entries granted to them.
- **Rejecting a sign-up is deleting the account**, which lets the person sign up again. Disable to
  block.
- **Approvers are emailed at most once an hour each.** Check the Awaiting approval filter rather than
  relying on one email per sign-up.
- **Settings fixed by the operator's configuration cannot be changed in the admin app**, and are not
  in the audit log.

## FAQ

### For administrators

**Someone lost their phone and cannot sign in. What do I do?**
If they have recovery codes, they use one at the second step. Otherwise, someone with `credentials`
on the user opens the user, chooses **Remove second factors**, and the user signs in with the password
alone and sets up a new factor in My profile. If they also forgot the password, send a password reset
too.

**How do I sign someone out of everything right now?**
Disable the user (actions menu › Disable…). All their sessions and application sign-ins end at once.
If they should keep their account, enable them again; they will have to sign in again.

**Why can't I see a user I know exists?**
You hold no `read` on them. The admin app treats "does not exist" and "you may not see it" the same
way, on purpose.

**Why can bob see the folder `staff` but nothing in it except `engineering`?**
Read reaches upwards: holding something inside `staff/engineering` gives `read` on the folders above,
so he can navigate, but nothing else. Use **Check a user** in the Access section to see this
explained.

**Why does the grant form not offer `admin`?**
You can only grant permissions you hold on the target yourself, and you need `acl` there.

**Why is "Also everything below" refused?**
Granting recursively needs `acl` and the permission held recursively yourself, through an entry on the
target or a folder above it, marked recursive.

**Why is the Audit log or Settings missing from my sidebar?**
Audit log needs `admin` on the root folder (recursive); Settings needs `write` on the root folder.
Delegated administrators see their objects' own Audit tabs instead.

**Someone is in the group, so why can't they sign in to the application?**
Check, in order: is the group listed under the client's Who may sign in; has the membership expired
(the members list shows expiries); is the user active (not disabled, expired or awaiting approval);
does the client's sign-in policy require a factor the user lacks (they see a page saying so).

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
Only if your administrators or an application require it; you will be told when. It is a good idea
anyway: set up an authenticator app or a passkey in My profile › Security.

**I have a passkey. Do I still need my password?**
Not for signing in with "Sign in with a passkey". Keep the password anyway: it is the way back if
your passkeys are lost, and some security keys without a PIN may only work as a second step.

**My security key works in Firefox but Chrome says "Your device can't be used with this site".**
Chrome and other Chromium browsers only look up a passkey stored on a security key when the key has
a PIN; without one, "Sign in with a passkey" finds nothing. Sign in with your password and use the
key as the second step, which works in every browser, or set a PIN on the key (in Chrome: Settings ›
Privacy and security › Security › Manage security keys). With a PIN the key also signs in alone and
counts as both steps where two-step sign-in is required.

**I lost my recovery codes but still have my phone.**
Sign in, open My profile › Security › Recovery codes and issue a new set. The old codes stop working.

**Why must I sign in again to change two-step settings?**
Adding or removing a factor needs a sign-in from the last 15 minutes, so that someone at an unlocked
computer cannot quietly add their own phone.

**Why don't I see an application in My apps?**
It is listed only if it has a start address configured and you are allowed to sign in to it.

**Can I change my email address or username?**
Your email address: not in My profile. An administrator changes it in the admin app. Your username:
in My profile only if you were given `write` on your own account; otherwise an administrator changes
it.

**Why am I asked to confirm my address?**
Your email address has not been confirmed since it was last set: an administrator created your
account or changed your address, or the idp was upgraded. The idp sends password resets only to
confirmed addresses, and tells applications whether yours is. Enter the code from the message or
follow its link once; see [Confirming your email address](/docs/users/signing-in/#confirming-your-email-address).

**Can I delete my account?**
Not yourself. Ask an administrator.

**I didn't get the password reset email.**
Check your spam folder. Only one email is sent per minute, and only the newest link works. The page
does not say whether the account exists, so also check that you typed the right username or address.
No mail is sent to an address that was never confirmed: sign in once (which confirms it), or ask an
administrator to send you a reset.
