## Context

### What exists

Everything the idp renders itself is English, written straight into templates and Go code:

| Where | What | Example |
|---|---|---|
| `backend/internal/web/templates/*.html` (17 pages, `layout.html` and `passkey-signin.html`) | `html/template` pages, parsed once at start in `web.go` (`pages`, each page file together with `layout.html`; `login` and `login-password` also with `passkey-signin.html`) and run with the function map `pageFuncs` (`initial`, `back`) | `<h1>Check your email</h1>` in `code.html`; `<span>Remember me</span>` in `layout.html` |
| `msg*` constants in `web/pages.go`, `code.go`, `enrol.go`, `oidc.go`, `signup.go`, `adminhost.go` | errors and notices placed in `view.Error` / `view.Notice` | `msgCodeWrong = "That code was not accepted. A code is valid for 10 minutes."` |
| String literals in `web/*.go` | notices built by concatenation, link texts, the consent page's scope rows, the client band's lead | `"No access to " + res.ClientName`; `"Too many attempts. Try again in "+seconds(secs)+"."`; `clientBand{Lead: "Signing in to"}` in `theme.go` |
| Refusals from other packages shown on pages | `auth.PasswordError.Reason` on the new-password page (`code.go`), `directory.InvalidError.Reason` on the sign-up page through `fieldMessage` (`signup.go`) | `"The password must be at least 8 characters long."`, `"too long"` → `"Too long."` |
| `web/static/*.js` | the few words scripts write | `'Copied'` in `recovery.js`, `'Digit ' + (k + 1) + ' of ' + LENGTH` in `digits.js`, `'Use your passkey'` in `passkey.js` |
| `backend/internal/mail/templates/*.txt` (10) | `text/template` files, each defining `subject` and `body`, filled from `mail.Message.Data` (`map[string]string`) | `{{define "subject"}}Your sign-in code for {{.Issuer}}{{end}}` |
| `auth.mailTime` | dates in three mails | `"12 December 2026, 08:30 UTC"` |
| `auth.describeUserAgent` | the browser in `remember-ended` | `"Firefox on Linux"`, or `"a browser"` |
| `layout.html` | the root element | `<html lang="en">` |

Two things the roadmap's shaping assumed turned out differently in the code:

- **`auth.Err*` never reach a page.** The errors in `backend/internal/auth/model.go` (`ErrBadCredentials =
  errors.New("wrong username or password")` …) are lower-case Go errors. Pages show their own `msg*` sentence
  instead (`msgBadCredentials`), and the only place an `Err*` text reaches a person is the `message` field of a
  JSON error from the self-service API (`apiError(w, 409, "totp_exists", err.Error(), "")` in `web/me.go`),
  which My profile shows. Translating those is D2's business (Decision 3).
- **`ui_locales` would be lost on the way to `/login`.** `/oauth2/authorize` sends the browser to the sign-in
  page with a *canonical* copy of the request as its return target, rebuilt by `canonicalOf` in
  `backend/internal/oidc/choice.go` from a fixed list of nine parameters (`client_id`, `redirect_uri`, …,
  `acr_values`). `ui_locales` is not among them, so every page after the first redirect would never see it
  (Decision 8).

