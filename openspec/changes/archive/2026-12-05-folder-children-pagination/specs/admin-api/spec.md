## MODIFIED Requirements

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and
clients, users of every state included, paged by the listing cursor as `{items, next, total}`, `limit`
being 1 to 200; objects the caller cannot read SHALL be neither listed nor counted. The listing SHALL be
ordered folders first, then users, groups and clients, each kind by the folded name it is found by (a
user's username, a client's client id), then by id, one cursor continuing across kinds.
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether its email is verified, whether it has a second factor, whether it has a TOTP secret and how many
passkeys it has, and never a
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
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, lists the children of `staff`, which also holds 300 users
- **THEN** the response contains `engineering` with `read` among its permissions and no other object, `next` is `null` and the total is 1

#### Scenario: User awaiting approval
- **WHEN** an administrator requests nina, who awaits approval
- **THEN** the response gives her as not active and with no approval time

#### Scenario: Factors of a user
- **WHEN** carol, holding `read` on walter, who has a TOTP secret and two passkeys, requests walter
- **THEN** the response gives him with a second factor, a TOTP secret and two passkeys, and no passkey's name, id or key

#### Scenario: Unverified email
- **WHEN** an administrator requests dave, whom an administrator created and who has not yet verified his email
- **THEN** the response gives his email as not verified

#### Scenario: Children paged across kinds
- **WHEN** an administrator lists `staff`, holding the folders `engineering` and `sales`, the users `alice`, `bob` and `carol` and the group `staff-all`, with `limit=2`, following `next` each time
- **THEN** the pages are `engineering` and `sales`, then `alice` and `bob`, then `carol` and `staff-all` with `next` `null`, each with the total 6

#### Scenario: Default page of children
- **WHEN** an administrator lists a folder holding 60 users without `after` or `limit`
- **THEN** the response holds the first 50 users by username, a `next` cursor and the total 60

#### Scenario: Inactive children listed
- **WHEN** an administrator lists `staff/engineering`, which holds nina, awaiting approval, and the disabled user dave
- **THEN** nina and dave are among the children

#### Scenario: Child moved between pages
- **WHEN** an administrator requests the next page of `staff` with `after` naming bob, moved to `apps` since the previous page
- **THEN** the response is 400 naming `after`
