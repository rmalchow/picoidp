## Context

Three changes made PicoIDP bilingual, each in the format that suited its runtime:

- `i18n-sign-in` gave the Go server **catalogs** (a catalog maps a key to the text in one language) as flat JSON
  embedded with `//go:embed catalogs/*.json`, read by `i18n.T`/`i18n.N` and the templates' `t`/`tn`; **mails** as one
  Go `text/template` file per mail and language; and a **catalog check** (`catalog_check_test.go`) that every
  language has the English keys, placeholders and plural forms, that every key is used, and that no entry holds markup.
- `i18n-profile` gave the apps a runtime in the kit (`frontend/projects/kit/src/i18n.ts`: `translator()`, the
  `language` signal) and catalogs as TypeScript object literals, German typed `Translation<typeof en>` so that a
  missing or extra key fails `tsc`. The kit has its own catalog (`kit/src/messages.ts`) for the top bar, menus,
  pager and API errors; My profile has one in `profile/src/app/i18n.ts`.
- `i18n-admin` split the admin app's 754 entries into six part files under `admin/src/app/messages/`.

Both runtimes already agree on the notation, which is what makes one source possible without touching them:

| | Go (`backend/internal/i18n`) | kit (`translator`) |
|---|---|---|
| placeholder | `{name}`, filled by `fill()` | `{name}`, filled by `fill()` |
| counted entry | `{"one": "…", "other": "…"}`, category by `golang.org/x/text/feature/plural` | the same object, category by `Intl.PluralRules` |
| missing category | the language's `other` | `other` |

The goal is the owner's: one set of translation files at `./i18n/<language>/`, from which every language file the
code uses is generated; a new language is one directory plus registering it.

## Goals / Non-Goals

Goals: one source per language; every generated file committed so `go build` needs no Node; the same strings as
before (except the German fixes); a translator-friendly format; checks that a translator cannot break a page with, and
that nobody edits a generated file by hand.

Non-goals: a translation platform (Weblate etc.), right-to-left support (still `Dir` returns `ltr`), new languages,
changing the runtimes.

## Decisions

### 1. `i18n/<language>/<area>`, one directory per language

```
i18n/
  README.md
  languages.json            [{ "tag": "en", "name": "English" }, { "tag": "de", "name": "Deutsch" }]
  en/
    signin.json             168 entries: the sign-in pages and the server's messages (was backend/internal/i18n/catalogs/en.json)
    kit.json                 74 entries: the apps' shared words (was kit/src/messages.ts)
    profile.json            134 entries: My profile (was profile/src/app/i18n.ts)
    admin.json              754 entries: the admin app (was admin/src/app/messages/*.ts)
    mail/code.txt …         10 mails (was backend/internal/mail/templates/en/)
  de/                       the same files
```

A translator works on one language at a time, so the language is the top level: French is `cp -r i18n/en i18n/fr`
and translating what is inside.

Rejected:

- **By area, then language** (`i18n/admin/de.json`, `i18n/mail/de/code.txt`). Closer to the code's layout, but
  adding a language touches five directories, and handing "the German files" to a translator is a list instead of a
  folder.
- **One file per language** holding every area. The areas are separate on purpose: the sign-in pages and the admin
  app both have `common.cancel`, and the Go check "every key is used by a template or code" only makes sense for
  the server's own keys. Prefixing every key with its area (`admin.common.cancel`) would make 1100 keys longer for no
  reader's gain.
- **The kit's words inside `profile.json` and `admin.json`.** The kit is one module compiled into both apps; its
  words are one catalog, so it gets `kit.json` (the brief named three app areas; the kit's catalog was the fourth
  place nobody had counted).

### 2. Flat JSON, the format the server already used

Each JSON file is one flat object of `"key": entry`, an entry being a string or an object of plural forms. This is the
format of the server's catalogs since `i18n-sign-in` Decision 1, and the TypeScript catalogs were already the same
data written as object literals, so the move is lossless:

