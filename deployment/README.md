# Production deployment

One image, `harbor.rand0m.me/public/idp`: the static `idp` binary on alpine, with the web apps (the
profile app at `/profile/`) embedded. `build.sh` builds it,
`docker-compose.example.yml` shows the smallest deployment (SQLite in a volume).

## Build

Production runs images that CI built from a pushed commit (`.gitlab-ci.yml`, job `images`); building
by hand is for trying an image locally.

```sh
deployment/build.sh                 # tagged :<TAG> and :latest
DRY_RUN=1 deployment/build.sh       # print the tag and the image refs, build nothing
PUSH=1 deployment/build.sh          # push to $REGISTRY: refused on a dirty working tree
```

Knobs: `REGISTRY` (default `harbor.rand0m.me/public`), `TAG` (default `CI_COMMIT_SHORT_SHA` in CI,
else the git short sha, with `-dirty-<UTC time>` appended when the working tree has uncommitted or
untracked changes), `PUSH` (default 0), `LATEST` (default 1), `EXTRA_TAGS` (further tags,
space-separated), `DRY_RUN`, `ALLOW_DIRTY_PUSH` (push from a dirty tree anyway, with a warning).

The image is built from the repository root, narrowed by `Dockerfile.dockerignore` to `backend/` and
`frontend/` (without `node_modules`, `.angular` or a local app build). A Node stage runs `npm ci` and
`ng build profile`; the Go stage copies that build into `backend/internal/spa/dist` and compiles with
`CGO_ENABLED=0`, so an app that does not build fails the image. Building needs only docker with
BuildKit and git; npm downloads the pinned packages of `frontend/package-lock.json` at build time.

## Run

Configuration is environment variables only:

| Variable | Default | Meaning |
|---|---|---|
| `IDP_PUBLIC_URL` | required | The issuer, e.g. `https://idp.example.com`: scheme and host only, no path or trailing slash; `https` unless the host is `localhost`/loopback. Every absolute URL idp emits is built from it. |
| `IDP_DATABASE_URL` | required | `sqlite:/var/lib/idp/idp.db`, `postgres://user:password@host:5432/idp?sslmode=require`, or `mysql://user:password@host:3306/idp` (MariaDB 10.11+; create the database with `CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`). `sqlite:` URLs take no query parameters: idp sets the SQLite options itself. |
| `IDP_LISTEN_ADDR` | `:8080` (set in the image) | The one HTTP listener. The image's `HEALTHCHECK` probes `127.0.0.1:8080`; changing the address means overriding the healthcheck too. |
| `IDP_LOG_FORMAT` | `json` | `json` or `text`. |
| `IDP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `IDP_SHUTDOWN_GRACE` | `10s` | How long requests in flight get after SIGTERM; requests still running then are cut off and idp exits 1. |
| `IDP_PASSWORD_PEPPER` | required | Secret mixed into every password hash: base64 of at least 32 bytes (`openssl rand -base64 32`). **Back it up with the database**: without it no stored password can be verified (users can still reset theirs by email). |
| `IDP_PASSWORD_PEPPER_PREVIOUS` | none | The old pepper during a rotation: hashes made with it still verify and are replaced at the user's next sign-in. Remove it once users have signed in; the rest reset by email. |
| `IDP_KEY_ENCRYPTION_KEY` | required | Key under which idp encrypts the secrets it must read back (TOTP secrets, the key of the recovery-code hashes, short-lived sealed tokens): base64 of exactly 32 bytes (`openssl rand -base64 32`). **Back it up with the database**: without it every TOTP secret and recovery code stops working (passkeys and passwords keep working). Set it before upgrading to a version that requires it. |
| `IDP_SESSION_IDLE_TIMEOUT` | `8h` | A session unused this long ends. Go duration, not longer than the maximum age. |
| `IDP_SESSION_MAX_AGE` | `168h` | A session ends this long after sign-in, used or not. |
| `IDP_TRUSTED_PROXIES` | empty | Comma-separated addresses or CIDR prefixes of the reverse proxies whose `X-Forwarded-For` is believed. **Required behind a proxy**: left empty, every client looks like the proxy, and the sign-in throttle makes everyone wait for one guesser. idp warns once when it sees the header with this empty. |
| `IDP_SMTP_URL` | required | Mail server for password-reset emails: `smtps://user:password@mail.example.org` (implicit TLS, port 465), `smtp://user:password@mail.example.org:587` (STARTTLS, required), or `smtp://relay:25?tls=none` (plain text, no credentials allowed). |
| `IDP_MAIL_FROM` | `noreply@<host of IDP_PUBLIC_URL>` | Sender address, e.g. `idp <noreply@example.org>`. |

