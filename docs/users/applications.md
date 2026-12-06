---
title: "Applications (clients)"
description: "Registering applications: public and confidential clients, redirect URIs, grant types, the groups claim, lifetimes and who may sign in."
order: 5
---

## What a client is

A **client** is an application that signs its users in through the idp, using OpenID Connect: a wiki,
a CRM, a single-page app, a command-line tool, a nightly job. In the admin app you find them under
**Clients**; each one has a page with the tabs Attributes, Access, Theming, Sign-in and Audit.

The developers of the application need four things from you: the idp's address (the **issuer**, for
example `https://www.idp.acmealias.org`; applications find everything else at
`/.well-known/openid-configuration` under it), the **client id**, the **secret** for a confidential
client, and the confirmation that their **redirect URI** is registered.

## Creating a client

**Clients › New client** asks for three things, two of which can never change:

| Field | Can change later? | Notes |
|---|---|---|
| Client id | no | 1–64 characters: lowercase letters, digits, `.`, `_`, `-`; starts with a letter or digit. Unique in the whole directory. `idp-admin` is reserved. |
| Display name | yes | Shown in My apps and in the admin app. |
| Public or confidential | no | See below. |

Everything else is set on the client's page afterwards. A freshly created client has no redirect URIs
and **admits nobody**, so it cannot be used until you complete it.

## Public or confidential

| | Confidential | Public |
|---|---|---|
| Typical application | a server-side web app (wiki, CRM, Grafana) that can keep a secret | a single-page app in the browser, a mobile or desktop app, a CLI |
| Authenticates to the idp with | client id and secret | client id alone |
| Can use `client_credentials` | yes | no |
| Can introspect tokens | yes | no |

Both kinds must use **PKCE** (the `S256` method) on every sign-in; the idp refuses an authorization
request without it. That makes public clients safe without a secret.

Because the choice cannot be changed, getting it wrong means creating a new client with a new client
id and moving the configuration over.

## Settings on the Attributes tab

The settings are grouped under **Identity**, **URLs**, **Protocol** and **Lifetimes**.

### URLs

| Setting | Meaning |
|---|---|
| Launch URL | Where **My apps** in My profile opens the application. Empty: the application is not listed in My apps. |
| Redirect URIs | Where the idp may send the browser back after sign-in. Compared **exactly**, character for character. |
| Post-logout redirect URIs | Where the idp may send the browser after the application signs the user out through the idp. |

Every URL must be absolute, without a `#fragment`, and use `https`, except that `http` is allowed for
`localhost` and loopback addresses (`http://localhost:8080/callback` for development). There are no
wildcards: `https://wiki.acmealias.org/*` is not a pattern. At most 20 URIs per list.

> **Caveat:** A client without redirect URIs is accepted, but nobody can sign in to it: every
> authorization request ends on an error page. The same happens after a typo in the URI, or when the
> application sends `https://wiki.acmealias.org/callback/` and you registered it without the slash.

### Protocol

**Grant types** say how the client may obtain tokens, one switch each in a single row:

| Grant type | Use | Requires |
|---|---|---|
| `authorization_code` | Users sign in in the browser; the usual case. | — |
| `refresh_token` | The application can renew tokens without sending the user back to the idp. | `authorization_code` |
| `client_credentials` | A machine signs in as itself, no user involved (a backup job calling an API). The token's subject is the client. | a confidential client |

A client must have at least one grant type.

The row also shows **Device flow** (the OAuth device authorization grant), always disabled: the idp does
not support it. On a public client, `client_credentials` is shown disabled.

**Groups claim**: when the client asks for the `groups` scope, the idp can include a `groups` claim
listing the user's groups. Two settings, in one field:

