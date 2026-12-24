## ADDED Requirements

### Requirement: Folder description over the API
A folder object SHALL carry `description`, empty when unset, as a group object does. `POST
/api/folders/{id}/folders` SHALL accept a `description`, and `PATCH /api/objects/{id}` on a folder SHALL
change it when the body names it, each under the directory's description rule, refusals answered as for a
group. In search, a folder's description SHALL be listed among its attributes and matched by `q`, as a
group's description is.

#### Scenario: Folder patched with a description
- **WHEN** an administrator holding `write` on the folder `signups` patches `{"description": "Waiting for approval"}`
- **THEN** the response is the folder with that description

#### Scenario: Search matches a folder's description
- **WHEN** a caller holding `read` on `people` searches for `approval`, and `signups` has the description "Waiting for approval"
- **THEN** the listing contains `signups`, with its description among its attributes
