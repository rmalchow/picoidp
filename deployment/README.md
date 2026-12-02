# Production deployment

One image, `harbor.rand0m.me/public/idp`: the static `idp` binary on alpine. `build.sh` builds it,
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

The image is built from the repository root, narrowed by `Dockerfile.dockerignore` to `backend/`, with
`CGO_ENABLED=0`; building needs only docker with BuildKit and git.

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

An invalid configuration stops the start with one message naming every offending variable. An unknown
`IDP_*` variable is logged as a warning (by name), which catches typos.

- **Migrations** run at every start, before the port opens; with PostgreSQL or MariaDB concurrent
  starts take a migration lock. A binary older than the database schema refuses to start. There are
  no down migrations: to roll back, restore the backup and run the previous image.
- **Health:** `GET /livez` (process up, the image's healthcheck) and `GET /readyz` (database
  answers; 503 otherwise).
- **SQLite** serialises writers: fine for one instance and a few thousand users. Run more than one
  replica only on PostgreSQL or MariaDB.
- **Reverse proxy:** idp speaks plain HTTP; terminate TLS in front of it.
