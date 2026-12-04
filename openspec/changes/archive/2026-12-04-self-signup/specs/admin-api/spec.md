## ADDED Requirements

### Requirement: User approval over the API
`POST /api/users/{id}/approve` SHALL approve a user awaiting approval and answer with the user; a user not
awaiting approval SHALL be refused with 409 and nothing SHALL change. Approving SHALL record a
`user.approve` event naming the caller as actor in the same transaction, and SHALL email the user after
it commits.

#### Scenario: Approved
- **WHEN** uma, holding `write` on nina, who awaits approval, requests `POST /api/users/{nina}/approve`
- **THEN** the response is 200 with nina active, a `user.approve` event names uma as actor, and nina receives an email

#### Scenario: Approved twice
- **WHEN** two administrators approve nina at once
- **THEN** one request succeeds, the other is answered with 409, and one `user.approve` event is recorded

#### Scenario: Without write
- **WHEN** carol, holding only `read` on nina, requests `POST /api/users/{nina}/approve`
- **THEN** the response is 403 and nina still awaits approval

## MODIFIED Requirements

### Requirement: Browsing
`GET /api/folders/{id}/children` SHALL list the folder's readable child folders, users, groups and clients.
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
and whether it has a second factor, and a client with its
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
| Approve a user | `write` on the user |
| Remove a user's avatar | `write` on the user, or being that user |
| Rotate a client's secret | `credentials` on the client |
| List the audit trail of the whole directory | `admin` held recursively on the root folder |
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
`kind` `user`, inactive users SHALL be returned only with `inactive=1`, and with `awaiting=1` only the users
awaiting approval SHALL be returned, whatever `inactive` says; `awaiting` with another or no `kind` SHALL be
refused with 400. `under` SHALL restrict the results to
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

#### Scenario: Awaiting approval only
- **WHEN** an administrator requests `GET /api/search?kind=user&awaiting=1` while nina awaits approval and yusuf has expired
- **THEN** the response holds nina and not yusuf

#### Scenario: Awaiting hidden by default
- **WHEN** an administrator requests `GET /api/search?kind=user` while nina awaits approval
- **THEN** nina is not among the results

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the default sign-in policy: each field's own value, `null` where unset, and
the fields clients may override. `GET /api/clients/{id}/policy` SHALL return the client's own values,
`null` where unset, the fields it may not override, each field's effective value, and whether the
client's principals admit users of its effective sign-up folder, by listing it or a folder above it. Both
SHALL list, as related objects, the clients other than the built-in admin client whose principals list
the effective sign-up folder or a folder above it, none where there is no existing effective folder. Both
SHALL name every existing folder they refer to as a related object; a sign-up folder that does not
exist SHALL be given by its id alone. `PATCH` of either
SHALL change the fields the body names, `null` unsetting a field, and the default's `PATCH` SHALL also
replace the overridable fields, given as a list of field names. A sign-up folder SHALL be given as a
folder id; one that is not a folder on which the caller holds `create` SHALL be refused with 422 naming
`signup_folder_id`. An `overridable` list naming a field that
is not a policy field SHALL be refused with 422 naming `overridable`; a client's `PATCH` naming
`overridable` SHALL be refused with 400. Setting a client's field that the client may not override to a
value other than its current one SHALL be refused with 409 naming the field, and nothing SHALL change;
unsetting it SHALL be accepted. Every write SHALL answer
with the resulting policy. A path id that names no client SHALL be answered with 404. Every change SHALL
record one `policy.update` event in the same transaction, targeting the client for a client's policy and
the root folder for the default, naming each changed field with its old and new value; a change that
changes nothing SHALL record nothing.

#### Scenario: Default read
- **WHEN** an administrator holding `read` on the root folder requests `GET /api/policy` while the default requires a second factor and lets clients override it
- **THEN** the response holds `require_mfa` true, `require_passkey` null and the overridable fields `require_mfa`

#### Scenario: Client read with a locked value
- **WHEN** the default requires a second factor and does not let clients override it, crm's own `require_mfa` is false, and an administrator holding `read` on crm requests `GET /api/clients/{crm}/policy`
- **THEN** the response holds `require_mfa` false, lists `require_mfa` as not overridable, and gives its effective value as true

#### Scenario: Locked field refused
- **WHEN** an administrator holding `write` on crm patches crm's policy with `{"require_mfa": true}` while the default does not let clients override `require_mfa`
- **THEN** the response is 409 naming `require_mfa`, and crm's policy is unchanged

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own `require_mfa` false while the default does not let clients override it, and an administrator holding `write` on crm patches crm's policy with `{"require_mfa": null}`
- **THEN** the response is 200, and crm stores no own `require_mfa`

#### Scenario: Unknown overridable field
- **WHEN** an administrator holding `write` on the root folder patches the default with `{"overridable": ["require_mfa", "colour"]}`
- **THEN** the response is 422 naming `overridable`, and the default is unchanged

#### Scenario: Overridable not on a client
- **WHEN** an administrator patches crm's policy with `{"overridable": []}`
- **THEN** the response is 400

#### Scenario: Change audited
- **WHEN** carol, holding `write` on crm, sets crm's `require_passkey` from unset to true
- **THEN** a `policy.update` event names carol as actor, targets crm and records `require_passkey` null → true

#### Scenario: Not a client
- **WHEN** an administrator holding `admin` on the root folder requests `GET /api/clients/{alice}/policy` for the user alice
- **THEN** the response is 404

#### Scenario: Sign-up folder set
- **WHEN** an administrator holding `write` on crm and `create` on `crm-signups` patches crm's policy with `{"allow_signup": true, "signup_folder_id": "<crm-signups>"}` while the default lets clients override both
- **THEN** the response gives both as crm's own and effective values and names `crm-signups` as a related object

#### Scenario: Sign-up folder without create
- **WHEN** an administrator holding `write` on crm but not `create` on `staff` patches crm's policy with `{"signup_folder_id": "<staff>"}`
- **THEN** the response is 422 naming `signup_folder_id`, and crm's policy is unchanged

#### Scenario: Sign-up folder not admitted
- **WHEN** crm's effective sign-up folder is `signups` and crm's principals are the groups `sales` and `finance`
- **THEN** crm's policy answer says that its principals do not admit users of its sign-up folder

#### Scenario: Clients admitting sign-ups
- **WHEN** the default's effective sign-up folder is `/people/signups`, wiki's principals list the folder `/people`, and crm's are the group `sales`
- **THEN** `GET /api/policy` lists wiki and not crm as the clients admitting users of the sign-up folder

#### Scenario: Deleted sign-up folder
- **WHEN** the default's sign-up folder was deleted and `GET /api/policy` is requested
- **THEN** the response gives the folder's id and names no related object for it
