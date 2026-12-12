## Why

Everyone who signs in through PicoIDP reads English, whatever their browser asks for. The sign-in pages are 17
`html/template` pages in `backend/internal/web/templates/` with every word written into the markup
(`<h1>Check your email</h1>` in `code.html`), about 50 more sentences are Go string constants in
`backend/internal/web/*.go` (`msgCodeWrong = "That code was not accepted. A code is valid for 10 minutes."` in
`code.go`), and the 10 mails in `backend/internal/mail/templates/*.txt` are English prose. `layout.html` says
`<html lang="en">` on every page.

The roadmap's section "D · Languages" (`docs/proposals/roadmap/`) shapes eight languages across the sign-in
pages, the mails and both web apps, split into three changes. This is the first, **D1**: the *mechanism* for the
server-rendered pages and the mails, shipped with English and German, which the owner can check himself. D2
(`i18n-apps`, My profile and the admin app) and D3 (`i18n-languages`: French, Spanish, Simplified Chinese,
Korean, Japanese, Arabic, the last written right to left) build on it, so D1 lays the foundations they need even
where English and German alone would not: plural rules for languages with up to six forms, logical CSS
properties so that a right-to-left page needs no second stylesheet, `lang` and `dir` on `<html>`, a catalog
format the Angular kit can read as it is, and a stored language per user.

A few terms used throughout:

- A **catalog** is one JSON file per language mapping a *key* to the text for that language:
  `"code.heading": "Check your email"` in `en.json`, `"code.heading": "Prüfen Sie Ihre E-Mails"` in `de.json`.
  A template writes `{{t "code.heading"}}` where it wrote the English words before.
- A **plural category** is one of the six forms CLDR (the Unicode Common Locale Data Repository, the
  standard source of such rules) names `zero`, `one`, `two`, `few`, `many`, `other`. English and German use
  `one` ("1 second") and `other` ("30 seconds"); Arabic uses all six; Japanese only `other`.
- **`ui_locales`** is an OpenID Connect parameter an application may add to its authorization request to say
  which languages its user prefers (`ui_locales=de fr`). PicoIDP ignores it today.

## What Changes

- **Two languages, `en` and `de`.** Every text a sign-in page or a mail shows comes from the language's
  catalog or the language's mail template, other than values from the directory (a display name), the theme
  and the client (its name). German addresses the reader formally (*Sie*).
- **Catalogs** (`backend/internal/i18n/catalogs/en.json`, `de.json`, embedded): flat keys, named placeholders
  (`"Too many attempts. Try again in {n} seconds."`), plural entries holding one text per CLDR category,
  plain text only (no markup), escaped by `html/template` like any other value. A new package
  `backend/internal/i18n` loads them, matches languages with `golang.org/x/text/language` and picks plural
  forms with `golang.org/x/text/feature/plural`, both already in the `golang.org/x/text` module the binary
  depends on.
- **Pages**: templates call `{{t "key"}}` and `{{tn "key" .N}}`; the `msg*` constants become catalog keys;
  the password and field refusals shown on pages are mapped to catalog keys; the scripts' few visible words
  (`Copied`, `Digit 1 of 6`, the passkey hand-over) reach them through `data-` attributes the template fills.
  `<html lang="de" dir="ltr">`.
- **Choosing the language**, first match wins: a language **picked** on the page; the authorization request's
  `ui_locales`; the signed-in user's stored language; `Accept-Language`; `IDP_DEFAULT_LANGUAGE` (new, default
  `en`). Regional variants match their language (`de-AT` → `de`). The pick comes first, ahead of the
  roadmap's order, so that a pick is not undone on the next page by the application's hint (design.md
  Decision 4).
- **A language picker** below the card of every sign-in page: the offered languages, each named in itself
  ("English", "Deutsch"), as plain links that work without script. A pick is kept in the cookie
  `__Host-idp_lang`.
- **`users.locale`** (migration 00012, all three dialects): a user's language, empty by default. A completed
  sign-in in a browser that picked a language stores it; an account made through sign-up takes the language
  it was confirmed in. Before a session exists the pages never use it, so a typed name cannot reveal an
  account or its language.
- **Mails**: one template per language (`backend/internal/mail/templates/en/code.txt`,
  `…/de/code.txt`), sent in the recipient's language, else the language of the recipient's own sign-in page
  that caused it, else `IDP_DEFAULT_LANGUAGE`. Dates in mails are written in the mail's language, still in UTC.
- **OpenID Connect**: `ui_locales` is honoured on `/oauth2/authorize` and `/oauth2/logout` and kept through
  the sign-in; discovery advertises `ui_locales_supported: ["en", "de"]`.
- **Theme texts** (the admin-written wordmark, heading and message) are shown as written in every language;
  only the built-in heading "Sign in", shown where no theme sets one, is translated. Per-language theme texts
  are left out (design.md Decision 9).
- **Stays English**: logs, audit events, the `message` of JSON API errors, the `/attributions` page.
- **Checks**: `backend/scripts/check.sh` fails on a catalog missing a key or holding an unused one, on
  mismatched placeholders, markup in a catalog, missing plural forms, a mail template missing in one
  language, and a physical `left`/`right` property in the sign-in stylesheet.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `platform`: new Languages, Default language and Catalog check; Times in UTC (dates in mails, in the mail's
  language).
- `authentication`: new Page language, Language picker, Language of a user, Mail language.
- `signup`: new Sign-up language.
- `oidc`: new Requested language (`ui_locales`); Discovery (`ui_locales_supported`), modified here before
  `device-code` modifies it on top.
- `theming`: new Theme texts in every language.

## Impact

- Backend: new `internal/i18n` (catalogs, matching, plural forms, dates); `internal/web` (every template,
  `web.go` parsing per language, the page middleware choosing the language, `view` messages, `theme.go`'s
  built-in heading and client band, the picker, `static/*.js` strings, `static/idp.css` logical properties);
  `internal/mail` (per-language templates, `Message.Lang`, a `date` function); `internal/auth` (`Requester`
  gains the page language and the pick, `completeLogin` stores the pick, mail call sites pass a language,
  `describeUserAgent` split in two); `internal/oidc` (`canonicalOf` keeps the matched `ui_locales`,
  discovery); `internal/directory` (`User.Locale`); `internal/config` (`IDP_DEFAULT_LANGUAGE`).
- Database: migration `00012_user_locale.sql` in `sqlite`, `postgres`, `mysql`: one nullable column. Nothing
  is rewritten. (`device-code` takes 00013.)
- Frontend: none (D2).
- Docs: configuration (`IDP_DEFAULT_LANGUAGE`), mail templates per language, `ui_locales` for application
  developers, the language picker for users, changelog.
- No new dependency, one new setting, no new endpoint.
