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

Both kinds use **PKCE** (the `S256` method) on every sign-in by default; the idp refuses an
authorization request without it. That makes public clients safe without a secret. A confidential
client whose software cannot send PKCE can be let off it with **Require PKCE** (see
[Protocol](#protocol)); a public client always requires it.

Because the choice cannot be changed, getting it wrong means creating a new client with a new client
id and moving the configuration over.

## Settings on the Attributes tab

The settings are grouped under **Identity**, **URLs**, **Protocol**, **Sign-in requirement** and
**Lifetimes**.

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
| `refresh_token` | The application can renew tokens without sending the user back to the idp. | `authorization_code` or Device flow |
| `client_credentials` | A machine signs in as itself, no user involved (a backup job calling an API). The token's subject is the client. | a confidential client |
| Device flow | A device without a browser (a command-line tool, a TV) signs a user in: it shows a code, the user enters it at `/device` on a phone or laptop, signs in there and allows. Sent and stored as `urn:ietf:params:oauth:grant-type:device_code`. | — (public clients allowed) |

A client must have at least one grant type. On a public client, `client_credentials` is shown disabled.

**A command-line client** such as `kubectl` with `kubelogin`: a public client with **Device flow** and
`refresh_token`, no redirect URIs. The tool asks with the scope `openid offline_access` to stay signed
in for days; without `offline_access` its sign-in ends with the browser session it was confirmed in.

```
kubectl oidc-login setup --oidc-issuer-url=https://www.idp.acmealias.org --oidc-client-id=kubectl \
  --grant-type=device-code --oidc-extra-scope=offline_access
```

The tool prints a code such as `KDRT-WQPL` and the address `https://www.idp.acmealias.org/device`; the
user confirms there (see [Signing in on a device](/docs/users/signing-in/#signing-in-on-a-device)). Give the
device grant only to clients that need it, and list known groups or folders under **Who may sign in**
(see the [security notes](/docs/admin/security/#the-device-flow)).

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

**Account choice**: **Ask every time** (off by default) makes every sign-in to this application ask
which account to use, as if the application sent `prompt=select_account` with every request. Turn it
on for applications where people sometimes need another identity than the one their browser
remembers: a registry where alice usually works under their own account but now and then pushes as `deploy-bot`.
What users see is described in [Applications that ask which account](/docs/users/signing-in/#applications-that-ask-which-account).
Leave it off where nobody switches accounts: there it only adds a click.

**Consent**: **Implicit consent** says whether the users of this application are asked what it gets.

- **Off** (the default for a new client): the first time a user signs in to the application, the idp
  shows the [consent page](/docs/users/signing-in/#allowing-an-application) with one row per thing the
  application gets (Name, Email, Groups, Stay signed in) and asks **Allow** or **Deny**. The answer is
  remembered per user and application; the user is asked again only when the application wants more
  than they allowed (say it adds `offline_access`), or when it sends `prompt=consent`. Deny answers
  the application `error=access_denied`.
- **On**: nobody is asked, as for every client before this setting existed. Use it for applications
  you run for your own people (GitLab, a team wiki), where the question would only add a click.
- **Clients that existed before the upgrade** that brought this setting are **on**, so nothing changed
  for their users. Switch one off on purpose.
- **Switching an existing client off** asks each of its users at their next sign-in, and **refuses
  their existing refresh tokens** (`invalid_grant`) until they have allowed it: a sign-in made without
  consent does not quietly go on. Once a user allows the application, the same refresh token works
  again. Userinfo and introspection of its access tokens answer as for an expired token meanwhile.
- **Switching a client on** stops asking and checking; what users allowed stays stored and counts
  again if you switch it off later.
- The groups row counts only while **Send groups claim** is on: switching that on later asks users
  again, and refuses existing refresh tokens that ask for `groups` until they allow it.

Users see what they allowed, and take it back, in [My profile › Security › Allowed apps](/docs/users/signing-in/#allowed-apps).
The built-in admin client never asks.

**PKCE**: **Require PKCE** (on by default, and for every client that existed before this setting)
makes every authorization request of the application carry a PKCE code challenge (`code_challenge`
with `code_challenge_method=S256`); one without is answered `error=invalid_request`, "code_challenge
required (PKCE, S256)". Most libraries send PKCE, some only when told to (Grafana: `use_pkce = true`;
oauth2-proxy: `--code-challenge-method=S256`).

- **Off** is possible only for a **confidential** client, for software that cannot send PKCE at all
  (plain OpenID Connect relying parties, the OpenID certification suite). Its requests are then
  accepted without a challenge, and its codes exchanged without `code_verifier`. A challenge it does
  send is still checked: `S256` only, and the verifier must match.
- For a **public** client the toggle is on and disabled: without PKCE, anyone who sees its code could
  redeem it.
- What switching it off loses is described under
  [Security › Applications](/docs/admin/security/#applications-clients). Leave it on unless the
  application cannot do PKCE.
- Switching it back on takes effect at once, also for a code issued a moment before without a
  challenge: its exchange is refused.

### What the application learns about a user

The claims are fixed per scope; there is no per-client mapping.

| Scope | Claims |
|---|---|
| `openid` (required) | `sub`, the user's permanent id (a UUID; it does not change when the username does) |
| `profile` | `name`, `preferred_username` (the username), `given_name` and `family_name` when set, `picture` (URL of the avatar) when the user has one, `locale` (the user's language as a BCP 47 tag, e.g. `de`) when they have one, `updated_at` (when the user's details or avatar last changed, in seconds since 1970) |
| `email` | `email`, `email_verified` (`true` only once the current address was confirmed: by sign-up, or by a code mailed at sign-in; `false` again after it changes) |
| `groups` | `groups`, as above |
| `offline_access` | no claim; asks for a long-lived refresh token (only when the client is allowed `refresh_token`) |

Unknown scopes are ignored. The claims come in the ID token and from userinfo
(`GET` or `POST /oauth2/userinfo`). Userinfo takes the access token in the `Authorization: Bearer`
header or, on a `POST` with a form body (`application/x-www-form-urlencoded`), as the parameter
`access_token`; never in the query string, and not both ways at once (`400 invalid_request`).

Tokens also say **how** the user signed in: `amr` (for example
`["pwd","otp","mfa"]`, `["pwd","mail"]` or `["hwk","mfa"]`) and `acr`: `mfa` when the sign-in used a
second factor that counts **for this client** now (under the server's
[sign-in setting](/docs/users/sign-in-policy/) and the client's own sign-in requirement), or a passkey
alone this client accepts, otherwise `pwd`. `acr` is worked out again at every refresh, so the same
sign-in can give the wiki `mfa` and a client that counts only passkeys `pwd`.

An application can also ask for a second factor in a single request by sending `acr_values=mfa`
(anywhere in the space-separated list). As OpenID Connect defines it, that is a **preference**, not
a requirement: the idp asks a user who holds a second factor of the methods that count for it (at the
sign-in, or by a step-up of an existing session), and signs a user who holds none in without one,
neither sending them to set one up nor refusing. If nothing could satisfy it at all (no method, no
passkey alone, no mail fallback), the preference is dropped. The ID token's `acr` then says what
happened, `mfa` or `pwd`. No other value is honoured, and the `claims` request parameter (which could
mark `acr` as essential) is not supported.

> **Caveat:** `acr_values=mfa` never makes a second factor mandatory, and the request travels
> through the user's browser, so a user can remove it anyway. To insist on a second factor, switch on
> **Require** under
> [Sign-in requirement](#sign-in-requirement): the idp then enforces it at every sign-in and refresh.
> An application relying on `acr_values=mfa` instead **must check `acr` in the ID token** itself and
> refuse anything but `mfa`. Note also that `mfa` may rest on a mailbox where the mail fallback
> applies: the code is mailed, and whoever controls the mailbox can also set a new password with
> "Forgot your password?". An application that needs a factor on a device refuses the code by mail,
> or checks `amr` for `otp` or `hwk`.

### Sign-in requirement

How strongly users must sign in starts from the server's setting, the **floor** (see
[Sign-in policy](/docs/users/sign-in-policy/)). Each client can add to it, never take away:

| Setting | Off (default) | On |
|---|---|---|
| **Second factor: Require** | the server decides | every sign-in to this client needs a second factor, even when the server does not require one |
| **Methods** (Authenticator app, Passkey) | none on: the server's methods count | only these of the server's methods count here |
| **Passkeys: Only with PIN or biometric** | a touched passkey counts | a passkey counts here only when it answered with its PIN, fingerprint or face |
| **Passkey alone: Refuse** | a passkey alone gets in, where the server allows it | a passkey-alone sign-in signs in again with the password before entering |
| **Code by mail: Refuse** | the mail code stands in for users holding nothing that counts, where the server offers it | users without a factor must set one up for this client |

A toggle the server already enforces is shown on and disabled, with the reason ("Required by the
server"); a method or refusal the server does not offer is shown off and disabled ("Not offered by the
server", "Passkeys do not sign in alone on this server"). Point at it, or listen to its name, to read
the reason.

A worked example, the server requiring no second factor and offering both methods:

- the photo viewer adds nothing: a password gets in (but a user who set up a second factor is still
  asked for it);
- GitLab switches on **Require**: users without a factor add one when they next sign in to GitLab;
- Harbor switches on **Require** and only **Passkey**: alice, who holds an authenticator app and a
  passkey, is asked only for the passkey there; bob, who holds only an authenticator app, is asked for the
  code and then asked to add a passkey.

Saving a method the server does not offer is refused. If the server later stops offering a method a
client names, the client keeps it, the editor marks it **No longer counts**, and a client left with
none of the server's methods cannot be signed in to at all: its authorization requests are answered
`error=access_denied` ("no second factor is enabled for this application"). Edit its methods.

Tightening a client takes effect at once: sign-ins that no longer meet it are refused at the
application's next code exchange or refresh (`invalid_grant`), and the user signs in again with what
the client now asks. The API answer of a client carries the server's part read-only, as
`server_requirement`; the client's own fields are `require_second_factor`, `second_factor_methods`
(`[]` for the server's), `require_user_verification`, `refuse_passkey_alone` and
`refuse_mail_fallback`.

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
sign out of it (to try another account); their other applications stay signed in.

Admission is checked again **every time** the application refreshes a token, calls userinfo, or
introspects a token, not only at sign-in. Removing alice from `wiki-editors`, moving alice out of a
listed folder, disabling the account, or letting the membership expire cuts alice off at the application's next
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

A client has **no logo** or an **uploaded image**. It is set in the **Logo** card on the Attributes
tab (needs `write` on the client; with `read` you see it): **Change…** opens a grid of "None" and the
logo catalogue, filtered as you type (`home` finds Home Assistant), and **Upload image…**. Every
choice applies at once and is recorded in the audit log as a change of the client's `logo`.

- **From the catalogue**: the marks of some 250 common self-hosted applications (Jellyfin, Nextcloud,
  Grafana, Home Assistant, Immich, …), each on a white disc. Picking one uploads it as a 256 × 256
  image, so afterwards the card says "Uploaded image". Most come from
  [Simple Icons](https://simpleicons.org), a few from the projects' own files; the marks are trademarks
  of their owners. Each logo's source and licence is listed on the catalogue's credits page, linked
  under the grid and from the idp's **Attributions** page.
- **Upload**: PNG, JPEG or WebP, at most 2 MiB; scaled down to fit 256 × 256. Use a square icon: the
  logo is shown in a circle, and a wide image is cut to its middle. SVG is not accepted.
- **None**: a generic application icon (a plug on a grey disc) is shown instead.

Up to 0.7, a catalogue logo was stored by its name. Since 0.8 such a client shows the generic icon
until its logo is picked again.

The logo is shown in **My apps**, on the admin Overview's **My applications**, and beside the client's
name wherever the admin app names it (lists, search, who may sign in, the audit log, the client page's
headline). It is also shown, with the client's name, at the top of the sign-in card when the client
sends a user to sign in, and on the further pages of that sign-in (second step, email confirmation,
sign-up). The rest of the sign-in page's look is the [login theme](/docs/users/theming/)'s, whose own
logo, the operator's, stays in the page header and can be set per client.

## Theming tab

Each client can have its own look on the sign-in pages ([Theming](/docs/users/theming/)); changing it
needs `write` on the client, viewing it `read`. Whether people may register themselves is
server-wide, the same for every client ([Self sign-up](/docs/users/self-sign-up/)); how strongly they
sign in starts from the server's setting, which a client can only tighten on its Attributes tab
([Sign-in requirement](#sign-in-requirement)).

## My apps

The **My apps** section of My profile lists every client that **has a launch URL** and **admits the
user**, by name. A client without a launch URL (an API, a backup job) is never listed. There is no
other application directory.

Each entry is a tile with the client's [logo](#logo) (or a generic application icon when it has none),
its name and its launch URL's host. The same list, in the same tiles, appears on the admin app's
Overview as **My applications**. Above six entries both show a
filter field, matching the typed text anywhere in the name or the launch URL, ignoring case.

## Signing out of an application

A sign-in is for one application: each application has its own session in the browser, and signing
in to one does not sign the user in to another, unless the user ticked **Remember me** (see below).

An application can send the user to the idp's logout endpoint (`/oauth2/logout`) when it signs them
out. If it names a post-logout redirect URI, that URI must be registered on the client. The request
names the session to end: by the `id_token_hint` (its `sid` and audience must match the browser's
session for that application), otherwise by `client_id`. The idp asks **"Sign out of {application}?"**:

- **Sign out** ends that application's session in the browser and every sign-in made in it, its
  `offline_access` refresh tokens included. My profile and the other applications stay signed in.
- **Cancel** ends nothing and goes back to the post-logout redirect URI (with `state`), or to My
  profile without one.

A request naming no session the browser holds (signed out already) ends nothing and goes straight
to the post-logout redirect URI, or to the signed-out page without one: the sign-in page saying
"You have been signed out.".

A request naming **no application** (a bare `/oauth2/logout`, perhaps with `state`, but without
`id_token_hint` or `client_id`) asks **"Sign out of PicoIDP?"** (the theme's wordmark where one is
set), saying that this signs out of every application in this browser. **Sign out** ends every
session of the browser, each with the sign-ins made in it, and lands on the signed-out page; a
browser without a session lands there at once. Such a request cannot name a post-logout redirect URI:
without an application, the idp cannot check that it is registered, and shows "This sign-out link is
invalid." instead.
Refresh tokens with `offline_access` that the application holds from other sessions keep working,
because offline sign-ins outlive their session by design.

### Remembered browsers

A user who ticked **Remember me** is let into an application without a sign-in page, as long as the
browser proves it holds its key (see [Remember me](/docs/users/signing-in/#remember-me)). What that
means for an application:

- **`prompt=none`** answers `login_required` whenever the browser holds no session for the client,
  remembered or not: the resume is a page with a script. An application that checks silently at load
  then makes its normal redirect, which resumes without a click.
- **`prompt=login`** is never satisfied by a remembered browser: it always asks for the password (or
  passkey). **`max_age`** is satisfied when the remembered sign-in is younger than it (its `auth_time`
  is within `max_age`); an older one asks for the password.
- **A short `max_age` can ask twice**: a user without a session who takes longer than `max_age` to sign
  in (waiting for a code by mail, say) comes back to a request their brand-new session is already too
  old for, and is asked to sign in once more. Keep `max_age` above the time a sign-in takes, or use
  `prompt=login`.
- **`auth_time`** in the ID token is when the user really signed in, not when the browser was let in,
  so it can be days old. An application that cares about the age uses `max_age` or reads `auth_time`.
- **Signing out and redirecting back**: an application that sends the user to `/oauth2/authorize`
  right after its own sign-out finds a remembered user let straight back in. The idp's own sign-out
  pages never do this (they land on the sign-in page with the card); users press × to be forgotten.

### Asking which account

An application asks which account to use when **Ask every time** is on, or when its authorization
request carries `prompt=select_account` (OpenID Connect's standard value, listed in the discovery
document's `prompt_values_supported`). The idp then shows the account choice before it uses any
sign-in for the application; the user's answer holds for that request only, and the next request asks
again.

- **`prompt=none`** cannot show the choice: it answers `account_selection_required` when the browser
  holds a session for the application, and `login_required` when it holds none (remembered or not) or
  the sign-in would be forced. An application that renews silently should use refresh tokens
  (`refresh_token` grant) instead of `prompt=none`.
- **`prompt=none select_account`** together is `invalid_request`, as `none` with any other value.
- **`prompt=login`** and **`max_age`** still force a sign-in; the name typed there is the choice, so
  the user is not asked twice.
- **Very long requests** are refused at once with `invalid_request` and "request too long": after
  the choice the request, with its `max_age`, must still fit the sign-in's limit on where to return
  to, about 950 characters (each `&` counts as 6).
- The idp adds a parameter `idp_chosen` to the request while the user's browser goes through the
  sign-in pages. It is never sent to the application, and an application cannot make one.

### Consent and `prompt`

For a client with **Implicit consent** off:

| Request | User allowed this before | User has not |
|---|---|---|
| no `prompt` | code | consent page |
| `prompt=consent` | consent page | consent page |
| `prompt=none` | code | `error=consent_required` |

- The page comes last: after the account choice, the sign-in, a step-up and the check of **Who may
  sign in**. A user the application does not admit sees the refusal, never the consent page.
- `prompt=consent` on a client with **Implicit consent** on is not asked: its answer would change
  nothing, since such a client never checks consent.
- A single-page application that renews with `prompt=none` in a hidden frame gets `consent_required`
  until the user has allowed it once in a full-page sign-in.
- Consent is checked again at every use, not only at the sign-in: the code exchange and every refresh
  answer `invalid_grant`, userinfo `401` and introspection `{"active": false}` while the user's
  consent does not cover the token's scopes (they revoked it, or the client was switched to ask). An
  access token the application checks on its own stays valid until it expires (5 minutes by default).

### Language: `ui_locales`

An application may ask for the language of the sign-in pages with `ui_locales` (OpenID Connect), a
space-separated list of language tags in order of preference, on the authorization request and on
`/oauth2/logout`. The idp takes the first tag it offers (`ui_locales=de-AT fr` gives German,
`gsw en` too); a tag it does not offer, or a malformed one, is skipped, and a list it offers nothing
of is ignored, never an error. The offered languages are listed in the discovery document as
`ui_locales_supported` (`["en", "de"]`). A language the user picked on the sign-in pages comes first;
the application's hint comes before the browser's language settings. The user's stored language decides
only the language of the idp's emails.

## The built-in admin client

When the operator runs the admin app on its own address, the idp has a built-in client `idp-admin` that
the admin app uses to sign you in. It admits every active user (the admin app then shows each person
only what their access entries allow), requires a second factor even when the server does not (its own section on **Settings › Sign-in**,
see [Sign-in policy](/docs/users/sign-in-policy/#the-admin-app)), and is not part of the
directory: you will not find it under Clients and cannot change it. Its sign-in page shows no
application at the top of the card, as when the admin app shares the idp's address.

## Deleting a client

Deleting a client (needs `delete`) revokes every sign-in to it at once, and deletes its theme and its
sign-in requirement. The client id becomes free again.