- **Send groups claim** (on by default): off means no `groups` claim at all, even when asked for.
- **Groups format**: `Name` (`wiki-editors`) or `Path` (`/staff/wiki-editors`, the folders plus the
  group's name).

The claim only ever lists groups that are also listed under **Who may sign in** on this client, and
only memberships that have not expired. If `alice` is in `wiki-editors` and `oncall`, and the wiki
lists the folder `staff` and the group `wiki-editors`, the wiki receives `["wiki-editors"]`. Listing a
folder adds no groups to the claim.

> **Caveat:** To send a group to an application, you must list it as a principal, which also admits
> its members. You cannot send a group "for information only" without letting its members sign in.

### What the application learns about a user

The claims are fixed per scope; there is no per-client mapping.

| Scope | Claims |
|---|---|
| `openid` (required) | `sub`, the user's permanent id (a UUID; it does not change when the username does) |
| `profile` | `name`, `preferred_username` (the username), `given_name` and `family_name` when set, `picture` (URL of the avatar) when the user has one |
| `email` | `email`, `email_verified` (`true` only once the current address was confirmed: by sign-up, or by a code mailed at sign-in; `false` again after it changes) |
| `groups` | `groups`, as above |
| `offline_access` | no claim; asks for a long-lived refresh token (only when the client is allowed `refresh_token`) |

Unknown scopes are ignored. Tokens also say **how** the user signed in: `amr` (for example
`["pwd","otp","mfa"]`, `["pwd","mail"]` or `["hwk","mfa"]`) and `acr`: `mfa` when the sign-in used a
second factor that the [sign-in setting](/docs/users/sign-in-policy/) counts now, or a passkey alone,
otherwise `pwd`.

How users must sign in is one setting for the whole server; a client has no sign-in setting of its
own. An application that needs a second factor even while the server has every second factor switched
off sends `acr_values=mfa` (anywhere in the space-separated list); the idp then asks the user for a
second factor they hold (or sends them to set one up). No other value is honoured. If every second
factor and "Passkey alone" are off, such a request is answered `error=access_denied` ("no second
factor is enabled on this server") without the user seeing anything.

> **Caveat:** The request travels through the user's browser, so a user can remove `acr_values`
> from it. An application that needs a second factor **must check `acr` in the ID token** itself
> and refuse anything but `mfa`. Note also that `mfa` may rest on a mailbox while "Code by mail" is
> on: the code is mailed, and whoever controls the mailbox can also set a new password with "Forgot
> your password?". An application that needs a factor on a device checks `amr` for `otp` or `hwk`.

### Lifetimes

All four are in seconds; leave empty for the default.

| Setting | Default | Allowed | Meaning |
|---|---|---|---|
| Access token | 300 (5 min) | 60 – 3600 | How long an access token and ID token stay valid. |
| Online session | 28800 (8 h) | 300 – 86400 | How long a refresh token works when the app did **not** ask for `offline_access`. It also ends when the user's idp session ends (sign-out, idle timeout). |
| Offline idle | 2592000 (30 d) | 3600 – 7776000 | With `offline_access`: a refresh token unused for this long expires. |
| Offline maximum | 7776000 (90 d) | offline idle – 31536000 | With `offline_access`: the hard limit after the first sign-in, however often it is refreshed. |

A refresh token is single-use: every refresh returns a new one. If an old one is presented again,
the idp assumes it was stolen and revokes the whole sign-in.

## Who may sign in

A client admits **exactly** the principals in its **Who may sign in** list:

- a **user** listed by name;
- the **members of a group** listed (memberships that have not expired);
- the **users sitting in a folder listed, or in any folder below it**.

Only active users are ever admitted. An empty list admits **nobody**; this is the state of every new
client, and the list says "Nobody may sign in to … yet".

| Wiki's list | alice (`staff/engineering`, in `wiki-editors`) | zoe (`contractors`, in `wiki-editors`) | yusuf (`contractors`) |
|---|---|---|---|
| folder `staff`, group `wiki-editors` | admitted (folder) | admitted (group) | refused |
| folder `staff` only | admitted | refused | refused |
| root folder | admitted | admitted | admitted |

Someone who is not admitted sees a page saying they may not use the application, with an offer to
sign out (to try another account).

Admission is checked again **every time** the application refreshes a token, calls userinfo, or
introspects a token, not only at sign-in. Removing alice from `wiki-editors`, moving her out of a
listed folder, disabling her, or letting her membership expire cuts her off at the application's next
refresh (within minutes, given the 5-minute default access token).

The list shows the newest principal first, one page at a time, and can be filtered by kind (users,
groups, folders) and by text. A principal you cannot read is shown by its kind alone, marked **not
readable**, without a name; the text filter never matches it, and you can still remove it.

Adding a principal needs `write` on the client and `read` on the principal; removing one needs only
`write`. Each addition and removal is recorded in the audit log as "Who may sign in changed".

> **Caveat:** A folder admits the users **sitting** in it or below. Unlike folder principals in
> access entries, it does not admit members of groups that merely sit in the folder: listing the
> folder `apps/wiki`, where the group `wiki-editors` lives, does not admit the editors. List the group
> itself.

> **Caveat:** Anyone with `write` on a client can add the root folder to its list, which admits every
> user in the directory, including self-registered ones. Give `write` on clients to people you trust
> with that decision.

> **Caveat:** Deleting a group, user or folder removes it from every client's list. If it was the only
> entry, the client then admits nobody. It never "opens up".

## Secrets

A confidential client's secret is a random 256-bit value. The idp stores only a hash of it, so:

- it is shown **once**: on the create page after creating the client, or after rotating it;
- nobody, not even a full administrator, can look it up later;
- if it is lost, the only remedy is to rotate it.

**Rotate secret** (on the Attributes tab, needs `credentials` on the client) replaces the secret **at
once**. The old secret stops working the moment you confirm, so coordinate with whoever runs the
application: have them ready to paste the new value. There is no overlap period with two valid
secrets.

## Logo

A client has **no logo**, one of the **built-in logos**, or an **uploaded image**. It is set in the
**Logo** card on the Attributes tab (needs `write` on the client; with `read` you see it): **Change…**
opens a grid of "None" and the built-in logos, filtered as you type (`home` finds Home Assistant),
and **Upload image…**. Every choice applies at once and is recorded in the audit log as a change of
the client's `logo`.

- **Built-in**: the marks of some 250 common self-hosted applications (Jellyfin, Nextcloud, Grafana,
  Home Assistant, Immich, …), each on a white disc. Most come from
  [Simple Icons](https://simpleicons.org), a few from the projects' own files; the marks are trademarks
  of their owners. Each logo's source and licence is listed on the idp's **Attributions** page
  (`/attributions`, linked from the footer of the admin app and of My profile).
- **Upload**: PNG, JPEG or WebP, at most 2 MiB; scaled down to fit 256 × 256. Use a square icon: the
  logo is shown in a circle, and a wide image is cut to its middle. SVG is not accepted.
- **None**: a generic application icon (a plug on a grey disc) is shown instead.

The logo is shown in **My apps**, on the admin Overview's **My applications**, and beside the client's
name wherever the admin app names it (lists, search, who may sign in, the audit log, the client page's
headline). It is also shown, with the client's name, at the top of the sign-in card when the client
sends a user to sign in, and on the further pages of that sign-in (second step, email confirmation,
sign-up). The rest of the sign-in page's look is the [login theme](/docs/users/theming/)'s, whose own
logo, the operator's, stays in the page header and can be set per client.

## Theming tab

Each client can have its own look on the sign-in pages ([Theming](/docs/users/theming/)); changing it
needs `write` on the client, viewing it `read`. How strongly users sign in and whether people may
register themselves are server-wide, the same for every client
([Sign-in policy](/docs/users/sign-in-policy/), [Self sign-up](/docs/users/self-sign-up/)).

## My apps

The **My apps** section of My profile lists every client that **has a launch URL** and **admits the
user**, by name. A client without a launch URL (an API, a backup job) is never listed. There is no
other application directory.

Each entry is a tile with the client's [logo](#logo) (or a generic application icon when it has none),
its name and its launch URL's host. The same list, in the same tiles, appears on the admin app's
Overview as **My applications**. Above six entries both show a
filter field, matching the typed text anywhere in the name or the launch URL, ignoring case.

## Signing out of an application

An application can send the user to the idp's logout endpoint when it signs them out. If it names a
post-logout redirect URI, that URI must be registered on the client. The idp always asks, so that
leaving one application does not end the sign-in to all of them ("I'm done in the wiki, now I'll go on
in the CRM"):

- **Sign out** ends the user's idp session and every sign-in made in it.
- **Stay signed in** (offered when the request names the application) ends only that application's
  sign-ins made in the session; the idp session and every other application stay, and the browser
  goes on to My profile, where My apps opens the next one.

Signing out sends the browser back to the post-logout redirect URI. Applications that hold an
`offline_access` refresh token keep working, because offline sign-ins outlive the session by design.

## The built-in admin client

When the operator runs the admin app on its own address, the idp has a built-in client `idp-admin` that
the admin app uses to sign you in. It admits every active user (the admin app then shows each person
only what their access entries allow), follows the sign-in setting like every client, and is not part of the
directory: you will not find it under Clients and cannot change it. Its sign-in page shows no
application at the top of the card, as when the admin app shares the idp's address.

## Deleting a client

Deleting a client (needs `delete`) revokes every sign-in to it at once, and deletes its theme and its
sign-in policy. The client id becomes free again.
