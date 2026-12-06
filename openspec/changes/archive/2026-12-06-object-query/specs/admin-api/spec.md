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
- **WHEN** `GET /api/search?parent={root}` arrives without a session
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

### Requirement: Visibility
An object named in the request path that the caller does not hold `read` on SHALL be answered with 404,
exactly as an object that does not exist. An object the caller holds `read` on, but not the permission
the operation needs, SHALL be answered with 403. An object named in the request body or in a query parameter
that does not exist, that the caller cannot read, or on which the caller lacks the permission the
operation needs, SHALL be answered with 403 in all three cases. Listings and search results SHALL contain
only objects the caller can read, except the principals and targets of the ACL entries that `acl` on an
object shows. A relation listing (a group's members, a user's memberships, a client's principals) SHALL
list every row of the relation that matches its filters, readable related object or not, and SHALL name each related object by id and kind only, never by its name
or attributes, whether the caller can read it or not; a relation row is not an object and SHALL carry no
permissions. Every object in a response SHALL carry the caller's effective permissions on it, which MAY be
empty for an object the caller has just created or cannot read. A related object rendered as an object —
an ACL entry's principal or target, an audit event's target or actor — SHALL carry its kind and those
permissions, and, only when the caller can read it, the readable folders above it and its listed
attributes, as the Search requirement names them; one the caller cannot read SHALL be named by id, kind and name only. An audit event's detail is
recorded data, not a related object.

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
- **WHEN** carol, holding a recursive `credentials` on `staff/engineering`, lists the objects in that folder
- **THEN** every user in it carries the permissions `credentials` and `read`

#### Scenario: Unreadable member
- **WHEN** bob, holding `read` and `members` on `wiki-editors` and nothing on `staff/hr`, lists its members, among them `uma` in `staff/hr`
- **THEN** uma's membership row names her by id only, and nothing in the response carries her name, email or folders, nor the membership's note

#### Scenario: Unreadable principal in a search
- **WHEN** carol, holding `read` on `wiki` but not on the group `wiki-editors` it lists, requests `GET /api/search?principal_of={wiki}`
- **THEN** `wiki-editors` is neither listed nor counted in the search's total

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a group's members, a user's memberships, a client's principals, an object's audit events | `read` on the object |
| Search narrowed to a folder, a folder's children, a group's members, a user's groups or a client's principals | `read` on that folder, group, user or client |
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
| Send a sign-in, remove a user's second factors, delete another user's password | `credentials` on the user |
| Approve a user | `write` on the user |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
| Read the sign-in statistics | `admin` held recursively on the root folder |
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |
| Read the sign-in setting | `read` on the root folder |
| Change the sign-in setting | `write` on the root folder |
| Set a sign-up folder | in addition, `create` on that folder (else 422 naming `signup_folder_id`) |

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

#### Scenario: Sign-in setting by a delegate
- **WHEN** carol, holding entries only below `staff`, reads the sign-in setting and then patches it
- **THEN** the read succeeds and the patch is refused with 403

#### Scenario: Statistics by a delegate
- **WHEN** walter, holding only `read` recursively on the root folder, requests `GET /api/statistics`
- **THEN** the response is 403

#### Scenario: Email change by a delegate with write
- **WHEN** dora, holding `write` but not `credentials` on dave, sends `PATCH /api/objects/{dave}` with a new email
- **THEN** the response is 403 and dave's email is unchanged; the same request changing only his display name succeeds

#### Scenario: Members of an unreadable group
- **WHEN** carol, who cannot read the group `finance-team`, requests `GET /api/search?member_of={finance-team}`
- **THEN** the response is 403, as for an id that names nothing

### Requirement: Browsing
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether its email is verified, whether it has a second factor, whether it has a TOTP secret and how many
passkeys it has, and never a
factor's secret, identifier, name or key; and a client with its
settings, and never its principals, its secret or its secret hash. A folder's contents SHALL be listed
through the search, a client's principals through their listing.

#### Scenario: Client returned
- **WHEN** the confidential client `wiki` is requested
- **THEN** the response carries its settings and no secret

#### Scenario: Located from the root
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests alice in `staff/engineering`
- **THEN** her folders above are the root folder, `staff` and `engineering`

#### Scenario: User awaiting approval
- **WHEN** an administrator requests nina, who awaits approval
- **THEN** the response gives her as not active and with no approval time

#### Scenario: Factors of a user
- **WHEN** carol, holding `read` on walter, who has a TOTP secret and two passkeys, requests walter
- **THEN** the response gives him with a second factor, a TOTP secret and two passkeys, and no passkey's name, id or key

#### Scenario: Unverified email
- **WHEN** an administrator requests dave, whom an administrator created and who has not yet verified his email
- **THEN** the response gives his email as not verified

#### Scenario: No children endpoint
- **WHEN** `GET /api/folders/{staff}/children` is requested by an administrator
- **THEN** the response is 404

### Requirement: Memberships over the API
`GET /api/groups/{id}/members` SHALL list the group's memberships that have not expired, and
`GET /api/principals/{id}/memberships` those of a user, for any other kind answering 404. Each SHALL list membership rows, each with the
membership's id, its group's id, its member's id, its expiry, when it was added and, only when the caller can
read the row's other side, its note, newest first,
paged by the listing cursor with `after` naming a membership, as `{items, next, total}`; `expiring=1` SHALL
keep rows with an expiry, and `q` SHALL keep rows whose other side the caller can read and that matches it as
search matches it. `POST /api/groups/{id}/members` SHALL add a user as a member, or renew its membership,
under the directory's rules; a readable object that is not a user SHALL be refused with 422 naming
`member_id`. `DELETE /api/groups/{id}/members/{member}` SHALL remove one.

#### Scenario: Memberships of a user
- **WHEN** alice's memberships are requested while she was added to `engineering`, then to `eng-admins` until 2027-01-31, then to `wiki-editors`
- **THEN** the rows name `wiki-editors`, `eng-admins` with its expiry, and `engineering`, in that order, and with `expiring=1` only `eng-admins`

#### Scenario: Expired membership not listed
- **WHEN** alice's membership in `oncall` expired yesterday and the purge job has not run yet, and alice's memberships are requested
- **THEN** no row names `oncall`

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
- **WHEN** bob, holding `read` on `wiki-editors` but not on its member uma, requests its members with `q=uma`
- **THEN** uma's row is not returned

#### Scenario: Unreadable member removed
- **WHEN** bob, holding `members` on `wiki-editors` but not `read` on its member uma, deletes `/api/groups/{wiki-editors}/members/{uma}` with the id from her row
- **THEN** uma is no longer a member of `wiki-editors`

### Requirement: Client administration
Creating a confidential client and `POST /api/clients/{id}/secret` SHALL return the client's new secret
in that response only; rotating the secret of a public client SHALL be refused with 409.
A client SHALL carry `send_groups`, whether it sends the groups claim, true unless created with `false`.
`GET /api/clients/{id}/principals` SHALL list the client's principals as rows, each with the principal's
id and kind and when it was added, newest first, paged by the listing cursor with `after` naming a
principal, as `{items, next, total}`; `kind`, repeatable, SHALL keep principals of those kinds, and `q`
SHALL keep principals the caller can read that match it as search matches them.
`POST /api/clients/{id}/principals` SHALL add the user, group or folder the body names to the client's
principals, changing nothing when it is already listed; a client named as principal SHALL be answered with
422. `DELETE /api/clients/{id}/principals/{principal}` SHALL remove one principal, and SHALL be answered
with 404 when it is not listed. Both SHALL answer with the client.

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on `wiki` rotates its secret
- **THEN** the response carries the new secret, and a later `GET` of `wiki` does not

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` and `read` on `staff/engineering` posts `{"principal_id": "<staff/engineering>"}` to `/api/clients/{wiki}/principals`
- **THEN** the response is 200, and `GET /api/clients/{wiki}/principals` lists a row naming `staff/engineering` with kind `folder`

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

#### Scenario: Principals listed, readable or not
- **WHEN** carol, holding `read` on `wiki` and on `staff/engineering` but not on the group `wiki-editors`, requests `GET /api/clients/{wiki}/principals` while `wiki` lists both, `wiki-editors` added last
- **THEN** the rows are `wiki-editors` with kind `group`, then `staff/engineering` with kind `folder`, the total is 2, and no name is returned

#### Scenario: Principals filtered by text
- **WHEN** carol, as above, requests `GET /api/clients/{wiki}/principals?q=edit`
- **THEN** no row is returned, since the only matching principal is one she cannot read

#### Scenario: Groups sent by default
- **WHEN** an administrator creates the client `crm` without naming `send_groups`
- **THEN** `GET` of `crm` answers `"send_groups": true`

### Requirement: Search
`GET /api/search` SHALL list the folders, users, groups and clients on which the caller holds
`permission`, `read` when it is not given, each with the readable folders above it and its listed
attributes (name; a user's display name, email, email verification, state, avatar and second factors; a
group's description; a client's display name, launch URL and logo), as a listing paged by
the listing cursor, `{items, next, total}`, `limit` being 0 to 200, 0 returning only the total. Objects
outside that SHALL be neither listed nor counted; a caller who holds no ACL entry SHALL find nothing; the
built-in admin client SHALL be neither listed nor counted. Every given parameter SHALL narrow the listing,
and all of them SHALL be combinable:

- `kind`, repeatable: objects of the named kinds;
- `id`, repeatable, at most 100 times: the objects with those ids;
- `q`, at most 100 characters: objects whose folder name, username, user's display name, group name,
  group description, client id or client display name contains `q`, or whose email starts with `q`,
  compared case-insensitively under the directory's case folding, with `%` and `_` matched literally;
- `under`: objects below the folder it names;
- `parent`: the folder's direct children, its folders and the users, groups and clients in it;
- `member_of`: the users who are currently members of the group it names;
- `member`: the groups of which the user it names is currently a member;
- `principal_of`: the principals the client it names lists;
- users SHALL be active ones unless `inactive=1`, and only those awaiting approval with `awaiting=1`,
  whatever `inactive` says; neither SHALL narrow other kinds.

No parameter SHALL imply a kind.

Without `q`, the listing SHALL be ordered folders first, then users, groups and clients, each kind by the
folded name it is found by (a user's username, a client's client id), then by id. With `q`, it SHALL be
ordered by an exact match of the name first, then names starting with `q`, then emails starting with
`q`, then display names starting with `q`, then other matches, then by that name, the kind in the same
order, and id. One cursor SHALL continue across kinds. An object named by `under`, `parent`, `member_of`,
`member` or `principal_of` that does not exist, that the caller cannot read, or that is not of the kind
the parameter names (a folder, a folder, a group, a user, a client) SHALL be refused with 403 in all
three cases. A parameter other than `kind` and `id` given more than once, and a value out of range, SHALL
be refused with 400.

#### Scenario: By email
- **WHEN** an administrator searches for `Alice@Example`
- **THEN** the user with the email `alice@example.org` is among the results

#### Scenario: Wildcards literal
- **WHEN** an administrator searches for `a%`
- **THEN** only objects whose names contain `a%` are returned

#### Scenario: Name prefix first
- **WHEN** an administrator searches for `ali` while `zed` has the email `ali@example.org` and `alice` exists
- **THEN** `alice` comes before `zed`

#### Scenario: Email domain not matched
- **WHEN** an administrator searches for `ali` while `admin` has the email `admin@acmealias.org`
- **THEN** `admin` is not among the results

#### Scenario: Paged list of a delegated administrator
- **WHEN** bob, whose only entries are recursive ones on `staff/engineering`, holding 8 users in a directory of 25, requests `GET /api/search?kind=user&limit=5`
- **THEN** the response holds 5 users of `staff/engineering`, a cursor, and the number 8, and the page its cursor leads to holds the other 3 and no cursor

#### Scenario: By display name
- **WHEN** an administrator searches for `smith` while alice's display name is `Alice Smith`
- **THEN** alice is among the results

#### Scenario: Only groups with members
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins` and `read` on every group, requests `GET /api/search?kind=group&permission=members`
- **THEN** the response holds exactly `engineering` and `eng-admins`

#### Scenario: Unreadable folder as filter
- **WHEN** carol, who cannot read `finance`, requests `GET /api/search?kind=user&under={finance}`
- **THEN** the response is 403

#### Scenario: Awaiting approval only
- **WHEN** an administrator requests `GET /api/search?kind=user&awaiting=1` while nina awaits approval and yusuf has expired
- **THEN** the response holds nina and not yusuf

#### Scenario: Awaiting hidden by default
- **WHEN** an administrator requests `GET /api/search?kind=user` while nina awaits approval
- **THEN** nina is not among the results

#### Scenario: Awaiting without inactive
- **WHEN** an administrator requests `GET /api/search?kind=user&awaiting=1&inactive=0` while nina awaits approval
- **THEN** the response holds nina

#### Scenario: Awaiting leaves other kinds
- **WHEN** an administrator requests `GET /api/search?kind=user&kind=group&awaiting=1` while nina awaits approval and alice is active
- **THEN** the response holds nina and every group, and not alice

#### Scenario: Children
- **WHEN** an administrator requests `GET /api/search?parent={staff/engineering}`, which holds the folder `qa` and the user `alice`
- **THEN** the response contains `qa` and `alice`, each with its kind and permissions

#### Scenario: Children paged across kinds
- **WHEN** an administrator requests `GET /api/search?parent={staff}&limit=2`, `staff` holding the folders `engineering` and `sales`, the users `alice`, `bob` and `carol` and the group `staff-all`, following `next` each time
- **THEN** the pages are `engineering` and `sales`, then `alice` and `bob`, then `carol` and `staff-all` with `next` `null`, each with the total 6

#### Scenario: Default page
- **WHEN** an administrator requests `GET /api/search?parent={id}` for a folder holding 60 users, without `after` or `limit`
- **THEN** the response holds the first 50 users by username, a `next` cursor and the total 60

#### Scenario: Inactive children listed
- **WHEN** an administrator requests `GET /api/search?parent={staff/engineering}&inactive=1`, the folder holding nina, awaiting approval, and the disabled user dave
- **THEN** nina and dave are among the results

#### Scenario: Folder above, only the way down
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests `GET /api/search?parent={staff}`, `staff` also holding 300 users
- **THEN** the response contains `engineering` with `read` among its permissions and no other object, `next` is `null` and the total is 1

#### Scenario: Child moved between pages
- **WHEN** an administrator requests the next page of `GET /api/search?parent={staff}` with `after` naming bob, moved to `apps` since the previous page
- **THEN** the response is 400 naming `after`

#### Scenario: Every kind paged
- **WHEN** an administrator requests `GET /api/search?q=ali&limit=1` while the folder `ali`, the user `alice` and the user `zed` with the email `ali@example.org` exist, following `next` each time
- **THEN** the pages hold `ali`, then `alice`, then `zed`, each with the total 3

#### Scenario: Members in a folder
- **WHEN** an administrator requests `GET /api/search?member_of={wiki-editors}&parent={staff/engineering}` while alice in `staff/engineering` and zoe in `contractors` are members of `wiki-editors`
- **THEN** the response holds alice and not zoe

#### Scenario: Inactive members only on request
- **WHEN** an administrator requests `GET /api/search?member_of={wiki-editors}` while its members are alice and the disabled user dave, and then adds `inactive=1`
- **THEN** the first response holds alice only, the second alice and dave

#### Scenario: Groups of a user
- **WHEN** an administrator requests `GET /api/search?member={alice}` while alice is a member of `eng-admins` and `oncall`, and her membership in `wiki-editors` expired yesterday
- **THEN** the response holds exactly `eng-admins` and `oncall`

#### Scenario: Principals of a client
- **WHEN** an administrator requests `GET /api/search?principal_of={wiki}&kind=group&q=edit` while `wiki` lists `staff/engineering`, `wiki-editors` and `alice`
- **THEN** the response holds exactly `wiki-editors`

#### Scenario: Writable users below a folder
- **WHEN** carol, holding a recursive `write` on `staff` and a recursive `read` on the root folder, requests `GET /api/search?kind=user&permission=write&under={root}`
- **THEN** the response holds the active users in `staff` and below, and no other user

#### Scenario: Objects by id
- **WHEN** bob, holding entries only on `staff/engineering`, requests `GET /api/search?id={alice}&id={uma}&id={x}&inactive=1`, uma being in `staff/hr` and x naming nothing
- **THEN** the response holds alice only, with the total 1

#### Scenario: Wrong kind as filter
- **WHEN** an administrator requests `GET /api/search?member_of={alice}`
- **THEN** the response is 403

#### Scenario: Filter given twice
- **WHEN** an administrator requests `GET /api/search?parent={staff}&parent={apps}`
- **THEN** the response is 400 naming `parent`

#### Scenario: Listed attributes only
- **WHEN** an administrator requests `GET /api/search?kind=client&q=wiki`
- **THEN** `wiki` is listed with its client id, display name, launch URL and logo, and without its redirect URIs, grant types or token lifetimes, which `GET /api/objects/{wiki}` returns

