## MODIFIED Requirements

### Requirement: Browsing
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether its email is verified, its last sign-in, whether it has a second factor, whether it has a TOTP secret
and its last use, how many passkeys it has and the latest use among them, and never a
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

### Requirement: Search
`GET /api/search` SHALL list the folders, users, groups and clients on which the caller holds
`permission`, `read` when it is not given, each with the readable folders above it and its listed
attributes (name; a user's display name, email, email verification, state, avatar, last sign-in and second factors with
their last uses; a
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

