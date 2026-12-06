## MODIFIED Requirements

### Requirement: User credentials over the API
`POST /api/users/{id}/sign-in-mail` ("Send sign-in") SHALL mail the user where to sign in, carrying no
code, link token or other secret, and SHALL open the user's code window, whether or not the user's email
is verified; for an inactive user it SHALL be refused with 409. It SHALL require `credentials` on the user; `write` alone SHALL NOT suffice. `DELETE /api/users/{id}/password` SHALL delete the user's password, SHALL be refused with 409 for the
caller's own user and for a user without a password, SHALL open the user's code window, and SHALL be
recorded as `user.password.remove` with the caller as actor. `DELETE /api/users/{id}/mfa` SHALL remove the user's TOTP secret, passkeys and recovery codes in one
transaction, each removal audited as when the user removes it. Deleting a password and removing second
factors SHALL each require `credentials` on the user, SHALL end, in the same transaction, every session of
the user, every application sign-in of the user made with `offline_access` and the user's mail codes, and
SHALL mail the user that the sign-in settings changed. A user object SHALL tell whether the user has a
password and until when the code window is open. `DELETE /api/users/{id}/avatar` SHALL
remove the user's avatar. The administrator SHALL never receive a code or token. A sign-in sent
through the API SHALL be recorded as `user.signin.mail` with the caller as actor before the email is
queued.

#### Scenario: Sign-in sent
- **WHEN** carol, holding `credentials` on alice, sends alice a sign-in
- **THEN** the response is 202 without a code or link, alice receives a mail naming `/login`, and a `user.signin.mail` event names carol as actor

#### Scenario: Second factors removed
- **WHEN** an administrator removes the second factors of alice, who has a TOTP secret and two passkeys
- **THEN** alice has none, her recovery codes are gone, and three removal events name the administrator as actor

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
