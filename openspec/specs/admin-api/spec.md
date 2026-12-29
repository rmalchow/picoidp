# admin-api Specification

## Purpose
The admin JSON API under /api (outside /api/me) on the admin host: directory, client, key and session management for administrators, governed by folder ACLs, with the admin session established through the built-in first-party admin client.
## Requirements
### Requirement: Admin API conventions
The admin API SHALL be every endpoint under `/api/` other than `/api/me/…`. Its responses SHALL be JSON
with `Cache-Control: no-store`. An error SHALL carry a machine-readable code and, for a refused value, the
field name. A request without a caller SHALL be answered with 401. A request with a method other than GET,
HEAD or OPTIONS SHALL be refused with 403 when the browser marks it as cross-origin, same-site included.
A request body SHALL be `application/json`, or for an image upload `image/png`, `image/jpeg` or
`image/webp`; any other SHALL be refused with 415. A JSON body with an unknown field SHALL be refused. A
JSON body SHALL be read no further than 64 KiB, and a larger one SHALL be refused with 413; an image body
SHALL be bounded by its own rules. A query parameter or body field whose value is malformed or out of
range SHALL be refused with 400. Every write SHALL be recorded in the audit trail with the caller as
actor, in the same transaction.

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

### Requirement: Caller
In both layouts, the caller SHALL be the user of the request's admin session, provided its stored factor
kinds meet the admin app's effective requirement at the time of the request. An admin session that does
not meet it SHALL be answered as no caller and SHALL NOT be ended by that. The idp session cookie,
whichever sessions it names, the admin app's included, SHALL NOT make anyone the caller; on the admin
host it SHALL be neither read nor set. A cookie that names no valid admin session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her admin session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Idp session alone
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends only her idp session cookie to `GET /api/session`
- **THEN** it is answered with 401

#### Scenario: Ended admin session
- **WHEN** a request carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: Requirement not met
- **WHEN** alice's admin session's factors are `password totp`, and tess sets `admin_second_factor_methods` to `[passkey]`
- **THEN** alice's next `GET /api/session` is answered with 401, and neither her admin session nor her session for the admin app is ended by that

### Requirement: Built-in admin client
The idp SHALL have a built-in public client `idp-admin` that admits every active user, is allowed only
`authorization_code`, and has `<admin origin>/admin/login/callback` as its only redirect URI, where the
admin origin is `IDP_ADMIN_URL`, or `IDP_BASE_URL` while that is unset, and no post-logout redirect URI.
It SHALL be known to the authorization endpoint only; the token, revocation, introspection and logout
endpoints SHALL treat it as an unknown client. It SHALL NOT be a directory object: no listing, search,
read, write, move, delete or ACL entry SHALL reach it. The client id `idp-admin` SHALL NOT be available
to directory clients.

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
- **WHEN** `IDP_ADMIN_URL` is unset
- **THEN** the redirect URI of `idp-admin` is `<IDP_BASE_URL>/admin/login/callback`

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Strict) holding 256 random bits, stored only as a hash. It SHALL be made only by
redeeming a code of the built-in admin client issued to the browser's session for the admin app, and
only when that session proved a factor its user holds within the last 5 minutes; the code SHALL be
usable once. It SHALL record the factor kinds of the sign-in it was made from. Each use of an admin
session SHALL count as a use of the admin app's session it was made from.

An admin session SHALL end, and SHALL NOT become valid again:

- after 1 hour without a request, and 8 hours after it was made;
- with the admin app's session it was made from, whichever way that session ends;
- when its user is no longer active;
- when the browser holding it enters the administration again;
- when a password of its user is set or deleted, a factor added, replaced or removed, or recovery codes
  issued, whoever does it and from whichever session.

The browser's sessions for other applications, My profile's included, SHALL neither keep it valid nor
end it by ending.

#### Scenario: Admin app's session ended
- **WHEN** alice ends her session for the admin app in My profile while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Signed out of My profile
- **WHEN** alice signs out of My profile while she has an admin session
- **THEN** her next admin API request is answered as before

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin app for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart, within 8 hours of entering
- **THEN** her session for the admin app and her admin session are both still valid

#### Scenario: An hour away
- **WHEN** alice's admin session made no request for an hour
- **THEN** a request carrying it is answered with 401

#### Scenario: Eight hours
- **WHEN** an admin session was made 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was made from her password and TOTP code, and `second_factor_methods` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Factor removed in My profile
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, removes her authenticator app in My profile
- **THEN** her admin session and her session for the admin app have ended, and her session for My profile remains

#### Scenario: Factor removed by an administrator
- **WHEN** carol removes alice's second factors while alice has an admin session
- **THEN** alice's admin session has ended

#### Scenario: Entered again
- **WHEN** alice's browser holds an admin session and enters the administration again
- **THEN** the earlier admin session has ended

#### Scenario: Proof too old
- **WHEN** alice's session for the admin app last proved a factor 6 minutes ago and a code of `idp-admin` issued earlier is redeemed
- **THEN** no admin session is made

### Requirement: Caller identity
`GET /api/session` SHALL return the caller's id, username, display name and avatar URL, the absolute URL of
the profile app, the server's version, `brand` as `GET /api/me` carries it (the default theme's wordmark, logo URL, accent and
background URL), `language`, the app's language for the requesting browser on this host (platform, App languages),
and the caller's roots: every object targeted by an ACL entry of one of the caller's
principals that does not lie below the target of such an entry that is recursive, each with the folders
above it, from the root down. `PATCH /api/session` with `{"language": …}` SHALL store the caller's language as
`PATCH /api/me` does, keeping the browser's pick on the host that serves the request, and SHALL answer 204;
any value other than an offered language SHALL be refused with 422 naming `language`. It needs no permission.

#### Scenario: Delegated administrator
- **WHEN** carol holds a recursive `credentials` on `staff/engineering`, a recursive `read` on `staff`, and a non-recursive `members` on the group `wiki-editors` in the root folder
- **THEN** her roots are `staff` and `wiki-editors`

#### Scenario: Nothing granted
- **WHEN** a user whose principals hold no entry requests `GET /api/session`
- **THEN** the roots are empty

#### Scenario: Roots located
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests `GET /api/session`
- **THEN** his one root is `engineering`, with the root folder and `staff` above it

#### Scenario: Version
- **WHEN** the server was built as `v0.2.1` and an administrator requests `GET /api/session`
- **THEN** the response carries `version` `v0.2.1`

#### Scenario: Brand without a logo
- **WHEN** the default theme has the wordmark `ACME` and no logo, and an administrator requests `GET /api/session`
- **THEN** the response carries `brand` with `wordmark` `ACME` and no `logo_url`

#### Scenario: Own language from the admin app
- **WHEN** `IDP_ADMIN_URL` is set and carol, holding only `read` on `staff`, sends `PATCH /api/session` `{"language":"de"}` to the admin host
- **THEN** the response is 204 and sets `__Host-idp_lang=de` for the admin host, carol's language is `de`, her update time is unchanged, and no event is recorded

#### Scenario: Admin host's default chosen
- **WHEN** `IDP_ADMIN_URL` is set and carol sends `PATCH /api/session` `{"language":"en"}` to the admin host from a browser sending `Accept-Language: ca` and holding `__Host-idp_lang=de` there
- **THEN** the response is 204 and deletes `__Host-idp_lang`, and carol's language is `en`

#### Scenario: Language of the browser
- **WHEN** carol, whose language is `de`, requests `GET /api/session` from a browser holding no pick on that host and sending `Accept-Language: en`
- **THEN** the response carries `language` `en`

