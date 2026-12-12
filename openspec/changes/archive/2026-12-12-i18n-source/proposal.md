## Why

PicoIDP speaks English and German, but its words live in four places and three formats, each chosen by the change
that needed it (`i18n-sign-in`, `i18n-profile`, `i18n-admin`):

| Surface | Where the words were | Format |
|---|---|---|
| sign-in pages, server messages | `backend/internal/i18n/catalogs/{en,de}.json` | flat JSON, `{name}`, plural objects |
| emails | `backend/internal/mail/templates/{en,de}/*.txt` | Go `text/template`, 10 per language |
| the apps' shared words (top bar, menus, pager, API errors) | `frontend/projects/kit/src/messages.ts` | TypeScript object literals, English and German in one file |
| My profile | `frontend/projects/profile/src/app/i18n.ts` | the same, one file |
| the admin app | `frontend/projects/admin/src/app/messages/{common,rules,shell,objects,access,settings}.ts` | the same, six files |

A **catalog** is the map from a key to a text in one language, e.g. `"consent.heading": "Allow {app}?"` in English and
`"{app} erlauben?"` in German. To add French today, a translator would edit two JSON files, ten templates and eight
TypeScript files, and register the language in two places (`Offered`/`Endonyms` in Go, `LANGUAGES` in the kit). The
owner asked for one set of translation files from which everything the code reads is made, so that a language is one
directory.

## What Changes

- **`i18n/` at the repository root** becomes the only place a text is written: per language `signin.json`, `kit.json`,
  `profile.json`, `admin.json` and `mail/*.txt`, plus `i18n/languages.json` listing the offered languages (tag and
  own name, in menu order). `i18n/README.md` explains the files, the plural and placeholder syntax, the German *Sie*
  convention and its fixed terms, and how to add a language.
- **A generator**, `frontend/scripts/i18n.mjs` (Node, no dependency; `npm run i18n` in `frontend/`), checks the source
  and writes the files the code reads, all committed and marked as generated: the backend's catalogs, mail templates and
  `languages.go` (`Offered`, `Endonyms`), the kit's `languages.generated.ts` (`LANGUAGES`) and one `messages.generated.ts`
  per app catalog (kit, profile, admin). The hand-written `messages/*.ts`, the catalog objects in `i18n.ts`/`messages.ts`
  and the hard-coded language lists go.
- **Checks**: the generator refuses a source whose languages differ from English in keys, plural shape, plural
  categories, placeholders or emails; `frontend/scripts/check.sh` (`development/dev ui-check`, CI's `frontend:check`)
  fails when a generated file is stale or hand-edited. The Go catalog check stays (unused keys, markup, subject/body),
  and German is still typed against English in TypeScript.
- **German wording**, fixed while moving: the Overview's "Sie können nicht Objekte erstellen …" becomes "Sie können
  keine Objekte erstellen …, keine Gruppenmitglieder verwalten …"; approvals' "bittet um Beitritt zu" becomes
  "beantragt den Beitritt zu"; My profile's remembered browser is labelled "Gemerkter Browser" instead of the sign-in
  box's "Angemeldet bleiben"; its heading "So melden Sie sich an" becomes "Wie Sie sich anmelden".

No other text changes: the generated catalogs and templates produce exactly the strings they replace.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: *Catalog check* now states that all texts come from one source per language, that the generated files
  must match it, and covers the apps' placeholders and the emails' fields.

## Impact

- New: `i18n/`, `frontend/scripts/i18n.mjs`, `npm run i18n`; generated `backend/internal/i18n/languages.go`,
  `frontend/projects/*/…/messages.generated.ts`, `frontend/projects/kit/src/languages.generated.ts`.
- Removed: `frontend/projects/admin/src/app/messages/`.
- Changed: `backend/internal/i18n/i18n.go` (languages moved out, the generator's note skipped),
  `catalog_check_test.go` (`other` always required), the three `i18n.ts`/`messages.ts` that now import their catalogs,
  `frontend/scripts/check.sh`, `docs/development.md`, `AGENTS.md`.
- No new dependency, no runtime change, no API or data change.
