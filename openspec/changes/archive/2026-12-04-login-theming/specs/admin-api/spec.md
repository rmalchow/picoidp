## ADDED Requirements

### Requirement: Theme administration
`GET /api/theme` SHALL return the default theme and `GET /api/clients/{id}/theme` the client's theme: its
own values, empty or `null` where it inherits, with a URL and content type for each stored image, and its
last change. `PATCH` of either SHALL change the texts and the accent the body names, an empty string
making a field inherit again; a field set to `null` SHALL be refused with 400 naming it. `PUT` of `…/logo` or `…/background` under
either SHALL take the image as the request body, declared by its content type, and set it under the theme
image rules, reading the body only after the caller's permission has been checked; `DELETE` SHALL remove
it. A body over 2 MiB SHALL be refused with 413 and a value or image the
rules refuse with 422, each naming the field. Every write SHALL answer with the resulting theme. A path id
that names no client SHALL be answered with 404.

#### Scenario: Client theme read
- **WHEN** an administrator holding `read` on crm requests `GET /api/clients/{crm}/theme` while crm's theme sets only the heading `Sign in to Sales CRM`
- **THEN** the response holds that heading, empty wordmark, message and accent, and `null` logo and background

#### Scenario: Field made to inherit
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"accent": ""}`
- **THEN** crm's sign-in page shows the default theme's accent

#### Scenario: Null refused
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"heading": null}`
- **THEN** the response is 400 naming `heading`, and crm's theme is unchanged

#### Scenario: Upload without permission
- **WHEN** carol, holding `read` but not `write` on crm, puts a 2 MiB PNG to `/api/clients/{crm}/theme/logo`
- **THEN** the response is 403 and crm's logo is unchanged

#### Scenario: Logo uploaded
- **WHEN** an administrator holding `write` on the root folder puts a PNG with `Content-Type: image/png` to `/api/theme/logo`
- **THEN** the response is 200 and its `logo.url` serves the stored logo

#### Scenario: Upload too large
- **WHEN** a 3 MiB JPEG is put to `/api/clients/{crm}/theme/background`
- **THEN** the response is 413 naming `background`, and crm's background is unchanged

#### Scenario: Not a client
- **WHEN** an administrator holding `admin` on the root folder requests `GET /api/clients/{alice}/theme` for the user alice
- **THEN** the response is 404

## MODIFIED Requirements

### Requirement: Admin API conventions
The admin API SHALL be every endpoint under `/api/` other than `/api/me/…`. Its responses SHALL be JSON
with `Cache-Control: no-store`; errors SHALL carry a machine-readable code and, for a refused value, the
field name. A request without a caller SHALL be answered with 401. A request with a method other than GET,
HEAD or OPTIONS SHALL be refused with 403 when the browser marks it as cross-origin, same-site included. A
request body SHALL be accepted only as `application/json`, except an image upload, accepted only as
`image/png`, `image/jpeg` or `image/webp`; any other SHALL be refused with 415, and a JSON body with an
unknown field SHALL be refused. A query parameter or body field whose value is malformed or out of range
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

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a folder's children, a group's members, a user's memberships, an object's audit events | `read` on the object |
| List a principal's ACL entries | `read` on the principal; only entries on targets the caller holds `acl` on are listed |
| Change an object's attributes | `write` on it; for a user, the self-service rule of access-control |
| Add a principal to a client | `write` on the client and `read` on the principal |
| Remove a principal from a client | `write` on the client |
| Create an object | `create` on the folder |
| Delete an object | `delete` on it |
| Move an object | `admin` on it, held recursively when it is a folder, and `create` on the destination folder |
| Add a member | `members` on the group and `read` on the member |
| Remove a member | `members` on the group |
| List an object's ACL entries, or a user's permissions on it with the entries granting them | `acl` on the object, and `read` on that user unless it is the caller |
| Grant or revoke an ACL entry | the granting rule of access-control |
| Send a password reset, remove a user's second factors | `credentials` on the user |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |

#### Scenario: Move without recursive admin
- **WHEN** frank holds a non-recursive `admin` on the folder `tools` in the root folder and a recursive `admin` on `apps`, and moves `tools` into `apps`
- **THEN** the move is refused with 403 and `tools` stays where it was

#### Scenario: Move with both
- **WHEN** frank holds a recursive `admin` on `staff/engineering` and `create` on `apps`, and moves the user `alice` from `staff/engineering` to `apps`
- **THEN** `alice` is in `apps`

#### Scenario: Member not readable
- **WHEN** bob holds `members` on `wiki-editors` but not `read` on `alice`, and adds `alice` to it
- **THEN** the request is refused with 403, as for an id that names nothing

#### Scenario: Principal not readable
- **WHEN** bob holds `write` on `wiki` but not `read` on the folder `staff/engineering`, and adds it to the principals of `wiki`
- **THEN** the request is refused with 403 and `wiki` is unchanged

#### Scenario: Root folder admitted by a write-only owner
- **WHEN** bob holds only `write` on the client `wiki` in the root folder, and adds the root folder to the principals of `wiki`
- **THEN** `wiki` lists the root folder as its principal

#### Scenario: Default theme by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the default theme and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Client theme by its owner
- **WHEN** bob holds only `write` on the client `wiki` and sets wiki's accent to `#0b5cad`
- **THEN** wiki's theme has that accent

#### Scenario: Unreadable client's theme
- **WHEN** carol, who cannot read crm, requests `PATCH /api/clients/{crm}/theme`
- **THEN** the response is 404, as for an id that names nothing
