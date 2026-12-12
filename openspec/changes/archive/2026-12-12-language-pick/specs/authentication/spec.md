## MODIFIED Requirements

### Requirement: Page language
Every server-rendered page except `/attributions` SHALL be rendered in one offered language, decided per
request by the first of these sources that names one: the language picked on the page, being the
request's `lang` parameter, else the language cookie; the `ui_locales` of the authorization request the
page continues; the `Accept-Language` header, in its order of preference; `IDP_DEFAULT_LANGUAGE`. A source names an offered language when one of
its languages matches it; a regional or other variant SHALL match its language. A source that names no
offered language, or is malformed, SHALL be passed over. A user's language SHALL NOT decide a page; it decides
the user's emails only (Mail language). `/attributions` SHALL be in English. The root
element of every page SHALL carry the page's language and writing direction. The sign-in stylesheet SHALL
lay out the inline direction only with logical properties, and the structural checks SHALL fail on a
physical left or right property in it.

#### Scenario: Regional variant
- **WHEN** a browser sending `Accept-Language: de-AT,de;q=0.9,en;q=0.5` opens `/login`
- **THEN** the page is German, and its root element carries `lang="de"` and `dir="ltr"`

#### Scenario: Unoffered language passed over
- **WHEN** a browser sending `Accept-Language: fr, de;q=0.5` opens `/login`
- **THEN** the page is German

#### Scenario: Application's hint
- **WHEN** `/login` continues a request of wiki carrying `ui_locales=de` for a browser sending `Accept-Language: en`
- **THEN** the page is German

#### Scenario: Pick beats the hint
- **WHEN** the browser of the case above picks English on that page and then reaches the password page of the same request
- **THEN** both pages after the pick are English

#### Scenario: Name typed reveals nothing
- **WHEN** a browser sending `Accept-Language: en` and holding no session types `alice`, whose language is `de`, on `/login`
- **THEN** the password page is English, as for a name that names nobody

#### Scenario: Signed-in user's language decides no page
- **WHEN** alice, whose language is `de`, is signed in for wiki and wiki's request asks for her consent in a browser without a pick sending `Accept-Language: en`
- **THEN** the consent page is English

#### Scenario: Refusal in the browser's language
- **WHEN** bob, whose language is `de`, is signed in for wiki and refused by wiki's client gate in a browser without a pick sending `Accept-Language: en`
- **THEN** the "No access" page is English

#### Scenario: Error page without a session
- **WHEN** the admin host's entry fails for a browser sending `Accept-Language: de` and holding no session
- **THEN** the page saying so is German

#### Scenario: Attributions in English
- **WHEN** a browser that picked German opens `/attributions`
- **THEN** the page is English and shows no language picker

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
page received. A language chosen in a browser, by a page request whose `lang`
parameter names an offered language or as stated by My profile and the admin API, SHALL be kept as the
browser's pick, the cookie `__Host-idp_lang` (`Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`, one year),
only when it differs from the browser's default: the language its `Accept-Language` header names, else
`IDP_DEFAULT_LANGUAGE`; on a page continuing an authorization request whose `ui_locales` names an offered
language, also when it differs from that language. Choosing the browser's default otherwise SHALL delete a
pick cookie the request carries and set none. A `lang` parameter or a cookie that names no offered language SHALL be ignored.

#### Scenario: Picker on the sign-in page
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki…` is served in English
- **THEN** the top bar shows "English", named "Language: English", and opening it lists "English" as current and not a link, and "Deutsch", marked as German, linking to the same address with `lang=de`

#### Scenario: One language
- **WHEN** only English is offered
- **THEN** no page shows a language menu

#### Scenario: Picking without script
- **WHEN** a browser without script sending `Accept-Language: en` opens the menu of that page and follows its "Deutsch" link
- **THEN** the same page is served in German and the response sets `__Host-idp_lang=de` with `Secure`, `HttpOnly`, `SameSite=Lax` and a lifetime of one year

#### Scenario: Browser's own language picked
- **WHEN** a browser sending `Accept-Language: en-GB,en;q=0.9` and holding `__Host-idp_lang=de` opens `/login?lang=en`
- **THEN** the page is English and the response deletes `__Host-idp_lang`

#### Scenario: Browser's own language picked without a cookie
- **WHEN** a browser sending `Accept-Language: en` and holding no pick opens `/login?lang=en`
- **THEN** the page is English and the response sets no cookie

#### Scenario: Pick over the application's hint kept
- **WHEN** `/login` continues a request of wiki carrying `ui_locales=de` and a browser sending `Accept-Language: en` picks English on it
- **THEN** the response sets `__Host-idp_lang=en`, and the next page of the request is English

#### Scenario: Unoffered browser language
- **WHEN** a browser sending only `Accept-Language: ca` under `IDP_DEFAULT_LANGUAGE=en` opens `/login?lang=en`, and then `/login?lang=de`
- **THEN** the first response sets no cookie, and the second sets `__Host-idp_lang=de`

#### Scenario: Pick after a refused post
- **WHEN** a wrong password re-renders the password page for the return target `/profile/`
- **THEN** its "Deutsch" link leads to `/login/password` with that return target and `lang=de`

#### Scenario: Pick after a sign-up confirmation
- **WHEN** `POST /signup/verify` re-renders the sign-up form for a taken username, for the return target `/profile/`
- **THEN** its "Deutsch" link leads to `/login` with that return target and `lang=de`, and carries no sign-up token

#### Scenario: Unknown language ignored
- **WHEN** a page is requested with `lang=xx`, or with the cookie `__Host-idp_lang=xx`
- **THEN** the page's language is decided as without them, and no cookie is set

### Requirement: Mail language
Every email SHALL be written in one offered language: the recipient's language; else, for an email caused
by the recipient's own request on a sign-in or sign-up page, that page's language; else
`IDP_DEFAULT_LANGUAGE`. Each email SHALL be rendered from its own template for that language, with subject
and body. Codes SHALL be the same in every language. The language of whoever caused an email SHALL NOT
decide an email to anybody else.

#### Scenario: Code in the page's language
- **WHEN** bob, with no language, asks for a mail code on a German sign-in page
- **THEN** the code mail's subject and body are German and its code has the same form as in English

#### Scenario: Stored language first
- **WHEN** alice, whose language is `en`, asks for a mail code on a German sign-in page
- **THEN** the code mail is English

#### Scenario: Default for a mail nobody's page caused
- **WHEN** an administrator working in a German browser creates dave, with no language, under `IDP_DEFAULT_LANGUAGE=en`
- **THEN** dave's welcome mail is English

#### Scenario: Each approver in their own language
- **WHEN** a membership request mails carol, whose language is `de`, and dora, who has none, under `IDP_DEFAULT_LANGUAGE=en`
- **THEN** carol's mail is German and dora's English

#### Scenario: Account language, not the page's
- **WHEN** alice, whose language is `de`, asks for a mail code on a sign-in page that is English because her browser sends `Accept-Language: en` and holds no pick
- **THEN** the page is English and the code mail is German