The sign-in stylesheet is `backend/internal/web/static/idp.css` (661 lines). It has six physical left/right
declarations: `right: 0` (the account menu), `padding-left` (a list), `text-align: left` twice, `margin-left:
auto` (the remembered card's chevron), `margin-right` (the attributions logos).

`golang.org/x/text v0.44.0` is already a direct dependency (`internal/db` uses `cases`,
`internal/directory` uses `unicode/norm`); `language` and `feature/plural` are packages of the same module, so
nothing new enters `go.mod`.

### The shaping this design implements

The roadmap (`docs/proposals/roadmap/index.html`, "D · Languages"; `changes.html`, D1) agreed: the order of
sources; `language.Matcher`; embedded JSON catalogs and `{{t "key"}}`; mails as whole templates per language;
German with *Sie*; a CI key check; codes in Latin letters and Western digits. It left open, for D1 to settle,
the theme texts per language and the German register. This design settles both and the questions below, and
changes one agreed point, the order of sources (Decision 4).

## Goals / Non-Goals

**Goals:** every sign-in page and every mail in English or German, chosen without the user doing anything in
the common case and with one click otherwise; a mechanism that D2 and D3 extend by adding files, not by
redesigning: catalogs in a format the Angular kit reads, all CLDR plural categories, logical CSS, `lang`/`dir`.

**Non-goals:** My profile and the admin app (D2); the six further languages, right-to-left layout (D3); fonts
for CJK and Arabic, which the committed change `drop-cjk-fonts` already leaves to the system's fonts; per-language theme texts (Decision 9); translating logs, audit events, API error messages,
the documentation site or the attributions page; choosing a time zone for anybody.

## Decisions

### 1. Catalogs: flat JSON, named placeholders, plural objects

One file per language in `backend/internal/i18n/catalogs/`, embedded with `//go:embed catalogs/*.json`. A key
is a dotted name grouped by page or purpose; a value is either a string or, when it states a count, an object
with one string per plural category:

```json
{
  "code.heading": "Check your email",
  "code.resend": "Send a new code",
  "msg.code_wrong": "That code was not accepted. A code is valid for 10 minutes.",
  "notice.no_access": "No access to {app}",
  "band.signing_in": "Signing in to {app}",
  "msg.throttled": {
    "one": "Too many attempts. Try again in {n} second.",
    "other": "Too many attempts. Try again in {n} seconds."
  },
  "date.long": "{day} {month} {year}, {time} UTC",
  "date.month.12": "December"
}
```

and in `de.json`:

```json
{
  "code.heading": "Prüfen Sie Ihre E-Mails",
  "notice.no_access": "Kein Zugriff auf {app}",
  "msg.throttled": {
    "one": "Zu viele Versuche. Versuchen Sie es in {n} Sekunde erneut.",
    "other": "Zu viele Versuche. Versuchen Sie es in {n} Sekunden erneut."
  },
  "date.long": "{day}. {month} {year}, {time} UTC",
  "date.month.12": "Dezember"
}
```

- **Placeholders** are `{name}`, letters and underscores only; `{n}` is the count of a plural entry. A value is
  substituted as plain text; nothing in a value is interpreted.
- **Plural forms** are chosen by `plural.Cardinal.MatchPlural(tag, n, 0, 0, 0, 0)` from
  `golang.org/x/text/feature/plural`, which knows CLDR's rules for every language. Only integer counts occur.
  For `en` and `de` that gives `one` for 1 and `other` otherwise; for `ar` (D3) all six categories, for `ja`
  only `other`. The browser's `Intl.PluralRules` names the same six categories, which is what lets D2's kit
  read the same format. The two do not always agree on which category a number takes: `x/text` carries an
  older CLDR, so French 1,000,000 is `other` in Go and `many` in current browsers. Only small integers occur
  on the server, where they agree; the format does not depend on the two being identical.
- **A missing plural category** (a catalog entry lacking the form a count asks for) falls back to that
  language's `other`, never to English: a German sentence with the wrong ending reads better than an English
  one.
- **Lookup fallback** at run time for a missing key: the language's entry, else the English entry, else the key itself. The
  check (Decision 13) makes the last two unreachable in a released binary; they exist so that a mistake shows
  a wrong word, never a broken page.
- **What D2 reuses:** the format, not the files. The apps get their own catalogs in the kit (their strings are
  different strings), read by a `t` pipe of about 40 lines with `{name}` substitution and `Intl.PluralRules`.

Rejected:

- **`golang.org/x/text/message` with `gotext` extraction.** It extracts strings from Go code into catalogs by
  code generation and formats with `printf` verbs. That is a generator step in the build for what is a map
  lookup, its catalog format (`gotext`'s JSON with `placeholders` arrays) is not one the Angular side reads, and
  it does not see `html/template` text at all, which is most of the strings.
- **go-i18n or another library.** A dependency for about 100 lines of code; "might be useful" is not a reason.
- **ICU MessageFormat** (`{n, plural, one {# second} other {# seconds}}`). The browser has no parser for it, so
  D2 would need a library; nested selects are beyond what any string here needs.
- **Positional `%s`/`%d` placeholders.** A translator cannot reorder them safely, and word order differs:
  Japanese puts the application's name first in "Signing in to Jellyfin" (Decision 2).

### 2. Templates: parsed once per language, `t` and `tn`

`html/template` binds functions at parse time. `web.go` therefore parses each page once per offered language at
start: for each language, `template.New("layout.html").Funcs(pageFuncs).Funcs(i18nFuncs(lang))`, then
`ParseFS` as today. `pages` becomes `map[lang]map[name]*template.Template` (17 pages from 19 template files
per language; with eight languages in D3, 136 parsed pages, still well under a second at start, and a broken template still stops the binary,
not a request).

```
{{t "code.heading"}}                                  → Check your email
{{t "notice.no_access" "app" .Client.Name}}           → No access to Team wiki
{{tn "msg.password_min" 8}}                           → The password must be at least 8 characters long.
```

`t` takes a key and name/value pairs; `tn` a key, a count and pairs. Both return a `string`, so
`html/template` escapes the result for where it lands: element text, an attribute (`aria-label="{{t
"chip.not" "name" .}}"`), a URL is never built from one. **Markup stays in the template**: where a sentence
holds markup today it is split at the markup or, where word order matters, the markup moves around the whole
sentence. The client band is the worked example. Today:

```html
<span class="client-name"><span class="visually-hidden">Signing in to</span> Jellyfin</span>
```

The hidden lead and the visible name are two pieces in a fixed order, which Japanese (`Jellyfinにサインイン`)
cannot follow. It becomes the whole sentence for assistive technology and the name for the eye:

```html
<span class="client-name"><span class="visually-hidden">{{t "band.signing_in" "app" .Name}}</span><span aria-hidden="true">{{.Name}}</span></span>
```

Screen readers read "Signing in to Jellyfin" exactly as before. `web/band_test.go` changes with it.

**Scripts.** Three of the five script files write words: `passkey.js` (the hand-over dialog's title,
"Your browser asks for it now.", "Cancel", and the two error sentences), `recovery.js` ("Copy", "Copied",
"Not copied: select the codes instead") and `digits.js` ("Digit 1 of 6"); `code.js` and `remember.js` write
none. Each word moves into a `data-` attribute that the template fills from the catalog, and the script reads
it: `<button … data-copied="{{t "recovery.copied"}}" data-not-copied="…">`, `data-digit-label="{{t
"digits.label"}}"` with `{n}` replaced in the script. **A script SHALL write a catalog word only through
`textContent` (or `setAttribute`), never `innerHTML`.** `passkey.js`'s `handover()` today builds its dialog
with `innerHTML`, including "Your browser asks for it now." and "Cancel"; the markup stays a constant there
and the two words are set with `textContent` afterwards, as the title already is. Otherwise a catalog value
reaching a script would bypass `html/template`'s escaping. No catalog is sent to the browser and the
Content-Security-Policy is unchanged.

**What is not translated in templates:** the code formats' placeholders (`ab2c`, `d3ef`, `123456`) and the
built-in wordmark `PicoIDP`.

Rejected: **a copy of each template per language** (`templates/de/login.html`). Nineteen files times eight
languages, each holding the same markup, form fields, CSRF fields and `aria-` wiring; a fix to a form is then
made eight times, and a missed one is a security bug in one language. For pages the structure is the hard part
and the words are the easy part, so the words move out. (Mails are the opposite: Decision 7.)

### 3. Messages from Go: keys, translated at render

- The `msg*` constants become key constants: `msgCodeWrong = "msg.code_wrong"`. `view.Error` and `view.Notice`
  change from `string` to a small `message` value (a key and its placeholder values), and `render` translates
  them in the page's language. Concatenations become placeholders: `"Check your email: "+f.Email` →
  `message{"notice.check_email", "address", f.Email}`; `res.ClientName + " requires a passkey."` →
  `{"notice.requires_passkey", "app", …}`; the throttle notice becomes the plural entry `msg.throttled`, and
  `seconds()` goes.
- **Link texts.** `view.LinkText` (`"Sign in"` five times, `"Try again"`, `"Continue"`, `"Sign up again"`, `"Set up
  two-step sign-in"`, `"Add a passkey"`, `"Sign out"` in `adminhost.go`, `oidc.go`, `signup.go`, `web.go`) holds a
  key and `notice.html` writes `{{t .LinkText}}`.
- **Keys used from Go have a type.** Every key Go code puts into a struct field rather than a template literal
  (`msg*`, `LinkText`, `clientBand.Lead`, the scope rows, the `field.*` table, the names in `mfa.go` and
  `policy.go`, `date.month.*`) is a constant of type `i18n.Key` declared in one file, `backend/internal/i18n/keys.go`.
  `message`, `LinkText` and `Lead` take an `i18n.Key`, so the compiler refuses a bare English string there, and the
  catalog check (Decision 13) reads that one file to know which keys Go uses.
- `pageTheme`'s `builtinHeading = "Sign in"` becomes the key `login.heading`; `clientBand.Lead` becomes a key
  (`band.signing_in` / `band.creating_account`); the consent page's scope rows (`oidc.go`, `"Name, username and
  picture"`) become keys per scope; `mfa.go`'s `"This application"` / `"The administration"` and
  `policy.go`'s `"My profile"` likewise.
- **Refusals from other packages** keep their English `Reason` (the admin API and the logs use it) and gain
  what the page needs to say it in another language:
  - `auth.PasswordError` gains `Rule` (`min`, `max`, `name`), and the page shows `msg.password_min` /
    `msg.password_max` (plural entries with `{n}`) / `msg.password_name`.
  - The sign-up page maps `directory.InvalidError.Reason` through a literal table in `web/signup.go`:

    | `Reason` | key | English |
    |---|---|---|
    | `required` | `field.required` | Required. |
    | `too long` | `field.too_long` | Too long. |
    | `must be a bare address such as alice@example.org` | `field.email_bare` | Enter a bare address such as alice@example.org. |
    | `contains white space` | `field.white_space` | Must not contain spaces. |
    | `contains control or invisible characters` | `field.control` | Contains invisible characters. |
    | `has leading or trailing white space` | `field.trim` | Must not start or end with a space. |
    | `contains "@"` | `field.at` | Must not contain "@". |
    | any other | `field.invalid` | This value is not accepted. |

    The last row means a German page never shows an English fragment, even for a reason added later without
    a key.
  - The passkey name refusal in `enrol.go` (`"The name must be 1 to 64 characters."`) becomes a key.
- **The JSON APIs are unchanged**: `{"error": "totp_exists", "message": "an authenticator app is already set
  up; remove it first"}`. The `error` code is stable and is what D2's apps translate; the `message` stays
  English for administrators, scripts and logs. Translating it on the server would make the API's answer depend
  on a header, for no gain once the apps translate by code.
- **Logs and audit events stay English**, and every value an administrator greps for. The error page's
  sentence is an entry with a placeholder, `"Something went wrong. Please try again later. Reference: {id}"`,
  so the word "Reference" is translated and the id itself is copied exactly.

### 4. Choosing the language: the pick first

The language is decided **where it is used**, not up front: `render` (and `requester()`, for the mails a
request causes) call one helper, `h.pageLang(r, st, ret)`, which reads the state as it is at that moment. Deciding it
in the page middleware would be too early: for `/oauth2/authorize`, `/oauth2/consent` and `/oauth2/logout`
`pageApp` returns no application, so `st.cur` is nil in the middleware and the handlers fill it later
(`web/oidc.go`, the authorize, consent and RP-logout handlers); the consent page, "No access" and the RP sign-out
confirmation would never see the signed-in user's language. The admin host's entry pages run through `h.plain`
(`adminhost.go`: "Opening the administration…", `msgAdminFailed`) and `h.fail` may render with no state at
all (from `adminGate` and the profile gate); for those the helper finds no pick-free session and no return
target and falls through to the cookie, `Accept-Language` and the default. The helper takes the first
source that names an offered language:

| # | Source | Read from |
|---|---|---|
| 1 | **the pick** | the request's `lang` parameter, else the cookie `__Host-idp_lang` (Decision 5) |
| 2 | **`ui_locales`** | the authorization request the page continues: on `/oauth2/authorize` and `/oauth2/logout` the request itself, elsewhere the return target (`st.ret`, which `pageApp` already reads from the `return` parameter or the sign-in flow) |
| 3 | **the user's language** | `users.locale` of the user *signed in* for the page's application (`st.cur.User.Locale`), never of a user only named in a flow |
| 4 | **`Accept-Language`** | the header, parsed by `language.ParseAcceptLanguage`, in its `q` order |
| 5 | **`IDP_DEFAULT_LANGUAGE`** | the configuration, default `en` |

**Matching.** `language.NewMatcher(i18n.Offered)` and, per source, `Match(tags...)`. The matcher always
answers with *some* tag, falling back to the first offered one; what matters is its confidence and its
**index**. The returned tag is not usable as it is: for `de-AT` it is `de-u-rg-atzzzz` (German with an Austrian
region extension), which is neither a catalog name nor a cookie value. The language is always
`Offered[index]`. A source whose result has confidence `No` is skipped and the next one asked.

`ui_locales` is not matched as one list: the matcher ranks all its tags together, so `ui_locales=gsw en`
would give `en` (exact) over `gsw` (high, for `de`), against the order the application gave. It is split with
`strings.Fields`, each tag parsed with `language.Parse` (a malformed one skipped), and matched **on its own, in
order**; the first tag with a confidence above `No` decides. (`language.ParseAcceptLanguage` cannot be used:
it expects commas and `q` values, not spaces.) `Accept-Language`, which carries its own `q` weights, is
matched as one list. Checked against `x/text v0.44.0`:

| Asked | Result | Confidence | Used? |
|---|---|---|---|
| `de-AT`, `de-CH`, `gsw` (Swiss German) | `de` | High | yes |
| `en-US` / `en-GB` | `en` | Exact / High | yes |
| `fr`, `nl`, `zh-TW` | `en` | No | no: next source |

**Why the pick comes before `ui_locales`** (the roadmap had it second). A two-page walkthrough with the
roadmap's order: Jellyfin sends `ui_locales=en` because its own setting says so. Bruno's browser asks for
German. Page one, `/login`: `ui_locales` → English. Bruno clicks "Deutsch": the page reloads with `lang=de`,
German, and the cookie is set. He types his name and posts; page two, the password page, continues the same
request, still carrying `ui_locales=en`, which outranks the cookie: English again. The picker would seem
broken on every page but the one clicked. The pick is the person's own explicit word; `ui_locales` is, by
OpenID Connect Core § 3.1.2.1, a *hint* the provider may ignore. So the pick wins, and `ui_locales` still beats
everything the person did not say explicitly.

**Why the user's language only for a signed-in user.** The sign-in pages are built so that a typed name
reveals nothing: the password page appears for any name. If the password page for `alice` (stored language
`de`) came out German while an unknown name gave English, anybody could test names, and learn each account's
language too. So the user's language is used only where the page already belongs to a session: the consent
page, the "No access" page, a step-up, an enrolment link of a signed-in user, the sign-out confirmation, My
profile's redirect pages. Inside a sign-in flow the page stays in the language it started in.

### 5. The picker: links below the card, a cookie

Under the card of every page but `/attributions`, one line:

```html
<nav class="languages" aria-label="{{t "lang.label"}}">
  <span lang="en" aria-current="true">English</span>
  <a lang="de" hreflang="de" href="/login?return=%2Foauth2%2Fauthorize%3F…&amp;lang=de">Deutsch</a>
</nav>
```

- Each language is named **in itself** ("Deutsch", not "German"): a reader who cannot read the current page
  must still find their language. No flags: a flag is a country, and German is spoken in three of them.
- The current language is text marked `aria-current`, the others are links: **no script and no form**, so the
  picker works on every page, including the pages that carry no script at all.
- **The link** is the page's own address with `lang` set. For a page answering a GET: the request's path and
  query with `lang` replaced, except for a GET that was **refused** (status 400 and up) or carries a
  **`token`**: those are treated as a POST below. A refused request may carry an over-long value that the
  page must not echo (request-limits Decision 7: `GET /oauth2/logout?client_id=` with 600 characters is
  answered 400 and must not show them, not even in a link); `GET /signup/verify?token=…` carries the sign-up
  secret, which never goes into a link. Found in implementation, when `limits_test.go` caught the echo. For a page answering a POST (a refused password re-renders the password page),
  only where a GET of the same path rebuilds the same page from nothing but the return target and the sign-in
  flow cookie. That holds for an allow-list, checked handler by handler:

  | POST path | Link after it |
  |---|---|
  | `/login`, `/login/password`, `/login/code`, `/login/password-new`, `/login/mfa`, `/login/enrol`, `/login/enrol/totp`, `/login/enrol/passkey`, `/login/resume`, `/signup` | the same path with `?return=…&lang=…` |
  | every other POST path: `/signup/verify` (its GET needs `?token=`, which the page must not put into a link), `/login/choose`, `/login/forgot`, `/login/passkey`, `/login/continue`, `/login/forget`, `/logout`, `/oauth2/logout`, `/oauth2/consent` | `/login?return=…&lang=…` |

  `/login/enrol/totp` qualifies because its QR code is stable within the flow (the flow keeps the secret); the
  resume page because its GET issues a fresh challenge. A typed value on a re-rendered form is lost on such a
  click; accepted, since a pick is made at the start, not mid-form.
- **The `lang` parameter**, on any page request, naming an offered language: the page is rendered in it and
  the response sets the cookie. An unknown value is ignored. Ignoring parameters is what every handler already
  does with ones it does not know (`/oauth2/authorize` included, whose canonical request drops it).
- **The cookie** `__Host-idp_lang`: value the language tag (`de`), `Path=/`, `Secure`, `HttpOnly`,
  `SameSite=Lax`, one year (`Max-Age=31536000`), set through the existing `cookie()` helper like the session
  and remembered cookies. `__Host-` binds it to the host, so a separate admin host (`IDP_ADMIN_URL`) keeps its
  own pick. `HttpOnly` because no script reads it; D2's apps learn the language from the API.
- Shown when more than one language is offered, which in D1 is always.

Rejected:

- **`POST /language` with a redirect back.** A new endpoint, a CSRF token on every page's picker, and a
  redirect target to validate against open redirects, all for a preference.

**What a stranger's link can do.** Any site can link to `https://idp…/login?lang=de`. Following it sets the
cookie, so the pages turn German, and at the next completed sign-in that browser's pick is stored as the
user's language (Decision 6), so the user's *mails* turn German as well until they pick again. No access, secret or account
state is affected, the picker is on every page to undo it, and the stored value is only ever an offered
language. Accepted; documented in `docs/users/signing-in.md`.
- **A `<select>` with a "Change" button.** Without script a select needs a submit button and a form, which
  means a POST or a GET that drops the page's own parameters; links do both jobs with less.
- **In the top bar.** The top bar is drawn twice from one spec, here and in the kit (`one-top-bar`), and is
  full on phones (logo, wordmark, account menu). The foot of the page is where people look for languages.
- **`Accept-Language` only, no picker.** A shared or borrowed computer, or a browser left in English by
  default, would have no way out.

### 6. `users.locale`: written by a pick and by sign-up, nothing else

Migration `00012_user_locale.sql`, one nullable column, no backfill:

```sql
-- sqlite
ALTER TABLE users ADD COLUMN locale TEXT;
-- postgres
ALTER TABLE users ADD COLUMN IF NOT EXISTS locale TEXT;
-- mysql (one idempotent statement, ../README.md)
ALTER TABLE users ADD COLUMN IF NOT EXISTS locale VARCHAR(35);
```

`NULL` means "none": the user's pages and mails follow the other sources. 35 characters is the length RFC 5646
asks implementations to support for a tag; only offered tags (`de`, later `zh-Hans`) are ever stored.
`directory.User` gains `Locale string` (`""` for `NULL`).

Who writes it in D1, before My profile has a picker of its own (D2 adds `PATCH /api/me` `locale`):

- **A completed sign-in** (the resume of a remembered sign-in included, a step-up not, as for the last
  sign-in) in a browser whose cookie `__Host-idp_lang` names an offered language different from the stored
  one: stored in the transaction that makes the session (`completeLogin` in `auth/service.go`, beside
  `last_sign_in_at`). `auth.Requester` gains `Lang` (the page's language) and `Picked` (the cookie's language,
  `""` for none). Like the last sign-in it leaves `updated_at` alone, and it is not audited: it is a
  preference, not an attribute anybody's access depends on.
- **An account created through sign-up** takes the language of the page that confirms it (`POST
  /signup/verify`), whatever decided that language. The person has just read and completed the sign-up in it,
  and the next mail they may get (`signup-approved`, after an approver's decision) has no page to take a
  language from. `auth.CompleteSignUp(ctx, token)` takes no `Requester` today; it gains the page's language
  as a parameter, and `directory.UserInput` / `SignUpUser` gain `Locale` so the user is created with it in
  the same insert. The confirm page carries its own language as a hidden field `lang` beside the token, so
  that the account takes exactly the language the page was shown in, also when it was decided by
  `ui_locales` of a return target the POST no longer sees; a POST without it (or with an unoffered value)
  takes the language decided for the POST.

Not written by `ui_locales` (the application's word, not the person's), nor by `Accept-Language`. Writing the
browser's language at every first sign-in was considered and rejected: the stored language outranks
`Accept-Language`, so every user would be frozen in whatever browser they first used, and changing the
browser's language would stop working for them.

Not shown in the admin app or the APIs in D1; D2 decides where it is shown and edited.

### 7. Mails: a whole template per language

```
backend/internal/mail/templates/en/code.txt     (moved from templates/code.txt)
backend/internal/mail/templates/de/code.txt
…                                                10 templates × 2 languages
```

A mail is prose: greeting, two or three paragraphs, a sign-off. Assembled from keys it would read like a form
letter, and a translator could not move a sentence across paragraphs. So mails do what pages do not: one file
per language, each defining `subject` and `body` as today. `mail.Message` gains `Lang`; `templates` becomes
`map[lang]map[name]*template.Template`, parsed at start with `Option("missingkey=error")`, so a template
naming a field its mail does not carry fails the tests instead of printing `<no value>`.

**The mail's language**: the recipient's `users.locale`; else, for a mail the recipient's own request on a
sign-in or sign-up page caused, that page's language (`Requester.Lang`); else `IDP_DEFAULT_LANGUAGE`.

| Template | Sent to | When | Language without a stored one |
|---|---|---|---|
| `code` | the user | sign-in, forgot password, email check, enrolment confirm (pages); My profile's proof (API) | the page's; default from the API |
| `welcome` | the new user | an administrator creates the user or sends the sign-in; bootstrap | default |
| `signin-changed` | the user | a password or factor set in a sign-in flow page, or in My profile | the page's; default from the API |
| `signup-verify` | an address, no user yet | the sign-up page | the page's (the only source there is) |
| `signup-approval` | each approver | a sign-up awaiting approval | default |
| `signup-approved` | the new user | an approver's decision | stored at creation (Decision 6), so rarely needed |
| `email-changed` | the old address | an administrator's change | default |
| `remember-ended` | the user | a resume refused on the resume page | the page's |
| `membership-request` | each decider | a request in My profile | default |
| `membership-decided` | the requester | a decision in the admin app | default |

An approver's or administrator's own language never decides a mail to somebody else.

**Dates.** Three mails state an instant (`remember-ended`'s `Made` and `At`, the membership mails' `Expires`).
`mail.Message.Data` becomes `map[string]any` so that these are `*time.Time`, and each language's templates get
a function `date` taking a `*time.Time` that writes it from `date.long` and the month keys, in UTC: `{{date .Made}}` →
`12 December 2026, 08:30 UTC` / `12. Dezember 2026, 08:30 UTC`. `auth.mailTime` goes. Month names come from
the catalog because `x/text` has no date formatting; twelve keys per language is less than a dependency.
"No expiry" is a nil `*time.Time`, never a zero `time.Time`: `{{if .Expires}}` treats a zero struct as true,
so a zero value would print `1 January 0001`. The mails keep stating validities as durations ("for the next 10
minutes").

**Drift repaired.** `platform`'s "Times in UTC" says today that emails "SHALL NOT show dates or times", yet
`auth.mailTime` has put dates into `remember-ended` and the membership mails since those changes landed. The
MODIFIED requirement states what the code does (a date in UTC, now in the mail's language) instead of what it
does not.

**The browser in `remember-ended`.** `describeUserAgent` returns `"Firefox on Linux"` or `"a browser"`: two
English words glued in Go. It becomes two values, `Browser` (`Firefox`, `""` when unknown) and `System`
(`Linux`, `""`), and each template words them (`Firefox unter Linux`, `ein Browser`). The product names are
not translated.

Codes stay what they are: `ab2c-d3ef` in every language, letters and Western digits, because they are typed.

### 8. `ui_locales` and discovery

- **Kept through the sign-in.** `canonicalOf` (`oidc/choice.go`) adds `ui_locales` to the request it rebuilds,
  **reduced to the one offered language it matched**, and drops it when none matched: `ui_locales=de-AT fr` →
  `ui_locales=de`; `ui_locales=fr` → nothing. Reducing it keeps the canonical request short (it has a length
  bound, `maxCanonical`, and an over-long return target fails the request) and makes the rebuild idempotent, so
  an account-choice mark (bound to the canonical request) verifies on the way back. A malformed or unmatched
  `ui_locales` is never an error: the parameter is a hint.
- **`/oauth2/logout`** (RP-initiated logout) takes `ui_locales` too (OpenID Connect RP-Initiated Logout 1.0
  § 2 defines it): its confirmation page is rendered in it.
- **Discovery** adds `"ui_locales_supported": ["en", "de"]`, the offered languages in their catalog order.
  `discoveryDocument(issuer)` in `oidc/endpoints.go` reads them from `i18n`.

**Coordination with `device-code`**, which also MODIFIES the oidc requirement "Discovery" (it adds
`device_authorization_endpoint`). The order is fixed: `i18n-sign-in` is implemented and archived **before**
`device-code`. This change therefore MODIFIES "Discovery" with its full current text plus
`ui_locales_supported` and a scenario; `device-code` writes its own MODIFIED "Discovery" on top of the text
this change archives, so neither replaces the other's addition.

Requirements this change modifies or adds, for whoever archives alongside it:

| Spec | Requirement | Operation |
|---|---|---|
| `platform` | Languages | ADDED |
| `platform` | Default language | ADDED |
| `platform` | Catalog check | ADDED |
| `platform` | Times in UTC | MODIFIED (dates in mails) |
| `authentication` | Page language | ADDED |
| `authentication` | Language picker | ADDED |
| `authentication` | Language of a user | ADDED |
| `authentication` | Mail language | ADDED |
| `signup` | Sign-up language | ADDED |
| `oidc` | Requested language | ADDED |
| `oidc` | Discovery | MODIFIED (`ui_locales_supported`; `device-code` modifies it after this) |
| `theming` | Theme texts in every language | ADDED |

Many existing requirements quote English page text ("Not alice?", "Check your email"). They are not rewritten:
the new "Languages" requirement says that a quoted text is the English catalog's, and that another language
shows its own entry for the same key.

### 9. Theme texts: shown as written (option b)

The default theme and each client's theme carry three texts an administrator writes: the wordmark (40
characters), the heading (80) and the message (500) (`directory.Theme`, `theming` spec). The roadmap left open:

- **(a)** per-language values: a table `theme_texts(scope, locale, field, value)`, the admin API taking a
  language per text, and a language tab in the admin app's theme panel; or
- **(b)** the custom texts stay one language and are shown as written on every page.

**Decision: (b) in D1.**

- **Who it serves.** Most installations are one organisation writing its sign-in heading in its own language:
  "Anmeldung bei ACME" on every page is right for them, and (b) does it with nothing new. A two-language
  organisation can leave the heading and message empty, and then gets the built-in heading in each reader's
  language; the wordmark is a name and is never translated anyway.
- **What (a) costs.** A table and a migration in three dialects, inheritance rules per language on top of the
  per-field inheritance and locks that already exist (`theming-follow-default`), API changes, and an admin-app
  panel, which is D2 territory, so D1 would ship a table nobody can fill.
- **What stays open.** If a two-language installation asks for it, (a) is a change of its own after D2, when
  the admin app speaks more than one language and has somewhere to put the tab. Nothing in D1 blocks it: the
  page asks the theme for its texts in one place (`pageTheme`), which would then take the page's language.

So a German page under a theme with the English heading `Sign in to ACME` shows `Sign in to ACME` above German
fields. That is what the administrator wrote; the theming docs say so, and say how to get translated headings
(leave the heading empty).

### 10. `IDP_DEFAULT_LANGUAGE`, and no list of languages

`IDP_DEFAULT_LANGUAGE` (default `en`) must be an offered tag exactly (`en` or `de`); anything else stops the
start with `IDP_DEFAULT_LANGUAGE: must be one of en, de`. It is the language for a reader who said nothing, and
for mails to users who never picked one, so a German-speaking organisation sets `de`.

Rejected:

- **An admin setting** (`IDP_SETTING_*` and the settings row). The language of mails to people without one is a
  deployment choice made once; a setting would need a column and an admin-app control (D2) for no gain.
- **`IDP_LANGUAGES`, restricting the offered set.** "Prefer simple over configurable": a German-only
  organisation loses nothing by its readers being able to pick English. D3 has its own gate for languages not
  yet reviewed by a native speaker, which is in the catalog set, not in configuration.

### 11. Dates and numbers

- **Pages show no dates**, as today (`platform`, Times in UTC); validities are durations written into the
  catalog's sentences ("valid for 10 minutes").
- **Mails** write an instant as described in Decision 7, always in UTC and saying so. Choosing a time zone per
  user is out of scope; nothing knows the reader's zone server-side.
- **Numbers** in pages and mails are small integers (seconds, a character count) written with `strconv`:
  Western digits, no grouping, in every language. D3 keeps this for codes and may revisit counts in Arabic
  text; the catalog's `{n}` is where that would happen.

### 12. Caching and headers

Every translated page is already `Cache-Control: no-store` (`h.page`), so no shared cache can hand a German
page to an English reader, and `Vary: Accept-Language, Cookie` would change nothing. `/attributions` (served
`no-store` through `h.plain` like the admin host's entry pages, the same for every visitor) stays English with `lang="en"` and no picker: it is a
legal page of licence texts and credits that must be exact, and translating it would
buy nothing. The
language is stated in `<html lang>`, which browsers, screen readers and search engines read;
`Content-Language` is not added (it describes the audience, not the page, and nothing here uses it).

### 13. Keeping translators from breaking pages: the catalog check

`html/template` escapes every catalog value, so a translator cannot inject markup; but a translator can still
break a page by dropping a placeholder, adding a key nothing uses, or writing `<b>` that then shows as text. A
Go test in `backend/internal/i18n` (`catalog_check_test.go`), which `backend/scripts/check.sh` runs by package
like the migration parity test (`go test -count=1 ./internal/i18n/`), fails when:

1. a catalog lacks a key of `en.json`, or holds one `en.json` lacks;
2. a key in `en.json` is used nowhere: not as a literal first argument of `t` or `tn` in a template under
   `internal/web/templates/`, and not as the value of an `i18n.Key` constant in
   `backend/internal/i18n/keys.go`, the one file where every key Go code uses is declared (Decision 3).
   Templates that print a key held in a field (`{{t .LinkText}}`, `{{t .Lead}}`) are covered by that file,
   since only an `i18n.Key` can reach those fields. Keys are never computed (`"date.month." + n` is written as
   a literal array of twelve constants), which is what makes this check possible;
3. a template literal or a constant in `keys.go` names a key `en.json` lacks;
4. an entry's placeholders differ from the English entry's (`{app}` dropped, `{ap}` misspelt);
5. a value contains `<` or `&`: markup belongs in templates;
6. a plural entry lacks a category its language uses, or holds one it does not; the categories a language uses
   are found by asking `MatchPlural` for 0 to 1000;
7. a mail template exists in one language's directory and not another's, or lacks `subject` or `body`.

`check.sh` also greps `static/idp.css` for a physical left/right declaration (`margin-left`, `padding-right`,
`border-left…`, `left:`, `right:`, `text-align: left|right`, `float: left|right`) and fails on one (Decision
14).

### 14. `lang`, `dir`, logical properties, longer words

- `layout.html`: `<html lang="{{.Lang}}" dir="{{.Dir}}">`; `Dir` is `ltr` for both D1 languages and comes from
  `i18n` (D3 sets `rtl` for `ar`).
- `idp.css`'s six physical declarations become logical ones: `right: 0` → `inset-inline-end: 0`;
  `padding-left` → `padding-inline-start`; `text-align: left` → `text-align: start`; `margin-left: auto` →
  `margin-inline-start: auto`; `margin-right` → `margin-inline-end`. In a left-to-right page they compute to the
  same values, so the golden pages do not change from this; D3 gets mirroring for free.
- **German runs about 30 % longer.** Buttons, the band and the picker wrap instead of clipping; the band's
  client name keeps its ellipsis (it is a name, not a sentence). Task 6.2 checks every German page at 390
  pixels.

### 15. German: formal *Sie*, a short glossary

The roadmap proposed *Sie*; some community projects use *du*. **Decision: *Sie*.** An identity provider asks
for passwords and codes, which is where people expect the register of their bank and their employer's IT, and
*Sie* never offends where *du* sometimes does. Fixed terms, so that pages and mails say the same thing:

| English | German |
|---|---|
| sign in | anmelden (die Anmeldung) |
| passkey | Passkey |
| authenticator app | Authenticator-App |
| recovery code | Wiederherstellungscode |
| two-step sign-in | Anmeldung in zwei Schritten |
| Remember me | Angemeldet bleiben |
| code (mail) | Code |
| sign out | abmelden (die Abmeldung) |
| account | Konto |
| password | Passwort |
| email | E-Mail |
| confirm, verify | bestätigen |

The German catalog and mails are written as a task (6.1), not in this change, and the owner reads them.

## Test strategy

- **Every page in every language**: a test in `internal/web` renders each of the 17 pages in each offered
  language (`attributions` in English only) with a view that fills every branch the golden tests use, and fails on an execution error, on a
  rendered key (a lookup that fell back to the key itself), on an English catalog value appearing in a German
  page (a missed `t`), and on `<html lang>` not matching.
- **Every mail in every language** with full sample data under `missingkey=error`, checking subject and body
  are non-empty and the German body contains no English sentence from the English body.
- **Language choice**: one table test over the five sources (pick by parameter, by cookie, `ui_locales` tag by
  tag including `gsw en` → `de`, a signed-in user's language, `Accept-Language` with `q` values, the default),
  regional variants giving the offered tag and never `de-u-rg-atzzzz`, unknown tags falling through, a
  malformed cookie ignored; the language decided at render: the consent page, "No access" and the RP sign-out
  confirmation in the signed-in user's language, the admin host's entry pages and the error page rendered
  without state; and the enumeration case: the password page for a user whose
  language is `de` under `Accept-Language: en` is English.
- **Picker**: links per page kind (GET, each allow-listed POST path, `/signup/verify` and the other POST
  paths leading to `/login`), the cookie's attributes, the
  `lang` parameter on `/oauth2/authorize` not breaking the request or the account-choice mark.
- **`users.locale`**: stored at a completed sign-in with a cookie, not without, not at a step-up, not from
  `ui_locales`; update time unchanged; sign-up creation takes the confirm page's language; the migration on
  all three databases.
- **Plural**: `tn` for 0, 1, 2, 30 in `en` and `de`; the check's category probe for `ar` and `ja` against a
  fixture catalog, so D3's rules are exercised now.
- **OIDC**: `ui_locales` reduced in the canonical request, dropped when unmatched, an over-long `ui_locales`
  not failing the request; logout confirmation in `ui_locales`; discovery's `ui_locales_supported`.
- The golden pages (`web/testdata`) are regenerated once: they gain the picker, `lang`/`dir`, and the band's
  new markup.

## Risks / Trade-offs

- **A wrong German word in a security text** (the "Remember me" notice, the mismatch mail) misleads more than an
  English one. The owner reads `de` before archive; the glossary keeps terms stable.
- **The pick outranks `ui_locales`.** An application that sets `ui_locales` for a user who once clicked another
  language gets that language. Intended: the person's explicit word wins.
- **A stale stored language.** A user who picked German once keeps German pages after sign-in until they pick
  again (or, with D2, change it in My profile). The picker is on every page.
- **Strings missed in Go code.** The check finds unused keys, not English literals that never became keys. The
  every-page test's "English value in a German page" rule catches those that reach a page.

## Migration Plan

Migration 00012 adds a nullable column; every existing user starts with none, so their pages follow
`Accept-Language` and their mails `IDP_DEFAULT_LANGUAGE`, which defaults to `en`: an installation that changes
nothing sees English mails as before and English pages unless browsers ask for German. Rollback: restore the
backup and run the previous image (migrations are up-only, and an older binary refuses the newer schema).

## Open Questions

None blocking. For D2: where `users.locale` is shown and changed (My profile; perhaps read-only in the admin
app's user page), and whether My profile's picker also sets `__Host-idp_lang`.
