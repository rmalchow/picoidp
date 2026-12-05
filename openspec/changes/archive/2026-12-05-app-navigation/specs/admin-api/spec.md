## ADDED Requirements

### Requirement: Caller's applications over the admin API
`GET /api/applications` SHALL return for the caller the list `GET /api/me/applications` returns for the
same user, whatever the caller's roots. It SHALL need no ACL entry.

#### Scenario: Separate admin host
- **WHEN** `IDP_ADMIN_URL` is set and carol, who may open `grafana`, requests `GET /api/applications` on the admin host with her admin session
- **THEN** the response lists `grafana` with its launch URL

#### Scenario: Nothing to administer
- **WHEN** dave, whose principals hold no ACL entry and whom `grafana` admits, requests `GET /api/applications`
- **THEN** the response lists `grafana`
