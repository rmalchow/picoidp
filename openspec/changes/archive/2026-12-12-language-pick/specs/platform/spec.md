## MODIFIED Requirements

### Requirement: App languages
My profile and the admin app SHALL be offered in the languages of the server-rendered pages, German addressing the reader
formally. Every text either shows, other than values from the directory, a theme or a client, SHALL come from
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