### Requirement: Visibility
An object named in the request path that the caller does not hold `read` on SHALL be answered with 404,
as an object that does not exist is. An object the caller holds `read` on, but not the permission the
operation needs, SHALL be answered with 403. An object named in the request body or in a query parameter
SHALL be answered with 403 when it does not exist, when the caller cannot read it, and when the caller
lacks the permission the operation needs.

Listings and search results SHALL contain only objects the caller can read, except the principals and
targets of the ACL entries that `acl` on an object shows. A relation listing (a group's members, a
user's memberships, a client's principals) SHALL list every row of the relation that matches its
filters, whether the caller can read the related object or not, and SHALL name each related object by id
and kind only. A relation row is not an object and SHALL carry no permissions.

Every object in a response SHALL carry the caller's effective permissions on it, which MAY be empty for
an object the caller has just created or cannot read. A related object rendered as an object (an ACL
entry's principal or target, an audit event's target or actor) SHALL carry its kind and those
permissions; when the caller can read it, also the readable folders above it and its listed attributes
as the Search requirement names them; otherwise only its id, kind and name. An audit event's detail is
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
| Read an object, list a group's members, a user's memberships, a client's principals | `read` on the object |
| List an object's audit events | `admin` on the object |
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
| Decide a membership request (approve, decline) | `members` on the group and `read` on the user |
| List membership requests, count pending approvals | nothing; only requests the caller may decide are listed or counted |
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

#### Scenario: Audit events without admin
- **WHEN** carol, holding `write` on the group `wiki-editors` but not `admin`, requests `GET /api/audit?object={wiki-editors}`
- **THEN** the response is 403

#### Scenario: Statistics by a delegate
- **WHEN** walter, holding only `read` recursively on the root folder, requests `GET /api/statistics`
- **THEN** the response is 403

#### Scenario: Email change by a delegate with write
- **WHEN** dora, holding `write` but not `credentials` on dave, sends `PATCH /api/objects/{dave}` with a new email
- **THEN** the response is 403 and dave's email is unchanged; the same request changing only his display name succeeds

#### Scenario: Members of an unreadable group
- **WHEN** carol, who cannot read the group `finance-team`, requests `GET /api/search?member_of={finance-team}`
- **THEN** the response is 403, as for an id that names nothing

#### Scenario: Request from an unreadable user
- **WHEN** dora holds `members` on `eng-admins` and nothing on uma, who asks to join `eng-admins`
- **THEN** uma's request is not in dora's `GET /api/requests`, and dora's `POST /api/requests/{id}/approve` for it is answered with 404

### Requirement: Browsing
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether its email is verified, its last sign-in, whether it has a second factor, whether it has a TOTP secret
and its last use, how many passkeys it has and the latest use among them; a caller holding `credentials` on the
user SHALL also be given when the TOTP secret was enrolled and each passkey's identifier, name and enrolment time;
no factor's secret, public key or credential identifier SHALL be returned to anyone; and a client with its
settings, and never its principals, its secret or its secret hash. A folder's contents SHALL be listed
through the search, a client's principals through their listing.

#### Scenario: Factor details for credentials
- **WHEN** carol holds `credentials` on alice, who has a TOTP secret and two passkeys, and dave holds only `read` on alice
- **THEN** carol's read of alice carries the TOTP enrolment time and each passkey's identifier, name and enrolment time, and dave's read carries only the counts and last uses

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

#### Scenario: Last uses of a user
- **WHEN** an administrator requests walter, who last signed in on 2026-12-11, last used his TOTP on 2026-12-10 and his passkeys on 2026-12-09 and 2026-12-11
- **THEN** the response gives his last sign-in as 2026-12-11, his TOTP's last use as 2026-12-10 and his passkeys' latest use as 2026-12-11

#### Scenario: Never signed in
- **WHEN** an administrator requests nina, who has never signed in
- **THEN** the response gives no last sign-in

#### Scenario: Unverified email
- **WHEN** an administrator requests dave, whom an administrator created and who has not yet verified his email
- **THEN** the response gives his email as not verified

#### Scenario: No children endpoint
- **WHEN** `GET /api/folders/{staff}/children` is requested by an administrator
- **THEN** the response is 404

### Requirement: Directory writes
`POST /api/folders/{id}/{folders|users|groups|clients}` SHALL create an object of that kind in the folder,
`PATCH /api/objects/{id}` SHALL change the attributes the body names, valid for the object's kind,
`DELETE /api/objects/{id}` SHALL delete the object, and `POST /api/objects/{id}/move` SHALL move it to the
folder the body names, each under the directory's rules. Whether a user's email is verified SHALL NOT be settable through the API: a
body naming it SHALL be refused with 400. A value the directory refuses SHALL be answered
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

#### Scenario: Verification not settable
- **WHEN** an administrator holding `write` on dave patches dave with `{"email_verified": true}`
- **THEN** the response is 400 and dave's email stays unverified

### Requirement: Memberships over the API
`GET /api/groups/{id}/members` SHALL list the group's memberships that have not expired, and
`GET /api/principals/{id}/memberships` those of a user, answering 404 for an object of another kind.
Each row SHALL carry the membership's id, its group's id, its member's id, its expiry, when it was added
and, only when the caller can read the row's other side, its note. Rows SHALL be listed newest first,
paged by the listing cursor with `after` naming a membership, as `{items, next, total}`. `expiring=1`
SHALL keep rows with an expiry; `q` SHALL keep rows whose other side the caller can read and matches `q`
as search matches it. `POST /api/groups/{id}/members` SHALL add a user as a member, or renew its
membership, under the directory's rules; a readable object that is not a user SHALL be refused with 422
naming `member_id`. `DELETE /api/groups/{id}/members/{member}` SHALL remove one.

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
on the object, the applying entries of that user's principals, whether the user holds `read` there as a
current member of that group, and whether the user holds `read` there without any of those entries or a
membership giving it.

#### Scenario: Inherited entry listed
- **WHEN** the ACL of `alice` is listed while the group `admins` holds a recursive `admin` on the root folder
- **THEN** the list contains that entry, marked as inherited and naming the root folder as its target

#### Scenario: Why carol may
- **WHEN** an administrator asks for carol's permissions on `alice` while carol holds a recursive `credentials` on `staff/engineering`
- **THEN** the answer is `credentials` and `read`, with that one entry

#### Scenario: Why bob may read staff
- **WHEN** an administrator asks for bob's permissions on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** the answer is `read`, with no entry, and says that `read` is held without an entry giving it

#### Scenario: Why alice may read her group
- **WHEN** an administrator asks for alice's permissions on `eng-admins` while alice, holding no entry, is its member
- **THEN** the answer is `read`, with no entry, and says that `read` is held as a member and not from below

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

### Requirement: User credentials over the API
`POST /api/users/{id}/sign-in-mail` ("Send sign-in") SHALL mail the user where to sign in, carrying no
code, link token or other secret, and SHALL open the user's code window, whether or not the user's email
is verified; for an inactive user it SHALL be refused with 409, and within a minute of the last one to the
same user with 429 and `Retry-After`, sending and recording nothing. It SHALL be recorded as
`user.signin.mail` with the caller as actor before the email is queued.

`DELETE /api/users/{id}/password` SHALL delete the user's password, open the user's code window, and be
recorded as `user.password.remove` with the caller as actor; it SHALL be refused with 409 for the
caller's own user and for a user without a password. `DELETE /api/users/{id}/mfa` SHALL remove the
user's TOTP secret, passkeys and recovery codes in one transaction, each removal audited as when the user
removes it. Each of these two SHALL end, in the same transaction, every session of the user, every
remembered sign-in of the user, every application sign-in of the user made with `offline_access` and the
user's mail codes, and SHALL mail the user that the sign-in settings changed.

