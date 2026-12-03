## MODIFIED Requirements

### Requirement: Caller identity
`GET /api/session` SHALL return the caller's id, username, display name and avatar URL, the absolute URL of
the profile app, and the caller's roots: every object targeted by an ACL entry of one of the caller's
principals that does not lie below the target of such an entry that is recursive, each with the folders
above it, from the root down.

#### Scenario: Delegated administrator
- **WHEN** carol holds a recursive `credentials` on `staff/engineering`, a recursive `read` on `staff`, and a non-recursive `members` on the group `wiki-editors`
- **THEN** her roots are `staff` and `wiki-editors`

#### Scenario: Nothing granted
- **WHEN** a user whose principals hold no entry requests `GET /api/session`
- **THEN** the roots are empty

#### Scenario: Roots located
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests `GET /api/session`
- **THEN** his one root is `engineering`, with the root folder and `staff` above it

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and clients.
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active and has a second factor, and a client with its
settings and its principals, each with its id, kind and name and, when the caller can read the principal,
the folders above it, and never its secret or secret hash. Listings and search results MAY omit a client's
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

#### Scenario: Located from the root
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests alice in `staff/engineering`
- **THEN** her folders above are the root folder, `staff` and `engineering`

#### Scenario: Folder above, only the way down
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, lists the children of `staff`
- **THEN** the response contains `engineering` with `read` among its permissions, and no other object

### Requirement: ACLs over the API
`GET /api/objects/{id}/acl` SHALL list the entries applying to the object, each naming its principal, its
permission, whether it is recursive and the object it targets. `POST /api/objects/{id}/acl` SHALL grant
and `DELETE /api/objects/{id}/acl/{entry}` SHALL revoke an entry targeting that object, under the granting
rule. `GET /api/objects/{id}/effective` SHALL return the permissions a user, by default the caller, holds
on the object, the applying entries of that user's principals, and whether the user holds `read` there
without any of those entries giving it.

#### Scenario: Inherited entry listed
- **WHEN** the ACL of `alice` is listed while the group `admins` holds a recursive `admin` on the root folder
- **THEN** the list contains that entry, marked as inherited and naming the root folder as its target

#### Scenario: Why carol may
- **WHEN** an administrator asks for carol's permissions on `alice` while carol holds a recursive `credentials` on `staff/engineering`
- **THEN** the answer is `credentials` and `read`, with that one entry

#### Scenario: Why bob may read staff
- **WHEN** an administrator asks for bob's permissions on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** the answer is `read`, with no entry, and says that `read` is held without an entry giving it

#### Scenario: Revoking through the wrong object
- **WHEN** an entry targeting `staff` is deleted through `/api/objects/{alice}/acl/{entry}`
- **THEN** the response is 404 and the entry remains
