## ADDED Requirements

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the default sign-in policy: each field's own value, `null` where unset, and
the fields clients may override. `GET /api/clients/{id}/policy` SHALL return the client's own values,
`null` where unset, the fields it may not override, and each field's effective value. `PATCH` of either
SHALL change the fields the body names, `null` unsetting a field, and the default's `PATCH` SHALL also
replace the overridable fields, given as a list of field names. An `overridable` list naming a field that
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

## MODIFIED Requirements

### Requirement: Caller
Without `IDP_ADMIN_URL`, the caller SHALL be the user of the request's idp session, provided that session
meets the default's sign-in policy; a session that does not SHALL be answered as no caller, and SHALL NOT
be ended. On the admin host, the
caller SHALL be the user of the request's admin session, provided its methods meet the default's
sign-in policy, and the idp session cookie SHALL be neither read
nor set there. A cookie that names no valid session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her idp session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Ended admin session
- **WHEN** a request on the admin host carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: One host, policy not met
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and alice's idp session's level is `pwd`
- **THEN** `GET /api/session` is answered with 401, and her idp session remains valid for the profile app

#### Scenario: One host, overrides ignored
- **WHEN** `IDP_ADMIN_URL` is unset, the default lets clients override `require_mfa` and sets it off, crm sets it on, and alice's idp session's level is `pwd`
- **THEN** `GET /api/session` names alice


### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax) holding 256 random bits, stored only as a hash. It SHALL be valid only while the
idp session it was signed in through is valid, while its user is active, and for at most 8 hours after
sign-in; it SHALL end with that idp session, whichever way that session ends, and SHALL NOT become valid
again. Each use of an admin session SHALL count as a use of that idp session. Its code SHALL be usable
once. An admin session whose methods do not meet the default's sign-in policy SHALL NOT make its user
the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin host for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart
- **THEN** her idp session and her admin session are both still valid

#### Scenario: Eight hours
- **WHEN** an admin session was signed in 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Default tightened
- **WHEN** alice's admin session was signed in with the methods `pwd`, and the default then requires a second factor
- **THEN** her next admin API request is answered with 401

#### Scenario: Sign-out after the default tightened
- **WHEN** alice's admin session fails the tightened default and she confirms "Sign out" on the admin host
- **THEN** her idp session has ended and every sign-in made in it is revoked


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
| Read the default theme | `read` on the root folder |
| Change the default theme or its images | `write` on the root folder |
| Read a client's theme | `read` on the client |
| Change a client's theme or its images | `write` on the client |
| Read the default sign-in policy | `read` on the root folder |
| Change the default sign-in policy | `write` on the root folder |
| Read a client's sign-in policy | `read` on the client |
| Change a client's sign-in policy | `write` on the client |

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

