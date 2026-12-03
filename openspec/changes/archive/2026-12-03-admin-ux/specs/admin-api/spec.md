## MODIFIED Requirements

### Requirement: Visibility
An object named in the request path that the caller does not hold `read` on SHALL be answered with 404,
exactly as an object that does not exist. An object the caller holds `read` on, but not the permission
the operation needs, SHALL be answered with 403. An object named in the request body or in a query parameter
that does not exist, that the caller cannot read, or on which the caller lacks the permission the
operation needs, SHALL be answered with 403 in all three cases. Listings and search results SHALL contain
only objects the caller can read, except the relations that `read` on an object shows (a group's members,
a user's memberships, a client's principals) and the principals and targets
of the ACL entries that `acl` on an object shows. Every object in a response, related objects included,
SHALL carry the caller's effective permissions on it, which MAY be empty for an object the caller has just
created or cannot read. A related object SHALL carry its kind, and, only when the caller can read it, the
readable folders above it and its displayed attributes (a user's email, display name, avatar and state, a
group's description, a client's display name); one the caller cannot read SHALL be named by id, kind and
name only. An audit event's detail is recorded data, not a related object.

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

#### Scenario: Unreadable member
- **WHEN** bob, holding `read` and `members` on `wiki-editors` and nothing on `staff/hr`, lists its members, among them `uma` in `staff/hr`
- **THEN** `uma` carries her id, kind and name, empty permissions, and neither email nor folders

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

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and clients.
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active and has a second factor, and a client with its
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

### Requirement: Memberships over the API
`GET /api/groups/{id}/members` SHALL list the group's members, which are users, with each membership's
expiry and note. `POST /api/groups/{id}/members` SHALL add a user as a member, or renew its membership,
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

### Requirement: ACLs over the API
`GET /api/objects/{id}/acl` SHALL list the entries applying to the object, each naming its principal, its
permission, whether it is recursive and the object it targets. `GET /api/principals/{id}/acl` SHALL list
the entries naming a user, group or folder as principal whose target the caller holds `acl` on, by target
path, each naming its target; with `scope=all` it SHALL also list, under the same condition, the entries
naming any group or folder the object stands for — for a user its principals under access-control other
than itself, for a group or folder the folders above it — each naming
that principal as the one it is held through. `POST /api/objects/{id}/acl` SHALL grant and
`DELETE /api/objects/{id}/acl/{entry}` SHALL revoke an entry targeting that object, under the granting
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

#### Scenario: Entries of a principal outside the delegation
- **WHEN** carol, holding `acl` recursively on `staff` only, requests `GET /api/principals/{eng-admins}/acl` while `eng-admins` holds `read` on `staff` and `admin` on the root folder
- **THEN** the list contains the entry on `staff`, carrying carol's permissions on `staff`, and not the entry on the root folder

#### Scenario: Held through a group
- **WHEN** an administrator requests `GET /api/principals/{bob}/acl?scope=all` while bob is a direct member of `eng-admins`, which holds `write` and `credentials` recursively on `staff/engineering`, and no entry names bob
- **THEN** the list contains both entries, each held through `eng-admins`, and the same request without `scope` returns an empty list

#### Scenario: Held through a group's folder
- **WHEN** an administrator requests `GET /api/principals/{zoe}/acl?scope=all` while zoe lies in `contractors` and is a member of `wiki-editors` in `staff`, and the folder `staff` holds `read` on the group `oncall`
- **THEN** the list contains that entry, held through `staff`

#### Scenario: Client is no principal
- **WHEN** `GET /api/principals/{wiki}/acl` is requested for the client `wiki`
- **THEN** the response is 404

### Requirement: Search
`GET /api/search` SHALL return readable folders, users, groups and clients whose folder name, username,
user's display name, group name, group description, client id or client display name contains `q`, or whose
email starts with `q`,
compared case-insensitively under the directory's case folding, with `%` and `_` matched literally, each
with the readable folders above it. Results SHALL be ordered by an exact match of the name first, then names
starting with `q`, then emails starting with `q`, then display names starting with `q`, then other matches,
each by name. With `permission`, only objects on which the caller holds that permission SHALL be returned. Without
`kind`, `q` SHALL be 2 to 100 characters and at most 50 results of all kinds SHALL be returned. With `kind`,
`q` SHALL be at most 100 characters and MAY be empty, and the results SHALL be of that kind, paged by the
listing cursor, with the number of all matches; `limit` SHALL be 0 to 200, 0 returning only the number. With
`kind` `user`, inactive users SHALL be returned only with `inactive=1`. `under` SHALL restrict the results to
objects below the folder it names, a readable object that is not a folder being refused as an unreadable
one. Without `kind`, `after` and `limit` SHALL be refused with 400. The built-in admin client SHALL be
neither returned nor counted. A caller who holds no ACL entry SHALL find nothing. A value out of range SHALL be refused with
400.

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
- **WHEN** bob requests `GET /api/search?kind=user&under={staff}`
- **THEN** the response is 403

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200 with a cursor to the next
page, each with its time, actor, action, target, related object and detail. A target that exists SHALL be
named as a related object is; one that no longer exists SHALL be marked deleted, with the name the event's
detail records for it when it records one. An actor that is an existing user the caller can read SHALL be
named as a related object is. With an object named, it SHALL return the events targeting or related to that
object, each only when the caller holds on the event's target `acl` for an ACL event and `read` for any
other, so that a page MAY hold fewer events than its size; without one, the events of the whole directory.

#### Scenario: Membership found from both sides
- **WHEN** `alice` was added to `wiki-editors`, and the events of `alice` are requested
- **THEN** the `membership.add` event is among them, as it is among the events of `wiki-editors`

#### Scenario: Grant on an unreadable object
- **WHEN** alice was granted `read` on the folder `finance`, and carol, who holds `read` on alice but nothing on `finance`, requests the events of `alice`
- **THEN** the `acl.grant` event is not among them

#### Scenario: Whole trail needs a root administrator
- **WHEN** carol, holding entries only below `staff`, requests `GET /api/audit` without an object
- **THEN** the response is 403

#### Scenario: Deleted target named
- **WHEN** the user `dave` was deleted and the whole trail is requested
- **THEN** the `user.delete` event's target is marked deleted and named `dave`

## ADDED Requirements

### Requirement: Listing cursor
A paged listing other than the audit trail SHALL return `next`, the id of its page's last entry when more
entries follow and `null` otherwise, and `total`, the number of all matching entries, and SHALL continue
after that entry when it is passed back as `after`. An `after` naming no entry the same request without it
would list SHALL be refused with 400 naming `after`, exactly as an id that names nothing. A page SHALL hold
`limit` entries, 50 by default, at most 200, unless it is the last.

#### Scenario: Last page
- **WHEN** a listing with 8 entries is requested with `limit=5` and then with `after` set to the first page's `next`
- **THEN** the second page holds 3 entries and `next` is `null`

#### Scenario: Cursor outside the delegation
- **WHEN** bob, whose only entries are on `staff/engineering`, requests `GET /api/search?kind=user&after={uma}` for uma in `staff/hr`
- **THEN** the response is 400 naming `after`, as for an id that names nothing

#### Scenario: Stale cursor
- **WHEN** a listing is requested with `after` naming a user deleted since the previous page
- **THEN** the response is 400 naming `after`
