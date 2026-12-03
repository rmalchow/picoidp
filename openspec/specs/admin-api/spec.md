# admin-api Specification

## Purpose
The admin JSON API under /api (outside /api/me) on the admin host: directory, client, key and session management for administrators, governed by folder ACLs, with the admin session established through the built-in first-party admin client.
## Requirements
### Requirement: Admin API conventions
The admin API SHALL be every endpoint under `/api/` other than `/api/me/…`. Its responses SHALL be JSON
with `Cache-Control: no-store`; errors SHALL carry a machine-readable code and, for a refused value, the
field name. A request without a caller SHALL be answered with 401. A request with a method other than GET,
HEAD or OPTIONS SHALL be refused with 403 when the browser marks it as cross-origin, same-site included. A
request body SHALL be accepted only as `application/json`, refused with 415 otherwise, and a body with an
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

### Requirement: Caller
Without `IDP_ADMIN_URL`, the caller SHALL be the user of the request's idp session. On the admin host, the
caller SHALL be the user of the request's admin session, and the idp session cookie SHALL be neither read
nor set there. A cookie that names no valid session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her idp session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Ended admin session
- **WHEN** a request on the admin host carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

### Requirement: Built-in admin client
While `IDP_ADMIN_URL` is set, the idp SHALL have a built-in public client `idp-admin` that admits every
active user, is allowed only `authorization_code`, and has `<admin URL>/login/callback` as its only
redirect URI and no post-logout redirect URI. It SHALL be known to the authorization endpoint only; the
token, revocation, introspection and logout endpoints SHALL treat it as an unknown client. It SHALL NOT be a directory object: no listing, search, read, write, move, delete or
ACL entry SHALL reach it. The client id `idp-admin` SHALL NOT be available to directory clients. Without
`IDP_ADMIN_URL` the client SHALL NOT exist.

#### Scenario: Not at the token endpoint
- **WHEN** a request to `/oauth2/token` names `client_id=idp-admin`
- **THEN** it is answered with 401 `invalid_client`

#### Scenario: Not in the directory
- **WHEN** an administrator holding `admin` recursively on the root folder lists the root folder and searches for `idp-admin`
- **THEN** neither answer contains the built-in client

#### Scenario: Client id taken
- **WHEN** a client with the client id `idp-admin` is created
- **THEN** the creation is refused as a conflict on the client id

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and `/oauth2/authorize` names `client_id=idp-admin`
- **THEN** the response is the error page for an invalid request

### Requirement: Admin sign-in on a separate host
On the admin host, `GET /login` SHALL start an authorization-code flow with PKCE (`S256`) and a random
`state` for the built-in admin client against the base host's `/oauth2/authorize`, keeping the state, the
code verifier and the return target only in a host-only cookie valid for at most 10 minutes, one cookie
per flow so that concurrent flows do not disturb each other. The return
target SHALL obey the rule for sign-in return targets, with `/admin/` as the default. `GET /login/callback`
SHALL accept a response only when the cookie of its flow is present and valid, its `state` equals the response's and
`iss` equals the issuer; it SHALL then redeem the code within the binary, set the admin session cookie,
clear that flow's cookie and redirect to the return target. A callback that fails for any reason SHALL set no
session and SHALL answer with a page offering to start again.

#### Scenario: Signed in on the base host
- **WHEN** alice, signed in on the base host, opens `/admin/` on the admin host
- **THEN** after redirects through the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is back at `/admin/`

#### Scenario: State mismatch
- **WHEN** `/login/callback` arrives with a valid code and a `state` other than the flow cookie's
- **THEN** no admin session is set and the code is not redeemed

#### Scenario: Two tabs
- **WHEN** two admin tabs start the sign-in at the same time and both reach `/login/callback`
- **THEN** both callbacks succeed

#### Scenario: Foreign return target
- **WHEN** `/login?return=//evil.example/` is followed on the admin host through a successful sign-in
- **THEN** the browser ends at `/admin/`

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax) holding 256 random bits, stored only as a hash. It SHALL be valid only while the
idp session it was signed in through is valid, while its user is active, and for at most 8 hours after
sign-in; it SHALL end with that idp session, whichever way that session ends, and SHALL NOT become valid
again. Each use of an admin session SHALL count as a use of that idp session. Its code SHALL be usable
once.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin host for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart
- **THEN** her idp session and her admin session are both still valid

#### Scenario: Eight hours
- **WHEN** an admin session was signed in 8 hours ago
- **THEN** a request carrying it is answered with 401

### Requirement: Admin sign-out on a separate host
On the admin host, `GET /logout` SHALL show a confirmation form and SHALL end nothing. `POST /logout`,
refused when cross-origin as admin API writes are, SHALL end the idp session the request's admin session
was signed in through, and with it every sign-in bound to that session, clear the admin session cookie and
redirect to `/admin/`. It SHALL do so whether or not the browser still holds the base host's cookie.

#### Scenario: Sign-out
- **WHEN** alice confirms "Sign out" on the admin host
- **THEN** her idp session and her admin session have ended, and her browser is sent to `/admin/`, which leads to the base host's sign-in page

