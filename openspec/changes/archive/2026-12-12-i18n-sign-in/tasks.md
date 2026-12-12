## 1. Language package and configuration

- [x] 1.1 `backend/internal/i18n`: embedded `catalogs/*.json` (`en.json` first), `Offered` tags in catalog order, `Dir(tag)` (`ltr`), `Match(tags ...language.Tag)` over `language.NewMatcher` returning `Offered[index]` (never the matcher's returned tag, which is e.g. `de-u-rg-atzzzz`) and skipping confidence `No`; `MatchEach(tags)` matching tag by tag in order for `ui_locales`; `T(lang, key, pairs...)` and `N(lang, key, n, pairs...)` with `{name}` substitution, CLDR form via `plural.Cardinal.MatchPlural`, fallback for a missing key language entry → English entry → key, for a missing plural category the language's `other`; `keys.go`: every key Go code uses as an `i18n.Key` constant; `Date(lang, t)` from `date.long` and the twelve `date.month.N` keys (a literal array), UTC
- [x] 1.2 `backend/internal/config/config.go`: `IDP_DEFAULT_LANGUAGE` in `known` (default `en`), validated against `i18n.Offered` exactly, `Config.DefaultLanguage`; passed to `web.Deps` and `auth`
- [x] 1.3 Migration `00012_user_locale.sql` in `backend/migrations/sqlite`, `postgres`, `mysql` (nullable `users.locale`: `TEXT` / `TEXT` / `VARCHAR(35)`, idempotent on postgres and mysql); `directory.User.Locale`, `directory.UserInput.Locale` and `SignUpUser` storing it, the row mapping in `internal/directory`; the auth `credential` model's column

## 2. Pages

- [x] 2.1 `backend/internal/web/web.go`: parse every page once per offered language (`pages[lang][name]`, `Funcs` with `t` and `tn` bound to the language); `render` picks the set by the request's language; `view` gains `Lang`, `Dir`, the picker's links
- [x] 2.2 Language choice decided at use, not in the middleware: `h.pageLang(r, st, ret)` called by `render` and `requester()`, reading the state as it is then (`st` may be nil): pick (`lang` parameter, else cookie), `ui_locales` of `/oauth2/authorize` / `/oauth2/logout` or of the page's return target, split with `strings.Fields` and parsed per tag, `st.cur.User.Locale` only with a session, `Accept-Language`, default. `h.page` sets `__Host-idp_lang` through `cookie()` (one year) when `lang` names an offered language; `requester()` fills `Requester.Lang` and `Requester.Picked`
- [x] 2.2a Admin host and error pages: `adminhost.go`'s pages through `h.plain` ("Opening the administration…", `msgAdminFailed`) and `h.fail` from `adminGate` and the profile gate render translated without state (cookie, `Accept-Language`, default), and set the cookie on `lang` too
- [x] 2.3 Every template in `backend/internal/web/templates/` (not `attributions.html`'s own content) moves its words to `{{t}}` / `{{tn}}`; `layout.html`: `<html lang dir>`, the picker `<nav class="languages">` below `<main>`, the client band as one hidden sentence plus the name `aria-hidden` (design.md Decision 2); the scripts' words into `data-` attributes; the picker's link: GET request's address, the allow-listed POST paths' GET with `return` (design.md Decision 5), else `/login?return=`, never a token
- [x] 2.4 `backend/internal/web/static/passkey.js`, `recovery.js`, `digits.js` (`code.js` and `remember.js` write no words): read their words from `data-` attributes and write them only with `textContent` / `setAttribute`; `passkey.js` `handover()` keeps its `innerHTML` markup constant and sets "Your browser asks for it now." and "Cancel" with `textContent`
- [x] 2.5 `msg*` constants in `pages.go`, `code.go`, `enrol.go`, `oidc.go`, `signup.go`, `adminhost.go` become keys; `view.Error` / `view.Notice` become a `message` (key + values) translated in `render`; concatenated notices (`oidc.go` "No access to", "requires a passkey", `signup.go` "Check your email:", `web.go` throttle and the error page's sentence (`Reference: {id}` inside the entry), `enrol.go` passkey limits and name) become entries with placeholders; `seconds()` removed; `view.LinkText` becomes an `i18n.Key` ("Sign in" ×5, "Try again", "Continue", "Sign up again", "Set up two-step sign-in", "Add a passkey", "Sign out" in `adminhost.go`, `oidc.go`, `signup.go`, `web.go`) and `notice.html` writes `{{t .LinkText}}`; `message`, `LinkText`, `clientBand.Lead` take `i18n.Key`
- [x] 2.6 `theme.go`: `builtinHeading` becomes `login.heading`; `clientBand.Lead` a key; `oidc.go` scope rows, `mfa.go` "This application" / "The administration", `policy.go` "My profile" become keys
- [x] 2.7 `auth.PasswordError` gains `Rule` (`min`, `max`, `name`) beside its unchanged `Reason`; `code.go` shows `msg.password_min` / `_max` / `_name`; `signup.go` maps `directory.InvalidError.Reason` through a literal table with `field.invalid` for any other (design.md Decision 3)
- [x] 2.8 `backend/internal/web/static/idp.css`: the six physical left/right declarations to logical ones; `.languages` styles (one wrapping line under the card, muted, the current one unlinked); buttons and the band wrap at 390 pixels
- [x] 2.9 `backend/internal/i18n/catalogs/en.json`: every key, English text exactly as today

## 3. Users and sign-in

- [x] 3.1 `auth.Requester`: `Lang`, `Picked`; `completeLogin` (`auth/service.go`) stores `Picked` as `users.locale` beside `last_sign_in_at` when it differs, not for a step-up, `updated_at` untouched, no audit event
- [x] 3.2 Sign-up creation: `auth.CompleteSignUp(ctx, token)` gains the page's language (the confirm page's hidden `lang`, else `h.pageLang` in `web/signup.go` `signupVerify`) and passes it as `directory.UserInput.Locale` to `SignUpUser`

## 4. Mails

- [x] 4.1 Move `backend/internal/mail/templates/*.txt` to `templates/en/`; `//go:embed templates/*/*.txt`; `templates[lang][name]` parsed with `Option("missingkey=error")` and a per-language `date` function; `Message.Lang` (unknown → `en`); `Message.Data` to `map[string]any`; `date` takes a `*time.Time`
- [x] 4.2 `internal/auth`: every `mail.Message` gets its language (recipient's `Locale`, else `Requester.Lang` where the recipient's own page request is at hand: `goSendCode`, `RequestSignUp`, the resume's mismatch, `SettingsChanged` from a flow; else the default); `mailUser` and `mailDeciders` take it per recipient; `mailTime` goes, instants are passed as `*time.Time`, "no expiry" as a nil pointer (never a zero `time.Time`); `describeUserAgent` returns browser and system separately
- [x] 4.3 English templates use `{{date …}}`, `Browser` and `System` (wording otherwise unchanged)

## 5. OpenID Connect

- [x] 5.1 `backend/internal/oidc/choice.go` `canonicalOf`: add `ui_locales` reduced to the offered tag matched tag by tag (`strings.Fields`, `language.Parse` per tag, malformed skipped, first hit wins; `ParseAcceptLanguage` does not apply), dropped when none matches
- [x] 5.2 `backend/internal/oidc/endpoints.go` `discoveryDocument`: `ui_locales_supported` from `i18n.Offered`
- [x] 5.3 RP-initiated logout (`web/oidc.go` `rpLogout`): the confirmation keeps the matched `ui_locales` as a hidden field

## 6. German and the check

- [x] 6.1 `backend/internal/i18n/catalogs/de.json` and `backend/internal/mail/templates/de/*.txt` (10): Standard German, formal *Sie*, the glossary in design.md Decision 15; the owner reads them
- [ ] 6.2 (open at archive: not yet checked by eye) Check every German page at 390 pixels and on a desktop (golden pages rendered in German, by eye): nothing clipped, buttons wrap
- [x] 6.3 `backend/internal/i18n/catalog_check_test.go`: the seven rules of design.md Decision 13 (Go keys read from `keys.go`, template keys from `t`/`tn` literals); `backend/scripts/check.sh` runs `go test -count=1 ./internal/i18n/` and greps `internal/web/static/idp.css` for physical left/right properties

## 7. Tests

- [x] 7.1 i18n: matching table (regional variants, `gsw`, unoffered, malformed), `t`/`tn` with 0, 1, 2, 30 in `en` and `de`, fallback (missing key to English, missing plural category to the language's `other`), `de-AT` giving `de` not `de-u-rg-atzzzz`, `MatchEach` on `gsw en`, `Date` in both languages; the plural-category probe against fixture catalogs for `ar` and `ja`
- [ ] 7.2 (partly done at archive; untested: consent, "No access" and admin-host pages in the user's language) web: every page in every language (no key rendered, no English catalog value in a German page, `lang`/`dir`); source order including the pick beating `ui_locales`, the consent, "No access" and RP sign-out pages in the signed-in user's language, admin-host entry and error pages without state, and the name-typed case staying in the browser's language; picker links for GET, each allow-listed POST path, `/signup/verify` (to `/login`, no token); cookie attributes; unknown `lang` and cookie ignored; `/attributions` English without picker; the band's hidden sentence (`band_test.go`); golden pages regenerated
- [ ] 7.3 (partly done at archive; untested: resume with a pick, approvers' languages) auth: locale stored at sign-in and resume with a pick, not without, not at a step-up, not from `ui_locales`; update time unchanged; sign-up creation; each mail's language choice (stored, page, default; approvers each in their own)
- [x] 7.4 mail: every template in every language renders with full sample data; dates; a nil `Expires` printing "no end date"; browser and system wording
- [x] 7.5 oidc: canonical `ui_locales` reduced, dropped, `gsw en` → `de`, a long unmatched value not failing; the account-choice mark verifying with `ui_locales`; discovery; logout confirmation in the hinted language
- [x] 7.6 config: `IDP_DEFAULT_LANGUAGE` default, `de`, refused `fr` / `de-AT`; migration 00012 on all three databases

## 8. Docs

- [x] 8.1 `docs/admin/configuration.md` (`IDP_DEFAULT_LANGUAGE`), `docs/admin/mail.md` (templates per language, which language a mail takes)
- [x] 8.2 `docs/users/signing-in.md` (the picker, what is remembered, that a link carrying `lang` changes it), `docs/users/theming.md` (custom texts shown as written; leave the heading empty for a translated one), `docs/users/applications.md` (`ui_locales`)
- [x] 8.3 `CHANGELOG.md` under Unreleased

## 9. Finish

- [x] 9.1 `development/dev test` and `development/dev check`, once, at the end
- [x] 9.2 Archive the change; update `docs/proposals/roadmap/changes.html` (D1 done)
