---
title: "Signing in and My profile"
description: "For everyone who signs in: passwords, two-step sign-in, passkeys, recovery codes, sessions and the My profile app."
order: 6
---

## Signing in

You usually arrive at the sign-in page because an application sent you there. You can also open the
idp's address directly (for example `https://www.idp.acmealias.org`), which leads to the sign-in page
or, if you are already signed in, to My profile.

The sign-in page asks for:

- **Username or email**: either works. Anything with an `@` is treated as an email address. Upper or
  lower case does not matter.
- **Password**.

If you have set up two-step sign-in, the next page ("Confirm it's you") asks for your second factor.
After that you are sent back to the application that asked.

When an application sent you, the top of the sign-in card shows **that application's logo and name**
(for example Jellyfin's logo and "Jellyfin"), and keeps showing it on the second step, the email
confirmation and sign-up started from there. It appears only when the application and the address it
will send you back to are both registered with the idp, so check it: if it names something other than
what you meant to sign in to, stop. Signing in to My profile or the admin app shows no application.

**Sign in with a passkey** (shown below the form when your browser supports it, and if your operator
has not switched passwordless sign-in off) skips both: your device offers the passkeys it holds for
this site, you confirm with your fingerprint, face, PIN or security key, and you are signed in.

If something is wrong (unknown name, wrong password, disabled account) the page always says the same
thing; it does not reveal which part was wrong.

### Confirming your email address

If your email address has not been confirmed yet (your account was created by an administrator and
you never used the set-password link, an administrator changed your address, or the idp was just
upgraded), the sign-in does not finish after your password, second factor or passkey. The page
"Confirm your address" says that a message was sent to your address, shown shortened
(`b***@example.org`), and offers two ways:

- **Enter the code** from the message (six digits) and press **Continue**, or
- **follow the link** in the message and press **Confirm address**. In the same browser that signs
  you in at once; on another device (your phone) it confirms the address, and **Continue** on the
  first page then finishes the sign-in without a code.

The code and the link work once, for **30 minutes**; **Send a new message** sends another (at most
one per minute; only the newest works). You confirm once: afterwards you sign in as usual, until the
address changes again. Wrong codes count like wrong second-factor codes and make you wait after five.

> **Caveat:** Confirm only a message you expect. If you get one without having just signed in, do
> not press the link: someone knows your password. Tell your administrator. If the address shown is
> not yours, your administrator set a wrong one; ask them to fix it.

> **Caveat:** After five failed attempts, the idp makes you wait before the next try: one second at
> first, doubling with each further failure, up to one minute for an account name and up to fifteen
> minutes for your network address. The page says "Too many attempts. Try again in … seconds." Your
> account is never locked; wait and try again.

## Passwords

- At least **6** characters, at most 1024. No rules about digits or symbols: a long phrase is better
  than a short complicated word.
- **Forgot your password?** on the sign-in page takes your username or email and sends a link, but
  only to a **confirmed** address (see above). The link works **once**, for **30 minutes**, and only
  the newest link works. At most one email per minute is sent. The page says the same whether or not
  the account exists or its address is confirmed.
- Setting a new password through the link signs you out everywhere, ends the long-lived access of
  applications (see the caveat under Sessions), and confirms your address.
- **Change it** in My profile › Security › Password; you need your current password. Changing it signs
  out your other sessions and keeps the one you are using; applications' long-lived access ends too,
  including access granted from this browser.
- Your administrator can send you a reset link but can never see or set your password.

A new account created by an administrator has no password yet: you get an email with a link to set
one, which also confirms your address. If it expired, ask your administrator to send a new one
("Forgot your password?" sends nothing to an address that was never confirmed).

## Two-step sign-in

Two-step sign-in means that after your password you also prove you hold something: your phone or a
security key. In My profile it is under **Security › Two-step sign-in**. You can use any combination
of:

| Factor | What it is | Good for |
|---|---|---|
| **Authenticator app** (TOTP) | A six-digit code that changes every 30 seconds, from an app such as Aegis, Google Authenticator, 1Password or Bitwarden | works on any phone, no special hardware |
| **Passkeys** | A key held by your device (laptop, phone) or a security key (YubiKey etc.), unlocked with fingerprint, face or PIN | fastest; cannot be phished; can replace the password entirely |
| **Recovery codes** | Ten one-time codes, issued when you set up your first factor | the day you lose your phone |

### Setting up an authenticator app

1. My profile › Security › Two-step sign-in › Authenticator app › set up.
2. Scan the QR code with the app, or type the shown key into it.
3. Enter the code the app shows. Only after a correct code is the app switched on.

You can have one authenticator app at a time. To move to a new phone, remove it and set it up again.

### Passkeys

Add a passkey under **Passkeys**, give it a name you will recognise ("MacBook", "YubiKey blue"), and
follow your browser's prompts. You can have up to 20 and rename or remove them later. If your browser
cannot create passkeys, the section says so.

A passkey works in two ways:

- **as the second step** after your password, and
- **on its own**, with "Sign in with a passkey" on the sign-in page, without username or password.

Which passkeys are accepted, and for what, is up to your administrators, and can differ per
application: by default a passkey used with PIN, fingerprint or face works both ways, and one used
without (a security key you only touch) works as a second step but not on its own. If no passkey is
accepted at all, the Passkeys section says "Passkeys are turned off on this server." and offers no
Add; your existing passkeys stay listed and can be removed. If none of your second factors is
accepted where you are signing in, the second step says so: ask an administrator.

### Recovery codes

When you set up your **first** factor, you receive ten recovery codes. They are shown **once**; copy or
download them and keep them somewhere safe, away from your phone. Each code works once, in place of
your app or passkey at the second step. Spaces, dashes and upper/lower case do not matter when typing
one.

You can issue a new set at any time; that invalidates all old codes. The Security page shows how many
unused codes you have left.

### Rules worth knowing

- Setting up or removing a factor, and issuing recovery codes, needs a **recent sign-in**: within the
  last 15 minutes. If your sign-in is older, the page offers to sign in again and brings you back.
  Renaming a passkey does not need this.
- Setting up your **first** factor signs out your other sessions and ends applications' long-lived
  access: whoever might have been using your password elsewhere is thrown out.
- Removing your **last** factor also deletes your recovery codes, and you are back to password only.
- If you lose every factor and every recovery code, ask an administrator with `credentials` on your
  account to **remove your second factors**. You can then sign in with your password and set them up
  again.

## When an application demands more

Some applications (or the whole idp) may require two-step sign-in or specifically a passkey; see
[Sign-in policy](/docs/users/sign-in-policy/). What you see:

| Situation | What happens |
|---|---|
| You have the required factor but did not use it in this session | "Confirm it's you" asks only for the second factor (the **step-up**), not for your password again, then takes you on. "Sign in again" there starts over instead. If you signed in with a passkey alone, you are sent to the sign-in page. |
| An application requires a passkey and you have one | The second step offers **only** your passkey and says the application requires one. "Lost your passkey?" leads to My profile, where your other factors let you sort things out. |
| You signed in with a passkey without its PIN or biometric, and the application requires two-step sign-in | The sign-in page says so. Sign in with your passkey and its PIN or biometric, or with your password (and then your second factor). A security key without a PIN cannot sign in alone there (the browser may simply report that no passkey was used): set a PIN in your browser's or system's security key settings, or use your password and the key. |
| You do not have the required factor at all | A page says the application needs a second factor (or a passkey) and links to My profile › Security. Set it up there, then open the application again. |

My profile itself never demands a second factor, so you can always get in to set up what an
application needs.

## Sessions

Signing in creates a **session** in that browser. While it lasts, other applications that use the idp
let you in without asking again (unless they demand a stronger sign-in).

A session ends:

- after a period without use (by default 8 hours);
- at the latest some time after you signed in (by default 7 days), however active you are;
- when you sign out (**Sign out** asks for confirmation);
- when you end it from My profile › Security › Sessions;
- when your password is reset, or when your account is disabled or expires.

Your operator may have chosen other times than the defaults.

My profile › Security › **Sessions** lists your sessions with when they signed in, when they were last
used, the network address, and the browser and system in words ("Firefox 161 on Linux"). The one you
are using is marked **This session**. Ending another session signs that browser out; ending your own
signs you out here.

> **Caveat:** Applications that asked for long-lived access (`offline_access`, typical for mobile
> apps and sync clients) keep working after your session ends or you sign out. They stop when your
> password is reset or changed, when you set up your first second factor, when an administrator
> disables the account, or when the application itself signs out.

## My profile

My profile lives at `/profile/` and has three sections.

### My apps

The applications you may open, each a tile with the application's logo (otherwise a generic application
icon), its name and its address, opening the application in a new tab; the admin app's Overview shows
the same tiles as **My applications**. An application only appears if your
administrators gave it a start address and you are allowed to sign in to it. "No applications available." means there
is none yet; that is not an error. With more than six applications a filter field narrows the list as
you type (by name or address; <kbd>/</kbd> jumps to it, Escape clears it); "No applications match" means
the filter hides them all.

