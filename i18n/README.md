# Translations

Every text PicoIDP shows a person lives here, one directory per language. English (`en/`) is the
source: a key exists because English has it, and every other language has exactly the same keys.

```
i18n/
  config.json           the paths and key rules the generator reads (the only app-specific file of it)
  allow.txt             literal text the templates may hold, and the files exempt from the scan
  languages.json        the offered language tags, in the order the codes offer them, English first
  en/
    server.json         the sign-in pages, and messages the server writes on them
    kit.json            the words both apps share: top bar, menus, pager, footer, API errors, field refusals
    app/profile.json    My profile (every key starts with "profile.")
    app/admin.json      the admin app (every key starts with "admin.")
    mail/*.txt          one email each: a "subject" and a "body" (Go text/template)
  de/ es/ fr/ ja/ ko/ zh-Hans/   the same files in each other language
```

The code never reads these files. `frontend/shared-ui/i18n/i18n.mjs` checks them and writes what the code
reads; those generated files are committed (so building the binary needs no Node) and say
"Generated … edit there" at the top. Never edit them by hand.

```
cd frontend && npm run i18n          # after any edit here: check, then regenerate
```

| Source                     | Generated                                                       |
|----------------------------|-----------------------------------------------------------------|
| `<tag>/server.json`        | `backend/internal/i18n/catalogs/<tag>.json`                     |
| `<tag>/mail/*.txt`         | `backend/internal/mail/templates/<tag>/*.txt`                   |
| `<tag>/kit.json`           | `frontend/projects/kit/src/messages.generated.ts`               |
| `<tag>/app/profile.json`   | `frontend/projects/profile/src/app/messages.generated.ts`       |
| `<tag>/app/admin.json`     | `frontend/projects/admin/src/app/messages.generated.ts`         |
| `languages.json`           | `backend/internal/i18n/languages.go`, `frontend/projects/kit/src/languages.generated.ts` (names computed, see below) |

The check (`node scripts/i18n.mjs --check`, also run by CI) fails when a generated file differs from what the
script would write, and the script refuses to write when a language lacks a key, has one English lacks,
changes an entry's placeholders or plural forms, or lacks an email. The checks beyond that:

- **C12, literal text.** Every Angular template (`.html` and inline `template:` in the TypeScript of kit,
  profile and admin) and every Go template (`backend/internal/web/templates`) is scanned for words a person
  reads that are not a catalogue key. A brand or an example code is allowed by name in `i18n/allow.txt`
  (`PicoIDP`, `GitHub`, the code-box alphabet); a whole file is exempt by a `file` line there, with the
  reason written above it (see D11).
- **C13, markup.** No catalogue entry holds HTML, in any language. Emphasis or a link is built in the template
  (`aroundLink`, below), never written into the text.
- **C14, area prefix.** Every key of `app/<area>.json` starts with `<area>.`, and server and kit keys start
  with a prefix listed for their file in `config.json`, so no key can be mistaken for another area's.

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

  The categories are those the language uses for whole numbers from 0 to 1,000 (the check asks
  `Intl.PluralRules` for each, Go asks golang.org/x/text the same): English, German, Spanish and French
  `one` and `other` (French counts 0 as `one`; its and Spanish's `many` is for millions only and falls
  back to `other`); Japanese, Korean and Chinese `other` alone; Polish `one`, `few`, `many` and `other`;
  Arabic all six. The list per language is at
  <https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html>; the check names
  any missing or extra one.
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
| user (the directory object) | Konto (the field stays Benutzername) |
| an administrator     | eine Person mit administrativen Berechtigungen (plural: Personen mit administrativen Berechtigungen); those who manage a group: die Personen, die die Gruppe verwalten |
| users who sign up    | wer sich registriert; registrierte Personen |
| the administration (the admin app, its area) | die Administration (only the function or area, never the people: menus, titles, "Die Administration wird geöffnet…") |

## Other languages

The texts in `es/`, `fr/`, `ja/`, `ko/` and `zh-Hans/` were machine-made (an AI model, from the English
source with the German one as a reference and the glossary below as a constraint, change
`i18n-languages`) and **have not been read by a native speaker yet**. A reviewer reads their language
side by side with English (same keys, same order), fixes what is wrong, and changes its row here.

| Language                  | Tag       | Status                       | Reviewer |
|---------------------------|-----------|------------------------------|----------|
| English                   | `en`      | source                       |          |
| Deutsch                   | `de`      | reviewed (native speaker)    | the owner |
| Español                   | `es`      | machine-made, unreviewed     |          |
| Français                  | `fr`      | machine-made, unreviewed     |          |
| 日本語                    | `ja`      | machine-made, unreviewed     |          |
| 한국어                    | `ko`      | machine-made, unreviewed     |          |
| 简体中文                  | `zh-Hans` | machine-made, unreviewed     |          |

