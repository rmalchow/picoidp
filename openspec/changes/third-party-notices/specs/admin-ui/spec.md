## ADDED Requirements

### Requirement: Attributions link
Every view of the admin app SHALL end with a footer holding a link "Attributions" to `/attributions` on
the app's own host, in the content column.

#### Scenario: Footer on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and an administrator opens any view of the admin app
- **THEN** the view ends with "Attributions", linking `/attributions` on the admin host
