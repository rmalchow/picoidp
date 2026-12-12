## ADDED Requirements

### Requirement: Theme texts in every language
A theme's wordmark, heading and message SHALL be shown as written, in every page language. Where no theme
sets a heading, the sign-in page's heading SHALL be the catalog's, in the page's language. The built-in
name `PicoIDP` SHALL be the same in every language.

#### Scenario: Custom heading in a German page
- **WHEN** the default theme has the heading `Sign in to ACME` and `/login` is rendered in German
- **THEN** the heading is `Sign in to ACME` and the rest of the page is German

#### Scenario: Built-in heading translated
- **WHEN** no theme sets a heading and `/login` is rendered in German
- **THEN** the heading is the German catalog's sign-in heading, not `Sign in`

#### Scenario: Built-in name
- **WHEN** no theme is stored and `/login` is rendered in German
- **THEN** the top bar's built-in lockup and the page title name `PicoIDP`
