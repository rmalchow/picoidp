## Context

### The pages today

Every server-rendered page is one `html/template` set: `templates/layout.html` plus one page template,
parsed once at start (`pages` in `backend/internal/web/web.go`). `layout.html` writes the `<head>`, the
header and the card; the page template fills the blocks `title` and `content`. All data comes from one
struct, `view` (`web.go`): `Error`, `Notice`, `Return`, `Login`, `Token`, `Link`, `LinkText`, `Action`,
`Hidden`, and the passkey and second-factor options. `render(w, r, status, name, v)` writes it.

Every page handler is wrapped by `page()` (`web.go`), which sets the page headers:

```
Cache-Control: no-store
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'
```

and, for `login` and `mfa`, `render` appends `; script-src 'self'` for `static/passkey.js`. A
**Content-Security-Policy** (CSP) is a response header listing the only sources a page may load
from: `style-src 'self'` means stylesheets only from the idp's own origin, and, because
`'unsafe-inline'` is absent, no `style="…"` attribute and no `<style>` block takes effect. `img-src
'self'` means images only from the idp. The CSP already allows everything a theme needs, as long as the
theme arrives as a stylesheet and images served by the idp.

`static/idp.css` defines the look in **CSS custom properties** (variables such as `--color-primary:
#0b5cad`, read with `var(--color-primary)`), once for light mode in `:root` and once for dark mode
inside `@media (prefers-color-scheme: dark)`. In dark mode the built-in look is a different palette, not
the same blue: `--color-primary: #7ab4ff` (a light blue) with `--color-text-inverse: #0e1116` (near-black
text on light-blue buttons).

### Avatars, the precedent for stored images

`backend/internal/directory/avatar.go` takes an upload (`PUT /api/me/avatar`, the body *is* the image,
its `Content-Type` one of `image/png`, `image/jpeg`, `image/webp`), checks the pixel size from the
header *before* decoding the whole image (so a tiny file claiming 50 000×50 000 pixels cannot exhaust
memory), decodes it, and **re-encodes** it with Go's own encoder: JPEG stays JPEG (quality 90), PNG and
WebP become PNG. Only the pixels survive: EXIF location data, comments, colour profiles and anything
smuggled behind the image data are gone. It stores `content_type`, `data` and `digest` (hex SHA-256 of
`data`) in `avatars`, and `GET /avatars/{id}` serves it with `ETag: "<digest>"` and `Cache-Control:
no-cache`. An **ETag** is a fingerprint the server sends with a response; the browser sends it back as
`If-None-Match`, and if it still matches the server answers `304 Not Modified` without a body.
`no-cache` means "you may keep it, but ask me every time"; URLs that embed the digest as `?v=…` make
a new image a new URL.

### Migrations

Schema changes are **goose** SQL files: goose is the migration tool embedded in the binary that applies,
at start and in version order, every file under `backend/migrations/<dialect>/` not yet recorded in its
table `goose_db_version`. The three directories `sqlite/`, `postgres/`, `mysql/` (MariaDB) must hold the
same file names (`go test ./migrations/` checks it). The latest is `00013_send_groups.sql`, so this
change adds `00014_settings.sql`. `backend/migrations/README.md` fixes the conventions this design follows:
ids are `UUID` / `CHAR(36)` / `TEXT`, timestamps `TIMESTAMPTZ` / `DATETIME(6)` / `DATETIME`, MariaDB tables
`ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`, and **no identifier reserved in any of
the three dialects**: the README names `key` as one of them.

### Fixed ids

Two rows already have well-known ids: the root folder `00000000-0000-0000-0000-000000000001`
(`directory.RootID`) and the hidden row of the built-in admin client `…0002` (`directory.AdminClientID`,
migration `00008`). Every other id is a UUIDv7 generated in Go, never the nil UUID `…0000`.

### Admin API

Handlers in `backend/internal/web/admin*.go` share one pattern: `h.target(w, r, a, "id", kinds…)`
resolves the path id, answers 404 when the caller cannot `read` it or it is of another kind, and returns
the caller's permission set; `need(w, set, access.Write)` answers 403 without the permission. The store
method runs in `s.write(ctx, actor, …)` (one transaction) and calls `s.record(tx, actor, action, target,
kind, related, detail)`, which writes the audit event in the same transaction. Errors map through
`adminFail` / `apiFail`: `*directory.InvalidError` → 422 with `field`, `ErrNotFound` → 404.

## Goals / Non-Goals

**Goals:**

- a default theme and per-client themes with the six fields, merged field by field;
- every sign-in page shows the theme of the client it belongs to, or the default;
- no change to the CSP, the page headers or, with no theme stored, a single byte of the pages' HTML;
- readable buttons whatever accent an administrator picks, enforced by the API;
- themes settable through the admin API, audited, removed with their client.

**Non-Goals:**

- the admin app's Settings page and client Theming tab (change `admin-theming-ui`, A2);
- theming the admin app, the profile app, the favicon or the emails;
- custom CSS, fonts, SVG, per-folder themes, named themes;
- localisation of the theme's texts (the pages are English only today).

## Decisions

### 1. Table `settings`: one row per scope, the theme its first group of columns, images in the row

```sql
-- postgres/00014_settings.sql
-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming). Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 UUID PRIMARY KEY,     -- a client's id, or the nil UUID for the default
  wordmark           TEXT        NOT NULL, -- '' = inherit
  heading            TEXT        NOT NULL, -- '' = inherit
  message            TEXT        NOT NULL, -- '' = inherit; may hold newlines
  accent             TEXT        NOT NULL, -- '' = inherit, else '#rrggbb', lower case
  logo               BYTEA,                -- NULL = inherit; re-encoded by the idp, fits 512×128
  logo_type          TEXT        NOT NULL, -- '' or image/png | image/jpeg
  logo_digest        TEXT        NOT NULL, -- '' or hex SHA-256 of logo
  background         BYTEA,                -- NULL = inherit; JPEG, fits 2560×1600
  background_type    TEXT        NOT NULL,
  background_digest  TEXT        NOT NULL,
  updated_at         TIMESTAMPTZ NOT NULL
);

-- mysql/00014_settings.sql
-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming). Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 CHAR(36)     PRIMARY KEY,
  wordmark           VARCHAR(40)  NOT NULL,
  heading            VARCHAR(80)  NOT NULL,
  message            VARCHAR(500) NOT NULL,
  accent             VARCHAR(7)   NOT NULL,
  logo               MEDIUMBLOB,             -- BLOB holds only 64 KiB
  logo_type          VARCHAR(16)  NOT NULL,
  logo_digest        VARCHAR(64)  NOT NULL,
  background         MEDIUMBLOB,
  background_type    VARCHAR(16)  NOT NULL,
  background_digest  VARCHAR(64)  NOT NULL,
  updated_at         DATETIME(6)  NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- sqlite/00014_settings.sql
-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming). Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 TEXT PRIMARY KEY,
  wordmark           TEXT     NOT NULL,
  heading            TEXT     NOT NULL,
  message            TEXT     NOT NULL,
  accent             TEXT     NOT NULL,
  logo               BLOB,
  logo_type          TEXT     NOT NULL,
  logo_digest        TEXT     NOT NULL,
  background         BLOB,
  background_type    TEXT     NOT NULL,
  background_digest  TEXT     NOT NULL,
  updated_at         DATETIME NOT NULL
);
```

