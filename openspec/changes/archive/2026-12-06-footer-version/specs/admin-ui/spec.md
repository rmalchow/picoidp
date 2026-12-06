## MODIFIED Requirements

### Requirement: Attributions link
Every view of the admin app SHALL end, in the content column, with a footer holding in this order
"PicoIDP" followed by the server's version, a link
"Documentation" to the documentation site on the base host, a link "GitHub" with the GitHub mark to the
project's public repository opening in a new browsing context without opener or referrer, and a link
"Attributions" to `/attributions` on the app's own host.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and an administrator opens any view of the admin app on a server whose version is `v0.2.1`
- **THEN** the view ends with "PicoIDP v0.2.1", "Documentation" linking `/docs/` on the base host, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions` on the admin host

#### Scenario: Long view
- **WHEN** an administrator opens a view longer than the window, such as the audit log
- **THEN** the footer follows the end of the content and is seen only after scrolling down
