## Why

Since `i18n-sign-in` the sign-in pages and the mails speak English or German, but My profile does not: a German
user who picked Deutsch on `/login` lands on `/profile/apps` and reads "My apps", "Groups", "Security" and
"Confirm it's you". The roadmap's **D2** (`docs/proposals/roadmap/changes.html`, `i18n-apps`) puts both web apps
into the same languages. It is split in two: this change builds the mechanism in the shared kit and translates
My profile (8 components); `i18n-admin` then translates the admin app (about 40 components) with the same tools.

A few terms used below:

- The **kit** is `frontend/projects/kit/src`, the source both Angular apps compile through the `@idp/kit` alias:
  top bar, user menu, pager, footer, the API error helper.
- A **catalog** is a table from a *key* to the text in one language: `'nav.security': 'Security'` in English,
  `'nav.security': 'Sicherheit'` in German. Templates write `{{ 'nav.security' | t }}` where they wrote
  `Security` before; `t` is a *pipe*, Angular's name for a function applied inside a template.
- The **pick** is the language a browser chose on a page, kept in the cookie `__Host-idp_lang` for a year;
  **`users.locale`** is the user's stored language (migration 00012), which a sign-in after a pick writes.

## What Changes

- **A runtime catalog in the kit** (`kit/src/i18n.ts`, about 110 lines, no new dependency): the offered languages
  (`en`, `de`), the current language as an Angular signal, `translator()` that makes an app's `t` function from
  its catalogs, `{name}` placeholders, plural forms by `Intl.PluralRules`, numbers and dates by `Intl` in the
  current language (`formatNumber`, `formatDate`, the `when` pipe). The kit's own words (menus, pager, footer,
  API errors) live in `kit/src/messages.ts`; My profile's in `profile/src/app/i18n.ts`. German is typed against
  English, so a missing or extra key fails the build.
- **The language menu in the apps' top bar** (`kit/src/lang-menu.ts`), the counterpart of the sign-in pages'
  menu (`language-menu`): the current language in its own name, opening every offered language. A choice
  switches the app at once, without a reload.
- **Starting language decided by the server**: serving `/profile/…`'s `index.html`, the server writes the
  language into the root element, `<html lang="de" dir="ltr">`, by the sign-in pages' order without the
  application's hint: the pick, the user's `users.locale`, `Accept-Language`, `IDP_DEFAULT_LANGUAGE`.
- **The choice is stored**: `PATCH /api/me` accepts `{"locale": "de"}`, writes `users.locale` (no audit event,
  update time unchanged, like the sign-in's pick) and sets the pick cookie, so the sign-in pages and the mails
  agree with what was chosen in My profile.
- **API errors in the user's language**: the API keeps answering in English; the kit's `apiError()` translates by
  the error's code (`"requested"` → "Für diese Gruppe ist bereits eine Anfrage offen."), or by its message
  where one code carries several (`"conflict"` with `"username already exists"`). An unknown message is shown as
  sent.
- **My profile in German**: every section, Sie, the sign-in pages' terms.

## Impact

- Backend: `internal/spa/spa.go` (the gate names the language), `internal/web/{web.go,lang.go,me.go,adminhost.go}`,
  `internal/directory/users.go` (`SetLocale`); tests in `spa`, `web/me_test.go`.
- Frontend: kit `i18n.ts`, `messages.ts`, `lang-menu.ts`, `menu-keys.ts` (new), `top-bar.ts`, `user-menu.ts`,
  `pager.ts`, `footer.ts`, `app-tiles.ts`, `search-key.ts`, `digits.ts`, `http.ts`, `icons.ts`, `index.ts`;
  every component of My profile; two admin specs whose mocked errors are now translated by code.
- Specs: `platform` (new requirement App languages), `profile` (Profile app, Own profile), `authentication`
  (Language of a user).
- Docs: `docs/users/signing-in.md`, `CHANGELOG.md`.
