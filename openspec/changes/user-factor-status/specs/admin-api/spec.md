## MODIFIED Requirements

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and clients.
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether it has a second factor, whether it has a TOTP secret and how many passkeys it has, and never a
factor's secret, identifier, name or key; and a client with its
settings and its principals, each named as a related object, and never its secret or secret hash.
Listings and search results MAY omit a client's principals.

#### Scenario: Children
- **WHEN** an administrator lists the folder `staff/engineering`, which holds the folder `qa` and the user `alice`
- **THEN** the response contains `qa` and `alice`, each with its kind and permissions

#### Scenario: Client returned
- **WHEN** the confidential client `wiki` is requested
- **THEN** the response carries its settings and no secret

#### Scenario: Principals returned
- **WHEN** an administrator holding `read` on the whole directory requests the client `wiki`, listing the folder `staff/engineering` and the group `wiki-editors`
- **THEN** its `principals` are the folder `engineering`, located in the root folder and `staff`, and the group `wiki-editors`, each with its id, kind and permissions

#### Scenario: Unreadable principal unlocated
- **WHEN** carol, holding `read` on `wiki` but not on the group `wiki-editors` it lists, requests `wiki`
- **THEN** `wiki-editors` is named by id, kind and name, with empty permissions and without the folders above it

#### Scenario: Located from the root
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests alice in `staff/engineering`
- **THEN** her folders above are the root folder, `staff` and `engineering`

#### Scenario: Folder above, only the way down
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, lists the children of `staff`
- **THEN** the response contains `engineering` with `read` among its permissions, and no other object

#### Scenario: User awaiting approval
- **WHEN** an administrator requests nina, who awaits approval
- **THEN** the response gives her as not active and with no approval time

#### Scenario: Factors of a user
- **WHEN** carol, holding `read` on walter, who has a TOTP secret and two passkeys, requests walter
- **THEN** the response gives him with a second factor, a TOTP secret and two passkeys, and no passkey's name, id or key

### Requirement: Memberships over the API
`GET /api/groups/{id}/members` SHALL list the group's members, which are users, with each membership's
expiry and note, and with whether each member the caller can read has a TOTP secret and how many
passkeys it has. `POST /api/groups/{id}/members` SHALL add a user as a member, or renew its membership,
under the directory's rules; a readable object that is not a user SHALL be refused with 422 naming
`member_id`. `DELETE /api/groups/{id}/members/{member}` SHALL remove one.
`GET /api/principals/{id}/memberships` SHALL list the memberships of a user, each naming the group, with
expiry and note; for any other kind it SHALL answer 404. Both listings SHALL accept `q`, matching the
entry's name, and, for an entry the caller can read, as search matches it, and `expiring`, keeping entries
with an expiry, and SHALL be paged by the listing cursor, by name, as `{items, next, total}`.

#### Scenario: Memberships of a user
- **WHEN** alice's memberships are requested while she is a member of `engineering`, `eng-admins` until 2027-01-31 and `wiki-editors`
- **THEN** the list is `eng-admins` with its expiry, `engineering` and `wiki-editors`, and with `expiring=1` only `eng-admins`

#### Scenario: Group as member refused
- **WHEN** carol, holding `members` on `wiki-editors` and `read` on `eng-admins`, adds `eng-admins` to `wiki-editors`
- **THEN** the response is 422 naming `member_id`, and nothing changes

#### Scenario: Unreadable group as member
- **WHEN** carol, holding `members` on `wiki-editors` but no `read` on `eng-admins`, adds `eng-admins` to `wiki-editors`
- **THEN** the response is 403, as for an id that names nothing

#### Scenario: Memberships of a group
- **WHEN** an administrator holding `read` on `wiki-editors` requests `GET /api/principals/{wiki-editors}/memberships`
- **THEN** the response is 404

#### Scenario: Filter on an unreadable member
- **WHEN** bob, holding `read` on `wiki-editors` but not on its member uma, whose email is `uma@idp.acmealias.org`, requests its members with `q=uma@idp`
- **THEN** uma is not listed, while `q=uma` lists her

#### Scenario: Factors of members
- **WHEN** an administrator holding `read` on the group `finance` and its members requests its members while walter has a TOTP secret and two passkeys and xena only a TOTP secret
- **THEN** walter is listed with a TOTP secret and two passkeys, and xena with a TOTP secret and none
