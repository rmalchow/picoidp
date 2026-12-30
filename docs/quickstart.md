# Quickstart: PicoIDP with Docker Compose

You need a host name with TLS in front (any reverse proxy) and an SMTP server: sign-in codes (the
first administrator's first sign-in, forgotten passwords) go out by mail.

`compose.yml`:

```yaml
services:
  idp:
    image: harbor.rand0m.me/public/picoidp:latest   # the newest release; pin a version tag to hold an upgrade back
    restart: unless-stopped
    environment:
      IDP_BASE_URL: https://idp.example.com          # the issuer: scheme and host, no path
      IDP_PASSWORD_PEPPER: ${IDP_PASSWORD_PEPPER:?}
      IDP_KEY_ENCRYPTION_KEY: ${IDP_KEY_ENCRYPTION_KEY:?}
      IDP_SMTP_URL: ${IDP_SMTP_URL:?}                # e.g. smtps://user:password@mail.example.com
      IDP_MAIL_FROM: "Sign-in <noreply@example.com>"
      IDP_TRUSTED_PROXIES: 172.16.0.0/12             # where the proxy's connections come from
      IDP_BOOTSTRAP_ADMIN_USERNAME: admin            # created only while the directory is empty
      IDP_BOOTSTRAP_ADMIN_EMAIL: admin@example.com
    volumes:
      - data:/data                                   # SQLite: sqlite:/data/idp.db by default
    ports:
      - "127.0.0.1:8080:8080"                        # for the reverse proxy only

volumes:
  data:
```

`.env` next to it (never commit it; back up the two keys together with the database, since
neither can be recovered):

```sh
IDP_PASSWORD_PEPPER=$(openssl rand -base64 32)
IDP_KEY_ENCRYPTION_KEY=$(openssl rand -base64 32)
IDP_SMTP_URL=smtps://user:password@mail.example.com
```

(Write the generated values into the file; `.env` does not run commands.)

Then:

1. `docker compose up -d`. Migrations run at start; `GET /readyz` answers `200` once it is up.
2. Point the reverse proxy for `https://idp.example.com` at `127.0.0.1:8080`.
3. Open `https://idp.example.com/admin/` and sign in as `admin`: the idp mails a code to the admin
   address; enter it, choose a password, and you are signed in.
4. Create a client for each application (a folder's New ▾ → Client), list who may sign in to it, and give the
   application `https://idp.example.com` as its issuer; it finds everything else in
   `/.well-known/openid-configuration`.

The same setup, ready to copy with a `.env.example`, is
[`deploy/compose/sqlite`](../deploy/compose/sqlite/compose.yml); `deploy/compose/postgres`
and `deploy/compose/mariadb` add a database beside it, and `deploy/helm/picoidp` is the Helm
chart for Kubernetes. More: a separate admin host, preconfigured themes and sign-in policy, backups,
upgrades: [`deploy/README.md`](../deploy/README.md) and `/docs/admin/` on your instance.
