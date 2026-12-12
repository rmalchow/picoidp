## Context

Since `i18n-source`, the texts live in `i18n/<tag>/` and the generator `frontend/scripts/i18n.mjs` checks
and writes them out:

```
i18n/ja/signin.json   ──►  backend/internal/i18n/catalogs/ja.json            (Go: pages, server messages)
i18n/ja/mail/*.txt    ──►  backend/internal/mail/templates/ja/*.txt         (Go: mails)
i18n/ja/kit.json      ──►  frontend/projects/kit/src/messages.generated.ts   (both apps)
i18n/ja/profile.json  ──►  frontend/projects/profile/src/app/messages.generated.ts
i18n/ja/admin.json    ──►  frontend/projects/admin/src/app/messages.generated.ts
i18n/languages.json   ──►  backend/internal/i18n/languages.go (Offered, Endonyms)
                           frontend/projects/kit/src/languages.generated.ts (LANGUAGES)
```

Everything that offers a language reads `Offered` / `LANGUAGES`: the sign-in pages' language menu, the
apps' language menu, `Accept-Language` and `ui_locales` matching, `IDP_DEFAULT_LANGUAGE` validation, and
`ui_locales_supported` in `/.well-known/openid-configuration`. So registering a language in
`languages.json` turns it on everywhere at once; nothing else lists languages.

This change adds five: `es`, `fr`, `ja`, `ko`, `zh-Hans`. The roadmap's sixth, Arabic, is deferred (last
section).

## Decisions

### 1. Menu order: English, then Latin-script names alphabetically, then the others by tag

`i18n/languages.json` is both the menu order and `Offered`. The result:

| Position | Tag       | Shown as  | Why here                                                    |
|----------|-----------|-----------|-------------------------------------------------------------|
| 1        | `en`      | English   | the source; the generator requires it first                  |
| 2        | `de`      | Deutsch   | Latin script, alphabetical by the name the reader sees       |
| 3        | `es`      | Español   | 〃                                                           |
| 4        | `fr`      | Français  | 〃                                                           |
| 5        | `ja`      | 日本語    | non-Latin scripts after Latin, ordered by tag                |
| 6        | `ko`      | 한국어    | 〃                                                           |
| 7        | `zh-Hans` | 简体中文  | 〃                                                           |

A reader scans a language menu for **their own language's name**, written in their own script. Among
Latin-script names, alphabetical order by that name (the *endonym*) is what anyone can scan. Across
scripts there is no shared alphabetical order (is 日本語 before or after 한국어?), so those are grouped after
the Latin ones and ordered by their tag, which is stable and arbitrary in the same way for everybody.

Rejected:

- **By number of speakers** (English, Chinese, Spanish, French, Japanese, German, Korean): it reads as a
  ranking, the numbers are disputed, and nobody scanning for "Deutsch" expects it in sixth place.
- **By tag throughout** (de, en, es, …): English must stay first (the generator's rule, and the
  fallback), and after that tag order equals the chosen one for the Latin names anyway.
- **Alphabetical by English name** (Chinese, French, German, …): the menu shows endonyms, so this order
  would look random to every reader.

German keeps its place right after English, so nobody's muscle memory breaks.

### 2. Plural categories: per language, whole numbers 0 to 1,000

A *counted entry* is a catalog value with one text per CLDR plural category, picked by the count. English:

```json
"msg.throttled": { "one": "… in {n} second.", "other": "… in {n} seconds." }
```

The *CLDR plural categories* are the six names Unicode's CLDR uses for grammatical number (`zero`, `one`,
`two`, `few`, `many`, `other`); each language uses a subset. The generator (and Go's catalog check,
`catalog_check_test.go`) already required **exactly the categories the language uses**, not English's:
it asks `Intl.PluralRules(tag).select(n)` (Go: `plural.Cardinal.MatchPlural`) for every n from 0 to
1,000 and adds `other`. For the new languages:

| Count | en    | de    | fr        | es        | ja    | ko    | zh-Hans |
|-------|-------|-------|-----------|-----------|-------|-------|---------|
| 0     | other | other | **one**   | other     | other | other | other   |
| 1     | one   | one   | one       | one       | other | other | other   |
| 2     | other | other | other     | other     | other | other | other   |
| 3, 11, 100 | other | other | other | other | other | other | other   |
| Required forms | one, other | one, other | one, other | one, other | other | other | other |

So the Japanese entry is `{ "other": "試行回数が多すぎます。{n} 秒後に…" }`, and French says
"0 seconde" (singular) where Spanish says "0 segundos". Go and the apps agree on every cell above
(`TestCategory` in `backend/internal/i18n/i18n_test.go` pins the Go side; the apps use the same
`Intl.PluralRules`).

