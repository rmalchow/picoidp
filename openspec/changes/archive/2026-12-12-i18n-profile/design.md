## Context

### What exists

- **My profile** (`frontend/projects/profile/src/app`) has eight components: the shell `app.ts` (top bar, the
  four section tabs), `apps.ts`, `groups.ts` (two lists), `profile.ts` (names and picture), `security.ts`
  (sign-ins, allowed apps) with `mfa.ts` inside it (password, authenticator app, passkeys, recovery codes, the
  inline "Confirm it's you"), and `user-agent.ts` ("Firefox 161 on Linux"). Every word is written into the
  templates, about 150 strings.
- **The kit** draws the top bar and user menu (`top-bar.ts`, `user-menu.ts`), the pager, the footer, the
  application tiles, the code boxes (`digits.ts`) and turns HTTP errors into `{status, error, message}`
  (`http.ts`, `apiError`), `message` being the server's English text.
- **Dates** come from Angular's `DatePipe` with its only built-in locale, `en-US`: `{{ x | date: 'mediumDate' }}`
  gives `Dec 12, 2026`.
- **The server** serves the app's `index.html` through `spa.Handler` (`backend/internal/spa/spa.go`) after a
  *gate*, `handler.gate` in `web.go`, which redirects to `/login` without a session. The built page says
  `<html lang="en">`.
- **The sign-in pages** decide their language in `pageLang` (`web/lang.go`): the pick (`?lang=` or the cookie
  `__Host-idp_lang`), the application's `ui_locales`, the signed-in user's `users.locale`, `Accept-Language`,
  `IDP_DEFAULT_LANGUAGE`. The cookie is `HttpOnly`: no script can read it.

### What the roadmap asked

D2 in `docs/proposals/roadmap/changes.html`: "A `t` pipe and catalog loader in `kit`, with the language switched
at runtime. My profile first, then the admin app. A language choice in My profile, stored as `users.locale`
through `PATCH /api/me`. The frontend CI check covers keys." The owner added: no new npm dependency; catalogs as
TypeScript objects, German typed against English; the starting language agreeing with the sign-in pages, decided
by the server when it serves `index.html` if possible.

## Goals / Non-Goals

**Goals:** My profile entirely in English or German; one mechanism the admin app reuses unchanged; a switch that
takes effect at once and is remembered for the user and the browser; the same language on the sign-in pages, in
the mails and in the app for the same person.

**Non-goals:** the admin app (`i18n-admin`, next); further languages and right-to-left layout (D3); translating
names, group descriptions, theme texts; changing the API's error messages (they stay English, platform
"Languages").

## Decisions

### 1. A runtime catalog in the kit, TypeScript objects, one `t` per app

`kit/src/i18n.ts` holds the mechanism, each app its words:

```ts
// profile/src/app/i18n.ts
const en = {
  'nav.security': 'Security',
  'security.revoke_q': 'Revoke {name}?',
  'mfa.codes_left': { one: '{n} left', other: '{n} left' },
  …
};
const de: Translation<typeof en> = {
  'nav.security': 'Sicherheit',
  'security.revoke_q': '{name} widerrufen?',
  'mfa.codes_left': { one: '{n} übrig', other: '{n} übrig' },
  …
};
export const t = translator({ en, de });
@Pipe({ name: 't', pure: false }) export class T { transform(key: Key, params?: Params) { return t(key, params); } }
```

```html
<h1 class="kit-page-title">{{ 'nav.security' | t }}</h1>
<span>{{ 'security.revoke_q' | t: { name: c.name } }}</span>
```

- `Translation<T>` maps every key of the English object to an entry, so a German catalog missing
  `'nav.security'` fails `tsc` ("Property 'nav.security' is missing"), and one with a stray key fails too (an
  object literal may not carry unknown properties). That is the roadmap's "frontend CI check": `ng build` in
  `development/dev ui-check`.
- The pipe's parameter is the app's `Key` type, and the apps build with `strictTemplates`, so
  `{{ 'nav.securty' | t }}` fails the build as well; the first try of this change caught `paging.total()` being
  `number | null` that way.
