## Why

PicoIDP speaks English and German. Everything else falls back to English: a French employee signing in to
the company wiki, a Japanese family member opening My profile, a Korean administrator reading the audit
log. The roadmap (item D3, `docs/proposals/roadmap/`) asks for French, Spanish, Simplified Chinese, Korean,
Japanese and Arabic. The owner has since narrowed this change to the five that write left to right;
**Arabic is deferred** to a later change, because it needs a right-to-left pass over both apps that is
larger than the translation itself (what it will need is recorded in design.md, so nothing is lost).

Since the `i18n-source` change, every text lives once in `i18n/<language>/` (for example
`i18n/de/signin.json` holds `"login.heading": "Anmelden"`), and `frontend/scripts/i18n.mjs` (the
*generator*) checks it and writes what the Go server and the two Angular apps compile in. So adding a
language is, by design, mostly adding a directory. This change is that, five times, plus the few places
where a new language exposed something the code had only ever met with English and German.

## What Changes

- **Five new languages, everywhere at once:** `fr` (Français), `es` (Español), `ja` (日本語), `ko` (한국어),
  `zh-Hans` (简体中文). Each gets the complete set: `signin.json` (the server-rendered sign-in pages),
  `kit.json` (words both apps share), `profile.json` (My profile), `admin.json` (the admin app) and the ten
  mails in `mail/*.txt`, subject lines included. All formal: French *vous*, Spanish *usted*, Korean
  합니다체, Japanese です・ます, Chinese 您.
- **Machine-made, unreviewed.** The translations were written by an AI model from the English source with
  the German one as a terminology reference, following a shared glossary (now in `i18n/README.md`). The
  README carries a status table per language; the owner is finding native reviewers.
- **Menu order:** English, Deutsch, Español, Français, 日本語, 한국어, 简体中文 (why: design.md).
- **Traditional Chinese is not Simplified Chinese.** A browser asking for `zh-TW` or `zh-HK` used to be
  irrelevant (no Chinese was offered); now golang.org/x/text would hand it `zh-Hans` with a "low
  confidence" match. Such a match is now refused, so the next preference or the default decides.
- **Unoffered-language examples move from `fr` to `pt`.** Specs and tests used French as "a language we
  don't offer" (`IDP_DEFAULT_LANGUAGE=fr` refused, `ui_locales=fr` ignored). Portuguese takes that role.
- `ui_locales_supported` in the discovery document lists the seven languages: it already reads the
  generated list, so no code changes there, only the scenario.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: Languages (the seven languages; plural fallback; protocol terms stay Latin), Default
  language (`pt` as the refused example), App languages (every language formal; the menu).
- `authentication`: Page language (a tag in another script does not match; zh and regional scenarios).
- `oidc`: Discovery (`ui_locales_supported`), Requested language (`pt`, `zh-TW` as unmatched hints).

## Impact

- `i18n/{fr,es,ja,ko,zh-Hans}/` (new), `i18n/languages.json`, `i18n/README.md`; the generated catalogs,
  mail templates and `messages.generated.ts` files.
- `backend/internal/i18n/i18n.go`: `Match` refuses confidence Low. Tests in `i18n`, `mail`, `config`,
  `oidc`, `web` (the `fr` → `pt` swap, new matching and plural cases).
- `frontend/projects/profile/src/app/i18n.spec.ts`: the language menu lists seven entries.
- No new dependency, setting, table or endpoint. No fonts: Chinese, Japanese and Korean glyphs come from
  the system's fonts, as decided in `drop-cjk-fonts`.
- The binary grows by the five catalogs and 50 mail templates (about 0.4 MB of JSON and text, before
  compression); the two app bundles by their five catalogs each.
