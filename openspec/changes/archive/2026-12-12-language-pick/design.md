## Context

### What exists

Terms used throughout:

- The **offered languages** are English (`en`) and German (`de`), `i18n.Offered` in
  `backend/internal/i18n/languages.go`, generated from `i18n/` at the repository root.
- The **pick** is the language a browser chose in a language menu. On the sign-in pages the menu is a list of
  links carrying `?lang=de`; in My profile and the admin app it is the kit's `LangMenu`, which switches the app
  at once and sends `PATCH /api/me {"locale":"de"}` (My profile) or `PATCH /api/session {"locale":"de"}` (admin
  app). Until now every one of these set the cookie `__Host-idp_lang=de` for a year (i18n-sign-in Decision 5).
- **`users.locale`** is the user's stored language (migration 00012). A completed sign-in after a pick writes
  it (`auth/service.go`, the `requester.Picked` branch, i18n-sign-in Decision 6), and so does every choice in
  My profile or the admin app (`setLocale` in `web/me.go`). It decided the language of that user's mails
  (`auth/requests.go` `mailLang`), and, until now, of pages and apps when no pick did.
- **`pageLang`** (`web/lang.go`) decides a server-rendered page's language; **`appLang`** decides the language
  the apps start in, written by Go into the root element of the app's `index.html` (`<html lang="de">`) by
  `gate` (`web/web.go`, My profile) and `adminGate` (`web/adminhost.go`). The kit reads that attribute once
  (`startLang()` in `frontend/projects/kit/src/i18n.ts`).

The order before this change:

| # | Pages (`pageLang`) | Apps (`appLang`) |
|---|---|---|
| 1 | `lang` parameter, else pick cookie | `lang` parameter, else pick cookie |
| 2 | `ui_locales` of the authorization request the page continues | — |
| 3 | `users.locale` of the user signed in for the page's application | `users.locale` of the signed-in user |
| 4 | `Accept-Language` | `Accept-Language` |
| 5 | `IDP_DEFAULT_LANGUAGE`, else `en` | same |

### The bug

English browser; the owner picked Deutsch on `/login`; after sign-in My profile was English. The server side
was right: `appLang` found the cookie and would have written `lang="de"`. But in the dev stack
`/profile/` and `/admin/` are served by `ng serve` (Traefik routers `profile-ui`, `admin-ui` in
`development/docker-compose.yml`), whose `index.html` says `lang="en"`; Go never touches it, and the kit,
reading only that attribute, started in English. In production Go serves `index.html` (`spa.Handler`), so the
same flow works there; the dev stack hid nothing but the apps were fragile.

### The owner's rule

> The selected language should ALWAYS be stored in the browser as a cookie if it differs from the default
> the server would select from the environment.

With the default defined as `Accept-Language` matched against the offered languages, else
`IDP_DEFAULT_LANGUAGE`, else `en` (not `ui_locales`, not `users.locale`), and four cases:

1. English browser, English selected: not stored; an existing pick cookie is cleared.
2. English browser, French selected: stored.
3. Catalan browser, no Catalan offered: the server's default is English; English selected: not stored.
4. Same Catalan browser, Spanish selected: stored.

## Goals / Non-Goals

**Goals:** the rule above, everywhere a language is chosen; the apps start in the right language in the dev
stack too; no flash of the wrong language in production.

**Non-Goals:** more languages, a language setting on the admin's user page, a change to which mails exist or
to `ui_locales` handling beyond Decision 3.

## Decisions

### 1. One helper decides what is kept: `keepPick`

`web/lang.go` gains two small functions and every place that used to set the cookie calls the second:

```go
// browserLang: Accept-Language matched against the offered languages, else IDP_DEFAULT_LANGUAGE, else "en".
func (h *handler) browserLang(r *http.Request) string

// keepPick: cookie when l differs from browserLang (or from the page's own language, Decision 3);
// otherwise delete a cookie the request carries.
func (h *handler) keepPick(w http.ResponseWriter, r *http.Request, l, page string)
```

Callers:

| Where a language is chosen | Code path | `page` argument |
|---|---|---|
| sign-in pages' menu, `?lang=` on any page | `h.page` middleware → `setPick(w, r, ret)` | the page's language without the pick (Decision 3) |
| admin host's entry pages, `?lang=` | `h.plain` → `setPick(w, r, "")` | `browserLang` |
| `?lang=` on `/profile/…`, `/admin/…` | `gate`, `adminGate` → `setPick(w, r, "")` | `browserLang` |
| My profile's menu | `PATCH /api/me` → `setLocale` | `browserLang` |
| admin app's menu | `PATCH /api/session` → `setLocale` | `browserLang` |