`DELETE /api/users/{id}/totp` SHALL remove the user's TOTP secret, and `DELETE /api/users/{id}/passkeys/{passkey}`
SHALL remove that one passkey of the user. Each SHALL be refused with 404 when there is nothing to remove, SHALL be
recorded as the removal of the factor it names, and SHALL do what `DELETE /api/users/{id}/mfa` does for the user's
sessions, sign-ins and mail codes, and mail the user that the sign-in settings changed.

`DELETE /api/users/{id}/avatar` SHALL remove the user's avatar. A user object SHALL tell whether the user
has a password and until when the code window is open. The administrator SHALL never receive a code or
token.

#### Scenario: One factor removed
- **WHEN** carol, holding `credentials` on alice, removes one of alice's two passkeys
- **THEN** the response is 204, alice's other passkey and her TOTP secret remain, alice is mailed, and a `user.mfa.passkey.remove` event names the removed passkey and carol as actor

#### Scenario: Sign-in sent
- **WHEN** carol, holding `credentials` on alice, sends alice a sign-in
- **THEN** the response is 202 without a code or link, alice receives a mail naming `/login`, and a `user.signin.mail` event names carol as actor

#### Scenario: Second factors removed
- **WHEN** an administrator removes the second factors of alice, who has a TOTP secret and two passkeys
- **THEN** alice has none, her recovery codes are gone, and three removal events name the administrator as actor

#### Scenario: Sign-in sent twice
- **WHEN** carol sends alice a sign-in, and sends it again 20 seconds later
- **THEN** the second request is answered with 429, alice receives one mail, and one `user.signin.mail` event is recorded

#### Scenario: Sign-in with write only
- **WHEN** dora, holding `write` but not `credentials` on alice, sends alice a sign-in
- **THEN** the response is 403 and no email is sent

#### Scenario: Sign-in to an unverified address
- **WHEN** carol, holding `credentials` on dave, whose email is not verified and who has no password, sends dave a sign-in
- **THEN** the response is 202, dave receives the mail, and for 7 days posting `dave` alone to `/login` mails him a `sign-in` code

#### Scenario: Retired endpoint
- **WHEN** `POST /api/users/{id}/password-reset` is requested
- **THEN** the response is 404 or 405

#### Scenario: Password deleted
- **WHEN** carol, holding `credentials` on alice, who is signed in and has `offline_access` in `wiki`, deletes alice's password
- **THEN** the response is 204, alice's session ends, `wiki`'s next refresh is refused with `invalid_grant`, alice is mailed that her sign-in settings changed, a `user.password.remove` event names carol as actor, and alice's next sign-in without a passkey is "Check your email"

#### Scenario: Own password
- **WHEN** an administrator deletes her own password
- **THEN** the response is 409 and the password is unchanged

#### Scenario: Password deletion with write only
- **WHEN** dora, holding `write` but not `credentials` on alice, deletes alice's password
- **THEN** the response is 403 and the password is unchanged

#### Scenario: Removal ends sessions
- **WHEN** carol removes the second factors of alice, who is signed in
- **THEN** alice's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Removal ends remembered sign-ins
- **WHEN** carol deletes the password of alice, who is remembered on her laptop
- **THEN** alice's remembered sign-in has ended, and her laptop's next authorization request gets the sign-in page

### Requirement: Client administration
Creating a confidential client and `POST /api/clients/{id}/secret` SHALL return the client's new secret
in that response only; rotating the secret of a public client SHALL be refused with 409.

A client SHALL carry, each settable on creation and by update:

- `send_groups`, whether it sends the groups claim, true unless created with `false`;
- `ask_every_time`, whether every authorization request for it asks for the account, false unless
  created with `true`;
- `implicit_consent`, whether its users are never asked for consent, false unless created with `true`;
- `require_pkce`, whether its authorization requests must carry a PKCE code challenge, true unless
  created with `false`; `false` SHALL be refused for a public client with 422 naming `require_pkce`;
