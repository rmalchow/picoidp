<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/picoidp-punch-lockup-dark.svg">
    <img src="docs/brand/picoidp-punch-lockup.svg" alt="PicoIDP" width="320">
  </picture>
</p>

<p align="center">
  A compact identity provider: OpenID Connect, its own directory, folder-based access control.<br>
  One static binary on SQLite, PostgreSQL or MariaDB.
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache-2.0"></a>
</p>

![The sign-in page with a custom theme: heading, message, accent colour and background](docs/screenshots/signin.webp)

PicoIDP is an OpenID Connect provider with its own directory (folders, users, groups) and
folder-based access control. The sign-in pages, a self-service profile app, an admin app and the
documentation are all built into one binary. The rule is "when in doubt, leave it out": no LDAP or
SAML, no federation, no sidecars.

- **OpenID Connect**: authorization code with PKCE, refresh tokens, client credentials, the device
  flow for command-line tools and TVs, revocation, introspection, RP-initiated logout.
- **Sign-in**: passwords, authenticator apps (TOTP), passkeys, recovery codes; MFA or passkeys can
  be required globally or per client. Optional self sign-up, with or without approval.
- **Directory and access**: users, groups and clients live in folders. Permissions (`read`, `write`,
  `members`, `credentials`, `acl`, …) are granted on folders and inherited downwards, so
  administration can be delegated per department.
- **Who may sign in**: each client lists the users and groups admitted to it.
- **Theming**: logo, texts, accent colour and background, for everyone or per client.
- **Languages**: the sign-in pages, both apps and every email in English, German, Spanish, French,
  Japanese, Korean and Simplified Chinese (all but English and German machine-translated, native
  review pending: `i18n/README.md`).
- **Audit log** of every change, with actor and target.
- **Configuration as code**: environment variables, plus an optional settings file that pins
  sign-in policy and theming.
- Image: `harbor.rand0m.me/public/picoidp:<version>` (distroless, about 12 MB to download).
- Documentation: served by every instance at `/docs/`; sources in `docs/admin` and `docs/users`.

## Screenshots

| | |
|---|---|
| ![Who has access to a user: grants inherited from the folders above, as rows of principal, permissions and target](docs/screenshots/admin-access-dark.webp) | ![A client's sign-in page: each client can override the theme](docs/screenshots/signin-client-theme.webp) |
| **Access**: who may do what on an object, and why (inherited grants included). | **Per-client theming**: here the "Company Wiki" client's own background and accent, with its logo in the band above the form. |
| ![A user's page in the admin app: identity and account](docs/screenshots/admin-user.webp) | ![A client's page in the admin app: identity, URLs and protocol](docs/screenshots/admin-client.webp) |
| **Users**: one page per object, with Access and Audit tabs. | **Clients**: redirect URIs, grant types, launch URL for "My apps". |
| ![The self-service profile app: password, authenticator app, passkeys, recovery codes and sessions](docs/screenshots/profile-security.webp) | |
| **My profile**: users manage their password, second factors and sessions themselves. | |

## Getting started

[**Quickstart**](docs/quickstart.md): run it with Docker Compose behind your reverse proxy, in
four steps. Ready-made deployments in [`deployment/`](deployment/README.md): Docker Compose on SQLite,
PostgreSQL or MariaDB (`deployment/compose/`), and a Helm chart for Kubernetes
(`oci://harbor.rand0m.me/public/charts/picoidp`, SQLite or PostgreSQL). More (a separate admin
host, preconfigured themes and sign-in policy, backups, upgrades): `deployment/README.md` and
`/docs/admin/` on your instance.

## Development

`development/dev up` starts the local stack; see [`docs/development.md`](docs/development.md).

## License

[Apache License 2.0](LICENSE). Copyright 2026 Ruben Malchow.

The admin app's application logo catalogue comes from [Simple Icons](https://simpleicons.org) and, for
a few, from the projects' own files, each under the licence it declares: CC0 for most; CC BY, CC BY-SA,
MIT, BSD, Apache-2.0, GPL-family licences and a few owners' own terms for the rest; never a
non-commercial one. Each logo's source and licence is recorded in
`frontend/projects/admin/src/app/app-logos/logos.json`. The marks are
trademarks of their respective owners. Their use here identifies the applications and implies no
endorsement.

All third-party credits (logos, fonts, icons, the web apps' packages, the Go modules) are on the running
idp's `/attributions` page, linked from the footer of both web apps.
