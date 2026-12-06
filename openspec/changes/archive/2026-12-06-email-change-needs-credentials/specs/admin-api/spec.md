## MODIFIED Requirements

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a folder's children, a group's members, a user's memberships, an object's audit events | `read` on the object |
| List a principal's ACL entries | `read` on the principal; only entries on targets the caller holds `acl` on are listed |
| Change an object's attributes | `write` on it; for a user, the self-service rule of access-control |
| Change another user's email | in addition, `credentials` on the user |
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
| Approve a user | `write` on the user |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
| Read the sign-in statistics | `admin` held recursively on the root folder |
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |
| Read the default sign-in policy | `read` on the root folder |
| Change the default sign-in policy | `write` on the root folder |
| Read a client's sign-in policy | `read` on the client |
| Change a client's sign-in policy | `write` on the client |
| Set a sign-up folder, on the default or a client | in addition, `create` on that folder (else 422 naming `signup_folder_id`) |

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

#### Scenario: Default sign-in policy by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the default sign-in policy and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Statistics by a delegate
- **WHEN** walter, holding only `read` recursively on the root folder, requests `GET /api/statistics`
- **THEN** the response is 403

#### Scenario: Email change by a delegate with write
- **WHEN** dora, holding `write` but not `credentials` on dave, sends `PATCH /api/objects/{dave}` with a new email
- **THEN** the response is 403 and dave's email is unchanged; the same request changing only his display name succeeds
