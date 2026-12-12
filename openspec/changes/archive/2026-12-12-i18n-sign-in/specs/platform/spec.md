## ADDED Requirements

### Requirement: Languages
The server-rendered pages and the emails SHALL be offered in English (`en`) and German (`de`), German
addressing the reader formally. Every text they show, other than values from the directory, a theme or a
client, SHALL come from the language's catalog or the language's email templates, embedded in the binary.
A catalog entry SHALL be plain text without markup; values SHALL enter it only through named placeholders,
and the result SHALL be escaped like any other value of the page. An entry that states a count SHALL hold
one form per CLDR plural category its language uses, and the form SHALL be chosen by that language's CLDR
plural rules. Codes and numbers SHALL be written with Latin letters and Western digits in every language.
Logs, audit events and the `message` of API error responses SHALL stay in English. A page or email text
quoted in a requirement is the English catalog's; in another language the same place SHALL show that
language's entry for the same text.

#### Scenario: German page
- **WHEN** `/login/code` is rendered in German
- **THEN** its heading, field names, buttons and links are German, and the code fields' placeholders are `ab2c` and `d3ef`

#### Scenario: Plural forms
- **WHEN** the throttle refuses a sign-in for 1 second, and another for 30 seconds
- **THEN** the English notices read "Try again in 1 second." and "Try again in 30 seconds.", the German ones "in 1 Sekunde" and "in 30 Sekunden"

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
- **WHEN** the binary starts with `IDP_DEFAULT_LANGUAGE=fr` or `IDP_DEFAULT_LANGUAGE=de-AT`
- **THEN** it exits non-zero and the message names `IDP_DEFAULT_LANGUAGE`

### Requirement: Catalog check
The structural checks SHALL fail when a catalog lacks a key of the English catalog or holds a key the
English catalog lacks; when a key of the English catalog is used by no template or code; when a template or
code uses a key the English catalog lacks; when an entry's placeholders differ from the English entry's;
when an entry holds markup; when a counted entry lacks a plural category its language uses or holds one it
does not use; and when an email template exists in one language and not in another, or lacks its subject or
body.

#### Scenario: Missing German key
- **WHEN** a key is added to the English catalog only
- **THEN** `development/dev check` fails naming the key and the German catalog

#### Scenario: Placeholder dropped
- **WHEN** the German entry for "No access to {app}" omits `{app}`
- **THEN** the check fails naming the key

#### Scenario: Unused key
- **WHEN** the last template using a key stops using it and the key stays in the catalogs
- **THEN** the check fails naming the key

#### Scenario: Markup in a catalog
- **WHEN** an entry's text contains `<b>`
- **THEN** the check fails naming the key

## MODIFIED Requirements

### Requirement: Times in UTC
The binary SHALL store, compare, compute and serialise times only as instants in UTC, with the same
results whatever the host's time zone and on all three databases, and SHALL keep them to the
microsecond, the finest precision all three databases store. The admin and profile APIs SHALL
answer every time field as RFC 3339 in UTC with `Z`, and SHALL accept a time only as RFC 3339 with an
explicit offset, as the instant it denotes; any other value SHALL be refused with 400 naming the field.
Log timestamps SHALL be in UTC. Pages rendered by the binary SHALL NOT show dates or times. In pages and
emails a validity SHALL be stated as a duration. An email SHALL state an instant only as a date and a time
of day in UTC, written in the email's language with the month by name and marked `UTC`. Dates and local times SHALL
otherwise be formed only in the browser apps, in the browser's time zone.

#### Scenario: Offset given, UTC answered
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31T23:59:59+02:00"}`
- **THEN** the response and every later read of alice give `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Host time zone ignored
- **WHEN** the binary runs on PostgreSQL with `TZ=Europe/Berlin` and alice's expiry is the instant `2027-01-31T21:59:59Z`
- **THEN** `GET /api/objects/{alice}` gives `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Date without time refused
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31"}`
- **THEN** the response is 400 naming `expires_at`, and alice's expiry is unchanged

#### Scenario: Expiry boundary
- **WHEN** a membership expires at the instant T
- **THEN** it counts at T minus one microsecond and does not count at T, on every database

#### Scenario: Log timestamps
- **WHEN** the binary runs with `TZ=Europe/Berlin` and logs a line
- **THEN** the line's time is in UTC

#### Scenario: Microseconds on every database
- **WHEN** a membership is given the expiry `2027-01-31T21:59:59.123456789Z`
- **THEN** every later read of it gives `2027-01-31T21:59:59.123456Z`, on every database

#### Scenario: Date in a mail
- **WHEN** alice's membership request is approved with the new expiry `2027-01-31T21:59:59Z`, in an English mail and in a German one
- **THEN** the English mail states `31 January 2027, 21:59 UTC` and the German one `31. Januar 2027, 21:59 UTC`, whatever the host's time zone