#### Scenario: Sign-out by link
- **WHEN** a page on another site embeds `<img src="https://admin…/logout">` while alice has an admin session
- **THEN** both her sessions remain

### Requirement: Caller identity
`GET /api/session` SHALL return the caller's id, username, display name and avatar URL, the absolute URL of
the profile app, and the caller's roots: every object targeted by an ACL entry of one of the caller's
principals that does not lie below the target of such an entry that is recursive, each with the folders
above it, from the root down.

#### Scenario: Delegated administrator
- **WHEN** carol holds a recursive `credentials` on `staff/engineering`, a recursive `read` on `staff`, and a non-recursive `members` on the group `wiki-editors` in the root folder
- **THEN** her roots are `staff` and `wiki-editors`

#### Scenario: Nothing granted
- **WHEN** a user whose principals hold no entry requests `GET /api/session`
- **THEN** the roots are empty

#### Scenario: Roots located
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests `GET /api/session`
- **THEN** his one root is `engineering`, with the root folder and `staff` above it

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

#### Scenario: Root folder admitted by a write-only owner
- **WHEN** bob holds only `write` on the client `wiki` in the root folder, and adds the root folder to the principals of `wiki`
- **THEN** `wiki` lists the root folder as its principal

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

### Requirement: Directory writes
`POST /api/folders/{id}/{folders|users|groups|clients}` SHALL create an object of that kind in the folder,
`PATCH /api/objects/{id}` SHALL change the attributes the body names, valid for the object's kind,
`DELETE /api/objects/{id}` SHALL delete the object, and `POST /api/objects/{id}/move` SHALL move it to the
folder the body names, each under the directory's rules. A value the directory refuses SHALL be answered
with 422 naming the field, a conflict on a unique value with 409 naming the field, and a refused delete or
move (non-empty folder, root folder, cycle) with 409. A create or change SHALL answer with the resulting
object.

#### Scenario: Create a user
- **WHEN** an administrator holding `create` on `staff` posts a user `dave` to `/api/folders/{staff}/users`
- **THEN** the response is 201 with the user `dave` in `staff`

#### Scenario: Field of another kind
- **WHEN** a patch of a group carries `email`
- **THEN** it is refused with 400 and the group is unchanged

#### Scenario: Non-empty folder
- **WHEN** an administrator holding `delete` on `staff` deletes it while it contains a user
- **THEN** the response is 409 and the folder remains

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

### Requirement: User credentials over the API
`POST /api/users/{id}/password-reset` SHALL email the user a link to set a new password, worded for a
first password when the user has none, under the reset rules; for an inactive user it SHALL be refused with
409. `DELETE /api/users/{id}/mfa` SHALL remove the user's TOTP secret, passkeys and recovery codes in one
transaction, each removal audited as when the user removes it. `DELETE /api/users/{id}/avatar` SHALL
remove the user's avatar. The administrator SHALL never receive a reset link or token. A reset requested
through the API SHALL be recorded in the audit trail with the caller as actor before the email is queued,
also when the one-email-per-minute rule suppresses the email.

#### Scenario: Reset requested
- **WHEN** carol, holding `credentials` on alice, requests a password reset for alice
- **THEN** the response is 202 without a link, alice receives a reset email, and a `user.password.reset.request` event names carol as actor

#### Scenario: Second factors removed
- **WHEN** an administrator removes the second factors of alice, who has a TOTP secret and two passkeys
- **THEN** alice has none, her recovery codes are gone, and three removal events name the administrator as actor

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

### Requirement: Search
`GET /api/search?q=` SHALL return up to 50 readable folders, users, groups and clients whose folder name,
username, email, group name or client id contains `q`, compared case-insensitively, with `%` and `_`
matched literally. `q` SHALL be 2 to 100 characters, refused with 400 otherwise.

#### Scenario: By email
- **WHEN** an administrator searches for `Alice@Example`
- **THEN** the user with the email `alice@example.org` is among the results

#### Scenario: Wildcards literal
- **WHEN** an administrator searches for `a%`
- **THEN** only objects whose names contain `a%` are returned

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200 with a cursor to the next
page, each with its time, actor, action, target, related object and detail. With an object named, it SHALL
return the events targeting or related to that object, each only when the caller holds on the event's
target `acl` for an ACL event and `read` for any other, so that a page MAY hold fewer events than its
size; without one, the events of the whole directory.

#### Scenario: Membership found from both sides
- **WHEN** `alice` was added to `wiki-editors`, and the events of `alice` are requested
- **THEN** the `membership.add` event is among them, as it is among the events of `wiki-editors`

#### Scenario: Grant on an unreadable object
- **WHEN** alice was granted `read` on the folder `finance`, and carol, who holds `read` on alice but nothing on `finance`, requests the events of `alice`
- **THEN** the `acl.grant` event is not among them

#### Scenario: Whole trail needs a root administrator
- **WHEN** carol, holding entries only below `staff`, requests `GET /api/audit` without an object
- **THEN** the response is 403

