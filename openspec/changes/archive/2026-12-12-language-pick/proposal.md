## Why

The owner, in a browser set to English, opened the sign-in page, picked **Deutsch** in its language menu,
finished signing in, and My profile came up in **English**. Two things were behind it:

- **In the dev stack the apps never saw the server's language.** My profile (`/profile/…`) and the admin app
  (`/admin/…`) learn the language they start in from the root element of their `index.html`
  (`<html lang="de">`), which the Go server writes when it serves that file (`appLang`, i18n-profile design
  Decision 2). In the dev stack Traefik routes `/profile` and `/admin` to `ng serve`
  (`development/docker-compose.yml`, routers `profile-ui` and `admin-ui`), which serves its own
  `index.html` with `lang="en"`, so the app fell back to English whatever the cookie said:

  ```
  $ curl -s -H 'Cookie: __Host-idp_lang=de' https://www.idp.acmealias.org/profile/ | head -c 40
  <!doctype html><html lang="en">…          ← ng serve, not Go
  ```

  In production Go serves `index.html`, so it would have worked there; but the dev stack must behave like
  production, and an app should not depend on one attribute of one file alone.
- **The rule for what is remembered was loose.** The *pick* (the language chosen in a language menu, kept in
  the cookie `__Host-idp_lang`) was stored for any choice, and a user's stored language (`users.locale`)
  decided pages and apps whenever no pick did. The owner set the rule:

  > The selected language should ALWAYS be stored in the browser as a cookie if it differs from the default
  > the server would select from the environment.

## What Changes

- **The pick cookie is kept only off the browser's default.** The *browser's default* is the language its
  `Accept-Language` header names among the offered ones (`en`, `de`), else `IDP_DEFAULT_LANGUAGE`, else
  English. Choosing a language that differs from it sets the cookie; choosing the default deletes a cookie the
  browser holds. This holds everywhere a language is chosen: the sign-in pages' menu (`?lang=`), My profile
  (`PATCH /api/me {"locale"}`), the admin app (`PATCH /api/session {"locale"}`), and `?lang=` on the apps'
  pages. One addition, explained in design.md Decision 3: on a sign-in page whose application asked for a
  language (`ui_locales`), a pick that overrides that hint is kept too, or the next page of the same sign-in
  would fall back to the hint.
- **The browser decides pages, the account decides mails.** Page and app language is now: `lang` parameter >
  pick cookie > (pages only) `ui_locales` > `Accept-Language` > `IDP_DEFAULT_LANGUAGE`. `users.locale` no longer
  decides any page or app; it is still written on every explicit choice by a signed-in user, and at sign-in
  after a pick, and decides the language of that user's mails. **This is a recommendation the owner has not
  yet confirmed** (design.md Decision 2 explains why it follows from the rule).
- **The apps learn their language from the API as well.** `GET /api/me` and `GET /api/session` carry
  `language`, computed exactly as for the entry page; the kit's new `followLanguage()` switches the app to it on
  the first load when the entry page said otherwise. The entry page keeps its `lang`, so production shows no
  flash of the wrong language.

## Capabilities

### Modified Capabilities

- `authentication`: Page language (no user's language), Language picker (cookie only off the default),
  Mail language (scenario: account language, not the page's).
- `platform`: App languages (no user's language; `language` from the API; the app follows it).
- `profile`: Own profile (`language` in `GET /api/me`; `PATCH` keeps the pick by the new rule).
- `admin-api`: Caller identity (`language` in `GET /api/session`; `PATCH` keeps the pick by the new rule).

## Impact

- `backend/internal/web/lang.go` (`browserLang`, `keepPick`, `hintLang`; `pageLang` and `appLang` without the
  user's language), `web.go`, `adminhost.go`, `me.go`, `admin_objects.go`; tests in `lang_test.go`,
  `me_test.go`, `admin_test.go`.
- `frontend/projects/kit/src/i18n.ts` (`followLanguage`), `profile/src/app/me-api.ts`,
  `admin/src/app/admin-api.ts`; specs in both apps' `i18n.spec.ts`.
- `docs/users/signing-in.md`, `admin-app.md`, `applications.md`.
- No migration, no new setting, no new endpoint, no new UI text.
