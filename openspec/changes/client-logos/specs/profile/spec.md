## MODIFIED Requirements

### Requirement: My applications
`GET /api/me/applications` SHALL list the clients that have a launch URL and that the client gate admits
the caller to, each with its client id, name and launch URL and, when the client has a logo, its logo
URL, ordered by name. A client's login theme SHALL NOT supply its logo. The My apps section SHALL show
each of them as a link to its launch URL with its logo, or a generic application icon when it has none,
and an empty state when there is none.

#### Scenario: Gate applied
- **WHEN** the client `wiki` lists the group `wiki-editors`, the client `grafana` lists the root folder, both have a launch URL, and alice is not in `wiki-editors`
- **THEN** alice's list contains `grafana` and not `wiki`

#### Scenario: No launch URL
- **WHEN** the client `backup-job` lists the root folder and has no launch URL
- **THEN** no user's list contains `backup-job`

#### Scenario: Follows a move
- **WHEN** the client `wiki` has a launch URL and lists the folder `staff/engineering`, and alice is moved there from `staff/sales`
- **THEN** alice's list contains `wiki`

#### Scenario: Client logo, not theme logo
- **WHEN** alice may open `grafana`, which has the built-in logo `grafana`, and `wiki`, which has no logo while its login theme has one
- **THEN** `grafana`'s entry carries `/static/app-logos/grafana.svg` and `wiki`'s carries no logo URL, and My apps shows the generic icon for `wiki`
