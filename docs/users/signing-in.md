---
title: "Signing in and My profile"
description: "For everyone who signs in: passwords, two-step sign-in, passkeys, recovery codes, sessions and the My profile app."
order: 6
---

## Signing in

You usually arrive at the sign-in page because an application sent you there. You can also open the
idp's address directly (for example `https://www.idp.acmealias.org`), which leads to the sign-in page
or, if you are already signed in, to My profile.

Signing in takes two pages:

1. **Username or email**: either works. Anything with an `@` is treated as an email address. Upper or
   lower case does not matter. Press **Continue**.
2. **Enter your password**: the name you typed sits at the top of the card, with its first letter in a
   circle and a ‹ in front; press it to go back and type another (screen readers call it "Not alice?"). Your password manager fills the password for that name. **Forgot your password?** is here.
   (An account with no password yet gets **Check your email** here instead; see
   [Codes by email](#codes-by-email).)

The second page looks the same for every name, whether or not an account has it: a wrong name only
shows when the password is refused. The first page can be sent 30 times a minute from one network
address; after that it says "Too many attempts" until the minute is over. The name is remembered for
15 minutes; after that the second page sends you back to the first.

If you have set up two-step sign-in, the next page ("Confirm it's you") asks for your second factor,
**at every sign-in**, also where neither the idp nor the application requires one: once you hold a
factor, your password alone never gets you in. You pick one of the factors you hold. If the
application needs something you do not have yet, the sign-in then asks you to **add it** (see
[Adding a factor while signing in](#adding-a-factor-while-signing-in)). After that you are sent back
to the application that asked.

When an application sent you, the top of the sign-in card shows **that application's logo and name**
(for example Jellyfin's logo and "Jellyfin"), and keeps showing it on the second step, the code
page and sign-up started from there. It appears only when the application and the address it
will send you back to are both registered with the idp, so check it: if it names something other than
what you meant to sign in to, stop. Signing in to My profile or the admin app shows no application.

**Sign in with a passkey** (shown below the form on both pages when your browser supports it, and
only if your administrators let passkeys sign in on their own; it is off unless switched on) skips
the password and the second step: your device offers the passkeys it holds for this site, you
confirm with your fingerprint, face or PIN, and you are signed in.

If something is wrong (unknown name, wrong password, disabled account) the page always says the same
thing; it does not reveal which part was wrong.

### Language

The sign-in pages and the idp's emails are in **English**, **German** (Deutsch), **Spanish**
(Español), **French** (Français), **Japanese** (日本語), **Korean** (한국어) or **Simplified Chinese**
(简体中文). In the top bar,
every page shows its language in that language's own name; it opens a list of all languages, each in
its own name, the current one ticked. It works without script, by keyboard as well. Picking one
shows the same page in that language; a link that carries `lang=de` or `lang=en` does the same.

**This browser decides the pages, your account decides the emails.** Without a pick, a browser gets
the language its own settings ask for (`Accept-Language`), else the idp's default. A pick that
differs from that is kept in this browser for a year (a cookie, `__Host-idp_lang`); picking the
language the browser would get anyway removes the cookie, so the browser follows its settings again.
For example, with a browser set to English: picking Deutsch keeps a cookie, picking English again
deletes it. With a browser set to Catalan, which the idp does not offer, the default (English) is
what the browser gets: picking English keeps nothing, picking Deutsch keeps a cookie.
A browser set to Traditional Chinese (Taiwan, Hong Kong) does not get Simplified Chinese: it gets
the next language its settings name, else the default.

Without a pick, a page follows what the application asked for (`ui_locales`), then your browser's
settings, then the idp's default. When you finish signing in after a pick, the picked language becomes
**your language**: your later emails are written in it. (Picking the language your browser gets anyway
leaves no cookie, so it does not change your language at sign-in; choose it in My profile for that.) Your language does not decide pages: another
browser shows them in its own pick or settings. Names you type, application names and your
administrators' own texts (the heading and message of a theme) are shown as they were written. Codes
look the same in every language.

My profile and the admin app speak the same languages and start in the same one: this browser's pick,
else its settings, else the default. Their top bars have the same language menu; choosing there
switches the app at once, makes the choice your language (for your emails) and keeps it as this
browser's pick in the same way, so the sign-in pages follow it. (With the admin app on its own host,
the pick there is that host's; the sign-in pages keep the pick made on them.)

### Light or dark

The sign-in pages follow your system's light or dark setting. The round button in the top bar,
beside the language menu, switches them: a moon for **Dark mode**, a sun for **Light mode**. The
choice is kept in this browser and shared with My profile's **Dark mode** / **Light mode** in the
account menu, so choosing in either changes both. (With the admin app on its own host, its choice
is that host's.) In a browser that runs no scripts the button is not shown and the pages follow the
system.

### Codes by email

Some sign-ins send a **code** to your email address, eight letters and digits such as `kp7m-x2ae`
(it always starts with a letter, so it is never mistaken for an authenticator app's six digits), and
show **Check your email** with two boxes for it; pasting the whole code works:

- your account has **no password yet** (see [New accounts](#new-accounts-created-by-an-administrator));
- you pressed **Forgot your password?** (see [Passwords](#passwords));
- your address has not been **confirmed** yet (below);
- you are about to add your **first** second factor after signing in with your password alone, you
  used a **recovery code**, or you chose **Email me a code instead** (see [Adding a factor while signing in](#adding-a-factor-while-signing-in)).

The code is valid for **10 minutes**, works once, and only in the browser that asked for it: a code
from a sign-in started elsewhere is not accepted. The page says only "Check your email", with the name
you typed at the top: you just did what sent the code. It never shows the address, and only a refused
code mentions the 10 minutes.
**Send a new code** sends another (at most one per minute and a few a day; only the newest works).
The page says the same whether or not a mail went out: "If we can reach your address, a new code is
on its way. Use the newest one." No mail? Check your spam folder. After five wrong entries the code stops working; ask for a new one. The mail has no link, only
the code ("Someone asked to sign in as you … Your code is …").

### Confirming your email address

If your email address has not been confirmed yet (an administrator created your account or changed
your address, or the idp was just upgraded), the sign-in does not finish after your password and
second factor. **Check your email** asks for the code just mailed to your address; a correct code
confirms the address and signs you in. You confirm once: afterwards you sign in as usual, until the
address changes again. Signing in with a mailed code (no password yet, or "Forgot your password?")
confirms the address as well.

> **Caveat:** Enter only a code you asked for. If you get a code without having just signed in,
> someone typed your name, or (for a confirmation code) knows your password: tell your administrator.
> Never pass a code on to anyone.

> **Caveat:** After five failed attempts, the idp makes you wait before the next try: one second at
> first, doubling with each further failure, up to one minute for an account name and up to fifteen
> minutes for your network address. The page says "Too many attempts. Try again in … seconds." Your
> account is never locked; wait and try again.

## Passwords

- At least **8** characters, at most 1024, and not your username, your email address or the part of
  it before the `@` (in any mix of upper and lower case). No rules about digits or symbols and no list
  of forbidden passwords: a long phrase is better than a short complicated word. The rules are shown
  above the field before you type. A shorter password set before these rules keeps working until you
  change it.
- **Forgot your password?** on the password page mails a code (see
  [Codes by email](#codes-by-email)), but only to a **confirmed** address. The page says the same
  whether or not the account exists or its address is confirmed. After the code, if you have set up
  two-step sign-in, you confirm with your second factor first; then **Choose a password**, and you
  are signed in and taken on to the application that asked.
- Setting a new password this way signs out your other sessions, ends the long-lived access of
  applications (see the caveat under Sessions), and you get a mail "Your sign-in settings changed".
- **Change it** with My profile › Security › **Change password**: it runs the sign-in for your account
  (your current password, your second factor if you have one), then **Choose a password**, and brings
  you back. It signs out your other sessions; applications' long-lived access ends too, including
  access granted from this browser. You get the same "Your sign-in settings changed" mail.
- Your administrator can never see or set your password.

### New accounts created by an administrator

A new account created by an administrator has no password yet. You get a mail "Welcome to …: your account is ready"
telling you where to sign in; it contains no link to click with a secret in it. Sign in with your
username or address: instead of the password page you get **Check your email**, enter the code, then
**Choose a password** (your username sits at the top of the card; the rule, "At least 8 characters. Not your name or email.", under the field) and you are signed in. This
also confirms your address. Codes go to an unconfirmed address only for **7 days** after your
administrator set it; after that, ask them to use **Send sign-in**, which sends the mail again and
opens another 7 days.

## Adding a factor while signing in

What the idp or the application you sign in to requires (a second factor, a passkey, or a passkey
with PIN or biometric; see [Sign-in policy](/docs/users/sign-in-policy/)) is added **during the
sign-in**, after you have proved everything you already hold: your password (or a mailed code), then
your authenticator or passkey if you have one. Only then does **Set up two-step sign-in** (or **Add a
passkey**) offer what is missing, only the methods that count for that application:

1. **Add an authenticator app**: scan the QR code (or "Can't scan? Show the key", shown in groups of
   four letters; type them with or without the spaces), enter the code the
   app shows, **Continue**. A mistyped code keeps the same QR code: just enter the app's current code.
   Only after 5 minutes does the page show a new QR code, and says so: delete the entry you added in
   your app and scan the new one.
2. **Add a passkey**: give it a name ("YubiKey 5"), **Add a passkey**, follow your browser.
3. If it is your **first** second factor, **Save your recovery codes** shows ten codes once. **Copy**
   them (or select them) somewhere safe, tick **Yes, I stored these safely**, then **I saved them**.

Where your administrators allow codes by mail, the application does not refuse them, and you hold
**nothing that counts** for that application (no factor at all, or only one it does not accept, for
example an authenticator app where only passkeys count), **Email me a code instead** beside those
choices mails you a code; typing it finishes this sign-in without adding anything, and your
next sign-in offers the same choice again. It is never offered when you hold a factor that counts:
that factor is asked instead.
If this sign-in already mailed you a code that you typed less than 5 minutes ago (the code for an
account without a password, or the one confirming your address), that code counts instead: the
sign-in simply finishes, without a second mail. It does not count once you have picked an
authenticator app or a passkey.

Before anything is added, **Check your email** may ask for a code: when your address is not confirmed,
when you signed in with your password alone and are adding your first second factor, or after you
used a recovery code. While **Email me a code instead** is among the choices, that confirm code is
sent only once you pick an authenticator app or a passkey. A sign-in that already used a mailed code
does not ask again.

Every factor added signs out your other sessions, ends applications' long-lived access, and mails
you "Your sign-in settings changed". A thief who has only your password stops at your second factor
or at the mailed code; they cannot add a passkey of their own.

### When you can't sign in to an application

If the application needs a second factor, you do not have one that counts there, and the sign-in has
nothing it could offer you to add (no method the application and the idp both accept, no code by mail
for you), the sign-in stops on a short page: **Can't sign in to GitLab** (the application's name),
with **Back to sign-in**. You are not signed in. Nothing you do in the sign-in changes this: ask an
administrator. Other applications may still let you in.

**Lost your phone or key?** Use a recovery code at "Confirm it's you". After the mailed code the
sign-in offers to set up your new phone or key; **Skip, sign me in** skips it when the idp does not require one (**Stop signing in** ends the sign-in instead). A new
authenticator app replaces the old one. A lost passkey is never removed for you: remove it in My
profile.

**Adding on purpose.** A link `/login?enrol=password` (My profile's **Change password**),
`…?enrol=passkey` or `…?enrol=second-factor` (the page an application shows when it needs more than
your sign-in has) runs the same sign-in for your own account: the page says what it is for ("Change your password", "Confirm it's
you"), shows your name with **Cancel**, asks your password and second factor, then sets the new password or adds the factor, and
takes you back. `…?enrol=proof` adds nothing: it only proves your second factor again. Opening the
link changes nothing until you continue. My profile adds second factors too ([Two-step
sign-in](#two-step-sign-in)).

## Two-step sign-in

Two-step sign-in means that after your password you also prove you hold something: your phone or a
security key. My profile › Security lists what you have, one band each (Password, Authenticator
app, Passkeys, Recovery codes): **+** adds, the trash can removes, the recycle icon issues new
recovery codes. Each opens a small form right under it. A sign-in also asks you to add one when it
needs it ([Adding a factor while signing in](#adding-a-factor-while-signing-in)). You can use any
combination of:

**Confirm it's you.** Adding, removing and new recovery codes need a proof from the last 5 minutes;
signing in counts. Otherwise the form asks for it first: with both an authenticator app and a
passkey, the one you are *not* changing (removing the app asks for your passkey), with a link to use
the other; with neither, a code mailed to you. Your **first** second factor always takes that mailed
code, even right after signing in: whoever has only your password cannot bind a factor of their own
to your account in My profile. When your browser takes over for a passkey, a panel
"Use your passkey" covers the page until it answers; **Cancel** there cancels the browser's prompt.

| Factor | What it is | Good for |
|---|---|---|
| **Authenticator app** (TOTP) | A six-digit code that changes every 30 seconds, from an app such as Aegis, Google Authenticator, 1Password or Bitwarden | works on any phone, no special hardware |
| **Passkeys** | A key held by your device (laptop, phone) or a security key (YubiKey etc.), unlocked with fingerprint, face or PIN | fastest; cannot be phished; where allowed, can replace the password entirely |
| **Recovery codes** | Ten one-time codes, issued when you add your first second factor | the day you lose your phone |

### Authenticator app

Press **+** under Authenticator app in My profile (or follow the sign-in when it asks): scan the QR
code with your app and enter the code it shows, one digit per box (pasting the whole code works). You can
have one authenticator app at a time. For a
new phone, remove the old one in My profile and add the new one (or use a recovery code at the
second step: the sign-in then offers a replacement right away).

### Passkeys

Press **+** under Passkeys in My profile (or follow the sign-in when it asks): give it a name you
will recognise ("MacBook", "YubiKey blue") and answer your browser's prompts. You can have up to 20
and remove them in My profile.

When a passkey is asked as your second step, your browser is asked for its PIN, fingerprint or face
where the passkey has one ("preferred"); a security key without a PIN is simply touched. Where an
application accepts only a passkey with PIN or biometric, adding a passkey for it insists on that.

Each passkey's line says what it counts as: **two factors** when it has answered with its PIN,
fingerprint or face (it can sign in on its own, where your administrators allow that), **second
factor** when it has only been touched so far. While passkeys may sign in on their own, a key you only
touch says "To sign in with this key alone, give it a PIN."

A passkey works in two ways:

- **as the second step** after your password, always, and
- **on its own**, with "Sign in with a passkey" on the sign-in page, without username or password,
  only if your administrators let passkeys sign in on their own, and only with its PIN, fingerprint
  or face. A security key you only touch never signs in on its own.

### Recovery codes

When you add your **first** second factor, you receive ten recovery codes. They are shown **once**;
copy (or, in My profile, download) them and keep them somewhere safe, away from your phone. The page
lets you go on only once you tick **Yes, I stored these safely**. Each code works once, in
place of your app or passkey at the second step. Spaces, dashes and upper/lower case do not matter
when typing one.

**New set** in My profile › Security issues ten new codes and invalidates all old ones. The line shows
how many unused codes you have left.

### Removing, and "Confirm it's you"

- Removing a factor, and a new set of recovery codes, needs your **second factor used within the
  last 5 minutes** (a recovery code counts together with the mailed code that follows it). Otherwise
  **Remove** shows "Confirm it's you first: your passkey or authenticator code." and a **Confirm it's
  you** link: it runs the sign-in for your account, asks your password and second factor, and brings
  you back to Security, where you then have 5 minutes. Renaming a passkey needs no proof.
- If you remove the last factor of a method the idp has switched on (for example your only
  authenticator app), the button says "Your next sign-in to an application asks you to add one."
- Every removal signs out your other sessions, ends applications' long-lived access, and mails you
  "Your sign-in settings changed". The session you removed it from stays.
- Removing your **last** second factor also deletes your recovery codes.
- If you lose every factor and every recovery code, ask an administrator with `credentials` on your
  account to **remove your second factors**. Your next sign-in then asks you to add one, if the idp
  requires it.

## When an application demands more

The idp may require two-step sign-in everywhere, and each application may ask for more on top: a
second factor where the idp asks none, only a passkey, or a passkey with PIN or biometric; see
[Sign-in policy](/docs/users/sign-in-policy/). The admin app always requires a second factor. What
you see:

| Situation | What happens |
|---|---|
| You have the required factor but did not use it in this session | "Confirm it's you" asks only for the second factor (the **step-up**), not for your password again, then takes you on. "Sign in again" there starts over instead. |
| A passkey is required and you have one | The second step offers **only** your passkey (and your recovery codes, if any remain) and says "Only a passkey is accepted here." If you lost your passkey, use a recovery code there, then add a new passkey in the same sign-in. |
| The application does not accept the factor you hold (its method was switched off, or the application counts only another one) | The second step still asks for it (a factor you hold is never skipped), then asks you to add one that counts there. |
| A passkey with PIN or biometric is required, and yours is a security key you only touch | The touch is accepted as the factor you hold; the sign-in then asks you to add a passkey that answers with PIN, fingerprint or face (or an authenticator app, where that counts). |
| You hold nothing that counts there, and codes by mail are allowed for it | After your password, **Email me a code instead** appears beside "Add an authenticator app" and "Add a passkey". The code (at most one per 30 seconds, 30 a day) counts as your second factor for this sign-in. A code you typed in this sign-in less than 5 minutes ago counts the same way, so no second mail is sent. |
| You do not have the required factor at all | When you sign in, the sign-in asks you to add it before taking you on. Already signed in, a page says a second factor (or a passkey) is needed, with a link that runs the sign-in for your account and adds it. |
| Nothing you could add would count there | **Can't sign in to …**, see [above](#when-you-cant-sign-in-to-an-application). |

**My profile** follows the idp's own setting, not any application's. Where the idp requires a second
factor, signing in to My profile asks you to add one if you have none; where it does not, a password
gets you in. If the setting was raised after you signed in, My profile sends you to sign in again
(your applications keep working until they ask themselves). My profile adds no factor itself: the
sign-in does.

## Sessions

A sign-in is for **one application**: My profile, the admin app, or one of the applications that use
the idp. Signing in creates a **session** for that application in that browser. Another application
asks you to sign in again, even while My profile is open in the next tab. A morning in one browser:

| You | What you see |
|---|---|
| open My profile | the sign-in page; then My profile |
| open the wiki from My apps | the sign-in page, with the wiki's name on it; then the wiki |
| the wiki refreshes its access in the background | nothing |
| open Grafana from the wiki | the sign-in page for Grafana |
| sign out in the wiki | "Sign out of Wiki?"; My profile and Grafana stay signed in |

This is on purpose: signing in to change your picture does not sign you in to everything else, unless
you tick **Remember me** (next section).

A session ends:

- after a period without use of *that* application (by default 8 hours): each application's session
  idles on its own, however busy you are in another;
- at the latest some time after you signed in (by default 7 days), however active you are;
- when you sign out of that application (**Sign out** asks "Sign out of …?"); the browser's other
  sessions stay;
- when you end it from My profile › Security › Sign-ins;
- when someone else signs in in the same browser: every session of yours in that browser ends;
- when a new password is set, or a factor is added or removed (the session it was done in stays
  signed in; that browser's other applications sign out too), or when your account is disabled or
  expires.

Your operator may have chosen other times than the defaults.

> **Shared computer:** signing out ends one application. To leave nothing behind, sign out of each,
> or close the browser.

### Remember me

Below the password field there is a **Remember me** box (also on the first page, and on the page where
you choose a new password). Tick it, and this browser remembers your sign-in for **30 days after you
last used it**: the wiki, Grafana or My profile then open without asking, for as long as you keep
coming back within a month. The same month with the box ticked:

| You | What you see |
|---|---|
| open My profile, sign in with Remember me ticked | the sign-in page; then My profile |
| close the browser, open it again, open the wiki | a short "Sign in" page with your name, then the wiki |
| open the admin app | the sign-in page with your name on a card: press it to continue |
| nothing for 31 days | the sign-in page; the browser forgot you |
| take the laptop to a café you have not signed in from before | the sign-in page and an email (below) |

What it remembers is **one browser on one computer**: when you tick the box, the browser makes a new
key that never leaves it (WebCrypto, kept in the browser's site storage). The page appears only where
the browser can keep such a key; without JavaScript, or in a browser that refuses site storage, there
is no box.

Malware can copy a whole browser profile, key included, to another computer. So when you tick the box
the page also takes a fingerprint of this computer: the number of processor cores, the operating
system, the graphics card and the time zone. Only a hash of them is sent, and the idp stores only a
keyed hash of that hash. Each time the browser continues without asking, the fingerprint must be the
same, and you must come from a **network you signed in from** in the last 14 days (the network is the
first three parts of your IPv4 address, or the first three groups of your IPv6 address; it is stored
only as a keyed hash too). If either differs, the browser forgets you, you sign in once more (which
makes that network known), and you get an email saying so. That happens naturally after a trip to
another time zone, on a new computer, on a laptop switching to its other graphics card, or on the first
visit to a network within 14 days. If you did not expect the email, someone may have a copy of your
browser: change your password (or, if you sign in with a passkey only, ask your administrator to end
your sign-ins). Whatever you sign in with counts again when the browser remembers you: a sign-in with your
password and authenticator app opens applications that need both. A code by email is not remembered.

The sign-in page of a remembered browser shows only your name on a **card**:

- **press the card** to continue as you;
- **×** beside it forgets you on this browser: the browser stops remembering you, and every
  application you are signed in to in this browser signs out;
- **Use a different account** under it opens the usual sign-in form, without the card, to sign in as
  someone else (with Remember me ticked, the browser then remembers that person instead of you).

The page continues by itself, without the card, when an application sent you and nothing speaks
against it. It shows the card instead:

- for the admin app, always;
- for an application that asks which account to use: the account choice (next section);
- after you signed out (of an application or of My profile), so that signing out does not sign you
  straight back in;
- when someone else is signed in in this browser, or you are already signed in to that application;
- when the application asks for a fresh sign-in (it says "sign in again" in its own way), or for a
  sign-in more recent than yours; pressing the card then asks for your password;
- for My profile, when the server requires more than you signed in with: pressing the card then asks
  for your password;
- when this network address tried too often in the last minute.

Your browser forgets you, and the next sign-in asks for your password again, when: you press × or
**Forget this browser**; 30 days pass without use; the computer or the network looks different (you
get an email); your password is changed or a factor is added or removed in another browser (the
browser where you made the change keeps remembering you, and only the network it was made from stays
known); your account is disabled or expires; you clear the browser's site data (cookies or storage)
for the idp.

While the email address of your account is not confirmed, the browser stays remembered but does not
let you in by itself: the sign-in page shows your card, and pressing it asks for your password and a
code by email, which confirms the address.

> **Shared computer:** do not tick Remember me. If you did, press × on the sign-in page, or
> **Forget this browser** in My profile, before you leave.

My profile › Security › **Sign-ins** lists your sessions, one per application and browser, each named
by its application ("My profile", "Administration", an application's name), with the browser and
system in words ("Firefox 161 on Linux"), the network address, and when it signed in and was last
used. Those of the browser you are using are marked **This browser**. **End** signs that application
out in that browser; ending My profile's session of this browser signs you out here.

Above them, one **Remembered** entry for each browser that remembers you, with the browser and
system and the date it forgets you if unused. **Forget this browser** on this browser's entry works
like × on the sign-in page; **Forget** on another browser's makes that browser ask for your password
next time.

> **Caveat:** Applications that asked for long-lived access (`offline_access`, typical for mobile
> apps and sync clients) keep working after their session runs out. Signing out of the application,
> or ending its entry in Sign-ins, ends the long-lived access made in that session too. It also stops
> when a new password is set, when a factor is added or removed, or when an administrator disables
> the account.

### Applications that ask which account

Some applications are set to **ask every time** (an administrator's choice, or the application asks
for it itself). There the idp does not sign you in by itself, even when your browser remembers you or
you are already signed in to that application: it shows the **account choice**, the application's name
and one card per account this browser can continue as, then a dashed card **+ Another account**.

| Your browser holds | The account choice shows |
|---|---|
| alice remembered | alice's card with its ×, + Another account |
| alice remembered, deploy-bot signed in to this application | alice's card with its ×, deploy-bot's card, + Another account |
| nobody remembered, bob signed in to this application | bob's card, + Another account |
| nothing for this application (nobody remembered, or signed in elsewhere only) | no choice: the sign-in page |

- **Press a card** to continue as that account. alice's card resumes their remembered sign-in (or uses
  their session for this application); the card of the account signed in to this application uses that
  session. If the application needs more (a second factor, a fresh sign-in), that follows as usual.
- **+ Another account** opens the sign-in page for this application without any card, with **Back** at
  the top to return to the choice. Sign in as anyone:
  - without **Remember me**, the new sign-in is for this application only; the remembered account
    (alice) stays remembered and is offered again next time;
  - with **Remember me** ticked, the new account becomes the browser's remembered one and alice's
    ends.
- **×** forgets the remembered account, as on the sign-in page.

You choose once per visit: after your choice, the second factor, an enrolment or "Confirm it's you"
follow without asking again. The next time the application sends you to the idp, it asks again.

One person per browser still holds: choosing another account ends the first account's sessions in
this browser **when the new sign-in completes** (not when you open + Another account). Back in the
wiki, alice then sees their card instead of the wiki; pressing it signs them back in, and ends the other
account's sessions in turn.

> The account choice guards against **mistakes** (continuing as yourself where you meant the service
> account), not against another person at the same browser: anybody at your unlocked browser can press
> your card. Against that, **Sign out** and **×** are the tools, as before.

### Allowing an application

The first time you sign in to an application that asks for consent, the idp shows, after the sign-in
and before handing you over: the application's name at the top, an arrow, your own card, and one row
per thing the application will get:

| Row | The application gets |
|---|---|
| Name | your display name, username, given and family name, and your picture |
| Email | your email address and whether it is confirmed |
| Groups | the groups of yours it lists |
| Stay signed in | a token that keeps you signed in to it while you are away |

Every application also gets your permanent id, which the card stands for. **Allow** sends you on and
remembers your answer for this application, on every device; **Deny** sends you back to the
application, which is told you refused, and remembers nothing.

- You are asked again only when the application wants more than you allowed before, or asks to be
  allowed again.
- If the card shows somebody else (a shared browser), use **Sign out** in the menu at the top.
- Applications your administrators set to *implicit consent* (usually the ones they run for you)
  never ask.
- Take an answer back under [Allowed apps](#allowed-apps).

### Signing in on a device

A device without a browser of its own (a command-line tool such as `kubectl`, a TV) signs you in
through a browser on your phone or laptop:

1. The device shows a code of eight letters, `KDRT-WQPL`, and the address
   `https://www.idp.acmealias.org/device`. Some show a link or QR code that fills the code in for you.
2. Open the address, type the code and press **Continue**. Upper or lower case and the dash do not
   matter. A code is valid for 10 minutes; after a few wrong codes the page makes you wait.
3. Sign in as usual, for that application, if you are not signed in to it yet.
4. The confirmation names the application, your account and what it gets, and asks you to allow it:
   *Only allow this if you started it yourself, just now, on a device in front of you.* **Allow** signs
   the device in; **Deny** tells it you refused.

Never allow a device sign-in somebody else asked you to finish ("IT here, please enter this code"):
whoever started it gets your account on their device. The confirmation opens only in the browser
that entered the code; a link to it sent by someone else leads to the empty code page.

A device that asked to stay signed in (`offline_access`) keeps its sign-in after you sign out in the browser
you confirmed it in, and after you close that browser. It keeps working until it is not used for 90 days, or a
year has passed since it was allowed, whichever comes first. You see it under **Device sign-ins** in
Security in My profile, with the day it was allowed and last used, and you end it there with **End device
sign-in**; the device must then sign in again with a new code. Changing your password, or having an
administrator disable your account, ends every device sign-in too. A device that did not ask to stay signed in
ends with the browser session in which you allowed it.

## My profile

My profile lives at `/profile/` and has four sections: My apps, Groups, Profile and Security.

### My apps

The applications you may open, each a tile with the application's logo (otherwise a generic application
icon), its name and its address, opening the application in a new tab; the admin app's Overview shows
the same tiles as **My applications**. An application only appears if your
administrators gave it a start address and you are allowed to sign in to it. "No applications available." means there
is none yet; that is not an error. With more than six applications a filter field narrows the list as
you type (by name or address; <kbd>/</kbd> jumps to it, Escape clears it); "No applications match" means
the filter hides them all.

### Groups

Two tabs under the heading, each a list with a search field (by name or description), page buttons and a
page size (10 at first), like the admin app's lists. Each group shows its icon, its name, the folders it lives in and its
description.

- **Your groups** (`/profile/groups/mine`, the default): the groups you are a member of, each with
  "Expires 2027-01-31" when the membership ends. Where it ends, **Request extension** asks for more time,
  with an optional reason (up to 200 characters). Whoever may change that group's members decides and picks
  the new end date; you get an email either way. While it waits the group shows **Extension requested** and
  **Withdraw**.
- **Available groups** (`/profile/groups/available`): the groups you may see but are not in. Which ones you
  see is decided by your administrators' access rules (you need `read` on the group). **Apply** asks to join,
  with an optional reason; the group then shows **Requested** and **Withdraw**.

One open request per group. A request disappears when it is decided, when you withdraw it, or when an
administrator adds or renews you in the group directly. Your reason is shown to the people who decide,
in the admin app; it is never put into an email.

### Profile

One card: your picture on the left, your names on the right (the picture above the names on a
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

**How you sign in** lists what you hold, one line each with what it counts as: your password
(**Change password**), your authenticator app, each passkey, and how many recovery codes are left.
There is nothing to add here: second factors are added when a sign-in asks for one. **Change
password** is a link into the sign-in; My profile itself only removes, renames passkeys and issues new
recovery codes (see [Removing, and "Confirm it's you"](#removing-and-confirm-its-you)). Below that,
your **Sign-ins**, as described above.

#### Allowed apps

The applications you allowed on the [consent page](#allowing-an-application), each with its logo, its
name, an icon for each thing it gets (hover or a screen reader names them) and the date of your
latest Allow that added something. **Revoke**, after a confirmation, takes the answer back: the
application's sign-ins (and its refresh tokens) end at once, on every device, and the next time it
sends you to the idp it asks again. Your sign-in at the idp itself stays (see **Sign-ins** to end
that). Applications that never ask are not listed.

### Administration link

If you hold any access entry in the directory, the menu under your picture and name in My profile
offers **Administration** as its first item, which opens the admin app.

## New accounts by sign-up

If your organisation lets people register themselves, the sign-in page shows "Create account".
The form asks only your username, email address and display name, and mails you a link valid for 24
hours. The link creates the account and continues as a sign-in: **Choose a password**, then what the
idp requires (see [Adding a factor while signing in](#adding-a-factor-while-signing-in)). See
[Self sign-up](/docs/users/self-sign-up/) for the details and for approval.