```json
"security.revoke_q": "{name} widerrufen?",
"mfa.codes_left": { "one": "{n} übrig", "other": "{n} übrig" },
```

Keys keep their dotted prefixes (`approvals.asks_join`, `scope.no_acl`), which group them for the reader the way the
admin app's six part files did; the file keeps the English order, so English and German can be read side by side and a
diff stays local.

Rejected:

- **One level of grouping** (`{ "approvals": { "asks_join": "…" } }`). A plural entry is also an object, so a reader
  (and the generator) would have to know that `{ "one", "other" }` is an entry and `{ "asks_join", … }` a group, and
  a key named `one` would be ambiguous. Flat JSON with plural objects is what translation tools call "key-value JSON"
  with i18next-style plurals; nested JSON is not better supported. The prefix already is the group.
- **The admin app's per-part files kept as `admin/common.json`, `admin/rules.json` …** Six files per language for
  one catalog, and a key moved between parts would silently override (the reason `i18n-admin` needed prefixes in the
  first place). The prefixes stay; the files merge. What is lost are the comments naming the component a group
  belongs to (`// grant-row.ts`): JSON has none, and `grep` on the key finds the component.
- **ICU MessageFormat** (`{n, plural, one {# left} other {# left}}`). One syntax for plurals and placeholders inside
  the text, but both runtimes would need a parser (the kit has no dependency for this; Go's `x/text/message` catalog
  is a different API), and the plural object we have already is what translators of Go and i18next projects know.
- **gettext PO.** Needs a parser on both sides and a key scheme change (msgid = English text).
- **YAML.** Friendlier to write by hand, but a parser in Node and Go for no gain the JSON does not have.

### 3. Placeholders and plurals: one notation, the runtimes unchanged

- **Placeholders** are `{name}` (letters and `_`). A translation SHALL use exactly the English entry's placeholders,
  each any number of times, in any order: `"consent.heading": "Allow {app}?"` → `"{app} erlauben?"`.
- **Counted entries** carry one text per CLDR plural category the language uses for whole numbers, **plus `other`
  always**. The set is found the same way in both checks: ask the plural rules for every n from 0 to 1000. For English,
  German and French that is `one`, `other`; for Polish `one`, `few`, `many`, which is why `other` is added: Polish uses
  `other` only for fractions, but both runtimes fall back to `other`, and before this change the Go check would have
  refused a Polish catalog that had it while the kit needs it (`Entry` requires `other`). The Go check's `forms()`
  now adds `other` too; for `en` and `de` nothing changes.

