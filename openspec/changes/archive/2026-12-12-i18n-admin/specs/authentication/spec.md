## MODIFIED Requirements

### Requirement: Language of a user
A user SHALL have an optional language, none unless set as stated here. A completed sign-in, the resume
of a remembered sign-in included and a step-up not, in a browser whose language cookie names an offered
language other than the user's SHALL record that language as the user's, in the transaction that makes
the session, leaving the user's update time unchanged and recording no audit event. Neither
`ui_locales` nor `Accept-Language` SHALL set a user's language. A language the user chooses in My profile or in the
admin app SHALL be recorded as the user's the same way, update time unchanged and no audit event.

#### Scenario: Pick remembered at sign-in
- **WHEN** alice, with no language, picks Deutsch on `/login` and completes her sign-in
- **THEN** her language is `de` and her update time is unchanged

#### Scenario: Browser language not stored
- **WHEN** bob, with no language, signs in from a browser sending `Accept-Language: de` without picking
- **THEN** bob has no language

#### Scenario: Step-up stores nothing
- **WHEN** alice, signed in with language `de`, picks English and then confirms a step-up
- **THEN** her language stays `de`

#### Scenario: Chosen in My profile
- **WHEN** bob, with no language, chooses Deutsch in My profile's language menu
- **THEN** his language is `de`, his update time is unchanged, and his next email is German
