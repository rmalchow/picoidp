# Production deployment

One image, `harbor.rand0m.me/public/picoidp`: the static `idp` binary on distroless (`static-debian12:nonroot`), with the web apps (the
profile app at `/profile/`, the admin app at `/admin/` on the host its layout assigns) and the
documentation (`/docs/` on the base host, public) embedded. `build.sh` builds it,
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
| `IDP_BASE_URL` | required | The issuer, e.g. `https://idp.example.com`: scheme and host only, no path or trailing slash; `https` unless the host is `localhost`/loopback. Every absolute URL idp emits is built from it. Called `IDP_PUBLIC_URL` before the `admin-api` change: idp refuses to start with only the old name and says so. |
| `IDP_ADMIN_URL` | none | A separate host for the admin app and the admin API, e.g. `https://admin.idp.example.com`; same rules as `IDP_BASE_URL`, and its host name must differ from the base URL's (another port is not enough: cookies are not isolated by port). Unset, both live on the base host. |
| `IDP_DATABASE_URL` | required | `sqlite:/data/idp.db`, `postgres://user:password@host:5432/idp?sslmode=require`, or `mysql://user:password@host:3306/idp` (MariaDB 10.11+; create the database with `CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`). `sqlite:` URLs take no query parameters: idp sets the SQLite options itself. |
| `IDP_LISTEN_ADDR` | `:8080` (set in the image) | The one HTTP listener. The image has no `HEALTHCHECK` (distroless, no shell): probe `/livez` and `/readyz` from outside. |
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
| `IDP_MAIL_FROM` | `noreply@<host of IDP_BASE_URL>` | Sender address, e.g. `idp <noreply@example.org>`. |
| `IDP_SETTINGS_FILE` | none | A YAML file of preconfigured theme and sign-in policy settings, the default's and per client; `settings.example.yaml` shows every key. Read once at start; see "Preconfigured settings" below. |
| `IDP_SETTING_<FIELD>` | none | One field of the default's settings, overriding the file: `IDP_SETTING_WORDMARK`, `…_HEADING`, `…_MESSAGE`, `…_ACCENT`, `…_LOGO`, `…_BACKGROUND` (absolute paths), `…_REQUIRE_MFA`, `…_REQUIRE_PASSKEY`, `…_ALLOW_SIGNUP`, `…_REQUIRE_APPROVAL` (exactly `true` or `false`), `…_PASSKEY_KEY_UV`, `…_PASSKEY_KEY`, `…_PASSKEY_SYNCED_UV`, `…_PASSKEY_SYNCED` (`sign-in`, `second-factor` or `none`), `…_SIGNUP_FOLDER` (a folder path such as `/signups`), `…_OVERRIDABLE` (comma-separated policy fields, e.g. `require_mfa, signup_folder`). Empty means unset. |

An invalid configuration stops the start with one message naming every offending variable (and, for
the settings file, every offending key). An unknown `IDP_*` variable is logged as a warning (by name),
which catches typos; an unknown `IDP_SETTING_*` variable with a value stops the start instead, since a
typo there (`IDP_SETTING_REQUIRE_MFAA=true`) would silently leave a security switch off. YAML values
starting with `#` must be quoted, in the settings file and in compose files alike: `accent: #0b5cad`
is `accent:` followed by a comment; write `accent: "#0b5cad"`.

- **Migrations** run at every start, before the port opens; with PostgreSQL or MariaDB concurrent
  starts take a migration lock. A binary older than the database schema refuses to start. There are
  no down migrations: to roll back, restore the backup and run the previous image. **Before every
  upgrade, back up the database and stop every running replica**: the lock protects starts only,
  and a replica of the old version still running breaks (and may break the migration) once a
  migration changes a table it reads.
- **Upgrading to client admission by principals** (migration 00009): a client now admits exactly
  the users, groups and folders listed under "Who may sign in". Clients that were open (every
  active user) list the root folder `/`, which admits the same; restricted clients keep their
  groups. New clients admit nobody until principals are added. Groups listed on a formerly open
  client (for the `groups` claim) now also admit their members: check them before removing `/`.
  (Until migration 00013, `groups_claim = all` passed every group of the user without listing any.)
