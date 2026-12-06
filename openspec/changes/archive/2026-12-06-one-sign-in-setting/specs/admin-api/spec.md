## MODIFIED Requirements

### Requirement: Caller
Without `IDP_ADMIN_URL`, the caller SHALL be the user of the request's idp session, provided that
session's stored level meets the bar of the sign-in setting; a session that does not SHALL be answered as
no caller, and SHALL NOT be ended. On the admin host, the caller SHALL be the user of the request's admin
session, provided its stored level meets the bar, and the idp session cookie SHALL be neither read nor set
there. A cookie that names no valid session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her idp session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Ended admin session
- **WHEN** a request on the admin host carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: One host, bar not met
- **WHEN** `IDP_ADMIN_URL` is unset, the bar is `second-factor`, and alice's idp session's level is `password`
- **THEN** `GET /api/session` is answered with 401, and her idp session remains valid for the profile app

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax) holding 256 random bits, stored only as a hash. It SHALL record the level of the
sign-in it was made from. It SHALL be valid only while the idp session it was signed in through is valid,
while its user is active, and for at most 8 hours after sign-in; it SHALL end with that idp session,
whichever way that session ends, and SHALL NOT become valid again. Each use of an admin session SHALL
count as a use of that idp session. Its code SHALL be usable once. An admin session whose level does not
meet the bar SHALL NOT make its user the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin host for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart
- **THEN** her idp session and her admin session are both still valid

#### Scenario: Eight hours
- **WHEN** an admin session was signed in 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Bar raised
- **WHEN** alice's admin session was signed in at the level `password`, and the bar is then set to `second-factor`
- **THEN** her next admin API request is answered with 401

#### Scenario: Sign-out after the bar was raised
- **WHEN** alice's admin session falls short of the raised bar and she confirms "Sign out" on the admin host
- **THEN** her idp session has ended and every sign-in made in it is revoked

### Requirement: Operation permissions
Each admin operation SHALL require the following, decided on the caller's principals at the time of the
request:

| Operation | Required |
|---|---|
| Read an object, list a folder's children, a group's members, a user's memberships, an object's audit events | `read` on the object |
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
| Send a password reset, remove a user's second factors | `credentials` on the user |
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

### Requirement: Sign-in policy administration
`GET /api/policy` SHALL return the sign-in setting: each field's stored value, `null` where unset, each
field's effective value, built-ins and configured values included, the clients other than the built-in
admin client whose principals list the effective sign-up folder or a folder above it, none where there is
no existing effective folder, and every existing folder it refers to as a related object; a sign-up
folder that does not exist SHALL be given by its id alone, and a configured one that was not found as
`null` wherever it is given, naming no related object. It SHALL name the configured fields, each with its
source: `IDP_SETTINGS_FILE` or the variable's name. `PATCH /api/policy` SHALL change the fields the body
names, `null` unsetting a field. A `sign_in` other than `password`, `second-factor`, `passkey` or `null`
SHALL be refused with 422 naming `sign_in`. A sign-up folder SHALL be given as a folder id; one that is
not a folder on which the caller holds `create` SHALL be refused with 422 naming `signup_folder_id`.
Giving a configured field another value than the configured one, `null` included unless the configured
sign-up folder was not found, SHALL be refused with 409 naming the field and saying it is set by
configuration. A change after which the effective bar would be above the level of the caller's own
sign-in SHALL be refused with 403 naming `sign_in`, and one after which passkeys could not sign in on
their own while the caller's sign-in was made without a password SHALL be refused with 403 naming
`passkey_sign_in`, each saying to sign in at that level first. A refused change SHALL change nothing.
Every write SHALL answer with the resulting setting as `GET` would. Every change SHALL record one
`policy.update` event in the same transaction, targeting the root folder and naming each changed field
with its old and new value; a change that changes nothing SHALL record nothing. There SHALL be no sign-in
setting of a client.

#### Scenario: Nothing stored
- **WHEN** nothing is stored or configured and an administrator holding `read` on the root folder requests `GET /api/policy`
- **THEN** the response holds `sign_in` and `passkey_sign_in` null and gives their effective values `second-factor` and false

#### Scenario: Bar raised
- **WHEN** alice, holding `write` on the root folder and a session at the level `passkey`, patches the setting with `{"sign_in": "passkey"}`
- **THEN** the response gives `sign_in` `passkey`, and a `policy.update` event names alice, targets the root folder and records `sign_in` null → `passkey`

#### Scenario: Bar above the caller's sign-in
- **WHEN** bob, holding `write` on the root folder and a session at the level `second-factor`, patches the setting with `{"sign_in": "passkey"}`
- **THEN** the response is 403 naming `sign_in`, and the setting is unchanged

#### Scenario: Passkey sign-in switched off from a passwordless session
- **WHEN** `passkey_sign_in` is on, and alice, holding `write` on the root folder and a session made with her passkey alone, patches the setting with `{"passkey_sign_in": false}`
- **THEN** the response is 403 naming `passkey_sign_in`, and the setting is unchanged

#### Scenario: Unknown bar
- **WHEN** an administrator holding `write` on the root folder patches the setting with `{"sign_in": "strong"}`
- **THEN** the response is 422 naming `sign_in`, and the setting is unchanged

#### Scenario: Former field
- **WHEN** an administrator patches the setting with `{"require_mfa": true}`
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
- **WHEN** `IDP_SETTING_SIGN_IN=passkey` is set and `GET /api/policy` is requested
- **THEN** the response gives `sign_in` `passkey` and names `IDP_SETTING_SIGN_IN` as its source

#### Scenario: Configured field refused
- **WHEN** `IDP_SETTING_SIGN_IN=passkey` is set and an administrator holding `write` on the root folder patches the setting with `{"sign_in": "second-factor"}`
- **THEN** the response is 409 naming `sign_in` and saying it is set by configuration, and the setting is unchanged

#### Scenario: Configured folder not found
- **WHEN** the settings file sets `default.signup_folder: /people/signups` and no such folder existed at start
- **THEN** `GET /api/policy` gives `signup_folder_id` as `null`, names no related object for it, and names `IDP_SETTINGS_FILE` as its source

#### Scenario: Missing configured folder sent back
- **WHEN** the configured sign-up folder of the case above was not found, and an administrator holding `write` on the root folder patches the setting with `{"signup_folder_id": null, "require_approval": true}`
- **THEN** the response is 200 and `require_approval` is stored