- its sign-in requirement: `require_second_factor`, `second_factor_methods` (a list, `[]` for the
  server's), `require_user_verification`, `refuse_passkey_alone` and `refuse_mail_fallback`.

Every client answer SHALL also carry `server_requirement`: the effective values of
`second_factor_required`, `second_factor_methods`, `second_factor_user_verification`,
`passkey_first_factor` and `mail_fallback` at the time of the answer, whatever the caller may read of the
sign-in setting.

`GET /api/clients/{id}/principals` SHALL list the client's principals as rows, each with the principal's
id and kind and when it was added, newest first, paged by the listing cursor with `after` naming a
principal, as `{items, next, total}`; `kind`, repeatable, SHALL keep principals of those kinds, and `q`
SHALL keep principals the caller can read that match it as search matches them.
`POST /api/clients/{id}/principals` SHALL add the user, group or folder the body names to the client's
principals, changing nothing when it is already listed; a client named as principal SHALL be answered
with 422. `DELETE /api/clients/{id}/principals/{principal}` SHALL remove one principal, and SHALL be
answered with 404 when it is not listed. Both SHALL answer with the client.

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

#### Scenario: Requirement set
- **WHEN** an administrator holding `write` on GitLab patches it with `{"require_second_factor": true, "second_factor_methods": ["passkey"]}` while the server's methods are `[totp, passkey]`
- **THEN** the response gives both as sent, and a `client.update` event records both changes

#### Scenario: Method the server does not allow
- **WHEN** the server's `second_factor_methods` is `[totp]` and an administrator holding `write` on GitLab patches it with `{"second_factor_methods": ["passkey"]}`
- **THEN** the response is 422 naming `second_factor_methods`, and GitLab is unchanged

#### Scenario: Server's floor in the answer
- **WHEN** carol, holding `read` on Harbor but not on the root folder, requests `GET` of Harbor while the server requires a second factor
- **THEN** the answer's `server_requirement` gives `second_factor_required` true

#### Scenario: Groups sent by default
- **WHEN** an administrator creates the client `crm` without naming `send_groups`
- **THEN** `GET` of `crm` answers `"send_groups": true`

#### Scenario: Asks only when set
- **WHEN** an administrator creates the client `crm` without naming `ask_every_time`
- **THEN** `GET` of `crm` answers `"ask_every_time": false`

#### Scenario: Ask every time set
- **WHEN** an administrator holding `write` on Harbor patches it with `{"ask_every_time": true}`
- **THEN** the response gives `"ask_every_time": true`, and a `client.update` event records the change

#### Scenario: Consent asked unless set
- **WHEN** an administrator creates the client `notes` without naming `implicit_consent`
- **THEN** `GET` of `notes` answers `"implicit_consent": false`

#### Scenario: Implicit consent set
- **WHEN** an administrator holding `write` on `notes` patches it with `{"implicit_consent": true}`
- **THEN** the response gives `"implicit_consent": true`, and a `client.update` event records the change

#### Scenario: PKCE required unless set
- **WHEN** an administrator creates the client `crm` without naming `require_pkce`
- **THEN** `GET` of `crm` answers `"require_pkce": true`

#### Scenario: PKCE switched off
- **WHEN** an administrator holding `write` on the confidential client `legacy` patches it with `{"require_pkce": false}`
- **THEN** the response gives `"require_pkce": false`, and a `client.update` event records the change

#### Scenario: PKCE for a public client
- **WHEN** an administrator creates the public client `spa` with `{"require_pkce": false}`, or patches it so
- **THEN** the response is 422 naming `require_pkce`, and nothing is created or changed

### Requirement: Search
`GET /api/search` SHALL list the folders, users, groups and clients on which the caller holds
`permission` (`read` when it is not given), each with the readable folders above it and its listed
attributes, as a listing paged by the listing cursor, `{items, next, total}`, `limit` being 0 to 200, 0
returning only the total. The listed attributes SHALL be the name; a user's display name, email, email
verification, state, avatar, last sign-in, and second factors with their last uses; a group's
description; a client's display name, launch URL and logo. Objects outside that SHALL be neither listed
nor counted, and a caller who holds no ACL entry SHALL find nothing. Every given parameter SHALL narrow
the listing, and all of them SHALL be combinable:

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
order, and id. One cursor SHALL continue across kinds. The object named by `under`, `parent`,
`member_of`, `member` or `principal_of` SHALL be refused with 403 when it does not exist, when the
caller cannot read it, and when it is not of the kind the parameter names (a folder, a folder, a group, a
user, a client). A parameter other than `kind` and `id` given more than once SHALL be refused with 400.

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
- **THEN** `wiki` is listed with its client id, display name, launch URL and logo, and without its redirect URIs or grant types, which `GET /api/objects/{wiki}` returns

### Requirement: Audit listing
`GET /api/audit` SHALL return audit events newest first, in pages of at most 200, each with its time,
actor, action, target, related object and detail, and a cursor to the next page exactly when older events
of the same query follow. `since` and `until`, RFC 3339 times, SHALL limit the events to those that
occurred at or after `since` and before `until`; a malformed time SHALL be refused with 400 naming the
parameter. `actor`, a principal's id, SHALL limit the events to those whose actor it is, and `action`, one of
the actions the action list names, to those recorded with it; a malformed `actor` or an unknown `action` SHALL
be refused with 400 naming the parameter. The filters SHALL combine with each other and with the others. A target that exists SHALL be named as a related object is; one that no longer exists SHALL be
marked deleted, with the name the event's detail records for it when it records one; an event without a
target SHALL have none. An actor that is an existing user the caller can read SHALL be named as a related
object is; an anonymous actor SHALL be told apart from the system. An event's client address SHALL be
returned only to a caller holding `admin` recursively on the root folder. With an object named, it SHALL
return the events targeting or related to that object, each only when the caller holds `admin` on the
event's target, so that a page MAY hold fewer events than its size; without one, the events of the whole
directory, those without a target included.

#### Scenario: Membership found from both sides
- **WHEN** `alice` was added to `wiki-editors`, and the events of `alice` are requested
- **THEN** the `membership.add` event is among them, as it is among the events of `wiki-editors`

#### Scenario: Grant on an unreadable object
- **WHEN** alice was granted `read` on the folder `finance`, and carol, who holds `admin` on alice but nothing on `finance`, requests the events of `alice`
- **THEN** the `acl.grant` event is not among them

#### Scenario: Membership event on a group the caller does not administer
- **WHEN** alice was added to `wiki-editors`, and bob, holding `admin` recursively on `staff` but nothing on `wiki-editors`, requests the events of `alice` in `staff/engineering`
- **THEN** her `user.create` event is among them and the `membership.add` event is not

#### Scenario: Member without the group's history
- **WHEN** alice, a member of `wiki-editors` holding no entry, requests the events of `wiki-editors`
- **THEN** the response is 403

#### Scenario: Whole trail needs a root administrator
- **WHEN** carol, holding entries only below `staff`, requests `GET /api/audit` without an object
- **THEN** the response is 403

#### Scenario: Deleted target named
- **WHEN** the user `dave` was deleted and the whole trail is requested
- **THEN** the `user.delete` event's target is marked deleted and named `dave`

#### Scenario: Time range
- **WHEN** events occurred at 2026-12-01T10:00:00Z, 2026-12-02T10:00:00Z and 2026-12-03T10:00:00Z, and `GET /api/audit?since=2026-12-02T10:00:00Z&until=2026-12-03T10:00:00Z` is requested
- **THEN** only the event of 2026-12-02T10:00:00Z is returned

#### Scenario: Malformed time
- **WHEN** `GET /api/audit?until=yesterday` is requested
- **THEN** the response is 400 naming `until`

#### Scenario: Exactly full last page
- **WHEN** the trail holds 12 events and `GET /api/audit?limit=12` is requested
- **THEN** all 12 events are returned and the cursor is `null`

#### Scenario: Failure without target
- **WHEN** a sign-in for a name that matches no user failed, and the whole trail is requested
- **THEN** its `signin.failure` event has no target and an anonymous actor

#### Scenario: Address for root administrators only
- **WHEN** a wrong password for alice was posted from `203.0.113.7`, and carol, holding `admin` on alice but no `admin` on the root folder, requests the events of alice
- **THEN** the `signin.failure` event is returned without its client address

#### Scenario: Actor and action filters combined
- **WHEN** carol updated alice (`user.update`), an administrator recorded the `user.create` of alice, and `GET /api/audit?actor={carol}&action=user.update` is requested
- **THEN** only carol's `user.update` event is returned

#### Scenario: Unknown action refused
- **WHEN** `GET /api/audit?action=nope` is requested
- **THEN** the response is 400 naming `action`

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

### Requirement: Theme administration
`GET /api/theme` SHALL return the default theme and `GET /api/clients/{id}/theme` the client's theme: its
own values, empty or `null` where it inherits, a URL and content type for each stored image, its last
change, and its configured fields, each with its source (`IDP_SETTINGS_FILE` or the variable's name).
The theme's fields SHALL be the wordmark, the accent, the logo, the background and the background preset;
no answer SHALL give another. The default's answer SHALL also give the fields clients may override. A
client's answer SHALL also give the fields the client may not override, and the default theme's values as
the default's answer gives them. A path id that names no client SHALL be answered with 404.

`PATCH` of either SHALL change the wordmark, the accent and the background preset the body names; an empty
string SHALL make a field inherit again, and a field set to `null` SHALL be refused with 400 naming it. A
body naming any other field, a removed one included, SHALL be refused with 400 naming it, as any unknown
JSON field is. The default's `PATCH` SHALL also replace the fields clients may override, given as
`overridable`, a list of field names; a list naming a field that is not a theme field SHALL be refused with
422 naming `overridable`, and a client's `PATCH` naming `overridable` SHALL be refused with 400.

`PUT` of `…/logo` or `…/background` under either SHALL take the image as the request body, declared by
its content type, and set it under the theme image rules, reading the body only after the caller's
permission has been checked; `DELETE` SHALL remove it. A background preset and a background image
SHALL replace each other as the theme rules state; a preset SHALL be configured or locked when the
background is. A body over 2 MiB SHALL be refused with 413, and a
value or image the rules refuse with 422, each naming the field.

The following SHALL be refused with 409 naming the field, without reading an image body, and nothing
SHALL change:

- a write giving a configured field, `overridable` included, another value than the configured one, and
  a `PUT` or `DELETE` of a configured image, saying it is set by configuration;
- otherwise, setting a client's field that the client may not override to a value other than its current
  one, and a `PUT` of such an image.

Emptying a field the client may not override, and a `DELETE` of such an image, SHALL be accepted when it
is not configured. Every write SHALL answer with the resulting theme as `GET` would, configured values
and fields included.

#### Scenario: Client theme read
- **WHEN** an administrator holding `read` on crm requests `GET /api/clients/{crm}/theme` while crm's theme sets only the wordmark `Sales CRM`
- **THEN** the response holds that wordmark, an empty accent, and `null` logo and background

#### Scenario: Default read with overrides
- **WHEN** the default does not let clients override the logo and the background, and `GET /api/theme` is requested
- **THEN** the response gives the overridable fields `wordmark` and `accent`

#### Scenario: Client read carries the default
- **WHEN** carol, holding `read` on crm and nothing on the root folder, requests `GET /api/clients/{crm}/theme` while the default theme has the wordmark `ACME` and does not let clients override the logo
- **THEN** the response gives the default's wordmark `ACME` and lists `logo` as not overridable

#### Scenario: Field made to inherit
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"accent": ""}`
- **THEN** crm's sign-in page shows the default theme's accent

#### Scenario: Removed field refused
- **WHEN** an administrator holding `write` on the root folder patches the default theme with `{"font": "noto-sans"}`
- **THEN** the response is 400 naming `font`, and the default theme is unchanged

#### Scenario: Null refused
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"wordmark": null}`
- **THEN** the response is 400 naming `wordmark`, and crm's theme is unchanged

#### Scenario: Overrides replaced
- **WHEN** an administrator holding `write` on the root folder patches the default theme with `{"overridable": ["accent", "wordmark"]}`
- **THEN** the response gives the overridable fields `wordmark`, `accent`

#### Scenario: Unknown overridable field
- **WHEN** an administrator patches the default theme with `{"overridable": ["heading", "require_mfa"]}`
- **THEN** the response is 422 naming `overridable`, and the default theme is unchanged

#### Scenario: Overridable not on a client
- **WHEN** an administrator patches crm's theme with `{"overridable": []}`
- **THEN** the response is 400

#### Scenario: Locked field refused
- **WHEN** the default does not let clients override the accent, crm has no own accent, and an administrator holding `write` on crm patches crm's theme with `{"accent": "#c2410c"}`
- **THEN** the response is 409 naming `accent`, and crm's theme is unchanged

#### Scenario: Locked field emptied
- **WHEN** crm keeps its own accent `#c2410c` while the default does not let clients override the accent, and an administrator holding `write` on crm patches crm's theme with `{"accent": ""}`
- **THEN** the response is 200, and crm stores no own accent

#### Scenario: Locked image upload
- **WHEN** the default does not let clients override the logo and an administrator holding `write` on crm puts a PNG to `/api/clients/{crm}/theme/logo`
- **THEN** the response is 409 naming `logo` and the body is not read

#### Scenario: Locked image removed
- **WHEN** crm keeps its own logo while the default does not let clients override the logo, and an administrator holding `write` on crm deletes `/api/clients/{crm}/theme/logo`
- **THEN** the response is 200, and crm stores no own logo

#### Scenario: Upload without permission
- **WHEN** carol, holding `read` but not `write` on crm, puts a 2 MiB PNG to `/api/clients/{crm}/theme/logo`
- **THEN** the response is 403 and crm's logo is unchanged

#### Scenario: Logo uploaded
- **WHEN** an administrator holding `write` on the root folder puts a PNG with `Content-Type: image/png` to `/api/theme/logo`
- **THEN** the response is 200 and its `logo.url` serves the stored logo

#### Scenario: Upload too large
- **WHEN** a 3 MiB JPEG is put to `/api/clients/{crm}/theme/background`
- **THEN** the response is 413 naming `background`, and crm's background is unchanged

#### Scenario: Not a client
- **WHEN** an administrator holding `admin` on the root folder requests `GET /api/clients/{alice}/theme` for the user alice
- **THEN** the response is 404

#### Scenario: Configured fields reported
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, the settings file sets `default.wordmark: ACME`, and an administrator holding `read` on the root folder requests `GET /api/theme`
- **THEN** the response holds the accent `#0b5cad` and the wordmark `ACME`, and names `IDP_SETTING_ACCENT` as the accent's source and `IDP_SETTINGS_FILE` as the wordmark's

#### Scenario: Configured overrides reported
- **WHEN** the settings file sets `default.theme_overridable: [wordmark]` and `GET /api/theme` is requested
- **THEN** the response gives the overridable fields `wordmark` and names `IDP_SETTINGS_FILE` as the source of `overridable`

#### Scenario: Configured overrides refused
- **WHEN** the settings file sets `default.theme_overridable: [wordmark]` and an administrator patches the default theme with `{"overridable": ["wordmark", "accent"]}`
- **THEN** the response is 409 naming `overridable`

#### Scenario: Nothing configured
- **WHEN** no setting is configured and `GET /api/clients/{crm}/theme` is requested
- **THEN** the response names no configured field

#### Scenario: Configured field refused
- **WHEN** the settings file sets `clients.crm.wordmark: Sales CRM` and an administrator holding `write` on crm patches crm's theme with `{"wordmark": "CRM", "accent": "#c2410c"}`
- **THEN** the response is 409 naming `wordmark`, and crm's theme is unchanged

#### Scenario: Configured value repeated
- **WHEN** the settings file sets `clients.crm.wordmark: Sales CRM` and an administrator holding `write` on crm patches crm's theme with `{"wordmark": "Sales CRM", "accent": "#c2410c"}`
- **THEN** the response is 200 with crm's accent `#c2410c`, and one `theme.update` event records the accent alone

#### Scenario: Write answer keeps configured fields
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, while the stored default accent is `#c2410c`, and an administrator holding `write` on the root folder patches the default theme with `{"wordmark": "ACME"}`
- **THEN** the response is 200 with the wordmark `ACME`, the accent `#0b5cad`, and `IDP_SETTING_ACCENT` as the accent's source

#### Scenario: Configured logo upload
- **WHEN** the default's logo is configured and an administrator holding `write` on the root folder puts a PNG to `/api/theme/logo`
- **THEN** the response is 409 naming `logo` and the body is not read

#### Scenario: Background preset patched
- **WHEN** an administrator holding `write` on crm patches crm's theme with `{"background_preset": "grid", "accent": "#c2410c"}`
- **THEN** the response gives the background preset `grid` and the accent `#c2410c`

#### Scenario: Preset over an uploaded background
- **WHEN** crm has a background image and an administrator holding `write` on crm patches crm's theme with `{"background_preset": "aurora"}`
- **THEN** the response gives the background preset `aurora` and a `null` background

#### Scenario: Configured background refuses a preset
- **WHEN** the default's background image is configured and an administrator patches the default theme with `{"background_preset": "dots"}`
- **THEN** the response is 409 naming `background`, and the default theme is unchanged

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the sign-in setting:

- each field's stored value, `null` where unset, and its effective value, built-ins and configured values
  included, `second_factor_methods` and `admin_second_factor_methods` as lists;
- `enrolment`: the number of enabled users by the second factors they hold, as `totp_only`,
  `passkey_only`, `both` and `none`, to a caller who may read the sign-in statistics, and `null` to any
  other caller;
- the clients other than the built-in admin client whose principals list the effective sign-up folder or
  a folder above it, none where there is no existing effective folder;
- every existing folder it refers to, as a related object;
- the configured fields, each with its source (`IDP_SETTINGS_FILE` or the variable's name).

A sign-up folder that does not exist SHALL be given by its id alone, and a configured one that was not
found as `null` wherever it is given, naming no related object.

`PATCH /api/policy` SHALL change the fields the body names, `null` unsetting a field. A
`second_factor_methods` or `admin_second_factor_methods` that is neither `null` nor a list naming `totp`
and `passkey` each at most once SHALL be refused with 422 naming the field. The empty
`second_factor_methods` SHALL leave users no method to enrol; the empty `admin_second_factor_methods`
SHALL mean the server's methods. `admin_require_second_factor` SHALL be given with its effective value
and its configured source, never a stored one, and any write naming it SHALL be refused with 409 saying
it is set only by configuration. A sign-up folder SHALL be given as a folder id; one that is not a folder
on which the caller holds `create` SHALL be refused with 422 naming `signup_folder_id`. Giving a
configured field another value than the configured one, `null` included unless the configured sign-up
folder was not found, SHALL be refused with 409 naming the field and saying it is set by configuration.

A change after which the caller's admin session would not meet the admin app's effective requirement
SHALL be refused with 403, saying to sign in with what that setting accepts first. The refusal SHALL name
`passkey_first_factor` or `admin_refuse_passkey_alone` where the session was made with a passkey alone
and a passkey alone would no longer be accepted, and otherwise the first changed field among
`second_factor_methods`, `second_factor_user_verification`, `mail_fallback`,
`admin_second_factor_methods`, `admin_require_user_verification` and `admin_refuse_mail_fallback`.

A refused change SHALL change nothing. Every write SHALL answer with the resulting setting as `GET`
would. Every change SHALL record one `policy.update` event in the same transaction, targeting the root
folder and naming each changed field with its old and new value; a change that changes nothing SHALL
record nothing. There SHALL be no sign-in setting of a client; a client's own requirement is part of the
client.

#### Scenario: Nothing stored
- **WHEN** nothing is stored or configured and an administrator holding `read` on the root folder requests `GET /api/policy`
- **THEN** the response holds every stored sign-in field null and gives the effective values `second_factor_required` true, `second_factor_methods` `["totp","passkey"]`, `second_factor_user_verification` false, `mail_fallback` false, `passkey_first_factor` false, `admin_require_second_factor` true and `admin_second_factor_methods` `[]`

#### Scenario: Break-glass field not writable
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"admin_require_second_factor": false}`
- **THEN** the response is 409 naming `admin_require_second_factor` and saying it is set only by configuration, and the setting is unchanged

#### Scenario: Enrolment counts
- **WHEN** of the enabled users, three hold only a TOTP secret, two only passkeys, one both and four neither, and a disabled user holds a TOTP secret
- **THEN** `GET /api/policy` gives `enrolment` `{"totp_only": 3, "passkey_only": 2, "both": 1, "none": 4}`

#### Scenario: Methods changed
- **WHEN** alice, holding `write` on the root folder and a session of `password passkey`, patches the setting with `{"second_factor_methods": ["passkey"], "mail_fallback": true}`
- **THEN** the response gives both, and a `policy.update` event names alice, targets the root folder and records `second_factor_methods` null → `["passkey"]` and `mail_fallback` null → true

#### Scenario: Setting the caller would not meet
- **WHEN** bob, holding `write` on the root folder and a session of `password totp`, patches the setting with `{"second_factor_methods": ["passkey"]}`
- **THEN** the response is 403 naming `second_factor_methods`, and the setting is unchanged

#### Scenario: Admin app tightened past the caller
- **WHEN** bob, holding `write` on the root folder and a session of `password totp`, patches the setting with `{"admin_second_factor_methods": ["passkey"]}`
- **THEN** the response is 403 naming `admin_second_factor_methods`, and the setting is unchanged

#### Scenario: Admin app tightened
- **WHEN** alice, holding `write` on the root folder and a session of `password passkey passkey_uv`, patches the setting with `{"admin_second_factor_methods": ["passkey"], "admin_require_user_verification": true}`
- **THEN** the response gives both, and the admin app counts only a passkey with user verification from then on

#### Scenario: Requiring no second factor keeps the admin app's
- **WHEN** an administrator patches the setting with `{"second_factor_required": false}`
- **THEN** the change is stored, and the admin app still requires a second factor

#### Scenario: Passkey sign-in switched off from a passwordless session
- **WHEN** `passkey_first_factor` is on, and alice, holding `write` on the root folder and a session made with her passkey alone, patches the setting with `{"passkey_first_factor": false}`
- **THEN** the response is 403 naming `passkey_first_factor`, and the setting is unchanged

#### Scenario: Unknown method
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"second_factor_methods": ["mail"]}`
- **THEN** the response is 422 naming `second_factor_methods`, and the setting is unchanged

#### Scenario: Former field
- **WHEN** an administrator patches the setting with `{"second_factors": ["totp"]}`
- **THEN** the response is 400, and the setting is unchanged

#### Scenario: Older former field
- **WHEN** an administrator patches the setting with `{"sign_in": "password"}`
- **THEN** the response is 400, and the setting is unchanged

#### Scenario: No client path
- **WHEN** an administrator requests `GET /api/clients/{crm}/policy`
- **THEN** the response is 404

#### Scenario: Sign-up folder set
- **WHEN** an administrator holding `write` on the root folder and `create` on `signups` patches the setting with `{"allow_signup": true, "signup_folder_id": "<signups>"}`
- **THEN** the response gives both as stored and effective values and names `signups` as a related object

#### Scenario: Sign-up folder without create
- **WHEN** an administrator holding `write` on the root folder but not `create` on `staff` patches the setting with `{"signup_folder_id": "<staff>"}`
- **THEN** the response is 422 naming `signup_folder_id`, and the setting is unchanged

#### Scenario: Clients admitting sign-ups
- **WHEN** the effective sign-up folder is `/people/signups`, wiki's principals list the folder `/people`, and crm's are the group `sales`
- **THEN** `GET /api/policy` lists wiki and not crm as the clients admitting users of the sign-up folder

#### Scenario: Deleted sign-up folder
- **WHEN** the sign-up folder was deleted and `GET /api/policy` is requested
- **THEN** the response gives the folder's id and names no related object for it

#### Scenario: Configured fields reported
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]` is set and `GET /api/policy` is requested
- **THEN** the response gives `second_factor_methods` `["passkey"]` and names `IDP_SETTING_SECOND_FACTOR_METHODS` as its source

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]` is set and an administrator holding `write` on the root folder patches the setting with `{"second_factor_methods": ["totp"]}`
- **THEN** the response is 409 naming `second_factor_methods` and saying it is set by configuration, and the setting is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the setting with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored

#### Scenario: Enrolment counts are statistics
- **WHEN** carol, a member of a group and so holding `read` on the root folder but not `admin`, requests `GET /api/policy`
- **THEN** the answer carries the sign-in setting and `enrolment` `null`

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

### Requirement: Sign-in statistics over the API
`GET /api/statistics` SHALL return, for a period and a bucket size, one series per counted step and
outcome, each holding the sum of its counts in every bucket of the period, zero where nothing was
counted. `bucket` SHALL be `hour` (the default) or `day`, a day being a UTC day; `from` and `to`, RFC 3339
times, SHALL default to the last 24 hours up to now, and the period SHALL run from the start of the
bucket holding `from` to the end of the bucket holding `to`. A period of more than 8 days in hourly
buckets or more than 400 days in daily buckets, or one whose `from` is after its `to`, SHALL be refused
with 400 naming `from`; a malformed value SHALL be refused with 400 naming the parameter.

#### Scenario: Last 24 hours
- **WHEN** an administrator holding `admin` recursively on the root folder requests `GET /api/statistics` at 2026-12-05T16:20:00Z
- **THEN** the response has 25 hourly buckets from 2026-12-04T16:00:00Z to 2026-12-05T17:00:00Z, with a series for completed sign-ins among them

#### Scenario: Daily buckets
- **WHEN** `GET /api/statistics?bucket=day&from=2026-11-05T00:00:00Z&to=2026-12-04T23:59:59Z` is requested
- **THEN** every series holds 30 values, one per UTC day