One exception is written into the generator, because the code means it: `admin`'s `attr.saved` is filled by
`attr-form.ts` with both `what` (the object's name lower-cased) and `title` (as written), so English says
"Saved {what}." ("Saved user.") and German "{title} gespeichert." ("Benutzer gespeichert.", nouns capitalised). The
generator's `SPELLINGS` table maps `{title}` to `{what}` for that key before comparing. The alternative, lower-casing
per language in code or an English text change, would have changed behaviour; the first run of the generator's new
placeholder check found this entry, which was the only one.

### 4. The generator: `frontend/scripts/i18n.mjs`

A Node script with no dependency, beside `fonts.mjs`, which already generates committed backend files
(`backend/internal/web/static/fonts`) in the same way:

```
cd frontend && npm run i18n            # check i18n/, write what changed, remove what no source makes any more
node scripts/i18n.mjs --check          # check i18n/, fail if any generated file differs or is stale
```

What it writes:

| Source | Generated | Shape |
|---|---|---|
| `<tag>/signin.json` | `backend/internal/i18n/catalogs/<tag>.json` | the same JSON, a first key `"//"` holding the "generated" note, which `i18n.go` drops on load |
| `<tag>/mail/*.txt` | `backend/internal/mail/templates/<tag>/*.txt` | the same file, a first line `{{/* Generated … */}}` (outside `subject` and `body`, so never sent) |
| `languages.json` | `backend/internal/i18n/languages.go` | `var Offered = []string{"en", "de"}`, `var Endonyms = map[string]string{…}`, Go's `// Code generated … DO NOT EDIT.` header |
| `languages.json` | `frontend/projects/kit/src/languages.generated.ts` | `export const LANGUAGES = [{ tag: "en", name: "English" }, …] as const;` |
| `<tag>/kit.json` | `frontend/projects/kit/src/messages.generated.ts` | see below |
| `<tag>/profile.json` | `frontend/projects/profile/src/app/messages.generated.ts` | see below |
| `<tag>/admin.json` | `frontend/projects/admin/src/app/messages.generated.ts` | see below |

An app catalog, for example the profile's:

```ts
// Generated by frontend/scripts/i18n.mjs from i18n/: edit there, then run npm run i18n in frontend/.
// Source: i18n/<language>/profile.json.
import type { Catalogs, Translation } from '@idp/kit';

export const en = {
  "nav.sections": "Sections",
  "mfa.codes_left": { one: "{n} left", other: "{n} left" },
  …
};

export const de: Translation<typeof en> = { … };

/** Every offered language's catalog. */
export const catalogs: Catalogs<typeof en> = { en, de };
```

`profile/src/app/i18n.ts` keeps its pipe and becomes `export const t = translator(catalogs)` with
`Key = keyof typeof en`, so templates are still checked against the English keys under `strictTemplates`, German is
still typed against English, and `Catalogs<T>` (keyed by the generated `LANGUAGES`) fails `tsc` if a language were
listed without a catalog. A language added to `languages.json` appears in `catalogs` without anyone editing `i18n.ts`.

Rejected:

- **A Go generator (`go generate` in `backend/`).** It would have to write TypeScript into `frontend/` and decode JSON
  keeping its order (Go maps do not), and the freshness check would still have to run where both trees are present.
  Node keeps object order, writes TypeScript naturally, and `fonts.mjs` set the precedent.
- **Reading `i18n/` directly.** Go's `embed` cannot reach outside the module (`backend/`), and moving `go.mod` to
  the root for this would move the whole backend's import paths. In TypeScript, importing JSON (`resolveJsonModule`)
  would need the apps' compilation to reach outside `frontend/`, and German could not be typed against English
  without a wrapper file per catalog anyway.
- **Generating at build time, uncommitted.** Then `go build` and the release image's Go stage would need Node.
  Committed output keeps "a binary built without Node is complete" (as with the fonts).
- **Copying the mails as they are, without a header.** The header is the only sign in the backend tree that these
  files are not to be edited; a `{{/* */}}` comment outside the `define`s renders nowhere.

### 5. Checks

The generator refuses to write (exit 1, every finding named with its file and key) when:

- `languages.json` does not start with `en`, or a listed language has no directory, or a directory is not listed (so
  a half-made `i18n/fr/` fails rather than going live unnoticed);
- a language lacks one of the area files, lacks a key of the English file or has one English lacks;
- an entry is neither a string nor an object of CLDR categories with `other`, is plural in one language only, or has
  other plural categories than its language uses (Decision 3);
- an entry's placeholders differ from English's;
- a language's mails differ from English's in names, or a mail uses other template fields (`{{.Name}}`, `{{date .At}}`'s
  `.At`) than the English mail.

`--check` additionally fails when a generated file differs from what it would write, or a generated catalog or mail
exists that no source makes (a removed language). It is the first line of `frontend/scripts/check.sh`, before
`npm ci`, since it needs no package; on the dev stack it runs in `development/dev ui-check` and in CI's
`frontend:check`. It takes well under a second.

The existing checks stay where they are: `backend/scripts/check.sh` (`development/dev check`) runs the Go catalog check
on the generated catalogs, which is the only one that knows which keys the templates and `keys.go` use and refuses
markup; the apps' `ng build` still type-checks keys. The freshness check is not duplicated into `backend/scripts/check.sh`:
the backend CI image has no Node, and the frontend job already sees both trees.

Rejected: **a pre-commit hook** regenerating on commit. Hooks are per clone and skipped silently; CI is not.

### 6. Languages registered once: `i18n/languages.json`

```json
[
  { "tag": "en", "name": "English" },
  { "tag": "de", "name": "Deutsch" }
]
```

The order is the language menus' order (pages and apps) and the order of `ui_locales_supported` in discovery; `name`
is the language's own name, shown in its menus. Before, the same list was written twice, `Offered`/`Endonyms` in
`i18n.go` and `LANGUAGES` in the kit, with a comment asking to keep them in step.

Rejected: **the directories as the list**, with each language's own name as a key in `signin.json`. Order would be
alphabetical or need another file anyway, and a directory created to start a translation would be offered at once.

### 7. German wording fixed in the move

Owner-requested, found by the `i18n-admin` agent; terms follow the sign-in catalog (`i18n-sign-in` Decision 15).

| Where | Before | After |
|---|---|---|
| admin Overview, scope sentence of a folder with read and write | Sie können nicht Objekte erstellen, löschen oder verschieben, Gruppenmitglieder verwalten, Anmeldedaten zurücksetzen oder Zugriff gewähren. | Sie können keine Objekte erstellen, löschen oder verschieben, keine Gruppenmitglieder verwalten, keine Anmeldedaten zurücksetzen oder keinen Zugriff gewähren. |
| admin Approvals, a join request | *alice* bittet um Beitritt zu *wiki-editors* | *alice* beantragt den Beitritt zu *wiki-editors* |
| admin Approvals, an extension request | *alice* bittet um Verlängerung in *wiki-editors* | *alice* beantragt die Verlängerung der Mitgliedschaft in *wiki-editors* |
| My profile, Security, a remembered browser's row | **Angemeldet bleiben** · Dieser Browser · bis … | **Gemerkter Browser** · Dieser Browser · bis … |
| My profile, Security, heading of the sign-in methods | So melden Sie sich an | Wie Sie sich anmelden |

- The scope sentence is composed (`rules.ts` `scopeSentence`): "Sie können nicht {no}" put the negation before a
  list whose items start with nouns, which German negates with *kein*. The negation moved into each German item
  (`scope.no_objects`: "keine Objekte {verbs}") and the sentence became "Sie können {no}."; English is unchanged
  ("You cannot {no}.").
- "bittet um Beitritt zu" lacked the article and read like a petition; *beantragen* matches My profile's "Beitritt
  anfragen" and the mail's "möchte der Gruppe beitreten" without repeating either.
- "Angemeldet bleiben" is the **checkbox** on the sign-in page ("Remember me"); as the label of a browser row it read
  as an instruction. The mail `remember-ended.txt` already says a browser "hat sich Ihr Konto gemerkt", hence
  "Gemerkter Browser".
- "So melden Sie sich an" reads as instructions ("this is how you sign in"), not as the heading of a list of
  methods.

The admin spec `i18n.spec.ts` asserts the new scope sentence. No sign-in page or mail text changed, so the backend's
golden pages are untouched.

### 8. Verification: the same strings

A throwaway script read every catalog before the change (evaluating the TypeScript object literals, parsing the JSON,
reading the mails) and after it (the generated files, the mails without their header line), and compared the key →
text maps per area and language, including key order. The only differences are the ten German entries of Decision 7.

## Risks / Trade-offs

- **Generated files in review.** A text change shows twice in a diff (source and generated). Accepted: the generated
  side is mechanical, and the alternative needs Node for every Go build.
- **A hand edit of a generated file passes `development/dev check`** (backend only) and is caught by `ui-check`/CI.
  Accepted (Decision 5).
- **Plural sets from 0 … 1000** miss categories used only for large numbers (French `many` for millions). Both
  runtimes then use `other`, which is what French writes for those anyway.