An invalid configuration stops the start with one message naming every offending variable. An unknown
`IDP_*` variable is logged as a warning (by name), which catches typos.

- **Migrations** run at every start, before the port opens; with PostgreSQL or MariaDB concurrent
  starts take a migration lock. A binary older than the database schema refuses to start. There are
  no down migrations: to roll back, restore the backup and run the previous image.
- **Health:** `GET /livez` (process up, the image's healthcheck) and `GET /readyz` (database
  answers; 503 otherwise).
- **SQLite** serialises writers: fine for one instance and a few thousand users. Run more than one
  replica only on PostgreSQL or MariaDB.
- **Reverse proxy:** idp speaks plain HTTP; terminate TLS in front of it, and list the proxy in
  `IDP_TRUSTED_PROXIES`.
- **First administrator:** on the first start against an empty database, `IDP_BOOTSTRAP_ADMIN_USERNAME`
  and `IDP_BOOTSTRAP_ADMIN_EMAIL` create the administrator, who receives an email with a link to set
  a password (valid 30 minutes; afterwards use `/password/forgot`). The link is never logged.
- **Passkeys** are bound to the host name of `IDP_PUBLIC_URL` (the WebAuthn relying-party id).
  Changing that host makes every registered passkey unusable: users sign in with password and their
  other second factor or a recovery code, remove the dead passkeys and add new ones.
- **OpenID Connect.** The issuer is `IDP_PUBLIC_URL`; clients configure themselves from
  `<issuer>/.well-known/openid-configuration`. Endpoints: `/oauth2/authorize`, `/oauth2/token`,
  `/oauth2/jwks`, `/oauth2/userinfo`, `/oauth2/revoke`, `/oauth2/introspect`, `/oauth2/logout`
  (RP-initiated logout). Authorization code with PKCE (S256) only, **for confidential clients too**:
  turn it on where an app needs telling, e.g. Grafana `use_pkce = true` in `[auth.generic_oauth]`,
  oauth2-proxy `--code-challenge-method=S256`, Spring Security a `withPkce()` request customizer.
  Redirect URIs are matched exactly.
- **Clients** are created only through code until the `admin-api` change adds the admin endpoints
  (the development relying party, `development/dev rp`, registers itself that way).
- **Signing keys** (RSA-2048, rotated every 30 days on a schedule every replica computes from the
  clock) are stored encrypted under `IDP_KEY_ENCRYPTION_KEY`, which therefore protects them as well:
  back it up. idp refuses to start when the current key does not decrypt (the message names the key
  and the key-encryption-key id it was made under). If the key encryption key is lost: run
  `DELETE FROM signing_keys;` and start; idp makes a new key, clients fetch the new JWKS when they meet
  its unknown key id, and refresh tokens keep working (they are stored as hashes, not encrypted).
  Never delete the rows because one replica was started with a wrong key: fix that replica's setting.
- **`email_verified` is always `true`.** idp sends no verification email; addresses are set by
  administrators, or by users who hold `write` on themselves. Granting that self-`write` lets a user
  claim any address towards apps that link accounts by email.
- **A user locked out of their second factor** (lost device and recovery codes) cannot be helped
  through the admin app until the `admin-api` change lands. Until then remove their factors in the
  database, after verifying who they are; they then sign in with their password alone:
  `DELETE FROM totp_secrets WHERE user_id = '<id>'; DELETE FROM passkeys WHERE user_id = '<id>';
  DELETE FROM recovery_codes WHERE user_id = '<id>';`