- **`settings`, not `themes`.** The first draft of this change called the table `themes`. The later
  shaping proposal `docs/proposals/sign-in-policy/` (§ 1) adds per-client *policy* settings ("require
  MFA", "allow sign-up", …) with exactly the same shape: one default, at most one per client, an empty
  value inherits the default's. Two tables keyed alike would mean two locks, two deletions in
  `DeleteClient`, two read paths and two "is it empty?" rules for one idea. So the row is a **settings
  row per scope** (a *scope* is "the default" or "one client"), and the theme is its first group of
  columns; `sign-in-policy` and `self-signup` add theirs to the same row with a later migration
  (Decision 15). The API and the URLs stay theme-specific (`/api/theme`, `/theme/default.css`): they
  are about the look, and a later `GET /api/settings` can carry a `theme` object beside the policy.
  Rejected: keeping `themes` and adding `policies` beside it (the duplication above); naming the
  migration after the feature (`00014_themes.sql`) while the table is `settings` (a reader looking for
  where `settings` came from greps for the table name).
- **`id`, not `key`.** The proposal sketched a column `key`; `KEY` is reserved in MariaDB (the
  migrations README lists it), and hand-written migration SQL does not quote identifiers.
- **`message`, not `text`.** The owner's decision list calls the field "message"; `TEXT` is a type
  name in all three dialects, legal as a column name in some of them but a trap for every reader.
- **No foreign key to `clients`.** The default's row names no client. Deleting a client deletes its
  theme explicitly, in `DeleteClient`'s transaction (Decision 10). A foreign key with `ON DELETE
  CASCADE`, as `avatars` has, would need a nullable client column beside the key (`NULL` = default), and
  a primary key cannot be `NULL`; a `UNIQUE` index allows many `NULL`s on PostgreSQL and SQLite, so
  "at most one default" would rest on Go alone either way.
- **MariaDB lengths are a backstop.** `VARCHAR(n)` counts characters (code points) in `utf8mb4`, as the
  Go validation does (Decision 3), so a value the API accepts always fits. PostgreSQL and SQLite store
  `TEXT`, per the conventions table.
- **`MEDIUMBLOB` (16 MiB), not `LONGBLOB` (4 GiB).** Decision 9 caps a stored image at 4 MiB, well under
  16 MiB, and under MariaDB's default `max_allowed_packet` of 16 MiB, which a single `INSERT` must fit.
  `BLOB` (64 KiB) is too small even for a logo.
- **Images `NULL`-able, their type and digest `''` when absent.** The bytes are `NULL` rather than empty
  so "no logo" cannot be confused with a zero-byte one; type and digest follow the texts' `'' =
  inherit` so every non-blob column is `NOT NULL`.
- **One `CREATE TABLE`, no index beyond the primary key.** Every lookup is by `id`. A single DDL
  statement needs no rerun guard on MariaDB (the README's rule is for files with several).
- **No row is created by the migration.** "No theme stored" is simply an empty table (Decision 6).
  Once policy columns exist, a row may carry policy and no theme; "no theme stored" then means "no row,
  or a row whose theme columns are all empty", and the code already tests it that way (Decision 15).

### 2. The default theme's key: the nil UUID

The default theme's row has the id `00000000-0000-0000-0000-000000000000` (`uuid.Nil`, exported as
`directory.DefaultSettingsID`).

- **Why not the literal `'default'`.** It would force `settings.id` to `TEXT` in PostgreSQL while every
  other id column there is `UUID`. PostgreSQL has no `=` between `text` and `uuid`: any query comparing
  `settings.id` with `clients.id` (Decision 4's lookup does) would need a cast, on one dialect only. In Go
  the key would be a `string` beside the `uuid.UUID`s of every other model, converted on every call.
- **Why the nil UUID is safe.** Ids are UUIDv7 generated in Go; none is ever nil. The fixed ids
  `…0001` (root folder) and `…0002` (admin client) already set the pattern of well-known low ids.
- **Why not the root folder's id `…0001`.** Tempting, since the permission for the default theme is
  `write` on the root folder. But it would make the default theme "the root folder's theme", the
  per-folder theming the proposal rejected, and a future reader would expect `staff`'s id to key a
  theme too.
- **In URLs it is spelled `default`.** `/theme/default.css` reads better than
  `/theme/00000000-0000-0000-0000-000000000000.css`. The public handler maps `default` to
  `uuid.Nil` and answers 404 for the nil UUID spelled out, so each theme has exactly one URL. Client
  themes use the client's object id: `/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40.css`. Rejected: the
  client id (`/theme/crm.css`, as the proposal sketched). A client may legally be called `default`
  (`[a-z0-9][a-z0-9._-]{0,63}`), which would collide with the default theme's name, and the object id
  also spares the public endpoint a lookup by slug.

### 3. Texts and accent: validation

`directory.UpdateTheme` validates every value it writes; the API adds nothing of its own. Steps per
text field, in order:

1. `\r\n` and lone `\r` become `\n`;
2. white space at both ends is trimmed; a value that is only white space becomes `''` (inherit);
3. `wordmark` and `heading` refuse any control character (`\n` and `\t` included): one line;
   `message` refuses every control character except `\n`; all three refuse Unicode **format
   characters** (general category `Cf`), among them the bidirectional overrides and isolates
   U+202A–U+202E and U+2066–U+2069. Those are invisible characters that reorder the text around them:
   a heading `Sign in to ‮MRC` would render as "Sign in to CRM" while being something else, and an
   override left open would also flip the text that follows it on the page;
4. length in characters (Unicode code points, as `utf8.RuneCountInString` counts and as MariaDB's
   `VARCHAR` counts): `wordmark` ≤ 40, `heading` ≤ 80, `message` ≤ 500.

A refusal is an `InvalidError` naming the field: `422 {"error":"invalid","message":"must be at most 40
characters","field":"wordmark"}`. Nothing is refused for "looking like HTML": `<b>ACME</b>` is a legal
wordmark and is shown as those eleven characters, because `html/template` escapes it.

`accent` is `''` or `#` and six hex digits, accepted in either case and stored in lower case
(`#C2410C` → `#c2410c`). Three-digit shorthand, names (`orange`) and `rgb()` are refused: one form is
easy to validate, to diff in the audit trail and to put into CSS.

**Contrast check.** An accent is accepted only if white text on it has a contrast ratio of at least
4.5:1, computed as WCAG 2.x defines it:

```
for each channel c of #rrggbb:   s = c / 255
                                 lin = s ≤ 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ^ 2.4
relative luminance               L = 0.2126·R_lin + 0.7152·G_lin + 0.0722·B_lin      (0 = black, 1 = white)
contrast with white              ratio = (1 + 0.05) / (L + 0.05)
accepted                         ratio ≥ 4.5          ⇔  L ≤ 0.18333
```

"Relative luminance" is the brightness the eye perceives, after undoing the sRGB gamma curve (the `lin`
step) and weighting green most, blue least. The ratio runs from 1 (white on white) to 21 (white on
black). 4.5 is WCAG's AA threshold for normal-size text, which a button label is.

| Accent | L | Ratio with white | Result |
|---|---|---|---|
| `#0b5cad` (built-in blue) | 0.1074 | 6.66:1 | accepted |
| `#c2410c` (crm's orange) | 0.1528 | 5.17:1 | accepted |
| `#767676` | 0.1812 | 4.54:1 | accepted |
| `#777777` | 0.1845 | 4.47:1 | refused |
| `#f59e0b` (amber) | 0.4389 | 2.14:1 | refused: `white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed` |

Ratios here and in the message are cut to two decimals, never rounded up, so a refused accent never
shows "4.50:1" (`#777777` is 4.478…).
The check needs only white text because Decision 7 always puts white text on a themed accent, in both
colour schemes. Rejected: flipping the text to black for light accents (proposal, "Rejected"): it
silently changes the design instead of telling the administrator why the colour does not work, and a
mid-tone accent can fail against both white and black.

### 4. Which client a page belongs to

The client is taken from the request, by a rule that depends on the path, in one function
`h.pageClient(r)` called by `render`. Two handlers know better and say so in the view: the second-factor
page, whose pending sign-in they have just opened, and `rpLogout`, which verifies the hint. The function
returns a **client id** (the OIDC `client_id`, e.g. `crm`) or `""` for the default.

```go
// view.client, when not nil, overrides pageClient: "" means the default.
func (h *handler) pageClient(r *http.Request, v *view) string {
	switch {
	case v.builtin:                                           // the 500 page: no lookup at all
		return ""
	case v.client != nil:                                     // rpLogout's pages
		return *v.client
	case v.MFA != nil:                                        // /login/mfa (200, 401): the opened pending sign-in
		return authorizeClient(v.MFA.Return)
	case r.URL.Path == "/oauth2/authorize":
		return r.URL.Query().Get("client_id")
	case r.URL.Path == "/oauth2/logout":                      // the confirmation form's hidden client_id
		return r.FormValue("client_id")
	case r.URL.Path == "/login", r.URL.Path == "/login/passkey":
		return authorizeClient(safeReturn(r.FormValue("return")))
	default:                                                  // every other page: the default
		return ""
	}
}

// authorizeClient is the client_id of a return target that is an authorization request.
func authorizeClient(ret string) string {
	u, err := url.Parse(ret)
	if err != nil || u.Path != "/oauth2/authorize" {
		return ""
	}
	return u.Query().Get("client_id")
}
```

- **`return` is read only on `/login` and `/login/passkey`**, the two routes whose form carries it, and
  parsed only when its path is `/oauth2/authorize`. The proposal wrote `/authorize`; the route is
  `/oauth2/authorize` (`web.go`), and `oidc.Authorize` sends the browser to `/login?return=` + the
  escaped canonical request `/oauth2/authorize?client_id=crm&…`. Any other return target (`/profile/`,
  `/admin/`, `/profile/security`) names no client: signing in to the profile shows the default (owner's
  decision). `safeReturn` runs first, as for the redirect, so a return target the sign-in would refuse
  picks no client either. A `?return=` appended to any other page (`/password/forgot?return=…`) is
  ignored: those pages do not use it, so it must not change how they look.
- **`/login/mfa` uses the pending sign-in it has already opened.** `renderMFA` calls
  `auth.PendingSignIn` and puts the result, `Return` included, into `view.MFA`, for the page (200) and
  for a wrong factor (401). Nothing new is needed in `auth`. The 429 notice of `POST /login/mfa` is
  rendered by `h.throttled`, which builds its own view without the pending sign-in, and shows the
  default. Rejected: a new `auth.PendingReturn` that opens the cookie only to theme those two
  notices; one function for two rare error pages.
- **`/oauth2/logout` with `id_token_hint`.** The hint is a JWT whose `aud` is the client it was issued
  to. `rpLogout` (`oidc.go`) has three steps that can render. Step 1 verifies the hint
  (`oidc.LogoutHint`) and refuses with the 400 notice a hint that fails verification or whose `aud`
  disagrees with a given `client_id`; those renders set `view.client` to `""`, the default, because
  nothing verified names the client. After step 1 `clientID` holds the verified `aud`, or the given
  `client_id` without a hint; every later render sets `view.client` to it: the 400 notice for a
  `post_logout_redirect_uri` the client does not list (`oidc.go`, step 2) and the confirmation form.
  The form carries `client_id` as a hidden field, so the `POST` and its 403 "form expired" notice (from
  `signedIn`, which builds its own view) find the same client through the `/oauth2/logout` rule. The
  idp never reads `aud` out of an unverified token.
- **The 500 page renders the built-in look without a lookup.** `fail` sets `view.builtin`. It is the page
  shown when the database fails; looking the theme up there would only add a second failure to the log.

Every page, and what it carries:

| Route | Rendered | Client from |
|---|---|---|
| `GET /login` | `login` | `return` in the query |
| `POST /login` | `login` (401), `notice` (429) | `return` in the form |
| `POST /login/passkey` | `login` (401), `notice` (429) | `return` in the form |
| `GET /login/mfa` | `mfa` | the opened pending sign-in's return |
| `POST /login/mfa` | `mfa` (401) | the opened pending sign-in's return |
| `POST /login/mfa` | `notice` (429) | none: the default |
| `GET /oauth2/authorize` | `notice`: invalid request (400), two-step sign-in needed (403), no access (403) | `client_id` in the query |
| `GET`/`POST /oauth2/logout` | `notice` (400: hint not verified or disagreeing) | none: the default |
| `GET`/`POST /oauth2/logout` | `logout` (confirmation), `notice` (400: unknown post-logout URI; 403: form expired) | the verified hint's `aud`, else `client_id` |
| `GET /logout`, `POST /logout` | `logout`, `notice` (403) | none: the default |
| `/password/forgot`, `/password/reset` | `forgot`, `reset`, `notice` | none: the default |
| admin host: `GET /logout`, `GET /login/callback` failure | `logout`, `notice` | none: the default |
| any route, 500 | `notice` | none, and no lookup: the built-in look |

A `client_id` that names no directory client falls back to the default. The built-in `idp-admin` has a
hidden row in `clients` (`directory.AdminClientID`, `…0002`, migration `00008`); Decision 5's lookup
excludes that id explicitly, so it never names a theme, whatever is stored.

**Not trusted for anything.** Anyone can type `/login?return=/oauth2/authorize?client_id=crm`. The page
then wears crm's look; the form, the redirect and every check are unchanged. A theme is public anyway:
its CSS and images are served without authentication.

**Known and accepted: the page reveals a client's object id.** A page wearing crm's theme links
`/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40.css`, so anyone who knows the client id `crm` (it is in
every authorization URL of that application) learns crm's object UUID, which until now appeared only in
the admin API. Accepted: a UUID is a name, not a credential; every admin API call with it still needs a
caller holding `read` on crm, and an unreadable id is answered 404 exactly like one that does not exist.

### 5. Merge, and one query per page

```go
// directory
func (s *Service) PageSettings(ctx context.Context, clientID string) (def, client Settings, err error) // pages
func (s *Service) SettingsPair(ctx context.Context, id uuid.UUID) (def, own Settings, found bool, err error) // /theme/{id}.css
```

Both run one query, without the image columns, which are megabytes, and differ only in how the client's
row is named. Pages know the client id (`crm`) and resolve it in a subquery; the public stylesheet
endpoint knows the object id from its URL and needs no slug at all:

```sql
-- PageSettings(ctx, "crm")
SELECT id, wordmark, heading, message, accent, logo_type, logo_digest,
       background_type, background_digest, updated_at
  FROM settings
 WHERE id = ?
    OR id = (SELECT id FROM clients WHERE slug = ? AND id <> ?)
-- args: uuid.Nil, "crm", directory.AdminClientID

-- SettingsPair(ctx, crm's id)
SELECT … same columns …
  FROM settings
 WHERE id IN (?, ?)
-- args: uuid.Nil, 0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40
```

Zero, one or two rows. `clients.slug` is `UNIQUE`, so the subquery is an index lookup; `id <>
AdminClientID` keeps the hidden admin client out, as every other directory read does. With `clientID ==
""` the second condition is left out. `SettingsPair` with `uuid.Nil` (the default's stylesheet) asks for one
row. `SettingsPair` reports whether the second row exists (`found`), so the endpoint can answer 404 for a
client without a stored theme (Decision 8: a row whose theme columns are all empty counts as none, see
Decision 15). Both are thin wrappers of the one read function `readSettings` (Decision 15).

The merge is a plain function in `web`, field by field: client value if not empty, else default's, else
built-in. For images the *source row* is kept, because the URL names the row that holds the bytes:

```
                  default row               crm row                  merged for crm
wordmark          "ACME"                    ""                   →   "ACME"           (default)
heading           "Sign in to ACME"         "Sign in to Sales CRM" → "Sign in to Sales CRM"
message           "Use your company…"       ""                   →   "Use your company…"
accent            "#0b5cad"                 "#c2410c"            →   "#c2410c"
logo              acme.png (digest 5d41…)   crm.png (digest 7c2e…) → crm.png, served at /theme/0193…/logo
background        –                         –                    →   none
```

Built-in values: wordmark `PicoIDP`, heading `Sign in`, no message, no accent, no logo, no background.

- **No cache.** Pages are `no-store` and rare (a few per sign-in); one indexed query of at most two
  small rows is cheaper to reason about than an in-memory cache that has to be invalidated on every
  replica after a `PATCH`. Rejected: caching the merged theme per process for a few seconds.
- **A failed lookup never fails a page.** `render` logs `theme not read` with the error and renders the
  built-in look. The page that reports a failure (`fail`, status 500) does not look the theme up at all
  (`view.builtin`, Decision 4).

### 6. What the page looks like: the template data and the HTML

`view` gains the exported field `Theme`, filled by `render` before executing the template, and two
unexported ones that steer the lookup (Decision 4): `client *string` and `builtin bool`.

```go
type pageTheme struct {
	Wordmark string // never empty: the theme's, else "PicoIDP"
	Heading  string // never empty: the theme's, else "Sign in"
	Message  string // "" for none
	Logo     string // "/theme/{key}/logo?v=…", "" for none
	CSS      string // "/theme/{key}.css?v=…", "" when the merged theme has neither accent nor background
	Accent   bool   // body class "accent"
	Backdrop bool   // body class "backdrop"
}
```

**With no theme stored, the HTML does not change by a byte.** The templates print `PicoIDP` and
`Sign in` from the built-in values, emit no `<link>` and no extra body class. A test proves it
(task 3.6): before the templates change, it executes `pages[name]` for every page with fixed `view`
values (a fixed passkey state and options, fixed CSRF and reset tokens, a fixed signed-in user where the
page shows one) and stores the output as golden files; after the change, the same views with the
built-in theme must produce the same bytes. It runs the templates directly, not over HTTP, because a
served page carries a fresh random passkey challenge and fresh tokens on every request.

Before (today, and after with no theme stored), `GET /login?return=%2Foauth2%2Fauthorize%3Fclient_id%3Dcrm%26…`:

```html
<title>Sign in · PicoIDP</title>
<link rel="preload" href="/static/roboto-condensed.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="/static/idp.css">
<link rel="icon" type="image/svg+xml" href="/static/favicon.svg">
</head>
<body class="auth">
<header class="top">
  <a class="brand" href="/" aria-label="PicoIDP home"><span class="brand-mark" aria-hidden="true"></span>PicoIDP</a>
</header>
<main class="card">
<h1>Sign in</h1>
<form method="post" action="/login">
```

After, with the worked example's themes stored (crm's id `0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40`; digests
shortened for the example):

```html
<title>Sign in · ACME</title>
<link rel="preload" href="/static/roboto-condensed.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="/static/idp.css">
<link rel="stylesheet" href="/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40.css?v=3f2a9c0e5b7d1a44">
<link rel="icon" type="image/svg+xml" href="/static/favicon.svg">
</head>
<body class="auth accent">
<header class="top">
  <a class="brand" href="/" aria-label="ACME home"><img class="brand-logo" src="/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40/logo?v=7c2e5b19d04a8f31" alt="ACME"></a>
</header>
<main class="card">
<h1>Sign in to Sales CRM</h1>
<p class="lede message">Use your company account.</p>
<form method="post" action="/login">
```

The response headers are the same before and after, the CSP included:

```
HTTP/1.1 200 OK
Cache-Control: no-store
Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; script-src 'self'
Content-Type: text/html; charset=utf-8
Referrer-Policy: no-referrer
X-Content-Type-Options: nosniff
```

Template changes:

- **Tab titles.** Each `{{define "title"}}Sign in · PicoIDP{{end}}` becomes `Sign in ·
  {{.Theme.Wordmark}}`; the notice page's `PicoIDP` becomes `{{.Theme.Wordmark}}`. The page names
  (`Sign in`, `Confirm it's you`, `Sign out`, `Forgot password`, `Choose a password`) stay.
- **Header: logo *or* mark and wordmark.** With a logo the header shows only the logo: a logo usually
  carries the name already, and "[ACME logo] ACME" says it twice. The wordmark becomes the image's
  `alt` text and still names the tab. Without a logo: today's keyhole mark and the wordmark as text.
  The link's accessible name stays "<wordmark> home".
- **Heading and message, on `/login` only.** `<h1>{{.Theme.Heading}}</h1>`, then, if set, `<p class="lede
  message">{{.Theme.Message}}</p>`. Other pages keep their own headings: "Confirm it's you" on
  `/login/mfa`, "Choose a new password" on the reset page. (The proposal's examples "Two-step sign-in" and
  "Reset your password" are not the headings the templates actually carry; nothing changes about them.)
- **Message newlines** are kept by CSS, `.message { white-space: pre-line }`, not by turning `\n` into
  `<br>`: the template prints the escaped text as is, and there is no HTML to construct.
- **Body classes.** `<body class="auth{{if .Theme.Accent}} accent{{end}}{{if .Theme.Backdrop}} backdrop{{end}}">`.

### 7. The stylesheets: values in the generated CSS, rules in `idp.css`

The generated stylesheet carries **data only**; every rule that uses it lives in `idp.css`, reviewed and
versioned with the rest of the CSS. For crm in the worked example:

```css
/* GET /theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40.css?v=3f2a9c0e5b7d1a44 */
:root {
  --accent: #c2410c;
}
```

and for a theme with a background (the seeded `wiki`, Decision 14, which inherits the default's accent):

```css
:root {
  --accent: #0b5cad;
  --backdrop: url("/theme/0193a5c4-9b02-7d11-8e3f-64a0c2b7d915/background?v=e41f0a7c92b3d568");
}
```

The values are safe to splice into CSS without escaping: an accent is exactly `#` and six hex digits,
and the URL is built from a UUID or `default` and a hex digest. The generator writes nothing else. As
defence in depth it checks the accent again against `^#[0-9a-f]{6}$` before writing it, and leaves it out
(logging an error) if a row ever holds anything else, say from a hand-edited database: the store
validates on write, but the generator is the one place where a stored string becomes CSS.

**Shades derived with `color-mix()`.** `color-mix(in srgb, A, B p%)` is a CSS function that blends two
colours in the browser: `color-mix(in srgb, #c2410c, black 20%)` is crm's orange darkened by a fifth.
The hover, tint and focus colours are derived from the one stored accent instead of stored (the
proposal's choice). In `idp.css`, only under `body.accent`, so that an unthemed page keeps its exact
built-in palette:

```css
:root {
  --color-on-primary: var(--color-text-inverse);  /* new: text on accent fills; equal to today's value */
  --color-on-subtle: var(--color-link);            /* new: accent text on the tint; equal to today's value */
}

body.accent {
  --color-primary: var(--accent);
  --color-primary-hover: color-mix(in srgb, var(--accent), black 20%);
  --color-primary-subtle: color-mix(in srgb, var(--accent) 10%, white);
  --color-link: var(--accent);
  --color-focus: color-mix(in srgb, var(--accent) 28%, transparent);
  --color-on-primary: #ffffff;
  --color-on-subtle: color-mix(in srgb, var(--accent), black 20%);
  --tone-info: var(--color-on-subtle);
  --tone-info-bg: var(--color-primary-subtle);
  --glow: color-mix(in srgb, var(--accent) 9%, transparent);
}
@media (prefers-color-scheme: dark) {
  body.accent {
    --color-primary-subtle: color-mix(in srgb, var(--accent) 22%, var(--color-surface));
    --color-link: color-mix(in srgb, var(--accent), white 55%);
    --color-focus: color-mix(in srgb, var(--color-link) 35%, transparent);
    --color-on-subtle: var(--color-link);
  }
}
```

The built-in hover `#094a8c` is roughly, not exactly, `#0b5cad` darkened by 20%. Deriving the built-in
shades too would have been shorter, but would have changed today's pages; hence the class. Rejected:
generating the derived properties into `/theme/{key}.css` itself, which would put CSS logic into a Go
string template, untestable by eye beside the rules that use it.

**Dark mode keeps the accent** for fills (buttons, the keyhole mark) with white text on them: the same
4.5:1 the API checked. Text and lines drawn *in* the accent on the dark surface (links, the secondary
button's label, the focus ring, the notice page's "i") use `--color-link`, which in dark mode is the
accent mixed with 55% white. That mix is always readable: mixing in sRGB raises every channel, and even
for black (`#000000` → `#8c8c8c`, L = 0.262) it reaches more than 5:1 against the dark surface `#161a20`
(L = 0.010). In `idp.css` the rules that draw accent-coloured lines switch from
`--color-primary` to `--color-link` (`:focus-visible`, `input:focus`), and the button text and the
keyhole's cut-outs from `--color-text-inverse` to `--color-on-primary`.

**Accent text on the tint.** Three things draw accent-coloured *text* on the 10% tint
`--color-primary-subtle` rather than on white: the secondary button ("Sign in with a passkey"), the
notice message (`.msg-notice`, through `--tone-info` on `--tone-info-bg`) and the notice page's "i"
(`.notice-mark::after`). The tint is slightly darker than white, so the accent's own check does not carry
over: `#c2410c` on its tint is 4.48:1, `#767676` on its tint 4.02:1, both below 4.5. Those rules
therefore use `--color-on-subtle`: in light mode the accent darkened by 20%, in dark mode the lightened
`--color-link`. Over every accent the API accepts (checked on a grid of all `#rrggbb` passing the white
check), the worst case is 5.46:1 in light mode (`#ed0924` darkened, on its tint) and 5.49:1 in dark mode
(`#8c8c8c` on the dark tint of black); task 3.5 asserts both. Rejected: a darker tint (20%), which
changes the look of every themed secondary button to fix three text colours.

In the built-in palette `--color-link` and `--tone-info` equal `--color-primary` (`#0b5cad` light,
`#7ab4ff` dark), and `--color-on-primary` equals `--color-text-inverse`, in both schemes, so the unthemed
look is unchanged.

**Background image and scrim.**

```css
body.backdrop {
  background: var(--scrim, linear-gradient(transparent, transparent)),
              var(--backdrop) center / cover no-repeat,
              var(--color-bg);
}
@media (prefers-color-scheme: dark) {
  body.backdrop { --scrim: linear-gradient(rgb(0 0 0 / 0.55), rgb(0 0 0 / 0.55)); }
}
body.backdrop .top {
  padding: var(--space-2) var(--space-3);
  border-radius: var(--radius-l);
  background: color-mix(in srgb, var(--color-surface) 85%, transparent);
}
```

`cover` scales the image to fill the page, cropping what does not fit. The card is opaque and readable
on any image. A **scrim** is a translucent layer between image and content: in dark mode a 55% black
layer darkens the photo, so a bright picture does not glare around a dark card. The header (wordmark,
signed-in user's links) sits on the image directly, so it gets a translucent surface plate in both
schemes. Without a background, `body.backdrop` is never set and today's gradient stays.

**Older browsers.** `color-mix()` is supported since 2023 (Chrome 111, Firefox 113, Safari 16.2). A
browser without it treats the derived properties as invalid where they are used: buttons lose their
hover shade and tint, the accent itself still applies. Acceptable for a sign-in page; no fallback rules.

### 8. The public theme files and their caching

Three routes, added in `mountShared` (both hosts, Decision 13), without a session lookup. The
`ServeMux` patterns are `GET /theme/{name}`, `GET /theme/{key}/logo` and `GET /theme/{key}/background`:
a wildcard must fill a whole path segment, so `/theme/{key}.css` is not a legal pattern (registering it
panics). The handler of `{name}` takes `name` apart: it must end in `.css`, and the rest is `default` or a
UUID.

| URL | Body | `404` when |
|---|---|---|
| `/theme/default.css`, `/theme/<client id>.css` | the merged theme's CSS (Decision 7), from `SettingsPair` (Decision 5) | a client id without a theme row; a name not ending in `.css`; neither `default` nor a UUID before it; the nil UUID spelled out |
| `/theme/<key>/logo` | the row's logo | the row or its logo does not exist |
| `/theme/<key>/background` | the row's background | likewise |

`/theme/default.css` always answers, with an empty `:root {}` when nothing is set: no page links it
then, but a stale link must not break.

**`?v=` and `Cache-Control`.** Pages link every file with `?v=` and the first 16 hex digits of a
SHA-256 **digest**: of the stored image for an image, of the generated CSS text for a stylesheet. The
digest of the CSS therefore changes when either theme behind it changes (the default's accent, the
client's background, …), and the page, being `no-store`, always links the current one.

```
GET /theme/0193a5c4-….css?v=3f2a9c0e5b7d1a44           (v matches the current digest)
200  Content-Type: text/css; charset=utf-8
     Cache-Control: public, max-age=31536000, immutable
     ETag: "3f2a9c0e5b7d1a44e0…"                        (the full 64-digit digest)
     X-Content-Type-Options: nosniff

GET /theme/0193a5c4-….css?v=0000000000000000           (stale or missing v)
200  Cache-Control: no-cache
     ETag: "3f2a9c0e5b7d1a44e0…"

GET /theme/0193a5c4-…/logo?v=7c2e5b19d04a8f31
200  Content-Type: image/png
     Cache-Control: public, max-age=31536000, immutable
     ETag: "7c2e5b19d04a8f31…"
     Content-Security-Policy: default-src 'none'; sandbox
     Cross-Origin-Resource-Policy: same-origin
     X-Content-Type-Options: nosniff
```

- `max-age=31536000, immutable` lets the browser keep the file a year without asking again. That is safe
  only because the URL *is* the content: a new logo is a new `v`.
- **Only when `v` matches.** If a request carries an old `v` (a page rendered just before a change),
  the idp serves the current content, which is not what that URL stood for. Cached for a year, it would
  later be shown for the old URL if the administrator reverted to the old image (same digest, same
  URL). So a stale or missing `v` gets `no-cache` and the ETag, the avatar's behaviour. "Matches" means
  equal to the 16 digits exactly: `v=3f2a` (a prefix), `v=3F2A9C0E5B7D1A44` (other case) and a `v`
  with more digits are all stale.
- `If-None-Match` is answered with 304 by `http.ServeContent`, as for avatars.
- **304 without the blob.** An image request first reads only the row's type and digest
  (`ThemeImageDigest`, the counterpart of `AvatarDigest`). That decides 404, the `Cache-Control` and the
  ETag, and answers a matching `If-None-Match` with 304; only a 200 loads the image bytes. A browser
  revalidating a 1 MB background costs one small query, not a megabyte read from the database.
- Images get the avatar's `Content-Security-Policy: default-src 'none'; sandbox` (opened directly, the
  image cannot run anything) and `Cross-Origin-Resource-Policy: same-origin`: no other site needs to embed
  them (avatars say `cross-origin`, because applications show them through the `picture` claim; themes
  have no such use).

### 9. Images: shared pipeline, fit instead of refuse, JPEG backgrounds

`avatar.go`'s checks move into `directory/image.go` as one function both use:

```go
// decodeImage refuses data over maxBytes, anything but PNG/JPEG/WebP, and a source over maxW×maxH or
// over maxPixels, reading only the header for the size; then decodes the pixels.
func decodeImage(data []byte, field string, maxBytes, maxW, maxH, maxPixels int) (image.Image, string, error)
```

| | avatar (unchanged) | logo | background |
|---|---|---|---|
| upload at most | 256 KiB | 2 MiB | 2 MiB |
| source pixels | ≤ 512×512, else refused | ≤ 8192 a side and ≤ 12 582 912 (4096×3072) in total, else refused | same |
| at a time | any number | one theme image per process (shared with backgrounds) | same |
| stored size | as uploaded | scaled down to fit 512×128 | scaled down to fit 2560×1600 |
| stored format | JPEG stays JPEG (q90), else PNG | JPEG stays JPEG (q90), else PNG | always JPEG (q85) |
| stored at most | – | 4 MiB, else refused | 4 MiB, else refused |

- **Fit, not refuse.** "Fit into 512×128" means: scale down, keeping the aspect ratio, until both
  sides fit; never scale up. A 2000×400 logo is stored at 512×102, a 300×80 one as 300×80. Scaling uses
  `golang.org/x/image/draw.CatmullRom` (a high-quality resampling filter), from the module
  `golang.org/x/image` already required for the WebP decoder: no new dependency. Rejected: refusing
  large images as the avatar does. A logo straight from a brand kit is typically 2000 px wide, and
  "resize it yourself" is a poor answer for an admin uploading a background photo.
- **Source caps** bound memory before any pixel is decoded. A 2 MiB PNG can declare 30 000×30 000
  pixels, gigabytes decoded. What a decoded pixel costs depends on the format, and the worst cases are
  not RGBA's 4 bytes:
  - a 16-bit PNG decodes to `image.NRGBA64`, 8 bytes a pixel;
  - a progressive JPEG keeps every DCT coefficient of the whole image until the last scan, as `int32`s
    (`image/jpeg`'s `block` type): with 4:4:4 sampling 3 components × 4 bytes = 12 bytes a pixel, plus the
    3-byte-a-pixel `YCbCr` result, about 15 bytes a pixel at the peak.

  At 4096² pixels (the first draft's cap) that peak is about 250 MiB, too much for a small binary. The cap
  is therefore 12 582 912 pixels (4096×3072): a progressive 4:4:4 JPEG peaks near 180 MiB, a 16-bit PNG
  at 96 MiB, and the scaled copy adds at most 16 MiB (2560×1600 RGBA). It still covers a 12 MP phone
  photo (4032×3024 = 12 192 768) and a 4K screenshot (3840×2160); a 48 MP original is refused with a
  message naming the limit, and the administrator exports a smaller copy. Rejected: a lower cap such as
  8 MP, which would refuse the most common photo size there is. The 8192-a-side cap stays for wide
  banners (8192×1536 is within the area).
- **One normalisation at a time.** Even capped, two uploads decoding at once would double the peak. A
  process-wide semaphore, a buffered channel of capacity 1 in `directory/image.go` (no dependency),
  admits one theme-image normalisation at a time; a second waits, giving up when its request's context
  ends. Avatars do not take it: at 512×512 pixels their decode is under 4 MiB. Uploads are rare and come
  only from administrators holding `write`, so a queue of one costs nothing in practice.
- **Nothing is decoded before the permission check.** The upload handler (Decision 11) checks the
  caller's permission, then the declared content type, then reads at most 2 MiB of body, and only then
  normalises. A caller without `write` gets its 403 (or 404) before a byte of the body is read, so the
  decoder's memory is spent only for administrators allowed to change the theme.
- **Backgrounds are always JPEG.** A background is a photo; as PNG, a 2560×1600 photo is 5–10 MB, as
  JPEG q85 about 0.5–1.5 MB, and every first sign-in downloads it. Transparent pixels are composited onto
  white first (JPEG has no transparency, and a transparent background is meaningless behind a page).
  Rejected: PNG for backgrounds like for logos. Logos keep the avatar rule, because they are often flat
  artwork with transparency, small anyway at 512×128.
- **4 MiB stored at most.** JPEG of pure noise at 2560×1600 can approach that; refusing it keeps every row
  far below `MEDIUMBLOB` and `max_allowed_packet` (Decision 1). No realistic image reaches it.
- **Re-encoding strips everything but pixels**, as for avatars: no EXIF, no colour profile, no
  trailing bytes. Animated images keep their first frame (APNG) or are refused (animated WebP, which
  the decoder does not read).
- **EXIF orientation is not applied**, as for avatars. A phone JPEG whose pixels are stored sideways
  with an EXIF tag "rotate 90°" is stored sideways, because the tag is dropped with the rest of the
  metadata and Go's decoder does not apply it. The administrator sees it in the preview and uploads a
  rotated copy. Reading the tag would mean parsing EXIF, a parser of its own for an edge case; no code
  for it in this change.

### 10. Store: writes, locks, empty rows, deletion with the client

```go
var DefaultSettingsID = uuid.Nil

type ThemePatch struct{ Wordmark, Heading, Message, Accent *string } // nil: unchanged; "": inherit

func (s *Service) Settings(ctx context.Context, id uuid.UUID) (Settings, error) // without image bytes; the theme is .Theme
func (s *Service) ThemeImageDigest(ctx context.Context, id uuid.UUID, which string) (contentType, digest string, err error)
func (s *Service) UpdateTheme(ctx context.Context, actor Actor, id uuid.UUID, p ThemePatch) (Settings, error)
func (s *Service) SetThemeImage(ctx context.Context, actor Actor, id uuid.UUID, which string, img *ThemeImage) (Settings, error) // nil removes
func (s *Service) ThemeImage(ctx context.Context, id uuid.UUID, which string) (ThemeImage, error)
func NormalizeLogo(ctx context.Context, data []byte) (ThemeImage, error)       // ctx: waiting for the semaphore
func NormalizeBackground(ctx context.Context, data []byte) (ThemeImage, error)

// lockClient takes a row lock on a directory client; ErrNotFound for none and for the admin client.
func lockClient(tx *gorm.DB, id uuid.UUID) error {
	if id == AdminClientID {
		return ErrNotFound
	}
	var c Client
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", id).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
```

- **The owner row is locked first, with a real row lock.** `takeClient` (`clients.go`) is a plain read
  (`take`, no `FOR UPDATE`), so it cannot serve; a new `lockClient` does what `lockUser` does for avatars
  (`avatar.go`): `SELECT id … FOR UPDATE` through `clause.Locking{Strength: "UPDATE"}`, refusing
  `AdminClientID` as `takeClient` does, so it also answers "is this a directory client?". For the default
  theme the lock is `LockTree` (`service.go`), the row lock on the root folder that tree changes already
  take. Then the theme row is read, changed and written. Without the lock:
  - a theme write racing `DeleteClient` could commit its `INSERT` after the delete had run its
    `DELETE FROM settings`, leaving an orphan row;
  - two concurrent first writes would both find no row, both `INSERT`, and one would fail on the
    primary key with a 409;
  - two concurrent patches would each read the old row and the later commit would undo the earlier one's
    fields (a lost update).

  Lock order, the same for every path, so no two transactions wait on each other in a cycle:

  | Path | Locks, in order |
  |---|---|
  | `DeleteClient` | tree (root folder row), client row (its `DELETE`), `settings` row |
  | a client's theme | client row, `settings` row |
  | the default theme | tree (root folder row), `settings` row |

  A client-theme write never takes the tree lock, and the default's never takes a client lock, so the
  orders cannot cross. A write racing `DeleteClient` either locks the client first (the delete waits
  and then removes the fresh theme) or finds it gone (404). SQLite serialises writers anyway
  (`_txlock=immediate`, under which the lock clause is dropped).
- **Writes name their columns.** The store reads the theme without its image columns (Decision 5), so
  it never writes a whole struct back: GORM's `Save` would write the zero values of the unread `logo` and
  `background` and erase both images. A patch is `Updates(map[string]any{…})` holding only the changed
  columns plus `updated_at`; an image write updates only its three columns (`logo`, `logo_type`,
  `logo_digest`) plus `updated_at`; a row that does not exist yet is created by an `INSERT` of the whole
  row, with the other image columns `NULL` and `''`.
- **No-op writes write nothing.** A patch that changes no value, or removing an image that is not there,
  records no event, as `UpdateClient` and `RemoveAvatar` do.
- **A theme emptied completely is deleted.** If after a write every text and the accent are `''` and
  both images absent, the row is deleted instead of updated. (Once policy columns exist, the rule is
  "every column of the row empty": a row still carrying a policy value stays, Decision 15.) So "no theme stored" (Decision 6's
  byte-identical page) is reachable again through the API, and a client without anything of its own
  links the default's stylesheet.
- **Deleting a client deletes its theme.** `DeleteClient` adds `DELETE FROM settings WHERE id = ?` inside
  its transaction, after the tree lock and the client's own `DELETE`. The `client.delete` event covers it; there is no separate
  `theme.update` event for the removal. Rejected: a periodic purge of orphaned rows. The delete is one
  statement in a transaction that already exists, and nothing ever sees an orphan.

### 11. Admin API

Routes, in `mountAdminAPI`, in a new file `admin_theme.go`. `{id}` is the client's object id, as in
`/api/clients/{id}/secret`.

| Route | Permission | Body | Answer |
|---|---|---|---|
| `GET /api/theme` | `read` on the root folder | – | 200 theme |
| `PATCH /api/theme` | `write` on the root folder | JSON patch | 200 theme |
| `PUT /api/theme/logo`, `PUT /api/theme/background` | `write` on the root folder | the image | 200 theme |
| `DELETE /api/theme/logo`, `DELETE /api/theme/background` | `write` on the root folder | – | 200 theme |
| `GET /api/clients/{id}/theme` | `read` on the client | – | 200 theme |
| `PATCH /api/clients/{id}/theme` | `write` on the client | JSON patch | 200 theme |
| `PUT`/`DELETE /api/clients/{id}/theme/logo`, `…/background` | `write` on the client | the image / – | 200 theme |

The theme, the same shape for the default and a client (here crm's, read by an administrator holding
`write` on crm):

```json
{
  "wordmark": "",
  "heading": "Sign in to Sales CRM",
  "message": "",
  "accent": "#c2410c",
  "logo": {
    "url": "/theme/0193a5c4-7e21-7c3b-9a55-2f0d6b1e8c40/logo?v=7c2e5b19d04a8f31",
    "content_type": "image/png"
  },
  "background": null,
  "updated_at": "2026-12-04T10:15:00Z"
}
```

- It is the theme's **own** values, `""` and `null` meaning "inherits". The merge is not part of the
  answer: A2's editor shows "Default: ACME" beside each field, from `GET /api/theme`, and computes the
  preview from both.
- `updated_at` is `null` when nothing is stored.
- **No permission flag in the answer.** Whether the caller may change a theme is already known to A2:
  the root folder's object (`GET /api/objects/{root}`, and the caller's roots in `GET /api/session`)
  and the client's object carry the caller's permissions on them, as "Visibility" requires of every
  object. A2 shows the Settings page when the root folder's permissions hold `write`, and the client's
  Theming tab read-only without `write` on the client. Rejected: a `writable` field in the theme, which
  would say the same thing a second time.
- **`GET /api/theme` needs `read` on the root folder.** Since the read-upwards change, every caller
  holding any ACL entry can read the root folder, so every administrator, A2's client-theme editors
  included, can read the default theme; a signed-in user without any entry gets 404, like for the root
  folder itself. Nothing in the default theme is secret (it is on every sign-in page), but tying the read
  to the object it belongs to keeps the API's one rule: an id-less endpoint is still checked on an object.
- **The patch:** `{"heading": "Sign in to Sales CRM", "accent": "#c2410c"}`. Absent field: unchanged;
  `""`: inherit. The fields are `optional[string]` (`admin.go`), the type that tells an absent field
  from `null`; **`null` is refused with 400** naming the field. `""` is the one spelling of "inherit";
  accepting `null` too would give the audit trail two spellings of the same change, and treating it as
  absent would silently ignore what the caller sent. An unknown field is 400, a refused value 422 naming
  the field, exactly the admin API conventions.
- **Uploads, in this order:** (1) `target`/`need` (or `read`+`write` on the root folder) answers 404 or
  403; (2) `hasType` answers 415; (3) at most 2 MiB + 1 byte of the body are read, more is 413; (4) only
  now `NormalizeLogo`/`NormalizeBackground` decode (Decision 9), then the store writes. No byte is decoded
  for a caller who may not write.
- **Uploads** take the image as the body, like `PUT /api/me/avatar`: `Content-Type: image/png`,
  `image/jpeg` or `image/webp`, else 415; more than 2 MiB, 413 naming `logo` or `background`; an image
  the rules refuse (not decodable, too many pixels, too large re-encoded), 422 naming the field. The
  declared type only admits the request; the format is read from the bytes. Rejected: multipart form
  uploads, which add a parser and a field name for no gain, and base64 in JSON, which inflates by a third.
- **Every write answers 200 with the resulting theme** (the avatar answers 204): A2 needs the new image
  URL right after an upload.
- **Permissions.** The default theme is the whole idp's look, so it needs `write` on the root folder,
  whoever holds it, recursively or not. A client's theme is one of its settings and needs `write` on the
  client, like `PATCH /api/objects/{id}` on it. A client the caller cannot read is 404, one readable but
  not writable 403 (`target` and `need`, as everywhere); for the default the same two helpers run on the
  root folder (`target` on `RootID`, kind `folder`).

Rejected: putting the theme into the client's own JSON (`GET /api/objects/{id}`) and `PATCH
/api/objects/{id}`. Images cannot travel in that JSON, so uploads would need their own routes anyway, and
every client listing would carry theme fields nobody asked for.

### 12. Audit: one action, `theme.update`

Every write records one event `theme.update` in its transaction. Target: the client (kind `client`) for a
client theme; the **root folder** (kind `folder`) for the default theme, the object its permission is
checked on, so the event appears in the root folder's audit list for those who may read it. Detail, in the
shape of `client.update` (`{"client_id": …, "changes": {field: [old, new]}}`):

```json
{"client_id": "crm", "changes": {"heading": ["", "Sign in to Sales CRM"], "accent": ["#0b5cad", "#c2410c"]}}

{"theme": "default", "changes": {"logo": [null, {"content_type": "image/png", "bytes": 18234, "width": 480, "height": 120}]}}

{"client_id": "crm", "changes": {"background": [{"content_type": "image/jpeg", "bytes": 912004, "width": 2560, "height": 1600}, null]}}
```

An image is described by its stored format, byte size and pixel size, never its bytes or digest. The
one theme change without a `theme.update` event is the removal of a client's theme together with the
client (Decision 10): the `client.delete` event records the deletion, and the theme goes with it. The
proposal called the event `theme.updated`; the trail's actions are verb stems (`client.update`,
`user.avatar.set`), so this is `theme.update`. Rejected: separate actions per image (`theme.logo.set`,
`theme.logo.remove`, …), four more names for what the field name in `changes` already says.

### 13. Both hosts serve the theme files

With `IDP_ADMIN_URL`, the admin host renders two pages itself (the sign-out confirmation and the failed
callback, `adminhost.go`); they use the default theme and link `/theme/default.css` and its logo. And A2's
preview, running at `https://admin.…/admin/`, shows the stored images. So the three routes go into
`mountShared` beside `/avatars/{id}` and `/static/…`, and the platform requirement "Host routing" lists
them. The admin API, as always, only on the admin host in that layout.

### 14. Dev seed: the worked example

`backend/scripts/seed/plan.go` (run by `development/dev seed`, rerunnable) gets a theme step after the
clients: the default (`ACME`, "Sign in to ACME", "Use your company account.", `#0b5cad`, a logo),
`crm` ("Sign in to Sales CRM", `#c2410c`, a logo) and `wiki` (a background). The images are drawn in Go
(`image/draw`: a few coloured shapes, a gradient), so no binary file enters the repository. A theme
that already exists is left as it is and counted as found, like every other seeded object. The owner's
hand check then walks the table of the proposal: `/login?return=/oauth2/authorize?client_id=crm`
(orange, crm logo), `/login` (ACME), `…client_id=wiki` (photo background, in light and dark mode).

### 15. One settings row per scope, ready for the policy settings

This change creates the table and the store; later changes extend them. What this change does now, and
what it deliberately leaves for them:

```go
// directory/settings.go
type Settings struct {
	ID        uuid.UUID // DefaultSettingsID (uuid.Nil) or a client's id
	Theme     Theme     `gorm:"embedded"` // the login theme: texts, accent, image types and digests
	UpdatedAt time.Time
	// sign-in-policy adds a Policy group here, self-signup its fields; each with its own migration.
}

// readSettings is the one read path: the default's row and, when asked, one client's, named by
// object id or by client id, without image bytes. Every public read wraps it.
func (s *Service) readSettings(ctx context.Context, clientID uuid.UUID, slug string) (def, own Settings, found bool, err error)
```

| Public read | Used by | Through |
|---|---|---|
| `Settings(id)` | admin API `GET /api/theme`, `GET /api/clients/{id}/theme` | `readSettings` |
| `PageSettings(slug)` | every page (Decision 5) | `readSettings` |
| `SettingsPair(id)` | `/theme/{key}.css` | `readSettings` |
| `ThemeImageDigest(id, which)` | `/theme/{key}/logo`, `…/background` (the 304 decision) | `Settings(id)`, so `readSettings` |
| `ThemeImage(id, which)` | the 200 of an image | `readThemeImage`, the only blob read |

- **Later changes add columns to the same row.** `sign-in-policy` adds the policy columns (require MFA,
  require passkey, the "clients may override" list on the default) and `self-signup` the sign-up ones
  (allow sign-up, require approval, sign-up folder), each by its own migration `ALTER TABLE settings ADD
  …`, `NULL` meaning "inherit". Their API lives under its own paths (`/api/settings`,
  `/api/clients/{id}/settings`), where a `theme` object can sit beside the policy; `/api/theme` and the
  public `/theme/…` URLs of this change stay as they are.
- **"Empty" is decided per group.** The theme files and the page treat a row whose `Theme` group is all
  empty exactly like no row (`Theme.IsZero()`), because a later row may hold only policy. The row itself
  is deleted only when *every* group is empty (today: the theme). `DeleteClient` deletes the whole row,
  policy included, which is what "deleting a client deletes its settings" will mean.
- **A later overlay wraps the read path.** `settings-provisioning` will read `IDP_SETTINGS_FILE` (YAML) and
  `IDP_SETTING_*` environment variables at start and lay them over the stored values, authoritatively
  (sign-in-policy proposal § 7). It only has to wrap `readSettings` (and `readThemeImage`, for images
  configured as files) and refuse writes to configured fields; no caller changes. Writes therefore read the
  raw row inside their transaction (with the lock, Decision 10), never through `readSettings`, so the
  audit trail's old values are the stored ones.
- **Not done now:** no policy column, no overlay, no `/api/settings`. "When in doubt, leave it out."

Rejected: a key–value table (`scope, name, value`). It would hold the policy flags comfortably, but the
images and their digests, the per-field `NOT NULL` rules and MariaDB's per-column lengths would all
become strings in one column, and every read would assemble a struct from rows.

## Implementation notes

Decided while implementing (2026-12-04, owner away); each is small, none changes a requirement.

- **Locking reads where MariaDB needs them.** The race test (a theme write against `DeleteClient`)
  failed on MariaDB 11 with `Error 1020: Record has changed since last read in table 'settings'`.
  MariaDB's InnoDB now runs REPEATABLE READ with *snapshot isolation*: a transaction's first plain
  `SELECT` fixes a snapshot, and a later write to a row another transaction changed after that
  snapshot is refused. `DeleteClient` read the client with a plain `SELECT` (`takeClient`), then
  waited for the client row's lock held by the theme write, then tried to delete the `settings` row
  that write had just inserted. Fix: `DeleteClient` reads the client with `FOR UPDATE` (a locking
  read fixes no snapshot), and the theme writes read their `settings` row with `FOR UPDATE` too
  (`takeSettings`), after the owner's lock, so they always see the latest committed row. PostgreSQL
  (READ COMMITTED) and SQLite (serialised writers) were not affected; the lock order of Decision 10
  is unchanged.
- **`lockClient` returns the client** (`id`, `slug`), not just an error: the audit detail names the
  client by its `client_id`, and the lock is the one read that has it.
- **Files.** The store is `directory/settings.go` (the row, `readSettings`, the writes) and
  `directory/theme.go` (the theme's fields, validation, contrast); the image pipeline
  `directory/image.go`. The tasks' first draft said `themes.go`.
- **"No theme stored" is `Theme.IsZero()`.** The page's stylesheet key and the 404 of
  `/theme/{client}.css` test the theme group, not the row's existence (Decision 15). Today the two
  coincide.
- **The accent is re-checked once, in `merge`.** Decision 7 puts the defensive `^#[0-9a-f]{6}$` check
  in the CSS generator. It sits one step earlier, in the merge both the page and the stylesheet use, so
  that an accent left out of the CSS also leaves out the body class `accent`: otherwise the page would
  reference an `--accent` nobody defines, and its buttons would lose their colour. The log line names
  the settings key, never the value.
- **`Settings(id)` reads, it does not check.** For an id with no row, or one that is not a client, it
  returns empty settings; whether the id is a client is the admin API's `target` check. The public
  reads exclude `AdminClientID` (its stylesheet is 404 even if a row were inserted by hand).
- **The 500 page renders directly** (`fail` calls `render` with `builtin`), no longer through
  `notice`, so that nothing on that path looks the theme up.
- **`authorizeClient` also requires no scheme and no host**, beside the path. `safeReturn` already
  guarantees both; the check costs nothing and keeps the function correct on its own.
- **Refusal texts.** Pixel caps: `must be at most 8192×8192 pixels`, `must have at most 12582912
  pixels in all (as 4096×3072)`; size: `must be at most 2 MiB` (413 from the API: `the image must
  be at most 2 MiB`); stored size: `is too large once re-encoded (at most 4 MiB); use a simpler image`.
- **Test placement and spies.** The page and theme-file tests are `web/theme_test.go`, the API's
  `web/admin_theme_test.go`, the byte-identity test `web/golden_test.go` with its files in
  `web/testdata/golden/` (`go test ./internal/web -run TestGoldenPages -update` rewrites them; they
  were written before the templates changed). Same package and fixtures as `web_test.go` and
  `admin_test.go`, which would otherwise grow by half. The "store spy" is a GORM query callback on
  the test database (it counts `settings` queries and the blob reads, and makes them fail for the
  "database unavailable" case): no interface was put in front of `directory.Service` for tests. The
  normaliser spy is the package variable `normalizers` in `admin_theme.go`. The concurrency tests
  run on SQLite too, where they pass trivially.
- **Contrast figures.** On a grid of every fifth channel value plus the named worst cases, the derived
  colours reach at least 5.49:1 (light, text on tint), 5.50:1 (dark, text on tint) and 5.21:1 (dark
  link on the surface); Decision 7's "≈ 5.46" and "≈ 5.49" came from a finer grid. `#767676` on its
  first-draft tint is 4.03:1 (Decision 7 cut it to 4.02). The test asserts ≥ 4.5 only.
- **Seed images.** The logos are a rounded square with a ring and three or two bars, drawn at 480×120
  in the accent; wiki's background is a 1600×1000 teal-to-violet gradient with soft circles (stored
  unscaled, it fits 2560×1600). No binary file in the repository.

## Rejected alternatives (summary)

From the shaping proposal:

- **Custom CSS.** Endless surface, breaks on every template change; a stylesheet can exfiltrate form
  contents through attribute selectors that load a URL per guessed character.
- **SVG logos.** Scriptable (`<script>`, event attributes, external references); sanitising SVG well is a
  dependency of its own. Raster only.
- **Named themes assigned to clients.** More flexible, but not what was asked; a client that should look
  like another copies four fields.
- **Per-folder themes.** Folders are about administration, not about how sign-in looks.
- **Images on disk.** A volume to back up and share between replicas; the database already holds avatars.
- **Inline style with a nonce.** Loosens the CSP for four values a served stylesheet carries as well.
- **Theming the admin and profile apps, and mails.** Out of scope; can follow on the same store.
- **Flipping button text to black for light accents.** Hides a poor choice instead of explaining it.

Made in this design:

- **A table `themes`, or a second table for the policy settings beside it** (Decisions 1, 15): two
  tables keyed alike, two locks, two deletions; and a key–value table, which loses the column types.
- **Literal `'default'` as key** (Decision 2): a `TEXT` id in PostgreSQL, casts against `clients.id`.
- **Root folder's id as the default's key** (Decision 2): reads as per-folder theming.
- **Client id (`crm`) in theme URLs** (Decision 2): a client may be named `default`.
- **Derived shades in the generated CSS** (Decision 7): logic in a Go string; the class keeps `idp.css`
  in charge.
- **Deriving the built-in shades with `color-mix()` too** (Decision 7): changes the unthemed pages.
- **Refusing large images** (Decision 9): makes the administrator resize brand assets by hand.
- **PNG backgrounds** (Decision 9): five to ten times the bytes for photos.
- **Caching themes in memory** (Decision 5): invalidation across replicas for no measurable gain.
- **Theme fields inside the client's JSON** (Decision 11): uploads need own routes anyway.
- **Multipart or base64 uploads** (Decision 11): a parser or a third more bytes, for nothing.
- **Per-image audit actions** (Decision 12): the changed field already says it.
- **A periodic purge of orphaned themes** (Decision 10): one `DELETE` in the existing transaction.
- **`auth.PendingReturn` for the second-factor notices** (Decision 4): a new function to theme two rare
  error pages.
- **A pixel cap of 4096² or of 8 MP** (Decision 9): about 250 MiB at the decoder's peak, or refusing
  ordinary 12 MP photos.
- **A darker tint instead of `--color-on-subtle`** (Decision 7): changes every themed secondary button.
- **A `writable` flag in the theme** (Decision 11): the objects already carry the permissions.
- **`null` in a patch as "inherit" or as "absent"** (Decision 11): two spellings, or a silently ignored
  value.

## Risks / Trade-offs

- **A page costs one more query.** At most two small rows by primary key and one unique-index lookup;
  pages are few per sign-in. Measured, not cached (Decision 5).
- **Background download on first visit.** Up to ~1.5 MB once per browser and change, then cached for a
  year. An administrator who cares about slow connections leaves the background empty.
- **A theme can make the page ugly or misleading.** Only administrators holding `write` on the root
  folder or on the client set it, and every change is audited with old and new values. A client theme
  cannot change the URL bar, which stays the idp's: the user still sees where they sign in.
- **A forged `client_id` shows another client's look.** Accepted (Decision 4): the look is public, and
  nothing else follows from it.
- **A themed page reveals the client's object id** in its theme URLs. Accepted (Decision 4): a name,
  not a credential.
- **Uploads queue behind each other** (one normalisation per process, Decision 9). Accepted: uploads
  are rare administrator actions; the alternative is a memory peak that grows with concurrency.
- **Sideways phone photos** stay sideways (no EXIF orientation, Decision 9), as avatars do.
- **`color-mix()` on pre-2023 browsers** loses hover shades (Decision 7).
- **Dark mode and a dark accent.** Buttons keep the accent with white text (checked); a very dark accent
  is then a dark button on a dark page, legible but low in presence. Links and focus use the lightened mix.

## Migration Plan

- `00014_settings.sql` creates an empty table; nothing to convert. Upgraded instances look exactly as
  before until someone sets a theme.
- Rollback: as always, restore the backup and run the previous image; a previous binary refuses a
  database at version 14.
- `deployment/README.md` gets one bullet: what a theme is, where it is set (admin API now, the admin app
  after `admin-theming-ui`), that the default needs `write` on the root folder, and that images live in
  the database (backups grow by them).

## Open Questions

None. The owner settled the proposal's questions on 2026-12-04; Decisions 1–15 settle what it left to
the design.
