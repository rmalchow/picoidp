## Context

### Where logos come from today

The change app-navigation (archived this morning, `openspec/changes/archive/2026-12-05-app-navigation`)
gave each entry of `GET /api/me/applications` (and of its admin-API twin `GET /api/applications`) a
`logo_url`, taken from the client's *login theme*. A login theme (capability `theming`) is the branding
of the server-rendered sign-in pages: wordmark, heading, message, accent colour, logo and background, as
a *default theme* and a *client theme* per client that overrides it field by field. They live in the
`settings` table, one row per scope. A theme logo is fitted into 512 × 128 pixels: it is a wordmark for a
page header.

`writeApplications` in `backend/internal/web/oidc.go` fills `logo_url` with one settings read per listed
application (`directory.Service.ThemeImageDigest(ctx, id, "logo")`), and both apps draw the image in a
box 2.5rem high and up to 6rem wide, with a list-wide 6rem column in My apps so that names line up
(app-navigation design Decision 5).

No release carries this: v0.1.1 was tagged on 2026-12-04, app-navigation landed on 2026-12-05.

### How the other images of the idp work

Two image kinds exist, and this change borrows from both:

| | Avatar (`directory` "Avatar", `profile` "Avatar URL") | Theme image (`theming` "Theme images", "Theme files") |
|---|---|---|
| Accepted | PNG, JPEG, WebP by decoding; ≤ 256 KiB; ≤ 512 × 512 (refused, not scaled) | PNG, JPEG, WebP by decoding; ≤ 2 MiB; ≤ 8192 per side, ≤ 12 582 912 pixels; scaled down to fit |
| Stored | own encoder: JPEG stays JPEG, else PNG | own encoder: logo JPEG/PNG, background JPEG |
| Table | `avatars` (user_id PK, content_type, data, digest, updated_at) | columns of `settings` |
| Served at | `GET /avatars/{user id}` | `GET /theme/{key}/logo` |
| Caching | `no-cache` + ETag, link carries `?v=` + 8 hex digits | immutable for a year when `?v=` matches, else `no-cache` + ETag |
| CORP | `cross-origin` (other sites show the `picture` claim) | `same-origin` |
| Normalised | inline | one at a time per process (`normalizing` semaphore in `directory/image.go`) |

`decodeImage` and `fit` in `backend/internal/directory/image.go` do the checking and the scaling for
both; `normalizeTheme(ctx, data, field, maxW, maxH, opaque)` adds the semaphore and the encoding.

### What the owner modelled the set on

The owner's previous project carries 31 application logos: Simple Icons marks (Simple Icons is a
collection of some 3 500 brand marks as single-path 24 × 24 SVGs, each with its brand colour, published
on npm as `simple-icons`) in their brand colour on a white disc, `viewBox="-7 -7 38 38"` with a white
circle of radius 19 around the 24 × 24 mark. That code is in a work repository; nothing of it is copied.
The geometry (a disc of radius 19 around a 24-unit mark) is all that is taken over, as the owner asked.

## Goals / Non-Goals

**Goals**

- A client's logo is its own setting: none, built-in, or uploaded; independent of its sign-in branding.
- A homelab owner finds the marks of the usual self-hosted applications built in.
- Every place that shows an application shows the same round logo, or the same generic icon.
- The built-in set is reproducible from a pinned upstream release, with its licence recorded.

**Non-Goals**

- No logo on the sign-in pages (Decision 9).
- No SVG upload.
- No logo on the create page: a client gets its logo on its own page after creation.
- No logo in the object page's head (the big kind icon left of the client's name) and no change to the
  Clients list beyond what the chip does.
- No automatic guess of a logo from a client's id or name (the owner's previous project did this; it is
  a convenience the picker's search makes unnecessary).

## Decisions

### Decision 1: One column `clients.logo`, and a table `client_logos` for the bytes

A client's logo is stored as one text column on the client row:

