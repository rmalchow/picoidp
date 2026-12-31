# Changelog

All notable changes to PicoIDP are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/).

## [0.9.9] - 2026-12-31

### Added

- **The documentation is searchable in the browser.** The build indexes every page; a search box in the top bar lists
  the pages that match, with an excerpt. It needs no server search, and the policy allows the search script for the
  documentation only.
- **`idp docs export <dir>` writes the documentation to a folder** as plain files, under the paths the server uses.
  It needs no settings. A folder that already holds files is refused, and nothing is written. (Added in 0.9.8.)
- **A compact page for agents** (`/docs/for-agents/`): the endpoints, clients, settings and commands in one place.

### Changed

- **The documentation lives in `docs/public/`** (user and administrator pages alike). The web addresses are unchanged.
  (Since 0.9.8.)
- **Documentation pages are cached for 15 minutes**; the hashed assets for a year. (Since 0.9.8.)
- **The documentation uses Roboto Condensed**, bundled with the site, in light and dark mode. Its logo is the primary
  colour, and the dark-mode colours follow the apps' derivation of the default blue.

## [0.9.6] - 2026-12-30

### Changed

- **Every language speaks to you informally.** The sign-in pages, My profile, the admin app and the emails address
  you as "du" in German, "tú" in Spanish, "tu" in French, "你" in Chinese, and in casual speech in Japanese and
  Korean, instead of the formal forms. The meaning is unchanged; the tone is friendlier. Where a text named a
  person with an honorific, it now uses the plain name.

## [0.9.5] - 2026-12-30

### Changed

- **The device idle limit is documented against refresh gaps.** `IDP_DEVICE_TOKEN_IDLE` names the longest gap a client
  may leave between refreshes: a client that refreshes at most once an hour needs more than one hour. The setting's
  range is unchanged (1h to 43800h).

## [0.9.4] - 2026-12-29

### Added

- **Device sign-ins are listed and can be ended.** A command-line tool that signed in with a device code keeps its
  sign-in with `offline_access`; My profile lists it under Security as "Device sign-ins", with when it was allowed,
  last used and when it ends, and ends it with one action. The administrator's person page lists every sign-in of a
  person under Credentials, ends one, or ends all of a person's device sign-ins at once (mailed to the person,
  recorded in the audit log).
- **Two settings for device sign-ins:** `IDP_DEVICE_TOKEN_IDLE` (default `2160h`, 90 days without use) and
  `IDP_DEVICE_TOKEN_MAX` (default `8760h`, 365 days after the first exchange). They apply to device sign-ins only.

### Changed

- **A device sign-in with `offline_access` outlives the session it was allowed in.** Signing out of My profile, or
  signing out of an application in that browser, no longer ends it; the device keeps refreshing until it ends by its
  limits or is ended. Browser sign-ins with `offline_access` end with their session, as before. A device sign-in
  without `offline_access` still ends with its session. Changing a password, or disabling the user, still ends it.
- **Device sign-ins are judged by the current limits at each use.** A lower `IDP_DEVICE_TOKEN_IDLE` applies to sign-ins
  made before it was lowered, at their next refresh.

## [0.9.2] - 2026-12-29

### Changed

- **A finished device sign-in ends on its result, not on a button.** The page after Allow shows a check mark and
  "Your device is signed in. You can close this page."; the page after Deny has no button either. Their Continue
  button led to `/`, which asked for a sign-in again when the browser held no session of My profile.

## [0.9.1] - 2026-12-24

### Fixed

- **The quickstart and the installation page name v0.9.1.** They named v0.8.1 and v0.9.0; the site that
  serves them is released with the same number.
- **The example compose files note the sign-in settings.** `IDP_SETTING_SECOND_FACTOR_REQUIRED` (every sign-in
  needs a second factor by default) and the admin app's break-glass `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR`
  are described in `deploy/compose/*/compose.yml`. The development stack forwards `IDP_SETTING_SECOND_FACTOR_REQUIRED`.

## [0.9.0] - 2026-12-24

### Changed

- **The theme has five fields: Wordmark, Accent, Top bar style, Logo and Background.** Heading, message, font,
  corners, shadow and logo plate are removed. The sign-in pages show no heading or message; Roboto Condensed is
  the only font (Hebrew still uses Noto Sans Hebrew); corners are medium and the shadow soft. The top bar is
  drawn as **Follow the colour scheme** (the default), **Dark** or **Accent**, set per theme in the Theme editor
  (`IDP_SETTING_TOPBAR` for a preconfigured instance). A logo sits on the top bar without a plate. Migration
  `00018` drops the stored values of the removed fields and removes themes left empty; the top bar style of
  `00017_topbar_style` is kept.
- **The settings `heading`, `message`, `font`, `corners`, `shadow` and `logo_plate` are refused.**
  Remove them from the settings file and from `IDP_SETTING_*` variables before upgrading; the start stops
  while any of them is set. `theme_overridable` names only `wordmark`, `accent`, `topbar`, `logo` and `background`.
- **The build follows picotoot's shape.** The production image's folder is `deploy/` (was `deployment/`):
  `deploy/Dockerfile`, `deploy/build.sh`, `deploy/compose/`, `deploy/helm/picoidp`. There is no `VERSION` file:
  the version is the release tag. A main image is stamped with its 8-character commit, and `idp version` prints
  `picoidp <sha8>`. Main builds the images and release binaries and stages them only after every check passed. A
  `vX.Y.Z` tag promotes the staged build of the tagged commit: it retags the image as `:X.Y.Z` and `:latest`
  without rebuilding, packages the Helm chart at `X.Y.Z` from the tagged checkout, and attaches the files and
  `SHA256SUMS` to the release.

## [0.8.2] - 2026-12-14

### Added

- **Logos for picotoot and picogit in the application logo catalogue**, so a client can pick them
  as its logo in the admin app. Both marks are Apache-2.0, by the author.

## [0.8.1] - 2026-12-13

### Fixed

