## MODIFIED Requirements

### Requirement: My applications
`GET /api/me/applications` SHALL list the clients that have a launch URL and that the client gate admits
the caller to, each with its client id, name and launch URL, ordered by name. The My apps section SHALL
show each of them as a link to its launch URL, and an empty state when there is none.

#### Scenario: Gate applied
- **WHEN** the client `wiki` lists the group `wiki-editors`, the client `grafana` lists the root folder, both have a launch URL, and alice is not in `wiki-editors`
- **THEN** alice's list contains `grafana` and not `wiki`

#### Scenario: No launch URL
- **WHEN** the client `backup-job` lists the root folder and has no launch URL
- **THEN** no user's list contains `backup-job`

#### Scenario: Follows a move
- **WHEN** the client `wiki` has a launch URL and lists the folder `staff/engineering`, and alice is moved there from `staff/sales`
- **THEN** alice's list contains `wiki`
