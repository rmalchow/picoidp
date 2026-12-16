# Design: api-account-contract

Each decision below was a real choice. Where two options were possible, the rejected one is named.

## Decision 1: `GET /api/me` needs no new core field

The contract's core set is `id`, `username`, `email`, `email_verified`, `display_name`, `given_name`,
`family_name`, `avatar_url`, `language`. `profileOut` in `backend/internal/web/me.go` already has each of them with
the JSON names the contract uses. The only additions are inside `brand`, so the change is additive for every
client that reads the response.

## Decision 2: `language` and `locale` both accepted; `language` wins

`patchMe` decodes both fields. When `language` is present it is used, whatever `locale` says. When only `locale` is
present it is used exactly as before. Both go through `setLanguage`, which checks the offered list, stores the
user's language and keeps the browser's pick.

Worked example, alice sends `{"language":"fr","locale":"de"}`: her language becomes `fr`, the response has
`"language": "fr"`, and no `de` is stored. Rejected: refusing the request with 400 when both names are sent. It is
stricter than needed, and no client sends both; the rule above is one line in the spec.

## Decision 3: the refusal names the field the request used

`setLanguage` takes the field name as a parameter. `{"language":"xx"}` is refused with 422 naming `language`;
`{"locale":"xx"}` with 422 naming `locale`. Rejected: always naming `language`. A client still sending `locale`
would then receive an error about a field it did not send.

## Decision 4: `accent` and `background_url` read the way the stylesheet reads them

`brand()` builds the default theme with `merge(def, Settings{})`, the same call `themeStylesheet` makes for
`default.css`, and takes `m.accent` and `m.backgroundURL()` from the merged value. The merge already drops an accent
that is not exactly `#rrggbb` (lower case), so `brand.accent` can only be a valid value or `""`. The background is the
default's image, with the same `?v=` version the stylesheet uses; a preset or no background gives `null`.

Rejected: reading the settings rows directly in `brand()`. Then the page stylesheet and the shell could disagree
on what the accent is (a locked or invalid value would be read differently).

## Decision 5: `topbar` and `logo_plate` stay

They are in `brand` today and the shell reads them. The login-theme cut (picorules, the next change in this series)
removes them; removing them here would couple two changes.

## Decision 6: the admin session call keeps `locale`

`PATCH /api/session` (admin app) takes `{"locale": …}` and is not `/api/me`. The shared language menu
(`frontend/projects/kit/src/lang-menu.ts`) sends `{language}` to `/api/me` and `{locale}` to any other target. The
check is on the target path, in one place, with a comment. Rejected: changing the admin endpoint too, which would
widen the change to the admin API without need. Its `setLanguage` call passes `"locale"` as the field name.

## Decision 7: the `username` difference is recorded, not fixed

The contract lists the accepted fields without `username`. picoidp accepts `username` from a user with `write` on
herself (the access rule, `Editable` in `profileOut`). Changing that is a behaviour change for real users, and the
owner has not asked for it. The proposal records it; the spec delta leaves the `Own profile` rule about
`username` as it is.

## Decision 8: the spec for `brand` lives in `profile` and `admin-api`

`Own profile` (profile spec) owns `GET /api/me`, so it carries the brand fields. `Caller identity` (admin-api spec)
says `brand` is what `GET /api/me` carries, so its parenthetical gains the two fields. No other spec states the
brand's fields.

## Not verified here

Postgres and MariaDB store tests: `dbtest.Each` skips them when `IDP_TEST_POSTGRES_URL` and `IDP_TEST_MYSQL_URL`
are not set. The new test ran on SQLite only. No migration is needed (no table or column changes).