- **Upgrading to flat groups** (migrations 00010 and 00011): groups no longer contain groups; a
  member of a group is a user. Every user who was in a group through a nested group becomes a
  direct member of it, expiring at the earliest expiry along the way, with the note
  `flattened from nested group …`; the group-in-group memberships are deleted. All of it is
  audited with the actor `system` and the reason "groups no longer nest". Nobody gains or loses a
  group at the upgrade, but afterwards:
  - **removing a user from a former inner group no longer removes them from the outer group**, and
    whoever may manage the inner group's members no longer controls the outer group through it.
    Review the memberships whose note starts with `flattened from`;
  - a group's member listing now shows those users to whoever may read the group;
  - a group that stood for "everyone in a folder" is better replaced by that folder as principal
    (in ACL entries and under "Who may sign in"), which follows the folder's users as they come and
    go.
- **Upgrading to read upwards** (no migration): whoever can read an object can now also read every
  folder above it, up to the root folder: its name, timestamps and own audit events, not its other
  contents. A delegate on `staff/engineering` now sees `/` and `staff` (each listing only the way
  down), and may name them as principals (see the delegation advice).
- **Upgrading to "Send groups claim"** (migration 00013): a client's `groups_claim` (`client` |
  `all`) becomes the toggle `send_groups`, on for every existing client. On, the `groups` scope
  gives the user's groups listed under "Who may sign in"; off, no `groups` claim. Clients that had
  `all` now get only their listed groups: list the groups they need before upgrading.
- **Upgrading to email verification** (migration 00018): every existing user starts with an
  **unverified** email address. Their sessions go on; their next sign-in ends at `/login/email`,
  which mails a code and a link to the address (so a broken SMTP setting now stops those sign-ins).
  Until then `/password/forgot` sends them nothing, and the `email_verified` claim is `false`.
  **Sign in as an administrator once right after upgrading**: an administrator who forgets the
  password before that can only be helped by another administrator's password reset, or by the SQL
  recovery in [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app). Reset
  links mailed before the upgrade stop working (they are bound to the address they went to, which
  old rows do not record); users ask again. Rollback: restore the backup taken before the upgrade
  and run the previous image; the previous image alone refuses schema version 18.
- **Upgrading to paged folder listings** (no migration): `GET /api/folders/{id}/children` answers
  one page, 50 children by default (`limit` up to 200), with `next` and `total`, like the other admin
  listings; children come folders first, then users, groups and clients, each by name. A script that
  read the whole folder from `items` must follow `next` (pass it back as `after`) until it is `null`.
- **Health:** `GET /livez` (process up) and `GET /readyz` (database
  answers; 503 otherwise).
- **SQLite** serialises writers: fine for one instance and a few thousand users. Run more than one
  replica only on PostgreSQL or MariaDB.
- **Reverse proxy:** idp speaks plain HTTP; terminate TLS in front of it, and list the proxy in
  `IDP_TRUSTED_PROXIES`. With `IDP_ADMIN_URL`, route both host names to idp **with the original
  `Host` header** (Traefik does; nginx needs `proxy_set_header Host $host`): idp picks the admin
  host's routes by `Host`, and a rewritten one sends admin traffic to the base host's routes, where
  the admin API is 404 and `/admin` redirects to itself.
- **First administrator:** on the first start against an empty database, `IDP_BOOTSTRAP_ADMIN_USERNAME`
  and `IDP_BOOTSTRAP_ADMIN_EMAIL` create the administrator, who receives an email with a link to set
  a password (valid 30 minutes) and is never logged. Using it also verifies the address. If it
  expires unused, `/password/forgot` sends nothing (the address is not verified yet): start over
  with an empty database, or see [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app).
- **Passkeys** are bound to the host name of `IDP_BASE_URL` (the WebAuthn relying-party id).
  Changing that host makes every registered passkey unusable: users sign in with password and their
  other second factor or a recovery code, remove the dead passkeys and add new ones.