### Profile

One section: your picture on the left, your names on the right (the picture above the names on a
narrow screen). Nothing changes until you click **Edit**, and nothing is sent until **Save**;
**Cancel** discards both the picture and the names you changed.

- **Picture**: in edit mode, drag a picture onto the drop zone under it, or click the drop zone to
  choose one; **Remove picture** removes it. Any picture your browser can read will do (the dialog
  offers PNG, JPEG and WebP): the browser cuts the largest square out of its middle and scales it to
  256 × 256 before sending it, so a large photo is fine. The idp re-encodes the image, which strips
  any hidden metadata such as the location a photo was taken.
- **Names**: display name, given name, family name. You can change these yourself.
- **Username**: shown with "Only an administrator can change this." unless you have been given
  `write` on your own account, in which case you can change it here.
- **Email**: always shown with "Only an administrator can change this." My profile never changes it;
  it is changed in the admin app (by an administrator, or by you if you hold `write` on your own
  account). Beside it, **Verified** or **Not verified**: whether the address was confirmed. A
  changed address is not verified; your next sign-in asks you to confirm it.

> **Caveat:** Your picture is served at a public address (it includes your user id) to anyone who
> has that address, so that applications can show it. Do not upload a picture you would not show
> to everyone who uses those applications.

### Security

Password, Two-step sign-in (authenticator app, passkeys, recovery codes) and Sessions, as described
above.

### Administration link

If you hold any access entry in the directory, the menu under your picture and name in My profile
offers **Administration** as its first item, which opens the admin app.

## New accounts by sign-up

If your organisation lets people register themselves, the sign-in page shows "No account? Create one".
See [Self sign-up](/docs/users/self-sign-up/) for what happens next.
