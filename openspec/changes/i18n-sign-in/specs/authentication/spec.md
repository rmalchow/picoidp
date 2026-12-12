## ADDED Requirements

### Requirement: Page language
Every server-rendered page except `/attributions` SHALL be rendered in one offered language, decided per
request by the first of these sources that names one: the language picked on the page, being the
request's `lang` parameter, else the language cookie; the `ui_locales` of the authorization request the
page continues; the language of the user signed in for the page's application; the `Accept-Language`
header, in its order of preference; `IDP_DEFAULT_LANGUAGE`. A source names an offered language when one of
its languages matches it; a regional or other variant SHALL match its language. A source that names no
offered language, or is malformed, SHALL be passed over. A user's language SHALL NOT decide a page before
that user holds a session for the page's application. `/attributions` SHALL be in English. The root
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

#### Scenario: Signed-in user's language
- **WHEN** alice, whose language is `de`, is signed in for wiki and wiki's request asks for her consent in a browser sending `Accept-Language: en`
- **THEN** the consent page is German

#### Scenario: Refusal in the user's language
- **WHEN** bob, whose language is `de`, is signed in for wiki and refused by wiki's client gate in a browser sending `Accept-Language: en`
- **THEN** the "No access" page is German

#### Scenario: Error page without a session
- **WHEN** the admin host's entry fails for a browser sending `Accept-Language: de` and holding no session
- **THEN** the page saying so is German

#### Scenario: Attributions in English
- **WHEN** a browser that picked German opens `/attributions`
- **THEN** the page is English and shows no language picker

### Requirement: Language picker
Every page except `/attributions` SHALL show, below its card, every offered language, each named in its
own language and marked with it; the page's language SHALL be marked current and SHALL NOT be a link,
and every other SHALL be a link that works without script. The link SHALL lead to the page's own address
with `lang` set to that language: for a page answering a GET it accepted, the request's address unless it
carries a token; for any other page, the same path for GET with the page's return target where that alone, with the sign-in flow, rebuilds
the page, and otherwise the sign-in page with the page's return target. A link SHALL NOT carry a token the
page received. A page request whose `lang` parameter names an offered language
SHALL set the cookie `__Host-idp_lang` to it, `Path=/`, `Secure`, `HttpOnly`, `SameSite=Lax`, for one
year. A `lang` parameter or a cookie that names no offered language SHALL be ignored.

#### Scenario: Picker on the sign-in page
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki…` is served in English
- **THEN** below the card "English" is shown as current and not a link, and "Deutsch", marked as German, links to the same address with `lang=de`

#### Scenario: Picking without script
- **WHEN** a browser without script follows the "Deutsch" link of that page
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

### Requirement: Language of a user
A user SHALL have an optional language, none unless set as stated here. A completed sign-in, the resume of
a remembered sign-in included and a step-up not, in a browser whose language cookie names an offered
language other than the user's SHALL record that language as the user's, in the transaction that makes
the session, leaving the user's update time unchanged and recording no audit event. Neither `ui_locales`
nor `Accept-Language` SHALL set a user's language. An installation upgraded to this version SHALL start
with no language for any user.

#### Scenario: Pick remembered at sign-in
- **WHEN** alice, with no language, picks Deutsch on `/login` and completes her sign-in
- **THEN** her language is `de` and her update time is unchanged

#### Scenario: Browser language not stored
- **WHEN** bob, with no language, signs in from a browser sending `Accept-Language: de` without picking
- **THEN** bob has no language

#### Scenario: Step-up stores nothing
- **WHEN** alice, signed in with language `de`, picks English and then confirms a step-up
- **THEN** her language stays `de`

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
