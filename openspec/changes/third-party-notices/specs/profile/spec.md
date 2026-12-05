## ADDED Requirements

### Requirement: Attributions link
Every section of the profile app SHALL end with a footer holding in this order a link "Documentation" to
`/docs/`, a link "GitHub" with the GitHub mark to the project's public repository opening in a new
browsing context without opener or referrer, and a link "Attributions" to `/attributions`.

#### Scenario: Footer in My apps
- **WHEN** alice opens `/profile/apps`
- **THEN** the section ends with "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions`