Read first, because a wrong word there misleads in a security decision: `device_confirm.*` (signing in
on another device), `consent.*`, `logout.*`, `msg.*` and `api.*` (errors), `recovery.*` and the
`recovery`, `code` and `remember-ended` mails. Sentences that the admin app puts together from pieces
(`admin.audit.*`, `admin.scope.sentence`, `admin.access.holds*`, `admin.rules.*`, `admin.theme.partial`,
`admin.shell.reentry_needed`, `admin.shell.reentry_failed`) are the hardest to get right in Japanese, Korean and
Chinese, where the word order differs most. Two of them carry a placeholder that the code turns into a link:
`{link}` marks where the link goes (`aroundLink` in the kit splits the text there, so the link's own words
come from `admin.shell.reentry_link`, `admin.common.try_again`).

**Lists and link words are not joined by hand.** The kit's `listOf(items, 'and' | 'or' | 'unit')` joins with
`Intl.ListFormat`, so each language's own separator and last word ("A, B und C", "A、B、C") come from the
browser. A translation never assumes a comma. Language names in the menus come from `Intl.DisplayNames` in the
language itself, so a language's name is not typed in twice.

**Dates and numbers** keep `Intl.DateTimeFormat` and `Intl.NumberFormat` (in the kit and in Go's `date` and digit
helpers): the code writes them the language's way; no catalogue entry carries a date format.