- **Which passkeys count** is part of the sign-in policy (admin app, Settings → Sign-in strength;
  per client where the default lets clients override it), by kind of passkey: a security key or a
  synced passkey (the authenticator's backup-eligible flag), each with or without user verification
  (PIN, biometrics). Each kind may sign in alone (`sign-in`), serve as second factor after the
  password (`second-factor`), or not count (`none`). The built-ins:

  | kind | use |
  |---|---|
  | security key with PIN or biometrics (`passkey_key_uv`) | `sign-in` |
  | security key without (`passkey_key`) | `second-factor` |
  | synced passkey with PIN or biometrics (`passkey_synced_uv`) | `sign-in` |
  | synced passkey without (`passkey_synced`) | `second-factor` |

  The kind is what the authenticator says about itself; idp does not verify the device. An answer
  with user verification never counts less than the same kind without it. See
  [Sign-in policy](/docs/admin/configuration/#which-passkeys-count).
- **Upgrading from `IDP_PASSKEY_LEVEL`.** The variable is no longer used. While it is set, each start
  logs a warning (`IDP_PASSKEY_LEVEL is no longer used: …`), and when none of the default's four
  passkey uses is set, stored or configured, it writes the uses the level stood for once, as one
  `policy.update` by the system:

  | `IDP_PASSKEY_LEVEL` | key with PIN | key | synced with PIN | synced |
  |---|---|---|---|---|
  | `none` | `second-factor` | `none` | `second-factor` | `none` |
  | `second-factor` | `sign-in` | `second-factor` | `sign-in` | `second-factor` |
  | `sign-in` | `sign-in` | `sign-in` | `sign-in` | `sign-in` |

  Then remove the variable. Until you do, resetting all four uses to the built-ins brings its values
  back at the next start. A value other than these three still stops the start.
- **OpenID Connect.** The issuer is `IDP_BASE_URL`; clients configure themselves from
  `<issuer>/.well-known/openid-configuration`. Endpoints: `/oauth2/authorize`, `/oauth2/token`,
  `/oauth2/jwks`, `/oauth2/userinfo`, `/oauth2/revoke`, `/oauth2/introspect`, `/oauth2/logout`
  (RP-initiated logout). Authorization code with PKCE (S256) only, **for confidential clients too**:
  turn it on where an app needs telling, e.g. Grafana `use_pkce = true` in `[auth.generic_oauth]`,
  oauth2-proxy `--code-challenge-method=S256`, Spring Security a `withPkce()` request customizer.
  Redirect URIs are matched exactly.
- **Layouts.** With `IDP_BASE_URL` alone, the admin app is `<base>/admin/` and the admin API
  `<base>/api/…`, beside the sign-in pages, the profile app and `/api/me/…`. With `IDP_ADMIN_URL`
  too, the admin app and the admin API are served only on the admin host; the base host answers 404
  for the admin API and redirects `/admin…` to the admin host. The profile app and `/api/me/…`
  always stay on the base host. Cookies are host-only in both layouts; the admin host signs in
  through idp's own authorization-code flow with PKCE, using the built-in client `idp-admin`
  (not a directory object; the client id is reserved). Signing out on either host ends both.
- **The admin API** is JSON under `/api/` (except `/api/me/…`), authenticated by the browser's
  session cookie (no tokens): browse and edit folders, users, groups and clients, memberships, ACL
  entries, password resets, second factors, client secrets and who may sign in (users, groups, folders), search and the audit
  trail. Every request is checked against the caller's ACL entries; an object the caller cannot
  read is answered 404, like one that does not exist; whoever can read an object can also read the
  folders above it (their attributes, not their other contents); every write is audited with the caller as
  actor. Clients are created there (the development relying party, started by `development/dev up`, registers
  itself through code).
- **Theming** (migration 00014, table `settings`). The sign-in pages can carry a wordmark, a
  heading, a message, an accent colour, a logo and a background: one default theme, and one per
  client that overrides it field by field (an empty field inherits; a page that names no client,
  such as signing in to the profile, shows the default). Set in the admin app, the default on
  Settings (`/admin/settings`, offered to whoever holds `write` on the root folder), a client's on its
  Theming tab (needs `write` on the client), each with a preview; or through the admin API,
  `/api/theme` and `/api/clients/{id}/theme`. Images (PNG, JPEG, WebP up to 2 MiB,
  re-encoded and scaled down) live in the database, so backups grow by them; the pages load them
  and a generated stylesheet from `/theme/…` on the idp itself, so the Content-Security-Policy
  stays as strict as before.
- **Sign-in policy** (migration 00015, the same `settings` table). "Require MFA" makes every
  sign-in to an application include a second factor (an authenticator code, a recovery code or a
  passkey); "Require passkey" makes that second factor a passkey (and so implies MFA). Both exist
  once as the default and once per client; the default also says, per field, whether clients may
  override it, and a client's own value for a field it may not override is kept but has no effect.
  Set on Settings (`/admin/settings`, needs `write` on the root folder) and on a client's Sign-in tab
  (needs `write` on the client), or through `/api/policy` and `/api/clients/{id}/policy`. The
  default also governs the admin app (in both layouts, never a client's override); My profile is
  never affected, so users can always enrol the factor they are asked for. A change takes effect at
  the next sign-in and at the next token refresh: a refresh or code exchange of a sign-in that no
  longer meets the policy is refused (the sign-in is kept and works again if the policy is relaxed).
  Ways back in:
  1. no second factor yet: the "requires two-step sign-in" page links to `/profile/security`;
  2. lost passkey: "Lost your passkey?" on the passkey step leads to a profile sign-in, where an
     authenticator code or a recovery code completes it, and a new passkey can be registered;
  3. no administrator can register a passkey while the default requires one: unset it in the
     database, `UPDATE settings SET require_passkey = NULL WHERE id =
     '00000000-0000-0000-0000-000000000000'` (`require_mfa` likewise).
  What a passkey requirement proves is possession of a passkey registered to the user, not how it
  was registered: any session with a second factor can register one in the profile, and a user
  without any factor enrols the first one from a password-only session (trust on first use).
- **Sign-up** (migration 00016, the same `settings` table). "Allow sign-up", "Require approval" and
  "Sign-up folder" are three more fields of the sign-in policy, with the same default, per-client
  override and lock, set in the same places (Settings → Sign-in, a client's Sign-in tab, the policy
  API). Sign-up is open for a page exactly when its effective "Allow sign-up" is on **and** its
  effective sign-up folder exists: with no folder, or a deleted one, nobody can sign up there (a
  deleted folder is not replaced by the default's). The page's scope is the client of its return
  target (an authorization request), else the default; `idp-admin` follows the default. Setting a
  folder needs `create` on it.
  - **What a new user can reach.** Sign-up writes no ACL entry and no membership: a new user holds
    exactly what the sign-up folder and the folders above it hold as principals, ACL entries and
    client admission alike. The Sign-in section shows the clients admitting them as "Users who sign
    up can sign in to: …", and a client's section warns when its "Who may sign in" does not admit
    the sign-up folder (add the folder, or one above it, to let sign-ups in).
  - **The link.** `/signup` mails a link valid for 24 hours; no account exists before it is used,
    and the address is never looked up at submit. Opening the link creates nothing (mail gateways
    scan links): only "Create account" with the password chosen at sign-up does. At most 30
    verification mails a minute are sent in total; beyond that the form answers as always and a
    warning is logged (without the address).
  - **Approval.** With "Require approval", the account awaits approval: it cannot sign in (its
    owner is told so after the right password) or reset its password. The approvers are the active
    holders of `write` on the new user (recursive `write` on the sign-up folder or above), with no
    cap on recipients, each mailed at most once an hour; when nobody holds it, a warning
    `signup awaits approval, no approver` is logged. Mail is not retried: the Users list's
    "Awaiting approval" filter is the fallback. Approve on the user's page (needs `write`); the user
    is then mailed that they may sign in. **Reject** = delete the user (the same link cannot create
    it again, but the person may sign up anew); **block** = disable the user, which keeps the
    username and email taken.
- **Preconfigured settings** (`IDP_SETTINGS_FILE`, `IDP_SETTING_*`; no migration). Any theme or
  sign-in policy field, the default's and per client (by client id, in the file only), can be fixed
  by configuration. A configured value is **authoritative**: it applies wherever the setting is read,
  the admin app shows the field locked with its source ("Set by the settings file", "Set by
  configuration (IDP_SETTING_ACCENT)"), and the admin API refuses to change it (409 `configured`).
  - **Read once, at start.** A changed file, image or variable applies after a restart. Images are
    read from absolute paths and normalised like uploads (PNG, JPEG or WebP, at most 2 MiB), then
    held in memory.
  - **What stops the start**: a file that is missing, unreadable, not a regular file or over
    64 KiB; invalid YAML or more than one document; an unknown or duplicate key, `null`, a boolean
    other than `true`/`false`, anchors, aliases, merge keys or tags; any value or image the admin API
    would refuse; a malformed client id or folder path, `idp-admin`; a client field that the
    configured `overridable` does not let clients override. Messages name the key and its line,
    never the file's content.
  - **What only warns**: a client id that names no client (its entry is skipped) and a folder path
    that names no folder (sign-up stays closed for that scope; the stored folder does not take its
    place). Both are resolved once at start: a client created or a folder renamed later is picked up
    at the next restart.
  - **Stored values are kept.** Nothing is written to the database at start and nothing is deleted;
    a configured field hides its stored value, which applies again once the field leaves the
    configuration (possibly a stale one). The start's log line `settings configured` lists the
    configured fields per scope, so two logs show what was released.
  - **Nothing is audited**: configuration is the deployment, not an action through idp; keep its
    history with the deployment's files.
  - **A configured default policy applies to the administration at once**, as a stored one does:
    `IDP_SETTING_REQUIRE_PASSKEY=true` locks administrators without a passkey out of the admin app at
    the next start, and nobody can switch it off in the app. Enrol a passkey in My profile (always
    reachable), or remove the setting and restart.
- **Delegation advice.** The meanings of the permissions make some grants stronger than they look:
  - `members` on a group is as strong as the group: the holder can add themselves. Delegate it only
    on groups whose rights the delegate may have.
  - `write` + `credentials` on a user is acting as that user (change the email, send the reset).
  - `create` in a folder (or `admin` on a user plus `create` on a destination) hands out whatever
    that folder and its ancestors hold as principals: a new user created there counts as a member
    of them. Grant folders as principals only rights that everyone who may create in them may have.
  - A non-recursive `create` lets one create objects in the folder but not read or manage them
    afterwards (a drop box); grant `create` recursively, or with other recursive rights, to whoever
    should also manage what they create.
  - Read extends to the folders above, so a delegate may name them as principals: `acl` on a folder
    lets the holder grant rights on it to the folders above it (the root folder: everybody), and
    `write` on a client lets the holder admit them under "Who may sign in" (the root folder admits
    everybody).
- **No administrator left** (the root `admin` entry revoked, `admins` emptied or deleted, the last
  administrator disabled): nothing in idp prevents it, and the bootstrap runs only on an empty
  directory. Recover in SQL by granting a known, enabled user `admin` on the root, recursively
  (`TRUE` instead of `1` on PostgreSQL):
  `INSERT INTO acl_entries (id, target_id, target_path, inherit, principal_id, principal_kind,
  permission, created_at, updated_at) VALUES ('<new uuid>', '00000000-0000-0000-0000-000000000001',
  '/00000000-0000-0000-0000-000000000001/', 1, '<user id>', 'user', 'admin', CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP);`
- **Signing keys** (RSA-2048, rotated every 30 days on a schedule every replica computes from the
  clock) are stored encrypted under `IDP_KEY_ENCRYPTION_KEY`, which therefore protects them as well:
  back it up. idp refuses to start when the current key does not decrypt (the message names the key
  and the key-encryption-key id it was made under). If the key encryption key is lost: run
  `DELETE FROM signing_keys;` and start; idp makes a new key, clients fetch the new JWKS when they meet
  its unknown key id, and refresh tokens keep working (they are stored as hashes, not encrypted).
  Never delete the rows because one replica was started with a wrong key: fix that replica's setting.
- **`email_verified`** is the user's flag: true once a sign-up link, a password-reset link, or the
  code or link of the email verification step (`/login/email`, at sign-in) proved the current
  address receives mail; false after every change of the address (only administrators change it).
  A sign-in of an unverified user creates no session until the address is verified, and
  `/password/forgot` mails only verified addresses. Nobody can set the flag by hand.
- **A user locked out of their second factor** (lost device and recovery codes): after verifying who
  they are, an administrator holding `credentials` on them removes their second factors
  (`DELETE /api/users/{id}/mfa`, audited); they then sign in with their password alone.

## Demo relying party image (not for production)

`harbor.rand0m.me/public/picoidp-rp:<tag>` and `:latest`, built by `TARGET=rp deployment/build.sh`
(same knobs and tags as above; CI does not build it): distroless static, nonroot (65532), entrypoint
`/rp` (`backend/cmd/rp`), plus the seed as `/seed` (`backend/scripts/seed`). For demo stacks that
share the idp's SQLite volume; it writes to the idp's database directly.

**`/rp`** registers itself as the client `RP_CLIENT_ID` at start (creates it if missing, admitting
the root folder; otherwise keeps who may sign in), points its redirect URI at `RP_URL/callback` and
its post-logout URI at `RP_URL/`, and rotates the client secret, kept in memory only: run one
instance per client id. Its look follows the client id: `wiki` a company wiki (groups shown as
roles), `crm` a sales pipeline, anything else (`dev-rp`) the token inspector. Each page keeps the
technical view in a "What the app received" panel. No scripts, no external assets; strict CSP.

| Variable | |
|---|---|
| `RP_ISSUER` | required: the idp's base URL (`IDP_BASE_URL`), checked against `iss` |
| `RP_URL` | required: this app's own public URL, no trailing slash |
| `RP_BACKCHANNEL_URL` | where token, JWKS, userinfo and revocation calls go, e.g. `http://idp:8080` (default `RP_ISSUER`) |
| `RP_CLIENT_ID` | default `dev-rp` |
| `RP_NAME`, `RP_ACCENT` | optional: display name; accent colour as `#rgb` or `#rrggbb` |
| `IDP_DATABASE_URL` | default `sqlite:/data/idp.db` |
| `RP_LISTEN_ADDR` | default `:8080` |

**`/seed`** adds the sample directory (25 people, groups, grants, the clients `wiki` and `crm` with
their themes and sign-in policies; `crm` requires a passkey). The idp must have migrated and
bootstrapped the database first. Rerunnable: what exists is left as it is.

```sh
docker run --rm --entrypoint /seed -v <volume>:/data \
  -e SEED_DOMAIN=example.org -e SEED_PASSWORD=… -e IDP_PASSWORD_PEPPER=… \
  harbor.rand0m.me/public/picoidp-rp:<tag>
```

- `IDP_DATABASE_URL`: default `sqlite:/data/idp.db`.
- `SEED_DOMAIN`: the people's email domain (`<username>@SEED_DOMAIN`).
- `SEED_PASSWORD` (optional): every seeded person and every direct member of `admins` (the bootstrap
  admin) gets this password and a verified email, so they sign in without a mail round trip. It must
  be at least 8 characters and not equal (ignoring case) any of their usernames, emails or email
  local parts; the seed refuses it otherwise, before writing anything. Unset: nobody gets a password.
  With it, the dev-only test account `e2e-admin` is not created: the bootstrap admin administers.
- `SEED_PASSWORD_<USERNAME>` (optional, needs `SEED_PASSWORD`): that user's own password instead, e.g.
  `SEED_PASSWORD_ADMIN`, `SEED_PASSWORD_ALICE` (the username upper-cased). Same rule; a variable naming
  nobody the seed sets a password on is refused.
- `IDP_PASSWORD_PEPPER`: required with `SEED_PASSWORD`, and exactly the idp's, or no password works.
  `IDP_KEY_ENCRYPTION_KEY` is not needed.
