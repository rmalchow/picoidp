## MODIFIED Requirements

### Requirement: Themes
The idp SHALL keep at most one default theme and at most one theme per client. A theme SHALL have a
wordmark, a heading, a message, an accent colour, a logo and a background image, each of which MAY be
empty; an empty field SHALL mean that the field is inherited. A text SHALL be plain text, with line breaks
normalised to `\n` and surrounding white space removed: the wordmark at most 40 and the heading at most 80
characters, both on one line, the message at most 500 characters; no text SHALL contain a control
character other than a line break in the message, nor a Unicode format character, bidirectional
overrides and isolates included. The accent SHALL be `#` followed by six hexadecimal
digits, stored in lower case. A value outside these rules SHALL be refused naming the field. The default
theme SHALL also hold the set of its fields that clients may override, every field unless set otherwise;
a field outside that set is locked. A client's value of a locked field SHALL be kept and SHALL NOT be
applied. A theme left with every field empty and, for the default, every field overridable SHALL be
removed.

#### Scenario: Wordmark too long
- **WHEN** the default theme's wordmark is set to 41 characters
- **THEN** it is refused naming `wordmark`, and the theme is unchanged

#### Scenario: Heading on two lines
- **WHEN** crm's heading is set to `Sign in\nto CRM`
- **THEN** it is refused naming `heading`

#### Scenario: Bidirectional override
- **WHEN** crm's heading is set to `Sign in to ` followed by U+202E and `MRC`
- **THEN** it is refused naming `heading`

#### Scenario: Markup kept as text
- **WHEN** the default wordmark is set to `<b>ACME</b>`
- **THEN** it is stored as given and `/login` shows the characters `<b>ACME</b>`

#### Scenario: Accent normalised
- **WHEN** crm's accent is set to `#C2410C`
- **THEN** crm's theme has the accent `#c2410c`

#### Scenario: Accent shorthand refused
- **WHEN** crm's accent is set to `#c40`
- **THEN** it is refused naming `accent`

#### Scenario: Theme emptied
- **WHEN** crm's theme has only a heading and the heading is set to empty
- **THEN** no theme is stored for crm

#### Scenario: Everything overridable by default
- **WHEN** no default theme is stored
- **THEN** clients may override every theme field

#### Scenario: Value kept under a lock
- **WHEN** crm's theme has its own logo and the default stops letting clients override the logo
- **THEN** crm's logo stays stored, and crm's sign-in page shows the default's logo

#### Scenario: Unlocked again
- **WHEN** the default of the case above lets clients override the logo again
- **THEN** crm's sign-in page shows crm's own logo

#### Scenario: Default holding only a lock
- **WHEN** the default theme sets no field and does not let clients override the accent
- **THEN** the default theme stays stored

### Requirement: Theme of a page
Every server-rendered page SHALL show the theme of the client it belongs to, merged field by field over
the default theme: a field the client's theme sets SHALL win where the default lets clients override it,
any other field SHALL be taken from the default theme, and one empty in both SHALL show the built-in
look. A page SHALL belong to the client named by
`client_id` on `/oauth2/authorize`; on `/oauth2/logout`, to the audience of a verified `id_token_hint`,
else to its `client_id`, except a page refusing the hint; on `/login` and `/login/passkey`, to the
`client_id` of an accepted return target whose path is `/oauth2/authorize`; on `/signup`, likewise by its
return target; on the second-factor form, to that of the pending sign-in's return target; on the email
verification form, to that of the pending verification's return target; and on the pages
of a sign-up link, to that of the return target its pending sign-up holds. Any other page, and a page naming no directory
client, SHALL show the default theme. The client SHALL serve only to pick the theme. A page reporting
an internal error, and a page whose themes cannot be read, SHALL be served in the built-in look.

#### Scenario: Client's own heading, default's message
- **WHEN** the default theme has the wordmark `ACME` and the message `Use your company account.`, crm's theme has the heading `Sign in to Sales CRM`, and `/login?return=/oauth2/authorize?client_id=crm` is served
- **THEN** the page shows `Sign in to Sales CRM`, `Use your company account.` and the tab title `Sign in · ACME`

#### Scenario: Locked field
- **WHEN** the default theme has the accent `#0b5cad` and does not let clients override the accent, crm's theme has the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the page and `/theme/{crm}.css` use `#0b5cad`

#### Scenario: Signing in to the profile
- **WHEN** `/login?return=/profile/` is served while the default and crm have themes
- **THEN** the page shows the default theme

#### Scenario: Unknown client
- **WHEN** `/login?return=/oauth2/authorize?client_id=nope` is served
- **THEN** the page shows the default theme

#### Scenario: Second factor
- **WHEN** alice signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/mfa`
- **THEN** `/login/mfa` shows crm's theme

#### Scenario: Email verification
- **WHEN** bob, whose email is not verified, signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/email`
- **THEN** `/login/email` shows crm's theme

#### Scenario: Email verification link
- **WHEN** bob's verification link is opened on a device without his pending verification while crm has a theme
- **THEN** the page shows the default theme

#### Scenario: Return target on another page
- **WHEN** `/password/forgot?return=/oauth2/authorize?client_id=crm` is served while crm has a theme
- **THEN** the page shows the default theme

#### Scenario: Logout by hint
- **WHEN** `/oauth2/logout` carries a valid `id_token_hint` issued to crm and no `client_id`
- **THEN** the sign-out confirmation shows crm's theme

#### Scenario: Database unavailable
- **WHEN** the themes cannot be read while `/login` is served
- **THEN** the page is served in the built-in look

#### Scenario: Sign-up form
- **WHEN** `/signup?return=/oauth2/authorize?client_id=crm…` is served while crm has a theme
- **THEN** the page shows crm's theme

#### Scenario: Sign-up link
- **WHEN** nina opens the sign-up link she requested from `/signup?return=/oauth2/authorize?client_id=crm…`
- **THEN** the confirmation page shows crm's theme

### Requirement: Theme changes audited
Every change of a theme SHALL record one `theme.update` event in the same transaction, targeting the
client for a client's theme and the root folder for the default theme, naming each changed field with its
old and new value, an image by its format, byte size and pixel size, and the fields clients may override
as the list of their names. A change that changes nothing SHALL
record nothing. A theme deleted together with its client SHALL be recorded by the client's deletion event
only. No event SHALL contain image data.

#### Scenario: Accent changed
- **WHEN** carol changes crm's accent from `#0b5cad` to `#c2410c`
- **THEN** a `theme.update` event names carol as actor, targets crm and records the accent `#0b5cad` → `#c2410c`

#### Scenario: Default logo set
- **WHEN** an administrator sets a logo on the default theme
- **THEN** a `theme.update` event targets the root folder and records the logo's format, byte size and pixel size, and no image data

#### Scenario: Override switched off
- **WHEN** an administrator stops letting clients override the logo and the background, all fields having been overridable
- **THEN** a `theme.update` event targets the root folder and records `overridable` from all six field names to `wordmark`, `heading`, `message`, `accent`

#### Scenario: Deleted with its client
- **WHEN** the client crm, which has a theme, is deleted
- **THEN** one `client.delete` event is recorded and no `theme.update` event

#### Scenario: Removing nothing
- **WHEN** crm's logo is removed while crm has none
- **THEN** no event is recorded
