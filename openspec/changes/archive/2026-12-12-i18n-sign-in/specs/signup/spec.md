## ADDED Requirements

### Requirement: Sign-up language
The sign-up email SHALL be written in the language of the sign-up page that requested it. An account
created through sign-up SHALL take as its language the language of the page that created it.

#### Scenario: Sign-up email in German
- **WHEN** nina signs up on a sign-up page rendered in German
- **THEN** the sign-up email's subject and body are German

#### Scenario: Account takes the confirming page's language
- **WHEN** nina confirms her sign-up link on a page rendered in German, and later an approver approves her account
- **THEN** nina's language is `de`, and the mail telling her of the approval is German