The deletion is sent only when the request carries the cookie: a `Set-Cookie` with `Max-Age=0` on every
English page view of an English browser would be noise. The four cases, as the tests in
`web/lang_test.go` (`pickCases`) run them, German standing in for French and Spanish (only `en` and `de` are
offered):

| Case | `Accept-Language` | Cookie held | Chosen | Browser default | Response |
|---|---|---|---|---|---|
| 1 | `en-GB,en;q=0.9` | none | `en` | `en` | no `Set-Cookie` |
| 1 | `en-GB,en;q=0.9` | `de` | `en` | `en` | `__Host-idp_lang=; Max-Age=0` (deleted) |
| 2 | `en-GB,en;q=0.9` | none | `de` | `en` | `__Host-idp_lang=de; Max-Age=31536000` |
| 3 | `ca` | `de` | `en` | `en` (nothing matches `ca`; default `en`) | deleted |
| 4 | `ca` | none | `de` | `en` | `__Host-idp_lang=de` |
| — | `de` | none | `en` | `de` | `__Host-idp_lang=en` |
| — | `ca`, `IDP_DEFAULT_LANGUAGE=de` | `en` | `de` | `de` | deleted |

The same table runs against `GET /login?lang=…`, `PATCH /api/me` and `PATCH /api/session` (admin host).

Rejected:

- **Keep setting the cookie for every choice** (the old behaviour). Contradicts the rule: an English browser
  that once chose English would be pinned to English even after its owner switched the OS to German.
- **Compare against the page's current language instead of the browser's default.** On a page that is German
  only because of a stale cookie, choosing English (the browser's own language) would then be "a change" and
  be stored, pinning the browser to its own default: exactly what case 1 forbids.

### 2. The browser decides pages, the account decides mails

**Owner decision pending; this is the recommendation, implemented.**

The rule clears the cookie when the default is chosen. With `users.locale` still in the page order, that
would undo the choice. A walkthrough with the old order:

1. alice once picked Deutsch; she is signed in; her `users.locale` is `de`; her browser is English.
2. In My profile she chooses English. `PATCH /api/me {"locale":"en"}` stores `users.locale=en` and, by the
   rule, deletes the cookie. So far consistent.
3. But on the sign-in pages, before signing in (no user yet), she picks English: the cookie is deleted, and
   `users.locale` stays `de`. She signs in: no cookie, so the sign-in writes nothing (`requester.Picked` is
   empty). The consent page, signed in, reads `users.locale=de` at step 3 of the order: **German**, against
   her explicit English choice. My profile, through `appLang`: German too.

So `users.locale` leaves the page and app order; it keeps deciding mails. The new order:

| # | Pages (`pageLang`) | Apps (`appLang`) |
|---|---|---|
| 1 | `lang` parameter, else pick cookie | `lang` parameter, else pick cookie |
| 2 | `ui_locales` of the authorization request the page continues | — |
| 3 | `Accept-Language` | `Accept-Language` |
| 4 | `IDP_DEFAULT_LANGUAGE`, else `en` | same |

Steps 3 and 4 are `browserLang`, the same default the rule compares against, so "what the browser shows
without a pick" and "what is not worth keeping" are one definition.

`users.locale` is still written exactly as before: by every choice in My profile and the admin app (signed
in, so the account is known), by a completed sign-in after a pick (`auth/service.go`, unchanged: only when
`Picked` is set and differs, not at a step-up), and by sign-up (the page's language). It decides
`mailLang`: the recipient's language, else the language of the page of their own request, else the default.
Examples:

- alice, `users.locale=de`, English browser without a pick, asks for a mail code: the page is English, the
  mail German (`TestMailLanguage` in `auth/lang_test.go` covers "own before page").
- bob, no `users.locale`, signs in from a German browser without picking: pages German (browser), mails in
  the language of the page that caused them, else the default; nothing is stored (unchanged).

What the user gives up: signing in from a **new** browser no longer brings their language along; that browser
shows its own `Accept-Language`. A browser's language settings are the better signal for "what can the person
at this screen read", and the menu is one click away on every page and in both apps.

Also removed with it: the rule "a user's language decides a page only once the user holds a session for the
page's application" (i18n-sign-in Decision 4, which kept a typed name from revealing the account's language).
With no user's language in the order at all, there is nothing left to leak.

Rejected:

- **Keep `users.locale` in the order, below `Accept-Language`.** It would then decide only for a browser whose
  `Accept-Language` matches nothing, i.e. never: `browserLang` always answers (the default closes it).
- **Keep it above `Accept-Language` and also compare against it in the rule.** The "default" would then depend
  on who is signed in, which the sign-in pages before sign-in cannot know; the same click would be kept or not
  depending on the session, and step 3 of the walkthrough still goes wrong.
- **Write `users.locale` whenever the cookie is deleted.** Before sign-in there is no user to write to.

### 3. A pick over an application's `ui_locales` is kept

The bare rule breaks the sign-in pages' menu inside one sign-in. wiki sends `ui_locales=de`; Bruno's browser
is English. Page one, `/login?return=/oauth2/authorize?…ui_locales=de…`, is German (the hint). Bruno picks
English, which is his browser's default, so by the bare rule nothing is kept. He types his name and posts;
page two continues the same request, still carrying `ui_locales=de`, and with no pick it is German again: the
menu would seem broken on every page but the one clicked (the same walkthrough that made the pick outrank the
hint in i18n-sign-in Decision 4).

So `setPick` passes the page's own language without a pick (`hintLang` if the request it continues names an
offered `ui_locales`, else `browserLang`), and `keepPick` keeps the cookie when the choice differs from either.
Without a hint, both are the browser's default, so the owner's four cases are unaffected; the exception exists
only on pages whose application asked for another language. It leaves an `en` cookie in an English browser for
up to a year; harmless (it says what the browser says), and the next choice of English anywhere without a hint
deletes it.