**D10, the order of the profile's languages: OPEN.** The My profile language menu keeps the order the app already
had, and this pass does not change it. The question (whether the profile should list languages in the same order as
the sign-in pages, or by the reader's own script) is not decided, and no change is made until it is.

**D11, the licence page: English only.** `backend/internal/web/templates/attributions.html` lists the licences of
the software PicoIDP uses, with their copyright notices. Those notices are the licences' own words and a
translation would misstate the terms, so the page is exempt from C12 (`file` line in `allow.txt`) and is
English in every language. The reason is written in `allow.txt` as well. The decision is provisional: it stands
until a reviewer says a translated summary is wanted in addition to the English notices.

**Register.** Every language addresses the reader formally: French *vous*, Spanish *usted* (neutral, no
regionalisms), Japanese です・ます (buttons as short nouns), Korean 합니다체 for sentences (buttons as
nouns), Chinese 您. Protocol terms an administrator copies from a specification stay in Latin script in
every language: client ID, redirect URI, scope, claim, PKCE, OIDC, TOTP, ID token, access token,
refresh token, grant type.

**Terms.** Fixed per language, so that the pages, the apps and the emails say the same thing:

| English                     | Español                        | Français                      | 日本語                 | 한국어            | 简体中文         |
|-----------------------------|--------------------------------|-------------------------------|------------------------|-------------------|------------------|
| sign in / sign out          | iniciar / cerrar sesión        | se connecter / se déconnecter | サインイン / サインアウト | 로그인 / 로그아웃 | 登录 / 退出登录  |
| account, password           | cuenta, contraseña             | compte, mot de passe          | アカウント、パスワード | 계정, 비밀번호    | 账户、密码       |
| username                    | nombre de usuario              | nom d'utilisateur             | ユーザー名             | 사용자 이름       | 用户名           |
| email                       | correo electrónico             | e-mail                        | メール(アドレス)       | 이메일            | 电子邮件         |
| code (by email, from an app)| código                         | code                          | コード                 | 코드              | 验证码           |
| second factor               | segundo factor                 | second facteur                | 2 段階目の認証手段     | 2단계 인증 수단   | 第二重验证方式   |
| two-step sign-in            | inicio de sesión en dos pasos  | connexion en deux étapes      | 2 段階サインイン       | 2단계 로그인      | 两步登录         |
| passkey                     | llave de acceso                | clé d'accès                   | パスキー               | 패스키            | 通行密钥         |
| authenticator app           | aplicación de autenticación    | application d'authentification| 認証アプリ             | 인증 앱           | 身份验证器应用   |
| recovery code               | código de recuperación         | code de récupération          | リカバリーコード       | 복구 코드         | 恢复码           |
| Remember me (the box)       | Mantener la sesión iniciada    | Garder la session ouverte     | サインインしたままにする | 로그인 상태 유지 | 保持登录状态     |
| a remembered browser        | navegador recordado            | navigateur mémorisé           | 記憶されたブラウザー   | 기억된 브라우저   | 已记住的浏览器   |
| confirm / verify            | confirmar / verificar          | confirmer / vérifier          | 確認                   | 확인 / 인증       | 确认 / 验证      |
| folder, group, user         | carpeta, grupo, cuenta         | dossier, groupe, compte       | フォルダー、グループ、ユーザー | 폴더, 그룹, 사용자 | 文件夹、群组、用户 |
| application / client        | aplicación / cliente           | application / client          | アプリケーション / クライアント | 애플리케이션 / 클라이언트 | 应用 / 客户端 |
| request (to join)           | solicitar unirse, la solicitud | demander à rejoindre, la demande | 参加を申請, 申請    | 가입 요청         | 申请加入, 申请   |
| approval, approve           | aprobación, aprobar            | approbation, approuver        | 承認                   | 승인              | 审批, 批准       |
| consent: allow / deny       | permitir / denegar             | autoriser / refuser           | 許可 / 拒否            | 허용 / 거부       | 允许 / 拒绝      |
| audit log                   | registro de auditoría          | journal d'audit               | 監査ログ               | 감사 로그         | 审计日志         |
| the administration (app)    | administración                 | administration                | 管理画面 (menu: 管理)  | 관리              | 管理后台         |
| administrator               | la administración              | l'administration              | 管理者                 | 관리자            | 管理员           |
| My profile                  | Mi perfil                      | Mon profil                    | マイプロフィール       | 내 프로필         | 我的资料         |
| appearance (theming)        | apariencia                     | apparence                     | 外観 (a theme: テーマ) | 테마              | 外观             |

## Gender-neutral language

Every language addresses people without assuming a gender, wherever a natural wording exists.
Rephrasing comes first; typographic forms (gender star or colon, point médian, `-x`/`-e`) are not
used, because they read badly, are spoken badly by screen readers, and a rephrasing has always been
found so far. Should one ever be unavoidable, a doublet is the fallback ("connecté ou connectée"),
never a typographic form.

- **English:** singular *they*; never *he or she*. The docs' example people (`alice`, `bob`, …) are
  *they* as well.
- **German:** a user as a directory object is *das Konto* ("Neues Konto", "{n} Konten"); a person
  is *die Person*, *wer …* or *alle, die …* ("{n} Personen müssten einen weiteren Faktor hinzufügen",
  "Wer sich registriert, …", "Neu registrierte Personen landen in"). An administrator is *eine Person
  mit administrativen Berechtigungen* ("Wenden Sie sich an eine Person mit administrativen
  Berechtigungen.", "Das können nur Personen mit administrativen Berechtigungen ändern."), never
  *die Administration*, which reads as an institution; *Administration* names only the admin app and
  its area (menu, page titles, "Ihre Administrationssitzung"). Compounds that name a field or a thing,
  not a person, stay: *Benutzername*.
- **French:** *le compte* for the object, *la personne*, *quiconque* for people; *l'administration*
  for an administrator. Participles and adjectives agreeing with the reader or a person are
  rephrased away ("Déconnexion effectuée.", "Garder la session ouverte"); agreement with a thing is
  fine. *nom d'utilisateur* stays as the field name.
- **Spanish:** *la cuenta* for the object, *la persona*, *quien/quienes* for people; *la
  administración* for an administrator ("quien administra …" for a specific one). Participles
  agreeing with a person are rephrased ("Le damos la bienvenida"). *nombre de usuario* stays as the
  field name.
- **Japanese, Korean, Chinese:** ungendered by grammar; no gendered pronouns (彼/彼女, 그/그녀, 他/她)
  are used for a person.

## Adding a language

Italian, for example:

1. Copy `en/` to `it/` and translate every file (`mail/*.txt` too), with a glossary column and a status
   row above. Counted entries get the categories Italian uses (`one`, `other`).
2. Add `"it"` to `languages.json` (a plain list of tags). The name is not written anywhere: the menus show
   `Intl.DisplayNames` in the language itself, capitalised ("Italiano"). The menus list English first, then the
   Latin-script names alphabetically by that name, then the other scripts by tag.
3. `cd frontend && npm run i18n`, then commit `i18n/it/`, `languages.json` and the generated files
   it lists.

Nothing else changes: the server offers `it` (the language menus, `ui_locales`, `Accept-Language`,
`IDP_DEFAULT_LANGUAGE=it`, `ui_locales_supported`) and both apps compile its catalogs in. A
right-to-left language (Arabic is planned) needs more: `Dir` in `backend/internal/i18n/i18n.go` and
`useLanguage` in the kit saying `rtl`, and the apps' styles laid out with logical properties (see the
`i18n-languages` design, "Deferred: Arabic").