#### Scenario: Too long for hourly
- **WHEN** `GET /api/statistics?bucket=hour&from=2026-11-05T00:00:00Z&to=2026-12-05T00:00:00Z` is requested
- **THEN** the response is 400 naming `from`

### Requirement: Caller's applications over the admin API
`GET /api/applications` SHALL return for the caller the list `GET /api/me/applications` returns for the
same user, whatever the caller's roots. It SHALL need no ACL entry.

#### Scenario: Separate admin host
- **WHEN** `IDP_ADMIN_URL` is set and carol, who may open `grafana`, requests `GET /api/applications` on the admin host with her admin session
- **THEN** the response lists `grafana` with its launch URL

#### Scenario: Nothing to administer
- **WHEN** dave, whose principals hold no ACL entry and whom `grafana` admits, requests `GET /api/applications`
- **THEN** the response lists `grafana`

### Requirement: Client logo administration
Every client the admin API returns, as an object or as a readable reference, SHALL carry its logo URL as
`logo_url`, `null` without a logo; a client object SHALL also carry `logo`:
`upload` for an uploaded image, or an empty string. A write naming `logo` with an empty string SHALL
remove the logo; `upload` SHALL change nothing when the client has an
uploaded logo and SHALL be refused with 422 naming `logo` otherwise, as SHALL any other value. `PUT /api/clients/{id}/logo` SHALL
take the image as the request body, declared by its content type, and set it under the client logo
rules, reading the body only after the caller's `write` on the client has been established, and SHALL
answer with the client. A body over 2 MiB SHALL be refused with 413 and an image the rules refuse with
422, each naming `logo`. A path id that names no client SHALL be answered with 404.

