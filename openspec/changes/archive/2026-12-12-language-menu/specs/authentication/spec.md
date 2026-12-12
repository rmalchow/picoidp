## MODIFIED Requirements

### Requirement: Language picker
Every page except `/attributions` SHALL show in its top bar, when more than one language is offered, a
language menu: a control that names the page's language in that language and opens, without script, the
list of every offered language, each named in its own language and marked with it. The control SHALL be
operable by keyboard and SHALL carry an accessible name stating that it chooses the language. In the list
the page's language SHALL be marked current and SHALL NOT be a link, and every other SHALL be a link that
works without script. The link SHALL lead to the page's own address
with `lang` set to that language: for a page answering a GET it accepted, the request's address unless it
carries a token; for any other page, the same path for GET with the page's return target where that alone, with the sign-in flow, rebuilds
the page, and otherwise the sign-in page with the page's return target. A link SHALL NOT carry a token the
page received. A page request whose `lang` parameter names an offered language
SHALL set the cookie `__Host-idp_lang` to it, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`, for one
year. A `lang` parameter or a cookie that names no offered language SHALL be ignored.

#### Scenario: Picker on the sign-in page
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki…` is served in English
- **THEN** the top bar shows "English", named "Language: English", and opening it lists "English" as current and not a link, and "Deutsch", marked as German, linking to the same address with `lang=de`

#### Scenario: One language
- **WHEN** only English is offered
- **THEN** no page shows a language menu

#### Scenario: Picking without script
- **WHEN** a browser without script opens the menu of that page and follows its "Deutsch" link
- **THEN** the same page is served in German and the response sets `__Host-idp_lang=de` with `Secure`, `HttpOnly`, `SameSite=Lax` and a lifetime of one year

#### Scenario: Pick after a refused post
- **WHEN** a wrong password re-renders the password page for the return target `/profile/`
- **THEN** its "Deutsch" link leads to `/login/password` with that return target and `lang=de`

#### Scenario: Pick after a sign-up confirmation
- **WHEN** `POST /signup/verify` re-renders the sign-up form for a taken username, for the return target `/profile/`
- **THEN** its "Deutsch" link leads to `/login` with that return target and `lang=de`, and carries no sign-up token

#### Scenario: Unknown language ignored
- **WHEN** a page is requested with `lang=xx`, or with the cookie `__Host-idp_lang=xx`
- **THEN** the page's language is decided as without them, and no cookie is set
