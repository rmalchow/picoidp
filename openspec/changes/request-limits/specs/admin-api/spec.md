## MODIFIED Requirements

### Requirement: Admin API conventions
The admin API SHALL be every endpoint under `/api/` other than `/api/me/…`. Its responses SHALL be JSON
with `Cache-Control: no-store`; errors SHALL carry a machine-readable code and, for a refused value, the
field name. A request without a caller SHALL be answered with 401. A request with a method other than GET,
HEAD or OPTIONS SHALL be refused with 403 when the browser marks it as cross-origin, same-site included. A
request body SHALL be accepted only as `application/json`, except an image upload, accepted only as
`image/png`, `image/jpeg` or `image/webp`; any other SHALL be refused with 415, and a JSON body with an
unknown field SHALL be refused. A JSON body SHALL be at most 64 KiB, read no further, and a larger one
SHALL be refused with 413; an image body SHALL be bounded by its own rules. A query parameter or body field whose value is malformed or out of range
SHALL be refused with 400. Every write SHALL be recorded in the audit trail with the caller as actor,
in the same transaction.

#### Scenario: No caller
- **WHEN** `GET /api/folders/{root}/children` arrives without a session
- **THEN** the response is 401 with a JSON error

#### Scenario: Write from the base host's pages
- **WHEN** `DELETE /api/objects/{id}` arrives on the admin host with a valid admin session and `Sec-Fetch-Site: same-site`
- **THEN** it is refused with 403 and nothing changes

#### Scenario: Write audited
- **WHEN** carol renames the group `wiki-editors` through `PATCH /api/objects/{id}`
- **THEN** a `group.update` event names carol as actor

#### Scenario: Image as a form
- **WHEN** a logo is put to `/api/theme/logo` as `multipart/form-data`
- **THEN** it is refused with 415 and the theme is unchanged

#### Scenario: Oversized JSON body
- **WHEN** `PATCH /api/objects/{id}` arrives with a JSON body of 100 KiB
- **THEN** it is refused with 413 and the object is unchanged