This goes beyond the letter of "not `ui_locales`" and is flagged for the owner. The alternative that keeps the
letter, carrying `lang` through every form of the sign-in flow as a hidden field, was rejected: every form and
every redirect of the flow would have to forward it, for one corner of one feature.

### 4. The apps learn their language from the API too

`GET /api/me` and `GET /api/session` gain `language`: `appLang(r)`, the same value the entry page gets
(`PATCH /api/me`'s response, which is a profile too, carries the language just chosen). The kit gains:

```ts
export function followLanguage(l: string | undefined): void {
  if (l && isLang(l) && l !== language()) useLanguage(l);
}
```

`MeApi.load()` and `AdminApi.loadSession()` call it on the **first** load only, which each app makes as it
starts. In production the entry page already said the same language: nothing happens. In the dev stack (ng
serve's `lang="en"`) the app switches as soon as the first call returns, a moment after start.

Why the first load only: `MeApi.load()` runs again after an avatar upload, and `loadSession()` again on
re-entry. The language menu sends its `PATCH` without waiting; a later load answered before that `PATCH`
landed would switch the app back. After start, the app's own state is the truth.

Rejected:

- **Route `index.html` to Go in the dev stack** (a Traefik rule, or a proxy in `ng serve`). Dev-only plumbing,
  and the apps would still depend on one attribute of one file.
- **Make the cookie script-readable** (drop `HttpOnly`). Now that the cookie is absent whenever the default
  applies, the app would have to compute the default itself: match `navigator.languages` like Go's matcher,
  and know `IDP_DEFAULT_LANGUAGE`, which it cannot.
- **A new endpoint `GET /api/language`.** One more call at start for something the first call already carries.
- **Drop the injection into `index.html`.** Production would show English for the moment before `/api/me`
  answers.

### 5. Known gap: the default picked before signing in does not reach the account

alice has `users.locale=de`, her browser is English. On `/login` (German because of an old cookie) she picks
English: the cookie is deleted. When she posts her password the request carries no pick, so the sign-in
stores nothing, and her mails stay German. Her pages are English (the browser decides), so she sees the right
language; only mails differ, until she chooses English in My profile or the admin app, which writes
`users.locale`. Accepted for now: closing it means forwarding the choice through the sign-in forms (Decision 3's
rejected hidden field). Recorded in `docs/users/signing-in.md`: picking the browser's own language does not change
the user's language at sign-in; My profile does.

## Risks / Trade-offs

- [A user with a German account on an English work browser sees English pages after this change where she saw
  German] → by design (Decision 2): one click in the menu, kept for a year in that browser.
- [An `en` cookie can stay in an English browser after a pick over a hint (Decision 3)] → equal to the default,
  so no visible effect; deleted by the next default choice without a hint.
- [`followLanguage` switches after start in the dev stack] → a brief English frame in development only.

## Migration Plan

None: no schema change. Existing cookies stay valid; one equal to its browser's default is harmless and is
deleted the next time that browser chooses its default.