**Rejected: `Intl.PluralRules(tag).resolvedOptions().pluralCategories`** (the list of every category the
language has). For French and Spanish it says `one, many, other`. Recent CLDR versions added `many` for these for
exactly one case: a million and more in compact or exponent notation ("1 million *de* secondes"). Requiring
it would force every French and Spanish counted entry to carry a third text that the Go side never selects
(golang.org/x/text v0.44 returns `other` for 1,000,000 in French) and that the apps select only for
millions of seconds or members. The 0–1,000 probe asks only for what can actually be shown; a category
beyond it falls back to `other`, which both sides already do. The spec now says so.

### 3. Traditional Chinese does not match Simplified Chinese

The language of a page comes from, in order, the browser's pick, the application's `ui_locales`,
`Accept-Language` and `IDP_DEFAULT_LANGUAGE`; for each source golang.org/x/text's *matcher* compares the
requested tags with the offered ones and answers with the best one and a **confidence**: `Exact`, `High`,
`Low` or `No`. `i18n.Match` used to accept everything but `No`. Probing the matcher with the seven offered
languages:

| Requested        | Matcher's answer | Confidence | Before | Now             |
|------------------|------------------|------------|--------|-----------------|
| `zh`             | zh-Hans          | Exact      | zh-Hans | zh-Hans        |
| `zh-CN`          | zh-Hans          | Exact      | zh-Hans | zh-Hans        |
| `zh-SG`          | zh-Hans          | High       | zh-Hans | zh-Hans        |
| `zh-TW`          | zh-Hans          | **Low**    | zh-Hans | no match       |
| `zh-HK`, `zh-MO` | zh-Hans          | **Low**    | zh-Hans | no match       |
| `zh-Hant`        | zh-Hans          | **Low**    | zh-Hans | no match       |
| `zh-TW, de;q=0.5`| de               | Exact      | de     | de              |
| `fr-CA`          | fr               | High       | fr     | fr              |
| `es-MX`, `es-419`| es               | High       | es     | es              |
| `gsw` (Swiss German) | de           | High       | de     | de              |
| `oc`, `br` (Occitan, Breton) | fr   | High       | fr     | fr              |
| `eu`, `gl` (Basque, Galician) | es  | High       | es     | es              |
| `pt`, `pt-BR`    | en               | No         | none   | none            |

Taiwan, Hong Kong and Macau write Traditional Chinese (`zh-Hant`). A reader there can usually make out
Simplified characters, but many find a Simplified page foreign or worse, and would rather have the
English they set as their second preference. So **`Low` is refused like `No`**: `c <= language.Low` in
`Match`. The matcher returns `Low` only across scripts in all the probes above; within a script it says
`High` or `Exact`, so nothing else changes. A browser sending `zh-TW, en;q=0.5` gets English, one sending
only `zh-TW` gets `IDP_DEFAULT_LANGUAGE`.

Kept: the matcher's `High` fallbacks to a neighbouring language (Swiss German → German, Breton → French,
Galician → Spanish). Those are the matcher's deliberate, CLDR-sourced "this reader also reads" data, and
German already relied on it.

Rejected:

- **Mapping `zh-TW` etc. by hand** (a list of regions): the script, not the region, is what matters, and
  the matcher already knows which regions write which script.
- **Offering `zh-Hant` too**: a separate translation and review; the roadmap lists it as an open question
  for the owner, not part of this change.

### 4. Digits and codes stay Western

Codes (`ab2c-d3ef` mail codes, six-digit TOTP codes), counts and times are inserted by the code. Go writes
counts with `strconv.Itoa` and times with `time.Format`, both Western digits whatever the language. The
apps format numbers with `Intl.NumberFormat(lang)`, and for `ja`, `ko`, `zh-Hans`, `fr` and `es` the
default numbering system is `latn` (Western digits); French groups thousands with a narrow no-break space
(`1 234`), which is correct French. Nothing changes; a mail scenario pins that a Japanese, Korean or
Chinese code mail keeps the code as is.

### 5. Fonts: the system's, no embedding

The font stack (`--font-sans` in `backend/internal/web/static/fonts/fonts.css`) is
`var(--font,'Roboto Condensed'), 'Noto Sans Hebrew', system-ui, sans-serif`. The embedded Latin fonts lack
Han, Kana and Hangul glyphs, so the browser takes those from `system-ui`/`sans-serif`, per character. The
root element's `lang` (`ja`, `ko`, `zh-Hans`) makes it choose the right regional glyph forms (the same
code point draws differently in Japanese and Chinese). `drop-cjk-fonts` removed the embedded Noto Sans
SC/TC on purpose (8.7 MB of a 21 MB image); this change adds no font. The screenshots taken for this
change (headless Chromium, 390 px and desktop) show no clipped glyphs at the existing line heights.

