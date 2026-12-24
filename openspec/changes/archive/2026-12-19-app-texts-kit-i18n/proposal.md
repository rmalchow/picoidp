# App texts read by key (kit i18n tool)

## Goal

Every text that the admin app and the My profile app show a person comes from a message key in the app's catalogue
(`i18n/<tag>/app/admin.json`, `i18n/<tag>/app/profile.json`, and the shared `i18n/<tag>/kit.json`). The texts are no
longer written in the components. The catalogues are generated, and checked, by the kit's tool `pico-uikit-i18n`
(`frontend/node_modules/pico-uikit/tools/i18n.mjs`, kit USAGE.md section 25).

Terms used below, explained once:

- **Key**: the name a text is looked up by, such as `admin.overview.title`. The English text is the value in
  `i18n/en/app/admin.json`. Every other language has the same key with its own text.
- **Catalogue**: one JSON file per language and area: `i18n/de/app/admin.json` holds German for the admin app.
- **Generated module**: the TypeScript file the tool writes from the catalogues. The app imports it; nobody edits it by hand.
  For the admin app it is `frontend/projects/admin/src/app/i18n/admin/<tag>.ts`, one file per language, so a page loads only the
  language it shows.
- **Literal text**: a word written straight into a template (`<h1>Overview</h1>`, or `aria-label="Sections"`). The tool
  reports it unless the word is a key or is listed in `i18n/allow.txt` (a brand such as `PicoIDP`).

## Affected components

- `frontend/projects/admin/src/app`: the shell (`app.ts`, `app.config.ts`), the 9 `tools/` components with an inline
  `TEXTS` table, and the `objects/` components with an inline `TEXT` table.
- `frontend/projects/profile/src/app`: the shell, `apps.ts`, the groups, profile and security sections (`TEXT` tables in
  `mfa.ts`, `security.ts`, `profile-page.ts`, `groups.ts`), the passkey prompt, the QR widget, and `api-error.ts` (the
  error messages a failed request shows).
- `i18n/config.json` (the output paths), `i18n/en/kit.json` and `i18n/en/app/*.json` (new keys, with a translation in each
  other language), and `i18n/allow.txt` where a word must stay literal.
- `frontend/src/i18n/`: a new folder for the two things both apps share, the kit's generated module
  (`kit.generated.ts`, the words of pico-uikit's pager, menus, footer and API errors) and the list of languages
  (`languages.generated.ts`).

## Worked example: one tile on the Overview

Before, `frontend/projects/admin/src/app/tools/overview.ts` holds its words in a table:

```ts
const TEXTS = { stats: 'Sign-ins, last 24 hours', waiting: (n: number) => (n === 1 ? '1 request waits for your approval.' : `${n} requests wait for your approval.`) };
// template: <h2>{{ texts.stats }}</h2>   <p>{{ waitingText() }}</p>
```

The table has one language, and a German reader sees English. After the change the component reads the catalogue:

```ts
protected readonly t = t;            // from ../i18n/messages (the app's lookup)
// template: <h2>{{ t('admin.overview.stats') }}</h2>   <p>{{ t('admin.overview.waiting', { n: waiting() }) }}</p>
```

`i18n/en/app/admin.json` carries `"admin.overview.waiting": { "one": "1 request waits for your approval.", "other": "{n} requests wait for your approval." }`,
and `i18n/de/app/admin.json` carries the German plural forms. The English text on the screen does not change.

## Where the language comes from

The admin and profile apps have no language signal in this rewrite: the top bar's language menu lists English only, and
nothing reads the language the server chose. The server does choose one: each browser keeps its language in the cookie
`__Host-idp_lang` (`backend/internal/web/lang.go`), and `GET /api/session` (admin) and `GET /api/me` (profile) return it as
`language`. `PATCH /api/session` and `PATCH /api/me` save a new one.

So the app reads `language` from the response it already loads, and the language menu offers every language in
`languages.generated.ts`. Choosing one saves it with the PATCH and switches the page at once. This is a behaviour change: the
menu now lists German, Spanish, French, Japanese, Korean and Chinese, where it listed English only. It is the behaviour
the old shared UI had (`<idp-lang-menu save="/api/session">`), and the owner asked for German to be reachable from the
language menu. The change is recorded in `specs/app-texts/spec.md`.

## Rejected

- **A language from the browser alone (`navigator.language`).** The server already stores the reader's choice; a browser
  guess would disagree with it after the reader picks a language in the menu.
- **Keeping `TEXTS` tables and translating them in place.** A table lives in one component and one language. It cannot be
  checked by the tool, and a second copy of the English would drift from the catalogue.
- **Putting the kit's words into each app's catalogue.** The tool keeps the kit's keys (`pager.*`, `menu.*`, `api.*`) in one
  area, shared by both apps. A copy in each app would be two catalogues with the same keys, which the tool refuses.
- **Creating a `shared` or `idp-shared` Angular project for the kit's module.** The owner removed the shared UI. The module
  sits in `frontend/src/i18n/` and both apps import it through a path alias.
- **Adding `allow.txt` entries for English words that are shown.** `allow.txt` is for words no translation changes (a brand,
  an example code). A word a reader sees in English and German must be a key.

## Impact

- Visible behaviour: the English text is unchanged. The language menu lists the seven offered languages and switches the
  page's texts; the German, Spanish, French, Japanese, Korean and Chinese texts are the catalogue's.
- No API, data or permission change. The server's language endpoints already exist.
- Build: both apps build with the generated modules committed. `npx pico-uikit-i18n --check` is run after each catalogue edit.
