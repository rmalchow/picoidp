# Translations

Every text PicoIDP shows a person lives here, one directory per language. English (`en/`) is the
source: a key exists because English has it, and every other language has exactly the same keys.

```
i18n/
  languages.json        the offered languages, in menu order, English first
  en/
    signin.json         the sign-in pages, and messages the server writes on them
    kit.json            the words both apps share: top bar, menus, pager, footer, API errors
    profile.json        My profile
    admin.json          the admin app
    mail/*.txt          one email each: a "subject" and a "body" (Go text/template)
  de/                   the same files, in German
```

The code never reads these files. `frontend/scripts/i18n.mjs` checks them and writes what the code
reads; those generated files are committed (so building the binary needs no Node) and say
"Generated … edit there" at the top. Never edit them by hand.

```
cd frontend && npm run i18n          # after any edit here: check, then regenerate
```

| Source                     | Generated                                                       |
|----------------------------|-----------------------------------------------------------------|
| `<tag>/signin.json`        | `backend/internal/i18n/catalogs/<tag>.json`                     |
| `<tag>/mail/*.txt`         | `backend/internal/mail/templates/<tag>/*.txt`                   |
| `<tag>/kit.json`           | `frontend/projects/kit/src/messages.generated.ts`               |
| `<tag>/profile.json`       | `frontend/projects/profile/src/app/messages.generated.ts`       |
| `<tag>/admin.json`         | `frontend/projects/admin/src/app/messages.generated.ts`         |
| `languages.json`           | `backend/internal/i18n/languages.go`, `frontend/projects/kit/src/languages.generated.ts` |

`development/dev ui-check` (and CI) fails when a generated file differs from what the script would
write, and the script itself refuses to write when a language lacks a key, has one English lacks,
changes an entry's placeholders or plural forms, or lacks an email. `development/dev check` further
checks that every sign-in key is used by a page or the server, and that no entry holds markup.

## Entries

A JSON file is one flat object of `"key": entry`. The key's first part names the screen or area
(`login.heading`, `security.revoke_q`); keep the English order when translating, it keeps a diff
readable side by side.

- **Text.** `"consent.heading": "Allow {app}?"`. Plain text, no HTML: the code escapes it.
- **Placeholders** are `{name}`, filled by the code. A translation has exactly the English entry's
  placeholders, in any order and any number of times: `"{app} erlauben?"`. Numbers are written the
  language's way by the code.
- **Counted entries** carry one text per CLDR plural category the language uses for whole numbers,
  always including `other`, and `{n}` is the count:

  ```json
  "msg.throttled": {
    "one": "Too many attempts. Try again in {n} second.",
    "other": "Too many attempts. Try again in {n} seconds."
  }
  ```

  English and German use `one` and `other`; French `one` and `other` too (`many` only applies to
  millions and falls back to `other`); Polish `one`, `few`, `many` and `other` (fractions). The categories a
  language needs are listed at <https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html>;
  the check names any missing or extra one.
- **Emails** are Go templates: keep every `{{…}}` action as it is (`{{.Name}}`, `{{date .At}}`,
  `{{if …}}…{{end}}`) and translate the text around it. Both `subject` and `body` are required; the
  check fails when a translation uses other fields than the English one.

## German

German addresses the reader with *Sie*, never *du*. The terms are fixed, so that the pages, the apps
and the emails say the same thing:

| English              | German                         |
|----------------------|--------------------------------|
| sign in / sign out   | anmelden / abmelden (die Anmeldung, die Abmeldung) |
| passkey              | Passkey                        |
| authenticator app    | Authenticator-App              |
| recovery code        | Wiederherstellungscode         |
| two-step sign-in     | Anmeldung in zwei Schritten    |
| Remember me (the box)| Angemeldet bleiben             |
| a remembered browser | gemerkter Browser              |
| code (by email)      | Code                           |
| account, password    | Konto, Passwort                |
| email                | E-Mail                         |
| confirm, verify      | bestätigen                     |
| request (to join)    | Beitritt anfragen / beantragen |

## Adding a language

French, for example:

1. Copy `en/` to `fr/` and translate every file (`mail/*.txt` too). Counted entries get the
   categories French uses (`one`, `other`).
2. Add `{ "tag": "fr", "name": "Français" }` to `languages.json` (the name is the language's own;
   the position is its place in the language menus).
3. `cd frontend && npm run i18n`, then commit `i18n/fr/`, `languages.json` and the generated files
   it lists.

Nothing else changes: the server offers `fr` (the language menus, `ui_locales`, `Accept-Language`,
`IDP_DEFAULT_LANGUAGE=fr`) and both apps compile its catalogs in. A right-to-left language also
needs `Dir` in `backend/internal/i18n/i18n.go` and `useLanguage` in the kit to say `rtl`.
