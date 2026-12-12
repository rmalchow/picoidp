## MODIFIED Requirements

### Requirement: Languages
The server-rendered pages and the emails SHALL be offered in English (`en`), German (`de`), Spanish (`es`),
French (`fr`), Japanese (`ja`), Korean (`ko`) and Simplified Chinese (`zh-Hans`), every language but English
addressing the reader formally. Every language SHALL be written left to right. Every text they show, other than values from the directory, a theme or a
client, SHALL come from the language's catalog or the language's email templates, embedded in the binary.
A catalog entry SHALL be plain text without markup; values SHALL enter it only through named placeholders,
and the result SHALL be escaped like any other value of the page. An entry that states a count SHALL hold
one form per CLDR plural category its language uses, and the form SHALL be chosen by that language's CLDR
plural rules for whole numbers; a category a language uses only beyond whole numbers up to 1,000 SHALL fall back to
its `other` form. Codes and numbers SHALL be written with Latin letters and Western digits in every language.
Protocol terms an administrator copies (client ID, redirect URI, scope, claim, PKCE) SHALL keep their Latin
spelling in every language.
Logs, audit events and the `message` of API error responses SHALL stay in English. A page or email text
quoted in a requirement is the English catalog's; in another language the same place SHALL show that
language's entry for the same text.

#### Scenario: German page
- **WHEN** `/login/code` is rendered in German
- **THEN** its heading, field names, buttons and links are German, and the code fields' placeholders are `ab2c` and `d3ef`

#### Scenario: Plural forms
- **WHEN** the throttle refuses a sign-in for 1 second, and another for 30 seconds
- **THEN** the English notices read "Try again in 1 second." and "Try again in 30 seconds.", the German ones "in 1 Sekunde" and "in 30 Sekunden"

#### Scenario: Count without plural forms
- **WHEN** the throttle refuses a sign-in for 1 second, and another for 30 seconds, on a Japanese page
- **THEN** both notices use the one Japanese form, with `1` and `30` in Western digits

#### Scenario: French zero
- **WHEN** the throttle refuses a sign-in for 0 seconds on a French page and on a Spanish one
- **THEN** the French notice uses the singular form and the Spanish one the plural form

#### Scenario: Code in Western digits
- **WHEN** a sign-in code mail is written in Japanese, Korean or Simplified Chinese
- **THEN** its subject and body are in that language and the code reads as in English, such as `ab2c-d3ef`

#### Scenario: Placeholder value escaped
- **WHEN** the client named `<b>Wiki</b>` refuses bob and the "No access" page is rendered in German
- **THEN** the page shows the characters `<b>Wiki</b>` inside the German sentence

#### Scenario: API message stays English
- **WHEN** alice, whose language is `de`, adds a second authenticator app through `/api/me`
- **THEN** the error response's `message` is English

### Requirement: Default language
`IDP_DEFAULT_LANGUAGE` SHALL name the language used where nothing else decides one, `en` when unset. A
value that is not exactly an offered language SHALL be refused at start, naming the variable.

#### Scenario: German by default
- **WHEN** the binary runs with `IDP_DEFAULT_LANGUAGE=de` and a browser sending no `Accept-Language` opens `/login`
- **THEN** the page is German

#### Scenario: Unknown default
- **WHEN** the binary starts with `IDP_DEFAULT_LANGUAGE=pt` or `IDP_DEFAULT_LANGUAGE=de-AT`
- **THEN** it exits non-zero and the message names `IDP_DEFAULT_LANGUAGE`

### Requirement: App languages
My profile and the admin app SHALL be offered in the languages of the server-rendered pages, every language but English
addressing the reader formally. Every text either shows, other than values from the directory, a theme or a client, SHALL come from
catalogs compiled into that app, one per language; an entry that states a count SHALL be chosen by the
language's CLDR plural rules. Each app SHALL run in the language decided for the browser on the host that serves it, by
the first of these sources that names an offered language: the browser's pick, being the request's `lang`
parameter (which is kept as on a page), else the language cookie; the `Accept-Language` header;
`IDP_DEFAULT_LANGUAGE`. The signed-in user's language SHALL NOT decide it. The entry page's root element SHALL
carry that language and its writing direction, and the API's description of the caller SHALL name it as
`language`; an app whose entry page named another SHALL switch to it when it first loads the caller. When more than one language is offered, the app's top bar
SHALL show a language menu: a button naming the current language in that language, with an accessible name
stating that it chooses the language, opening a menu of every offered language, each named in its own
language and marked with it, the current one marked as chosen, operable by keyboard. Choosing a language
SHALL switch the app's texts without reloading the page and SHALL store the choice as stated by the app.
Dates and numbers SHALL be written in the app's language, except dates an app writes in the ISO form
(2027-03-31). An API error SHALL be shown in the app's language
when the catalog has an entry for its code or, for a code that carries several messages, for its message,
and as the server sent it otherwise. The frontend build SHALL fail when a translation lacks a key of the
English catalog or holds a key it lacks, or when a template names a key its catalog lacks.

#### Scenario: Start in the picked language
- **WHEN** a browser that picked Deutsch on `/login` and sends `Accept-Language: en` opens `/profile/`
- **THEN** the entry page's root element carries `lang="de"` and `dir="ltr"`, and the app is German

#### Scenario: Menu of every language
- **WHEN** alice opens the language menu of My profile
- **THEN** it lists English, Deutsch, Español, Français, 日本語, 한국어 and 简体中文, in this order

#### Scenario: User's language decides no app
- **WHEN** alice, whose language is `de`, opens `/profile/` in a browser without a pick sending `Accept-Language: en`
- **THEN** the entry page's root element carries `lang="en"` and the app is English

#### Scenario: Entry page served without the language
- **WHEN** the entry page of My profile is served with `lang="en"` by a development server, and `GET /api/me` names `language` `de`
- **THEN** the app switches to German when it has loaded the profile

#### Scenario: German dates
- **WHEN** alice reads her allowed apps in German and wiki was allowed on 1 December 2026
- **THEN** the date reads `01.12.2026`

#### Scenario: Error by code
- **WHEN** My profile is German and the API refuses a group request with `requested`
- **THEN** the row says "Für diese Gruppe ist bereits eine Anfrage offen."

#### Scenario: Missing German key
- **WHEN** a key is added to My profile's English catalog only
- **THEN** `development/dev ui-check` fails naming the key

#### Scenario: Admin app on its own host
- **WHEN** `IDP_ADMIN_URL` is set, alice, whose language is `de`, enters the administration in a browser that holds no pick on the admin host and sends `Accept-Language: en`
- **THEN** the admin app's entry page carries `lang="en"` and the app is English

#### Scenario: Audit step in German
- **WHEN** the admin app is German and the audit log lists a failed sign-in at the step `password`
- **THEN** the step reads "Passwort", and the event's action reads in German