#### Scenario: Logo by name refused
- **WHEN** an administrator holding `write` on `jellyfin` patches it with `{"logo": "jellyfin"}`
- **THEN** the response is 422 naming `logo`, and `jellyfin`'s logo is unchanged

#### Scenario: Upload without permission
- **WHEN** carol, holding `read` but not `write` on `wiki`, puts a PNG to `/api/clients/{wiki}/logo`
- **THEN** the response is 403 and `wiki`'s logo is unchanged

#### Scenario: Upload too large
- **WHEN** a 3 MiB PNG is put to `/api/clients/{wiki}/logo`
- **THEN** the response is 413 naming `logo`, and `wiki`'s logo is unchanged

#### Scenario: Upload marker written back
- **WHEN** `wiki` has an uploaded logo and an administrator patches it with `{"display_name": "Wiki", "logo": "upload"}`
- **THEN** the name changes and `wiki` keeps its uploaded logo

#### Scenario: Logo in references
- **WHEN** an administrator holding `read` on `jellyfin`, which has an uploaded logo, reads an audit page with a `client.update` event targeting it
- **THEN** the event's target reference carries `"logo_url": "/client-logos/{jellyfin}?v=…"`

### Requirement: Admin entry
`GET /admin/login` SHALL start, on the origin that serves the admin app (`IDP_ADMIN_URL`, else
`IDP_BASE_URL`), an authorization-code flow with PKCE (`S256`) and a random `state` for the built-in
admin client against the base host's `/oauth2/authorize`. It SHALL keep the state, the code verifier and
the return target only in a host-only cookie valid for at most 10 minutes, one cookie per flow. Each
start SHALL expire the browser's earlier flow cookies but the newest, so that a browser holds at most two;
two flows started at once SHALL NOT disturb each other. The return target SHALL obey the rule for sign-in
return targets and its bound on length, with `/admin/` as the default.

`GET /admin/login/callback` SHALL accept a response only when the cookie of its flow is present and
valid, its `state` equals the response's and `iss` equals the issuer; it SHALL then redeem the code
within the binary, set the admin session cookie, clear that flow's cookie and redirect to the return
target. A callback whose response carries no `error` and whose `iss` equals the issuer, but which has no
valid flow cookie with its `state`, SHALL redeem nothing, set no cookie and start a new entry with the
default return target, unless its flow was itself started this way; a flow started this way SHALL be
recognisable from its response alone, without cookies. Every other failed callback, including one of a
restarted flow, SHALL set no session and SHALL answer with a page offering to start again.

A request for the admin app without a valid admin session SHALL be sent to `/admin/login` with its path
as the return target, except that a navigation the browser marks as cross-site and that carries no admin
cookie SHALL be answered with a page that loads the same address again from the admin origin.

#### Scenario: Signed in for the administration on the base host
- **WHEN** alice, whose browser signed in for the admin app on the base host a minute ago and holds no admin session, opens `/admin/` on the admin host
- **THEN** after redirects through the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is back at `/admin/`

#### Scenario: Signed in to My profile only
- **WHEN** alice, whose browser holds a session for My profile and none for the admin app, opens `/admin/`
- **THEN** after redirects through `/admin/login` and the base host's `/oauth2/authorize`, the browser is at the sign-in page whose return target is the admin app's authorization request

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice, holding no admin session, opens `/admin/users`
- **THEN** she is sent to `/admin/login?return=/admin/users`, and from there through the same flow

#### Scenario: State mismatch
- **WHEN** `/admin/login/callback` arrives with a valid code and a `state` other than the flow cookie's
- **THEN** no admin session is set and the code is not redeemed

#### Scenario: Two tabs
- **WHEN** two admin tabs start the entry at the same time and both reach `/admin/login/callback`
- **THEN** both callbacks succeed

#### Scenario: Entry opened over and over
- **WHEN** a page opens `/admin/login` in alice's browser a hundred times within a minute
- **THEN** her browser holds two admin flow cookies afterwards

#### Scenario: Return target too long
- **WHEN** `/admin/login` is opened with a return target longer than a sign-in flow's bound
- **THEN** the flow's return target is `/admin/`

#### Scenario: Foreign return target
- **WHEN** `/admin/login?return=//evil.example/` is followed through a successful entry
- **THEN** the browser ends at `/admin/`

#### Scenario: Flow cookie expired
- **WHEN** alice starts the entry at 09:07, completes the base host's sign-in at 10:44, and her browser reaches `/admin/login/callback` without the flow cookie
- **THEN** after redirects through `/admin/login` and the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is at `/admin/`

#### Scenario: Cookies blocked
- **WHEN** alice starts the entry in a browser that keeps no cookies for the admin origin
- **THEN** after one restart the callback answers with the page offering to start again, and no further redirect follows

#### Scenario: Forged callback
- **WHEN** alice's browser is sent to `/admin/login/callback` with mallory's code and a `state` of no flow of alice's
- **THEN** mallory's code is not redeemed, no admin session is set, and the browser is sent to start a new entry

#### Scenario: Refused at the base host
- **WHEN** `/admin/login/callback` arrives with `error=access_denied` and no flow cookie
- **THEN** the response is the page offering to start again

#### Scenario: Link from a mail
- **WHEN** alice, holding an admin session, follows a link to `/admin/objects/{id}/attributes` from her mail client's web page
- **THEN** the response is a page that loads `/admin/objects/{id}/attributes` again, which then shows the app

### Requirement: Admin sign-out
`POST /admin/logout`, refused when cross-origin as admin API writes are, SHALL sign out of the admin
app: it SHALL end the request's admin session and the admin app's session it was made from, revoking
every sign-in made in that session, clear the admin session cookie, and redirect to `/admin/login`. The
browser's sessions for other applications, My profile's included, SHALL stay, and the idp session cookie
SHALL NOT be cleared.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, chooses "Sign out" in the admin app
- **THEN** her admin session and her session for the admin app have ended, the browser is at the sign-in page whose return target is the admin app's authorization request, and My profile opens without a sign-in

