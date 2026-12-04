---
title: "Overview"
description: "What the idp is, the two apps it gives you, and how signing in works."
order: 1
---

## What the idp is

The idp is an identity provider: the one place where people sign in, and from which other
applications (a wiki, a CRM, Grafana, an internal tool) learn who someone is. Those applications speak
**OpenID Connect** (OIDC) with the idp: when you open the wiki, it sends your browser to the idp, you
sign in there, and the idp sends you back to the wiki with a signed statement of who you are.

Behind the sign-in sits the idp's own **directory**: a tree of folders holding users, groups and the
applications themselves. Who may administer what in that directory is decided by **access control
entries on folders and objects**, and who may sign in to which application is decided on the
application itself.

There is no external user store: the idp is not a front-end for LDAP or Active Directory, and it does
not let people sign in with Google, GitHub or another identity provider. Every account lives in the
idp's directory.

## Who this documentation is for

| You are… | Start with |
|---|---|
| Someone who signs in to applications through the idp | [Signing in and My profile](/docs/users/signing-in/) |
| A directory administrator, working in the admin app | [Concepts](/docs/users/concepts/), then [Permissions](/docs/users/permissions/) and [The admin app](/docs/users/admin-app/) |
| Someone planning how to lay out a directory | [Example setups](/docs/users/example-setups/) and [Caveats and FAQ](/docs/users/caveats-and-faq/) |
| The operator who installs and configures the idp | [Deployment documentation](/docs/admin/) |

## The pieces you will meet

```text
                        ┌──────────────────────────────────────────────┐
  your browser ───────▶ │  idp                                         │
                        │                                              │
                        │  /login, /login/mfa, /signup, /password/…    │  sign-in pages
                        │  /profile/   "My profile"                    │  every user
                        │  /admin/     the admin app                   │  directory administrators
                        │  /oauth2/…   OpenID Connect endpoints        │  used by applications
                        └──────────────────────────────────────────────┘
                                 ▲                       ▲
                                 │ OIDC                  │ OIDC
                          ┌──────┴─────┐          ┌──────┴─────┐
                          │ wiki       │          │ crm        │   your applications ("clients")
                          └────────────┘          └────────────┘
```

- **The sign-in pages** (`/login` and friends) are plain web pages. They work without JavaScript,
  except for signing in with a passkey. They can be branded per application; see
  [Theming](/docs/users/theming/).
- **My profile** (`/profile/`) is for every user: the applications you may open, your name and
  picture, your password, two-step sign-in, passkeys and your sessions.
- **The admin app** (`/admin/`) is for the people who administer the directory. Everyone can open it,
  but it only shows what your access entries allow; someone without any entry is told that there is
  nothing to administer. Your operator may run it on a separate address (for example
  `https://admin.idp.acmealias.org/admin/` next to `https://www.idp.acmealias.org`); it is the same app
  either way.

## Signing in, in one paragraph

You sign in with your **username or email address** and your **password**. If you have set up
two-step sign-in (an authenticator app or a passkey), you are asked for that next. You can also sign in
with a **passkey alone**, without typing a username. Once signed in, you have a **session** in that
browser: opening another application that uses the idp does not ask again, unless that application
demands more (for example a second factor you have not used yet in this session). Details:
[Signing in and My profile](/docs/users/signing-in/).

## What the idp deliberately does not do

The idp is small on purpose. Some things you may expect from larger identity products are not there;
each of these is a design choice, not a missing setting:

- No consent screen: applications are registered by administrators, and signing in to one never asks
  "allow this app to see your email?".
- No nested groups: a group's members are users only.
- No deny entries: access is only ever granted, never explicitly refused.
- No per-application claim mapping: what an application learns about a user is fixed by the scopes it
  asks for.
- No social or external sign-in, no SAML, no LDAP.
- No self-service account deletion. Users change their own name and picture, but their username and
  email only when an administrator has granted them `write` on their own account.

The full list of pitfalls is on [Caveats and FAQ](/docs/users/caveats-and-faq/).
