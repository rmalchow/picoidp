## MODIFIED Requirements

### Requirement: Client gate
A client SHALL admit exactly the principals listed on it: a listed user, the members of a listed group,
directly or transitively, through memberships that have not expired, and the users whose folder is a
listed folder or lies below one. Only active users SHALL be admitted. A client with an empty list SHALL
admit nobody. The built-in client `idp-admin` SHALL have no list and SHALL admit every active user.
Admission SHALL be decided on the directory as it stands at the time of the check. An authorization for
a user who is not admitted SHALL be answered with a page refusing access and offering to sign out, with
status 403, or with `prompt=none` by a redirect with `error=access_denied`. Admission SHALL be checked
again at every code exchange, every refresh, every userinfo request and every introspection.

#### Scenario: Not in a listed group
- **WHEN** the client `wiki` lists the group `wiki-editors`, and bob, who is not a member, requests an authorization
- **THEN** the response is 403 with a page offering to sign out, and no code is issued

#### Scenario: Membership removed after sign-in
- **WHEN** alice signed in to `wiki` through `wiki-editors` and is then removed from that group
- **THEN** her next refresh is refused with `invalid_grant`

#### Scenario: Listed user
- **WHEN** the client `wiki` lists the user carol, and carol requests an authorization
- **THEN** a code is issued

#### Scenario: Folder below a listed folder
- **WHEN** the client `wiki` lists the folder `staff`, and dave, who sits in `staff/engineering/qa`, requests an authorization
- **THEN** a code is issued

#### Scenario: Moved into a listed folder
- **WHEN** the client `wiki` lists the folder `staff/engineering`, and alice is moved from `staff/sales` to `staff/engineering`
- **THEN** her next authorization for `wiki` issues a code

#### Scenario: Moved out of a listed folder
- **WHEN** the client `crm` lists the folder `staff/sales`, alice holds a refresh token and an unexpired access token of `crm`, and she is moved to `staff/engineering`
- **THEN** `crm`'s next userinfo request with her access token is answered with 401, and its next refresh is refused with `invalid_grant`

#### Scenario: Folder holding a group
- **WHEN** the client `wiki` lists the folder `apps/wiki`, where the group `wiki-editors` sits, and alice, who sits in `staff/sales`, is a member of `wiki-editors`
- **THEN** her authorization for `wiki` is answered with 403 and no code is issued

#### Scenario: Disabled user in a listed folder
- **WHEN** the client `wiki` lists the folder `staff`, and the disabled user erin, who sits in `staff/sales`, requests an authorization
- **THEN** no code is issued

#### Scenario: Root folder listed
- **WHEN** the client `dev-rp` lists the root folder and a user is created in `staff/sales`
- **THEN** that user is admitted to `dev-rp`

#### Scenario: Empty list
- **WHEN** the client `crm` lists no principal, and an active user requests an authorization
- **THEN** the response is 403 and no code is issued

#### Scenario: Deleting the only principal does not open the client
- **WHEN** the client `wiki` lists only `wiki-editors`, and that group is deleted
- **THEN** no user is admitted to `wiki`

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and an active user without any ACL entry requests an authorization for `idp-admin`
- **THEN** a code is issued

### Requirement: Claims by scope
The claims SHALL be fixed by scope, with no per-client mapping. `openid` SHALL give `sub`. `profile` SHALL
give `name`, `preferred_username`, `given_name` and `family_name` when set, and `picture`, the absolute URL
of the user's avatar, when the user has one. `email` SHALL give `email` and `email_verified`. `groups`
SHALL give `groups`: the user's groups, directly or transitively, without expired memberships, limited to
the groups the client lists as principals unless the client passes all groups, each named by its name or,
if the client chooses, by its path of folder names.

#### Scenario: Picture
- **WHEN** alice has an avatar and the scope includes `profile`
- **THEN** the ID token's `picture` is an absolute URL on the issuer that serves her avatar

#### Scenario: Groups limited to the client
- **WHEN** alice is in `wiki-editors` and `staff`, the client `wiki` lists `wiki-editors`, and the scope includes `groups`
- **THEN** `groups` is `["wiki-editors"]`

#### Scenario: Folder principals add no groups
- **WHEN** alice is in `wiki-editors`, the client `wiki` lists only the folder `staff`, passes only its own groups, and the scope includes `groups`
- **THEN** `groups` is `[]`

#### Scenario: Groups as paths
- **WHEN** `wiki-editors` sits in the folder `apps/wiki` and the client chooses paths
- **THEN** `groups` contains `/apps/wiki/wiki-editors`
