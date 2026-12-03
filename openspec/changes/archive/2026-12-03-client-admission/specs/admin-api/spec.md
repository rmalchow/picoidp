## MODIFIED Requirements

### Requirement: Visibility
An object named in the request path that the caller does not hold `read` on SHALL be answered with 404,
exactly as an object that does not exist. An object the caller holds `read` on, but not the permission
the operation needs, SHALL be answered with 403. An object named in the request body or in a query parameter
that does not exist, that the caller cannot read, or on which the caller lacks the permission the
operation needs, SHALL be answered with 403 in all three cases. Listings and search results SHALL contain
only objects the caller can read, except the relations that `read` on an object shows (a group's members,
a principal's direct and nested memberships, a client's principals) and the principals and targets
of the ACL entries that `acl` on an object shows. Every object in a response SHALL carry the caller's
effective permissions on it, which MAY be empty for an object the caller has just created.

#### Scenario: Outside the delegation
- **WHEN** carol, holding entries only below `staff`, requests `GET /api/objects/{id}` for the folder `apps`
- **THEN** the response is 404, as for an id that names nothing

#### Scenario: Readable but not deletable
- **WHEN** carol holds `credentials` on alice and requests `DELETE /api/objects/{alice}`
- **THEN** the response is 403 and alice remains

#### Scenario: Unreadable object in a query parameter
- **WHEN** carol, holding `acl` on alice, requests `GET /api/objects/{alice}/effective?user={id}` for a user she cannot read
- **THEN** the response is 403, as for an id that names nothing

#### Scenario: Permissions in a listing
- **WHEN** carol, holding a recursive `credentials` on `staff/engineering`, lists that folder's children
- **THEN** every user in it carries the permissions `credentials` and `read`

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a folder's children, a group's members, a principal's memberships, an object's audit events | `read` on the object |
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

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and clients.
`GET /api/objects/{id}` SHALL return the object's attributes and the readable folders above it, from the
root down. A user SHALL be returned with whether the user is active and has a second factor, and a client
with its settings and its principals, each with its id, kind and name and, when the caller can read the
principal, the readable folders above it, and never its secret or secret hash. Listings and search results MAY omit a client's
principals.

#### Scenario: Children
- **WHEN** an administrator lists the folder `staff/engineering`, which holds the folder `qa` and the user `alice`
- **THEN** the response contains `qa` and `alice`, each with its kind and permissions

#### Scenario: Client returned
- **WHEN** the confidential client `wiki` is requested
- **THEN** the response carries its settings and no secret

#### Scenario: Principals returned
- **WHEN** the client `wiki`, listing the folder `staff/engineering` and the group `wiki-editors`, is requested
- **THEN** its `principals` are the folder `engineering`, with the root folder and `staff` above it, and the group `wiki-editors`, each with its id and kind

#### Scenario: Unreadable principal unlocated
- **WHEN** carol, holding `read` on `wiki` but not on the group `wiki-editors` it lists, requests `wiki`
- **THEN** `wiki-editors` is named by id, kind and name, without the folders above it

### Requirement: Client administration
Creating a confidential client and `POST /api/clients/{id}/secret` SHALL return the client's new secret
in that response only; rotating the secret of a public client SHALL be refused with 409.
`POST /api/clients/{id}/principals` SHALL add the user, group or folder the body names to the client's
principals, changing nothing when it is already listed; a client named as principal SHALL be answered with
422. `DELETE /api/clients/{id}/principals/{principal}` SHALL remove one principal, and SHALL be answered
with 404 when it is not listed. Both SHALL answer with the client.

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on `wiki` rotates its secret
- **THEN** the response carries the new secret, and a later `GET` of `wiki` does not

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` and `read` on `staff/engineering` posts `{"principal_id": "<staff/engineering>"}` to `/api/clients/{wiki}/principals`
- **THEN** the response is 200 and its `principals` contain `staff/engineering` with kind `folder`

#### Scenario: Added twice
- **WHEN** `wiki` lists `wiki-editors` and an administrator holding `write` on `wiki` and `read` on `wiki-editors` adds it again
- **THEN** the response is 200, `wiki` lists `wiki-editors` once, and no event is recorded

#### Scenario: Unreadable principal removed
- **WHEN** `wiki` lists `wiki-editors`, and an administrator holding `write` on `wiki` but not `read` on `wiki-editors` deletes `/api/clients/{wiki}/principals/{wiki-editors}`
- **THEN** the response is 200 and `wiki` no longer lists `wiki-editors`

#### Scenario: Concurrent edits kept
- **WHEN** `wiki` lists `wiki-editors`, one administrator adds `staff/engineering` and another, from an earlier read, removes `wiki-editors`
- **THEN** `wiki` lists exactly `staff/engineering`

#### Scenario: Removing an unlisted principal
- **WHEN** `wiki` does not list carol and an administrator holding `write` on `wiki` deletes `/api/clients/{wiki}/principals/{carol}`
- **THEN** the response is 404

#### Scenario: Client as principal
- **WHEN** an administrator holding `write` on `wiki` and `read` on the client `crm` adds `crm` to the principals of `wiki`
- **THEN** the response is 422 naming `principal_id`, and `wiki` is unchanged