- A **plural entry** is an object of CLDR categories (`one`, `other`; Arabic in D3 will need `zero` … `many`),
  chosen by `Intl.PluralRules` for `params.n`, the same format as the server's catalogs (i18n-sign-in Decision 1).
  A missing category falls back to `other`.
- **Placeholders** are `{name}`; a number is written the language's way, `1.234` in German. Values are plain text
  and Angular escapes them like any interpolation.
- **Lookup**: the current language, else English, else the key. The types make the last two unreachable.
- The pipe is **impure** and reads the language signal: when the language changes, every component that used the
  pipe is marked for checking by Angular's signal tracking, also under `OnPush`. An impure pipe runs on each
  change detection; a lookup in a plain object costs nothing next to the template around it.
- The kit has its **own catalog** (`kit/src/messages.ts`, `kt` and a `t` pipe of its own) for the top bar, the
  menus, the pager, the footer, the tiles, the code boxes and the API errors. Each app's components import their
  app's `T`; kit components import the kit's.

Rejected:

- **`@angular/localize`** (Angular's own i18n). It compiles one bundle per language at build time, so switching
  means loading another app; the binary would embed every app once per language, and a ninth language means a
  new build target.
- **ngx-translate, Transloco.** A dependency for what is a map lookup; both load JSON at run time, which loses
  the type check of keys.
- **JSON catalogs fetched at run time**, or **sharing the server's catalogs**. A fetch is a request before the
  first word can be drawn, and untyped. The apps' words are different words from the sign-in pages' anyway; the
  *terms* are shared (Decision 7), not the files.
- **One `t` pipe in the kit with keys merged by declaration merging** (`declare module '@idp/kit' { interface
  Messages … }`). It would let every app use one pipe, but module augmentation through a path alias that
  re-exports is fragile, and component tests would need the app's catalog registered before they render. A
  ten-line pipe per app is simpler.
- **A pure pipe with the language as an argument** (`{{ 'x' | t: lang() }}`). Every use would have to pass it.

### 2. The starting language comes with `index.html`

The gate that already decides whether `/profile/…` gets the app now also names its language:

```go
// spa.Handler(name, app, gate func(w, r) (lang, dir string, ok bool))
lang := h.appLang(w, r, st.cur.User.Locale)   // web/lang.go
return lang, i18n.Dir(lang), true
```

and `spa.Handler` replaces `<html lang="en">` in the built page with `<html lang="de" dir="ltr">`. The kit reads
`document.documentElement.lang` once at start. `appLang` is `pageLang` without the application's `ui_locales` (an
app has no authorization request):

| Source | Example | My profile starts in |
|---|---|---|
| `?lang=de` on the address (also sets the cookie) | `/profile/security?lang=de` | German |
| cookie `__Host-idp_lang=de` | picked on `/login` | German |
| `users.locale` | alice chose Deutsch last week in another browser | German |
| `Accept-Language: de-AT,de;q=0.9` | | German |
| `IDP_DEFAULT_LANGUAGE` | `de` | German |

Rejected:

- **Asking the API** (`GET /api/me` carrying `locale`). The shell would draw in English and then switch, or
  wait; and it would still not know the browser's pick, which only the server can read (`HttpOnly`).
- **`navigator.language` in the browser.** It ignores the pick and the stored language, so My profile could be
  English right after a German sign-in page.

### 3. A choice is stored with `PATCH /api/me`

`PATCH /api/me {"locale":"de"}` stores the language as the user's and sets the pick cookie, the same cookie the
sign-in pages set, so that:

1. alice opens My profile in English, chooses Deutsch: the app switches at once;
2. `PATCH /api/me` writes `users.locale = 'de'` and `Set-Cookie: __Host-idp_lang=de; Max-Age=31536000; …`;
3. she signs out: the sign-in page is German (the cookie), her next mail is German (`users.locale`);
4. on her phone, without the cookie, My profile starts German (`users.locale`).

- Like the pick at sign-in (i18n-sign-in Decision 6) the write records **no audit event** and leaves
  `updated_at` alone: it is a preference, not a change to the directory entry. `directory.SetLocale` does the
  single-column update.
