# API account contract: one shape for `/api/me` in every app

## Why

Every app with a signed-in user (picogit, picoidp, acmealias) has to tell the shared shell who is signed in and how
the app is branded. Each app answers in its own shape today. The shared rules are in
`~/Git/git.rand0m.me/share/picorules/api-account.md` (decided 2026-12-16, picoidp as the reference). This change
makes picoidp answer exactly that contract, so the other apps can later copy one shape. Nothing is removed here.

## Terms

Terms used below:

- **Contract**: the field names and rules in `picorules/api-account.md`. The field names are fixed; a rename is a
  contract change, made there first.
- **Shell**: the frame every app draws around its pages (the top bar with the brand, the user menu, the language
  menu). It reads `GET /api/me` on every page, which is why the brand travels inside that response and not in a
  second request.
- **Brand**: the object `brand` inside `GET /api/me`. picoidp fills it from its default theme (the one the admin
  edits at `GET /api/theme`).
- **Accent**: the one colour the theme sets for buttons and links, as `#rrggbb` in lower case. The stylesheet
  `/theme/default.css` writes it as `--accent`; the shell reads the same value from `brand.accent`.
- **Alias**: a second name for the same request field. `PATCH /api/me` today takes `locale`; the contract's name is
  `language`. Both are accepted for now, so a client that still sends `locale` keeps working.

## What already matches

`GET /api/me` already returns every core field of the contract: `id`, `username`, `email`, `email_verified`,
`display_name`, `given_name`, `family_name`, `avatar_url` and `language` (`backend/internal/web/me.go`, the
`profileOut` struct). Nothing is added there. The test added in this change checks the full set.

## What changes

Worked example, a theme with an accent and a background image, and alice (language `de`) opening My profile:

Before:

```json
"brand": { "wordmark": "ACME", "logo_url": "/theme/default/logo?v=2a7c", "topbar": "follow", "logo_plate": "none" }
```

After (`topbar` and `logo_plate` stay until the separate login-theme cut removes them):

```json
"brand": { "wordmark": "ACME", "logo_url": "/theme/default/logo?v=2a7c", "accent": "#0b5cad",
           "background_url": "/theme/default/background?v=e4e4e4e4e4e4e4e4", "topbar": "follow", "logo_plate": "none" }
```

Without a background image, or with a background preset (the built-in patterns such as `aurora`), `background_url`
is `null`. With no accent set, `accent` is `""`, as `wordmark` is when unset.

Language field. Her profile page sends:

```http
PATCH /api/me
{"language": "fr"}
```

The response is her profile with `language` `fr`. The same body with `locale` in place of `language` does the same,
and a request with both names uses `language`. A value that is not offered (`xx`) is refused with 422 naming the
field the request used, so an old client sees `locale` in the error and a new one sees `language`.

## What is not in this change

- `/api/v1/me` keeps working for picogit's and acmealias's own clients; the contract adds `/api/me` beside it and
  removing the old path is a later change in each repo.
- `GET /api/theme` (the admin's theme editor, with its overrides) is not part of the contract and is unchanged.
- `topbar` and `logo_plate` stay in `brand`. The login-theme cut removes them.
- The admin app's own session call, `PATCH /api/session` with `{"locale": …}`, keeps `locale`: it is not
  `/api/me`, and the contract does not cover it. The shell's language menu sends `language` only to `/api/me`.

## Rejected

- **A separate `/api/brand` endpoint.** The contract puts the brand inside `/api/me` because the shell needs it on
  every page; a second request would double the round trips of each page load.
- **Renaming `/api/v1/me` now.** It breaks clients that exist today.
- **Dropping `locale` at once.** Clients in other repos (and the admin app's own session call) still send it. The
  alias is removed in a later change, after those are moved.
- **Sending `language` from the admin app too** (by changing `/api/session` to accept it). That is an admin API
  change, outside this contract; it would widen the change for no gain now.

## Known difference, left as it is

The contract says `PATCH /api/me` accepts only `display_name`, `given_name`, `family_name` and `language`, and
refuses `username`. picoidp also accepts `username` from a user with `write` on herself, and the profile app offers
that field. This change does not remove it: removing it changes behaviour the owner has not asked about. The
difference is recorded here so that the owner decides; see design.md.
