## ADDED Requirements

### Requirement: Attributions link
Every section of the profile app SHALL end with a footer holding in this order a link "Documentation" to
`/docs/`, a link "GitHub" with the GitHub mark to the project's public repository opening in a new
browsing context without opener or referrer, and a link "Attributions" to `/attributions`.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer in My apps
- **WHEN** alice opens `/profile/apps`
- **THEN** the section ends with "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions`

#### Scenario: Short section
- **WHEN** alice opens a section whose content is shorter than the window
- **THEN** the footer sits at the bottom of the window, not directly under the content