- **No permission**: one's own language is one's own, as the avatar is. The other fields of `PATCH /api/me` keep
  their rules; `locale` may come alone or with them.
- A tag that is not exactly an offered language is answered `422 invalid` with `field: "locale"`.
- If the request fails, the switch stays for this visit; the menu says nothing. A failed preference is not worth
  an error line in the top bar, and the next load decides as before.

Rejected:

- **A new endpoint** (`PUT /api/me/locale`). `PATCH /api/me` already changes the user's own profile fields, and
  the roadmap named it.
- **`localStorage`.** It would be a third place the language lives, invisible to the server, the sign-in pages
  and the mails.

### 4. The language menu

`kit/src/lang-menu.ts`, in the top bar between the projected middle and the user menu, the same shape as the
sign-in pages' `<details>` menu (language-menu) but a real menu button, as the user menu is: `aria-haspopup`,
`role="menu"`, items `role="menuitemradio"` with `aria-checked`, each carrying `lang`; arrows, Home, End, Escape
and Tab as in the user menu (those keys moved to `menu-keys.ts`, used by both). The button's name is
"Language: English" / "Sprache: Deutsch". Placement uses `inset-inline-end`, so D3's right-to-left mirrors it.
With one offered language the top bar draws no menu. The top bar's new input `languageSave` names where a choice
is stored: `/api/me` in My profile.

### 5. Dates and numbers through `Intl`

`formatDate(value, 'date' | 'datetime')` uses `toLocaleString(language, { dateStyle: 'medium' [, timeStyle:
'short'] })`: `Dec 1, 2026` in English, `01.12.2026` in German. Templates write `{{ x | when }}` where they wrote
`{{ x | date: 'mediumDate' }}`. Fixed formats that read the same in every language (`yyyy-MM-dd` on a group's
expiry) stay on Angular's `DatePipe`.

Rejected: **Angular's locale data** (`registerLocaleData(localeDe)` with `DatePipe`). It works, but every
language's data must be imported into the bundle and the pipe's locale is fixed when the app starts
(`LOCALE_ID`), so a runtime switch would not reach it.

### 6. API errors translated by code in the kit

The API stays as it is: `{"error": "requested", "message": "a request for this group is already open"}`, English
(platform "Languages"). `apiError()` in the kit now fills `message` in the current language and keeps the
server's text as `sent`:

| Response | German `message` | How |
|---|---|---|
| `requested`, "a request for this group is already open" | Für diese Gruppe ist bereits eine Anfrage offen. | code `api.requested` |
| `conflict`, "username already exists" | Dieser Benutzername ist vergeben. | message (code `conflict` has several) |
| `invalid`, "too long" | Zu lang. | message, the directory's validation reasons |
| `invalid`, "must name totp or passkey, each once" | must name totp or passkey, each once | unknown message: as sent |

Codes whose message varies (`invalid`, `conflict`, `forbidden`, `not_found`, `too_large`, `bad_request`) are
translated only by a known message; every other code by the code. My profile's "Enter a display name." for a
`required` field reads `sent`.

Rejected: **changing the API** to send a key or a translated message. Every client of the admin API would see the
change, and the server would need the caller's language on every error.

### 7. German wording

Sie throughout. The terms of `backend/internal/i18n/catalogs/de.json`: Anmelden / Abmelden, Passkey,
Authenticator-App, Wiederherstellungscodes, zweiter Faktor, "Bestätigen Sie, dass Sie es sind", Benutzername,
Anzeigename, E-Mail, Mein Profil, Administration, "Angemeldet bleiben" (the remembered sign-in). New ones: Meine
Anwendungen (My apps), Erlaubte Anwendungen (Allowed apps), Sicherheit, Verzeichnis (the root folder, Directory),
Beitritt anfragen (Apply), Verlängerung anfragen (Request extension).

### 8. Page titles

The routes' `title` becomes a function (`title: () => t('nav.security')`), so the tab says "Sicherheit" after a
navigation. A switch does not retitle the current tab until the next navigation; not worth a title strategy.
