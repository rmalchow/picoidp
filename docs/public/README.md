# PicoIDP documentation

PicoIDP is an identity provider: the one place where people sign in, and from which other applications learn who they are. These pages are for the people who sign in, for those who administer the directory, and for those who run PicoIDP. They describe the version they came with.

## Using PicoIDP

- [Overview](overview.md): what the idp is, the two apps it gives you, and how signing in works
- [Concepts](concepts.md): the directory: folders, users, groups and clients, and how they relate to each other
- [Permissions](permissions.md): how access entries on folders and objects decide who may administer what
- [The admin app](admin-app.md): navigation, object pages, creating and changing objects, members and access
- [Applications (clients)](applications.md): registering applications: public and confidential clients, redirect URIs, grant types, the groups claim, token lifetimes and who may sign in
- [Signing in and My profile](signing-in.md): passwords, two-step sign-in, passkeys, recovery codes, sessions and the My profile app
- [Sign-in policy](sign-in-policy.md): how strongly users must sign in: the server's floor, what each application adds, and the mail code as a fallback
- [Self sign-up and approval](self-sign-up.md): letting people create their own accounts: the flow, the sign-up folder, approval, and what new users can reach
- [Theming](theming.md): branding the sign-in pages: wordmark, accent colour, logo and background, by default and per application
- [Audit log](audit-log.md): what the audit log records, sign-ins included, who can see which part of it, and how to read it
- [Example setups](example-setups.md): five complete directory layouts for common situations, each with its access entries and application settings
- [Caveats and FAQ](caveats-and-faq.md): the pitfalls gathered in one place, and the questions administrators and users ask most

## Running PicoIDP

- [Overview](run-overview.md): what runs when you deploy the idp, and how its hosts, apps and databases fit together
- [Installation](installation.md): Docker Compose or the Helm chart, the first administrator, a TLS reverse proxy and a database
- [Configuration reference](configuration.md): every `IDP_*` environment variable with its default, its rules and whether it is a secret
- [Preconfigured settings](preconfigured-settings.md): pin theme, sign-in and sign-up settings from a YAML file or `IDP_SETTING_*` variables
- [Keys and secrets](keys-and-secrets.md): what the pepper, the key encryption key and the signing keys protect, and how to rotate them
- [Mail](mail.md): configuring SMTP, which emails the idp sends and when, and the caps that limit sign-up abuse
- [Operations](operations.md): upgrades and migrations, backups and restores per database, health checks, metrics and routine maintenance
- [Security considerations](security.md): the security model from the operator's side, and a hardening checklist
- [Example deployments](example-deployments.md): five deployment sketches, from a single SQLite host to Kubernetes
- [Troubleshooting](troubleshooting.md): start errors, sign-in and client problems, mail that does not arrive, and getting back into a locked admin app

## For agents

- [For agents](for-agents.md): the endpoints, clients, settings and commands in one compact page, for an agent or a person in a hurry