#### Scenario: Sign-out by link
- **WHEN** a page on another site embeds `<img src="https://admin…/admin/logout">` while alice has an admin session
- **THEN** her admin session remains

#### Scenario: Signed out of the admin app on the base host
- **WHEN** alice signs out at `/logout` with the admin app's authorization request as return target while she has an admin session
- **THEN** her next admin API request is answered with 401

### Requirement: Membership requests over the API
`GET /api/requests` SHALL list, newest first and paged by the listing cursor, the membership requests the
caller may decide, each with its id, kind, reason and time, its group and its user rendered as objects, and,
for `extend`, the membership's expiry and the request's suggested expiry. `POST /api/requests/{id}/approve`
SHALL approve a request under the directory's rules, with the body's `expires_at` as the expiry, absent or
null for none, and its `note`, absent for the directory's default; `POST /api/requests/{id}/decline` SHALL
decline it. A request that does not exist, or whose group or user the caller cannot read, SHALL be answered
with 404. The requester SHALL be emailed after the decision commits when active, naming the group and the
outcome. `GET /api/approvals` SHALL report whether the caller holds `write` on some user or `members` on some
group, the number of users awaiting approval the caller holds `write` on, and the number of requests the
caller may decide. When a request is made, every active user who may decide it, other than the requester,
SHALL be emailed, as approvers of a sign-up are; when there is none, a warning SHALL be logged. No email
SHALL contain the reason, and these emails SHALL NOT delay the response that caused them.

#### Scenario: Requests listed
- **WHEN** bob holds `members` on `oncall` and `read` on alice and carol, alice asked to join `oncall` and then carol to extend her membership in it until 2027-01-31
- **THEN** `GET /api/requests` lists carol's request first, with her membership's expiry and a suggested expiry, then alice's

#### Scenario: Approved with an expiry
- **WHEN** bob approves alice's `join` request for `oncall` with `{"expires_at": "2027-06-30T21:59:59Z"}`
- **THEN** the response is 204, alice is a member of `oncall` until then, and alice receives an email that her request was approved

#### Scenario: Declined
- **WHEN** bob declines alice's request for `oncall`
- **THEN** the response is 204, alice is not a member, a `membership.request.decline` event names bob, and alice receives an email that her request was declined

#### Scenario: Decided meanwhile
- **WHEN** bob approves alice's request after carol declined it
- **THEN** the response is 404 and nothing changes

#### Scenario: Without members
- **WHEN** walter, holding `read` on `oncall` and on alice but not `members` on `oncall`, approves alice's request for it
- **THEN** the response is 403 and the request remains

#### Scenario: Approvers mailed
- **WHEN** alice asks to join `oncall`, bob and the active members of `admins` may decide it, and alice herself holds `members` on `oncall`
- **THEN** bob and every active member of `admins` but alice receive an email naming alice and `oncall`, whose subject and body do not contain her reason

#### Scenario: Shared hourly limit
- **WHEN** uma was emailed about nina's sign-up, and ten minutes later alice asks to join a group uma may decide
- **THEN** uma receives no email about alice's request

#### Scenario: Summary
- **WHEN** uma holds `write` recursively on `signups`, where nina awaits approval, and `members` on `oncall`, for which alice and carol hold requests
- **THEN** `GET /api/approvals` reports uma as an approver with 1 sign-up and 2 requests

#### Scenario: Nothing to approve
- **WHEN** walter holds only `read` on the root folder
- **THEN** `GET /api/approvals` reports him as no approver with 0 sign-ups and 0 requests

### Requirement: Audit action list
`GET /api/audit/actions` SHALL return `actions`: every action an audit event is recorded with, which are the values
the audit listing's `action` parameter takes. Any caller holding the admin app's session may read it.

#### Scenario: Action list
- **WHEN** an administrator requests `GET /api/audit/actions`
- **THEN** the response is 200 and `actions` contains `signin.success` and `theme.update`

### Requirement: Folder description over the API
A folder object SHALL carry `description`, empty when unset, as a group object does. `POST
/api/folders/{id}/folders` SHALL accept a `description`, and `PATCH /api/objects/{id}` on a folder SHALL
change it when the body names it, each under the directory's description rule, refusals answered as for a
group. In search, a folder's description SHALL be listed among its attributes and matched by `q`, as a
group's description is.

#### Scenario: Folder patched with a description
- **WHEN** an administrator holding `write` on the folder `signups` patches `{"description": "Waiting for approval"}`
- **THEN** the response is the folder with that description

#### Scenario: Search matches a folder's description
- **WHEN** a caller holding `read` on `people` searches for `approval`, and `signups` has the description "Waiting for approval"
- **THEN** the listing contains `signups`, with its description among its attributes

### Requirement: User sign-ins over the API
`GET /api/users/{id}/sign-ins` SHALL list the user's sign-ins at clients that hold a refresh token and
have not ended, of every grant type, without the admin app's sessions, each with a reference that is not
the sign-in's id, the client's client id and name, its kind (`browser` or `device`), the time it was
allowed, the time of its last use and the time it ends. `DELETE /api/users/{id}/sign-ins/{ref}` SHALL
revoke that sign-in and SHALL answer 404 for a reference that is not one of that user's. `POST
/api/users/{id}/sign-ins/revoke-devices` SHALL revoke, in one transaction, every sign-in of the user made
by the device grant, including one whose device code has not been exchanged, SHALL leave the user's
sessions and other sign-ins unchanged, and SHALL answer with the number revoked for each client. All three
SHALL require the permission `credentials` on the user. A revocation SHALL be recorded with the
administrator as actor and the user as target: one sign-in as `user.sign_in.revoke` naming the client, all
device sign-ins as one `user.device_sign_ins.revoke` carrying the counts; when nothing was revoked nothing
SHALL be recorded. The user SHALL be mailed once that their sign-in settings changed. A device
authorization approved while the device sign-ins are revoked SHALL either be revoked and counted or stay
uncounted.

#### Scenario: List
- **WHEN** alice holds a sign-in of `wiki` made in the browser and one of `kubectl` made by the device grant, and an administrator with `credentials` on alice lists her sign-ins
- **THEN** the list has two entries, of kind `browser` and `device`, each with its last use

#### Scenario: Ending one
- **WHEN** the administrator deletes the entry of `kubectl`
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`, `wiki`'s succeeds, and a `user.sign_in.revoke` event names the administrator, alice and `kubectl`

#### Scenario: Ending all device sign-ins
- **WHEN** alice holds two device sign-ins of `picogit`, one of `kubectl` and a browser sign-in of `wiki`, and the administrator revokes her device sign-ins
- **THEN** the answer counts 2 for `picogit` and 1 for `kubectl`, their refreshes are refused, `wiki`'s refresh succeeds, alice's sessions are valid, and one `user.device_sign_ins.revoke` event carries the counts

#### Scenario: Approved and not yet exchanged
- **WHEN** alice has allowed `kubectl`'s device authorization, `kubectl` has not polled since, and the administrator revokes her device sign-ins
- **THEN** `kubectl`'s next poll is refused with `invalid_grant`

#### Scenario: Without the permission
- **WHEN** an administrator without `credentials` on alice calls any of the three
- **THEN** the request is refused as the other credential actions are, and nothing changes

#### Scenario: Foreign reference
- **WHEN** the administrator deletes `/api/users/{alice}/sign-ins/{ref}` with the reference of bob's sign-in
- **THEN** the response is 404 and bob's sign-in is unchanged

