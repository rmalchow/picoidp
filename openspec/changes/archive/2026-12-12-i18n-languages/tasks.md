## 1. Translations

- [x] 1.1 Glossary and register per language in `i18n/README.md`; status table (machine-made, unreviewed)
- [x] 1.2 `i18n/{fr,es,ja,ko,zh-Hans}/`: signin, kit, profile, admin, every mail with subject
- [x] 1.3 Register the five in `i18n/languages.json` (English, Deutsch, Español, Français, 日本語, 한국어, 简体中文) and generate

## 2. Server

- [x] 2.1 `i18n.Match` refuses confidence Low (Traditional Chinese never matches `zh-Hans`)
- [x] 2.2 Tests: matching (zh, zh-CN, zh-SG, zh-TW, zh-HK, zh-Hant, fr-CA, es-MX, pt), plural categories for 0, 1, 2, 3, 11, 100, a throttle text and a code mail per new language
- [x] 2.3 Unoffered-language examples `fr` → `pt` in config, mail, oidc and web tests

## 3. Apps

- [x] 3.1 My profile's language menu spec lists the seven languages; plural and digit cases in fr, es, ja
- [x] 3.2 Korean keeps words whole (`word-break: keep-all`); the "This browser" pill does not wrap

## 4. Docs and checks

- [x] 4.1 `docs/users/signing-in.md`, README, CHANGELOG, roadmap `changes.html` (D3 partly done, Arabic pending)
- [x] 4.2 Screenshots of the sign-in, code and one app page in ja, ko, zh-Hans at 390 px and desktop
- [x] 4.3 `development/dev test`, `check`, `ui-check`