| `clients.logo` | Meaning |
|---|---|
| `''` | no logo |
| `jellyfin` | the built-in logo `jellyfin` (any name of the set) |
| `upload:9b2e…` (`upload:` + the 64 hex digits of the image's SHA-256) | an uploaded image, kept in `client_logos` |

and the bytes of an upload in a new table, shaped as `avatars`:

```sql
CREATE TABLE client_logos (
  client_id     TEXT PRIMARY KEY REFERENCES clients (id) ON DELETE CASCADE,
  content_type  TEXT     NOT NULL,   -- image/png or image/jpeg
  data          BLOB     NOT NULL,   -- re-encoded by the idp, at most 256×256 pixels
  digest        TEXT     NOT NULL,   -- hex SHA-256 of data: the ETag
  updated_at    DATETIME NOT NULL
);
```

(`UUID`/`BYTEA`/`TIMESTAMPTZ` in PostgreSQL; `CHAR(36)`, `MEDIUMBLOB`, `CHAR(64)`, `DATETIME(6)`,
InnoDB, `utf8mb4_nopad_bin` in MariaDB, as `00005_avatars.sql` does; `clients.logo` is `VARCHAR(80)` in
MariaDB, enough for `upload:` and 64 digits.) Migration `00021_client_logos.sql` in all three
directories, **Up only**, as `backend/migrations/README.md` requires (no `-- +goose Down` section:
rollback is "restore the backup and run the previous image").

The MariaDB file holds two DDL statements, and MariaDB commits each at once, outside goose's
transaction; a start that fails between them would run the file again. So it is written to survive a
rerun, as the README asks: `ALTER TABLE clients ADD COLUMN IF NOT EXISTS logo VARCHAR(80) NOT NULL
DEFAULT ''`, then `CREATE TABLE IF NOT EXISTS client_logos (…)` with the foreign key named
`CONSTRAINT client_logos_client_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE`
(constraint names are database-wide in MariaDB; a generated one is known to nobody). SQLite and
PostgreSQL run the file in one transaction and need neither guard; SQLite enforces the cascade because
the idp opens it with `foreign_keys(1)` (`internal/db/db.go`).

Why the value carries the digest: every place that shows a client needs its logo URL, and the URL of an
upload carries a version from the digest (Decision 6). With the digest on the client row, the URL is
computed from the row that is read anyway: the gate query of My apps, the listing and reference queries
of the admin API. No extra query, no per-client read.

The invariants are kept by the directory's writes, in one transaction whose **first read of the
client is a locking read** (`SELECT … FOR UPDATE`): setting a built-in name or `''` deletes the
`client_logos` row; storing an upload writes the row and sets `upload:<digest>`.

Why every client update locks, not only one naming `logo`: `UpdateClient` writes all of
`clientSettingsCols` from the row it read, and `logo` joins them. Without a lock, two requests on
PostgreSQL (read committed) can go:

```
PATCH {"display_name": "Wiki"}          PUT …/logo (image)
read wiki: logo = ''
                                        lock wiki; write client_logos; logo = 'upload:9b2e…'; commit
write name = 'Wiki', logo = ''  ← the upload's marker is lost; its row is dead data
```

And it must be the *first* read: on MariaDB a plain read fixes the transaction's snapshot, and a
locking read after another transaction's commit then fails with "record has changed since last read"
(the comment in `DeleteClient` describes the same trap). So `UpdateClient` and `SetClientLogoImage`
read the client as `DeleteClient` already does, `takeClient(tx.Clauses(clause.Locking{Strength:
"UPDATE"}), &c, id)`, which also keeps `takeClient`'s refusal of the built-in admin client. (SQLite drops
`FOR UPDATE`; its writes are serialised by `BEGIN IMMEDIATE`.) The existing `lockClient` in
`directory/settings.go` reads only `id` and `slug`; the logo writes need the whole row (old value, the
audit's `client_id`), so it is not reused. A row in `client_logos` without `upload:` on the client cannot arise
except by hand; it would be dead data, never served (the file route checks the client's value).

Rejected:

- **Two columns, `logo_builtin` and `logo_digest`.** Two values that must never both be set, with
  the "which one wins" question for a row where they are. One column cannot hold both.
- **The digest only in `client_logos`, joined or batched like `AvatarDigests`.** One more query in
  every list and reference rendering and in the gate query, for a value that changes only on upload.
- **The bytes in `clients`.** Every `SELECT *` of a client (the token endpoint reads clients on every
  request) would carry up to some hundred KiB.
- **Reusing the client theme's logo, as app-navigation did.** A wordmark for a sign-in page header is
  not an application icon; tying them forces an administrator to change the sign-in page to change My
  apps, and the other way round (see proposal).

### Decision 2: The built-in set

78 marks, from Simple Icons 16.39.0 (the current release on 2026-12-05), named by their Simple Icons
*slug* (the lowercase name Simple Icons files them under, e.g. `homeassistant`, `wikidotjs`), titled by
their Simple Icons title except where noted, coloured by their Simple Icons brand colour:

| Title | Name | Colour |
|---|---|---|
| Actual Budget | actualbudget | #6b46c1 |
| AdGuard | adguard | #68bc71 |
| Ansible | ansible | #ee0000 |
| Argo CD (Simple Icons: Argo) | argo | #ef7b4d |
| Audiobookshelf | audiobookshelf | #82612c |
| Authentik | authentik | #fd4b2d |
| Bitwarden | bitwarden | #175ddc |
| BookStack | bookstack | #0288d1 |
| Calibre-Web | calibreweb | #45b29d |
| Codeberg | codeberg | #2185d0 |
| Confluence | confluence | #172b4d |
| Discourse | discourse | #000000 |
| Element | element | #0dbd8b |
| Emby | emby | #52b54b |
| FreshRSS | freshrss | #0062be |
| Frigate | frigate | #000000 |
| Ghost | ghost | #15171a |
| Gitea | gitea | #609926 |
| GitLab | gitlab | #fc6d26 |
| Grafana | grafana | #f46800 |
| Homarr | homarr | #fa5252 |
| Home Assistant | homeassistant | #18bcf2 |
| Immich | immich | #4250af |
| InfluxDB | influxdb | #22adf6 |
| Jellyfin | jellyfin | #00a4dc |
| Jira | jira | #0052cc |
| Jitsi | jitsi | #97979a |
| Jupyter | jupyter | #f37626 |
| Karakeep | karakeep | #000000 |
| Kibana | kibana | #005571 |
| Kubernetes | kubernetes | #326ce5 |
| Longhorn | longhorn | #5f224b |
| Mastodon | mastodon | #6364ff |
| Matrix | matrix | #000000 |
| Mattermost | mattermost | #0058cc |
| Mealie | mealie | #e58325 |
| MinIO | minio | #c72e49 |
| n8n | n8n | #ff91ac |
| Nextcloud | nextcloud | #0082c9 |
| Nginx Proxy Manager | nginxproxymanager | #f15833 |
| Node-RED | nodered | #8f0000 |
| ntfy | ntfy | #317f6f |
| openmediavault | openmediavault | #5dacdf |
| OpenProject | openproject | #0770b8 |
| OpenSearch | opensearch | #005eb8 |
| OpenVPN | openvpn | #ea7e20 |
| Outline | outline | #000000 |
| ownCloud | owncloud | #041e42 |
| Paperless-ngx | paperlessngx | #17541f |
| Pi-hole | pihole | #96060c |
| Pixelfed | pixelfed | #6366f1 |
| Plex | plex | #ebaf00 |
| Portainer | portainer | #13bef9 |
| Prometheus | prometheus | #e6522c |
| Proxmox | proxmox | #e57000 |
| qBittorrent (Simple Icons: qbittorrent) | qbittorrent | #2f67ba |
| Radarr (Simple Icons: radarr) | radarr | #ffcb3d |
| Rancher | rancher | #0075a8 |
| Rocket.Chat | rocketdotchat | #f5455c |
| SearXNG | searxng | #3050ff |
| SonarQube (Simple Icons: SonarQube Server) | sonarqubeserver | #126ed3 |
| Sonarr (Simple Icons: sonarr) | sonarr | #2596be |
| Sonatype Nexus (Simple Icons: Sonatype) | sonatype | #1b1c30 |
| Syncthing | syncthing | #0891d1 |
| Synology | synology | #b5b5b6 |
| Tailscale | tailscale | #242424 |
| Traefik Proxy | traefikproxy | #24a1c1 |
| Transmission | transmission | #d70008 |
| TrueNAS | truenas | #0095d5 |
| Uptime Kuma | uptimekuma | #5cdd8b |
| Vault | vault | #ffec6e, drawn #000000 (1.20:1 on white, Decision 4) |
| Vaultwarden | vaultwarden | #000000 |
| Vikunja | vikunja | #196aff |
| Wallabag | wallabag | #3f6184 |
| Wiki.js | wikidotjs | #1976d2 |
| WireGuard | wireguard | #88171a |
| WordPress | wordpress | #21759b |
| Zulip | zulip | #6492fe |

The script's input is this list of names with the six title overrides; names, titles and colours of
the output are read from the release, so the generated files, not this table, are the truth once the
script has run.

How the list was drawn up:

- **Every application the owner named that Simple Icons 16.39.0 has under CC0** (Decision 3):
  Jellyfin, Transmission, Mastodon, Matrix, Element, Grafana, Gitea, GitLab, Nextcloud, Proxmox, Home
  Assistant, Immich, Paperless-ngx, Vaultwarden, Bitwarden, Portainer, Plex, Sonarr, Radarr,
  qBittorrent, Syncthing, Audiobookshelf, Pi-hole, AdGuard, Uptime Kuma, FreshRSS, Wiki.js, Outline,
  BookStack, Mattermost, Rocket.Chat, Kubernetes, Argo CD, Prometheus, Vault, MinIO.
- **The rest of the owner's previous set that is general software**: Rancher, WireGuard, OpenVPN,
  Kibana, OpenSearch, SonarQube, Sonatype Nexus, Longhorn, Ansible (for AWX), Jira, Confluence,
  OpenProject.
- **More self-hosted applications that usually sit behind an OpenID Connect provider** and that Simple
  Icons has under CC0: Actual Budget, Authentik, Calibre-Web, Codeberg, Discourse, Emby, Frigate, Ghost,
  Homarr, InfluxDB, Jitsi, Jupyter, Karakeep, Mealie, n8n, Nginx Proxy Manager, Node-RED, ntfy,
  openmediavault, ownCloud, Pixelfed, SearXNG, Synology, Tailscale, Traefik Proxy, TrueNAS, Vikunja,
  Wallabag, WordPress, Zulip.

**Missing**, and why:

| Application | Why not in the set |
|---|---|
| Navidrome | not in Simple Icons 16.39.0 |
| Miniflux | not in Simple Icons 16.39.0 |
| NetBird | not in Simple Icons (the owner's previous set drew it by hand from the wordmark; not reproducible from the package) |
| Forgejo | Simple Icons lists it under CC-BY-SA-4.0, not CC0 |
| Keycloak | Simple Icons lists it under a custom licence (the Linux Foundation's trademark usage terms) |
| Harbor | likewise, custom (Linux Foundation) |
| Git | CC-BY-3.0 |
| Jenkins | CC-BY-SA-3.0 |
| HedgeDoc | AGPL-3.0-or-later |
| PeerTube | CC-BY-SA-4.0 |
| Lidarr, Prowlarr, Bazarr, Readarr, Overseerr, Jellyseerr, Kavita, Komga, PhotoPrism, Linkding, Linkwarden, Headscale, Zabbix, Gotify, Planka, Wekan, Kanboard, DokuWiki, MediaWiki, Open WebUI | not in Simple Icons 16.39.0 |

An administrator of any of these uploads the application's own icon (Decision 5).

Left out on purpose although Simple Icons has them: plain infrastructure without a sign-in of its own
(Docker, NGINX), desktop or TV software (Kodi, Obsidian, Joplin), and anything work-specific.

Rejected: **the whole of Simple Icons** (some 3 500 marks, about 15 MB of SVG in the binary, a picker grid
nobody can scan, and every licence question of the collection). **Only the owner's list** (36): the
point of a built-in set is that the usual homelab application is in it.

### Decision 3: CC0 marks only, and what is recorded

Simple Icons as a project is released under CC0 1.0, but its data file gives some marks a licence of
their own (`"license": {"type": "CC-BY-SA-4.0"}` for Forgejo, for example), and its `DISCLAIMER.md`
reminds users that the marks remain their owners' trademarks. A CC-BY or CC-BY-SA mark in the binary
would oblige the idp to carry attribution (and, for SA, to license adaptations alike); an AGPL mark is
worse; a "custom" entry points at terms someone would have to read and keep reading.

So the script takes a mark only when its entry has **no `license` field, or `CC0-1.0`**, and fails
(names the mark, writes nothing) when a listed mark has another licence, so an upstream licence change
is noticed when the set is regenerated. The set is recorded in `backend/internal/applogos/NOTICE.md`:
source (Simple Icons, https://simpleicons.org, npm `simple-icons` 16.39.0), licence (CC0 1.0), and the
trademark note ("The marks are trademarks of their respective owners. Their use here identifies the
applications and implies no endorsement."). `README.md` gets the same two sentences under its licence
section. Each SVG carries its title in `<title>`.

Rejected: **a vendored copy of the Simple Icons package or a `devDependency`.** The package is some 26 MB unpacked;
`npm ci` in CI would install it on every run for files that change only when someone regenerates them.
The script fetches the pinned tarball with `npm pack simple-icons@16.39.0` into a temporary directory
(npm checks it against the registry's integrity hash) and deletes it afterwards.

### Decision 4: The drawing

Each built-in file is, for Jellyfin:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>Jellyfin</title><circle cx="12" cy="12" r="19" fill="#fff"/><path fill="#00a4dc" d="…the Simple Icons path…"/></svg>
```

The mark is Simple Icons' 24 × 24 path unchanged, centred on a white disc of radius 19 (the disc's
diameter 38 is the viewBox, so the disc fills the image and the mark takes 24/38, about 63 %, of it).
A white disc reads on both colour themes of the apps; on the light theme its edge is drawn by the kit
component (Decision 7), not by the file.

**Brand colour kept, except where it would vanish.** Simple Icons' colours are the brands' own; many
have less than 3:1 against white (Jellyfin 2.86:1, GitLab 2.86:1, Plex 1.97:1, Element 2.42:1), the
WCAG threshold for graphics. Logos are exempt from WCAG's contrast rules (the mark is not the only
carrier of meaning: the application's name is printed beside it everywhere), and recolouring Jellyfin's
cyan would make it not Jellyfin. But a mark below **1.5:1** is close to invisible on white, so the
script draws it black instead: in this set, Vault only (`#ffec6e`, 1.20:1), as the owner's previous set
did. The threshold is the script's constant; the generated file is the truth.

Rejected: **3:1 as the threshold.** It would turn some twenty marks black or dark, among them the most
recognisable (GitLab's orange, Jellyfin's cyan, Plex's yellow). **Darkening to 3:1 instead of black.**
A shifted brand colour is a wrong brand colour; black is at least the usual one-colour form of a mark.
**A coloured disc with a white mark** (the "app icon" look). Needs a contrast decision for every mark
the other way round, and Simple Icons marks are designed as positive shapes, some of which (Matrix,
Discourse) read poorly inverted.

### Decision 5: Uploaded logos follow the theme logo rules, fitted into 256 × 256

An upload is checked exactly as a theme image (PNG, JPEG or WebP recognised by decoding, at most 2 MiB,
at most 8192 pixels per side and 12 582 912 pixels in all, the size read from the header before
decoding, one normalisation at a time per process), then scaled down, never up, to fit 256 × 256 and
encoded by the idp: JPEG for a JPEG, PNG for PNG and WebP. In code: `NormalizeClientLogo(ctx, data)` =
`normalizeTheme(ctx, data, "logo", 256, 256, false)`, sharing the semaphore, so a client logo and a
theme image are never decoded at the same time either.

Worked examples:

| Upload | Stored |
|---|---|
| `jellyfin.png`, 1024 × 1024 PNG with transparency, 140 KiB | PNG 256 × 256, transparency kept |
| `immich.webp`, 512 × 512 | PNG 256 × 256 |
| `wiki.jpg`, 300 × 120 JPEG | JPEG 256 × 102 |
| `small.png`, 64 × 64 | PNG 64 × 64 (never scaled up) |
| `logo.svg`, sent as `image/svg+xml` (what the browser declares for it) | refused: 415, before the body is read (admin-api "Admin API conventions") |
| `logo.svg` renamed `logo.png`, sent as `image/png` | refused by decoding: 422 naming `logo`, "must be a PNG, JPEG or WebP image" |
| 3 MiB PNG | refused before reading further: 413 naming `logo` |

256 × 256: the logo is shown at 2.5rem (40 CSS pixels) in lists and at most 4rem in the editor; 256
covers three-times displays with room. A stored image is then at most some 260 KiB (a 256 × 256 RGBA
PNG that does not compress), so no stored-size limit beyond the theme rules' is needed.

Rejected: **the avatar rules** (≤ 256 KiB, ≤ 512 × 512, refused rather than scaled). Application icons
are commonly shipped as 512, 1024 or larger PNGs; refusing them makes the administrator resize by hand
what the idp can fit. **SVG upload**: an SVG is a document with scripts and external references; making
one safe means sanitising XML, which the idp does nowhere and which the owner ruled out.

### Decision 6: The logo URL and the two file routes

A client's *logo URL* is host-relative, so it loads from whichever host the app runs on (the base host
or the admin host) within the apps' `img-src 'self'`:

| `clients.logo` | logo URL |
|---|---|
| `''` | none (`null`, or absent in the application lists) |
| `jellyfin` | `/static/app-logos/jellyfin.svg` |
| `upload:9b2e4c58…` | `/client-logos/0193a4c2-5d1e-7b7a-9c3e-2f61d0a4b8e1?v=9b2e4c580d1f3a7e` |

The version parameter is the first 16 hex digits of the digest, as `version()` in
`backend/internal/web/theme.go` makes it for theme files.

**`GET /static/app-logos/{name}.svg`** serves the embedded file: `Content-Type: image/svg+xml`,
`Cache-Control: public, max-age=604800` (a week, as the favicon), `X-Content-Type-Options: nosniff`,
`Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: same-origin`.
A name outside the set is 404. The files are the idp's own; the CSP is the backstop for someone opening
one directly (an SVG in an `<img>` runs nothing anyway).

**`GET /client-logos/{client object id}`** serves an upload: its stored content type, an ETag of its
digest, `Cache-Control: no-cache`, the same three security headers. A client whose `logo` is not an
upload, an unknown id and a malformed id are all 404; a query string does not change the response. This
is the avatar's caching (`profile` "Avatar URL"): the browser revalidates each time with
`If-None-Match` and gets a 304 without the body; a new upload has a new `?v=`, so links change anyway.

Both are registered in `mountShared`, served on both hosts without authentication, as avatars and theme
files are. Platform "Host routing" names what the admin host serves; client logos join that list (the
built-in files are under `/static/`, already listed as the pages' static files, but the requirement's
wording is changed to name them too).

Why `same-origin` and not the avatar's `cross-origin`: an avatar is the OpenID Connect `picture` claim,
shown by relying parties on their own origins; a client logo has no such consumer. Why no
authentication: the sign-in pages' theme logos are public too; a client logo reveals that a client with
that object id exists and what it looks like, and object ids are random UUIDs (v7) that only readers of
the directory and the client's users see.

Rejected: **immutable caching for `?v=` matches, as theme files.** It needs the version check and two
code paths; the owner asked for the existing semantics, and the avatar's are the simpler of the two.
**Serving the built-in set from the Angular apps' `public/` directories.** Each app would carry its own
copy, and the backend, which validates names and builds URLs, would not have the files; one embedded
set in the binary serves both apps and both hosts.

### Decision 7: The kit component `idp-app-logo`

`frontend/projects/kit/src/app-logo.ts`, exported from `@idp/kit`:

```
<idp-app-logo [src]="a.logo_url ?? null" />           size from the CSS variable --app-logo-size (2.5rem)

 src set, built-in (.svg)    src set, upload             src null
   ╭─────╮                     ╭─────╮                     ╭─────╮
  │  ◉   │  white disc         │▓▓▓▓▓│  image fills the    │  ⏚  │  neutral disc,
   ╰─────╯  in the file        ╰─────╯  disc (cover)       ╰─────╯  kit icon `app`
  1px ring --color-border     1px ring --color-border     --color-surface-hover / --color-text-muted
```

- With a source: an `<img alt="">` (the name always follows the logo), round (`border-radius: 50%`),
  `object-fit: cover`, with a 1px ring in `--color-border` so a white disc has an edge on a white card.
  An upload fills the disc as an avatar does: application icons are square, and the circle trims only
  their corners.
- Without: a `<span>` disc of the same size, `--color-surface-hover` with the kit's `app` icon (the Lucide
  plug the admin app already uses for the client kind) in `--color-text-muted`. Not a brand mark, the
  same disc shape, the same in both colour themes.
- Used by My apps (`apps.ts`), the Overview's My applications (`overview.ts`), the Logo card and its
  picker (Decision 8) and the entity chip (Decision 10).

Since every logo is now a disc of one size, My apps no longer needs the 6rem logo column of
app-navigation's Decision 5 (`.logos`, `hasLogo()` go), and the Overview's tile drops its 6rem logo
box for the same disc.

The price of `cover`: an upload that is not square is cropped to its middle. A 300 × 120 wordmark,
stored as 256 × 102, shows as its central square; an administrator who wants all of it uploads a square
icon. Application icons are square almost always, and a disc that sometimes holds a letterboxed strip
would be the worse default.

Rejected: **reusing `idp-avatar`.** Its fallback is the initials of a name and its colours are the
accent's; an application without a logo needs the neutral plug, and bending one component to two
fallbacks is more code than a second small one. **`object-fit: contain`** for uploads: a wide image
becomes a thin strip in a circle. **An `<img>` and an `<idp-icon>` per call site, as app-navigation chose.** That decision
weighed two call sites with a box and no disc; there are now four, each needing the round frame, the
ring and the neutral fallback. **Containing an upload inside the white disc** (like the built-in marks,
at 63 %): a square icon with its own background would show as a square inside a white circle.

### Decision 8: The Logo card in the client editor

The client editor (`client-editor.ts`, the client's Attributes tab) gets a card between "Identity and
protocol" and "Who may sign in", in a new component `client-logo.ts`:

```
┌ Logo ─────────────────────────────────────────────────────────────────── [Change…] ┐
│  (◉)  Jellyfin · built-in                                                          │
└────────────────────────────────────────────────────────────────────────────────────┘

after "Change…":
┌ Logo ──────────────────────────────────────────────────────────────────── [Close] ─┐
│  (◉)  Jellyfin · built-in                                                          │
│  [ Search logos…  jel         ]                      [⇪ Upload image…]             │
│  ┌──────┐ ┌──────┐                                                                 │
│  │  ⏚   │ │ (◉)  │                                                                 │
│  │ None │ │Jelly…│ ← aria-pressed="true", the current one                          │
│  └──────┘ └──────┘                                                                 │
│  PNG, JPEG or WebP, at most 2 MiB; scaled down to 256 × 256.                       │
└────────────────────────────────────────────────────────────────────────────────────┘
```

- The current logo is shown with what it is: "‹title› · built-in", "Uploaded image", or "No logo".
- "Change…" appears only for a caller holding `write` on the client; without it the card shows only the
  current logo.
- The grid lists "None" first, then the built-in logos by title, filtered as the administrator types
  (case-insensitive, matching title or name, so `home` finds Home Assistant and `wiki` Wiki.js). Each
  cell is a `<button aria-pressed>` with the disc and the title.
- "Upload image…" is a `<label>` styled as a button, wrapping a visually hidden `<input type="file"
  accept="image/png,image/jpeg,image/webp">`, as the theme editor's image uploads are; the file is sent as
  the body of `PUT /api/clients/{id}/logo` with its own content type. Rejected: a `<button>` that clicks
  the hidden input from script, which needs a template reference and a click handler for what a label
  does natively, and would differ from the theme editor's upload.
- Every choice is applied at once and answered with the client, which replaces the editor's object
  (the `changed` output the principals already use); a notice says what changed ("Jellyfin now has the
  built-in logo Jellyfin."); an error stays in the card (`kit-msg bad`), the previous logo in place.
  The panel stays open after a pick, so a wrong pick is one more click.

Why its own card and its own operation, not a field of the attribute form: the upload is a request of
its own (a body, not JSON), and a built-in pick that waited for the form's Save while an upload did not
would be two behaviours in one place. Principals already work this way.

Rejected: **a dialog.** The admin app has none; its pickers are inline (`idp-picker`). **A `<select>`
of names.** Seventy-eight text entries are not a logo picker; the owner asked for a grid. **The card
first, above Identity and protocol.** The attributes are what an administrator comes to the page for;
the logo is decoration.

### Decision 9: The sign-in page does not show the client's logo

The sign-in pages' look is the login theme's: the header shows the theme's logo or the built-in
PicoIDP mark (`theming` "Themed pages"). Adding the application logo there would add a second logo to
the header or a new place in the card, new CSS, new golden pages, and a rule for how it interacts with
the theme logo. An administrator who wants the Jellyfin mark on Jellyfin's sign-in page uploads it as
the Jellyfin client theme's logo, as today. And the sign-in page is where phishing pages copy brand
marks; the idp's own page gains no trust from showing the application's.

Rejected: **"Sign in to ‹logo› Jellyfin" under the heading.** The heading is the theme's text
(`theming` "Themes"), already settable per client; a logo beside it is the theme's business, and the
theme already has a logo. Revisit if the owner asks.

### Decision 10: Logos over the admin API, and in entity chips

- **Objects.** `objectsOf` (lists, search, `GET /api/objects/{id}` and the answers of writes) adds to a
  client `"logo"` (`""`, the built-in name, or `"upload"`) and `"logo_url"` (or `null`).
- **References.** `refsOf` (the related objects named in a response: principals, ACL entries, audit
  targets) adds `"logo_url"` to a readable client, beside its `display_name`.
- **Entity chip.** `chip.ts` draws, for every client, `<idp-app-logo [src]="logo_url ?? null">` in
  place of the kind icon: the logo, or the generic disc. The owner's addendum asks for the generic icon
  "everywhere a logo is shown", and a chip shows client logos, so a Clients list mixes no bare plugs with
  discs. A reference the caller cannot read carries no `logo_url` and gets the generic disc too, which
  reveals nothing. The chip's size classes scale the disc to the icon's size.

  Rejected: **the kind icon for a client without a logo** (the first draft of this change). It is the
  same plug, but bare and in the kind's colour, beside discs in the same list: two drawings for "no
  logo", against the addendum's "everywhere".

`"upload"` in a read is a marker, not the digest: the digest stays an implementation detail of the
URL. A `PATCH` body may not carry the whole read object (read-only keys such as `id`, `permissions`
and `logo_url` are unknown fields and refused), but a script that copies the writable fields of a read,
`logo` among them, must not lose an upload by doing so. So a `PATCH` naming `"logo": "upload"` changes
nothing when the client has an upload, and is refused with 422 naming `logo` otherwise ("upload an
image with PUT …/logo").

Rejected: **a `DELETE /api/clients/{id}/logo`** next to the `PUT`, as theme images have. `{"logo": ""}`
already removes any logo, built-in or uploaded; a second way to the same state is one more route.
**`GET /api/app-logos`** for the picker's list. The list is fixed per build; a generated TypeScript file
(`app-logos.ts`: `{ name, title }[]`) costs nothing at run time, and the backend validates names
against its own embedded set either way.

### Decision 11: Directory and audit

- `Client` gains `Logo string` (`gorm:"column:logo"`); `ClientPatch` gains `Logo *string`. Validation
  (in the directory, as every client setting): `""`, a name `applogos.Has(name)` knows, or `"upload"`
  under the rule of Decision 10; anything else is refused naming `logo` ("is not a built-in logo").
  `logo` joins `clientSettingsCols`.
- `UpdateClient` reads the client with a locking read (Decision 1) on every call.
- `SetClientLogoImage(ctx, actor, id, img ThemeImage)` reads the client with the same locking read,
  replaces its `client_logos` row, sets `logo` to `upload:<digest>` and `updated_at`, and records the event; `ClientLogo(ctx, id)`
  returns the stored image only when the client's value is `upload:…`.
- `backend/internal/applogos` holds `//go:embed *.svg`, `Has(name) bool` and `File(name) ([]byte,
  bool)` for the file route; `NOTICE.md` sits beside the files in the repository and is not embedded
  (no route serves it). A package of its own so that `directory` (validation) and `web` (serving) both
  import it without importing each other.
- **Audit**: every change of the logo is a `client.update` event with `changes.logo = [old, new]`, each
  value `""`, a built-in name, or for an upload `{"content_type": "image/png", "bytes": 48211, "width":
  256, "height": 256}` (an old upload by content type and bytes, read from the row being replaced). No
  image data, as `theme.update` describes images.

Worked example, carol picks Jellyfin, then uploads a PNG, then removes the logo:

```
client.update  jellyfin  changes.logo: ["", "jellyfin"]
client.update  jellyfin  changes.logo: ["jellyfin", {"content_type":"image/png","bytes":48211,"width":256,"height":256}]
client.update  jellyfin  changes.logo: [{"content_type":"image/png","bytes":48211}, ""]
```

- **At creation.** `POST` of a client takes the same body type as `PATCH`, so it accepts `logo` too, a
  built-in name or `""` only (an upload needs the client to exist first; `"upload"` is refused naming
  `logo`). The admin app's create page offers no logo (Goals); the field is accepted rather than ignored,
  because a field the API silently drops is worse than one more accepted value. `client.create` and
  `client.delete` record `logo` among the client's settings, as the API names it (`""`, the name, or
  `"upload"`, never the digest). Rejected: refusing `logo` on create as an unknown field, which would need
  a second body type for one key.

Rejected: **events of their own (`client.logo.set`, as `user.avatar.set`).** The logo is a client
setting like the launch URL; one event kind for client settings keeps the audit filter and the
admin app's change rendering as they are.

### Decision 12: Tests

The owner's no-test mode of 2026-12-05 applies to this series: no new test and no check run in this
change; one combined run at the end of the series. Existing tests that the change touches:

- `frontend/projects/profile/src/app/apps.spec.ts` and the Overview's: they stub applications without
  `logo_url`; the generic disc replaces the plain icon, and any assertion on `.logo` markup is adapted.
- `backend/internal/oidc/gate_test.go` compares client ids only.
- `backend/internal/web` tests that build clients through the directory get `logo = ''` from the
  column default.

## Risks / Trade-offs

- **Theme logos no longer mark applications.** A client whose theme has a logo showed it in My apps
  since this morning; afterwards it shows the generic icon until a logo is picked. No release carried
  the old behaviour.
- **Trademarks.** The marks identify the applications they name, in a list of those applications, which
  is the use Simple Icons exists for; the notice says they are their owners' marks.
- **Upstream drift.** A mark that Simple Icons redraws or relicenses changes only when the script is
  rerun against a new pinned version; the script refuses a non-CC0 mark rather than taking it silently.
- **Binary size.** 78 single-path SVGs, about 120 KB in all.
- **Low-contrast brand colours.** Some marks are faint on white (Plex 1.97:1, Uptime Kuma 1.73:1,
  Radarr 1.51:1, just above the 1.5 threshold); accepted as their brands' colours (Decision 4). Radarr
  turns black if a later Simple Icons release lightens it by a shade; the generated file says which.
- **Stale built-in files after an upgrade.** `/static/app-logos/{name}.svg` carries no version and is
  cached for a week, as the favicon: when a regenerated set redraws a mark, a browser may show the old
  drawing for up to a week. Accepted: a redrawn mark is still the same application's mark; a version
  parameter would need the build's version threaded into every logo URL for a cosmetic week.

## Migration Plan

Migration `00021_client_logos.sql` (all three dialects) adds the column with default `''` and the
table; every existing client has no logo. Rollback is the project's usual one (restore the backup, run
the previous image): migrations are Up only, and an older binary refuses a database at version 21.