- **0.8.0 refused every 0.7.0 database** ("database schema is at version 14, older than the last
  0.7.x (version 15)"), untouched. Its baseline held the schema of 0.7.1, which was never released.
  The baseline is now 0.7.0's (`00014_baseline.sql`), and 0.7.1's background presets, corners and
  shadow are migration `00015_theme_looks` on top. Upgrade from 0.7.0 straight to 0.8.1; skip 0.8.0.
  A database that 0.8.0 created empty is refused by 0.8.1 (goose finds version 14 missing): create
  it again with 0.8.1.

## [0.8.0] - 2026-12-13

### Upgrading

- **Upgrading to 0.8 requires 0.7.x.** The migrations of 0.3–0.7 are folded into one baseline per
  database (`00014_baseline.sql`, the schema of 0.7.0; in 0.8.0 wrongly 0.7.1's, see 0.8.1). A database of 0.7.x upgrades as before; one of
  an earlier release is refused at start, untouched: start the newest 0.7.x on it once, then 0.8.
- **Before the upgrade, check the environment** (each point is detailed below): an `IDP_SETTING_*` list
  written comma-separated (`totp,passkey`) or as `none` stops the start; rewrite it as YAML
  (`[totp, passkey]`, `[]`). Per-client token lifetimes are dropped. A client logo picked from the
  built-in catalogue shows the generic icon until it is picked again.
- 0.7.1 was never tagged; its changes ship in this release.

### Added

- **A light and dark switch on the sign-in pages.** A moon or sun button in the top bar of every
  server-rendered page switches the scheme at once; the choice is shared with My profile's and the
  admin app's Dark mode / Light mode on the same host and applies before the page is drawn. The pages
  now allow the idp's own scripts everywhere (still no inline script).

- **Included backgrounds, corners and shadow for the sign-in pages.** A theme's background is now either
  one of seven included backgrounds drawn in its accent colour (Plain, Aurora, Gradient, Dots, Grid, Spectrum, Deep) or an
  uploaded image; choosing one replaces the other. Corners (square to round) and the card's shadow (none,
  soft, strong) are two new theme fields, shown in the admin app's preview. Settings
  `IDP_SETTING_BACKGROUND_PRESET`, `IDP_SETTING_CORNERS`, `IDP_SETTING_SHADOW`.

### Changed

- **The application logo catalogue moved into the admin app.** Picking one of the 251 logos in a
  client's Logo card now uploads it as a 256 × 256 image, like any other logo; the catalogue loads only
  when the choice opens (one compressed download of about 60 KB instead of 251 requests). Its credits
  are a page of the admin app, linked from `/attributions`. Each logo is kept simplified (390 KB of SVG
  became 165 KB), and Open WebUI's mark is drawn as plain shapes.
  **Breaking:** a client whose logo was picked from the catalogue before shows the generic icon until
  its logo is picked again; the admin API refuses a logo given by name (`{"logo": "jellyfin"}`), and
  `/static/app-logos/…` and `/attributions/licenses/…` are gone.

- **`IDP_SETTING_<KEY>` values are YAML, read exactly as the settings file's value for that key.**
  **Breaking** for lists: `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey` is now `[totp, passkey]`,
  `none` is now `[]`, `IDP_SETTING_THEME_OVERRIDABLE=wordmark, heading` is now `[wordmark, heading]`;
  the old forms stop the start with `must be a list of …`. A value starting with `#` is quoted inside
  the variable (`IDP_SETTING_ACCENT='"#0b5cad"'`). Booleans, texts and paths are unchanged, so the
  lock-out recipe `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` still works. The admin app's lock
  now says "Set by configuration" for every configured field.

- **App icon and organisation logo are told apart.** A client's Attributes card is now "App icon",
  its Theming row "Organisation logo", each with a line saying where it shows. **Change…** opens an upload
  box beside the icon that also takes a dropped image, the catalogue below; a choice applies and closes it.
  The Theming logo and background boxes take a dropped image while editing.

- **The client editor's Sign-in requirement reads in rows.** Each setting has its label on the left;
  a first row, **Use the server's**, shows the server's setting faded while the client stores none of
  its own, and switching it off makes the five the client's own, starting from the server's. The hints
  under the Methods and Groups claim fields are gone.

- **No PIN prompt for a passkey after the password.** The second step asks the passkey with user
  verification `discouraged`, so a security key with a PIN is touched instead of asked its PIN on
  every sign-in; where an application requires user verification it is still asked.
- **The built-in background is Aurora.** A theme without a background image now shows its accent and the
  accent's opposite colour glowing on a sky of a third colour instead of the plain page; choose Plain
  to keep the 0.7.0 look.

### Removed

- **Per-client token lifetimes.** The access token, online session, offline idle and offline maximum
  settings are gone from clients, the admin API (`access_token_ttl`, `online_ttl`, `offline_idle_ttl`,
  `offline_max_ttl`) and the admin app; every client uses the former defaults (5 minutes; 8 hours; 30
  days unused, 90 days at most). Migration 00016 drops the columns.

- **Upgrade hints from 0.6.** The former sign-in settings `second_factors` / `passkey_sign_in`
  (`IDP_SETTING_SECOND_FACTORS`, `IDP_SETTING_PASSKEY_SIGN_IN`) still stop the start, now as unknown
  settings without the replacement spelled out (the table is in `deployment/README.md`); a start with
  only `IDP_PUBLIC_URL` stops for the missing `IDP_BASE_URL`.

### Fixed

- **A save in the admin app can no longer undo a disable.** Saving a user reads them under the row's
  lock, so a disable made meanwhile by someone else stays.

### Security

- **Access tokens end with their session.** Userinfo and introspection refuse an access token whose
  session has ended, by idle or maximum age as well as by sign-out, unless it was signed in with
  `offline_access`; a new password, or a factor added or removed, also ends the sign-ins made in the
  other sessions it ends, at once instead of at the next hourly purge.
- **The admin entry no longer piles up cookies.** Each start of `/admin/login` expires the browser's
  earlier admin sign-in flows but the newest, and its return target is bounded like the sign-in flow's:
  a page opening the entry over and over could otherwise fill the browser's cookies for the idp host
  (behind an 8 KB header limit, every request then failed for 10 minutes).
- **Enrolment counts only for administrators.** The sign-in setting's answer gives how many users hold
  which second factor only to callers who may read the sign-in statistics; any other reader, every group
  member among them, gets `null`.
- **A first second factor in My profile needs a code by mail.** Signing in with the password alone no
  longer lets My profile add an authenticator app or passkey to an account that holds none: the code
  mailed to the account's address comes first, as in the sign-in. Whoever has only a password cannot
  bind a factor of their own.
- **"Send sign-in" at most once a minute per user.** A second mail to the same user within a minute is
  refused (429), so a delegate holding `credentials` cannot flood a mailbox from the idp's sender.

## [0.7.0] - 2026-12-12

### Added

- **A local run of the OpenID Foundation conformance suite**, `compliance/run.sh`: it builds PicoIDP from a commit,
  provisions a test user and clients, runs the Basic OP, Config OP and RP-Initiated Logout OP plans unattended and
  saves the results. In this release no test fails; four warnings remain (see `compliance/README.md`). PicoIDP is
  not certified.

- **Five more languages: Spanish, French, Japanese, Korean and Simplified Chinese.** The sign-in pages, My
  profile, the admin app and every email, each formal (*usted*, *vous*, です・ます, 합니다체, 您). The language
  menus list English, Deutsch, Español, Français, 日本語, 한국어, 简体中文; `Accept-Language`, `ui_locales`,
  `IDP_DEFAULT_LANGUAGE` and `ui_locales_supported` offer all seven. The new translations are machine-made
  and await native review (status in `i18n/README.md`). Traditional Chinese (`zh-TW`, `zh-HK`, `zh-Hant`)
  is not matched to Simplified Chinese: such a browser gets its next preference or the default.
- **Prometheus metrics.** Set `IDP_METRICS_ADDR` (e.g. `:9090`) and a second listener serves `GET /metrics`
  in the Prometheus text format; unset (the default), nothing changes. Exported: `picoidp_build_info`,
  `picoidp_http_requests_total{route,code}` and `picoidp_http_request_duration_seconds{route}` (route is the
  routing pattern, never the path), `picoidp_signin_events_total{step,outcome}` (the statistics page's
  series), `picoidp_tokens_issued_total{grant}`, `picoidp_refresh_reuse_total`, `picoidp_db_connections{state}`,
  `picoidp_mails_total{outcome}`, Go runtime figures and `process_start_time_seconds`. No user, client or address
  labels; no new dependency. The port needs no credentials: keep it on an internal network. An address that
  cannot be bound refuses the start.
- **Sign-in pages and mails in German.** The sign-in pages and every email are now in English or German
  (formal *Sie*). A language menu in the top bar (the current language's own name, opening the list of all) switches the language without script and keeps the choice in
  this browser (a cookie, only while it differs from the language the browser gets anyway); a sign-in
  after a pick makes it the user's language, which their later emails use. Without a pick the language
  follows the application's `ui_locales`, then `Accept-Language`, then the new setting
  `IDP_DEFAULT_LANGUAGE` (`en` or `de`, default `en`); the user's language decides emails, not pages. Discovery lists `ui_locales_supported`. Theme texts are shown as written in every language;
  leave the heading empty for a translated one. Migration 00012 adds the nullable column `users.locale`.
- **My profile and the admin app in German.** My profile starts in the browser's language (its
  pick, then `Accept-Language`, then `IDP_DEFAULT_LANGUAGE`; `GET /api/me` names it as `language`) and has the same
  language menu in its top bar; a choice switches at once and is stored as the user's language and the
  browser's pick (`PATCH /api/me` accepts `locale`). Dates follow the language; API errors are shown in
  it by their code. The admin app does the same, storing a choice with the new `PATCH /api/session`
  (`{"locale": "de"}`; `GET /api/session` names the language), which works on a separate admin host too; protocol terms (client, scope, claim, redirect URI) and
  permission names stay English.
- **Device flow** (OAuth 2.0 Device Authorization Grant, RFC 8628) for command-line tools such as `kubectl`
  with `kubelogin`, and TVs. A client with the grant type `urn:ietf:params:oauth:grant-type:device_code`
  (the admin app's **Device flow** switch, now operable, public clients included) asks at
  `POST /oauth2/device_authorization` and polls `/oauth2/token`; discovery names the endpoint and the grant
  type. The user enters the 8-letter code at `/device`, signs in for the application and allows on a
  confirmation page that is always shown, warns against codes sent by someone else, and works only in the
  browser that entered the code. The device's sign-in belongs to that browser session. Wrong codes are
  throttled per client address (forgotten a day after the last), authorizations limited to 30 a minute per
  address. New audit event `device.approve`; `picoidp_tokens_issued_total` gains the grant's URN. Migration
  00013 adds the table `device_authorizations` and widens MariaDB's `clients.grant_types` to 128 characters.
- **Helm chart** `oci://harbor.rand0m.me/public/charts/picoidp`, pushed with every release (version = the release
  without `v`, running that release's image): SQLite on a volume, or PostgreSQL through the CloudNativePG operator
  or an existing server; secrets from an existing Secret or created from values (no defaults); hardened pod,
  probes on `/livez`/`/readyz`, optional Ingress, metrics and ServiceMonitor. Strategy `Recreate`; more than one
  replica is refused on SQLite. See `deployment/README.md`.
- **PKCE per client: "Require PKCE".** A new client setting (`require_pkce` in the admin API, a toggle under
  Protocol in the client editor), on for every new client and, by migration 00014, for every existing one, so
  nothing changes on upgrade. It can be switched off only for a confidential client whose software cannot send
  PKCE: its authorization requests are then accepted without `code_challenge` and its codes exchanged without
  `code_verifier`. A challenge it does send is still held to `S256`; a `code_verifier` for a code issued without
  a challenge is refused. Public clients and the admin app always require PKCE. Audited as `client.update`.
- **The access token in the userinfo request body** (RFC 6750 §2.2): `POST /oauth2/userinfo` with a form body
  accepts the token as `access_token`, besides the `Authorization: Bearer` header. Both at once is
  `400 invalid_request`; the query string is never read.
- **`locale` and `updated_at` for the `profile` scope**, in the ID token and from userinfo, and in Discovery's
  `claims_supported`: `locale` the user's language when they have one, `updated_at` when their details last changed.
- **`POST /oauth2/authorize`** (OpenID Connect Core 3.1.2.1): a form-encoded POST is answered with a 303 to the
  same request as a GET, which then carries the browser's session cookie (not sent with the cross-site POST).

### Changed

- **`acr_values=mfa` is a preference**, as OpenID Connect defines it: a user who holds a second factor is still
  asked for it, but a user who holds none is signed in without one (`acr` `pwd`) instead of being sent to set one
  up, and a request for a client where no second factor is possible gets a code instead of
  `error=access_denied`. A client that must have a second factor switches on its own **Require**.
- **RP-initiated logout naming no application** (`/oauth2/logout` without `id_token_hint` and `client_id`) now
  asks "Sign out of PicoIDP?" and signs the browser out of every application; before, it ended nothing. Every
  RP-initiated logout without a post-logout redirect URI lands on the sign-in page saying "You have been signed
  out." (`/login?noresume=1&signedout=1`).
- **`refresh_token` needs `authorization_code` or the device grant** (before: `authorization_code`).
- **Compose deployments for each database.** `deployment/docker-compose.example.yml` is now
  `deployment/compose/sqlite/compose.yml`, beside `compose/postgres` and `compose/mariadb` (the idp with its
  database, started once it reports healthy). Each takes its URL and secrets from a `.env` (`.env.example`
  committed) and runs the idp with a read-only root file system. Same project and volume names as before.
- **UserInfo and introspection accept a user's token of a client allowed the device grant**, as of one
  allowed `authorization_code`.
- **All translations in `i18n/`.** Every text of the sign-in pages, the emails, My profile and the admin app is now
  written once per language in `i18n/<language>/` (`signin.json`, `kit.json`, `profile.json`, `admin.json`,
  `mail/*.txt`), with the offered languages in `i18n/languages.json`; `npm run i18n` in `frontend/` generates the
  files the code reads, and CI fails when they are stale. A new language is one directory and one line
  (`i18n/README.md`). German wording: the admin Overview says "Sie können keine Objekte erstellen …", approvals
  "beantragt den Beitritt zu", and My profile labels a remembered browser "Gemerkter Browser" under the heading
  "Wie Sie sich anmelden".

- **German: natural, gender-neutral wording for administrators.** Pages and emails now say "eine Person mit
  administrativen Berechtigungen" (or "Personen mit …", "die Personen, die die Gruppe verwalten") instead of
  "die Administration", which remains only the name of the admin app and its area; sign-up settings speak of
  "registrierte Personen", the second-factor setting of "{n} Personen". German is reviewed by a native speaker.

- **A smaller image, about 12 MB instead of 21 MB.** The Chinese fonts (Noto Sans SC and TC) are no longer embedded:
  Chinese, like Japanese and Korean before, is drawn in the system's fonts, which every desktop and phone ships, in
  each language's own glyph forms. Latin, Cyrillic, Greek, Vietnamese and Hebrew are unchanged. `/attributions` no
  longer lists the two fonts.

### Fixed

- **An ended application sign-in ends its access tokens at once** at userinfo and introspection: after a code is
  presented twice (RFC 6749 §4.1.2), a refresh token is revoked or reused, the browser signs out, consent is
  withdrawn or the sign-in is otherwise deleted. Before, the access token kept working there until it expired.
  Access tokens now carry a `grant_ref` claim (a keyed hash naming the sign-in); those issued before the upgrade
  have none and are judged as before until they expire (at most the client's access token lifetime, 5 minutes by
  default). Client credentials tokens are unchanged.

- **The arm64 image runs on arm64.** v0.6.1's `linux/arm64` images of `picoidp` and `picoidp-rp` carried an amd64
  binary and failed to start with "exec format error". The Dockerfile now takes the target architecture from BuildKit.

## [0.6.1] - 2026-12-12

### Added

- **Group requests in My profile.** A new section **Groups** lists **Your groups**, with their end dates and
  **Request extension** where a membership ends, and **Available groups**, the groups you may see but are not in,
  with **Apply**. A request takes an optional reason (up to 200 characters); one per group; it can be withdrawn.
  Whoever holds `members` on the group and `read` on the user decides; they are emailed (new template
  `membership-request`, never carrying the reason) and the requester learns the outcome (`membership-decided`).
  The audit log records `membership.request`, `.withdraw`, `.approve` and `.decline`. The database gains one
  table (migration 00011).
- **Pending approvals in the admin app.** One page, under Overview in the sidebar ("Approvals") with the number waiting, for
  everyone who may approve anything: sign-ups awaiting approval (Approve, Reject) and group requests (Approve…
  with an end date, prefilled for an extension with the current one plus the membership's last term; Decline).
  The Overview shows the number waiting. New admin API: `GET /api/approvals`, `GET /api/requests`,
  `POST /api/requests/{id}/approve`, `POST /api/requests/{id}/decline`; self-service: `GET /api/me/groups`,
  `GET /api/me/groups/available`, `POST`/`DELETE /api/me/groups/{id}/request`.

### Changed

- **Images for arm64 too.** `picoidp` and `picoidp-rp` are now multi-platform images for `linux/amd64` and
  `linux/arm64` under every tag; docker pulls the one matching the host.
- **Members read their groups.** Being a member of a group now gives `read` on that group, and so on the
  folders above it, without an access entry: a member can open the group in the admin app and see where it
  lives, and lists and search show it to them. Nothing else follows: no other permission, nothing on the
  group's other members or on the folders' other contents; expired memberships give nothing; membership
  changes apply within about 5 seconds. "Check a user" explains
  it as "read as a member of …" (admin API: `read_as_member` in `GET /api/objects/{id}/effective`). Roots,
  and so the admin-app link in My profile, still come from entries only.
- **Audit events are for administrators only.** An object's audit events (its **Audit** tab, `GET /api/audit?object=…`)
  now need `admin` on the object, and each event is shown only with `admin` on its target, access events
  included. Whoever holds `read`, `write`, `members`, `create`, `delete`, `credentials` or `acl` without
  `admin` no longer sees an object's history, and the tab is no longer offered to them; members do not see
  their group's. The whole-directory audit log, the client addresses and the sign-in statistics are unchanged
  (`admin` on the root folder, recursive).
- **"Confirm it's you" shows what it asks for**: a phone beside the heading for the authenticator app's code, a
  fingerprint for a passkey, and in My profile an envelope for a mailed code. The field now says "Code from your
  authenticator app".
- **The top bar names PicoIDP**: with neither a logo nor a wordmark in the theme, it shows the lockup, the card
  and the name in one, instead of the card alone; a wordmark still stands beside the card. The name, a wordmark
  and "Administration" in the apps now share one baseline in either font, an uploaded logo is centred on the
  wordmark's capitals, and a wordmark's descenders are no longer cut.
- **My profile's Groups is two lists**: **Your groups** and **Available groups** are tabs, each with the admin
  app's search, page buttons and page size (10 a page at first), every group shown with its folders and description; **Apply**,
  **Request extension** and **Withdraw** are icons. `GET /api/me/groups` is paged and searched like
  `/available` (`q`, `after`, `limit`, answering `{items, next, total}`), and both lists' items carry `path`, the
  folders above the group. My apps, Groups, Profile and Security now each start with one headline in one style.
- **Row actions are faint until the row is hovered** in the admin app and My profile; approve and apply show
  as a green tick or plus, reject, decline and remove as a red cross, on a coloured bubble once the row is hovered.
  An inline confirmation takes the keyboard focus on Cancel and closes on Escape.
- **Approval mails share one hourly limit**: an approver gets at most one mail an hour about sign-ups and group
  requests together, and the sign-up approval mail now links to Pending approvals instead of the Users list.

## [0.6.0] - 2026-12-12

### Added

- **Last sign-in and last use.** The admin app's Users list has a "Last sign-in" column, and a user's Sign-in
  section shows the last sign-in and when the authenticator app and the passkeys were last used. My profile shows
  when the authenticator app was last used, as it already did for passkeys. A step-up, a request on a session or
  an application refreshing its tokens is not a sign-in. Sign-ins before the upgrade are not known: everyone
  starts as "never". The database gains one column (migration 00009).
- **Known browser.** A remembered browser ("Remember me") must now also look like the computer it was remembered on
  (processor cores, platform, graphics card, time zone; only a keyed hash of a hash is stored) and come from a
  network the user signed in from in the last 14 days (IPv4 /24, IPv6 /48; stored as a keyed hash, never the
  address). Otherwise the browser forgets the user, who signs in once more and gets an email saying so; the audit
  log records `remember.mismatch` and the statistics count a resume "Mismatch". This stops a naive replay
  of a browser profile copied by malware to another machine. Every "Remember me" makes a new browser key. Deployers:
  mention it in your privacy notice (see Security › Known browser). The database gains a column and a table
  (migration 00010), which **ends every remembered sign-in once**: users sign in again and tick the box.

### Changed

- **An authenticator code is entered in six boxes**, one digit each, on the sign-in pages and in My profile, so it
  looks different from the mail code's two boxes of four. Typing moves on to the next box, Backspace goes back,
  and a pasted or autofilled code fills all six. Without JavaScript the sign-in pages keep the single field.
- **"Remember me" lasts 30 days** after the last use instead of 7, still without a maximum age and still ending at
  every credential change, now guarded by the known-browser checks (above).
- **The logo is wider**: the lanyard card is now 3:2 with a slightly wider slot, in the sign-in pages' and the
  apps' top bars and in the documentation. The browser tab icon stays square. `docs/brand/` gains usage guidelines
  (`README.md`, `guidelines.html`) and a big "hello!" card for welcome screens and slides.

## [0.5.2] - 2026-12-11

### Changed

- Code fields show a faint example of what goes in them: `123456` for an authenticator code, `ab2c` - `d3ef`
  for the code from the mail.

## [0.5.1] - 2026-12-11

### Changed

- **Mail codes look different from authenticator codes**: eight lower-case letters and digits such as
  `kp7m-x2ae`, always starting with a letter and without characters read as each other (`0 o 1 i l`),
  entered in any case, with or without the dash. "Check your email" (and My profile's "Confirm it's
  you") takes it in two boxes of four, and a pasted or autofilled code fills both. A six-digit
  authenticator code entered there by mistake is not counted as a wrong attempt; the page says what
  it looks like. Codes mailed before the upgrade no longer work: ask for a new one.
- Code fields are as wide as the button under them; the page's icon sits beside its heading.

## [0.5.0] - 2026-12-10

### Added

- **My profile adds second factors**: an authenticator app or a passkey, with **+** in its band.
  Adding, removing and new recovery codes ask "Confirm it's you" right in the form when the last
  proof is older than 5 minutes: with your other factor (the one you are not changing), or with a
  mailed code when you have none. New self-service endpoints `/api/me/proof…`,
  `/api/me/mfa/totp/setup`, `/api/me/mfa/passkeys/setup`.
- When the browser takes over for a passkey (sign-in pages and My profile), a panel "Use your
  passkey" covers the page until it answers; its **Cancel** aborts the browser's prompt.

### Changed

- My profile's "How you sign in" is laid out as bands with icon actions; passkeys are no longer
  renamed in the app; new recovery codes show in their band, closed with **Done** once "I have saved
  the codes" is ticked.
- Code fields are only as wide as six digits, larger and easier to read.
- The remembered account's × on the sign-in page has no border, only a hover background.
- Confirm and second-factor mail codes are capped at 1 per 30 seconds and 30 a day per user (was 1 a
  minute and 10 a day).

## [0.4.1] - 2026-12-09

### Changed

- The sign-in page of a remembered browser shows only the remembered account's card and **Use a
  different account**, which opens the sign-in form without the card.

### Fixed

- **Upgrading SQLite to 0.4.0 in a read-only container failed** at migration 4 with `disk I/O error
  (6410)`, restarting forever: dropping a column makes SQLite write a temporary file, and a read-only
  root file system has no writable `/tmp`. SQLite now keeps
  temporary data in memory. A 0.4.0 that stopped there continues when 0.4.1 starts; nothing was lost
  (the failed migration rolled back). A `tmpfs: [/tmp]` added as a workaround can stay or go.

## [0.4.0] - 2026-12-09

### Upgrade notes

- **The sign-in variables are renamed.** `IDP_SETTING_SECOND_FACTORS` and
  `IDP_SETTING_PASSKEY_SIGN_IN` (settings file: `default.second_factors`, `default.passkey_sign_in`)
  now refuse the start, and the message spells out the replacement of the value given:
  `IDP_SETTING_SECOND_FACTORS=none` becomes `IDP_SETTING_SECOND_FACTOR_REQUIRED=false`;
  `=totp,passkey` becomes `IDP_SETTING_SECOND_FACTOR_REQUIRED=true` and
  `IDP_SETTING_SECOND_FACTOR_METHODS=totp,passkey`; `=totp,mail` becomes
  `IDP_SETTING_SECOND_FACTOR_REQUIRED=true`, `IDP_SETTING_SECOND_FACTOR_METHODS=totp` and
  `IDP_SETTING_MAIL_FALLBACK=true`; `IDP_SETTING_PASSKEY_SIGN_IN` becomes
  `IDP_SETTING_PASSKEY_FIRST_FACTOR`. A setting stored in the admin app is carried over by the
  migration; nothing to do for it. Sessions and application sign-ins are kept.
- **Make sure every administrator holds a second factor that counts for the admin app before
  upgrading**: the admin app now requires one even where the server does not. Those without one are
  asked to add one at their next entry.
- **If the server requires no second factor**, switch on the new **Require** (`require_second_factor`)
  on the clients that should keep insisting on one: `acr_values=mfa` still works, but a client's own
  requirement is enforced by the idp.
- A configured sign-in setting that nobody could meet (a second factor required, but no method, no
  passkey alone and no mail fallback) now refuses the start, naming the configured variables.
- **Sessions per application** (migration `00005_per_app_sessions`): existing sessions are kept,
  each for the application that last used it (My profile when it signed in to none); users are asked
  to sign in once more for the others. For up to 8 hours after the upgrade an application's online
  refresh tokens may stay anchored to another application's migrated session: its RP-initiated
  logout can then end nothing, and signing out of that other application ends them. An open admin
  session continues only when its session became the admin app's (its last sign-in was the
  administration's); otherwise the administration asks for a sign-in once. On MariaDB the migration
  is safe to re-run after a failure half way.

- **Remembered sign-ins** (migration `00006_remembered_sign_ins`): two new tables. Nothing is
  remembered until users tick **Remember me**; nobody is signed out by the upgrade.
- **Account choice** (migration `00007_ask_every_time`): new column `clients.ask_every_time`, off for
  every client; nothing changes until an administrator switches it on. Clients that send
  `prompt=select_account` start getting the account choice. Safe to re-run on MariaDB.
- **Consent** (migration `00008_consent`): new column `clients.implicit_consent` and table
  `consents`. Every client existing at the upgrade is set implicit, so nothing changes on upgrade.
  **New clients ask** by default (admin API `implicit_consent` defaults to `false`; provisioning
  scripts creating clients that should not ask send `true`). **Switching an existing client off
  implicit** asks its users at their next sign-in and refuses their existing refresh tokens
  (`invalid_grant`) until they allow it. Likewise **switching "Send groups claim" on** for a client
  that asks adds `groups` to what its users must have allowed: their refresh tokens are refused until
  they allow it again. Safe to re-run on MariaDB.

### Added

- **Consent**: a client that asks (`implicit_consent` off) shows the consent page before its first
  code for a user: the application's band, an arrow, the user's card, one row per thing it gets
  (Name, Email, Groups, Stay signed in) and **Deny** / **Allow** (`POST /oauth2/consent`, a sealed
  one-hour form bound to the browser's session). The answer is remembered per user and client and
  asked again only when the application wants more; `prompt=consent` asks anyway, `prompt=none`
  answers `consent_required`, and discovery lists `consent`. Consent is checked again at the code
  exchange, every refresh, userinfo and introspection. **My profile › Security › Allowed apps** lists
  the allowed applications with **Revoke**, which ends their sign-ins (`GET /api/me/consents`,
  `DELETE /api/me/consents/{id}`). The client editor's Protocol group has the toggle **Implicit
  consent**. Audit events `consent.grant` and `consent.revoke`.

- **Account choice**: a client set to **Ask every time** (`ask_every_time`, admin API and the client
  editor's Protocol group), or any request with `prompt=select_account`, asks which account to use
  before the idp uses a sign-in for it. The sign-in page then shows the remembered account's card,
  the card of the account signed in to that application (new `POST /login/choose`), and **+ Another
  account**, the sign-in page for that application with **Back** to the choice. The answer holds for
  that request only (a signed `idp_chosen` parameter the idp adds to the return target on the user's
  answer and never sends to the client); `prompt=none` answers `account_selection_required` or
  `login_required`. Discovery lists `select_account` in `prompt_values_supported`.
- **"Remember me"** on the sign-in pages: a browser that ticks it is remembered for 7 days after its
  last use, so other applications, and the same ones after the browser was closed, open without a
  password. It is bound to the browser by a non-extractable WebCrypto key (`/static/remember.js`), so
  a copied cookie opens nothing; one per browser, at most 20 per user. The sign-in page shows the
  remembered account as a card (press it to continue, × to forget it on this browser) and continues
  by itself through the new page `/login/resume` when an application sent the browser and nothing
  speaks against it (never for the admin app, after a sign-out, or while another user is signed in).
  My profile › Security › Sign-ins lists the remembering browsers with **Forget this browser** and
  **Forget** (`GET /api/me/remembered`, `DELETE /api/me/remembered/{id}`). Audit events
  `remember.create`, `remember.resume`, `remember.forget`; statistics step `resume` ("Resumed").
- **Per-application sign-in requirement**: a client can tighten the server's setting, never loosen
  it. New client fields `require_second_factor`, `second_factor_methods` (empty: the server's; each
  must be among the server's), `require_user_verification`, `refuse_passkey_alone` and
  `refuse_mail_fallback`, edited in the client editor's new group "Sign-in requirement" (between
  Protocol and Lifetimes); toggles the server already enforces or does not offer are shown disabled
  with the reason. Client answers carry the server's part read-only as `server_requirement`. A
  client whose methods share none with the server's is refused with `access_denied` ("no second
  factor is enabled for this application").
- **"Passkeys only with PIN or biometric"**: `second_factor_user_verification` on the server, and the
  same per client and for the admin app. A passkey answer with user verification is recorded as the
  new factor kind `passkey_uv`.
- **Admin app section** on Settings › Sign-in: the admin app always requires a second factor (shown
  on and locked), and can be tightened by `admin_second_factor_methods`,
  `admin_require_user_verification`, `admin_refuse_passkey_alone` and `admin_refuse_mail_fallback`
  (also as `IDP_SETTING_ADMIN_…`).
- **Break-glass** `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` (settings file:
  `default.admin_require_second_factor`), configuration only; the admin API refuses writing it with
  409. It is the documented way back in when every administrator lost their factor; remove it once
  repaired.
- **"Can't sign in to …"** (`/login/unavailable`): a sign-in that does not meet the application's
  requirement and has nothing left to offer ends on this page, with "Back to sign-in", instead of
  creating a session.

### Changed

- `prompt=select_account` is no longer ignored: the request asks which account to use (see Added).
- Credential changes, and an administrator's removal of a user's credentials, also end the user's
  remembered sign-ins (all but the browser making the change; the administrator's, all).
- Forced sign-ins (`prompt=login`, `max_age=0`, a `max_age` the session exceeds, a passkey-alone session
  the application refuses) now land on `/login?prompt=login&return=…`; a request without a session for
  the client keeps its `max_age` in the return target.
- Sign-out landings (`/logout`, RP-initiated logout without a post-logout URI) and the sign-in flow's
  links back to the first page carry `noresume=1`: they show the remembered account but never let it
  in by themselves. My profile goes there after "End" on its own session.
- **The sign-in setting is split**: `second_factors` and `passkey_sign_in` become
  `second_factor_required` (built-in on), `second_factor_methods` (`totp`, `passkey`; built-in both),
  `second_factor_user_verification`, `mail_fallback` and `passkey_first_factor`. Settings › Sign-in
  shows them as "First factor" (Password, Passkey alone) and "Second factor" (Required, Authenticator
  app, Passkey, Passkeys only with PIN or biometric, Email a code to users without one). Requiring a
  second factor and the methods users may enrol are now separate: with Required off, users may still
  enrol one, and are then asked for it at every sign-in.
- **The admin app requires a second factor** even when the server does not.
- **My profile follows the server's setting**: with a second factor required, a user without one adds
  one when signing in to My profile, and a session short of the setting is sent to sign in again
  there (the session is kept). Before, My profile accepted any session.
- **The mail code is only a fallback**: `mail` is no longer a method. "Email me a code instead" is
  offered only to a user holding no factor that counts for the application at hand, while
  `mail_fallback` is on and the application does not refuse it, never instead of a factor they hold.
- `acr` is computed per client, under that client's requirement when the token is issued (refreshes
  included); the mail code gives `mfa` only where the mail fallback applies.
- Passkeys are asked for user verification `preferred` at the second-factor step (was `discouraged`);
  registration and step-up ask `required` where verification is required.
- The second-factor and step-up pages say "Only a passkey is accepted here." (was "This server
  accepts only a passkey here."), since the narrowing may come from the application.

- **A sign-in is for one application.** My profile, the admin app and each client ask their own
  sign-in in a browser; signing in to one no longer opens another (until a "Remember me" exists).
  Each application's session idles on its own (8 h by default): its online refresh tokens and silent
  (`prompt=none`) sign-ins end after 8 idle hours of *that* application's session, whatever My
  profile does. Users who open several applications type their password once per application.
- **Sign-out ends one application.** "Sign out" in My profile ends only My profile (on a shared
  machine, close the browser). The admin app's "Sign out" ends only the administration, lands on the
  sign-in page and keeps My profile. Signing in as another user in a browser ends the previous user's
  sessions there.
- **RP-initiated logout** ends the session named by the hint's `sid` (or by `client_id`) after "Sign
  out of {application}?"; "Cancel" replaces "Stay signed in" and goes back to the post-logout URI
  (with `state`) or My profile; a bare `/oauth2/logout` without hint or `client_id` ends nothing. An
  explicit sign-out also revokes that application's `offline_access` refresh tokens made in that
  session. The "no access" page signs out of that application only.
- **Credential changes reach further in the browser**: adding or removing a factor, or setting a
  password, during any application's sign-in or in My profile now also ends the same browser's other
  applications' sessions (My profile, the admin session); the session it was done in stays.
- **`signin.success` carries `app`** (`profile`, `admin` or the client's client id), and its count
  rises: one per application signed in to, also in the statistics. My profile's Security lists
  **Sign-ins** per application ("This browser" replaces "This session"); `/api/me/sessions` entries
  gain `app`, `app_name` and `this_browser`.
- Deleting a client ends its sessions.
- **The sign-in pages say less and show more.** The grey sentences under the headings are gone:
  "Check your email" no longer says why the code was sent or "Valid for 10 minutes" (a refused code
  now says "A code is valid for 10 minutes."); enrolment links drop "First confirm it's you."; the
  enrolment choice, the authenticator set-up, the recovery codes and sign-up drop their explanations.
  The name being signed in sits at the top of the card as a chip (initial and name, ‹ to go back),
  replacing "alice · Not you?", "Your username is …" and the bottom "Cancel"; the password rule is a
  hint under the new password field. Code fields are drawn as codes ("6 digits" is read to screen
  readers only), factors and pages carry icons, "No account? Create one" reads "Create account", and
  "Send a new code" is a quiet link (its notice: "If we can reach your address, a new code is on its
  way. Use the newest one."). The 403 page shows the refused account as a card, a no-entry sign and
  "No access to Wiki"; the page for an application needing a second factor no longer lists the ways
  ("Wiki requires two-step sign-in."). The sign-up sent page says "Check your email: <address>".
  Forms, fields and ways back are unchanged; no new script.

- Every email was rewritten in a warmer, more helpful tone: each greets the person, says what
  happened and what to do next, and offers a calm way out if it wasn't them. Several subjects
  changed (for example the welcome is now "Welcome to <issuer>: your account is ready"); see
  `/docs/admin/mail/`. The sign-in code mail no longer says "asked to sign in" when the code is for
  confirming an address or a second factor.

### Fixed

- A sign-in no longer mails a second code to the same mailbox: where codes by mail are a second
  factor, a sign-in or confirm code typed in the same sign-in less than 5 minutes earlier counts as
  that second factor, unless the user already picked an authenticator app or a passkey.
- The sign-in code mail greeted a user without a display name with "Hello ,".
- My profile and the administration no longer flash their page frame before sending a signed-out
  browser to the sign-in: they show nothing until the signed-in user is known.

## [0.3.1] - 2026-12-06

### Fixed

- "Set up two-step sign-in" (shown when a client or the admin app needs a second factor the user
  lacks) offered "Email me a code instead", but after the code it came back to the same page. The
  mailed code now completes the sign-in while Code by mail is on; while it is off, the option is not
  shown.

## [0.3.0] - 2026-12-06

### Upgrade notes

- **A fresh database is required.** The migrations restart with one baseline schema. A database
  created by 0.2.x or earlier is refused at start, untouched, with a message saying so; there is no
  upgrade path. Recreate the database empty (see the upgrade notes in the operations docs) and set
  the directory up again.
- **No downgrade:** 0.2.x refuses a database created by 0.3.0.
- **Admin API changes** (the admin app is updated; only scripts using the API are affected):
  - `GET /api/folders/{id}/children` is removed: use `GET /api/search?parent={id}&inactive=1`.
  - A client no longer carries `principals`: use the new `GET /api/clients/{id}/principals` (rows
    with the principal's id, kind and when it was added; `kind` and `q` filters; paged).
  - `GET /api/groups/{id}/members` and `GET /api/principals/{id}/memberships` return membership rows
    (`id`, `group_id`, `member_user_id`, `expires_at`, `note`, `created_at`) without names, newest
    first; resolve them with `GET /api/search?id=…&id=…&inactive=1`.
  - `GET /api/search` always pages (`{items, next, total}`, `limit` 0–200, default 50); `kind` and
    `id` are repeatable; `parent`, `member_of`, `member` and `principal_of` are new; every filter
    combines with every other; items carry the list attributes only (full attributes from
    `GET /api/objects/{id}`).

### Added

- A theme's **font**: Roboto Condensed (built-in) or Noto Sans, set per theme like the accent
  (`IDP_SETTING_FONT`, `font` in the settings file and the theme API). Hebrew and Chinese (Simplified
  and Traditional) are drawn in Noto Sans Hebrew, SC and TC whichever font is chosen; the sign-in
  pages now carry Roboto Condensed's Central European, Cyrillic, Greek and Vietnamese letters too. One
  copy of the fonts is served under `/static/fonts/` to the pages, the apps and the documentation; a
  browser fetches only the parts a page shows. The binary grows by about 9 MiB.
- The demo relying party image `picoidp-rp` is built, pushed and release-tagged by CI beside
  `picoidp`, with the same tags.

### Changed

- Every directory object is stored in one table, so listings, search and access checks are one
  query each, every search filter combines with every other, and the access rules are applied in
  SQL on every database.
- Group members, a user's memberships and an application's "Who may sign in" list newest first,
  page, and filter by text; entries the administrator cannot read are shown by kind and a short id,
  without their name, and can still be removed.
- The sign-in pages carry the apps' top bar: opaque (also over a background image), the logo always
  and the theme's wordmark beside it when one is set, an uploaded logo on a light plate in dark mode,
  and once signed in the account menu on every page. The apps follow the same brand rule. Sign-in
  errors stand below the heading and mark the field they are about.
- My profile and the admin app use the default theme's accent, logo, wordmark and font; the PicoIDP
  look is only the fallback.
- Second factors are added only in the sign-in (when it asks for one); My profile no longer offers
  "Add an authenticator app", "Replace" or "Add a passkey". `/login?enrol=…` links still work.
- Setting up an authenticator app: a wrong code keeps the same QR code, so the entry already scanned
  still works; the secret is stored only after a correct code.
- Recovery codes get a Copy button and a "Yes, I stored these safely" box that must be ticked before
  continuing, in the sign-in and in My profile.
- The second-factor page shows the recovery-code form in place of the authenticator's, not beside it.
- "Check your email" says why a code was sent (never the address); the resend notice is clearer.
- Signing out of the admin app is a complete sign-out: it ends the idp session too, My profile
  included.
- An application's sign-out through `/oauth2/logout` always asks: "Sign out" ends the idp session as
  before; "Stay signed in" ends only that application's sign-ins and goes on to My profile.
- Plainer wording across the sign-in and the mails ("factor" is gone; "1 second"; "The passwords
  don't match."); "Change password" and "Confirm it's you" say what they are for.

### Security

- `/oauth2/authorize` refuses a parameter given more than once and a `response_mode` other than
  `query`, instead of ignoring them.
- Membership rows no longer carry their note when the caller cannot read the member.

## [0.2.1] - 2026-12-06

### Upgrade notes

PicoIDP has no production deployments yet, so this release breaks compatibility on purpose and has
no upgrade path for the old sign-in settings. Back up the database first: the previous version
refuses the new schema.

- **Migrations 00023 to 00028 and one Go migration (00029) run automatically at the first start.**
  The per-client and default sign-in policies are replaced by one server-wide setting; stored
  per-client sign-in and sign-up values are dropped.
- **Removed settings, now refused at start as unknown:** `IDP_SETTING_REQUIRE_MFA`,
  `IDP_SETTING_REQUIRE_PASSKEY`, `IDP_SETTING_OVERRIDABLE`, `IDP_SETTING_PASSKEY_*`,
  `IDP_SETTING_SIGN_IN`, and the matching settings-file fields. `IDP_PASSKEY_LEVEL` is ignored with
  a warning: remove it.
- **New settings:** `IDP_SETTING_SECOND_FACTORS` (`totp`, `passkey`, `mail`, any combination, or
  `none`; built-in `totp,passkey`) and `IDP_SETTING_PASSKEY_SIGN_IN` (built-in `false`), also as
  `second_factors` and `passkey_sign_in` in the settings file.
- **A second factor is required by default.** Users without one are asked to add one at their next
  sign-in. Set `IDP_SETTING_SECOND_FACTORS=none` to sign in with a password alone.
- **Working mail delivery is needed** for sign-in codes, accounts without a password and code by
  mail.

### Changed

- One sign-in setting for the whole server, shown in the admin app as two rows of switches: first
  factor (password always, passkey alone) and second factor (authenticator app, passkey, code by
  mail). An application can still ask for two-step sign-in with `acr_values=mfa`.
- Identifier-first sign-in: the username first, then the password or a code sent by mail. An
  account without a password signs in with the mailed code and sets one afterwards.
- Every second factor is enrolled during sign-in; My profile only shows and removes them, and
  removing needs a recent proof. A recovery code alone is no longer such a proof.
- Self sign-up asks only for an email address; the password is set during the first sign-in.
- Passwords need at least 8 characters and must not equal the username or email.
- Administrators with `credentials` on a user can delete the password, remove the second factors
  and send a sign-in mail; each ends the user's sessions and mails the user.
- The admin app has its own short session: 1 hour idle, 8 hours at most, and entry needs a factor
  proved within the last 5 minutes.
- The audit trail names the factors a sign-in used.
- New PicoIDP logo and favicon; the apps' footers show "PicoIDP" and the server's version.
- Admin app layout: the user's picture sits beside the user's fields, the Sign-in settings line up.

### Fixed

- The admin app no longer reloads in a loop when entering it fails; it offers "Try again".
- Mail codes count wrong guesses correctly under parallel requests on every database.

## [0.2.0] - 2026-12-05

### Upgrade notes

Back up the database first: the previous version refuses the new schema.

- **Migrations 00018 to 00022 run automatically at the first start.** 00019 rebuilds the audit
  table on SQLite and some MariaDB versions, which takes a moment on a large audit trail.
- **Every user's `email_verified` starts as false.** An unverified user's next sign-in stops at a
  new step that mails a code and a link; the sign-in completes once they confirm. Working mail
  delivery is now required for those sign-ins. Applications see `email_verified: false` until then.
- **Self-service password reset mails only verified addresses.** Sign in as an administrator once
  right after upgrading: an administrator who forgets the password before verifying can only be
  helped by another administrator or the SQL recovery in the troubleshooting docs. Reset links sent
  before the upgrade stop working.
- **Users can no longer change their own email address**, even with `write` on themselves.
  Administrators still can; any change of the address clears its verification.
- **`IDP_PASSKEY_LEVEL` is removed.** At the first start its value is copied once into the default
  sign-in policy's passkey table; every start warns while it is set. Remove it from the environment.
- **New setting `IDP_AUDIT_CLIENT_ADDRESS`** (`full` by default, `truncated` or `none`): how client
  addresses are recorded in the audit trail and access log. Set it before upgrading if addresses
  must not be kept.
- **New settings-file fields and variables:** `passkey_key_uv`, `passkey_key`, `passkey_synced_uv`,
  `passkey_synced` (`IDP_SETTING_PASSKEY_*`) and `theme_overridable`
  (`IDP_SETTING_THEME_OVERRIDABLE`).
- **At most 16 database connections per process** (fixed, no setting): make sure the database's
  `max_connections` covers replicas × 16. A MariaDB URL with a `character_set_*` or `collation_*`
  variable is now refused at start: remove it.
- **Form posts are capped at 64 KiB**, sign-in form fields have maximum lengths, and oversized JSON
  bodies get 413.
- **Passkey-only sign-in to an application that requires two-step sign-in** now needs the passkey's
  PIN or biometric; a key without one is refused with a message saying so.
- **Changing a password, or adding a first second factor, revokes the user's offline grants**
  (refresh tokens of `offline_access` sign-ins); those applications must sign the user in again.
- **An expired admin sign-in flow restarts once** instead of showing an error page.
- **`GET /api/folders/{id}/children` is paged** (50 by default, up to 200, with `next` and `total`):
  scripts that read a whole folder must follow `next`.
- **Logs:** `refresh token reused, sign-in revoked` is now `sign-in revoked` with a `reason`; lines
  carry `request_id`; abandoned requests log status 499.

### Added

- Sign-in statistics: an Overview card and a statistics page with hourly and daily counts of
  successful, failed and throttled sign-ins, kept for 13 months.
- Sign-ins (including failed and throttled ones) and reset requests are audited, with the client
  address on every audit event and in the access log.
- Email verification at sign-in by a six-digit code or a link; "Unverified" marks in the admin app and
  the verification state in My profile.
- A passkey table in the sign-in policy: for security keys and synced passkeys, with or without
  PIN or biometric, choose whether each signs in alone, serves as second factor, or does not count.
- Client logos: a set of 251 built-in application logos, or an uploaded PNG, JPEG or WebP image.
- Logos in My apps, a "My applications" section on the admin Overview, and a band with the
  application's logo and name at the top of the sign-in pages.
- An `/attributions` page with third-party licences and logo credits, and a footer in both apps
  linking Attributions, Documentation and GitHub.
- Theming: choose per field whether clients may override it; empty client fields follow the default.
- Admin app: a filter for long application lists, "/" to focus the search, a primary Approve button
  on users awaiting approval, renewing a membership inline below its row, and paged folder listings.

### Changed

- Any `#rrggbb` accent colour is accepted; text colours on it are derived for contrast.
- Sign-in policy panel reorganised into explained sections with aligned columns.
- Client editor: grant types and the groups claim grouped under one Protocol section; unavailable
  grant types are shown disabled with the reason.
- My profile: one Profile section; the picture is changed in edit mode and sent on Save.
- Licensed under Apache-2.0.

### Fixed

- A lost or expired admin sign-in cookie no longer ends in an error page.
- Keyboard focus moves into the admin app's dialogs and returns to the opener when they close.

### Security

- Size limits on all sign-in forms and fields; oversized input is never shown back.
- Credential changes revoke offline sign-ins; passwordless sign-in meets a two-step requirement only
  with PIN or biometric; users can no longer claim an email address in their own profile.

## [0.1.1] - 2026-12-04

First public release.
