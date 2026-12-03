## MODIFIED Requirements

### Requirement: Visibility
An object named in the request path that the caller does not hold `read` on SHALL be answered with 404,
exactly as an object that does not exist. An object the caller holds `read` on, but not the permission
the operation needs, SHALL be answered with 403. An object named in the request body or in a query parameter
that does not exist, that the caller cannot read, or on which the caller lacks the permission the
operation needs, SHALL be answered with 403 in all three cases. Listings and search results SHALL contain
only objects the caller can read, except the relations that `read` on an object shows (a group's members,
a user's memberships, a client's principals) and the principals and targets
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

### Requirement: Memberships over the API
`GET /api/groups/{id}/members` SHALL list the group's members with each membership's expiry and note.
`POST /api/groups/{id}/members` SHALL add a user as a member, or renew its membership, under the directory's
rules; a readable object that is not a user SHALL be refused with 422 naming `member_id`.
`DELETE /api/groups/{id}/members/{member}` SHALL remove one. `GET /api/principals/{id}/memberships` SHALL
list the memberships of a user, each naming the group, with expiry and note; for any other kind it SHALL
answer 404.

#### Scenario: Memberships of a user
- **WHEN** `alice` is a member of `eng-admins` until 2027-01-31 and of `oncall`, and alice's memberships are requested
- **THEN** the response lists `eng-admins` with that expiry and `oncall` without one, and nothing else

#### Scenario: Group as member refused
- **WHEN** carol, holding `members` on `wiki-editors` and `read` on `eng-admins`, adds `eng-admins` to `wiki-editors`
- **THEN** the response is 422 naming `member_id`, and nothing changes

#### Scenario: Unreadable group as member
- **WHEN** carol, holding `members` on `wiki-editors` but no `read` on `eng-admins`, adds `eng-admins` to `wiki-editors`
- **THEN** the response is 403, as for an id that names nothing

#### Scenario: Memberships of a group
- **WHEN** an administrator holding `read` on `wiki-editors` requests `GET /api/principals/{wiki-editors}/memberships`
- **THEN** the response is 404
