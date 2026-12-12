## MODIFIED Requirements

### Requirement: Page language
Every server-rendered page except `/attributions` SHALL be rendered in one offered language, decided per
request by the first of these sources that names one: the language picked on the page, being the
request's `lang` parameter, else the language cookie; the `ui_locales` of the authorization request the
page continues; the `Accept-Language` header, in its order of preference; `IDP_DEFAULT_LANGUAGE`. A source names an offered language when one of
its languages matches it; a regional or other variant SHALL match its language, but a tag written in another
script SHALL NOT match a language offered in one script (Traditional Chinese SHALL NOT match `zh-Hans`). A source that names no
offered language, or is malformed, SHALL be passed over. A user's language SHALL NOT decide a page; it decides
the user's emails only (Mail language). `/attributions` SHALL be in English. The root
element of every page SHALL carry the page's language and writing direction. The sign-in stylesheet SHALL
lay out the inline direction only with logical properties, and the structural checks SHALL fail on a
physical left or right property in it.

#### Scenario: Regional variant
- **WHEN** a browser sending `Accept-Language: de-AT,de;q=0.9,en;q=0.5` opens `/login`
- **THEN** the page is German, and its root element carries `lang="de"` and `dir="ltr"`

#### Scenario: Unoffered language passed over
- **WHEN** a browser sending `Accept-Language: pt, de;q=0.5` opens `/login`
- **THEN** the page is German

#### Scenario: Simplified Chinese by region
- **WHEN** a browser sending `Accept-Language: zh-CN`, or `zh-SG`, or `zh`, opens `/login`
- **THEN** the page is Simplified Chinese, and its root element carries `lang="zh-Hans"` and `dir="ltr"`

#### Scenario: Traditional Chinese not matched
- **WHEN** a browser sending `Accept-Language: zh-TW, ja;q=0.5` opens `/login`, and another sending only `zh-HK` under `IDP_DEFAULT_LANGUAGE=en`
- **THEN** the first page is Japanese and the second English

#### Scenario: Regional French and Spanish
- **WHEN** browsers sending `Accept-Language: fr-CA` and `es-MX` open `/login`
- **THEN** the pages are French and Spanish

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

