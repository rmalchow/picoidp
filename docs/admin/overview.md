---
title: Overview
description: What the idp is, what runs when you deploy it, and how its hosts, apps and databases fit together.
order: 1
---

## What you are running

idp is a compact OpenID Connect provider with its own directory (folders, users, groups, clients)
and folder-based access control. Everything ships as **one static binary**, `idp`, normally run from
the container image `harbor.rand0m.me/public/idp`. There are no sidecars, workers or caches to run
next to it: one process, one database, one SMTP server.

The binary serves, on one plain-HTTP listener (`IDP_LISTEN_ADDR`, default `:8080`):

| Surface | Paths | Who uses it |
|---|---|---|
| OpenID Connect provider | `/.well-known/openid-configuration`, `/oauth2/authorize`, `/oauth2/token`, `/oauth2/jwks`, `/oauth2/userinfo`, `/oauth2/revoke`, `/oauth2/introspect`, `/oauth2/logout` | Applications (relying parties) |
| Sign-in pages (server-rendered, no framework) | `/login`, `/login/mfa`, `/login/passkey`, `/logout`, `/password/forgot`, `/password/reset`, `/signup`, `/signup/verify` | Every user |
| My profile app (Angular, embedded) and its API | `/profile/`, `/api/me/…` | Every user |
| Admin app (Angular, embedded) and the admin API | `/admin/`, `/api/…` (except `/api/me/…`) | Administrators and delegates |
| Theme files, avatars, static assets | `/theme/…`, `/avatars/{id}`, `/static/…` | Browsers |
| Health | `/livez`, `/readyz` | Your orchestrator |
| Documentation | `/docs/` | Operators and users |

What is **not** there: no metrics endpoint, no command-line subcommands (the binary only serves), no
LDAP/SAML, no federation with other identity providers, no consent screen, no per-client claim
mapping. "When in doubt, leave it out" is a design rule of the project.

## Architecture

```text
                 Internet
                    │  HTTPS
                    ▼
        ┌───────────────────────┐
        │ reverse proxy (TLS)   │  Traefik, nginx, Caddy, …
        │ keeps the Host header │  appends X-Forwarded-For
        └───────────┬───────────┘
                    │  plain HTTP, :8080
                    ▼
        ┌───────────────────────────────────────────┐
        │ idp (one process)                         │
        │  OIDC endpoints · sign-in pages           │
        │  profile app + /api/me · admin app + /api │
        │  purge jobs · signing-key maintenance     │
        └──────┬──────────────────────────┬─────────┘
               │ SQL                      │ SMTP (TLS)
               ▼                          ▼
   SQLite file │ PostgreSQL │ MariaDB    mail server
```

At start the binary validates the configuration, opens the database, applies migrations, prepares
the signing keys, creates the first administrator if the directory is empty, applies the
[preconfigured settings](/docs/admin/preconfigured-settings/), starts its background jobs and only then
opens the port. A failure at any of these steps stops the start (see
[Troubleshooting](/docs/admin/troubleshooting/)).

## Base host and admin host

`IDP_BASE_URL` is the issuer, for example `https://idp.example.com`. Every absolute URL the idp
emits is built from it (never from the request's `Host` header). It must be scheme and host only: no
path, so the idp needs a host of its own, not a sub-path of another site.

The admin app can live in one of two layouts:

| Layout | Configuration | Where the admin app is | How admins sign in |
|---|---|---|---|
| One host | `IDP_BASE_URL` only | `https://idp.example.com/admin/`, admin API under `/api/` | The ordinary idp session cookie |
| Separate admin host | `IDP_BASE_URL` and `IDP_ADMIN_URL=https://admin.idp.example.com` | Only on the admin host; the base host answers the admin API with 404 and redirects `/admin…` there | An authorization-code flow with PKCE through the built-in client `idp-admin`, giving a separate admin session cookie (at most 8 hours) |

The profile app and `/api/me/…` always stay on the base host. Signing out on either host ends both
sessions. The separate host is the stronger layout; see
[Security considerations](/docs/admin/security/#the-admin-app) for why.

## Databases

`IDP_DATABASE_URL` picks one of three databases by its scheme:

| Database | URL | Good for |
|---|---|---|
| SQLite | `sqlite:/var/lib/idp/idp.db` | One instance, up to a few thousand users. Nothing else to run. |
| PostgreSQL | `postgres://idp:password@db:5432/idp?sslmode=require` | Several replicas, existing PostgreSQL backups and operations. |
| MariaDB 10.11+ | `mysql://idp:password@db:3306/idp` | The same, where MariaDB is what you already run. |

The schema is identical in intent on all three, migrations are embedded in the binary and applied
at every start. Choosing between them is discussed in
[Installation](/docs/admin/installation/#choosing-a-database).

## Who does what

- **Operators** (this documentation) deploy the binary, own its environment variables and secrets,
  the reverse proxy, the database and its backups, and the SMTP relay.
- **Administrators and delegates** manage folders, users, groups, clients, permissions, theming
  and the sign-in policy in the admin app. That is covered by the [user documentation](/docs/users/).
  An operator usually is the first administrator too, but the two roles are separate: an operator can
  [pin settings](/docs/admin/preconfigured-settings/) that no administrator can change.

## Where to go next

1. [Installation](/docs/admin/installation/): image, compose file, first start, reverse proxy.
2. [Configuration reference](/docs/admin/configuration/): every `IDP_*` variable.
3. [Keys and secrets](/docs/admin/keys-and-secrets/): what to generate and what to back up.
4. [Security considerations](/docs/admin/security/): the hardening checklist.
