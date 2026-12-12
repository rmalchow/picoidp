## Why

`i18n-sign-in` put the language picker below the sign-in card as a row of links: "English · Deutsch". With two
languages that is fine; with the eight languages of the roadmap (D3) it becomes a paragraph of names under every
card, and it sits far from where people look for a language switch, the top bar. My profile and the admin app,
which get languages next (`i18n-profile`, `i18n-admin`), need the same control in their top bar, so the sign-in
pages and the apps should share one shape now.

## What Changes

- The row below the card goes. The top bar gets a **language menu**, between the brand and the account menu (or at
  the bar's end when nobody is signed in): a globe-like "languages" icon and the page's language in its own name
  ("English", "Deutsch"), opening a list of every offered language, each in its own name, the current one ticked and
  not a link.
- Still no script: a `<details><summary>`, as the account menu already is. Both menus share `name="top-menu"`, so
  opening one closes the other (the browser does it). The links, their `?lang=` addresses and the cookie are those of
  `languageLinks` in `backend/internal/web/lang.go`, unchanged.
- With one offered language there is no menu, as there was no row.

## Impact

`backend/internal/web/templates/layout.html`, `static/idp.css`, `i18n/catalogs/{en,de}.json` (one key,
`lang.menu`), the web tests and golden pages; `docs/users/signing-in.md`, `CHANGELOG.md`. Spec `authentication`
(Language picker).
