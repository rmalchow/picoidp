# PicoIDP for agents

PicoIDP is an OpenID Connect provider with its own directory: users, groups and folders, and the access each has to a folder. This page is the compact version of the other pages, for an agent or a person in a hurry. The routes, settings and commands here were checked against the code. The examples use `https://idp.example.org`, as the other pages do.

## Endpoints

| Path | What it is |
|---|---|
| `/.well-known/openid-configuration` | Discovery: the issuer and every endpoint below. Start here. |
| `/oauth2/authorize` | Sign-in and consent (`GET`). The browser goes here. |
| `/oauth2/token` | Exchanges a code (or a refresh token) for tokens (`POST`). |
| `/oauth2/userinfo` | The signed-in user's claims (`GET` or `POST`). |
| `/oauth2/jwks` | The public keys that sign the tokens. |
| `/oauth2/revoke`, `/oauth2/introspect` | Revoke a token; ask whether a token is active (`POST`). |
| `/oauth2/device_authorization` | Starts a device sign-in (`POST`); the person confirms at `/device`. |
| `/login` | The sign-in page, where the browser is sent. |
| `/profile/`, `/api/me` | The self-service app and its API, for the signed-in user. |
| `/admin/`, `/api` | The admin app and its API, for an administrator. |
| `/docs/` | This documentation. Searchable in the browser; no sign-in. |
| `/livez`, `/readyz` | Health probes for the orchestrator or the proxy. |

The scopes the provider knows are `openid`, `profile`, `email`, `groups` and `offline_access`.

## Clients

A client (an application that signs people in) is registered in the admin app. The authorization request must name
one of the client's registered redirect addresses (`redirect_uri`); any other is refused. A client can carry its own theme: a colour, a logo and a background, shown
on its sign-in page.

## Settings

Set through environment variables named `IDP_…`, or through a settings file named by `IDP_SETTINGS_FILE`.

- Required to start: `IDP_BASE_URL` (the public address, `https://…`), `IDP_DATABASE_URL`, `IDP_PASSWORD_PEPPER`,
  `IDP_KEY_ENCRYPTION_KEY` (both generated with `openssl rand -base64 32`), and `IDP_SMTP_URL`.
- The rest have defaults; `IDP_ADMIN_URL` puts the admin app on its own host. The full list is in
  [Configuration](configuration.md).
- Secrets (the peppers, the key, the SMTP and database addresses with a password) belong in the environment or a
  secret store, never in a repository or in a log. The binary never logs them.

## Commands

- `idp version` prints the version and exits.
- `idp docs export <dir>` writes the documentation to a folder as plain files and exits. It needs no settings. It
  creates a missing `<dir>`; a `<dir>` that already holds files is refused, and nothing is written.
- Anything else starts the server.

Exit status of `idp docs export`: 0 when written; 1 when refused or when the binary has no built documentation; 2
for wrong arguments.

## Facts an agent often needs

- `/oauth2/revoke` ends a token; `/oauth2/introspect` says whether a token is still active.
- Changes made in the admin app are recorded in the audit log (see [Audit log](audit-log.md)).
- Times in the API are UTC, RFC 3339 with `Z`.