Two layout fixes came out of the screenshots:

- **Korean breaks lines at spaces.** Korean separates words with spaces, but browsers by default also
  break between any two Hangul syllables, so the code page's error split "10분" (ten minutes) into "10"
  and "분" at the line end. `:lang(ko) { word-break: keep-all; }` in `idp.css` and the kit's
  `_base.scss` keeps a Korean word whole. Chinese and Japanese have no spaces and keep the default,
  which may break between any two characters, as those languages expect.
- **The "This browser" pill no longer wraps.** In My profile's security page the `.tag` pill ("Ce
  navigateur", "此浏览器") wrapped inside itself at 390 px; `white-space: nowrap` keeps it one piece, as
  the kit's `.pill` already was.

### 6. Terms and register: a glossary per language

Every language uses the formal register (French *vous*, Spanish *usted*, Korean 합니다체 for sentences
and nouns for buttons, Japanese です・ます, Chinese 您). The terms are fixed in a glossary table in
`i18n/README.md`, one column per language, built from the established English and German terms: sign in,
sign out, second factor, passkey, recovery code, remembered browser, folder, group, application/client,
approval, audit log, and so on. Protocol terms an administrator copies from a specification stay in Latin
script in every language: client ID, redirect URI, scope, claim, PKCE, OIDC, TOTP.

### 7. Machine-made, then reviewed

The five translations were made by an AI model, one language at a time, from the English source with the
German translation as a reference and the glossary as a constraint, and checked by the generator
(keys, placeholders, plural forms, mail fields). They have **not been read by a native speaker**.
`i18n/README.md` has a status table per language (`machine-made, unreviewed`); a reviewer changes their
language's row when done. The roadmap said each language would be enabled only once reviewed; the owner
chose to ship them enabled and reviewed afterwards.

### 8. `pt` replaces `fr` as the unoffered example

Specs and tests needed "a language PicoIDP does not offer", and used French. Portuguese now plays that
role (`IDP_DEFAULT_LANGUAGE=pt` refused, `ui_locales=pt` ignored, `Accept-Language: pt, de;q=0.5` gives
German). The matcher answers `No` for `pt` and `pt-BR` against the seven offered languages, so the swap
keeps each test's meaning.

## Deferred: Arabic

Arabic (`ar`, Modern Standard Arabic) was part of roadmap item D3 and is left for its own change. It will
need, beyond the catalogs and mails:

- **Right to left.** `Dir` in `backend/internal/i18n/i18n.go` and `useLanguage` in
  `frontend/projects/kit/src/i18n.ts` returning `rtl` for `ar`, so the sign-in pages' and both apps' root
  elements carry `dir="rtl"`.
- **A logical-CSS audit of the apps.** The sign-in stylesheet already lays out the inline direction with
  logical properties only (and a check enforces it); the kit, My profile and the admin app still use
  physical ones in places (`margin-left`, `padding-left`, `text-align: right` in
  `frontend/projects/kit/src/styles/_lists.scss` and `frontend/projects/admin/src/styles.scss`, for
  example). Directional icons (chevrons, back arrows) must mirror; `<bdi>` around addresses and names.
- **Western digits for codes.** Arabic's default numbering in `Intl` is Arabic-Indic (`٠١٢٣`) in some
  locales; codes, TOTP digits, times and counts must render with the locale `ar-u-nu-latn`, and code
  inputs must accept Western digits.
- **Six plural categories.** Arabic uses `zero`, `one`, `two`, `few`, `many` and `other` for whole numbers;
  the generator and the catalog check already require exactly those (the probe in decision 2), so every
  counted entry needs six texts.
- **Fonts.** Arabic script from the system fonts, like CJK; check line height and diacritics.

## Risks / Trade-offs

- **Unreviewed security texts.** A wrong word in "Only allow this if you started it yourself" (device
  sign-in) or in a recovery-code warning could mislead. Mitigation: the review status table, and those
  keys listed first for reviewers.
- **Every new English key now needs seven translations.** The generator refuses to write until all are
  there, so a contributor who adds an English key must also add it to every language (a translation, or
  the English text marked in the README for the reviewers). This is the price of the parity check, which caught nothing silently missing so far.
- **Text length.** French and Spanish run 15–30 % longer than English; the admin app's chips and buttons
  were checked at 390 px.
